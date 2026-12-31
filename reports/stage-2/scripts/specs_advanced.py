#!/usr/bin/env python3
"""Advanced primary workflow designs (A01-A10) plus supported alternatives."""


def get_advanced_designs():
    designs = []

    # A01: Procurement — Advanced / Short (4 ops) — Compensation with retryable undo + undo outputs!
    # Original requirement needs undo retry (max_attempts: 2 on undo) and branching/error-route alongside compensation.
    # Primary spec tests exact authoring rejection; alternative runs supported linear simulated compensation & tests BOTH compensated and compensation_failed!
    a01_primary = {
        "schema_version": 2,
        "namespace": "campaign",
        "id": "escrow-release-saga",
        "version": "1.0.0",
        "name": "Escrow release saga with branched compensation",
        "inputs": ["deal_id", "amount_label"],
        "steps": [
            {"id": "reserve-budget", "effect": "simulated", "compensate": True,
             "inputs": {"deal": "workflow.inputs.deal_id", "amt": "workflow.inputs.amount_label"},
             "outputs": {"reserve_ref": "string"}},
            {"id": "lock-vendor-lot", "effect": "simulated", "compensate": True,
             "inputs": {"reserve": "steps.reserve-budget.outputs.reserve_ref"},
             "outputs": {"lot_ref": "string"}},
            {"id": "record-escrow", "effect": "simulated", "compensate": True,
             "inputs": {"lot": "steps.lock-vendor-lot.outputs.lot_ref"},
             "outputs": {"escrow_id": "string", "high_value": "boolean"}},
            {"id": "settle-transfer", "effect": "simulated",
             "inputs": {"escrow": "steps.record-escrow.outputs.escrow_id"},
             "outputs": {"tx_id": "string"}},
        ],
        "routes": [
            {"from": "reserve-budget", "to": "lock-vendor-lot"},
            {"from": "lock-vendor-lot", "to": "record-escrow"},
            {"from": "record-escrow", "to": "settle-transfer", "when": {"output": "high_value", "equals": False}},
            {"from": "record-escrow", "to": "settle-transfer", "on_error": True},
        ],
    }
    a01_alt_spec = {
        "schema_version": 2,
        "namespace": "campaign",
        "id": "escrow-release-linear",
        "version": "1.0.0",
        "name": "Escrow release linear compensation saga",
        "inputs": ["deal_id", "amount_label"],
        "steps": [
            {"id": "reserve-budget", "effect": "simulated", "compensate": True,
             "inputs": {"deal": "workflow.inputs.deal_id", "amt": "workflow.inputs.amount_label"},
             "outputs": {"reserve_ref": "string"}},
            {"id": "lock-vendor-lot", "effect": "simulated", "compensate": True,
             "inputs": {"reserve": "steps.reserve-budget.outputs.reserve_ref"},
             "outputs": {"lot_ref": "string"}},
            {"id": "record-escrow", "effect": "simulated", "compensate": True,
             "inputs": {"lot": "steps.lock-vendor-lot.outputs.lot_ref"},
             "outputs": {"escrow_id": "string"}},
            {"id": "settle-transfer", "effect": "simulated",
             "inputs": {"escrow": "steps.record-escrow.outputs.escrow_id"},
             "outputs": {"tx_id": "string"}},
        ],
    }
    a01_alt_suite = {
        "cases": [
            {
                "name": "happy-settle-no-undo",
                "inputs": {"deal_id": "DL-1", "amount_label": "50000"},
                "adapters": {
                    "reserve-budget": {"outputs": {"reserve_ref": "RES-1"}},
                    "lock-vendor-lot": {"outputs": {"lot_ref": "LOT-1"}},
                    "record-escrow": {"outputs": {"escrow_id": "ESC-1"}},
                    "settle-transfer": {"outputs": {"tx_id": "TX-1"}},
                    "undo-reserve-budget": {},
                    "undo-lock-vendor-lot": {},
                    "undo-record-escrow": {},
                },
                "expect": {"status": "completed", "outputs": {"settle-transfer": {"tx_id": "TX-1"}}, "undo": []},
            },
            {
                "name": "settle-fails-reverse-compensation",
                "inputs": {"deal_id": "DL-2", "amount_label": "50000"},
                "adapters": {
                    "reserve-budget": {"outputs": {"reserve_ref": "RES-2"}},
                    "lock-vendor-lot": {"outputs": {"lot_ref": "LOT-2"}},
                    "record-escrow": {"outputs": {"escrow_id": "ESC-2"}},
                    "settle-transfer": {"fail_attempts": 1, "outputs": {"tx_id": "UNUSED"}},
                    "undo-record-escrow": {"inputs": {"escrow_id": "ESC-2"}},
                    "undo-lock-vendor-lot": {"inputs": {"lot_ref": "LOT-2"}},
                    "undo-reserve-budget": {"inputs": {"reserve_ref": "RES-2"}},
                },
                "expect": {
                    "status": "compensated",
                    "undo": ["record-escrow", "lock-vendor-lot", "reserve-budget"],
                    "events": [{"type": "WorkflowCompensating"}, {"type": "WorkflowCompensated"}],
                },
            },
            {
                "name": "partial-fail-only-completed-undone",
                "inputs": {"deal_id": "DL-3", "amount_label": "50000"},
                "adapters": {
                    "reserve-budget": {"outputs": {"reserve_ref": "RES-3"}},
                    "lock-vendor-lot": {"fail_attempts": 1, "outputs": {"lot_ref": "UNUSED"}},
                    "record-escrow": {"outputs": {"escrow_id": "UNUSED"}},
                    "settle-transfer": {"outputs": {"tx_id": "UNUSED"}},
                    "undo-reserve-budget": {"inputs": {"reserve_ref": "RES-3"}},
                    "undo-lock-vendor-lot": {},
                    "undo-record-escrow": {},
                },
                "expect": {"status": "compensated", "undo": ["reserve-budget"]},
            },
            {
                "name": "undo-error-triggers-compensation-failed",
                "inputs": {"deal_id": "DL-4", "amount_label": "50000"},
                "adapters": {
                    "reserve-budget": {"outputs": {"reserve_ref": "RES-4"}},
                    "lock-vendor-lot": {"outputs": {"lot_ref": "LOT-4"}},
                    "record-escrow": {"outputs": {"escrow_id": "ESC-4"}},
                    "settle-transfer": {"fail_attempts": 1, "outputs": {"tx_id": "UNUSED"}},
                    "undo-record-escrow": {"inputs": {"escrow_id": "ESC-4"}},
                    "undo-lock-vendor-lot": {"fail_attempts": 1},
                    "undo-reserve-budget": {},
                },
                "expect": {
                    "status": "compensation_failed",
                    "events": [{"type": "WorkflowCompensating"}, {"type": "WorkflowCompensationFailed"}],
                },
            },
        ]
    }
    designs.append({
        "campaign_id": "A01",
        "name": "Escrow release saga with branched compensation",
        "domain": "Procurement",
        "complexity": "Advanced",
        "length_category": "Short",
        "bundle": "stage2-a01-escrow-saga",
        "expected_unsupported": True,
        "spec": a01_primary,
        "suite": None,
        "requirements_count": 7,
        "architecture_decisions": 6,
        "control_flow_decisions": 2,
        "failure_scenarios": 4,
        "supported_features": ["Linear ordered reverse compensation (verified via A01-alt)", "Partial rollback of completed steps only", "compensation_failed terminal state"],
        "unsupported_requirements": ["Compensation on branched or error-routed graph (orderedChain in internal/authoring/undo.go)", "Per-undo retry policy (engine supports Retry, authoring forces 1 attempt)", "Typed undo outputs"],
        "differentiator": "Short (4 ops) but architecturally Advanced saga; contrasts unsupported branched/error-routed compensation with verified linear rollback (A01-alt).",
        "requirements": [
            "R1: Reserve budget (compensatable).",
            "R2: Lock vendor lot (compensatable).",
            "R3: Record escrow with high_value flag (compensatable).",
            "R4: Conditional/error routing around settle-transfer.",
            "R5: Reverse rollback on failure with recorded outputs.",
            "R6: Compensation failure must surface compensation_failed.",
        ],
        "remaining_implementation": ["Real bank/escrow ledger APIs", "Idempotency keys & reconciliation for uncertain transfers", "Undo retry & backoff (if needed outside authoring)", "Human review for compensation_failed"],
        "saturation_boundary": "Authoring rejects compensation on ANY non-linear graph (undo.go orderedChain); linear alternative qualifies full reverse rollback and compensation_failed.",
        "alternatives": [
            {"id": "linear-saga", "label": "Supported linear compensation saga (4 ops)", "kind": "supported_alternative", "bundle": "stage2-a01-alt-linear", "spec": a01_alt_spec, "suite": a01_alt_suite, "semantic_gap": "Removes high_value branching and on_error route to satisfy orderedChain; only 1 undo attempt allowed."},
        ],
    })

    # A02: Financial reconciliation — Advanced / Short (5 ops) — Cyclic rework loop!
    a02_primary = {
        "schema_version": 2,
        "namespace": "campaign",
        "id": "fx-settlement-cycle",
        "version": "1.0.0",
        "name": "FX settlement cyclic quote rework",
        "inputs": ["pair", "notional"],
        "steps": [
            {"id": "fetch-spot-quote", "effect": "extension", "max_attempts": 3,
             "inputs": {"pair": "workflow.inputs.pair", "notional": "workflow.inputs.notional"},
             "outputs": {"quote_id": "string", "spread_ok": "boolean"}},
            {"id": "check-spread-gate", "effect": "pure",
             "inputs": {"quote": "steps.fetch-spot-quote.outputs.quote_id", "ok": "steps.fetch-spot-quote.outputs.spread_ok"},
             "outputs": {"approved": "boolean"}},
            {"id": "rework-quote-adjust", "effect": "pure",
             "inputs": {"quote": "steps.fetch-spot-quote.outputs.quote_id"},
             "outputs": {"retry_note": "string"}},
            {"id": "book-fx-trade", "effect": "extension",
             "inputs": {"quote": "steps.fetch-spot-quote.outputs.quote_id"},
             "outputs": {"trade_ref": "string"}},
            {"id": "emit-confirm", "effect": "simulated",
             "inputs": {"trade": "steps.book-fx-trade.outputs.trade_ref"},
             "outputs": {"confirm_id": "string"}},
        ],
        "routes": [
            {"from": "fetch-spot-quote", "to": "check-spread-gate"},
            {"from": "check-spread-gate", "to": "book-fx-trade", "when": {"output": "approved", "equals": True}},
            {"from": "check-spread-gate", "to": "rework-quote-adjust", "when": {"output": "approved", "equals": False}},
            {"from": "rework-quote-adjust", "to": "fetch-spot-quote"},
            {"from": "book-fx-trade", "to": "emit-confirm"},
        ],
    }
    a02_alt_spec = {
        "schema_version": 2,
        "namespace": "campaign",
        "id": "fx-settlement-unrolled",
        "version": "1.0.0",
        "name": "FX settlement unrolled 2-quote DAG",
        "inputs": ["pair", "notional"],
        "steps": [
            {"id": "fetch-quote-one", "effect": "pure", "max_attempts": 3, "inputs": {"pair": "workflow.inputs.pair", "notional": "workflow.inputs.notional"}, "outputs": {"quote_id": "string", "spread_ok": "boolean"}},
            {"id": "fetch-quote-two", "effect": "pure", "inputs": {"pair": "workflow.inputs.pair", "prev_quote": "steps.fetch-quote-one.outputs.quote_id"}, "outputs": {"quote_id": "string", "spread_ok": "boolean"}},
            {"id": "book-primary", "effect": "extension", "inputs": {"quote": "steps.fetch-quote-one.outputs.quote_id"}, "outputs": {"trade_ref": "string"}},
            {"id": "book-requote", "effect": "extension", "inputs": {"quote": "steps.fetch-quote-two.outputs.quote_id"}, "outputs": {"trade_ref": "string"}},
            {"id": "escalate-desk", "effect": "simulated", "inputs": {"quote": "steps.fetch-quote-two.outputs.quote_id"}, "outputs": {"desk_ticket": "string"}},
        ],
        "routes": [
            {"from": "fetch-quote-one", "to": "book-primary", "when": {"output": "spread_ok", "equals": True}},
            {"from": "fetch-quote-one", "to": "fetch-quote-two", "when": {"output": "spread_ok", "equals": False}},
            {"from": "fetch-quote-two", "to": "book-requote", "when": {"output": "spread_ok", "equals": True}},
            {"from": "fetch-quote-two", "to": "escalate-desk", "when": {"output": "spread_ok", "equals": False}},
        ],
    }
    a02_alt_suite = {
        "cases": [
            {
                "name": "first-quote-accepted",
                "inputs": {"pair": "USDINR", "notional": "100000"},
                "adapters": {
                    "fetch-quote-one": {"outputs": {"quote_id": "Q1", "spread_ok": True}},
                    "fetch-quote-two": {"outputs": {"quote_id": "x", "spread_ok": False}},
                    "book-primary": {"outputs": {"trade_ref": "FX-1"}},
                    "book-requote": {"outputs": {"trade_ref": "x"}},
                    "escalate-desk": {"outputs": {"desk_ticket": "x"}},
                },
                "expect": {"status": "completed", "outputs": {"book-primary": {"trade_ref": "FX-1"}}},
            },
            {
                "name": "requote-accepted",
                "inputs": {"pair": "USDINR", "notional": "100000"},
                "adapters": {
                    "fetch-quote-one": {"outputs": {"quote_id": "Q1", "spread_ok": False}},
                    "fetch-quote-two": {"outputs": {"quote_id": "Q2", "spread_ok": True}},
                    "book-primary": {"outputs": {"trade_ref": "x"}},
                    "book-requote": {"outputs": {"trade_ref": "FX-2"}},
                    "escalate-desk": {"outputs": {"desk_ticket": "x"}},
                },
                "expect": {"status": "completed", "outputs": {"book-requote": {"trade_ref": "FX-2"}}},
            },
            {
                "name": "both-stale-escalated",
                "inputs": {"pair": "USDINR", "notional": "100000"},
                "adapters": {
                    "fetch-quote-one": {"outputs": {"quote_id": "Q1", "spread_ok": False}},
                    "fetch-quote-two": {"outputs": {"quote_id": "Q2", "spread_ok": False}},
                    "book-primary": {"outputs": {"trade_ref": "x"}},
                    "book-requote": {"outputs": {"trade_ref": "x"}},
                    "escalate-desk": {"outputs": {"desk_ticket": "DESK-9"}},
                },
                "expect": {"status": "completed", "outputs": {"escalate-desk": {"desk_ticket": "DESK-9"}}},
            },
        ]
    }
    designs.append({
        "campaign_id": "A02",
        "name": "FX settlement cyclic quote rework",
        "domain": "Financial reconciliation",
        "complexity": "Advanced",
        "length_category": "Short",
        "bundle": "stage2-a02-fx-cycle",
        "expected_unsupported": True,
        "spec": a02_primary,
        "suite": None,
        "requirements_count": 6,
        "architecture_decisions": 5,
        "control_flow_decisions": 2,
        "failure_scenarios": 3,
        "supported_features": ["Bounded unrolled 2-attempt DAG alternative (A02-alt)"],
        "unsupported_requirements": ["Cyclic dependency / rework loop (rejected in BOTH authoring/routes.go AND core validate.go)", "Retry on effect:extension (max_attempts>1 requires pure)", "Entering initial step disallowed"],
        "differentiator": "Short (5 ops) Advanced cyclic workflow; proves AWIS forbids cycles at EVERY layer (authoring AND core validator).",
        "requirements": [
            "R1: Fetch live FX spot quote (extension, retried).",
            "R2: Check spread tolerance.",
            "R3: On stale spread, loop back to adjust and re-quote.",
            "R4: Book FX trade once spread passes.",
            "R5: Emit settlement confirmation.",
        ],
        "remaining_implementation": ["Dynamic N-attempt quote loop (must live in app code or unroll statically)", "FIX/LP liquidity provider integration", "Decimal FX math"],
        "saturation_boundary": "Fundamental engine DAG invariant: cycles forbidden in validate.go, routes.go, and engine semantics. Static unrolling duplicates booking step because alternative merges are also forbidden.",
        "alternatives": [
            {"id": "unrolled-dag", "label": "Unrolled 2-quote DAG without cycle/merge", "kind": "supported_alternative", "bundle": "stage2-a02-alt-unrolled", "spec": a02_alt_spec, "suite": a02_alt_suite, "semantic_gap": "Fixed cap of 2 quotes; booking step duplicated (book-primary / book-requote) due to no alternative merge; retry moved to pure."},
        ],
    })

    # A03: Cybersecurity — Advanced / Medium (7 ops) — Nested parallel forks + alternative merge!
    a03_primary = {
        "schema_version": 2,
        "namespace": "campaign",
        "id": "incident-containment-nested",
        "version": "1.0.0",
        "name": "Nested parallel incident containment",
        "inputs": ["incident_id", "host_id"],
        "steps": [
            {"id": "detect-breach", "effect": "pure", "inputs": {"inc": "workflow.inputs.incident_id"}, "outputs": {"inc_ref": "string"}},
            {"id": "endpoint-track", "effect": "pure", "inputs": {"ref": "steps.detect-breach.outputs.inc_ref"}, "outputs": {"ep_state": "string"}},
            {"id": "isolate-host", "effect": "pure", "inputs": {"host": "workflow.inputs.host_id"}, "outputs": {"iso_ok": "string"}},
            {"id": "capture-memory", "effect": "pure", "inputs": {"host": "workflow.inputs.host_id"}, "outputs": {"mem_ref": "string"}},
            {"id": "identity-track", "effect": "pure", "inputs": {"ref": "steps.detect-breach.outputs.inc_ref"}, "outputs": {"id_state": "string"}},
            {"id": "revoke-tokens", "effect": "pure", "inputs": {"ref": "steps.identity-track.outputs.id_state"}, "outputs": {"rev_ok": "string"}},
            {"id": "declare-contained", "effect": "simulated",
             "inputs": {"iso": "steps.isolate-host.outputs.iso_ok", "mem": "steps.capture-memory.outputs.mem_ref", "rev": "steps.revoke-tokens.outputs.rev_ok"},
             "outputs": {"report_id": "string"}},
        ],
        "routes": [
            {"from": "detect-breach", "to": "endpoint-track"},
            {"from": "detect-breach", "to": "identity-track"},
            {"from": "endpoint-track", "to": "isolate-host"},
            {"from": "endpoint-track", "to": "capture-memory"},
            {"from": "isolate-host", "to": "declare-contained"},
            {"from": "capture-memory", "to": "declare-contained"},
            {"from": "identity-track", "to": "revoke-tokens"},
            {"from": "revoke-tokens", "to": "declare-contained"},
        ],
    }
    a03_alt_spec = {
        "schema_version": 2,
        "namespace": "campaign",
        "id": "incident-containment-flat",
        "version": "1.0.0",
        "name": "Flattened 3-arm incident containment",
        "inputs": ["incident_id", "host_id"],
        "steps": [
            {"id": "detect-breach", "effect": "pure", "inputs": {"inc": "workflow.inputs.incident_id"}, "outputs": {"inc_ref": "string"}},
            {"id": "isolate-host", "effect": "pure", "inputs": {"host": "workflow.inputs.host_id"}, "outputs": {"iso_ok": "string"}},
            {"id": "capture-memory", "effect": "pure", "inputs": {"host": "workflow.inputs.host_id"}, "outputs": {"mem_ref": "string"}},
            {"id": "revoke-tokens", "effect": "pure", "inputs": {"ref": "steps.detect-breach.outputs.inc_ref"}, "outputs": {"rev_ok": "string"}},
            {"id": "declare-contained", "effect": "simulated",
             "inputs": {"iso": "steps.isolate-host.outputs.iso_ok", "mem": "steps.capture-memory.outputs.mem_ref", "rev": "steps.revoke-tokens.outputs.rev_ok"},
             "outputs": {"report_id": "string"}},
        ],
        "routes": [
            {"from": "detect-breach", "to": "isolate-host"},
            {"from": "detect-breach", "to": "capture-memory"},
            {"from": "detect-breach", "to": "revoke-tokens"},
            {"from": "isolate-host", "to": "declare-contained"},
            {"from": "capture-memory", "to": "declare-contained"},
            {"from": "revoke-tokens", "to": "declare-contained"},
        ],
    }
    a03_alt_suite = {
        "cases": [
            {
                "name": "flattened-3-arm-containment",
                "inputs": {"incident_id": "INC-7", "host_id": "SRV-12"},
                "adapters": {
                    "detect-breach": {"outputs": {"inc_ref": "IR-7"}},
                    "isolate-host": {"delay_ms": 100, "outputs": {"iso_ok": "isolated"}},
                    "capture-memory": {"delay_ms": 100, "outputs": {"mem_ref": "DUMP-7"}},
                    "revoke-tokens": {"delay_ms": 100, "outputs": {"rev_ok": "revoked"}},
                    "declare-contained": {"outputs": {"report_id": "RPT-7"}},
                },
                "expect": {"status": "completed", "min_parallel": 3, "outputs": {"declare-contained": {"report_id": "RPT-7"}}},
            },
        ]
    }
    designs.append({
        "campaign_id": "A03",
        "name": "Nested parallel incident containment",
        "domain": "Cybersecurity",
        "complexity": "Advanced",
        "length_category": "Medium",
        "bundle": "stage2-a03-incident-nested",
        "expected_unsupported": True,
        "spec": a03_primary,
        "suite": None,
        "requirements_count": 7,
        "architecture_decisions": 6,
        "control_flow_decisions": 4,
        "failure_scenarios": 2,
        "supported_features": ["Flattening nested 2-level fork into single 3-arm parallel fork (A03-alt)"],
        "unsupported_requirements": ["Nested parallel forks (endpoint-track forks inside detect-breach fork; rejected by forkJoin linear-arm rule)", "First-to-complete alternative join"],
        "differentiator": "Proves nested forks are rejected by authoring/routes.go forkJoin while demonstrating lossless flattening when outer track nodes are pure pass-throughs.",
        "requirements": [
            "R1: Detect breach.",
            "R2: Fork into endpoint track and identity track.",
            "R3: Inside endpoint track, fork host isolation and memory dump.",
            "R4: Revoke IAM tokens on identity track.",
            "R5: Join all containment outputs and declare contained.",
        ],
        "remaining_implementation": ["EDR host isolation agent", "Memory dump forensic upload", "IdP token revocation", "Dynamic sub-fork semantics (unsupported)"],
        "saturation_boundary": "Authoring enforces strictly linear parallel arms (no nested fork). Flattened 3-arm DAG achieves identical parallel overlap (min_parallel: 3).",
        "alternatives": [
            {"id": "flat-3arm", "label": "Flattened 3-arm parallel containment (5 ops)", "kind": "supported_alternative", "bundle": "stage2-a03-alt-flat", "spec": a03_alt_spec, "suite": a03_alt_suite, "semantic_gap": "Removes explicit endpoint-track / identity-track coordination barriers."},
        ],
    })

    # A04: Healthcare administration — Advanced / Medium (9 ops) — Dynamic cohort fan-out + 72h wait + array ports!
    a04_primary = {
        "schema_version": 2,
        "namespace": "campaign",
        "id": "clinical-trial-cohort-fanout",
        "version": "1.0.0",
        "name": "Clinical trial dynamic cohort enrollment",
        "inputs": ["trial_id", "patient_ids"],
        "input_types": {"patient_ids": "array"},
        "steps": [
            {"id": "load-trial-protocol", "effect": "pure", "inputs": {"tid": "workflow.inputs.trial_id"}, "outputs": {"proto_ref": "string"}},
            {"id": "screen-cohort", "effect": "pure", "inputs": {"pids": "workflow.inputs.patient_ids", "proto": "steps.load-trial-protocol.outputs.proto_ref"}, "outputs": {"eligible_list": "array"}},
            {"id": "await-ethics-board", "wait_timeout": "72h", "outputs": {"approved": "boolean", "board_ref": "string"}},
            {"id": "send-consent-forms", "effect": "simulated", "inputs": {"list": "steps.screen-cohort.outputs.eligible_list"}, "outputs": {"sent_count": "integer"}},
            {"id": "await-patient-consent", "wait_timeout": "48h", "outputs": {"signed_count": "integer"}},
            {"id": "randomize-arms", "effect": "pure", "inputs": {"signed": "steps.await-patient-consent.outputs.signed_count"}, "outputs": {"assignment_map": "object"}},
            {"id": "schedule-baseline-visits", "effect": "simulated", "inputs": {"map": "steps.randomize-arms.outputs.assignment_map"}, "outputs": {"visit_batch": "string"}},
            {"id": "notify-pi", "effect": "simulated", "inputs": {"batch": "steps.schedule-baseline-visits.outputs.visit_batch"}, "outputs": {"pi_ack": "string"}},
            {"id": "lock-enrollment-log", "effect": "simulated", "inputs": {"ack": "steps.notify-pi.outputs.pi_ack"}, "outputs": {"log_ref": "string"}},
        ],
    }
    designs.append({
        "campaign_id": "A04",
        "name": "Clinical trial dynamic cohort enrollment",
        "domain": "Healthcare administration",
        "complexity": "Advanced",
        "length_category": "Medium",
        "bundle": "stage2-a04-clinical-cohort",
        "expected_unsupported": True,
        "spec": a04_primary,
        "suite": None,
        "requirements_count": 9,
        "architecture_decisions": 7,
        "control_flow_decisions": 2,
        "failure_scenarios": 3,
        "supported_features": [],
        "unsupported_requirements": ["array / integer / object port types (string & boolean only)", "wait_timeout 72h / 48h (> 1m authoring cap)", "Dynamic fan-out over variable-length patient_ids", "In-flight version migration for multi-day trials"],
        "differentiator": "Tests rich data types (array, integer, object), long-running waits (72h/48h), and dynamic fan-out all in one 9-step clinical protocol.",
        "requirements": [
            "R1: Accept trial_id (string) and patient_ids (array).",
            "R2: Screen variable-length cohort dynamically.",
            "R3: Wait up to 72h for ethics board approval.",
            "R4: Send consent forms and track integer count.",
            "R5: Wait up to 48h for patient consents.",
            "R6: Randomize arms producing assignment object.",
            "R7-R9: Schedule baseline visits, notify PI, and lock enrollment log.",
        ],
        "remaining_implementation": ["Rich JSON schema port serialization", "External durable scheduler/timer for >1m waits", "Per-patient sub-workflow launcher", "IRB/HIPAA compliance & eConsent"],
        "saturation_boundary": "Immediately rejected at workflowgen/spec.go due to array/integer/object port types; even after stringifying types, 72h/48h wait_timeout hits authoring 1m ceiling.",
    })

    # A05: Insurance — Advanced / Long (12 ops) — Multi-domain branching compensation + timeout_action: continue!
    a05_primary = {
        "schema_version": 2,
        "namespace": "campaign",
        "id": "catastrophe-reinsurance-settlement",
        "version": "1.0.0",
        "name": "Catastrophe reinsurance multi-layer settlement",
        "inputs": ["event_id", "layer_code"],
        "steps": [
            {"id": "register-cat-event", "effect": "simulated", "compensate": True, "inputs": {"eid": "workflow.inputs.event_id"}, "outputs": {"cat_ref": "string"}},
            {"id": "assess-exposure", "effect": "pure", "inputs": {"ref": "steps.register-cat-event.outputs.cat_ref"}, "outputs": {"exceeds_cap": "boolean", "loss_band": "string"}},
            {"id": "reserve-primary-layer", "effect": "simulated", "compensate": True, "inputs": {"ref": "steps.register-cat-event.outputs.cat_ref"}, "outputs": {"pri_res": "string"}},
            {"id": "reserve-excess-layer", "effect": "simulated", "compensate": True, "inputs": {"ref": "steps.register-cat-event.outputs.cat_ref"}, "outputs": {"exc_res": "string"}},
            {"id": "compute-cession", "effect": "pure", "inputs": {"band": "steps.assess-exposure.outputs.loss_band"}, "outputs": {"cession_id": "string"}},
            {"id": "await-treaty-confirm", "wait_timeout": "24h", "outputs": {"confirmed": "boolean"}},
            {"id": "notify-reinsurer", "effect": "extension", "max_attempts": 5, "timeout": "2m", "inputs": {"cid": "steps.compute-cession.outputs.cession_id"}, "outputs": {"ack_ref": "string"}},
            {"id": "record-bordereau", "effect": "simulated", "compensate": True, "inputs": {"ack": "steps.notify-reinsurer.outputs.ack_ref"}, "outputs": {"bord_id": "string"}},
            {"id": "post-cedant-credit", "effect": "simulated", "compensate": True, "inputs": {"bord": "steps.record-bordereau.outputs.bord_id"}, "outputs": {"credit_id": "string"}},
            {"id": "update-solvency-ledger", "effect": "simulated", "inputs": {"credit": "steps.post-cedant-credit.outputs.credit_id"}, "outputs": {"solv_ref": "string"}},
            {"id": "emit-regulatory-notice", "effect": "simulated", "inputs": {"solv": "steps.update-solvency-ledger.outputs.solv_ref"}, "outputs": {"reg_id": "string"}},
            {"id": "close-cat-settlement", "effect": "simulated", "inputs": {"reg": "steps.emit-regulatory-notice.outputs.reg_id"}, "outputs": {"final_id": "string"}},
        ],
        "routes": [
            {"from": "register-cat-event", "to": "assess-exposure"},
            {"from": "assess-exposure", "to": "reserve-primary-layer", "when": {"output": "exceeds_cap", "equals": False}},
            {"from": "assess-exposure", "to": "reserve-excess-layer", "when": {"output": "exceeds_cap", "equals": True}},
            {"from": "reserve-primary-layer", "to": "compute-cession"},
            {"from": "reserve-excess-layer", "to": "compute-cession"},
            {"from": "compute-cession", "to": "await-treaty-confirm"},
            {"from": "await-treaty-confirm", "to": "notify-reinsurer"},
            {"from": "notify-reinsurer", "to": "record-bordereau"},
            {"from": "record-bordereau", "to": "post-cedant-credit"},
            {"from": "post-cedant-credit", "to": "update-solvency-ledger"},
            {"from": "update-solvency-ledger", "to": "emit-regulatory-notice"},
            {"from": "emit-regulatory-notice", "to": "close-cat-settlement"},
        ],
    }
    a05_alt_spec = {
        "schema_version": 2,
        "namespace": "campaign",
        "id": "catastrophe-reinsurance-linear",
        "version": "1.0.0",
        "name": "Catastrophe reinsurance linear compensation core",
        "inputs": ["event_id", "layer_code"],
        "steps": [
            {"id": "register-cat-event", "effect": "simulated", "compensate": True, "inputs": {"eid": "workflow.inputs.event_id"}, "outputs": {"cat_ref": "string"}},
            {"id": "reserve-primary-layer", "effect": "simulated", "compensate": True, "inputs": {"ref": "steps.register-cat-event.outputs.cat_ref"}, "outputs": {"pri_res": "string"}},
            {"id": "reserve-excess-layer", "effect": "simulated", "compensate": True, "inputs": {"ref": "steps.reserve-primary-layer.outputs.pri_res"}, "outputs": {"exc_res": "string"}},
            {"id": "record-bordereau", "effect": "simulated", "compensate": True, "inputs": {"res": "steps.reserve-excess-layer.outputs.exc_res"}, "outputs": {"bord_id": "string"}},
            {"id": "post-cedant-credit", "effect": "simulated", "compensate": True, "inputs": {"bord": "steps.record-bordereau.outputs.bord_id"}, "outputs": {"credit_id": "string"}},
            {"id": "update-solvency-ledger", "effect": "simulated", "inputs": {"credit": "steps.post-cedant-credit.outputs.credit_id"}, "outputs": {"solv_ref": "string"}},
        ],
    }
    a05_alt_suite = {
        "cases": [
            {
                "name": "five-step-reverse-rollback",
                "inputs": {"event_id": "CAT-2026-09", "layer_code": "XS-2"},
                "adapters": {
                    "register-cat-event": {"outputs": {"cat_ref": "CAT-9"}},
                    "reserve-primary-layer": {"outputs": {"pri_res": "PRI-9"}},
                    "reserve-excess-layer": {"outputs": {"exc_res": "EXC-9"}},
                    "record-bordereau": {"outputs": {"bord_id": "BRD-9"}},
                    "post-cedant-credit": {"outputs": {"credit_id": "CRD-9"}},
                    "update-solvency-ledger": {"fail_attempts": 1, "outputs": {"solv_ref": "UNUSED"}},
                    "undo-post-cedant-credit": {"inputs": {"credit_id": "CRD-9"}},
                    "undo-record-bordereau": {"inputs": {"bord_id": "BRD-9"}},
                    "undo-reserve-excess-layer": {"inputs": {"exc_res": "EXC-9"}},
                    "undo-reserve-primary-layer": {"inputs": {"pri_res": "PRI-9"}},
                    "undo-register-cat-event": {"inputs": {"cat_ref": "CAT-9"}},
                },
                "expect": {
                    "status": "compensated",
                    "undo": ["post-cedant-credit", "record-bordereau", "reserve-excess-layer", "reserve-primary-layer", "register-cat-event"],
                },
            }
        ]
    }
    designs.append({
        "campaign_id": "A05",
        "name": "Catastrophe reinsurance multi-layer settlement",
        "domain": "Insurance",
        "complexity": "Advanced",
        "length_category": "Long",
        "bundle": "stage2-a05-reinsurance-12",
        "expected_unsupported": True,
        "spec": a05_primary,
        "suite": None,
        "requirements_count": 12,
        "architecture_decisions": 8,
        "control_flow_decisions": 4,
        "failure_scenarios": 4,
        "supported_features": ["5-step linear reverse compensation chain verified (A05-alt)"],
        "unsupported_requirements": ["Alternative merge at compute-cession", "Branching compensation", "wait_timeout 24h (>1m)", "Native timeout 2m (>1m)", "Retry on effect:extension"],
        "differentiator": "Tests five interacting Advanced constraints simultaneously in a 12-step financial reinsurance workflow.",
        "requirements": [f"R{i+1}: Reinsurance op {s['id']}." for i, s in enumerate(a05_primary["steps"])],
        "remaining_implementation": ["Treaty layer selection engine", "Reinsurer EDI/SWIFT messaging", "Solvency II reporting", "Long-running wait & backoff"],
        "saturation_boundary": "Authoring rejects alternative merge, branching compensation, >1m waits/timeouts, and non-pure retries. Linear 6-step core qualifies 5-deep reverse rollback.",
        "alternatives": [
            {"id": "linear-5undo", "label": "6-step linear core with 5 compensatable steps", "kind": "supported_alternative", "bundle": "stage2-a05-alt-linear", "spec": a05_alt_spec, "suite": a05_alt_suite, "semantic_gap": "Drops layer branching, alternative merge, 24h treaty wait, and extension retry."},
        ],
    })

    # A06: Aerospace operations — Advanced / Long (14 ops) — 5-arm telemetry fork + quorum join (3-of-5) + cascading errors!
    a06_primary = {
        "schema_version": 2,
        "namespace": "campaign",
        "id": "satellite-orbit-maneuver",
        "version": "1.0.0",
        "name": "Satellite orbital maneuver with 5-arm quorum",
        "inputs": ["sat_id", "burn_plan"],
        "steps": [
            {"id": "load-ephemeris", "effect": "pure", "inputs": {"sid": "workflow.inputs.sat_id"}, "outputs": {"eph": "string"}},
            {"id": "verify-fuel-margin", "effect": "pure", "inputs": {"eph": "steps.load-ephemeris.outputs.eph", "plan": "workflow.inputs.burn_plan"}, "outputs": {"margin_ok": "boolean"}},
            {"id": "gs-goldstone", "effect": "pure", "inputs": {"sid": "workflow.inputs.sat_id"}, "outputs": {"t1": "string"}},
            {"id": "gs-madrid", "effect": "pure", "inputs": {"sid": "workflow.inputs.sat_id"}, "outputs": {"t2": "string"}},
            {"id": "gs-canberra", "effect": "pure", "inputs": {"sid": "workflow.inputs.sat_id"}, "outputs": {"t3": "string"}},
            {"id": "gs-svalbard", "effect": "pure", "inputs": {"sid": "workflow.inputs.sat_id"}, "outputs": {"t4": "string"}},
            {"id": "gs-bangalore", "effect": "pure", "inputs": {"sid": "workflow.inputs.sat_id"}, "outputs": {"t5": "string"}},
            {"id": "quorum-telemetry", "effect": "pure",
             "inputs": {"t1": "steps.gs-goldstone.outputs.t1", "t2": "steps.gs-madrid.outputs.t2", "t3": "steps.gs-canberra.outputs.t3", "t4": "steps.gs-svalbard.outputs.t4", "t5": "steps.gs-bangalore.outputs.t5"},
             "outputs": {"locked": "boolean"}},
            {"id": "arm-thrusters", "effect": "simulated", "compensate": True, "inputs": {"plan": "workflow.inputs.burn_plan"}, "outputs": {"arm_ref": "string"}},
            {"id": "execute-burn", "effect": "extension", "inputs": {"arm": "steps.arm-thrusters.outputs.arm_ref"}, "outputs": {"burn_log": "string"}},
            {"id": "verify-orbit", "effect": "pure", "inputs": {"log": "steps.execute-burn.outputs.burn_log"}, "outputs": {"orbit_ok": "boolean"}},
            {"id": "enter-safe-mode", "effect": "simulated", "inputs": {"sid": "workflow.inputs.sat_id"}, "outputs": {"safe_ref": "string"}},
            {"id": "recovery-burn", "effect": "simulated", "inputs": {"safe": "steps.enter-safe-mode.outputs.safe_ref"}, "outputs": {"rec_ref": "string"}},
            {"id": "log-maneuver", "effect": "simulated", "inputs": {"log": "steps.execute-burn.outputs.burn_log"}, "outputs": {"archive_id": "string"}},
        ],
        "routes": [
            {"from": "load-ephemeris", "to": "verify-fuel-margin"},
            {"from": "verify-fuel-margin", "to": "gs-goldstone"},
            {"from": "verify-fuel-margin", "to": "gs-madrid"},
            {"from": "verify-fuel-margin", "to": "gs-canberra"},
            {"from": "verify-fuel-margin", "to": "gs-svalbard"},
            {"from": "verify-fuel-margin", "to": "gs-bangalore"},
            {"from": "gs-goldstone", "to": "quorum-telemetry"},
            {"from": "gs-madrid", "to": "quorum-telemetry"},
            {"from": "gs-canberra", "to": "quorum-telemetry"},
            {"from": "gs-svalbard", "to": "quorum-telemetry"},
            {"from": "gs-bangalore", "to": "quorum-telemetry"},
            {"from": "quorum-telemetry", "to": "arm-thrusters", "when": {"output": "locked", "equals": True}},
            {"from": "quorum-telemetry", "to": "enter-safe-mode", "when": {"output": "locked", "equals": False}},
            {"from": "arm-thrusters", "to": "execute-burn"},
            {"from": "execute-burn", "to": "verify-orbit"},
            {"from": "verify-orbit", "to": "log-maneuver", "when": {"output": "orbit_ok", "equals": True}},
            {"from": "verify-orbit", "to": "enter-safe-mode", "when": {"output": "orbit_ok", "equals": False}},
            {"from": "enter-safe-mode", "to": "recovery-burn"},
        ],
    }
    a06_alt_spec = {
        "schema_version": 2,
        "namespace": "campaign",
        "id": "satellite-maneuver-4arm",
        "version": "1.0.0",
        "name": "Satellite maneuver 4-station telemetry DAG",
        "inputs": ["sat_id", "burn_plan"],
        "steps": [
            {"id": "load-ephemeris", "effect": "pure", "inputs": {"sid": "workflow.inputs.sat_id"}, "outputs": {"eph": "string"}},
            {"id": "gs-goldstone", "effect": "pure", "inputs": {"sid": "workflow.inputs.sat_id"}, "outputs": {"t1": "string"}},
            {"id": "gs-madrid", "effect": "pure", "inputs": {"sid": "workflow.inputs.sat_id"}, "outputs": {"t2": "string"}},
            {"id": "gs-canberra", "effect": "pure", "inputs": {"sid": "workflow.inputs.sat_id"}, "outputs": {"t3": "string"}},
            {"id": "gs-bangalore", "effect": "pure", "inputs": {"sid": "workflow.inputs.sat_id"}, "outputs": {"t4": "string"}},
            {"id": "check-telemetry", "effect": "pure",
             "inputs": {"t1": "steps.gs-goldstone.outputs.t1", "t2": "steps.gs-madrid.outputs.t2", "t3": "steps.gs-canberra.outputs.t3", "t4": "steps.gs-bangalore.outputs.t4"},
             "outputs": {"locked": "boolean"}},
            {"id": "enter-safe-mode", "effect": "simulated", "inputs": {"sid": "workflow.inputs.sat_id"}, "outputs": {"safe_ref": "string"}},
            {"id": "execute-burn", "effect": "simulated", "inputs": {"plan": "workflow.inputs.burn_plan"}, "outputs": {"burn_log": "string"}},
        ],
        "routes": [
            {"from": "load-ephemeris", "to": "gs-goldstone"},
            {"from": "load-ephemeris", "to": "gs-madrid"},
            {"from": "load-ephemeris", "to": "gs-canberra"},
            {"from": "load-ephemeris", "to": "gs-bangalore"},
            {"from": "gs-goldstone", "to": "check-telemetry"},
            {"from": "gs-madrid", "to": "check-telemetry"},
            {"from": "gs-canberra", "to": "check-telemetry"},
            {"from": "gs-bangalore", "to": "check-telemetry"},
            {"from": "check-telemetry", "to": "execute-burn", "when": {"output": "locked", "equals": True}},
            {"from": "check-telemetry", "to": "enter-safe-mode", "when": {"output": "locked", "equals": False}},
        ],
    }
    a06_alt_suite = {
        "cases": [
            {
                "name": "four-station-lock-burn",
                "inputs": {"sat_id": "SAT-1", "burn_plan": "DV-12"},
                "adapters": {
                    "load-ephemeris": {"outputs": {"eph": "EPH-1"}},
                    "gs-goldstone": {"delay_ms": 80, "outputs": {"t1": "lock"}},
                    "gs-madrid": {"delay_ms": 80, "outputs": {"t2": "lock"}},
                    "gs-canberra": {"delay_ms": 80, "outputs": {"t3": "lock"}},
                    "gs-bangalore": {"delay_ms": 80, "outputs": {"t4": "lock"}},
                    "check-telemetry": {"outputs": {"locked": True}},
                    "enter-safe-mode": {"outputs": {"safe_ref": "x"}},
                    "execute-burn": {"outputs": {"burn_log": "BURN-OK"}},
                },
                "expect": {"status": "completed", "min_parallel": 4, "outputs": {"execute-burn": {"burn_log": "BURN-OK"}}},
            },
        ]
    }
    designs.append({
        "campaign_id": "A06",
        "name": "Satellite orbital maneuver with 5-arm quorum",
        "domain": "Aerospace operations",
        "complexity": "Advanced",
        "length_category": "Long",
        "bundle": "stage2-a06-satellite-maneuver",
        "expected_unsupported": True,
        "spec": a06_primary,
        "suite": None,
        "requirements_count": 14,
        "architecture_decisions": 9,
        "control_flow_decisions": 6,
        "failure_scenarios": 4,
        "supported_features": ["4-station all-parent telemetry fork verified (A06-alt)"],
        "unsupported_requirements": ["5-arm fork width (>4)", "3-of-5 quorum join (all-parent gate only)", "Shared abort target enter-safe-mode (alternative merge)", "Compensation on branched DAG"],
        "differentiator": "Tests aerospace fault domains: 5-arm ground-station fork, quorum join, multi-origin abort merge, and compensation.",
        "requirements": [f"R{i+1}: Orbital maneuver op {s['id']}." for i, s in enumerate(a06_primary["steps"])],
        "remaining_implementation": ["CCSDS telemetry decoding", "Orbital mechanics solver", "Hardware thruster command auth", "Quorum join logic"],
        "saturation_boundary": "Fork width 5 rejected (max 4), quorum join unsupported (all-parent only), shared safe-mode target rejected (no alternative merge).",
        "alternatives": [
            {"id": "4arm-all-parent", "label": "4-station all-parent telemetry alternative (8 ops)", "kind": "supported_alternative", "bundle": "stage2-a06-alt-4arm", "spec": a06_alt_spec, "suite": a06_alt_suite, "semantic_gap": "Drops 5th station, quorum semantics, thruster compensation, and post-burn orbit verification."},
        ],
    })

    # A07: Energy management — Advanced / Long (16 ops) — Interacting constraints at exact 16-step limit!
    a07_primary = {
        "schema_version": 2,
        "namespace": "campaign",
        "id": "microgrid-island-recovery",
        "version": "1.0.0",
        "name": "Microgrid islanding and resync recovery",
        "inputs": ["grid_id", "fault_zone"],
        "steps": [
            {"id": "detect-grid-fault", "effect": "pure", "inputs": {"gid": "workflow.inputs.grid_id", "z": "workflow.inputs.fault_zone"}, "outputs": {"fault_id": "string"}},
            {"id": "open-tie-breaker", "effect": "extension", "max_attempts": 3, "compensate": True, "inputs": {"fid": "steps.detect-grid-fault.outputs.fault_id"}, "outputs": {"iso_state": "string"}},
            {"id": "start-battery-inv", "effect": "simulated", "compensate": True, "inputs": {"iso": "steps.open-tie-breaker.outputs.iso_state"}, "outputs": {"inv_a": "string"}},
            {"id": "start-diesel-gen", "effect": "simulated", "compensate": True, "inputs": {"iso": "steps.open-tie-breaker.outputs.iso_state"}, "outputs": {"gen_b": "string"}},
            {"id": "shed-noncritical", "effect": "pure", "inputs": {"iso": "steps.open-tie-breaker.outputs.iso_state"}, "outputs": {"shed_ok": "string"}},
            {"id": "balance-freq", "effect": "pure", "inputs": {"a": "steps.start-battery-inv.outputs.inv_a", "b": "steps.start-diesel-gen.outputs.gen_b", "s": "steps.shed-noncritical.outputs.shed_ok"}, "outputs": {"hz_ok": "boolean"}},
            {"id": "stabilize-voltage", "effect": "pure", "inputs": {"ok": "steps.balance-freq.outputs.hz_ok"}, "outputs": {"v_ok": "boolean"}},
            {"id": "await-utility-clear", "wait_timeout": "10m", "outputs": {"clear_code": "string"}},
            {"id": "check-phase-angle", "effect": "pure", "inputs": {"c": "steps.await-utility-clear.outputs.clear_code"}, "outputs": {"aligned": "boolean"}},
            {"id": "adjust-phase", "effect": "pure", "inputs": {"a": "steps.check-phase-angle.outputs.aligned"}, "outputs": {"adj_note": "string"}},
            {"id": "close-tie-breaker", "effect": "extension", "inputs": {"ok": "steps.check-phase-angle.outputs.aligned"}, "outputs": {"sync_ref": "string"}},
            {"id": "restore-loads", "effect": "simulated", "inputs": {"s": "steps.close-tie-breaker.outputs.sync_ref"}, "outputs": {"load_ref": "string"}},
            {"id": "ramp-down-diesel", "effect": "simulated", "inputs": {"l": "steps.restore-loads.outputs.load_ref"}, "outputs": {"stop_ref": "string"}},
            {"id": "reset-battery-mode", "effect": "simulated", "inputs": {"r": "steps.ramp-down-diesel.outputs.stop_ref"}, "outputs": {"mode_ref": "string"}},
            {"id": "safe-blackout-hold", "effect": "simulated", "inputs": {"fid": "steps.detect-grid-fault.outputs.fault_id"}, "outputs": {"hold_ref": "string"}},
            {"id": "file-event-report", "effect": "simulated", "inputs": {"m": "steps.reset-battery-mode.outputs.mode_ref"}, "outputs": {"report_id": "string"}},
        ],
        "routes": [
            {"from": "detect-grid-fault", "to": "open-tie-breaker"},
            {"from": "detect-grid-fault", "to": "safe-blackout-hold", "on_error": True},
            {"from": "open-tie-breaker", "to": "start-battery-inv"},
            {"from": "open-tie-breaker", "to": "start-diesel-gen"},
            {"from": "open-tie-breaker", "to": "shed-noncritical"},
            {"from": "start-battery-inv", "to": "balance-freq"},
            {"from": "start-diesel-gen", "to": "balance-freq"},
            {"from": "shed-noncritical", "to": "balance-freq"},
            {"from": "balance-freq", "to": "stabilize-voltage"},
            {"from": "stabilize-voltage", "to": "await-utility-clear", "when": {"output": "v_ok", "equals": True}},
            {"from": "stabilize-voltage", "to": "safe-blackout-hold", "when": {"output": "v_ok", "equals": False}},
            {"from": "await-utility-clear", "to": "check-phase-angle"},
            {"from": "check-phase-angle", "to": "close-tie-breaker", "when": {"output": "aligned", "equals": True}},
            {"from": "check-phase-angle", "to": "adjust-phase", "when": {"output": "aligned", "equals": False}},
            {"from": "adjust-phase", "to": "check-phase-angle"},
            {"from": "close-tie-breaker", "to": "restore-loads"},
            {"from": "restore-loads", "to": "ramp-down-diesel"},
            {"from": "ramp-down-diesel", "to": "reset-battery-mode"},
            {"from": "reset-battery-mode", "to": "file-event-report"},
        ],
    }
    designs.append({
        "campaign_id": "A07",
        "name": "Microgrid islanding and resync recovery",
        "domain": "Energy management",
        "complexity": "Advanced",
        "length_category": "Long",
        "bundle": "stage2-a07-microgrid-16",
        "expected_unsupported": True,
        "spec": a07_primary,
        "suite": None,
        "requirements_count": 16,
        "architecture_decisions": 10,
        "control_flow_decisions": 6,
        "failure_scenarios": 5,
        "supported_features": ["16-step count itself fits maxGraphSteps=16"],
        "unsupported_requirements": ["Non-pure steps inside parallel fork arms", "Retry on extension effect", "Compensation on extension & non-linear graph", "Cyclic phase-alignment loop", "wait_timeout 10m (>1m)", "on_error target reused as conditional branch target"],
        "differentiator": "16-step Advanced design proving that even WITHIN the step limit, interacting safety/recovery requirements break authoring across 6 independent rules.",
        "requirements": [f"R{i+1}: Microgrid control step {s['id']}." for i, s in enumerate(a07_primary["steps"])],
        "remaining_implementation": ["Real-time PLC/relay control", "Sub-second frequency stabilization loop", "Utility IEEE 1547 resync protocol", "Non-pure parallel breaker actuation"],
        "saturation_boundary": "Passes step-count cap (16/16) but fails six orthogonal authoring constraints simultaneously.",
    })

    # A08: Telecommunications — Advanced / Extreme (64 ops)
    a08_steps = [{"id": "open-cutover-window", "effect": "pure", "inputs": {"chg": "workflow.inputs.change_id"}, "outputs": {"win_key": "string"}}]
    a08_routes = []
    regions = ["north", "south", "east", "west", "central", "metro"]
    ops = ["precheck", "drain", "snapshot", "upgrade", "smoke", "rebalance", "verify", "commit", "audit", "cleanup"]
    for reg in regions:
        prev = "open-cutover-window"
        for op in ops:
            sid = f"{reg[:3]}-{op}"
            a08_steps.append({
                "id": sid,
                "effect": "simulated" if op in ("drain", "upgrade", "commit") else "pure",
                "compensate": True if op == "upgrade" else None,
                "inputs": {"ref": f"steps.{prev}.outputs.out" if prev != "open-cutover-window" else "steps.open-cutover-window.outputs.win_key"},
                "outputs": {"out": "string"},
            })
            if a08_steps[-1]["compensate"] is None:
                del a08_steps[-1]["compensate"]
            a08_routes.append({"from": prev, "to": sid})
            prev = sid
    # 1 + 60 = 61; add 3 closing ops = 64
    a08_steps.append({"id": "cross-region-quorum", "effect": "pure", "inputs": {f"r{i}": f"steps.{reg[:3]}-cleanup.outputs.out" for i, reg in enumerate(regions)}, "outputs": {"ok": "boolean"}})
    for reg in regions:
        a08_routes.append({"from": f"{reg[:3]}-cleanup", "to": "cross-region-quorum"})
    a08_steps.append({"id": "await-noc-signoff", "wait_timeout": "24h", "outputs": {"noc_lead": "string"}})
    a08_steps.append({"id": "close-cutover", "effect": "simulated", "inputs": {"lead": "steps.await-noc-signoff.outputs.noc_lead"}, "outputs": {"close_ref": "string"}})
    a08_routes.append({"from": "cross-region-quorum", "to": "await-noc-signoff", "when": {"output": "ok", "equals": True}})
    a08_routes.append({"from": "await-noc-signoff", "to": "close-cutover"})
    a08_spec = {"schema_version": 2, "namespace": "campaign", "id": "national-core-cutover", "version": "1.0.0", "name": "National telecom core 6-region cutover", "inputs": ["change_id"], "steps": a08_steps, "routes": a08_routes}
    designs.append({
        "campaign_id": "A08",
        "name": "National telecom core 6-region cutover",
        "domain": "Telecommunications",
        "complexity": "Advanced",
        "length_category": "Extreme",
        "bundle": "stage2-a08-telecom-cutover-64",
        "expected_unsupported": True,
        "spec": a08_spec,
        "suite": None,
        "requirements_count": 64,
        "architecture_decisions": 10,
        "control_flow_decisions": 7,
        "failure_scenarios": 6,
        "supported_features": ["Individual 10-step region sequences fit within 16 steps each"],
        "unsupported_requirements": ["64 steps > 16 cap", "68 transitions > 32 cap", "6-arm fork > 4", "Regional compensation inside parallel fork", "wait_timeout 24h > 1m", "Missing false branch on cross-region-quorum"],
        "differentiator": "Representative 64-operation Extreme Advanced multi-region telecom cutover with scoped compensation.",
        "requirements": [f"R{i+1}: Core cutover op {s['id']}." for i, s in enumerate(a08_steps)],
        "remaining_implementation": ["Cross-region orchestrator & scoped rollback", "BGP/MPLS control-plane drivers", "24h maintenance window scheduling", "NOC authorization"],
        "saturation_boundary": "4x step limit, >2x edge limit, >4 fork width, parallel compensation, and 24h wait timeout all exceed AWIS v1.0.0 authoring.",
    })

    # A09: Software delivery — Advanced / Extreme (100 ops)
    a09_steps = [{"id": "tag-release-train", "effect": "pure", "inputs": {"train": "workflow.inputs.train_id"}, "outputs": {"train_key": "string"}}]
    a09_routes = []
    services = [f"svc-{i:02d}" for i in range(1, 11)]
    svc_ops = ["build", "unit", "integ", "scan", "image", "canary", "probe", "promote", "verify"]
    for svc in services:
        prev = "tag-release-train"
        for op in svc_ops:
            sid = f"{svc}-{op}"
            a09_steps.append({"id": sid, "effect": "pure", "inputs": {"ref": f"steps.{prev}.outputs.out" if prev != "tag-release-train" else "steps.tag-release-train.outputs.train_key"}, "outputs": {"out": "string"}})
            a09_routes.append({"from": prev, "to": sid})
            prev = sid
    # 1 + 90 = 91; add 9 closing/global ops = 100
    tail = ["global-smoke", "latency-audit", "error-budget-check", "changelog-gen", "sbom-bundle", "release-notes", "await-vp-approval", "publish-train", "notify-customers"]
    prev_tail = None
    for i, tname in enumerate(tail):
        if i == 0:
            im = {f"s{j}": f"steps.{sv}-verify.outputs.out" for j, sv in enumerate(services)}
            a09_steps.append({"id": tname, "effect": "pure", "inputs": im, "outputs": {"out": "string"}})
            for sv in services:
                a09_routes.append({"from": f"{sv}-verify", "to": tname})
        elif tname == "await-vp-approval":
            a09_steps.append({"id": tname, "wait_timeout": "12h", "outputs": {"out": "string"}})
            a09_routes.append({"from": prev_tail, "to": tname})
        else:
            a09_steps.append({"id": tname, "effect": "simulated" if i >= 6 else "pure", "inputs": {"ref": f"steps.{prev_tail}.outputs.out"}, "outputs": {"out": "string"}})
            a09_routes.append({"from": prev_tail, "to": tname})
        prev_tail = tname
    a09_spec = {"schema_version": 2, "namespace": "campaign", "id": "global-monorepo-release-train", "version": "1.0.0", "name": "Global 10-service release train (100 ops)", "inputs": ["train_id"], "steps": a09_steps, "routes": a09_routes}
    designs.append({
        "campaign_id": "A09",
        "name": "Global 10-service release train (100 ops)",
        "domain": "Software delivery",
        "complexity": "Advanced",
        "length_category": "Extreme",
        "bundle": "stage2-a09-release-train-100",
        "expected_unsupported": True,
        "spec": a09_spec,
        "suite": None,
        "requirements_count": 100,
        "architecture_decisions": 12,
        "control_flow_decisions": 10,
        "failure_scenarios": 8,
        "supported_features": ["Each 9-step service pipeline can be generated independently (10 separate packages)"],
        "unsupported_requirements": ["100 steps > 16 cap (6.25x)", "108 transitions > 32 cap (3.38x)", "10-arm parallel fork > 4 cap", "12h approval wait > 1m cap"],
        "differentiator": "Representative 100-operation Extreme Advanced software release train across 10 microservices.",
        "requirements": [f"R{i+1}: Release train op {s['id']}." for i, s in enumerate(a09_steps)],
        "remaining_implementation": ["Multi-service orchestration engine / CI DAG runner", "Container registry & Kubernetes rollout controllers", "Canary metric analysis & auto-rollback", "Approval workflow UI"],
        "saturation_boundary": "Single-workflow cap exceeded >6x on steps and >3x on edges. Also measures spec size scaling toward 64 KiB file cap.",
    })

    # A10: Scientific research — Advanced / Extreme (120 ops)
    a10_steps = [{"id": "open-cohort-study", "effect": "pure", "inputs": {"study": "workflow.inputs.study_id"}, "outputs": {"study_key": "string"}}]
    a10_routes = []
    sites = [f"site-{i}" for i in range(1, 7)]
    site_ops = [
        "ingest-fastq", "checksum-raw", "trim-adapters", "qc-metrics", "align-reads",
        "sort-bam", "dedup-marks", "recalibrate", "call-variants", "filter-vcf",
        "annotate-genes", "qc-variants", "deidentify", "encrypt-bundle", "stage-upload",
        "verify-hash", "sign-site", "publish-manifest", "audit-chain",
    ]
    for st in sites:
        prev = "open-cohort-study"
        for op in site_ops:
            sid = f"{st}-{op}"
            a10_steps.append({"id": sid, "effect": "pure", "inputs": {"ref": f"steps.{prev}.outputs.out" if prev != "open-cohort-study" else "steps.open-cohort-study.outputs.study_key"}, "outputs": {"out": "string"}})
            a10_routes.append({"from": prev, "to": sid})
            prev = sid
    # 1 + 6*19 = 115; add 5 closing ops = 120
    g_tail = ["federate-manifests", "harmonize-cohort", "meta-analysis", "await-irb-release", "archive-study"]
    prev_t = None
    for i, gn in enumerate(g_tail):
        if i == 0:
            a10_steps.append({"id": gn, "effect": "pure", "inputs": {f"s{j}": f"steps.{st}-publish-manifest.outputs.out" for j, st in enumerate(sites)}, "outputs": {"out": "string"}})
            for st in sites:
                a10_routes.append({"from": f"{st}-audit-chain", "to": gn})
        elif gn == "await-irb-release":
            a10_steps.append({"id": gn, "wait_timeout": "168h", "outputs": {"out": "string"}})
            a10_routes.append({"from": prev_t, "to": gn})
        else:
            a10_steps.append({"id": gn, "effect": "simulated" if i >= 3 else "pure", "inputs": {"ref": f"steps.{prev_t}.outputs.out"}, "outputs": {"out": "string"}})
            a10_routes.append({"from": prev_t, "to": gn})
        prev_t = gn
    a10_spec = {"schema_version": 2, "namespace": "campaign", "id": "multi-site-genomics-federation", "version": "1.0.0", "name": "Federated 6-site genomics cohort pipeline (120 ops)", "inputs": ["study_id"], "steps": a10_steps, "routes": a10_routes}
    designs.append({
        "campaign_id": "A10",
        "name": "Federated 6-site genomics cohort pipeline (120 ops)",
        "domain": "Scientific research",
        "complexity": "Advanced",
        "length_category": "Extreme",
        "bundle": "stage2-a10-genomics-120",
        "expected_unsupported": True,
        "spec": a10_spec,
        "suite": None,
        "requirements_count": 120,
        "architecture_decisions": 12,
        "control_flow_decisions": 8,
        "failure_scenarios": 10,
        "supported_features": ["Individual site pipelines would still exceed 16 steps (19 ops/site > 16)"],
        "unsupported_requirements": ["120 steps > 16 cap (7.5x)", "124 transitions > 32 cap (3.88x)", "6-arm parallel fork > 4 cap", "168h IRB wait > 1m cap", "Large genomic file/object ports (string/bool only, 256B qual cap)"],
        "differentiator": "Largest primary design in campaign (120 ops across 6 federated research sites) — simultaneously tests step cap, edge cap, fork cap, wait cap, and payload scaling.",
        "requirements": [f"R{i+1}: Genomics federation op {s['id']}." for i, s in enumerate(a10_steps)],
        "remaining_implementation": ["HPC/Nextflow bioinformatics compute", "Encrypted object store transfers", "Cross-site federation & data-use governance", "Dynamic sample sharding"],
        "saturation_boundary": "Far beyond AWIS v1.0.0 authoring envelope (7.5x step limit, 3.9x edge limit). Note raw spec stays well below 64 KiB (test exact byte size during run).",
    })

    return designs
