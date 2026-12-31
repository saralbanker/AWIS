# AWIS v1.0.0 — Stage 2 Qualification Report & Evidence Package

This directory contains the complete, reproducible report and supporting textual evidence for the **AWIS Stage 2: Independent Workflow Creation and Planning Saturation Campaign**.

- **Exact Tested Revision:** `d2ccfaa04fdc8ce31220edacb2abe7a4c0194d00` (`ops/local-mcp-qualification`)
- **Installed Binary SHA-256:** `81e9acd1c1b86a0b1b2128d0cd5fbe7e711f4e45cb2a8b6ceb31dd2335f80772`
- **Product Milestone:** AWIS v1.0.0 (feature freeze preserved; zero AWIS source modifications)
- **Baseline Workflow:** `B01` (`stage2-b01-document-metadata`, `job-2620250515`) retained as externally established evidence from ChatGPT and independently hash-verified
- **Campaign Scope:** 30 distinct primary workflow designs across 21 business domains (1 retained + 29 newly designed & executed), 9 supported/decomposed alternatives, 47 validation boundary probes, 5 qualification-limit probes, 3 determinism checks, 3 fixed runtime checks, and 5 core DSL layer-contrast checks

## Summary Results

| Metric | Value |
|---|---|
| Primary Workflows Investigated | 30 (1 baseline + 29 new) |
| Primary Qualified (Level 5 — simulated execution) | **16 / 30** (42/42 acceptance cases passed) |
| Primary Expected Unsupported | **14 / 30** (0 unexpected failures) |
| Alternatives Qualified (Level 5) | **9 / 9** (18/18 acceptance cases passed) |
| Total Distinct Qualified Bundles | **25** (24 new + `B01`) |
| Handwritten Application Go Code | **0 lines** |
| Validation Boundary Probes | **47 / 47** matched expectation |
| Determinism / Reproducibility | **3 / 3** identical SHA-256 across all 7 generated files (`B08`, `I06`, `A01/linear-saga`) |
| Fixed Installed Checks | **3 / 3** passed (`workflow`, `concurrency`, `recovery`) |
| Observable Elapsed Time (29 new primaries) | **23.27 s** (165 MCP tool calls; 233,731 req B / 267,229 resp B) |
| Token Telemetry | Actual LLM billed/reasoning token telemetry unavailable; byte-based proxy (`bytes/4`) ≈ **125,240** (proxy only) |

## Package Index

| Path | Contents |
|---|---|
| [`STAGE2_FINAL_REPORT.md`](STAGE2_FINAL_REPORT.md) | Complete campaign report: Executive Summary, Complexity × Length Matrix, 30-Workflow Inventory, Planning Efficiency & Scalability Analysis, Capability Atlas (by layer), Boundary Probes, Diagnostic/Failure Catalogue, Application Implementation Gaps, Stage 3 Recommendations, and Founder Handoff |
| [`dossiers/`](dossiers/) | All 30 individual workflow dossiers ([`B01.md`](dossiers/B01.md)–[`B10.md`](dossiers/B10.md), [`I01.md`](dossiers/I01.md)–[`I10.md`](dossiers/I10.md), [`A01.md`](dossiers/A01.md)–[`A10.md`](dossiers/A10.md)) |
| [`ledger/campaign_manifest.json`](ledger/campaign_manifest.json) | Campaign metadata, environment info, tested revision, binary hash, and artifact index |
| [`ledger/all_30_inventory.csv`](ledger/all_30_inventory.csv) | Complete 30-row CSV measurement ledger (planning, generation, qualification, artifact sizing, bytes, tool calls) |
| [`ledger/ledger.csv`](ledger/ledger.csv) | 29-row local campaign CSV ledger (excludes retained `B01`) |
| [`ledger/analysis.json`](ledger/analysis.json) | Computed capability matrix, medians/ranges by complexity & length, amplification ratios, and extrema |
| [`ledger/baseline_discover.json`](ledger/baseline_discover.json) | Raw `discover` and `qualification_list` output from the installed MCP server |
| [`ledger/records/`](ledger/records/) | 30 per-workflow machine-readable JSON records (`B01.json`–`A10.json`) |
| [`workflows/`](workflows/) | Exact original specifications (`original_spec.json`), Mermaid diagrams (`diagram.mmd`), declarative test suites (`suite.json`), qualification receipts (`receipt.json`), artifact inventories (`artifact_inventory.json`), validation/generation attempt logs (`attempts/`), and supported/decomposed alternatives (`alternatives/`) for all 29 new primary workflows |
| [`probes/probe_results.json`](probes/probe_results.json) | 47 validation boundary probes (`P01`–`P12`, `P18`), 3 determinism regenerations (`P13`), 5 qualification-limit probes (`P14`), 3 fixed runtime checks (`P15`), and version coexistence (`P17`) |
| [`probes/peeled_diagnostics.json`](probes/peeled_diagnostics.json) | Secondary rejection diagnostics verified by peeling back first-error fail-fast masks on multi-constraint specs (`A01`, `A02`, `A04`, `A05`, `A07`) |
| [`probes/dsl_layer/`](probes/dsl_layer/) | Core DSL layer-contrast YAML specs and CLI `awis workflow validate` results (`P16`: 120-step chain, 5-arm fork, alternative merge, 2-step cycle, rich features) |
| [`receipts/campaign-jobs/`](receipts/campaign-jobs/) | Raw `requirements.json`, `result.json`, and `suite.json` for all 28 isolated campaign qualification jobs |
| [`receipts/baseline-B01-job-2620250515/`](receipts/baseline-B01-job-2620250515/) | Raw `requirements.json`, `result.json`, and `suite.json` copied from the retained `B01` baseline job |
| [`scripts/`](scripts/) | Exact Python harness, specs, probe runner, and analysis scripts used to generate this evidence package |
| [`SHA256SUMS`](SHA256SUMS) | SHA-256 checksums for every delivered file in `reports/stage-2/` (excluding `SHA256SUMS` itself) |

## All 30 Dossiers

- **Basic:** [B01](dossiers/B01.md) · [B02](dossiers/B02.md) · [B03](dossiers/B03.md) · [B04](dossiers/B04.md) · [B05](dossiers/B05.md) · [B06](dossiers/B06.md) · [B07](dossiers/B07.md) · [B08](dossiers/B08.md) · [B09](dossiers/B09.md) · [B10](dossiers/B10.md)
- **Intermediate:** [I01](dossiers/I01.md) · [I02](dossiers/I02.md) · [I03](dossiers/I03.md) · [I04](dossiers/I04.md) · [I05](dossiers/I05.md) · [I06](dossiers/I06.md) · [I07](dossiers/I07.md) · [I08](dossiers/I08.md) · [I09](dossiers/I09.md) · [I10](dossiers/I10.md)
- **Advanced:** [A01](dossiers/A01.md) · [A02](dossiers/A02.md) · [A03](dossiers/A03.md) · [A04](dossiers/A04.md) · [A05](dossiers/A05.md) · [A06](dossiers/A06.md) · [A07](dossiers/A07.md) · [A08](dossiers/A08.md) · [A09](dossiers/A09.md) · [A10](dossiers/A10.md)

## Reproduction Instructions

1. Check out revision `d2ccfaa04fdc8ce31220edacb2abe7a4c0194d00` and verify the installed managed `awis` binary (`$HOME/.local/share/awis-mcp/current/awis`).
2. Run the isolated MCP client check:
   ```bash
   PYTHONDONTWRITEBYTECODE=1 python3 reports/stage-2/scripts/mcp_client.py
   ```
3. Run all three phases into a fresh isolated campaign directory (`/mnt/data/projects/AWIS/stage2-campaign/` or adjust `CAMPAIGN_ROOT` in `scripts/mcp_client.py`):
   ```bash
   PYTHONDONTWRITEBYTECODE=1 python3 reports/stage-2/scripts/run_campaign.py all
   ```
4. Run supplementary boundary probes and regenerate reports/dossiers:
   ```bash
   PYTHONDONTWRITEBYTECODE=1 python3 reports/stage-2/scripts/run_probes.py
   PYTHONDONTWRITEBYTECODE=1 python3 reports/stage-2/scripts/analyze_and_report.py
   ```
5. Verify evidence integrity:
   ```bash
   (cd reports/stage-2 && sha256sum -c SHA256SUMS)
   ```

## Delivery Scope & Exclusions

This branch commits **reports and textual evidence only**. Generated Go application bundles, compiled test binaries, SQLite databases, lock files, credentials, and unrelated source changes are intentionally excluded. Note: actual LLM billed/reasoning token counts are not exposed by the execution environment and are reported solely as clearly labelled byte-based proxies.
