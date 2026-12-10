import { createHash } from 'node:crypto';
import type { Pool, PoolClient } from 'pg';
import { parseNoteContent } from '../../src/utils/noteContent.js';
import { PgCalendarRepository } from '../src/providers/data/PgCalendarRepository.js';

export type Scope = { workspaceId: string; actorId: string; projectId: string | null; noteId: string };
type Candidate = { title: string; due: string };
type Source = { content: string | null; project_id: string | null };

function extract(content: string | null): Candidate[] {
  if (Buffer.byteLength(content ?? '') > 128 * 1024) throw new Error('note too large');
  const tasks = new Map<string, Candidate>();
  for (const line of parseNoteContent(content).body.split(/\r?\n/)) {
    if (!line.startsWith('- [ ] ')) continue;
    const match = /^- \[ \] (.{1,200}) @due\((\d{4}-\d{2}-\d{2})\)$/.exec(line.trimEnd());
    if (!match) throw new Error('expected a title and @due(YYYY-MM-DD)');
    const title = match[1].trim();
    const due = match[2] + 'T00:00:00.000Z';
    const date = new Date(due);
    if (!title || Number.isNaN(date.valueOf()) || date.toISOString() !== due) throw new Error('invalid title or date');
    tasks.set(JSON.stringify([title, due]), { title, due });
    if (tasks.size > 32) throw new Error('too many note tasks');
  }
  return [...tasks.values()];
}

async function transaction<T>(pool: Pool, work: (client: PoolClient) => Promise<T>): Promise<T> {
  const client = await pool.connect();
  try {
    await client.query('BEGIN');
    const result = await work(client);
    await client.query('COMMIT');
    return result;
  } catch (error) {
    await client.query('ROLLBACK');
    throw error;
  } finally {
    client.release();
  }
}

async function authorize(client: PoolClient, scope: Scope) {
  const { workspaceId, actorId, noteId } = scope;
  const member = await client.query(
    'SELECT role FROM workspace_members WHERE workspace_id = $1 AND user_id = $2 AND is_active FOR SHARE',
    [workspaceId, actorId],
  );
  if (!member.rows.length) throw new Error('workspace access denied');
  const admin = ['owner', 'admin'].includes(member.rows[0].role);

  const note = await client.query<Source>(
    'SELECT content, project_id FROM notes WHERE id = $1 AND workspace_id = $2 FOR UPDATE',
    [noteId, workspaceId],
  );
  const source = note.rows[0];
  if (!source) throw new Error('note unavailable');
  const projectId = source.project_id ?? scope.projectId;
  if (!admin && (!projectId || (source.project_id && scope.projectId !== source.project_id))) {
    throw new Error('project context required');
  }
  if (projectId) {
    const project = await client.query(
      'SELECT id FROM projects WHERE id = $1 AND workspace_id = $2 AND deleted_at IS NULL FOR SHARE',
      [projectId, workspaceId],
    );
    if (!project.rows.length) throw new Error('project unavailable');
    if (!admin) {
      const membership = await client.query(
        'SELECT id FROM project_members WHERE project_id = $1 AND user_id = $2 AND is_active FOR SHARE',
        [projectId, actorId],
      );
      if (!membership.rows.length) throw new Error('project access denied');
    }
  }
  return { projectId, source };
}

export function noteOperations(pool: Pool, scope: Scope) {
  const { noteId, workspaceId, actorId } = scope;
  let prepared: { source: Source; projectId: string | null; items: Candidate[] } | undefined;
  let ids: string[] | undefined;
  let calendar: Awaited<ReturnType<PgCalendarRepository['findTasksForCalendar']>> | undefined;
  return {
    async prepare() {
      prepared = await transaction(pool, async client => {
        const authorized = await authorize(client, scope);
        return { ...authorized, items: extract(authorized.source.content) };
      });
    },
    async persist() {
      const snapshot = prepared;
      if (!snapshot) throw new Error('note must be prepared');
      ids = await transaction(pool, async client => {
        const { source, projectId } = await authorize(client, scope);
        if (source.content !== snapshot.source.content || source.project_id !== snapshot.source.project_id ||
          projectId !== snapshot.projectId) throw new Error('note changed during workflow');
        const result: string[] = [];
        let created = 0;
        for (const { title, due } of snapshot.items) {
          const key = createHash('sha256').update(JSON.stringify([noteId, projectId, actorId, title, due])).digest('hex');
          const existing = await client.query<{ id: string }>(
            "SELECT id FROM tasks WHERE workspace_id = $1 AND metadata->>'awis_note_task' = $2",
            [workspaceId, key],
          );
          if (existing.rows.length) {
            result.push(existing.rows[0].id);
            continue;
          }
          const inserted = await client.query<{ id: string }>(
            `INSERT INTO tasks (workspace_id, project_id, title, status, priority, assignee_id, created_by, due_date, metadata)
             VALUES ($1, $2, $3, 'todo', 'medium', $4, $4, $5, $6) RETURNING id`,
            [workspaceId, projectId, title, actorId, due, { source: 'awis_note', note_id: noteId, awis_note_task: key }],
          );
          result.push(inserted.rows[0].id);
          created++;
        }
        if (created) {
          await client.query(
            `INSERT INTO activity_logs (workspace_id, user_id, action, entity_type, entity_id, details)
             VALUES ($1, $2, 'note_tasks_generated', 'note', $3, $4)`,
            [workspaceId, actorId, noteId, { count: created, source: 'awis_note' }],
          );
        }
        return result;
      });
    },
    async project() {
      const receipt = ids;
      if (!receipt || !prepared) throw new Error('tasks must be persisted');
      const projectId = prepared.projectId;
      const checkScope = () => transaction(pool, async client => {
        const authorized = await authorize(client, scope);
        if (authorized.projectId !== projectId) throw new Error('project changed during workflow');
      });
      await checkScope();
      // The app's member calendar query and the receipt both restrict the rows.
      const rows = await new PgCalendarRepository(pool).findTasksForCalendar(workspaceId, projectId, actorId);
      const projection = rows.filter(row => receipt.includes(row.id));
      if (projection.length !== receipt.length) throw new Error('task calendar projection incomplete');
      await checkScope();
      calendar = projection;
    },
    result() {
      if (!calendar) throw new Error('calendar has not been read');
      return calendar;
    },
  };
}
