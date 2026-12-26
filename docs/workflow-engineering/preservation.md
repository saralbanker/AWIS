# Preservation and reproduction

This checkpoint uses the verified generation tip `332d0a189df36819d00f9f79978c2782af332e9a`. That tip descends from integrated `main` at `7a42ef803db178c8cdb0d3316f354772650aaff5`. Local and remote tips agreed at consolidation. Existing branches and worktrees are preserved. Only the generation architecture packet and the trial tree were untracked in the inspected generation and trial worktrees.

The [safety matrix](evidence/safety/matrix.json) records 71 positive passes and 26 expected negative outcomes. The [corrected results](evidence/corrected/run-summary.json) cover both invoice comparators, 66 invoice cases, 46 policy cases and four pre-mutation recovery witnesses. The [prior integrity receipt](evidence/corrected/integrity.json) covers 15,653 paths. The safety archive checksum and every entry of its extracted payload manifest were checked again during consolidation. The original trial archive was checked against 87 files and the frozen requirements. The historical verifier reports record their own scope and limitations.

Executable controls, frozen requirements and corrected comparator source are in [testdata/workflow-engineering](../../testdata/workflow-engineering). The corrected comparators use a relative module replacement for direct use from this checkout. Two Go files received formatting fixes. Session notes, caches, test binaries, raw databases and provider transcripts are excluded from Git. The historical runners redirect module paths in scratch. Historical proof receipts refer to original tested subjects, with original bytes available in the source archive.

## Local evidence custody

Paths are relative to the preservation workspace root. The archives are available from the workspace custodian. Independent remote artifact hosting has not been established.

| Artifact | Contents | SHA-256 |
| --- | --- | --- |
| `awis-linux-safety-332d0a1.tar.gz` | Historical safety harness, full replay, process witnesses, logs and payload manifest | `76d54f010385d43b59a400a12c285f1de218283ec6ddbb71f26cddbf97b470cb` |
| `awis-unified-architecture/trial-preservation.tar.gz` | Original trial code, generated files, frozen inputs, negative controls and trial records | `a7221ab6fcda0bf82fc0ff631f91e4f2adfa0594c130577857049d18034226a5` |
| `awis-unified-architecture/corrected-experimental-evidence.tar.gz` | Original corrected source, startup probes, application matrices, raw witnesses, receipts and logs | `9ce3434cfe1ceac9be1d6ce87e1745a7a5afcf691f79a3716825e352b07cde32` |
| `AWIS-generation/docs/awis-review/AWIS-founder-review.zip` | Six earlier architecture review documents | `05b8467947772a81ac833a03f73988f22f8b546cf5eb06409e36d9c22d4a66b3` |

## Replay

Use Linux, Go 1.26.5, Git, Bash, GCC and Python 3.11 or later. Supply the root containing the archives above and a complete module cache. The wrapper verifies the input archive checksums and reconstructs the historical layout in a temporary directory. It replays against the pinned generation source, then records new evidence in a new output directory. All application effects are simulated.

```sh
go mod download
bash testdata/workflow-engineering/replay-baselines.sh "$EVIDENCE_ROOT" \
  "$(go env GOMODCACHE)" "$(mktemp -d)/baseline"
```
