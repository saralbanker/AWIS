import assert from 'node:assert/strict';
import { randomUUID } from 'node:crypto';
import { performance } from 'node:perf_hooks';
import pg from 'pg';
import { serializeNoteContent } from '../../src/utils/noteContent.js';
import { PgNotesRepository } from '../src/providers/data/PgNotesRepository.js';
import { PgTaskRepository } from '../src/providers/data/PgTaskRepository.js';
import { PgCalendarRepository } from '../src/providers/data/PgCalendarRepository.js';
import { noteOperations } from './operations.js';
import type { Operations } from './driver.js';
import { runAWIS } from './driver.js';
import { runDirect } from './direct.js';

const [socket, binary] = process.argv.slice(2);
if (!socket || !binary) throw new Error('expected private demo socket and AWIS binary');
const pool = new pg.Pool({
  host: socket, database: 'awis_demo', user: 'awis_demo', port: 5432,
  statement_timeout: 3000, connectionTimeoutMillis: 3000, max: 8,
});
const notes = new PgNotesRepository(pool);
const tasks = new PgTaskRepository(pool);
const calendar = new PgCalendarRepository(pool);
const [actorId, otherId, workspaceId, foreignWorkspace, projectId, foreignProject] = Array.from({ length: 6 }, () => randomUUID());
const stamp = '2027-01-04T00:00:00.000Z';

async function seedNote(body: string) {
  return notes.createNote({
    workspaceId, projectId, createdBy: actorId, title: 'AWIS demo',
    content: serializeNoteContent({ body, tags: [], versions: [] }),
  });
}

const readTasks = () => tasks.findTasks(workspaceId, projectId, actorId);
const body = '- [ ] Submit project review @due(2027-01-04)\n- [ ] Publish draft notes @due(2027-01-06)';
const idSet = (rows: { id: string }[]) => rows.map(row => row.id).sort();
function median(ms: number[]) {
  return ms.sort((a, b) => a - b)[Math.floor(ms.length / 2)];
}

try {
  await pool.query('INSERT INTO auth.users (id) VALUES ($1),($2)', [actorId, otherId]);
  await pool.query("INSERT INTO workspaces (id,name,owner_id) VALUES ($1,'Local',$3),($2,'Foreign',$4)",
    [workspaceId, foreignWorkspace, actorId, otherId]);
  await pool.query("INSERT INTO workspace_members (workspace_id,user_id,role) VALUES ($1,$2,'member'),($1,$3,'member')",
    [workspaceId, actorId, otherId]);
  await pool.query("INSERT INTO projects (id,workspace_id,name) VALUES ($1,$3,'Roadmap'),($2,$4,'Foreign')",
    [projectId, foreignProject, workspaceId, foreignWorkspace]);
  await pool.query('INSERT INTO project_members (project_id,user_id) VALUES ($1,$2)', [projectId, actorId]);
  const note = await seedNote(body + '\n- [ ] Submit project review @due(2027-01-04)');
  const scope = { workspaceId, projectId, actorId, noteId: note.id };

  await assert.rejects(runAWIS(binary, noteOperations(pool, scope), '2.0.0'), /did not complete/);
  for (const denied of [
    { ...scope, workspaceId: foreignWorkspace },
    { ...scope, actorId: otherId },
    { ...scope, projectId: foreignProject },
    { ...scope, projectId: null },
  ]) await assert.rejects(runAWIS(binary, noteOperations(pool, denied)), /access denied|project context/);
  assert.equal((await readTasks()).length, 0);

  const first = noteOperations(pool, scope);
  const parallel = noteOperations(pool, scope);
  const [proof] = await Promise.all([runAWIS(binary, first), runAWIS(binary, parallel)]);
  const stored = await readTasks();
  assert.equal(stored.length, 2);
  assert.deepEqual(idSet(first.result()), idSet(stored));
  assert.deepEqual(idSet(parallel.result()), idSet(stored));
  assert.ok(first.result().some(row => row.due_date.toISOString() === stamp));
  assert.equal((await calendar.findTasksForCalendar(workspaceId, projectId, otherId)).length, 0);
  assert.equal((await calendar.findEvents(workspaceId, projectId, actorId)).length, 0);

  const failingNote = await seedNote(body);
  const failingScope = { ...scope, noteId: failingNote.id };
  // Force a database failure on the second insert, after the first insert ran.
  await pool.query(`CREATE FUNCTION demo_reject_second() RETURNS trigger LANGUAGE plpgsql AS $$
    BEGIN IF NEW.title = 'Publish draft notes' THEN RAISE EXCEPTION 'demo rollback'; END IF;
    RETURN NEW; END $$;
    CREATE TRIGGER demo_reject_second BEFORE INSERT ON tasks FOR EACH ROW EXECUTE FUNCTION demo_reject_second()`);
  try {
    await assert.rejects(runAWIS(binary, noteOperations(pool, failingScope)), /demo rollback/);
    assert.equal((await readTasks()).length, 2);
  } finally {
    await pool.query('DROP TRIGGER demo_reject_second ON tasks');
  }

  const lostReply = noteOperations(pool, failingScope);
  await assert.rejects(runAWIS(binary, {
    ...lostReply,
    async persist() {
      await lostReply.persist();
      throw new Error('simulated lost write acknowledgement');
    },
  }), /lost write acknowledgement/);
  const afterCommit = await readTasks();
  assert.equal(afterCommit.length, 4);
  const replay = noteOperations(pool, failingScope);
  await runAWIS(binary, replay);
  assert.deepEqual(idSet(await readTasks()), idSet(afterCommit));
  assert.equal(replay.result().length, 2);

  const changed = noteOperations(pool, scope);
  await assert.rejects(runAWIS(binary, {
    ...changed,
    async prepare() {
      await changed.prepare();
      await pool.query("UPDATE notes SET content = 'edited' WHERE id = $1", [note.id]);
    },
  }), /note changed/);
  assert.equal((await readTasks()).length, 4);

  const revoked = noteOperations(pool, failingScope);
  await assert.rejects(runAWIS(binary, {
    ...revoked,
    async prepare() {
      await revoked.prepare();
      await pool.query('UPDATE project_members SET is_active = false WHERE project_id = $1 AND user_id = $2', [projectId, actorId]);
    },
  }), /project access denied/);
  await pool.query('UPDATE project_members SET is_active = true WHERE project_id = $1 AND user_id = $2', [projectId, actorId]);
  assert.equal((await readTasks()).length, 4);

  const noTasks = noteOperations(pool, { ...scope, noteId: (await seedNote('No action items')).id });
  await runAWIS(binary, noTasks);
  assert.equal(noTasks.result().length, 0);
  const invalid = noteOperations(pool, { ...scope, noteId: (await seedNote('- [ ] Invalid @due(2027-02-30)')).id });
  await assert.rejects(runAWIS(binary, invalid), /invalid title or date/);

  const activity = await pool.query("SELECT id FROM activity_logs WHERE workspace_id = $1 AND action = 'note_tasks_generated'", [workspaceId]);
  assert.equal(activity.rowCount, 2);

  const orchestration: Record<string, (ops: Operations) => Promise<unknown>> = {
    direct: runDirect,
    awis: ops => runAWIS(binary, ops),
  };
  const elapsed: Record<string, number[]> = { direct: [], awis: [] };
  for (let trial = 0; trial < 15; trial++) {
    for (const name of trial % 2 ? ['awis', 'direct'] : ['direct', 'awis']) {
      const ops = noteOperations(pool, failingScope);
      const start = performance.now();
      await orchestration[name](ops);
      elapsed[name].push(performance.now() - start);
      assert.deepEqual(idSet(ops.result()), idSet(replay.result()));
    }
  }
  console.log(JSON.stringify({
    neuro: 'c04a2e47', workflow: proof,
    calendar: first.result().map(row => ({ title: row.title, due: row.due_date })),
    evidence: ['exact-version rejection', 'workspace and project isolation', 'assignee isolation', 'concurrent replay',
      'database rollback', 'post-commit replay', 'stale note rejection', 'revoked membership rejection',
      'empty and invalid candidates', 'no calendar-row duplication'],
    timings_ms: { direct: median(elapsed.direct), awis: median(elapsed.awis), trials_per_path: 15 },
  }, null, 2));
} finally {
  await pool.end();
}
