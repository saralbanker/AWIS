# Independent technical review

**Disposition.** Accept implementation commit `ac55223c5a2bc4df3c6f1ffb282b61ddae14e0e9` for the private Linux, manual native, dedicated-owner profile with simulated effects. The verifier was separate from the implementer and selected as Terra High. This record reports the verifier's review and test results within this session.

The verifier inspected the directory lease and deployment boundary, storage lease lifetime, exact definition and provenance comparison, retained-state validation, registration rollback and readiness gate. The ownership result depends on the dedicated UID and approved launcher. The app remains responsible for authorization, durable admission, business policy, data transactions and reconciliation.

The verifier archived the exact implementation commit in scratch, then independently ran race-enabled tests for the managed host, storage and engine packages. All three passed. Supplemental tests established the following.

- A competing SQLite write transaction already holding `BEGIN IMMEDIATE` resulted in an open error after the SQLite wait. No ready handle or handler entry was observed. Workflow instance and event counts were unchanged. This control concerns a writer already holding the SQLite lock. The filesystem ownership profile remains the check-to-use boundary for managed use.
- Distinct large integer values in a durable completion and cached result are refused. A previous candidate incorrectly rounded them to the same value.
- Independently changing stored projection variables or a durable event payload to an integer that loses precision during Go decoding blocks actual startup.

The independent review identified acceptance of incomplete native starts, cache records without durable completion, insufficient history checks and the numeric comparison gap during development. The reviewed revision refuses those states and verified the precision check at the actual startup boundary.

The main acceptance runner witnessed exact version recovery, original event-prefix preservation and expected simulated effect receipts at the named post-validation, pre-mutation cut. Separate principal engineer controls reopened settled cancellation, cancellation with native undo, and a completed compensation after a native failure. Those controls concern cold reopen of settled state. The review establishes no broader crash boundary, real effect reconciliation, power-loss guarantee, multi-dispatcher support or protection from same-UID raw writers.
