import type { Operations } from './driver.js';

export async function runDirect(ops: Operations) {
  await ops.prepare();
  await ops.persist();
  await ops.project();
}
