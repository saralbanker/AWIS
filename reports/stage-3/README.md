# AWIS v1.0.0 — Stage 3 Qualification Report & Evidence Package

This directory contains the complete, reproducible report, measurement ledgers, raw machine-readable receipts, standalone Go stress harness, and supporting analysis for **AWIS Stage 3: Execution Capacity, Stress, Reliability and Deployment Qualification**.

- **Exact Tested Revision:** `d2ccfaa04fdc8ce31220edacb2abe7a4c0194d00` (`ops/local-mcp-qualification`)
- **Installed Binary SHA-256:** `81e9acd1c1b86a0b1b2128d0cd5fbe7e711f4e45cb2a8b6ceb31dd2335f80772`
- **Stage 2 Baseline Commit:** `2a9423f69274f5c1c8c350fa98f61eecdbc13782` (`385/385` checksums verified)
- **Feature Freeze:** Preserved (zero AWIS production source modifications; zero merges/tags/deploys)
- **Total Experiments Executed:** **95** (**93 passed expected**, **2 expected unsupported**, **0 unexpected failures**, **0 blocked**)

## Package Index

| Path | Description |
|---|---|
| [`STAGE3_FINAL_REPORT.md`](STAGE3_FINAL_REPORT.md) | Executive report, all 16 investigation answers, capacity profile, findings, and founder decisions |
| [`CONCURRENCY_AND_BLOCKING_ANALYSIS.md`](CONCURRENCY_AND_BLOCKING_ANALYSIS.md) | Intra vs inter concurrency matrix, scaling curve (`1..1,024`), overlap timelines, HOL blocking, multi-host shared DB race |
| [`RUNTIME_CAPABILITY_ATLAS.md`](RUNTIME_CAPABILITY_ATLAS.md) | Layer-by-layer capability comparison (Authoring · Core DSL · Execution Core · Stress · Recovery) |
| [`FAILURE_AND_RECOVERY_CATALOGUE.md`](FAILURE_AND_RECOVERY_CATALOGUE.md) | Prioritized catalogue (`F-01`–`F-08`) with reproduction, root cause, source locations, and release impact |
| [`REAL_WORLD_ACCEPTANCE_HANDOFF.md`](REAL_WORLD_ACCEPTANCE_HANDOFF.md) | Deployment prerequisites and Stage 4 real-world application acceptance criteria |
| [`dossiers/`](dossiers/) | Individual phase dossiers: [`P1`](dossiers/P1_reproduction.md) · [`P2`](dossiers/P2_sequential.md) · [`P3`](dossiers/P3_concurrency.md) · [`P4`](dossiers/P4_signals.md) · [`P5`](dossiers/P5_failures.md) · [`P6`](dossiers/P6_recovery.md) · [`P7`](dossiers/P7_core_beyond_authoring.md) · [`P8`](dossiers/P8_sustained.md) · [`P9`](dossiers/P9_anomalies.md) |
| [`ledger/`](ledger/) | `all_experiments.csv`, per-phase CSV ledgers, `experiment_manifest.json`, and `planning_and_decisions.json` |
| [`receipts/`](receipts/) | Exact raw JSON receipts for Phases 1–9 |
| [`harness/`](harness/) | Standalone Go stress harness (`go.mod`, `go.sum`, `main.go`, `defs.go`, `stats.go`, `phase2.go`–`phase8.go`) importing public `sdk` + `workflowhost` |
| [`scripts/`](scripts/) | `phase1_repro.py` and `build_stage3_package.py` |
| [`SHA256SUMS`](SHA256SUMS) | SHA-256 checksums for every delivered file in `reports/stage-3/` |

## Reproduction Instructions

1. Check out AWIS revision `d2ccfaa04fdc8ce31220edacb2abe7a4c0194d00` and verify the installed binary SHA-256 (`81e9acd1c1b86a0b1b2128d0cd5fbe7e711f4e45cb2a8b6ceb31dd2335f80772`).
2. Reproduce Phase 1 (requires Stage 2 report checkout & installed `awis` binary):
   ```bash
   PYTHONDONTWRITEBYTECODE=1 python3 reports/stage-3/scripts/phase1_repro.py
   ```
3. Build the standalone Go stress harness (point `replace` in `go.mod` at your checkout of `d2ccfaa`):
   ```bash
   cd reports/stage-3/harness && go build -o /tmp/awis-stage3-harness .
   ```
4. Execute Phases 2–8 into an isolated directory with ample disk space:
   ```bash
   for p in phase2 phase3 phase4 phase5 phase6 phase7; do
     mkdir -p "/tmp/s3/$p" && /tmp/awis-stage3-harness "$p" "/tmp/s3/$p"
   done
   mkdir -p /tmp/s3/phase8
   /tmp/awis-stage3-harness phase8 /tmp/s3/phase8 60
   /tmp/awis-stage3-harness phase8 /tmp/s3/phase8 180
   ```
5. Verify evidence integrity:
   ```bash
   (cd reports/stage-3 && sha256sum -c SHA256SUMS)
   ```

## Delivery Scope & Exclusions

Reports, scripts, harness source, and textual/JSON/CSV evidence only. Compiled binaries, SQLite databases, raw stderr log dumps, credentials, and production source modifications are intentionally excluded. Local run artifacts remain preserved at `/mnt/data/projects/AWIS/stage3-campaign/`.
