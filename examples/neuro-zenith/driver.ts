import { spawn } from 'node:child_process';
import { createInterface } from 'node:readline';
import { once } from 'node:events';

export type Operations = {
  prepare(): Promise<void>;
  persist(): Promise<void>;
  project(): Promise<void>;
};

const order = ['prepare', 'persist', 'project'] as const;

export async function runAWIS(binary: string, operations: Operations, version = '1.0.0') {
  // Trusted executable path and a fixed argument. The application DB lives in
  // this process, so the child environment has no application credentials.
  const child = spawn(binary, [version], { env: {}, stdio: ['pipe', 'pipe', 'ignore'] });
  child.stdin.on('error', () => { /* The child can exit before reading a reply. */ });
  const closed = once(child, 'close');
  void closed.catch(() => { /* Also awaited below, even if the pipe closes first. */ });
  const timeout = setTimeout(() => child.kill('SIGKILL'), 20_000);
  const lines = createInterface({ input: child.stdout, crlfDelay: Infinity });
  let step = 0;
  let completion: { ok: true; version: string; workflow_sha256: string } | undefined;
  let operationError: unknown;
  try {
    for await (const line of lines) {
      if (line.length > 1024) throw new Error('oversized AWIS message');
      const message = JSON.parse(line);
      if (!operationError && !completion && step < order.length && message.operation === order[step]) {
        try {
          await operations[order[step++]]();
          child.stdin.write('{"ok":true}\n');
        } catch (error) {
          operationError = error;
          child.stdin.write('{"ok":false}\n');
        }
      } else if (!operationError && !completion && step === order.length && message.ok === true &&
        message.version === version && /^[a-f0-9]{64}$/.test(message.workflow_sha256)) {
        completion = message;
      } else {
        throw new Error('unexpected AWIS message');
      }
    }
    const [code] = await closed;
    if (operationError) throw operationError;
    if (code !== 0 || !completion) throw new Error('AWIS did not complete the selected workflow');
    return completion;
  } finally {
    clearTimeout(timeout);
    child.stdin.end();
    child.kill('SIGKILL');
    await closed.catch(() => {});
  }
}
