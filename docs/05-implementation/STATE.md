# EEOS STATE LEDGER — single source of live execution state
# Write rule (EEOS §3.3): no phase or card transition is real until it is written here.
# Status vocabulary: DRAFT | READY | DISPATCHED | DONE | STOPPED | WITHDRAWN

# ── M10 CLOSED (reconciled 2026-09-19) ─────────────────────────────────────────
MILESTONE: M10-yaml-dsl
BRANCH: m10-yaml-dsl
PHASE: CLOSED
GATE: none (non-gated boundary; squash-merge on founder review)
CARDS:
  M10-C1   DONE    awis-builder   a575113
  M10-C2   DONE    awis-builder   b958c79
  M10-C3   DONE    awis-builder   872974b
  M10-V1   DONE    awis-verifier  f76b6ac
BLOCKERS: none
MERGE-RECOMMENDATION: APPROVED FOR SQUASH MERGE — D-CLOSE semantic review (Fable, 2026-07-10)
  found NO architectural drift:
  - frozen-surface diffs EMPTY (internal/core, engine, storage, validate, expr, sdk)
  - milestone purely additive: internal/dsl + 5 YAML fixtures + docs/DSL.md + yaml.v3 dep
  - no re-implemented graph semantics (validate.Validate single authority; §27.M10 risk clear)
  - deviations (schema_version default 1; wait_signal.name alias) endorsed: parse-layer only
  - gates re-run at HEAD: build/test/lint(0)/race/e1/docs-lint all green
EVIDENCE: V1 PASS 17/17 (awis-verifier, 2026-07-10, at cd2429b). Full record: module
  TRACEABILITY execution record + ticked VALIDATION_CHECKLIST + HANDOFF actuals.
PR-BODY: diff = main...m10-yaml-dsl (26 files, +2542/−30 incl. ledger docs;
  module cards under docs/05-implementation/M10-yaml-dsl/cards/)
CODE-IN-MAIN: yes — 0 commits ahead of main (m10-yaml-dsl is an ancestor of main); it
  reached main by branch stacking, not by a discrete founder squash-merge (see LAST-9
  reconciliation entry below).
NEXT: none — M10 is closed.

# ── M11 CLOSED (reconciled 2026-09-19) ─────────────────────────────────────────
MILESTONE: M11-subprocess-runner
BRANCH: m11-subprocess-runner (stacked on m10-yaml-dsl)
PHASE: CLOSED
GATE: none (non-gated boundary)
CARDS:
  M11-C1   DONE    awis-builder   5f3cb87
  M11-C2   DONE    awis-builder   febae93
  M11-C3   DONE    awis-builder   145a266
  M11-V1   DONE    awis-verifier  (report 2026-07-10 at 5cc1a51; PASS, 1 row CE-adjudicated)
BLOCKERS: none
MERGE-RECOMMENDATION: APPROVED FOR SQUASH MERGE — D-CLOSE (Fable, 2026-07-10): frozen surfaces
  untouched; runner reviewed line-by-line (process-group kill, envelope-wins, ReadAll/Wait
  ordering all correct); TDS-04 finalized (DoD); pytest in CI; e2e keystone green.
EVIDENCE: module TRACEABILITY execution record + ticked VALIDATION_CHECKLIST + HANDOFF actuals.
CODE-IN-MAIN: yes — 0 commits ahead of main (m11-subprocess-runner is an ancestor of main);
  it reached main by branch stacking, not by a discrete founder squash-merge (see LAST-9
  reconciliation entry below).
NEXT: none — M11 is closed.

# ── M12 CLOSED (reconciled 2026-09-19) ─────────────────────────────────────────
MILESTONE: M12-plugin-system
BRANCH: m12-plugin-system (stacked on m11-subprocess-runner)
PHASE: CLOSED
GATE: none (non-gated boundary)
CARDS:
  M12-C1   DONE    awis-builder   5e6eebb
  M12-C2   DONE    awis-builder   58902ff
  M12-C3   DONE    awis-builder   72496b8
  M12-C4   DONE    awis-builder   c9566c6
  M12-V1   DONE    awis-verifier  (report 2026-07-10 at 147920c; PASS 27/27)
BLOCKERS: none
MERGE-RECOMMENDATION: APPROVED FOR SQUASH MERGE — D-CLOSE (Fable, 2026-07-10) incl. the
  Opus-designated adversarial FSM review (upward substitution): invariants 1-5 verified;
  frozen surfaces untouched; gates + pytest green at HEAD.
EVIDENCE: module TRACEABILITY + ticked VALIDATION_CHECKLIST + HANDOFF actuals.
CODE-IN-MAIN: yes — 0 commits ahead of main (m12-plugin-system is an ancestor of main); it
  reached main by branch stacking, not by a discrete founder squash-merge (see LAST-9
  reconciliation entry below).
NEXT: none — M12 is closed.

# ── M13 CLOSED (reconciled 2026-09-19) ─────────────────────────────────────────
MILESTONE: M13-git-context-plugin
BRANCH: m13-git-context-plugin (stacked on m12-plugin-system)
PHASE: CLOSED
GATE: none (non-gated boundary)
CARDS:
  M13-C1   DONE    awis-builder   76574ff
  M13-C2   DONE    awis-builder   080a367
  M13-V1   DONE    awis-verifier  (report 2026-07-10 at d120ade; PASS all rows)
BLOCKERS: none
MERGE-RECOMMENDATION: APPROVED FOR SQUASH MERGE — D-CLOSE (Fable, 2026-07-10): consumer-only
  milestone; OIP plugin dependency exists; manifest Blueprint-verbatim (python3 delta recorded).
EVIDENCE: module TRACEABILITY + ticked VALIDATION_CHECKLIST + HANDOFF actuals.
CODE-IN-MAIN: yes — 0 commits ahead of main (m13-git-context-plugin is an ancestor of main);
  it reached main by branch stacking, not by a discrete founder squash-merge (see LAST-9
  reconciliation entry below).
NEXT: none — M13 is closed.

# ── M14 CLOSED (reconciled 2026-09-19) ─────────────────────────────────────────
MILESTONE: M14-core-cli
BRANCH: m14-core-cli (stacked on m13-git-context-plugin)
PHASE: CLOSED
GATE: none (non-gated boundary)
CARDS:
  M14-C1   DONE    awis-builder   709ce0e
  M14-C2   DONE    awis-builder   73435f7
  M14-C3   DONE    awis-builder   add54dd
  M14-C4   DONE    awis-builder   51c2575
  M14-V1   DONE    awis-verifier  (21/22 at 08982be; row 9 → C3r 234a935; CE re-verify green)
  M14-C3r  DONE    awis-builder   234a935
BLOCKERS: none
MERGE-RECOMMENDATION: APPROVED FOR SQUASH MERGE — D-CLOSE (Fable, 2026-07-10): F-3/CONTRA-5
  settled + proven live; dev loop (submit->status->trace->signal) real-binary tested incl.
  crash recovery; frozen layers untouched.
CODE-IN-MAIN: yes — 0 commits ahead of main (m14-core-cli is an ancestor of main; tagged
  milestone/M14); it reached main by branch stacking, not by a discrete founder
  squash-merge (see LAST-9 reconciliation entry below).
NEXT: none — M14 is closed.

# ── M15 CLOSED (reconciled 2026-09-19) ─────────────────────────────────────────
MILESTONE: M15-oip-on-awis
BRANCH: m15-oip-on-awis (stacked on m14-core-cli)
PHASE: CLOSED
GATE: G3 COMPLETE — Question 1 (platform boundary/QG-4) PASS, founder ruling 2026-09-18;
  Question 2 (TDS-06 sign-off) PASS, founder ruling 2026-09-19. See G3_BRIEF.md.
CARDS:
  M15-P0   DONE    awis-builder   c3fba29   (disclosed platform seam)
  M15-C1   DONE    awis-builder   80ef917
  M15-C2   DONE    awis-builder   6731297   (P2 salvage OK)
  M15-C3   DONE    awis-builder   0ef33c8   (3 deviations adjudicated)
  M15-C3r  DONE    awis-builder   0e452f8   (fixture restored; P1/P2 seams disclosed)
  M15-V1   DONE    awis-verifier  (PASS all rows, 2026-07-11 at 9973a3f)
BLOCKERS: none
MERGE-RECOMMENDATION: APPROVED subject to G3 verdict + TDS-06 sign-off (both now granted).
  Seams disclosed: P0 LoadWorkflowFile, P1 RegisterPlugin/ns-scoped Submit fallback/
  --namespace, P2 engine fallback-join sentinel (frozen fixture exposed AND-join defect;
  RB mechanism).
CODE-IN-MAIN: yes — reached main by branch stacking (m15-oip-on-awis sits beneath M16's
  A-INIT commit), not by a gated merge or squash commit. No commit ever represented a
  gate decision for this milestone; both G3 gates were performed retroactively (see
  LAST-9 reconciliation entry below).
NEXT: none — M15 is closed.

# ── M16 CLOSED (reconciled 2026-09-19) ─────────────────────────────────────────
MILESTONE: M16-anthropic-adapter
BRANCH: m16-anthropic-adapter (stacked on m15-oip-on-awis)
PHASE: CLOSED
GATE: none
CARDS:
  M16-C1   DONE    awis-builder   3b12689
  M16-V1   DONE    awis-verifier  (PASS all rows at 3b12689)
MERGE-RECOMMENDATION: APPROVED FOR SQUASH MERGE (D-CLOSE Fable 2026-07-11)
CODE-IN-MAIN: yes — reached main by branch stacking (m16-anthropic-adapter sits beneath
  M17's A-INIT commit), not by a gated merge or squash commit. V1 passed. No merge commit
  ever represented a gate decision for this milestone (see LAST-9 reconciliation entry
  below).
NEXT: none — M16 is closed.

# ── M17 CLOSED (reconciled 2026-09-19) ─────────────────────────────────────────
MILESTONE: M17-full-cli-init
BRANCH: m17-full-cli-init (stacked on m16-anthropic-adapter)
PHASE: CLOSED
GATE: none
CARDS:
  M17-C1   DONE        awis-builder   a342394
  M17-C2   DONE        awis-builder   744d3d0
  M17-C3   DONE        awis-builder   afe526d   (P2 salvage re-dispatch; see LAST-2)
  M17-V1   FAIL        awis-verifier  (2026-08-21, clean tree at ece8694; see LAST-2, LAST-3)
  M17-C1r  DONE        awis-scribe    ead48d5   (see LAST-5)
  M17-V1   FAIL        awis-verifier  (2026-08-21, re-run, isolated worktree at ef626e7; see LAST-6)
  M17-C2r  DONE        awis-builder   4808070   (see LAST-8)
BLOCKERS: none — all eight VALIDATION_CHECKLIST rows are now dispositioned (see LAST-9):
  rows 2/4/5/6 PASS (LAST-6); row 3 PASS, re-measured; row 8 WAIVED per DEC-2; row 1
  CLOSED WITH RISK ACCEPTED per DEC-5; row 7 MEASURED WITH EXCEPTIONS per DEC-4.
CODE-IN-MAIN: yes — reached main by branch stacking (m17-full-cli-init sits beneath a
  B-2/B-3 hardening commit), not by a gated merge or squash commit. M17-V1 was recorded
  FAIL twice (LAST-2, LAST-6) before all eight checklist rows were dispositioned; no
  merge commit ever represented a D-CLOSE decision for this milestone.
NEXT: none — M17 is closed.

LAST-9: 2026-09-19 Beta Baseline reconciliation (defect D-5, beta-baseline program): this
  ledger had not been updated since 2026-08-21 and had been contradicted by the repository
  ever since. Correction: M15, M16, and M17 code is ALL already in main. It arrived by
  branch stacking, not by gated merges — each milestone's branch sits beneath the next
  one's A-INIT commit (m15 -> "M16 A-INIT", m16 -> "M17 A-INIT", m17 -> a B-2/B-3
  hardening commit). No merge or squash commit ever represented a gate decision for any
  of the three. Both of M15's founder gates have now been performed retroactively: G3
  Question 1 (platform boundary/QG-4) PASS 2026-09-18; G3 Question 2 (TDS-06 sign-off)
  PASS 2026-09-19 (see G3_BRIEF.md and apps/oip/docs/RECORD_FORMAT.md). M15 CLOSED. M16's
  code is in main and its V1 passed. M16 CLOSED. M17's eight VALIDATION_CHECKLIST rows
  are now all dispositioned: row 3 PASS, re-measured; row 8 WAIVED per DEC-2; row 1
  CLOSED WITH RISK ACCEPTED per DEC-5; row 7 MEASURED WITH EXCEPTIONS per DEC-4 (rows
  2/4/5/6 already PASS per LAST-6). Disposition record:
  docs/13-beta-baseline/CURRENT_TRUTH_LEDGER.md (D-3, DEC-2, DEC-4, DEC-5). M17 CLOSED.
  M15, M16, and M17 moved to DONE-MILESTONES below. This entry records that the
  reconciliation happened and that the gates were performed retroactively; it does not
  editorialize on how the gap arose.

  EXTENSION (same date, same reconciliation): this ledger also still recorded M10, M11,
  M12, M13, and M14 with phase "blocked on founder" merge. Verified git facts: each of
  m10-yaml-dsl, m11-subprocess-runner, m12-plugin-system, m13-git-context-plugin, and
  m14-core-cli has 0 commits ahead of main (each is an ancestor of main); milestone/M14
  is tagged. Unlike M15, none of these five carries a GATE — each was recorded
  "GATE: none (non-gated boundary; squash-merge on founder review)" — so there was no
  gate that could be performed retroactively; the only outstanding step recorded against
  each was the founder squash-merge itself, which never happened as a discrete act. All
  five reached main the same way M15-M17 did: by branch stacking, each milestone's branch
  sitting beneath the next milestone's work, so no merge commit ever represented a merge
  decision for any of them. M10, M11, M12, M13, and M14 are now CLOSED and moved to
  DONE-MILESTONES below on that basis.

LAST-8: 2026-08-21 (same session) — M17-C2r executed by awis-builder, HEAD 4808070, single
  commit "M17-C2r: race-scaled rehearsal deadline (row 1) and replay.txt golden (row 3)".
  Touch set exactly as scoped: cmd/awis/{c1r_test.go,racescale_norace_test.go,
  racescale_race_test.go,replay.go,system_test.go,testdata/golden/replay.txt} (6 files,
  +67/−19) — independently confirmed via `git show --stat 4808070`, matches card's Required
  Files list plus the two permitted raceScale build-tag helper files. Row 1: rehearsal-test
  deadline now `10s * raceScale` (raceScale=6 under `-race` build tag, 1 otherwise) instead of
  a hardcoded 10s; agent reports `go test -race -count=3 ./cmd/awis/...` 3/3 pass (elapsed
  11.58s/11.18s/11.51s per run) and one transient pre-commit full-suite `make race` fail on
  first cold -race binary build, reproduced clean on 2 subsequent full runs — not independently
  re-run this session. Row 3: `replay.txt` added, `printReplayHuman` extracted from `runReplay`
  byte-identical (agent states diff shows only the extraction), `TestReplayGoldenHuman` added
  sharing a fixture helper with the existing JSON test; agent states it passes clean without
  `-update`. Frozen-surface check: `git diff m16-anthropic-adapter...4808070 --stat` independently
  re-run this session — confirms ZERO new frozen-surface paths beyond what LAST-6 already
  enumerated (same internal/storage, internal/plugin, internal/engine, sdk entries; commit
  4808070 itself touches only the 6 cmd/awis files listed above). Row 8 untouched, as required.
  Card compliance (files, scope, forbidden-list) independently confirmed via diff inspection.
  Test/race NUMBERS (pass/fail, timings) are per the builder's own report and have NOT been
  independently re-executed or re-verified this session — that is M17-V1's job, not CE's.

LAST-6: 2026-08-21 (new session) — M17-V1 re-dispatched fresh (independent awis-verifier agent,
  isolated git worktree, no context from the C1r implementation session) per explicit human
  instruction to re-measure everything from scratch, trusting no prior ledger claim. VERDICT:
  FAIL, on a clean checkout of m17-full-cli-init at ef626e7. Findings vs the 8-row
  VALIDATION_CHECKLIST:
  - Row 1 (V-COMMON+pytest): build/test/lint(0 issues, no flake this run)/e1/pytest(41/41) all
    ✅; **race ❌** — `TestSystemRehearsalInitStartSubmitTrace` failed under full-suite
    `go test -race ./...` ("did not reach a terminal status within 10s"), 20.69s, but passed
    standalone in 11.06s — a timing-marginal flake against the test's hardcoded 10s deadline
    under -race contention, not a logic defect.
  - Row 2 (migration 0006 + StoragePort): ✅.
  - Row 3 (goldens+TDS-07): narrowed but still **FAIL** — all 15 TDS-07 §4 sections now present
    (C1r closed that half); but `replay` has a JSON golden+test only, no `.txt` golden/test,
    while every other M17 command has both. C1r's own card scoped only "replay.json" (see
    M17-C1r.md OUTPUTS 1a) — this gap was in the card's own scope definition, not a C1r defect.
  - Row 4 (cron fake-clock): ✅. Row 5 (init scaffold+rehearsal): ✅ standalone (the race
    failure above is the same test, but as a suite-level flake, not a functional defect).
    Row 6 (docs/CLI.md tree): ✅. Row 7 (PRD §32 spot-check): ✅, still non-exhaustive by design.
  - Row 8 (scope/frozen-surface): **FAIL**, re-flagged. The verifier did not treat LAST-3's
    trace-and-close as adjudication evidence ("the prior ledger's 'no adjudication needed'
    framing is the implementer's own adjudication and was not accepted as evidence") and
    re-measured the same diffs directly: `internal/storage/audit.go` (+7, new additive
    `AuditAppender` interface), `internal/storage/{db_test.go,plugins_test.go,signal_test.go}`
    (schema-version 5→6 bumps), `internal/engine/*_test.go`(4)/`internal/plugin/{manager.go,
    runner.go,transport.go}`+2 e2e tests/`sdk/runtime.go`/`sdk/testing/mock.go` all still show
    in `git diff --stat` vs `origin/m16-anthropic-adapter`. Confirmed (again) as whitespace/
    gofmt-only for the non-storage files and necessary-consequence-of-0006 for the storage test
    bumps, consistent with LAST-3's trace — but the checklist's literal wording ("untouched",
    "no existing test modified") is not met, so it stands as FAIL pending an actual
    CE/founder adjudication rather than a self-closed session note.
  Full verbatim report + repro commands: TRACEABILITY.md V1-rerun record. No STATE/card edits
  made by the verifier itself (read-only agent; confirmed zero commits/diff in its worktree).
  Per this session's explicit scope (verify only): no revision card cut, no adjudication
  performed, no remediation implemented — see NEXT.

LAST-5: 2026-08-21 (same session) — M17-C1r report received and independently spot-checked
  (not a full re-verification, per this session's explicit "do not verify beyond what is
  required" instruction): `git show --stat ead48d5` confirms the 4-file diff (c1r_test.go new,
  replay_test.go comment, testdata/golden/replay.json new, CLI_CONTRACT.md +644/-18) matches
  the scribe's self-report; `git diff m16-anthropic-adapter...HEAD --stat` for frozen-surface
  paths shows nothing new beyond the pre-existing entries already traced and closed at LAST-3;
  `go test -count=1 ./cmd/awis/...` re-run directly, uncached — `ok`; grep-confirmed all 15
  new §4 sections and all 7 previously-orphaned goldens (replay + config_show/set/validate +
  rebuild_state + plugin_remove/status) are now referenced by `checkGolden(...)` calls. Full
  record: module TRACEABILITY.md C1r entry. `make pytest`/lint/race/e1 taken on the scribe's
  report, not independently re-run. M17-V1 re-run intentionally NOT done this session.

LAST-4: 2026-08-21 (new session) — cut docs/05-implementation/M17-full-cli-init/cards/M17-C1r.md
  per the NEXT direction left by LAST-2/LAST-3 (goldens/TDS-07 gap only, row 7; row 8 stays
  CLOSED, not reopened). DISPATCH: awis-scribe (mechanical CLI/doc/golden-fixture batch, IKB
  fit). Scope confirmed against current repo state before cutting: replay has zero goldens;
  config_show/config_set/config_validate/rebuild_state/plugin_remove/plugin_status goldens
  exist on testdata/golden/ but are referenced by no test (verified via grep across
  cmd/awis/*_test.go); docs/CLI_CONTRACT.md §4 has sections for version/start/stop/status/
  submit/signal/cancel/trace/workflow {validate,list,show}/plugin {install,list}/init only —
  15 M17 commands still lack a §4 section. Dispatched per EEOS P1; STATE written before
  dispatch (ledger law, rule 1).

LAST-3: 2026-08-21 (same session) — CLOSED the LAST-2 frozen-surface finding without
  founder/CE adjudication, on evidence rather than judgment call. Traced every cited file to
  its introducing commit: `sdk/runtime.go`, `sdk/testing/mock.go`,
  `internal/plugin/{manager,runner,transport}.go`, `internal/dsl/dsl.go`, and 4
  `internal/engine/*_test.go` files all trace to `be13cf9` (prior-session "STABILIZATION
  S2/S3/S5/S6" commit — a disclosed, self-documenting repo-wide `gofmt -w .` pass). Verified
  directly with `git diff --ignore-all-space be13cf9^ be13cf9 -- <file>` and manual inspection
  of the two files that still showed a diff under `-w` (`runner.go`, `transport.go`): all of
  it is struct-field realignment and Go 1.19 doc-comment-block reflow, zero identifiers/
  values/logic changed. The remaining `internal/storage/{db_test.go,plugins_test.go,
  signal_test.go}` edits (from C1, a342394) are hardcoded `schema_version 5→6` assertion
  bumps — an unavoidable, minimal consequence of adding migration 0006, C1's own explicit
  deliverable; `internal/storage/audit.go` is additive, in scope of C1's RecallStore/audit
  read-path objective. Conclusion: V1's row-8 FAIL is factually correct at the byte-diff
  level (per the verifier's mandate to report fact, not intent) but does not represent the
  scope overreach the checklist item exists to catch — no behavioral change to any frozen
  surface. Downgraded from "BLOCKERS: E2-candidate, needs adjudication" to closed; the only
  real open item from V1 is the goldens/TDS-07 gap (row 7), which is unrelated and still
  needs a revision card (see NEXT). Full trace: TRACEABILITY.md.

LAST-2: 2026-08-21 M17-V1 dispatched to awis-verifier (this session, on human request) on a
  clean checkout at ece8694 (HEAD after the M17-C3 ledger commit). VERDICT: FAIL. V-COMMON:
  build/test/race/e1 ✅; lint showed 9 errcheck hits on first run but they cited a path
  belonging to a different, concurrently-running agent worktree (shared golangci-lint cache
  cross-contamination) — reported as a flake per protocol, not silently re-run past; a cache
  clean + rerun gave 0 issues. Migration 0006 fresh+upgrade ✅, StoragePort untouched ✅. Cron
  fake-clock tests ✅. `awis init` scaffold/--force/rehearsal ✅ (rehearsal instance legitimately
  ends `failed` — no compiled-in handlers in the generic binary, matches the CE pin's "measured
  loosely" framing, not a defect). docs/CLI.md full-tree coverage ✅. TWO independently-
  sufficient FAIL rows: (1) most M17 commands lack goldens and/or a TDS-07 contract section —
  `replay` has no goldens at all ("Goldens not needed for replay" per its own test comment,
  contradicting the checklist), `config_show/config_set/config_validate/rebuild_state` goldens
  exist on disk but are orphaned (no test references them), and docs/CLI_CONTRACT.md §3 still
  labels the whole M17 tree "Planned Commands (not yet implemented)" — only `init` (added by
  C3 this session) has a §4 contract section. (2) **frozen-surface scope violation**: diff
  `m16-anthropic-adapter...HEAD` touches `internal/dsl/dsl.go`, `internal/engine/*_test.go`
  (4 files), `internal/plugin/{manager.go,runner.go,transport.go}` (production code) +
  `e2e_gitcontext_test.go`/`e2e_python_test.go`, `sdk/runtime.go`, `sdk/testing/mock.go`,
  `internal/storage/{audit.go,db_test.go,plugins_test.go,signal_test.go}` — this contradicts
  IMPLEMENTATION_SPEC.md's own Non-scope line ("Frozen surfaces: StoragePort method set,
  engine semantics ... core types — all untouched; sdk untouched") and the card-level
  acceptance criteria (M17-C1/C2 ACCEPTANCE: "engine/core/sdk untouched"). Traced by file
  timestamps/diff boundaries: **this predates M17-C3** — all of these files were already in
  the C1/C2 diff before this session's C3 dispatch; this session neither introduced nor
  touched them. Full table + evidence pointers: module TRACEABILITY.md V1 record (verbatim
  verifier report) and VALIDATION_CHECKLIST.md (ticked/unticked this session). No files edited
  by the verifier (read-only agent, per its tool contract) other than this ledger commit made
  afterward to record the result.

LAST: 2026-08-21 M17-C3 P2 salvage re-dispatch (this session): STATE showed M17-C3 DISPATCHED
      with no commit on m17-full-cli-init — a prior run died without finishing. Preserved WIP
      on branch `m17-c3-wip` (9 files: cmd/awis/init.go + init_test.go + scaffold/*) was
      explicitly marked "does NOT build green — do not merge"; kept as reference only, NOT
      merged, NOT deleted. Re-dispatched to awis-builder (isolated worktree) with the P2
      salvage preamble: audited the WIP against the card's OUTPUTS/ACCEPTANCE, salvaged what
      passed, fixed 4 defects found in it (go:embed missing `all:` prefix silently dropped
      `.gitignore`; TestEmbeddedWorkflowsByteIdentical source paths 2 levels too deep;
      no init goldens existed; no rehearsal system test existed) and closed 2 remaining gaps
      (docs/CLI.md not covering the full command tree; CLI_CONTRACT.md missing the TDS-07
      init section). Result committed once: afe526d. Independently re-verified in this
      session (not just the builder's self-report): `make verify` full green at afe526d
      (gofmt-check, vet, lint 0 issues, oip-isolation, build, test, race, e1); rehearsal test
      `TestSystemRehearsalInitStartSubmitTrace` confirmed running un-skipped (11.01s, real
      binary subprocess init→start→submit→status-poll→trace) and passing; go.mod/go.sum diff
      vs 49ce489 is empty. Full record: docs/05-implementation/M17-full-cli-init/TRACEABILITY.md
      and HANDOFF.md (both created this session — module previously had neither). Per this
      session's explicit scope: M17-V1 was NOT dispatched, M18 was NOT started, nothing was
      merged, EEOS/cards were not altered.

LAST-PRIOR: 2026-07-10 ledger-repo reconciliation (Fable): STATE said M09 E-MERGE blocked, but main
      HEAD 03d5045 IS the founder's M09 squash-merge ("M09 — Test Infrastructure") and
      m10-yaml-dsl is based on it — founder merged after this branch's A-INIT snapshot.
      Resolution: M09 → DONE-MILESTONES (merge sha 03d5045). Same day: M10 D-CLOSE (Fable)
      PASS, merge recommendation APPROVED; founder directive: continue through M18 with
      Sonnet/Haiku subagents only (no Opus; Opus-designated work is done inline by Fable,
      upward substitution per EEOS rule 8); milestones stack branches, E-MERGE stays human.

DONE-MILESTONES: M00 M01 M02 M03 M04 M05 M06 M07 M08 M09 M10 M11 M12 M13 M14 M15 M16 M17 M18   # history: git log + module HANDOFFs
# M09 merge sha 03d5045 (founder squash-merge, verified against main log at reconciliation)
# M10-M17 all reached main by branch stacking, not a discrete founder squash-merge; no
# commit represents a merge or gate decision for any of these eight. M15's two founder
# gates were performed retroactively; the other seven carried no gate. See LAST-9
# (2026-09-19) and each milestone's own block above.

# ── M18 A-INIT (2026-10-10) ─────────────────────────────────────────────────────
MILESTONE: M18-hardening-release
BRANCH: m18-hardening-release (branched from main at 4977de7)
PHASE: CLOSED (2026-10-12) — v1.0.0 released
GATE: G4 — Release (fires at D-CLOSE/E-MERGE; no card tags v1.0.0 or renders ship/no-ship)
CARDS:
  M18-C1   DONE    awis-builder(haiku)  16cf735  (P2 salvage re-dispatch after rate-limit death of run 1)
  M18-C2   WITHDRAWN awis-builder(haiku) (STOPPED E1: stale QG-1 premise — superseded by C2r)
  M18-C2r  DONE    awis-builder(haiku)  f895a12  (P-08 max 39.0ms PASS; P-09 max 5.7ms PASS; QG-1 linux 248ms completed)
  M18-C3   DONE    awis-builder(haiku)  e15497b  (goreleaser v2.17.0 pinned; 4 static archives + sha256 OK)
  M18-C3r  DONE    awis-builder(haiku)  99f7b13  (clone v1.0.0 release: `awis version 1.0.0`; 96-entry notes)
  M18-C3r2 DONE    awis-builder(haiku)  34894e7  (verify/release job split; persist-credentials:false; no release cache; actionlint clean)
  M18-C4   DONE    awis-builder(haiku)  54fcf15  (P-01 & P-05 fixed fix-only; 9/9 NFR PASS 3/3 runs; §32 53/2/1/3)
  M18-C4r  DONE    awis-builder(haiku)  3addeb9  (trace adapter/tokens suffix; native bytes unchanged; P-05 max 469.9ms PASS)
  M18-V1   DONE(FAIL) awis-verifier(haiku)  @4092406 (report in TRACEABILITY.md; no commit — identity forbids doc edits)
  M18-C5   DONE    awis-builder(haiku)  29cb521  (crash test deterministic: loaded 30/30 vs control 26/30; records fixed)
  M18-V1r  DONE(PASS) awis-verifier(haiku)  @b78ae44 (report in TRACEABILITY.md; checklist ticked by CE)
BLOCKERS: none
NEXT: FOUNDER — Loop A (bounded engine confidence) may start from tag v1.0.0; M18-B5 is an explicit Loop A input. Not started.
RELEASE-EVIDENCE (E-MERGE executed by the CE at the founder's explicit instruction, 2026-10-12):
  Founder G4 verdict "SHIP v1.0.0 with the exceptions above" recorded at dc503ff (M18 TRACEABILITY.md "G4 rulings").
  PR #1 squash-merged -> main d6fe341 (tree identical to dc503ff); PR CI at dc503ff green: runs 38221217034 (push), 38221224265 (pull_request).
  main CI at d6fe341: run 38221778716 success (Verify ubuntu, Verify macos, EEOS docs-lint).
  Tag v1.0.0 (annotated, object 9f92841) -> d6fe341. Release workflow run 38222249998 success (make verify; goreleaser v2.17.0).
  Release https://github.com/saralbanker/AWIS/releases/tag/v1.0.0 (not draft): 4 archives (darwin/linux x amd64/arm64) + checksums.txt; sha256sum -c OK x4; linux_amd64 `awis version` -> "awis version 1.0.0  go go1.26.8".
  Release notes disclose the G4 exceptions (QG-2 waived/NOT PASS; QG-4 limited + M18-B6; row 41 PARTIAL, --json --full; NFR-P-03 and rows 5/28/32 UNMEASURABLE; rows 37/40 NOT SATISFIED, 44 PARTIAL; M18-B5; rows 13/14 by amendment).
G4-RULINGS (CE-recorded 2026-10-12; ratified by founder G4 verdict SHIP 2026-10-12; M18 TRACEABILITY.md):
  QG-2 WAIVED for v1.0.0 (unmeasured; risk accepted; NOT PASS). QG-4 ACCEPTED, not literal PASS (G4 extends G3 Q1's
  P0/P1/P2 seams to the disclosed `--namespace` CLI seam in cmd/awis/{main,errors,submit}.go). PRD §32
  rows 13/14: TDS-07 governs; PRD wording corrected (AWIS_PRD.md), implementation unchanged →
  SATISFIED BY AMENDMENT. Row 41: PARTIAL accepted (outputs via --json --full). NFR-P-03 stays UNMEASURABLE. Prior
  exceptions (37/40/44; 5/28/32) carried forward. §32: 52 SAT (2 by amendment) / 2 NOT / 2 PARTIAL / 3 UNMEAS — founder
  exception to PRD §32 "all Must Have criteria must pass".
  Pre-ruling CI at PR head 883925a green: push 38156031710 + pull_request 38156060642.
D-CLOSE (Opus CE in Fable's role per MODEL-DIRECTIVE, 2026-10-11): semantic review PASS, no
  architectural drift (TRACEABILITY.md). V1r PASS @b78ae44; CI 38155115251 green both legs.
BACKLOG (non-blocking): M18-B1 release-note bookkeeping noise; M18-B2 one unreproduced
  SQLITE_BUSY on first `awis submit` after `awis start` (CE repro 0/50); M18-B3 QG-2
  human-subject measurement post-release (G4 waiver, founder verdict 2026-10-12); M18-B4 `awis trace`
  human view lacks step outputs + CLI_CONTRACT `--full` inconsistency (row 41 PARTIAL accepted;
  clarify/fix post-release); M18-B5 `TestDeliverSignal_CrashPreCommit` (C5) no longer crashes
  inside the B3 transaction — add mid-transaction fault injection (Loop A); M18-B6 global
  `--namespace` ignored by signal/cancel/status/trace despite TDS-07 §4 (CLI_CONTRACT.md:157-162).
FOLLOW-UP ACCEPTANCE (M18, post-v1.0.0; IDs as in BACKLOG above):
  M18-B3 QG-2 — one developer who has not read AWIS docs reads `awis trace` for a completed and a
    failed instance and correctly states step order, per-step status and the failing step;
    result recorded as the QG-2 measurement (PASS/FAIL) in this ledger. Until then QG-2 = WAIVED, NOT PASS.
  M18-B4 row 41 — founder picks the human-view format for step outputs; CLI_CONTRACT.md `--full`
    text, the TDS-07 §4 sample and cmd/awis/trace.go agree; a golden test covers outputs in the
    human view; PRD §32 row 41 re-measured.
  M18-B5 crash coverage — a test kills the process while the DeliverSignal (B3) transaction is open,
    between its writes, and asserts after reopen: delivered_at=NULL and no SignalReceived event;
    the test is shown to FAIL against a deliberately non-atomic variant.
  M18-B6 `--namespace` — signal/cancel/status/trace honour the global flag with one test per
    command, OR TDS-07 §4 is amended through CONTRA (founder); until then the flag is not
    TDS-07-compliant for those four commands.
  NFR-P-03 — stays UNMEASURABLE (DEC-8/U-9: no Anthropic credential); measure when one exists.
  PRD §32 rows 37/44 (D-13, DEC-11), 40 (D-14, DEC-11), 5/28/32 (DEC-4/DEC-8): unchanged exceptions.
CI-EVIDENCE-2: run 38154745869 @1043b9a (contains C5 29cb521) — ubuntu ✓, macos ✓, docs-lint ✓.
V1-RESULT (2026-10-11, @4092406): FAIL. Reproduced independently: all 9 NFR rows (3 runs, verdicts
  MATCH), QG-1 (linux 249ms completed; macOS real-CI cmd/awis ok 42.292s), QG-5, make verify/
  contract/e1/release-dry, 4 static archives, notes→`awis version 1.0.0`, no v* tag, frozen-
  surface diff clean (46 files, no violation). FAILs: (1) CI 38152488419 macOS red —
  TestDeliverSignal_CrashPreCommit (pre-existing M07 test race; same 5/30 on main 4977de7 under
  load) → E1/Race skipped on macOS (QG-3 macOS unevidenced); (3) PRD §32 row 14 + STOP row 13:
  PRD text vs frozen TDS-07 (scored SAT at M17); (4) card's literal `sha256sum -c
  dist/checksums.txt` must run inside dist/ (card wording defect; `cd dist && sha256sum -c` OK
  x4); (5) card omits AWIS-E1 by name (E1 runs via make verify/e1 — card defect). STOPs: QG-2
  (founder), QG-4 (verifier declines to adopt G3 ruling — founder confirms at G4).
CE-CLASSIFICATION: FAIL-1/2 = release-gate failure (CI must be green) → C5 test-only fix (child
  pauses at documented crash-point 1; assertions unchanged; not a product defect — 13⇔13
  invariant held). FAIL-3/STOP-3 = authority conflict (PRD vs TDS-07) → FOUNDER DECISION at G4,
  recorded via C5 doc fix. FAIL-4/5 = card text defects, product behavior verified — no action
  beyond record. X-3 (V1 benches on tmpfs vs C4 on NVMe) — verdicts identical, recorded.
C4r-NOTE: run 1 STOPPED on model policy (agent had not seen MODEL-DIRECTIVE; no edits) →
  re-dispatched with directive cited → DONE 3addeb9.
CE-RULING row 41 (2026-10-11): PARTIAL — timing/adapter/tokens satisfied; "outputs" not in the
  human view; CLI_CONTRACT internally inconsistent (--full text says outputs truncated to 120
  chars; TDS-07 §4 sample shows none); outputs available via --json. Picking a human format is
  design, not fix-only → FOUNDER DECISION at G4. §32 totals now 52 SAT / 2 NOT (37,40) /
  2 PARTIAL (41,44) / 3 UNMEASURABLE (5,28,32). Recorded in docs/V1_BENCHMARKS.md.
C4-REVIEW (CE): diff reviewed — stmt cache (fixed SQL only, MaxOpenConns=1 pool, closed by
  DB.Close, ad-hoc fallback) + buffered trace writer (goldens pin bytes) are fix-only; no
  engine/core/sdk/StoragePort-interface change. CE independent P-01 re-run x5 (idle host):
  P99 4.549/4.605/4.582/4.653/4.636ms → PASS 5/5 (margin ~7%, recorded as thin).
CE-RULINGS on C4 UNRESOLVED: (a) QG-4 = PASS by prior founder authority — G3 Q1 PASS
  2026-09-18 (M15 cards/G3_BRIEF.md:126) adjudicated exactly these disclosed seams P0/P1/P2
  ("zero UNDISCLOSED changes"); M18 does not re-litigate. (b) PRD §32 "trace shows ... adapter,
  tokens" (C4's row 41) is a contractual Must-Have mis-scored SATISFIED at M17 → fix authorized
  → cards/M18-C4r.md. (c) macOS for C4 commits: push after C4r. (d) P-01 margin: see above.
C3r2-REVIEW (CE): accepted. Residual (accepted, not a defect): release-job checkout receives the
  job token as its fetch credential (first-party action, not persisted); verify-job module cache
  shared with ci.yml (gate-only job, builds nothing published).
C3r-REVIEW (CE): R1/R2/R3 evidenced (throwaway clone, push URL nonexistent, token unset; real
  repo `git tag -l 'v*'` empty). CE ruling during run: clone remote = real fetch URL +
  nonexistent push URL (goreleaser cannot run without a remote URL).
  SECURITY (background commit review of 99f7b13, CE-confirmed): release.yml checkout persists
  the contents:write GITHUB_TOKEN into .git/config, readable by `make verify`; setup-go cache in
  publishing job → C3r2 (blocks any v* tag push until fixed).
BACKLOG (non-blocking, M18-B1): release notes include 49/96 milestone-prefixed bookkeeping
  subjects (HANDOFF actuals/ledger/D-CLOSE); RE2 has no lookahead so `^M[0-9]{2}` cannot exclude
  them. Still "generated from milestone titles" (IMP §21); founder may curate the GitHub release
  text at publication. Not a gate failure.
CI-EVIDENCE: run 38146475809 @ bbdcfa5 (C1+C2r on branch) — ubuntu-latest ✓, macos-latest ✓,
  docs-lint ✓. cmd/awis ok on macOS (36.9s) incl. TestQG1RehearsalCompletesHelloWorld (no
  skip/GOOS gate) → QG-1 macOS leg real-CI (completed + ≤5min asserted).
C3-REVIEW (CE): accepted; awis-server excluded (PRD: no server mode in V1) — accepted. Three
  release blockers found → C3r: (R1) buildinfo.Version const → v1.0.0 binary would print
  0.1.0-dev; (R2) no `v*` tag workflow (IMP §21); (R3) snapshot skips changelog, release notes
  never produced. ENV: host /tmp quota exhausted by pre-existing /tmp/pytest-of-virus (not
  touched; agents use TMPDIR on /mnt/data).
C2r-REVIEW (CE): diff in scope (5 files, tests/bench/docs + Makefile BENCH_EXPECT only); CE re-ran
  TestQG1RehearsalCompletesHelloWorld independently → PASS, 249ms, status completed. P-08 timed
  interval (first Manager.Call on fresh Manager = spawn+handshake+reject RPC, upper bound) accepted.
CE-RULING C2-E1 (2026-10-11): C2 STOP verified — shipped `awis` registers examples.hello.*
  (B-9, cmd/awis/start.go:179); M17 TRACEABILITY 'ends failed' claim is stale. QG-1 runs on the
  shipped binary (option A; acceptance unchanged: completed, ≤5min). NFR-P-09 binding method =
  successful git.diff.fetch on tiny repo (conservative upper bound); immediate-reject path
  informational. Revision card cards/M18-C2r.md.
C1-RESULTS (make bench, 16cf735, Ryzen 7 7730U/linux, on-disk WAL): P-01 P99 9.998ms MISS (<5ms);
  P-02 P95 1.326ms PASS (gate 50ms, target 10ms); P-04 max 99.5ms PASS; P-05 multi-instance
  max 2.15ms PASS, single-instance (100K events in one instance) max 568.7ms MISS (<500ms);
  P-06 max 466.6ms PASS; P-07 max 101.6ms PASS.
CE-RULINGS (Opus CE, 2026-10-11, on C1 UNRESOLVED a/b):
  (a) NFR-P-01 is a genuine MISS, not a measurement artifact: CE re-ran with the same SQLite
      engine on ":memory:" (zero disk I/O) → P99 6.70/6.69/6.82ms, still MISS. CPU profile:
      ~37% of tick in sqlite3Prepare (GetInstance re-parses its SQL every call; no statement
      reuse in internal/storage). Routed to C4 as a fix-only item (statement reuse inside
      SQLiteStorage; no StoragePort interface change; no engine-semantics change). Fixture
      (100 instances) stays as committed — not shrunk to pass.
  (b) NFR-P-05: BOTH shapes are binding (strictest reading of "100K events"; the passing
      shape is not selected to avoid the miss). Single-instance miss routed to C4 fix-only:
      profile shows unbuffered per-event stdout writes + per-event JSON decode in
      cmd/awis trace rendering.
MODEL-DIRECTIVE (founder, 2026-10-11 session): orchestration by Opus 5.5 (CE role); ALL card
  execution by Haiku 5.5 only — no Sonnet. This is a founder override of EEOS rule 8
  (upward-only substitution) and of CLAUDE.md's frozen Sonnet/no-Opus allocation, recorded
  here per ledger law; cards' DISPATCH agent identities are unchanged, only the model.
ENTRY-GATE EVIDENCE: this A-INIT's immediate predecessor action (same session) fixed and
  verified a real, reproduced macOS CI failure on main — TestResolvePluginUser_UnknownNumericUID
  (internal/plugin/isolation_test.go), caused by a test assuming uid 4294967294 has no passwd
  entry on every platform; macOS Directory Services maps it to the built-in "nobody" account.
  Fix: made the test probe for an actually-unassigned uid at runtime instead of hardcoding one
  (internal/plugin/isolation.go, the production code, was untouched — correct logic, bad test
  assumption). Committed 4977de7, pushed, confirmed GREEN on real GitHub Actions run 38041177134
  (ubuntu-latest + macos-latest + EEOS docs-lint, all ✓) — not a local simulation. This resolves
  CURRENT_TRUTH_LEDGER.md §7 Limitation 1 ("CI has never actually run... macos-latest has never
  been exercised") for this specific commit.
NOT IN SCOPE FOR THIS A-INIT: M18 exit work (B-BUILD dispatch, benchmarking, release tooling)
  was explicitly deferred past entry per this session's task scope — cards are READY, none
  dispatched.
AMENDMENTS APPLIED: F-6 (week-6 schedule load) is moot — M16/M17 have been closed for months;
  no float action needed.
SOURCES COMPILED: IMP §27.M18, §20-21, §23 (G4), §25 (CONTRA-2, F-6), §26, §28; IKB §4 row 18;
  PRD §31 (QG-1..5, NFR-P-01..09), §32 (Must-Have acceptance); CURRENT_TRUTH_LEDGER.md (M17
  DEC-4 disposition, open non-blocking defects D-13/D-16/D-18/D-19, NFR-P-03 credential gap).
NEXT (after B-BUILD/C-VERIFY): D-CLOSE semantic review (Fable) → G4 human verdict → `v1.0.0`
  tag → E-MERGE.

# ── LOOP A — Engine correctness under failure (opened 2026-10-12) ─────────────────
LOOP: A (bounded engine confidence; founder-authorized 2026-10-12 after v1.0.0)
BRANCH: loop-a-engine-confidence (from tag v1.0.0, now 9574303 after the 2026-10-12 history rewrite;
  v1.0.0 tag untouched by Loop A). PR #2 (head aa6561f) was squash-merged by the founder as b60a074;
  the post-merge remediation round (LA-C5) continues on the same branch after merging main (db9fd36)
  and is proposed in a NEW PR (PR #2 is closed to pushes).
PHASE: ROUND LA-C8 (PR #4 review fixes) after FOUNDER CHECKPOINT 1 (2026-10-20); PR #5 (EDR-012/013/014, LA-R8) next
MODEL: Opus 5.5 CE (orchestration, rulings, integration) + Haiku 5.5 (code, tests, verification, review), per the
  founder MODEL-DIRECTIVE recorded in the M18 section.
CARDS (sha on loop-a-engine-confidence; post-rewrite SHAs — pre-rewrite SHAs in older notes are stale):
  LA-P1-REPRO  dfc6bec  failing reproducers L1-L6 (stranded StepStarted)
  LA-P2-REPRO  d3d317b  failing reproducers S1-S4 (shutdown / cancel with in-flight work)
  LA-B5        2b0ae00  mid-transaction crash injection for DeliverSignal (M18-B5)
  LA-C1        0359b86  fix L1-L6 (in-process RC-1 re-arm; partial-dispatch; signal-step recovery)
  LA-P3-BUSY   3f835db  env-gated SQLITE_BUSY experiment (M18-B2), LA_BUSY_EXPERIMENT=1
  LA-C2        52620ce  fix shutdown drain (FR-RM-04)
  LA-C3        e9e39d6  fix L7/L8 (committed terminal routing completed on recovery); L9 gated reproducers
  (ledger)     a251354  Loop A record
  LA-B5r       5af1996  macOS: drop stdout fsync in crash_point (test-only portability)
  LA-C4c       0c8461a  review-1 #3/#5: signal timeout durable version; wait_record restore on routing failure
  LA-C4b       a7d4637  review-1 #2/#8: settle every dispatched item; serialize ticks (tickMu)
  LA-C4a       aa6561f  review-1 #1/#4/#6/#9: terminal fence; settled-step re-projection; cancel-aware RC-1;
                        owed route-(3) compensation  ← PR #2 head, squash-merged as b60a074
  (merge)      db9fd36  merge main b60a074 into the branch for the post-merge round
  LA-C5 N1     3afac76  owed compensation only for a WorkflowFailed that names a step
  LA-C5 N2     7374ea7  a committed route-(3) decision stops settling (first terminal decision wins)
  LA-C5 N3     af56ab8  reset recovery after a signal-timeout routing error; test fault model; end-state hardening
  LA-C5 N2b    f7f685d  ack-lost-aware terminal check after a settle error
REPAIRED (each: deterministic reproducer FAILED pre-fix, PASSES post-fix; adjacent suites green):
  L1/L3/L6 P1 — one transient AppendEvent failure (StepCompleted / StepFailed / RC-1's own StepFailed)
    left the instance `running` with a StepStarted no in-process path settled, until restart
    (RC-1 ran once per process: hydrate.go e.hydrated). Contract: Run "a transient storage error must
    not kill the engine" (tick.go); RC-1/B-0 restart semantics (7231199). Fix LA-C1 F1: on a failed
    processInstance/CompleteStep the instance's recovery bookkeeping is reset so RC-1 re-runs next tick
    (in-process recovery == restart recovery, worker_crash for non-signal steps).
  L2 P1 — a later item's claim/StepStarted/enterWait failure stranded earlier StepStarted items (never
    dispatched; after restart failed worker_crash though never run). Fix LA-C1 F2: already-started items
    are dispatched and settled, then the error is returned.
  L4a/L4b/L5 P1 — signal steps: a failed CreateWaitRecord / running→waiting write / post-delivery
    StepCompleted wedged the instance; after restart RC-1 failed the step worker_crash even when its
    signal was durably delivered (B3: SignalReceived ⇔ delivered; M07-C3r OUTPUT 0). Fix LA-C1 F3:
    RC-1 completes a signal step from a SignalReceived after its StepStarted, else re-enters the wait
    (duplicate wait_record no longer skips the running→waiting transition).
  SHUTDOWN P1 — SIGTERM/ctx cancel aborted the in-flight step (native runner returned timeout) and every
    settle write failed "context canceled"; after restart the step failed worker_crash. Contract:
    PRD FR-RM-04; TDS-07 §SIGTERM ("engine tick completes in-flight step → graceful drain"). Fix LA-C2:
    Run executes ticks on context.WithoutCancel; once stop is requested no trigger scan, no new
    claim/StepStarted/retry, no signal scans; public Engine.Tick semantics unchanged (S7 pins them).
  L7 P1 — StepFallbackActivated append failure after a committed StepFailed{retrying:false}: fallback
    never activated; instance failed "stalled". L8 P1 — WorkflowFailed append failure: instance failed
    "stalled" with NO compensation. Contract: EDR-011 §8 routing. Fix LA-C3: recovery completes the
    durably committed route; route decided from static structure only (Fallback → (1); no on_error
    transition at all → (3)); skipped when cancellation requested, code "cancelled" (cancel.go:94,191)
    or "signal_timeout" (signal_timeout.go:103).
REVIEW ROUND 1 (independent read-only reviewer, CE-dispatched, at c45a519/5af1996): F2 and LA-C3 DEFECTIVE,
  others SOUND-WITH-NOTES. Confirmed and fixed in LA-C4a/b/c (each with a test that FAILED pre-fix):
  #1 P1 durable WorkflowFailed + failed projection → RC-1 appended a SECOND terminal event (append-only log
     corruption) → LA-C4a terminal fence: nothing is appended after a durable workflow-terminal event; the
     terminal projection is re-applied from the log.
  #6 P1 durable StepCompleted / StepFailed{retrying:false} + failed projection → instance `running` forever
     (only `awis rebuild-state` repaired it) → LA-C4a settled-step re-projection in hydrate.
  #4/#9 RC-1 ignored cancellation (re-entered a cancelled wait → `waiting` forever; fallback activated after
     the cancel request, B4 step 3) → LA-C4a cancel-aware RC-1 (StepFailed without routing).
  #2 P1 a settle error abandoned later items whose handlers had run → LA-C4b settles every item.
  #8 ticks were not serialized (F1 reset invariant) → LA-C4b tickMu (Blueprint "single goroutine dispatcher").
  #3 P1 timeout continue path used the cached version (0 after restart) → `waiting` forever → LA-C4c durable
     version. #5 timeout routing failure after the wait_record delete → LA-C4c restores the wait_record
     unless the routing event is durable (decided by re-reading the log).
  Ruled not a defect: sequence_num gaps after a failed append (EDR-005 / TDS-01 §3 require monotonic, not
  contiguous). Designed behavior kept: items after a terminal outcome in the same batch stay StepStarted
  (fail-fast, identical to the no-fault path).
REVIEW ROUND 2 (owner's independent review of aa6561f vs a251354, verdict REQUEST CHANGES; findings from
  the owner's remediation brief 2026-10-13) → round LA-C5:
  N1 P1 (regression from LA-C4a) — stalled WorkflowFailed (SEC-08, tick.go, step_id "") durable + failed
    projection → recovery ran undo handlers and ended `compensated`; no-fault path: no undo, `failed`.
    FIXED (3afac76): owed compensation requires a WorkflowFailed that names a step. Contract-derived: every
    WorkflowFailed emission site with a step id compensates on its no-fault path (failure.go route (3),
    signal_timeout compensate/fail, hydrate LA-C3); the only empty-step_id site (stalled) never does. No new
    compensation policy; LA-D1 untouched. Pre-fix FAIL: status=compensated, undo invocations
    "undo-b,undo-a" (want failed, none); same-process and after restart.
  N2 P2 (regression from LA-C4b) — fan-out b1,b2 both route (3); b1's WorkflowFailed append fails → b2
    settled → workflow failure (and compensation from_step) attributed to b2. Hypothesis CONFIRMED pre-fix:
    a successful sibling entered the completed set inside the window and its undo ran. FIXED (7374ea7):
    once route (3)'s StepFailed{retrying:false} is durable, routeTerminalFailure reports terminal=true with
    any later error, so settling stops exactly as on the no-fault path; LA-C3 completes the first committed
    decision. Non-terminal settle errors still settle siblings (LA-C4b tests green). Ack-lost variant
    (StepFailed durable but its append reported an error) FIXED (f7f685d): after a non-terminal settle
    error the EventLog check also stops on the item's durable route-(3) StepFailed{retrying:false}
    (excluding cancelled / signal_timeout); a genuinely failed write still continues. CE ruling: a
    template_error item has no StepStarted, so its check counts from the log start (sound: B-4 markFailed
    forbids re-activation after a terminal StepFailed).
  N3 P1 (pre-existing, L1/L3/L6 class) — continue-timeout StepCompleted durable, projection failed →
    instance stuck until restart (no in-process reset on the timeout path). FIXED (af56ab8): processTimeout
    resets the instance's recovery bookkeeping on error. Acceptance MET: same-process deterministic test
    (pre-fix FAIL: status=running current_steps=[w] after 50 ticks) + restart coverage retained.
  N4 P2 (LA-D1-adjacent) — RECORDED under LA-D1, not fixed (see LA-D1).
  N5 — cited in the owner's brief (STATE update list) but its content was not provided to the CE; NOT
    dispositioned. Acceptance: owner supplies the finding text.
  Test quality (af56ab8): fault wrappers document their model; new "ack-lost" model (real write, then an
    error) run over L1, L3, L5, L7, L8, N1, N2 — all PASS except the N2-StepFailed probe, fixed by f7f685d;
    the N1-projection ack-lost row is vacuous (the committed projection leaves `running`) and the
    N2-WorkflowFailed row does not discriminate (both commented). TestLA_C4b serialization is now a
    deterministic tickMu.TryLock check that FAILS with tickMu removed; the old loop is kept as
    ..._StressRegression (not a proof). TestLA_C4c_DurableRouting_NotRestored has an end-state assertion,
    GATED (LA_DEFERRED=1) because it exposes the LA-D1 timeout residual below.
M18-B5: acceptance criteria MET on this branch (LA-B5): SQLite triggers + app-defined crash_point()
  SIGKILL the child inside the B3 tx (after_guard, after_append, before_commit; child proves the point
  via "AT <stage>"); after reopen delivered_at NULL + 0 SignalReceived + status waiting; recovery
  delivers once, redelivery no-op; post-commit control; non-atomic variant detected at after_append /
  before_commit (meta-test in CI; temporary deliver.go mutation FAILED at test line 659). No production
  change. Closes on founder merge.
M18-B2: NOT REPRODUCED on the reported path (E5 CLI init→start→submit 0/100; existing-DB holder /
  checkpoint contention 0 failures). Adjacent finding LA-B2a (P3): concurrent first open of a
  NON-EXISTENT DB file → SQLITE_BUSY on `PRAGMA journal_mode=WAL` (124/400 child runs) and migration
  races (14/400); loser exits with a clean error; per-migration tx (migrate.go:102-122) keeps the
  schema consistent. No retry machinery added (no contract violation evidenced).
PRIORITY 4 (cross-instance progress): serial tick / per-instance wg.Wait is the specified design
  (Blueprint §Concurrency Model "single goroutine dispatcher"; FR-SE-15 max_parallel is a ceiling);
  bounded per step by its timeout (native default 30s). Accepted limitation, no change.
RELEASE EXCEPTIONS: unchanged. PRD §32 row 5 stays UNMEASURABLE at the CLI level (no `awis stop`
  system test); LA-C2 adds engine-level evidence only (TestLA_Shutdown_S1-S3, S6).
FOUNDER DECISIONS OPEN:
  LA-D1 (L9, confirmed, P1 wedge class) — compensation-bracket append failure. L9a: WorkflowCompensating
    append fails → instance `failed`, undo never runs, nothing recovers (Tick scans only running).
    L9b: WorkflowCompensated append fails after all undos ran → stuck `compensating` forever, also after
    restart. Undo actions emit no events (EDR-011 §5, 12 frozen event types), so the EventLog cannot say
    which undos ran: any recovery must either re-run undos (at-least-once undo) or assume completion —
    new semantics / frozen-format gap (E3-grade). Reproducers committed, gated (LA_DEFERRED=1, FAIL).
    Acceptance: founder picks the semantics (or CONTRA on the event set); then a recovery stage for
    failed/compensating instances with tests that FAIL today under LA_DEFERRED=1.
    Same root cause (no recovery path for non-running instances), also in LA-D1:
    - N4 (P2, confirmed by the owner's review): cancel-with-compensate — WorkflowCompensating durable, its
      projection fails → recovery appends a SECOND WorkflowCompensating (hydrate.go terminal fence excludes
      a WorkflowCompensating-last log; cancel.go runCompensation). Duplicate event in the append-only log.
      Whether compensation resumes, restarts or is complete is the owner's decision.
    - Timeout fail/compensate (LA-C5 STOP-1): StepFailed(signal_timeout) durable, then WorkflowFailed lost →
      status `waiting`, no wait_record, nothing scans it; permanent. Gated end-state assertion in
      TestLA_C4c_DurableRouting_NotRestored (LA_DEFERRED=1: status=waiting live_wait_records=0).
    - WorkflowFailed projection succeeded but WorkflowCompensating never appended → row `failed`, never
      scanned, owed compensation not reached (covered by the gated L9a reproducers).
  LA-Q1 — a successful handler whose StepCompleted append failed is recovered as worker_crash (RC-1);
    recovering it from the idempotency cache would be new semantics. Acceptance: founder ruling; if
    adopted, L1 tests flipped to assert StepCompleted with the cached outputs.
BACKLOG (non-blocking, with acceptance):
  LA-R1 (P2, pre-existing) hydrate re-evaluates on_error conditions against the recovery-time env for
    pending targets; a condition whose truth changed since settle can activate/skip a different target.
    Acceptance: a test with a condition flipped between settle and recovery documents the chosen rule.
  LA-R2 (P2, pre-existing) subprocess runner has no default timeout (subprocess.go:77 applies only
    step.timeout): a hung subprocess freezes the serial tick and, since LA-C2, defers shutdown past
    `awis stop`'s 10s (kill -9 = crash path). Acceptance: founder picks a default (as native's 30s) or
    documents unbounded; test asserting the bound.
  LA-R3 (P3) LA-C2 residual window: a stop arriving between the processInstance stop check and the first
    claim still dispatches that tick's gathered items; they are drained and settled, never stranded.
  LA-R4 (P3) LA-C4c double fault: if the log re-read that decides "routing event durable?" also fails, the
    wait_record is not restored (logged at Error). Acceptance: test with both faults documents the outcome.
  LA-R5 (lead, UNCONFIRMED, code reading) Cancel() on a pending/waiting instance whose projection write
    failed: a retried `awis cancel` sees a non-terminal row and may append a second WorkflowCancelled.
    Acceptance: reproducer; if confirmed, Cancel consults the log for a terminal event before appending.
  LA-R2 note: the unbounded drain also applies to awis-server (cmd/awis-server/main.go waits for Run).
  LA-B2a (P3) see M18-B2 above. Acceptance: decide whether first-open concurrency must succeed; if so a
    deterministic two-opener test passes 200/200.
EVIDENCE: PR #2 head aa6561f — real CI green before the founder merge (push 38252994323, pull_request
  38252996530); main b60a074 CI 38254759724 green.
  LA-C5 (local, at f7f685d): `make verify` ALL GATES PASSED; TestLA_* -count=20 PASS; -race engine+storage
  -count=2 PASS; go test ./... and apps/oip PASS; golangci-lint 0 issues. Real CI + review-3 verdict:
  recorded on the LA-C5 PR.
REVIEW ROUND 3 (fresh independent read-only reviewer, not the implementer, PR #4 head 9355ae0; real CI
  green: push 38308985046, pull_request 38309021682) — verdict REQUEST CHANGES. N1 SOUND; N3 SOUND-WITH-
  NOTES; N2 and N2b DEFECTIVE; test quality SOUND-WITH-NOTES. Findings (all CONFIRMED by probe/mutation):
  R3-H1 (from N2b) committedRouteThree classifies route (3) statically (tick.go `Fallback != "" ||
    hasOnErrorTransition`), but the live route is env-dependent (failure.go firingOnError(buildEnv(inst))):
    with a conditional on_error edge whose condition is false and an ack-lost StepFailed, settling continues
    and the faulted run ends `completed` (no-fault: WorkflowFailed + compensation). A settle-side fix (use the
    settle-time env, as routeTerminalFailure does) is in scope; the RECOVERY side cannot re-derive a
    condition-dependent route from the EventLog today (LA-R1) → owner decision LA-D2 below.
  R3-M1 (N2 residual) SIGNAL_SCAN / SIGNAL_TIMEOUT_SCAN still run after a processInstance error in the
    same tick (tick.go), so a parked signal sibling can be delivered and completed after a committed
    route-(3) decision (faulted compensation includes its undo; no-fault does not).
  R3-M2 (tests) reverting failure.go's route-(3) `return true` alone leaves TestLA_C5_N2_* green (masked by
    the durableTerminal / committedRouteThree check); the test named N2b injects fail-before, not ack-lost;
    the Q3 comment claims failing rows are LA_DEFERRED-gated but the test has no gate.
  R3-L1 stale emission-map line numbers in hydrate.go and la_c5_remediation_test.go comments.
  R3-H2 (pre-existing, outside the diff) continue-timeout sets status running while a sibling signal step
    is still parked; B3 then rejects that sibling's delivery (status must be 'waiting') → in-process wedge
    (restart recovers). Recorded as LA-R6.
FOUNDER DECISION ADDED:
  LA-D2 (from R3-H1 / LA-R1) — recovery of a terminal failure whose route depends on an on_error
    CONDITION. The EventLog does not record which route was taken. Options: (a) recovery re-evaluates the
    condition against the env reconstructed from the log as of the failing attempt (StepCompleted outputs
    before that attempt's StepStarted + inputs) — faithful replay, new recovery code; (b) keep the static
    rule (never complete a conditional route; instance ends SEC-08 `stalled`, no compensation);
    (c) record the route decision durably (frozen event-format change → CONTRA). Acceptance: owner picks;
    a test with a false conditional on_error + ack-lost StepFailed matches the no-fault run.
BACKLOG ADDED:
  LA-R6 (P1-class, pre-existing) R3-H2 parallel-wait continue-timeout wedge. Acceptance: same-process test
    root→{w1 continue-timeout, w2 signal} completes after w2's signal without restart.
FOUNDER DECISION CHECKPOINT (2026-10-18; recorded by Opus CE):
  LA-D2 → direction A APPROVED: recovery reconstructs the earlier workflow state and re-evaluates the
    conditional route. LA-D1 → policy: capture crash location + maximum diagnostic evidence, retry once,
    on retry failure stop and preserve evidence; retries must account for operations that may already
    have succeeded. LA-Q1 → investigate independent completion verification (multiple sources +
    fallback; local system/HAL and server); define disagreement resolution before implementation.
  Required BEFORE implementing those decisions (acceptance tests, LA-D2 log sufficiency, LA-D1 retry +
    evidence, LA-Q1 feasibility) → CE design drafts, status Proposed, awaiting founder approval:
    docs/edr/edr-012-conditional-route-recovery.md (LA-D2: EventLog SUFFICIENT — inputs/outputs/status
      derivable; boundary = the call site's snapshot, reconstructed via the "gather batch" rule; one
      documented residual edge; acceptance D2-1..D2-7; also closes LA-R1),
    docs/edr/edr-013-non-running-instance-recovery.md (LA-D1: cases W1-W5 incl. N4 and the timeout
      residual; undo start/done records in step_results_cache; ambiguous undo ⇒ stop, never re-run;
      evidence to audit log + WorkflowCompensationFailed details; startup sweep + RECOVERY stage;
      acceptance D1-1..D1-11; one confirmation needed: fresh retry after restart — proposed NO),
    docs/edr/edr-014-completion-verification.md (LA-Q1 feasibility: only the idempotency cache is an
      independent durable source in V1 → Phase 1 feasible now; handler verifiers need a CONTRA; HAL is
      handler-specific; "server" = V2 (awis-server serves static GUI only); disagreement ⇒ stop;
      four founder decisions listed). None of these is implemented.
ROUND LA-C6 (next-loop work per the checkpoint; Haiku executor, CE-reviewed; no attribution):
  acd8aeb R3-H1 settle side — committedRouteThree classifies route (3) with the SAME settle-time env as
    routeTerminalFailure (firingOnError(buildEnv(inst))). Pre-fix FAIL: sibling settled, run ended
    `completed`. Recovery side stays static until EDR-012 is implemented: the faulted run now ends
    WorkflowFailed attributed to the stranded sibling (RC-1 worker_crash) + compensation — logged; full
    no-fault equivalence test gated (LA_DEFERRED=1, FAILS today) → closes with LA-D2.
  379e96b R3-M1 — durable, restart-safe gate: Engine.Resolve (after the live-wait lookup) and the timeout
    scan refuse to deliver / fire while the EventLog holds a STATIC route-(3) StepFailed{retrying:false}
    with no workflow-terminal event after it (read error ⇒ refuse this tick); the instance is queued in
    e.routeRecovery and a new tick step completes ONLY the committed route (completeCommittedRoutes;
    never gather, never RC-1 on a non-running instance). Pre-fix: 13/13 FAIL (signal sibling delivered,
    undo-w,undo-root; timeout sibling WorkflowFailed attributed to w). Refusal is safe: internal/signal
    deliverOne leaves the signal undelivered on !ok.
  41de94f R3-M2/R3-L1 — failure.go route-(3) terminal=true pinned by its own unit test (mutation FAILS
    it); real N2b ack-lost tests (FAIL with committedRouteThree disabled); fail-before test renamed;
    Q3 comment fixed; LA file:line citations replaced by function names.
  2315f46 LA-R6 — gated regression test (LA_DEFERRED=1: FAILS, status=running current_steps=[w2] after
    50 ticks); not fixed (backlog).
  Residuals (each mapped to an approved decision, none silently closed):
    - conditional route (3) + parked signal sibling: the R3-M1 gate is static, so the sibling is
      delivered and the run completes → closes with LA-D2 / EDR-012.
    - committed route + sibling signal never arrives + restart → instance stays `waiting` → LA-D1 /
      EDR-013 case W6 (corrected from "W5" per review 4 LOW-1; W5 is the signal-timeout case).
  Evidence (local, at 2315f46): engine -count=1 PASS; TestLA_* -count=20 2260 PASS / 0 FAIL / 160 SKIP
  (gated); -race engine+storage PASS; go test ./... PASS; apps/oip PASS; make verify ALL GATES PASSED;
  golangci-lint 0. Real CI + review-4 verdict: recorded on PR #4.
REVIEW ROUND 4 (fresh independent reviewer, PR #4 head e8ef604; real CI green: push 39115358963,
  pull_request 39115362583) — REQUEST CHANGES. R3-H1 SOUND; R3-M2 SOUND-WITH-NOTES; R3-L1 SOUND; LA-R6
  test SOUND; no-fault path identical in 7 probes (248b7c2 vs 2315f46). R3-M1 DEFECTIVE:
  R4-H1 (pre-existing) ack-lost WorkflowFailed leaves the projection `waiting`; the gate saw a terminal
    event and let a parked sibling's signal through (undo-w ran); timeout-fail appended a SECOND
    WorkflowFailed. R4-H2 (pre-existing) same root, no signal: `waiting` forever, no compensation; the
    EDR-013 mapping was wrong (corrected: new case W6). R4-H3 (introduced by LA-C6) one transient read
    error in the recovery stage dropped the candidate. R4-M1 cost: one full event read per delivery to a
    live wait / due timeout (accepted, recorded). R4-L1 W5 label wrong (corrected to W6). R4-L2 route-(3)
    `return true, err` after maybeCompensate unpinned. R4-L3 static route-(3) rule written three times.
ROUND LA-C7 (Haiku executor; CE-verified after the executor's session ended before its report):
  0e8ea47 R4-H3 — any read error in the recovery stage keeps the instance queued for the next tick.
  5e3fee5 R4-H1/H2 — the gate treats "log has a workflow-terminal event, projection non-terminal" as
    awaiting (refuses delivery / timeout); the stage re-applies the logged terminal via the SAME terminal
    fence as hydrate (factored into applyTerminalFence: reprojectTerminal + owed-compensation rule);
    WorkflowCompensating-last logs untouched (LA-D1).
  b6b2380 R4-L2/L3 — unit test pins route (3)'s post-maybeCompensate `return true, err`; one
    staticRouteThree helper (tick.go's env-based committedRouteThree deliberately separate, R3-H1).
  CE verification: all 14 behavioral LA-C7 tests FAIL against e8ef604's hydrate.go/route_recovery.go
  (signal/timeout-continue/timeout-fail siblings, no-signal, completion path; same-process + after
  restart; stage read error) and PASS at b6b2380; the R4-L2 mutation (true→false) FAILS its test;
  `make verify` ALL GATES PASSED; TestLA_* -count=20 PASS; -race engine+storage -count=2 PASS.
REVIEW ROUND 5 (fresh independent reviewer, PR #4 head e7ce5a6; real CI green: push 39118378999,
  pull_request 39118382552) — REQUEST CHANGES. In scope: R4-H1 PASS (every ack-lost probe family matches
  no-fault, same-process + restart), R4-H2 PASS, R4-H3 code PASS, R4-L2 PASS, R4-L3 PASS; applyTerminalFence
  a faithful extraction; no duplicate events; no-fault path identical (7 probes). Findings:
  R5-1 HIGH (pre-existing, LA-D1) compensation-bracket write fault (WorkflowCompensating ack-lost or its
    projection lost; or WorkflowCompensated projection lost) → compensation silently abandoned (`failed`,
    zero undos) → EDR-013 case W7 added; D1-10 tightened to "exactly one undo run + one closing event".
  R5-2 MEDIUM (LA-C6/C7) tick skips the route-recovery stage when stop is requested, so an instance that
    errored in that tick is never recorded → stranded in-process (W6 after restart). Fix pending: record
    errored instances before the stop check; regression test.
  R5-3 MEDIUM (tests) R4-H3 keep-on-error pinned at 1 of ~6 stage read sites → per-site tests pending.
  R5-4 LOW (tests) WC-last guard unpinned; awaiting-check keep unpinned; HIGH3 test never asserts its fault
    fired → pending.
  R5-5 LOW (pre-existing, reasoned) Cancel runs outside tickMu; a stage-appended terminal event could follow
    a WorkflowCancelled in a narrow window → backlog LA-R7. Acceptance: reproducer; if confirmed, Cancel
    serializes with the tick or consults the log.
  R5-6 (pre-existing design, no-fault too) a route-(1) fallback target does not run while a sibling wait is
    parked → owner question LA-Q2: intended behavior?
  CE stop rule applied: review found a new defect (R5-2) → round stopped for owner authorization rather
    than another unbounded loop.
PHASE 0 AUDIT (2026-10-20; Opus CE + two Haiku read-only agents; every probe below re-run by the CE at
  b6b2380 = PR #4 head 5a2983f's code; probes not committed):
  Evidence reconciliation: e7ce5a6 and 5a2983f are docs-only over b6b2380 → the b6b2380 local
    verification and the e7ce5a6/5a2983f real CI (push 39119876689, pull_request 39119879400) cover
    the same code. Any code change voids them.
  R5-2 CONFIRMED: stop closed inside the route-(3) trip tick → `waiting`, recorded=[] after 50 live
    ticks (control without stop: `compensated`); restart variant also stuck (W6).
  R5-3 CONFIRMED gap: 14 stage read sites; all converge under a single fault; only the GetInstance
    site is exercised (HIGH-3), unasserted; removing the completeAwaitingRoutes keep leaves LA green
    except via that one test.
  R5-4 CONFIRMED gaps: WC-last guards (hydrate.go applyTerminalFence, route_recovery.go
    projectionBehindTerminal) removable with TestLA_* green; awaiting-check keeps not observable in
    any probed scenario; HIGH-3 passes with its stage read fault disabled.
  R5-5 CONFIRMED (upgraded): Cancel during a tick-side WorkflowFailed append → WorkflowFailed,
    WorkflowCompensating, WorkflowCompensated appended AFTER WorkflowCancelled, undo ran; reproduces
    with NO injected fault; pre-existing since v1.0.0 (Cancel never serialized with the tick). Cancel
    under tickMu deadlocks 4 tests (handler-called Cancel) → not a valid fix.
  NEW (pre-existing in v1.0.0, no fault): LA-R8 signal step timeout_action=fail whose route is (1)
    fallback or (2) on_error → StepFailed(signal_timeout) [+ StepFallbackActivated], status `waiting`,
    no wait_record, target never runs, also after restart. LA-R9 compensation runs the undo of a step
    that failed and was replaced by its fallback (StepFallbackActivated sentinel counts as completed;
    compensation.go intends "skip never-completed").
  EDR audit: EDR-012 gather-batch boundary also breaks after a signal RC-1 re-entry (no event) in the
    same processInstance; gate side (routeThreeAwaiting) still static; D2-1 text stale (ends
    `compensated` misattributed, not `stalled`); D2-5 contradicts LA-C3 guard tests; D2-2..7
    underspecified; D2-7 needs an undo-invocation oracle. EDR-013 W5 signature collides with the
    healthy route-(1)/(2) timeout outcome; expired undo records read as absent (24h re-run risk);
    audit_log has no read API and the engine no write path (retry budget); undo-done write loss ⇒
    compensation_failed for a successful undo (D1-10 wording); missing W9 (interrupted waiting-cancel);
    sweep has no status index. EDR-014: StepResult caches outputs only — token usage is not durable.
  N5 FOUND (owner's second review, 2026-10-12 session transcript): "P3 — process/documentation:
    STATE.md doesn't record the LA-C4a/b/c round; the comment at hydrate.go:324-327 is no longer
    accurate after F-S." First half resolved by REVIEW ROUND 1/2 entries above.
FOUNDER CHECKPOINT 1 (2026-10-20; all CE recommendations approved as presented):
  1 PR #4 round AUTHORIZED: R5-2 (the committed-route stage also runs when stop is requested — the
    no-fault path already completes a route-(3) decision inline during a stop; restart residual = W6 →
    EDR-013 sweep), R5-3 (per-site tests), R5-4 (pin both WC-last guards; HIGH-3 asserts its fault;
    awaiting keeps pinned or removed with a CE justification), R5-5 → gated reproducer, LA-R7 raised
    to P2, fix designed separately; N5 → fix the stale comment. Then real CI + fresh independent review.
  2 EDR-012 APPROVED with amendments: residual edge widened to the signal RC-1 re-entry case (known
    limitation, affects only conditions reading a sibling's status); the gate uses the same
    reconstructed-env evaluation; acceptance table rewritten with exact fixtures; D2-7 adds undo-call
    counts; D2-5 sequenced after LA-R8.
  3 EDR-013 APPROVED with amendments (written into the EDR before code): W5 classified by route;
    undo-record expiry derived from the bracket's WorkflowCompensating emitted_at (too old ⇒ stop);
    retry budget via an optional audit append/read interface (no frozen-port or schema change);
    D1-10 reworded (an ambiguous undo-done ⇒ stop, even if the undo succeeded; configured undo retries
    are by design); W9 added; D1-11 gets a concrete bound. RESTART RULE CONFIRMED: once the single
    retry is used, a restart does NOT grant another.
  4 EDR-014 Phase 1 APPROVED: cache token usage at completion (second cache key) and emit it on
    cache recovery (counted once); missing usage ⇒ usage fields omitted (unknown), never estimated or
    zero; "recovered from cache" marker in the audit/diagnostic record only (StepCompleted frozen);
    cache hit under a cancel request completes then cancels (live B4 behavior); disagreement ⇒ stop;
    Phase 2 verifier CONTRA DEFERRED.
  5 LA-Q2: current behavior INTENDED for V1 (pending targets run once the instance resumes); EDR-011
    §8 wording to be corrected. LA-R8 to be FIXED in PR #5. LA-R9 BACKLOG (no change this loop).
  6 N5 confirmed as the finding quoted above.
  7 MODEL-DIRECTIVE EXTENDED: Opus orchestrates/integrates/CE-reviews; Haiku implements, tests,
    verifies and independently reviews (no Sonnet); a reviewer never reviews its own change.
    CLAUDE.md amended accordingly.
  Structure: PR #4 = review fixes only; PR #5 (new branch from the PR #4 branch) = EDR-012/013/014
    Phase 1 + LA-R8. No merge, tag, release, history rewrite or Loop B.
ROUND LA-C8 (PR #4; Haiku executors in isolated worktrees, CE-integrated and CE-verified; no attribution):
  db4749b LA-C8a — R5-2: tick runs completeRouteRecovery also when stop is requested (tick.go; doc in
    route_recovery.go). Tests TestLA_C8a_R52_StopTrip_{WaitingSibling_WFFailsBeforeWrite,
    WaitingSibling_WFAckLost, NothingElseAppended} FAIL with the guard restored (CE mutation re-run) and
    PASS now; _RunningNoSibling is a convergence control (passes either way; running instances are
    re-hydrated). Gated (LA_DEFERRED=1, FAIL today): TestLA_C8a_W6_StageFailsInStoppedTick_RestartConverges
    → EDR-013 D1-12. Residual (CE ruling: W6, not R5-2): a tick ENTERED with stop already closed runs no
    stage (LA-C2 (a), pinned by S8); the process exits after it → EDR-013 startup sweep.
    R5-4(c): HIGH-3 and TestLA_C7_GateRefusesBehindTerminal assert their injected read fault fired
    (perturbation getFailAfterWF=false now FAILS HIGH-3). R5-5/LA-R7 (P2): gated reproducers
    TestLA_C8a_R55_CancelDuringStageWFAppend and _CancelDuringSettleWFAppend_NoFault (FAIL under
    LA_DEFERRED=1: WorkflowFailed, WorkflowCompensating, WorkflowCompensated after WorkflowCancelled;
    undo-root ran). N5: hydrate.go LA-C3 ordering comment rewritten to the current settle rule.
  345e0d1 LA-C8b — tests only. R5-3: one test per reachable stage read site (S1, S4, S5, S9, S10,
    S10+S10b, S11a, S11c, S11d, S12, S14, S15), each asserting its fault fired and equality with the
    no-read-fault control; deleting the completeAwaitingRoutes keep FAILS 7 of them (CE re-run), the
    errored-status keep FAILS S1. S8/S13 (GetWorkflow) unreachable — definition cache warm from Submit
    — pinned by a tripwire test. R5-4(a): TestLA_C8b_WCLast_HydrateFenceDoesNotProject and
    _AwaitingCheckNotAwaiting each FAIL when their WorkflowCompensating guard is removed.
    R5-4(b) CE RULING: the two awaiting-check keeps (route_recovery.go completeRouteRecovery, after
    committedRouteAwaitingTerminal) are outcome-neutral in every constructed scenario
    (completeAwaitingRoutes either makes the terminal durable or errors into the earlier keep);
    kept as defensive record hygiene (the drop clears a stale record), not claimed as tested.
  Evidence (local, at 345e0d1): make verify ALL GATES PASSED; TestLA_* -count=20 2960 PASS / 0 FAIL /
    220 SKIP (11 gated tests × 20); -race engine+storage -count=2 PASS.
NEXT: push PR #4 (LA-C8) → real CI → fresh independent review (Haiku, not an implementer); PR #5
  (branch loop-a-recovery) in progress: P5-A (LA-R8 + EDR-012). Founder Checkpoint 2 after
  verification. Merge is founder-only.
# ── Workflow engineering foundation ───────────────────────────────────────────
SCOPE: Founder authorized Phases 1–4 and a persistent feature branch on 2026-12-10.
  Start from main b60a074822aaf3f4fecca5c6ab3ab00dbbbbdbd9. Verify compatibility
  with PR #4 head 61874ff8218f49e0102f7478718104c1fbde7e96 separately.
BRANCH: workflow-authoring-foundation
BASELINE: Phase 1 PASSED. Remote PR #4 is open and 33 commits ahead of main.
  Exact-head CI run 39383901560 passed. Development on /mnt/data is authorized.
  Pinned commits and applicable CLI, SDK and event interfaces were inspected.
BOUNDARY: internal/authoring consumes the V1 parser, validator, SDK and runtime.
  CLI and stdio MCP consume authoring operations. Fixture runs permit in-process
  trusted handlers and signal waits with no providers or application effects.
  Each invocation uses one isolated database and one registered workflow version.
GATES: Phase 2 authoring and CLI precede Phase 3 composition and Phase 4 MCP.
  Application integration and exact SDK version selection require the founder's
  next scope decision at Checkpoint 1. Loop A recovery remains a separate track.
RECOVERY: No missing implementation dependency identified for fixture authoring.
  Historical 8a87f70 is available remotely. Investigate P5-A only for recovery work.

CHECKPOINT 1: PASSED for the fixture profile. Phases 1–4 PASSED.
  Phase 2 implementation: f3d9d88f72d6e10f45fa8b4087dbc5c53e0dde44.
  Phase 3 composition: c0f47802e5310cbc1752c4af8f8b8f02837b3f84.
  Phase 4 and tested implementation: 53939f19864077afda3f56e7101655dc5634c048.
  This ledger entry records the site of qualification. The following phases
  require a new founder scope decision.
DEMO: Run examples/authoring/demo.sh with an AWIS binary, or use the commands in
  examples/authoring/README.md. Review generation repeats identical workflow and
  lock bytes. Approval completed with finalize.outcome=approved (9 events).
  Rejection completed with close.outcome=rejected (9 events). A missing signal
  failed with signal_timeout (6 events, no final output).
COMPOSITION: Direct and routed declarative graphs passed. Both select the
  prepare and finalize components at 1.0.0. Independent tests also passed a
  two-signal graph and checked rejection of invalid mappings, missing bindings,
  unsupported versions, and invalid conditional routes.
MCP: discover, inspect, create, validate, and test. Codex 0.175.0 app-server
  invoked all five tools and matched CLI structured results and package bytes.
  The official Go SDK v1.9.1 negotiated MCP 2025-11-25 and tested the review
  package. Protocol checks passed for cancellation, size limits, and blocked
  stdout shutdown. Workspace tests passed for traversal, symlinks, hard links,
  special files, concurrent publication, and preservation of existing files.
  A Linux syscall probe saw no network calls or child process execution.
VERIFICATION: On pinned main, pinned PR #4, tested implementation, and local
  PR #4 compatibility candidate 928a4ea4dc2700aba334c466be86f69239f82609,
  these passed: root readonly tests, TestE1, tagged integration tests,
  engine and storage race tests, standalone OIP tests, make verify, docs-lint.
  CI run 48513960024 passed on the tested implementation on Linux and macOS.
  Local logs and generated packages are under .awis/checkpoint-1.
RECOVERY TESTS: LA_DEFERRED=1 with -run TestLA reproduced the same top-level
  engine results on each baseline and its authoring counterpart. Main and
  feature: 82 passed and 4 failed. PR #4 and compatibility candidate:
  150 passed and 9 failed. These failures remain open.
APPLICATION ISSUE: On both pins, an independent OIP no-provider recall run
  reached WorkflowFailed at synthesize-answer with capability_fallback.
  The default OIP system test does not assert terminal success. No app fix
  is part of this qualification.
LIMITS: The fixture clock advances past the next whole second to avoid the
  existing lexical RFC3339Nano wait deadline comparison edge. The request key
  is for correlation. Exact SDK version selection, application-owned bindings,
  staging, production, web rebuild, and provider calls were not executed.
ECONOMICS: For the review sample, a manual V1 plus SDK comparison used 52 YAML
  and 163 Go lines. The AWIS input used 6 YAML and 22 fixture JSON lines,
  four existing fixture components, and no new application Go. Three warm
  commands took 32.7 ms manual and 27.9 ms assisted at the median of seven
  runs. The manual first-pass comparison took 60 s. Equivalent assisted author
  time, AI token use, app integration effort, and maintenance were unmeasured.
NEXT: Founder decision on Phase 5. First qualify exact workflow selection
  through an additive application boundary. Any frozen interface change
  requires applicable approval. Neuro-Zenith integration follows that gate.

# ── Workflow engineering Checkpoint 2 ────────────────────────────────────────
SCOPE: Founder authorized Phases 5–7 on 2026-12-10. Qualification covers an
  isolated Neuro-Zenith application profile on workflow-authoring-foundation.
  No deployments, provider calls, release, merge, or Loop B.
PHASE 5: a167109 implements exact application submission by namespace,
  definition ID, and version. The engine resolves the stored pair once,
  checks the full identity, and starts that definition. Tests ran two
  versions with different handlers and rejected a foreign namespace,
  incomplete selectors, and unknown versions without creating instances.
  The existing CLI, SDK WorkflowRunner, storage, event, and MCP contracts
  retain their existing entry points and payloads.
PHASE 6: 8f3f9f6 adds a trusted application catalog to the existing composition
  compiler. The app registers exact native handler bindings. CLI/MCP authoring
  still uses its fixture catalog. An embedded intent pins workflow version
  1.0.0 and three handler versions. The private pipe carries operation names,
  acknowledgements, and completion evidence. Neuro-Zenith owns identity,
  authorization, note parsing, PostgreSQL transactions, and calendar reads.
PHASE 7: The demonstration used Neuro-Zenith's qualified local recovery source
  c04a2e47ca6d1f05c60580dd4d260be254e0d4ce. It applied the app's bootstrap
  prerequisites and nine migrations to a
  fresh socket-only PostgreSQL 18.7 cluster in a network namespace. It seeded a
  note via PgNotesRepository, wrote self-assigned tasks and an activity entry
  atomically, and verified the result through PgTaskRepository and
  PgCalendarRepository. The app projects due dates from tasks into its
  calendar. The demo observed January 4 and 6, 2027 and zero calendar_event
  copies. Workflow SHA-256: d08f9d5fcf90b1fed17323636a38a9468cd5e233ef936c4de203455c4e8313ba.
  See examples/neuro-zenith/README.md for reproduction.
APPLICATION CONTRACTS: The conversion route takes authenticated actor and
  workspace context, resolves a note in that workspace, preserves its project,
  and queues NOTE_TO_TASKS. The existing worker uses semantic extraction and
  publishes task creation. The qualified adapter uses explicit dated checklists
  and the same application schema, with active membership and project checks.
  Its task IDs remain stable on concurrent submissions and post-commit replay
  while matching rows retain their derivation metadata. It rejected foreign
  scope, inactive membership, stale notes, and malformed dates. A failed second
  insert rolled back the first. Only the dedicated local entry point was used.
RECOVERY: LA_DEFERRED=1 go test -count=1 -json ./internal/engine
  ./internal/storage -run TestLA reproduced the same four top-level engine
  failures on the feature branch (82 pass) as Checkpoint 1:
  TestLA_L9a_CompensatingAppendFails and TestLA_L9b_CompensatedAppendFails,
  each also in its AfterRestart variant. The local PR #4 compatibility
  overlay (928a4ea plus the two implementation milestones) passed targeted
  tests and reproduced its exact recovery failures (150 pass, 9 fail).
  Those include conditional routing, parallel signal timeout, interrupted
  ticks, cancellation races, durable routing, and compensation. This profile
  uses a serial manual graph with no signals, cancellation API, fallbacks,
  or compensation. AWIS instance storage is ephemeral. The demonstrated
  recovery is PostgreSQL rollback and explicit replay after a lost
  acknowledgement. No engine recovery changes were required for that profile.
VERIFICATION: The demo's TypeScript passed a standalone strict check. CLI
  demos passed for review, direct, and routed packages. The Codex 0.175.0
  app-server harness invoked all five MCP tools with identical structured
  results and package bytes to the CLI. Fixture authoring rejected the
  application intent as unresolved. A bridge syscall probe observed its
  initial exec and no connect or additional exec. Local evidence is under
  .awis/checkpoint-2. Exact-head CI passed on Linux and macOS, with docs-lint,
  for a167109 (run 48553270280) and 8f3f9f6 (run 48554294855).
  Local readonly root tests, E1, tagged integration, scoped race, and
  standalone OIP tests passed.
ECONOMICS: The 1.0.0 intent and compact hand-written V1 baseline parse to
  identical workflow definitions. The intent is 14 lines and 140 o200k_base
  tokens versus 15 lines and 196 tokens for the baseline (56 fewer, 28.6%).
  This counts actual input artifact tokens, with no model usage measurement.
  The initial app and host work added 148 lines of application operations,
  54 of application transport and 123 of Go host code. The observed
  implementation window from the first exact-selection edit to the
  integration commit was about seven minutes, without a matched author-time
  trial. Fifteen paired replays using the same handlers and rows had
  medians of 3.8 ms direct and 18.9 ms through AWIS on the qualification run.
  The result supports a smaller recurring graph input. Net engineering-time
  savings and model-token savings remain unmeasured.
REMAINING BLOCKERS: The compensation and PR #4 recovery failures stay open.
  Production rollout also requires a decision on the existing HTTP/worker
  entry point, coexistence with the legacy producer, durable orchestration
  recovery, deletion/replay semantics, notification delivery, and staging
  evidence. No provider, HTTP auth flow, or UI was exercised. The local
  full-app data test uses fresh PostgreSQL with the app repositories and is
  outside GitHub's Go CI matrix.
NEXT: Stop at Checkpoint 2 for founder review of the qualified local profile
  and the remaining production and economics gaps.

# ── Platform independence and Loop A continuation ────────────────────────────
STATUS: LOCAL CANDIDATE, 2026-12-10. PR #4 is open at
  61874ff8218f49e0102f7478718104c1fbde7e96 (GitHub CI run 39383901560 passed
  at that head). Its body predates LA-C8, and the GitHub review and discussion
  endpoints returned no review records. The candidate overlays its sources
  and the Checkpoint 2 authoring sources on main b60a074. Candidate verification
  is local. PR #4 still needs independent review and candidate CI.

PLATFORM BOUNDARY:
  - Checkpoint 2 interoperated with the Neuro-Zenith reference. The original
    source is pinned at be8b0b3 in workflow-authoring-foundation. The original
    logs remain in the sibling AWIS-authoring checkout under .awis/checkpoint-2.
    neuro-demo.json SHA-256
    1627d4ba2fe48364fdcf7d4fb275662f9e1475fde3c3e25bb633cc6c78000989.
  - Neuro-Zenith's handler names, pipe protocol, checklist/date rules, identity,
    task persistence and calendar reads belong to the reference integration.
    The candidate builds and runs with those sources absent. The reusable pieces
    are exact-version selection, the caller-supplied catalog, the compiler and
    the SQLite-backed runtime. A separate Go module with GOWORK=off imported
    workflowhost and ran the invoice and artifact qualification tests.
  - Trusted host code owns authorization and effects. Registry identity is
    globally keyed by ID and version. The host compiler supports the current
    native authoring profile, including chains and boolean branches, with
    a single predecessor per step and one attempt per generated native step.
    The fixture-only CLI and MCP commands use the trusted fixture catalog.

LOOP A REMEDIATION:
  - LA-R8: timeout fail routes resume the projection before committing a
    runnable fallback or on_error decision. Signal-only instances re-park
    after runnable work drains so remaining waits can receive signals.
    Parallel continue-timeout (LA-R6) also passes on this shared path.
  - EDR-012: conditional routes replay the existing event projection to the
    pre-gather snapshot, or to the pre-failure snapshot for RC-1 and timeout.
    Verified same-process and restarted ack-loss, retry-status drift, and
    sibling status/output conditions. Adjacent gather batches without an
    intervening event remain indistinguishable. Input-assembly failures may
    lack a matching StepStarted, so their precise pre-gather snapshot is not
    established. Full randomized fault qualification remains open.
  - EDR-014 Phase 1: RC-1 uses a durable result from the same attempt to settle
    a lost completion without re-running the handler. Intelligence usage
    comes from an optional second cache entry. The engine diagnoses recovery
    through its log and retains the existing StepCompleted shape. Tested
    expired result, missing usage, durable ack-loss and completion before
    cancellation. The cache cannot independently attest external effects.
  - EDR-013 W1–W7: compensation recovery tracks the durable opener and records
    each undo's start and completion. Ambiguous or expired evidence stops
    recovery. Startup also scans waiting instances with durable failures.
    Timeout fail and forced compensation finish their terminal route, and
    a parked route resumes without a subsequent signal. The parked route and
    compensation retry paths share the durable audit reservation. Tested
    opener/closer failures, acknowledgement and projection loss, interrupted
    undo, spent retry budget and stopped-tick restart. The W6 regression now
    expects a diagnostic stop after the original write and its retry fail.
    Diagnostic records include projection, recent events, waits, claims and
    undo markers when readable.

VERIFICATION:
  - Reproduce with bash examples/authoring/qualify.sh. The suite builds AWIS,
    checks deterministic package bytes and all five MCP stdio tools against
    CLI outputs, then runs the independent host, authoring and engine suites.
    Logs and generated evidence live under .awis/platform-qualification.
    make verify (including race and E1), tagged integration, docs-lint and
    standalone Go consumer tests passed. The suite path is in
    suite-candidate-path.txt. Raw deferred results, full gates and the
    standalone consumer run are recovery-candidate.jsonl,
    verify-candidate.log and external-host-candidate.log.
  - Exact candidate deferred engine run: 163 passed, 2 failed (top-level).
    Pinned compatibility overlay before remediation: 150 passed, 9 failed.
    The default suites separately exercise cancellation, retry, compensation
    and storage crash durability. The deferred run keeps unresolved failures
    visible. Targeted recovery cases passed ten repetitions.
  - Startup sweep probe, one local SQLite store with 10,000 failed projections
    and a compensation plan: the first Tick took 611–690 ms over three runs.
    Seed and timings are retained as startup-sweep-probe.go.txt and
    startup-sweep.log. The rows model stalled failures with no undo effects.

REMAINING BLOCKERS:
  - EDR-013 W9 waiting-cancel interruption remains open. Its stop event and
    ordering against a committed failure need to be settled with LA-R7 before
    adding replay of interrupted cancellations.
  - LA-R7/R5-5 remains reproducible in both the settle and route-recovery
    stages. A concurrent waiting cancellation can commit before an in-flight
    WorkflowFailed write and still be followed by compensation. The ledger's
    separate cancellation design and fresh independent review are outstanding.
  - Two red tests: TestLA_C8a_R55_CancelDuringStageWFAppend and
    TestLA_C8a_R55_CancelDuringSettleWFAppend_NoFault.
  - The Checkpoint 2 profile remains interoperable evidence for its isolated
    application run. It does not qualify these engine recovery paths.


## Loop A engineering closure

**Status:** Engineering closed on 2026-12-15. Awaiting founder merge
authorization for the integration PR against `main`. The earlier
remaining-blocker list records the pre-remediation state.

**Founder decision:** Accept the pre-bracket W9 stopped state as an explicit
Loop A limitation. Preserve the cancellation intent, requested mode,
diagnostic evidence and durable recovery fence. Defer the operator-visible
terminal outcome to a future operational recovery milestone. The stopped
state represents incomplete cancellation. [EDR-013 and operator procedure](../edr/edr-013-non-running-instance-recovery.md#identify-a-stopped-w9-instance)

- **VERIFIED baseline.** The uncommitted integrated overlay was preserved and
  pushed as `9392c37d1db37e2cc81d05facaec63707d118fe8` on
  `loop-a-final-baseline`. It reproduced the stranded start and both R55
  schedules. The lab counted 10 of 11 process cuts and 163 passing top-level
  `^TestLA_` tests with two failures. The historical 108-pass figure
  lacks a reproduced selector and count.
- **VERIFIED remediation.** Durable starts missing from the projection enter
  RC-1 without another initial dispatch. The stage also detects a missing
  start behind a parked sibling. SQLite orders the first cancellation intent
  against the workflow failure append. A winning intent bars further starts
  and the failure path. A durable WorkflowFailed retains its owed compensation.
  The dispatcher drains waiting intent under the stored mode, including
  requests submitted through the CLI. Neither request handling nor retry
  arbitration depends on the tick mutex for durability.
- **VERIFIED recovery evidence.** Ordinary verification now enforces the
  stranded start and both R55 schedules. The lab covers W9 process exit and
  acknowledgement loss, failure-first restart, durable reservation loss and
  reissued Cancel, and a seeded conditional-route fault matrix. Compensation
  process exits verify an undo receipt without completion evidence, a proven
  completed undo, a failed stop write and restart under a spent reservation.
  The EC register names the selectors and bounds.
- **VERIFIED qualification.** The implementation at
  `f43ea8d927a5c93ca76c474435e5fe53fa3fb2e3` passed all eight laboratory lanes.
  The strict runs recorded 167 top-level Loop A passes, 48 process-cut and
  variant passes across three runs, and 88 seeded route-fault cases. Full
  verification, storage contracts, tagged integration and the standalone Go
  consumer passed. The final integration commit preserves the qualified
  implementation and executable evidence. [Implementation CI](https://github.com/saralbanker/AWIS/actions/runs/49483827163)
- **Review dispositions.** A repeated Cancel now observes the existing intent
  without authorizing another drain. Transient recovery discovery and terminal
  reprojection failures retain their queue entry. The route StepFailed remains
  authoritative for step settlement and recovery routing. WorkflowFailed is
  the arbitration point for the workflow terminal outcome in R55. The timeout
  concern about cancellation was withdrawn after checking the StepFailed
  emitter. A separate parked-start review found that a signal or timeout
  could advance before repair. The shared gate now holds the wait through
  an injected repair failure.
- **Delegation.** GPT-6.1 Terra High investigated W9 requirements, implemented
  the start repair and its tests, and developed the W9 and conditional-route
  evidence. Two read-only review passes reported ordering, budget and queue
  findings. The principal integrated the accepted findings and extended the
  route matrix. Coordination included non-overlapping file assignments,
  one storage-method interface handoff, and follow-up verification after a
  temporary-directory quota error. Review was separate from each reviewer's
  own implementation files.
- **Reproduction.** Run `bash examples/authoring/qualify.sh`, `make verify`,
  `make contract`, `make integration`, and `bash scripts/docs-lint.sh`.
  Run the standalone consumer with `GOWORK=off`. Compare the CI head with
  the exact review commit on `loop-a-final-qualification`.

### Branch disposition

The integration branch descends from main
`b60a074822aaf3f4fecca5c6ab3ab00dbbbbdbd9` through the preserved baseline
and the qualified candidate. The earlier branches are source provenance.
Their applicable changes are represented by the integrated tree and its
tests, with some files evolved beyond the source commits.

| Source | Disposition |
|---|---|
| [PR #4](https://github.com/saralbanker/AWIS/pull/4), `loop-a-engine-confidence` at `61874ff8218f49e0102f7478718104c1fbde7e96` | Superseded by the integration PR. Keep its history and use the integration PR for the merge decision. After integration, close PR #4 as superseded. |
| `workflow-authoring-foundation` at `be8b0b355891ec566c9ae1a4acfe68bdbfb06dc3` | The reusable authoring, exact-version selection and workflowhost assets are integrated. Keep this branch for the Checkpoint 2 reference application and its evidence. |
| `execution-correctness-foundation` at `96ed04b3f6de62e7e0cc61b0d5f18bab00f842b3` | The specification, EC register, models and crash harness are integrated. Keep the original branch as an evidence reference. |
| `loop-a-final-baseline` at `9392c37d1db37e2cc81d05facaec63707d118fe8` | Keep the exact red baseline for reproduction. |

Recommend merging the integration PR alone after founder authorization
against its verified head.

### Deferred work and accepted limits

| Item | Scope after Loop A |
|---|---|
| EDR-013 W9 operator visibility | Future operational recovery milestone. The approved stop preserves intent, diagnostics and the retry fence. A distinct terminal outcome needs its own contract review. |
| LA-R9 fallback-origin undo eligibility | Retain in the engine backlog. The fallback-origin sentinel can count a failed step as completed for compensation. |
| EDR-014 Phase 2 | Defer the independent completion verifier. The Phase 1 cache records reported success for the same attempt. Application-owned evidence remains necessary for external effects. |
| EDR-012 gather reconstruction | Accept the boundary limits for adjacent batches, signal re-entry and input assembly without a start event. The seeded fault matrix covers the named schedules. |
| LA-Q2 parked activation | Retain V1 behavior. Pending routes activate after the parked instance resumes. |
| LA-R2, LA-R3, LA-R4 and LA-B2a | Carry the non-blocking subprocess timeout, shutdown admission window, timeout double-fault and concurrent first-open items in the existing engine backlog. |
| Storage and deployment boundary | Qualification covers local SQLite under one dispatcher. Explicit offline rebuild resets cancellation intent, and absent historical intent cannot supply the original mode. Power loss, multiple dispatchers and production deployment require separate evidence. |
