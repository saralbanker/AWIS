# Execution property register

Use an EC identifier in a failing test or change description. Identifiers name properties, so they survive file moves and implementation changes. An approved property can have a known violation. “Model” means executable design evidence. “Gap” means an oracle or candidate behavior still needs runtime qualification. Paths and Go symbols refer to `61874ff` unless a different commit is named. Reproduction and fault assumptions are in the [execution specification](execution-correctness.md).

## Core properties

These properties apply wherever their triggering events occur. They assume supported local SQLite operations, valid definitions, one active dispatcher and intact storage. Liveness additionally needs future ticks, elapsed deadlines, finite handler response or timeout, and eventual successful storage access. A bounded tick count is a fixture budget.

### EC-01 · History order and format

For any two successive committed events of one instance, sequence strictly increases. Existing events never change. Decoding preserves the frozen event and payload meaning. This gives replay an unambiguous order.

TDS-01, EDR-005. `appendEvent` assigns and SQLite `AppendEvent` rejects non-increasing values. B3 assigns within its transaction. Sequence numbers can have gaps. The order is local to the instance. All sampled cuts preserved this order.

**Verification.** `make contract`, `TestReadEventsRejectsRowAboveSchemaVersionCeiling`, `TestExecutionCrashCuts`. Extend by snapshotting a prefix and checking it byte-for-byte after recovery on format changes.

### EC-02 · Projection convergence

After outstanding projection writes have been repaired and writers are quiescent, forward and offline-rebuilt domain fields agree given H and the same durable auxiliary facts. Repeated rebuild preserves that view. Prevent stale status/output from driving another decision.

EDR-007 with later fixes. Compare `engine.applyEventToInstance` to `storage.RebuildState`. Definition identity and wait/cancel information require more than H. With writers stopped, rebuild resets the optimistic-lock generation and clears claims. The start-event cut exposes a stale row during ordinary restart. No convergence guarantee if identity was never projected.

**Verification.** `TestFixtureA_LinearHappyPath`, `TestRebuildIsIdempotentAcrossNonEventedState`, `TestRebuildRefusesUnsupportedSchemaVersion`, result-event/terminal-event cuts. Compare semantic fields and auxiliary facts separately.

### EC-03 · Activation ownership and stranded starts

Each initial dispatch requires a won claim. A later attempt needs a retry decision. After loss of a worker, account for a durable unsettled start even if its projection lags. Prevent duplicate dispatch and silent indefinite claim loss.

EDR-006, RC-1. `gatherDispatch`, `ClaimStep`, `tryReclaimExpiredClaim`, `hydrate`. Expired lease alone cannot take a claimed step with a start. **Counterexample** at start-event. Liveness is required. Applying ordinary no-cache RC-1 to this prefix is the reference model's inferred outcome, subject to founder review.

**Verification.** `TestClaimStepReclaim_` exercises orphans with and without a durable start. Use strict `TestExecutionCrashCuts/start-event` with claim and start-projection controls.

### EC-04 · Terminal ordering

After completed, cancelled or a compensation close, append no further workflow events. After failure, permit only a legitimately owed compensation tail. No ordinary sibling settlement after a committed terminating failure decision. Preserve original failure attribution.

B4, EDR-011 §8, LA-C5 through C8. `processInstance`, `committedRouteThree`, `applyTerminalFence`. A later-dispatched sibling may already have changed X. R55 shows failure and compensation after cancellation. Conditional recovery can attribute failure to the wrong sibling.

**Verification.** `TestLA_C5_N2b_StepFailedAckLost_SuccessfulSiblingNotSettled` and opt-in `TestLA_C8a_R55_` and `TestLA_C6_R3H1_ConditionalRoute3_FullNoFaultEquivalence`. Compare ordered history, attribution and undo calls.

### EC-05 · Activation and progress

Given identical D and snapshot, issue only the initial step, satisfied joins or direct failure targets, in definition order within a gather. Settle in gather order even when handlers finish out of order. Complete when at least one final has outputs and no eligible/current work remains. A dead end fails as stalled. Avoid premature joins and false success.

EDR-011 §§1–2, SEC-08. `isActivatable`, `activatableFor`, `completedFinalOutputs`, `processInstance`. Assumes the instance can resume from waiting. Fallback sentinel affects what the current join predicate sees. LA-Q2 accepts deferral while a sibling is parked.

**Verification.** `TestFixtureB_FanOutJoinDiamond`, `TestActivatable_JoinGate_`, `TestStall_DeadEndBranchFailsInsteadOfWedging`, `TestLA_C4b_SettleFailureDoesNotAbandonDispatchedSibling`. For a new join also assert handler call counts.

### EC-06 · Retry and time

A configured retry must satisfy error eligibility, attempt limit and not-before time. The next start has the prior failure's attempt plus one and uses the existing claim. The runner can report a deadline before the handler finishes applying effects. Avoid early retries or a restart granting extra attempts.

EDR-011 §3, ADJ-6. `retryEligible`, `backoffDelay`, `dueRetries` and hydrate use the emitted failure time. Distinguish forward retry, inline undo retry, recovery retry and OCC retry. Requires a shared time basis across restart. Clock jumps and late native effects are coverage gaps.

**Verification.** `TestRetryThenSuccess`, `TestRetryExhaustNoFallback`, `TestHydrate_RetryRescheduledAtCorrectAttemptAfterRestart`. Extend with a controlled late effect after timeout while attempt 2 runs, observing both application calls.

### EC-07 · Failure route fidelity

Terminal fallback wins, else activate all on_error targets true at the original decision, else fail with original step/error and eligible undo. After restart use the same decision at settlement, recovery and signal/timeout fences. Prevent a recoverable write fault changing the business path.

EDR-011 §8 and founder-amended EDR-012. `routeTerminalFailure`, `buildEnv`, `completeCommittedRoutes`, `routeThreeAwaiting`. PR #4 cannot reconstruct every conditional route. Adjacent gather batches including signal RC-1 re-entry can obscure a sibling's status at evaluation. Explicit approved limitation.

**Verification.** Run the opt-in C6 full-equivalence fixture. Extend it with D2-1…7 from EDR-012 as amended. Check targets, original failure, event order and independent undo counts. Vary sibling completion/status on opposite sides of the snapshot boundary.

### EC-08 · Signal and timeout arbitration

A successful B3 delivery atomically consumes eligible inbox evidence, appends SignalReceived and resumes the matching waiting instance at its expected version. A failed guard commits none. For an activation, at most one delivery/timeout settlement may advance it. Every other live wait must remain eligible when its input arrives.

Finalization B3. `DeliverSignal`, `Resolve`, `CompleteStep`, `processTimeout`. B3 excludes the later completion write. Same-name matching is scoped by instance and wait semantics. The host authenticates approvals. R6 strands a sibling. W5 and R8 can lose progress after timeout.

**Verification.** Storage `TestDeliverSignal_MidTxCrash` and `TestDeliverSignal_DoubleDeliveryIsNoOp`. Run engine `TestSignalScan_WaitDeliverResume`, opt-in `TestLA_R6_ParallelWaitContinueTimeout`, `TestLA_C4c_DurableRouting_NotRestored`. Verify wait rows, inbox, payload and resumed targets.

### EC-09 · Completion evidence

Durable StepCompleted takes priority. For a stranded attempt under approved Phase 1, a fresh successful result for this exact instance/step/attempt yields those outputs once. On cache miss/expiry use RC-1. Under cancel, settle the proven result then drain. Missing intelligence usage stays unknown. A known usage triple is counted once. Prevent fabricated success, double accounting and discarded success.

Amended EDR-014 Phase 1. `dispatchOne` caches successful output before settle. Baseline RC-1 ignores it. Fresh-cache cut fails. An application can incorrectly report success. Phase 2 external verification is deferred.

**Verification.** Strict `TestExecutionCrashCuts/cache$` and expired/result-event controls. `TestDispatchOne_IdempotencyCacheHit` covers dispatch only. Add Q1-1…6 including wrong attempt, missing usage, cache write fault and cancellation before making the strict lane required.

### EC-10 · Bounded incident recovery

For one interrupted recoverable tail, capture diagnostic evidence, budget at most one automatic recovery retry across process restarts, account for prior success, then finish or stop with preserved evidence. No further effectful work on a spent or unknowable budget. Protect against recovery loops.

Amended EDR-013, policy approved. A durable, readable reservation is a model assumption. PR #4's `completeRouteRecovery` retries transient read faults in memory. It is a narrower mechanism. W6 remains parked after restart. Failed evidence persistence and incident identity need explicit handling in the adapter.

**Verification.** `TestExecutionModelUndoEvidence` (design only), `TestLA_C8b_R53_` (transient reads), strict `TestLA_C8a_W6_` (discovery). D1-7/8/9 need a real durable budget, stop-write fault and at least two restarts.

### EC-11 · Compensation eligibility and accounting

Within a bracket, traverse eligible completed forward steps in reverse plan order. On exhausted undo stop and record the failing step. Respect explicit undo retries. Recovery must skip known done work and preserve ambiguity when start/done evidence or bracket retention cannot establish safety. Prevent undoing a step that never succeeded or applying an undo twice.

Blueprint §8, EDR-011 §6, amended EDR-013. `maybeCompensate`, `runCompensation`, `runUndo` consult the projection's completed set. LA-R9 backlog records fallback sentinels admitting failed origins. L9b reproduces a lost close. Neither the closing event nor a matching final status proves which undos ran.

**Verification.** `TestCompensation_ReverseOrderSkipsNeverCompleted`, `TestCompensation_UndoExhaustsFails`, strict `TestLA_L9[ab]_`, plus 32 design rows in `TestExecutionModelUndoEvidence`. Add a process-exit probe around the application's undo receipt and count effects outside the worker process.

### EC-12 · External effect boundary

AWIS may claim a result at the strength of its evidence only. For a workflow requiring one business effect per logical operation, the destination must make duplicate operations equivalent or reconcile them. A handler timeout, cache miss or compensation bracket by itself establishes no effect count.

Application/handler obligation. EDR-014 defines the local evidence boundary. Native, subprocess and plugin invocations share it. The effect and start-projection cuts have identical local evidence but different receipts. In a parallel batch a suppressed settlement can coexist with a completed effect.

**Verification.** `TestExecutionModelEffectAmbiguity` and `TestExecutionCrashCuts` receipt counts. Per real handler, apply same logical key twice including after lost acknowledgement, compare destination state, payload/version and returned outputs. AWIS's attempt key changes across retries.

### EC-13 · Definition and namespace compatibility

For exact submission, reject missing/mismatched namespace, ID or version before creating an instance. Dispatch/recovery uses the recorded immutable definition. Never redirect a resumed instance to a newer definition. Preserve stable payload interpretation or reject an unsupported format.

`61874ff` has `Submit(id,version)`, registry key (ID,version), and `defViewFor`. Checkpoint 2 adds `SubmitExact` and checks namespace before start. Event history alone lacks definition ID/version if the initial row never existed. Handler code can change even when a graph is pinned.

**Verification.** At `be8b0b3` run `go test -count=1 -run '^TestSubmitExactIsolatesVersionsAndNamespaces$' ./internal/engine`. On the base use the crash-cut identity check and `TestRebuildRefusesUnsupportedSchemaVersion` (storage). Add an upgrade fixture for version changes while an instance waits with pending retry/compensation.

### EC-14 · Cancellation, shutdown and isolation

Once cancel is observed, admit no new forward activation, drain in-flight work, suppress retries, release waits and finalize with the requested mode. Shutdown drains work already admitted. A failed instance must not starve later instances or independent scan stages. These properties keep an operator request meaningful.

B4, D-17 and LA-C2/C8. `Cancel`, `handleCancellation`, `tick`. Signal/cancel and handler-called cancel can interleave. W9 waiting-cancel interruption and R55 ordering are gaps. A total storage outage defeats liveness.

**Verification.** `TestCancel_B4InFlightFromHandler`, `TestCancel_DurableIntentSurvivesRestart`, `TestLA_Shutdown_`, `TestD17_`, strict R55 fixtures. After interrupted waiting-cancel assert remaining waits, current steps, terminal suffix and requested compensation.

Test selectors above are Go regular expressions or function names. Run engine cases with `go test -v -count=1 -run '<selector>' ./internal/engine`, and storage cases against `./internal/storage`. Prefixes ending in an underscore select a family. Use `LA_DEFERRED=1` for strict Loop A comparisons. Verify that the named case ran when using a different revision. “Gap” includes proposed test obligations that still need runtime verification.

## Implementation-ready follow-up packages

These packages are verification and review inputs for the existing owners. Each can be implemented independently of this conversation. Confirm the behavior on the eventual integration base before assigning remediation.

| Package | Fixture and intervention | Acceptance and decision boundary |
|---|---|---|
| Start/projection split (EC-02/03) | Use the existing strict `start-event` cut. Compare to both adjacent cuts, with a fresh engine and elapsed claim lease. Add cancel and retry variants only when the base case is understood. | Reconcile the logged start without a second initial dispatch. The founder can decide whether the current RC-1 no-evidence settlement applies to this previously unhandled prefix or whether a provably uninvoked handler may start. |
| Conditional replay (EC-04/07) | Run D2-1…7. Place a sibling result on either side of the gather snapshot, vary false/true/status/outputs and test a gated parked wait. Inject fail-before, ack-lost and a restart. Sequence timeout case D2-5 after R8. | Match control route, failing step and error, outputs, ordered events and actual undo list. Keep adjacent-batch limitations visible. A durable decision marker would change frozen evidence and requires separate approval. |
| Parked tail, budget and undo (EC-08/10/11/14) | W1 missing opener, W2 missing close, W3 interrupted undo, W4 stale opening projection, W7 bracket-write faults, W5 timeout tail by route, W6 parked failure without incoming signal, W9 interrupted waiting cancel. Drive startup discovery with no external nudge. Fault both first and recovery writes, including audit reservation commit with lost reply. Test bracket age beyond retention and read failure. | Reproject a durable close. For open brackets count independent undo calls and compare to eligible plan entries. Stop on ambiguous undo even if it actually succeeded. Assert durable incident identity, attempt count across two restarts, diagnostic payload and no third invocation. D1-11 measures discovery cost on 10K terminal instances. Reconcile exact threshold with approved amended EDR on the integration base. |
| Completion verification (EC-09/12) | Run Q1 acceptance across live error and process exit with fresh/missing/expired/wrong-attempt cache, cancelled projection, native output and an intelligence runner with and without usage. Include a durable result with a lost acknowledgement. | Restore exact outputs once, count usage once if known, keep diagnostic markers out of the frozen completion payload, and stop on conflicting evidence. Merge authority stays with founder. External verifier protocol is deferred. |
| Cancel, timeout and compensation ordering (EC-04/08/11/14) | Start from C8 R55 (including no-fault), R6 parallel waits, R8 fail-timeout with fallback/on_error, and R9 fallback-origin undo. Record application-side calls. Interrupt after wait delete and before each terminal write. Include cancel called from a handler. | Any admitted ordering has one legal terminal tail, no orphaned enabled wait, no unexpected undo and no deadlock. Preserve LA-Q2 deferral of pending targets while a sibling is genuinely parked. R9 stays backlog until assigned. |
| Next failure classes (EC-02/06/12/13) | Test a crash at Submit before the identity row or response, then a trigger crash between Submit and consume. Other independent cases include repeated same-name approvals, a late effect during another attempt, and handler upgrades while parked. Compare cold and warm definition caches. | For each, publish the permitted outcomes and a destination-level observer first. Founder decision needed before promising deduplicated admission on retry, stronger signal correlation or handler-version pinning. Verify with two distinct clients if the guarantee spans clients. |

## Decisions to carry into review

* **Already settled.** October 20 approved reconstructed conditional routing with amendments, one recovery retry across restarts, bracket-age treatment of expired undo evidence, Phase 1 completion from cache, unknown usage omitted, and disagreement stopping recovery. It accepted LA-Q2 and deferred Phase 2. An older “proposed” header does not reopen these decisions.
* **Foundation-specific.** Review the inferred no-projection/no-cache RC-1 outcome, and whether an ambiguous first Submit is outside the guaranteed recovery envelope. The initial event lacks enough information to select a definition if its identity row is missing. Avoid guessing from the latest registered definition.
* **Before broader claims.** Agree on the identity and consumption point of a recovery incident if storage cannot confirm the budget write, the operator-visible state during persistent unavailability, and whether the guarantees cover more than one live dispatcher. The conservative model assumes durable reservation. An unavailable store cannot supply that evidence.
* **Integration.** Select the merged candidate for permanent gating and approve new normative EC properties through the existing decision process. Model tests can be reviewed or run immediately on this branch. There is no dependency on an AI-specific workflow.
