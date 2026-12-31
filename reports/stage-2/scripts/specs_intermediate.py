#!/usr/bin/env python3
"""Intermediate primary workflow designs (I01-I10)."""


def get_intermediate_designs():
    designs = []

    # I01: Financial reconciliation — Intermediate / Short (4 ops)
    # Binary conditional routing + retry + on_error terminal? Wait: check routes.go:
    # A step with on_error needs pure native origin, >=1 outgoing edge, dedicated native terminal.
    # Let's put conditional branch on compare-balances -> post-reconcile / flag-discrepancy, and retry on fetch-journal-pair.
    i01_spec = {
        "schema_version": 2,
        "namespace": "campaign",
        "id": "ledger-mismatch-route",
        "version": "1.0.0",
        "name": "Ledger balance reconciliation routing",
        "inputs": ["batch_id", "ledger_date"],
        "steps": [
            {"id": "fetch-journal-pair", "effect": "pure", "max_attempts": 3, "timeout": "5s",
             "inputs": {"batch_id": "workflow.inputs.batch_id", "ledger_date": "workflow.inputs.ledger_date"},
             "outputs": {"debit_hash": "string", "credit_hash": "string"}},
            {"id": "compare-balances", "effect": "pure",
             "inputs": {"debit": "steps.fetch-journal-pair.outputs.debit_hash", "credit": "steps.fetch-journal-pair.outputs.credit_hash"},
             "outputs": {"matched": "boolean", "delta_note": "string"}},
            {"id": "post-reconcile", "effect": "simulated",
             "inputs": {"batch_id": "workflow.inputs.batch_id", "note": "steps.compare-balances.outputs.delta_note"},
             "outputs": {"journal_ref": "string"}},
            {"id": "flag-discrepancy", "effect": "simulated",
             "inputs": {"batch_id": "workflow.inputs.batch_id", "note": "steps.compare-balances.outputs.delta_note"},
             "outputs": {"ticket_ref": "string"}},
        ],
        "routes": [
            {"from": "fetch-journal-pair", "to": "compare-balances"},
            {"from": "compare-balances", "to": "post-reconcile", "when": {"output": "matched", "equals": True}},
            {"from": "compare-balances", "to": "flag-discrepancy", "when": {"output": "matched", "equals": False}},
        ],
    }
    i01_suite = {
        "cases": [
            {
                "name": "matched-posts-reconcile",
                "inputs": {"batch_id": "B-10", "ledger_date": "2026-12-30"},
                "adapters": {
                    "fetch-journal-pair": {"inputs": {"batch_id": "B-10"}, "outputs": {"debit_hash": "D1", "credit_hash": "C1"}},
                    "compare-balances": {"outputs": {"matched": True, "delta_note": "zero"}},
                    "post-reconcile": {"inputs": {"batch_id": "B-10", "note": "zero"}, "outputs": {"journal_ref": "JRN-10"}},
                    "flag-discrepancy": {"outputs": {"ticket_ref": "UNUSED"}},
                },
                "expect": {
                    "status": "completed",
                    "outputs": {"post-reconcile": {"journal_ref": "JRN-10"}},
                    "events": [{"type": "StepCompleted", "step": "post-reconcile"}, {"type": "WorkflowCompleted"}],
                },
            },
            {
                "name": "mismatch-flags-discrepancy",
                "inputs": {"batch_id": "B-11", "ledger_date": "2026-12-30"},
                "adapters": {
                    "fetch-journal-pair": {"outputs": {"debit_hash": "D2", "credit_hash": "C9"}},
                    "compare-balances": {"outputs": {"matched": False, "delta_note": "diff=42.00"}},
                    "post-reconcile": {"outputs": {"journal_ref": "UNUSED"}},
                    "flag-discrepancy": {"inputs": {"batch_id": "B-11", "note": "diff=42.00"}, "outputs": {"ticket_ref": "EXC-11"}},
                },
                "expect": {
                    "status": "completed",
                    "outputs": {"flag-discrepancy": {"ticket_ref": "EXC-11"}},
                    "events": [{"type": "StepCompleted", "step": "flag-discrepancy"}, {"type": "WorkflowCompleted"}],
                },
            },
            {
                "name": "transient-fetch-retry-succeeds",
                "inputs": {"batch_id": "B-12", "ledger_date": "2026-12-30"},
                "adapters": {
                    "fetch-journal-pair": {"fail_attempts": 2, "outputs": {"debit_hash": "D3", "credit_hash": "C3"}},
                    "compare-balances": {"outputs": {"matched": True, "delta_note": "zero"}},
                    "post-reconcile": {"outputs": {"journal_ref": "JRN-12"}},
                    "flag-discrepancy": {"outputs": {"ticket_ref": "UNUSED"}},
                },
                "expect": {
                    "status": "completed",
                    "outputs": {"post-reconcile": {"journal_ref": "JRN-12"}},
                    "events": [
                        {"type": "StepFailed", "step": "fetch-journal-pair", "code": "handler_error", "attempt": 1},
                        {"type": "StepFailed", "step": "fetch-journal-pair", "code": "handler_error", "attempt": 2},
                        {"type": "StepCompleted", "step": "fetch-journal-pair", "attempt": 3},
                        {"type": "WorkflowCompleted"},
                    ],
                },
            },
            {
                "name": "retry-exhausted-fails",
                "inputs": {"batch_id": "B-13", "ledger_date": "2026-12-30"},
                "adapters": {
                    "fetch-journal-pair": {"fail_attempts": 3, "outputs": {"debit_hash": "x", "credit_hash": "y"}},
                    "compare-balances": {"outputs": {"matched": False, "delta_note": "x"}},
                    "post-reconcile": {"outputs": {"journal_ref": "x"}},
                    "flag-discrepancy": {"outputs": {"ticket_ref": "x"}},
                },
                "expect": {
                    "status": "failed",
                    "events": [{"type": "StepFailed", "step": "fetch-journal-pair", "attempt": 3}, {"type": "WorkflowFailed", "code": "handler_error"}],
                },
            },
        ]
    }
    designs.append({
        "campaign_id": "I01",
        "name": "Ledger balance reconciliation routing",
        "domain": "Financial reconciliation",
        "complexity": "Intermediate",
        "length_category": "Short",
        "bundle": "stage2-i01-ledger-reconcile",
        "spec": i01_spec,
        "suite": i01_suite,
        "requirements_count": 6,
        "architecture_decisions": 4,
        "control_flow_decisions": 1,
        "failure_scenarios": 2,
        "supported_features": ["Binary boolean routing", "Bounded immediate retry (3 attempts)", "Alternative terminal outcomes", "Shared upstream outputs"],
        "unsupported_requirements": ["Backoff delay (exponential/linear) not configurable in workflowgen Schema 2", "Decimal numeric balance ports"],
        "differentiator": "Short Intermediate workflow proving binary conditional routing + retry exhaustion + retry recovery in only 4 steps.",
        "requirements": [
            "R1: Fetch debit/credit journal pair with up to 3 retry attempts.",
            "R2: Compare balances and produce boolean matched + delta note.",
            "R3: Route matched=true to post-reconcile.",
            "R4: Route matched=false to flag-discrepancy.",
            "R5: Exhausting 3 fetch attempts must terminate failed.",
            "R6: Both terminal paths report typed outputs via Result struct.",
        ],
        "remaining_implementation": ["GL database adapters", "Decimal balance comparison", "Exponential backoff (not in Schema 2)", "SOX audit trail & idempotent posting key"],
        "saturation_boundary": "Conditional routing and immediate retry saturated; backoff strategies and numeric types exceed Schema 2 authoring.",
    })

    # I02: Cybersecurity — Intermediate / Short (5 ops) — 2-arm parallel fork + min_parallel:2 + retry!
    i02_spec = {
        "schema_version": 2,
        "namespace": "campaign",
        "id": "alert-triage-parallel",
        "version": "1.0.0",
        "name": "Security alert parallel enrichment triage",
        "inputs": ["alert_id", "src_ip", "file_hash"],
        "steps": [
            {"id": "ingest-alert", "effect": "pure", "inputs": {"alert_id": "workflow.inputs.alert_id"}, "outputs": {"normalized_id": "string"}},
            {"id": "enrich-ip", "effect": "pure", "max_attempts": 2, "timeout": "5s",
             "inputs": {"alert": "steps.ingest-alert.outputs.normalized_id", "src_ip": "workflow.inputs.src_ip"},
             "outputs": {"ip_rep": "string"}},
            {"id": "check-hash", "effect": "pure", "timeout": "5s",
             "inputs": {"alert": "steps.ingest-alert.outputs.normalized_id", "file_hash": "workflow.inputs.file_hash"},
             "outputs": {"hash_verdict": "string"}},
            {"id": "classify-severity", "effect": "pure",
             "inputs": {"ip_rep": "steps.enrich-ip.outputs.ip_rep", "hash_verdict": "steps.check-hash.outputs.hash_verdict"},
             "outputs": {"severity": "string"}},
            {"id": "dispatch-ticket", "effect": "simulated",
             "inputs": {"alert": "steps.ingest-alert.outputs.normalized_id", "severity": "steps.classify-severity.outputs.severity"},
             "outputs": {"ticket_id": "string"}},
        ],
        "routes": [
            {"from": "ingest-alert", "to": "enrich-ip"},
            {"from": "ingest-alert", "to": "check-hash"},
            {"from": "enrich-ip", "to": "classify-severity"},
            {"from": "check-hash", "to": "classify-severity"},
            {"from": "classify-severity", "to": "dispatch-ticket"},
        ],
    }
    i02_suite = {
        "cases": [
            {
                "name": "parallel-enrichment-overlap",
                "inputs": {"alert_id": "AL-90", "src_ip": "198.51.100.7", "file_hash": "abc123"},
                "adapters": {
                    "ingest-alert": {"outputs": {"normalized_id": "AL-90-N"}},
                    "enrich-ip": {"delay_ms": 120, "outputs": {"ip_rep": "tor-exit"}},
                    "check-hash": {"delay_ms": 120, "outputs": {"hash_verdict": "suspicious"}},
                    "classify-severity": {"inputs": {"ip_rep": "tor-exit", "hash_verdict": "suspicious"}, "outputs": {"severity": "high"}},
                    "dispatch-ticket": {"inputs": {"alert": "AL-90-N", "severity": "high"}, "outputs": {"ticket_id": "SOC-90"}},
                },
                "expect": {
                    "status": "completed",
                    "min_parallel": 2,
                    "outputs": {"dispatch-ticket": {"ticket_id": "SOC-90"}},
                },
            },
            {
                "name": "ip-enrich-retry-recovers",
                "inputs": {"alert_id": "AL-91", "src_ip": "203.0.113.5", "file_hash": "def456"},
                "adapters": {
                    "ingest-alert": {"outputs": {"normalized_id": "AL-91-N"}},
                    "enrich-ip": {"fail_attempts": 1, "outputs": {"ip_rep": "clean"}},
                    "check-hash": {"outputs": {"hash_verdict": "clean"}},
                    "classify-severity": {"outputs": {"severity": "low"}},
                    "dispatch-ticket": {"outputs": {"ticket_id": "SOC-91"}},
                },
                "expect": {
                    "status": "completed",
                    "events": [{"type": "StepFailed", "step": "enrich-ip", "attempt": 1}, {"type": "StepCompleted", "step": "enrich-ip", "attempt": 2}],
                },
            },
            {
                "name": "concurrent-8-alerts",
                "inputs": {"alert_id": "AL-CONC", "src_ip": "192.0.2.9", "file_hash": "fff"},
                "instances": 8,
                "adapters": {
                    "ingest-alert": {"outputs": {"normalized_id": "N"}},
                    "enrich-ip": {"delay_ms": 30, "outputs": {"ip_rep": "ok"}},
                    "check-hash": {"delay_ms": 30, "outputs": {"hash_verdict": "ok"}},
                    "classify-severity": {"outputs": {"severity": "info"}},
                    "dispatch-ticket": {"outputs": {"ticket_id": "SOC-C"}},
                },
                "expect": {"status": "completed", "min_parallel": 2},
            },
        ]
    }
    designs.append({
        "campaign_id": "I02",
        "name": "Security alert parallel enrichment triage",
        "domain": "Cybersecurity",
        "complexity": "Intermediate",
        "length_category": "Short",
        "bundle": "stage2-i02-alert-triage",
        "spec": i02_spec,
        "suite": i02_suite,
        "requirements_count": 6,
        "architecture_decisions": 4,
        "control_flow_decisions": 2,
        "failure_scenarios": 1,
        "supported_features": ["2-arm parallel fork/join", "Verified concurrent execution (min_parallel: 2)", "Retry inside pure fork arm", "8-instance concurrency"],
        "unsupported_requirements": ["Error routing inside a fork arm (disallowed by routes.go)", "Non-pure parallel side effects"],
        "differentiator": "Shortest possible parallel fork/join workflow (5 steps) with runtime-verified overlap (min_parallel: 2) and arm retry.",
        "requirements": [
            "R1: Ingest and normalize security alert.",
            "R2: Enrich source IP in parallel (up to 2 attempts).",
            "R3: Check file hash reputation in parallel.",
            "R4: Join both enrichment outputs and classify severity.",
            "R5: Dispatch SOC ticket with normalized ID and severity.",
            "R6: Verify concurrent execution of enrichment arms.",
        ],
        "remaining_implementation": ["Threat-intel API clients", "Rate limiting & API auth", "SOAR/Jira ticket integration", "IP/hash validation"],
        "saturation_boundary": "2-arm pure fork/join verified; if one arm needs non-pure side effects or fallback routing, authoring rejects it.",
    })

    # I03: Insurance — Intermediate / Medium (7 ops) — conditional + retry + signal wait + restart_at_wait + on_error!
    i03_spec = {
        "schema_version": 2,
        "namespace": "campaign",
        "id": "claim-adjudication-flow",
        "version": "1.0.0",
        "name": "Insurance claim adjudication with adjuster approval",
        "inputs": ["claim_id", "policy_id", "amount_label"],
        "steps": [
            {"id": "validate-claim", "effect": "pure",
             "inputs": {"claim_id": "workflow.inputs.claim_id", "policy_id": "workflow.inputs.policy_id"},
             "outputs": {"claim_ref": "string"}},
            {"id": "malformed-claim-reject", "effect": "simulated",
             "inputs": {"claim_id": "workflow.inputs.claim_id"},
             "outputs": {"rejection_code": "string"}},
            {"id": "assess-policy", "effect": "pure",
             "inputs": {"claim_ref": "steps.validate-claim.outputs.claim_ref", "amount": "workflow.inputs.amount_label"},
             "outputs": {"covered": "boolean", "limit_note": "string"}},
            {"id": "deny-claim", "effect": "simulated",
             "inputs": {"claim_ref": "steps.validate-claim.outputs.claim_ref", "note": "steps.assess-policy.outputs.limit_note"},
             "outputs": {"denial_ref": "string"}},
            {"id": "estimate-loss", "effect": "pure", "max_attempts": 3, "timeout": "5s",
             "inputs": {"claim_ref": "steps.validate-claim.outputs.claim_ref", "limit_note": "steps.assess-policy.outputs.limit_note"},
             "outputs": {"estimate": "string"}},
            {"id": "await-adjuster-signoff", "wait_timeout": "30s",
             "outputs": {"adjuster": "string", "approved": "boolean"}},
            {"id": "approve-payout", "effect": "simulated",
             "inputs": {"claim_ref": "steps.validate-claim.outputs.claim_ref", "estimate": "steps.estimate-loss.outputs.estimate", "adjuster": "steps.await-adjuster-signoff.outputs.adjuster", "approved": "steps.await-adjuster-signoff.outputs.approved"},
             "outputs": {"payout_ref": "string"}},
        ],
        "routes": [
            {"from": "validate-claim", "to": "assess-policy"},
            {"from": "validate-claim", "to": "malformed-claim-reject", "on_error": True},
            {"from": "assess-policy", "to": "estimate-loss", "when": {"output": "covered", "equals": True}},
            {"from": "assess-policy", "to": "deny-claim", "when": {"output": "covered", "equals": False}},
            {"from": "estimate-loss", "to": "await-adjuster-signoff"},
            {"from": "await-adjuster-signoff", "to": "approve-payout"},
        ],
    }
    i03_suite = {
        "cases": [
            {
                "name": "covered-restart-at-wait-approved",
                "inputs": {"claim_id": "CLM-1", "policy_id": "POL-9", "amount_label": "1500"},
                "restart_at_wait": "await-adjuster-signoff",
                "signals": {"await-adjuster-signoff": {"adjuster": "N. Nair", "approved": True}},
                "adapters": {
                    "validate-claim": {"outputs": {"claim_ref": "CR-1"}},
                    "malformed-claim-reject": {"outputs": {"rejection_code": "UNUSED"}},
                    "assess-policy": {"outputs": {"covered": True, "limit_note": "cap-5000"}},
                    "deny-claim": {"outputs": {"denial_ref": "UNUSED"}},
                    "estimate-loss": {"fail_attempts": 1, "outputs": {"estimate": "1400"}},
                    "approve-payout": {"inputs": {"claim_ref": "CR-1", "estimate": "1400", "adjuster": "N. Nair", "approved": True}, "outputs": {"payout_ref": "PAY-1"}},
                },
                "expect": {
                    "status": "completed",
                    "outputs": {"approve-payout": {"payout_ref": "PAY-1"}},
                    "events": [
                        {"type": "StepFailed", "step": "estimate-loss", "attempt": 1},
                        {"type": "StepCompleted", "step": "estimate-loss", "attempt": 2},
                        {"type": "StepCompleted", "step": "await-adjuster-signoff"},
                        {"type": "WorkflowCompleted"},
                    ],
                },
            },
            {
                "name": "not-covered-denied",
                "inputs": {"claim_id": "CLM-2", "policy_id": "POL-9", "amount_label": "99000"},
                "adapters": {
                    "validate-claim": {"outputs": {"claim_ref": "CR-2"}},
                    "malformed-claim-reject": {"outputs": {"rejection_code": "UNUSED"}},
                    "assess-policy": {"outputs": {"covered": False, "limit_note": "exceeds-cap"}},
                    "deny-claim": {"outputs": {"denial_ref": "DEN-2"}},
                    "estimate-loss": {"outputs": {"estimate": "x"}},
                    "approve-payout": {"outputs": {"payout_ref": "x"}},
                },
                "expect": {"status": "completed", "outputs": {"deny-claim": {"denial_ref": "DEN-2"}}},
            },
            {
                "name": "validation-on-error-routes-terminal",
                "inputs": {"claim_id": "BAD", "policy_id": "POL-9", "amount_label": "100"},
                "adapters": {
                    "validate-claim": {"fail_attempts": 1, "outputs": {"claim_ref": "x"}},
                    "malformed-claim-reject": {"inputs": {"claim_id": "BAD"}, "outputs": {"rejection_code": "ERR-FMT"}},
                    "assess-policy": {"outputs": {"covered": False, "limit_note": "x"}},
                    "deny-claim": {"outputs": {"denial_ref": "x"}},
                    "estimate-loss": {"outputs": {"estimate": "x"}},
                    "approve-payout": {"outputs": {"payout_ref": "x"}},
                },
                "expect": {
                    "status": "completed",
                    "outputs": {"malformed-claim-reject": {"rejection_code": "ERR-FMT"}},
                    "events": [{"type": "StepFailed", "step": "validate-claim"}, {"type": "StepCompleted", "step": "malformed-claim-reject"}],
                },
            },
            {
                "name": "signal-timeout-fails",
                "inputs": {"claim_id": "CLM-TO", "policy_id": "POL-9", "amount_label": "100"},
                "adapters": {
                    "validate-claim": {"outputs": {"claim_ref": "CR-TO"}},
                    "malformed-claim-reject": {"outputs": {"rejection_code": "x"}},
                    "assess-policy": {"outputs": {"covered": True, "limit_note": "ok"}},
                    "deny-claim": {"outputs": {"denial_ref": "x"}},
                    "estimate-loss": {"outputs": {"estimate": "100"}},
                    "approve-payout": {"outputs": {"payout_ref": "x"}},
                },
                "expect": {"status": "failed", "events": [{"type": "WorkflowFailed"}]},
            },
        ]
    }
    designs.append({
        "campaign_id": "I03",
        "name": "Insurance claim adjudication with adjuster approval",
        "domain": "Insurance",
        "complexity": "Intermediate",
        "length_category": "Medium",
        "bundle": "stage2-i03-claim-adjudication",
        "spec": i03_spec,
        "suite": i03_suite,
        "requirements_count": 9,
        "architecture_decisions": 6,
        "control_flow_decisions": 3,
        "failure_scenarios": 3,
        "supported_features": ["on_error failure routing to dedicated terminal", "Binary policy coverage branch", "Bounded retry (3)", "Signal wait with SQLite restart_at_wait recovery", "Wait timeout failure"],
        "unsupported_requirements": ["Real-world multi-day adjuster SLA wait (>1m rejected by authoring)", "Signal sender authorization"],
        "differentiator": "Combines FOUR orchestration primitives in one 7-step graph: on_error terminal routing, conditional branch, retry, and durable signal wait with SQLite restart.",
        "requirements": [
            "R1: Validate claim; on error route to malformed-claim-reject terminal.",
            "R2: Assess policy coverage (boolean).",
            "R3: If uncovered, deny claim.",
            "R4: If covered, estimate loss with 3 retry attempts.",
            "R5: Pause for adjuster sign-off signal and survive SQLite reopen.",
            "R6: Approve payout using adjuster decision.",
            "R7: Missing adjuster signal times out and fails the instance.",
        ],
        "remaining_implementation": ["Policy engine", "Actuarial loss model", "Adjuster UI & RBAC signal auth", "Payment gateway", "Multi-day SLA escalation (wait_timeout capped at 1m)"],
        "saturation_boundary": "Rich single-process coordination verified including restart_at_wait; real SLA windows (>1m) hit authoring timeout cap. (Wait: test used 30s — note timeout test case takes ~30s unless shorter!)",
    })
    # Optimization: keep signal wait timeout 2s so the timeout test case finishes fast in ~2.1s!
    i03_spec["steps"][5]["wait_timeout"] = "2s"

    # I04: Software delivery — Intermediate / Medium (8 ops) — 3-arm parallel fork + post-join branch!
    i04_spec = {
        "schema_version": 2,
        "namespace": "campaign",
        "id": "release-gate-parallel",
        "version": "1.0.0",
        "name": "Software release CI gate with 3-arm checks",
        "inputs": ["repo_name", "git_tag"],
        "steps": [
            {"id": "checkout-tag", "effect": "pure", "inputs": {"repo": "workflow.inputs.repo_name", "tag": "workflow.inputs.git_tag"}, "outputs": {"commit_sha": "string"}},
            {"id": "unit-suite", "effect": "pure", "inputs": {"sha": "steps.checkout-tag.outputs.commit_sha"}, "outputs": {"unit_ok": "boolean"}},
            {"id": "lint-scan", "effect": "pure", "inputs": {"sha": "steps.checkout-tag.outputs.commit_sha"}, "outputs": {"lint_ok": "boolean"}},
            {"id": "license-audit", "effect": "pure", "inputs": {"sha": "steps.checkout-tag.outputs.commit_sha"}, "outputs": {"lic_ok": "boolean"}},
            {"id": "aggregate-gate", "effect": "pure",
             "inputs": {"unit_ok": "steps.unit-suite.outputs.unit_ok", "lint_ok": "steps.lint-scan.outputs.lint_ok", "lic_ok": "steps.license-audit.outputs.lic_ok"},
             "outputs": {"passed": "boolean", "summary": "string"}},
            {"id": "promote-release", "effect": "simulated",
             "inputs": {"sha": "steps.checkout-tag.outputs.commit_sha", "summary": "steps.aggregate-gate.outputs.summary"},
             "outputs": {"release_url": "string"}},
            {"id": "block-release", "effect": "simulated",
             "inputs": {"sha": "steps.checkout-tag.outputs.commit_sha", "summary": "steps.aggregate-gate.outputs.summary"},
             "outputs": {"block_ticket": "string"}},
            {"id": "checkout-failed", "effect": "simulated",
             "inputs": {"tag": "workflow.inputs.git_tag"},
             "outputs": {"alert_id": "string"}},
        ],
        "routes": [
            {"from": "checkout-tag", "to": "unit-suite"},
            {"from": "checkout-tag", "to": "lint-scan"},
            {"from": "checkout-tag", "to": "license-audit"},
            {"from": "checkout-tag", "to": "checkout-failed", "on_error": True},
            {"from": "unit-suite", "to": "aggregate-gate"},
            {"from": "lint-scan", "to": "aggregate-gate"},
            {"from": "license-audit", "to": "aggregate-gate"},
            {"from": "aggregate-gate", "to": "promote-release", "when": {"output": "passed", "equals": True}},
            {"from": "aggregate-gate", "to": "block-release", "when": {"output": "passed", "equals": False}},
        ],
    }
    i04_suite = {
        "cases": [
            {
                "name": "all-3-arms-parallel-promote",
                "inputs": {"repo_name": "core/api", "git_tag": "v2.4.0"},
                "adapters": {
                    "checkout-tag": {"outputs": {"commit_sha": "abc1234"}},
                    "unit-suite": {"delay_ms": 120, "outputs": {"unit_ok": True}},
                    "lint-scan": {"delay_ms": 120, "outputs": {"lint_ok": True}},
                    "license-audit": {"delay_ms": 120, "outputs": {"lic_ok": True}},
                    "aggregate-gate": {"inputs": {"unit_ok": True, "lint_ok": True, "lic_ok": True}, "outputs": {"passed": True, "summary": "3/3 pass"}},
                    "promote-release": {"outputs": {"release_url": "rel/v2.4.0"}},
                    "block-release": {"outputs": {"block_ticket": "UNUSED"}},
                    "checkout-failed": {"outputs": {"alert_id": "UNUSED"}},
                },
                "expect": {"status": "completed", "min_parallel": 3, "outputs": {"promote-release": {"release_url": "rel/v2.4.0"}}},
            },
            {
                "name": "lint-fails-gate-blocks",
                "inputs": {"repo_name": "core/api", "git_tag": "v2.4.1"},
                "adapters": {
                    "checkout-tag": {"outputs": {"commit_sha": "def5678"}},
                    "unit-suite": {"outputs": {"unit_ok": True}},
                    "lint-scan": {"outputs": {"lint_ok": False}},
                    "license-audit": {"outputs": {"lic_ok": True}},
                    "aggregate-gate": {"inputs": {"unit_ok": True, "lint_ok": False, "lic_ok": True}, "outputs": {"passed": False, "summary": "lint failed"}},
                    "promote-release": {"outputs": {"release_url": "UNUSED"}},
                    "block-release": {"outputs": {"block_ticket": "BLK-41"}},
                    "checkout-failed": {"outputs": {"alert_id": "UNUSED"}},
                },
                "expect": {"status": "completed", "outputs": {"block-release": {"block_ticket": "BLK-41"}}},
            },
            {
                "name": "checkout-error-routes-alert",
                "inputs": {"repo_name": "core/api", "git_tag": "bad-tag"},
                "adapters": {
                    "checkout-tag": {"fail_attempts": 1, "outputs": {"commit_sha": "x"}},
                    "unit-suite": {"outputs": {"unit_ok": False}},
                    "lint-scan": {"outputs": {"lint_ok": False}},
                    "license-audit": {"outputs": {"lic_ok": False}},
                    "aggregate-gate": {"outputs": {"passed": False, "summary": "x"}},
                    "promote-release": {"outputs": {"release_url": "x"}},
                    "block-release": {"outputs": {"block_ticket": "x"}},
                    "checkout-failed": {"outputs": {"alert_id": "ALT-9"}},
                },
                "expect": {"status": "completed", "outputs": {"checkout-failed": {"alert_id": "ALT-9"}}},
            },
        ]
    }
    designs.append({
        "campaign_id": "I04",
        "name": "Software release CI gate with 3-arm checks",
        "domain": "Software delivery",
        "complexity": "Intermediate",
        "length_category": "Medium",
        "bundle": "stage2-i04-release-gate",
        "spec": i04_spec,
        "suite": i04_suite,
        "requirements_count": 8,
        "architecture_decisions": 5,
        "control_flow_decisions": 3,
        "failure_scenarios": 2,
        "supported_features": ["3-arm parallel fork/join (min_parallel: 3)", "Boolean aggregation across parallel arms", "Post-join conditional routing", "on_error on fork origin"],
        "unsupported_requirements": ["Fail-fast cancellation of sibling arms on first arm failure"],
        "differentiator": "Tests 3-arm parallel fan-out + boolean fan-in + post-join branch + on_error on the fork node itself.",
        "requirements": [
            "R1: Checkout release tag; route checkout errors to alert terminal.",
            "R2-R4: Run unit tests, lint scan, and license audit concurrently.",
            "R5: Aggregate all 3 boolean results into gate decision.",
            "R6: Promote release if passed=true.",
            "R7: Block release if passed=false.",
        ],
        "remaining_implementation": ["Git runner & sandboxed CI executors", "Artifact registry upload", "SBOM/license DB", "Fail-fast arm cancellation (unsupported)"],
        "saturation_boundary": "3-arm fork/join + post-join branching verified; note all 3 arms are always waited for (all-parent gate, no fail-fast short-circuit).",
    })

    # I05: Logistics — Intermediate / Medium (10 ops) — 2-arm multi-step parallel arms + signal + on_error!
    i05_spec = {
        "schema_version": 2,
        "namespace": "campaign",
        "id": "freight-clearance-chain",
        "version": "1.0.0",
        "name": "International freight customs clearance",
        "inputs": ["shipment_id", "hs_code", "dest_port"],
        "steps": [
            {"id": "parse-manifest", "effect": "pure", "inputs": {"sid": "workflow.inputs.shipment_id"}, "outputs": {"manifest_ref": "string"}},
            {"id": "quarantine-manifest", "effect": "simulated", "inputs": {"sid": "workflow.inputs.shipment_id"}, "outputs": {"quarantine_id": "string"}},
            {"id": "verify-customs-hs", "effect": "pure", "inputs": {"ref": "steps.parse-manifest.outputs.manifest_ref", "hs": "workflow.inputs.hs_code"}, "outputs": {"hs_band": "string"}},
            {"id": "screen-sanctions", "effect": "pure", "inputs": {"ref": "steps.parse-manifest.outputs.manifest_ref"}, "outputs": {"sanction_ok": "boolean"}},
            {"id": "tax-estimate", "effect": "pure", "inputs": {"hs_band": "steps.verify-customs-hs.outputs.hs_band", "ok": "steps.screen-sanctions.outputs.sanction_ok"}, "outputs": {"duty_note": "string"}},
            {"id": "carrier-slot", "effect": "pure", "inputs": {"port": "workflow.inputs.dest_port"}, "outputs": {"slot_id": "string"}},
            {"id": "route-quote", "effect": "pure", "inputs": {"slot_id": "steps.carrier-slot.outputs.slot_id"}, "outputs": {"freight_note": "string"}},
            {"id": "build-clearance", "effect": "pure",
             "inputs": {"duty": "steps.tax-estimate.outputs.duty_note", "freight": "steps.route-quote.outputs.freight_note"},
             "outputs": {"packet_id": "string"}},
            {"id": "await-broker-approval", "wait_timeout": "2s", "outputs": {"broker_id": "string"}},
            {"id": "issue-bol", "effect": "simulated",
             "inputs": {"packet": "steps.build-clearance.outputs.packet_id", "broker": "steps.await-broker-approval.outputs.broker_id"},
             "outputs": {"bol_number": "string"}},
        ],
        "routes": [
            {"from": "parse-manifest", "to": "verify-customs-hs"},
            {"from": "parse-manifest", "to": "quarantine-manifest", "on_error": True},
            {"from": "verify-customs-hs", "to": "screen-sanctions"},
            {"from": "verify-customs-hs", "to": "carrier-slot"},
            {"from": "screen-sanctions", "to": "tax-estimate"},
            {"from": "carrier-slot", "to": "route-quote"},
            {"from": "tax-estimate", "to": "build-clearance"},
            {"from": "route-quote", "to": "build-clearance"},
            {"from": "build-clearance", "to": "await-broker-approval"},
            {"from": "await-broker-approval", "to": "issue-bol"},
        ],
    }
    i05_suite = {
        "cases": [
            {
                "name": "multi-step-arms-and-broker-restart",
                "inputs": {"shipment_id": "SHP-77", "hs_code": "8471.30", "dest_port": "INNSA"},
                "restart_at_wait": "await-broker-approval",
                "signals": {"await-broker-approval": {"broker_id": "BRK-4"}},
                "adapters": {
                    "parse-manifest": {"outputs": {"manifest_ref": "MF-77"}},
                    "quarantine-manifest": {"outputs": {"quarantine_id": "UNUSED"}},
                    "verify-customs-hs": {"outputs": {"hs_band": "tech-0"}},
                    "screen-sanctions": {"delay_ms": 80, "outputs": {"sanction_ok": True}},
                    "tax-estimate": {"delay_ms": 80, "outputs": {"duty_note": "INR-1200"}},
                    "carrier-slot": {"delay_ms": 80, "outputs": {"slot_id": "SLT-2"}},
                    "route-quote": {"delay_ms": 80, "outputs": {"freight_note": "USD-450"}},
                    "build-clearance": {"inputs": {"duty": "INR-1200", "freight": "USD-450"}, "outputs": {"packet_id": "PKT-77"}},
                    "issue-bol": {"inputs": {"packet": "PKT-77", "broker": "BRK-4"}, "outputs": {"bol_number": "BOL-77"}},
                },
                "expect": {"status": "completed", "min_parallel": 2, "outputs": {"issue-bol": {"bol_number": "BOL-77"}}},
            },
            {
                "name": "manifest-error-quarantined",
                "inputs": {"shipment_id": "SHP-BAD", "hs_code": "0000", "dest_port": "INNSA"},
                "adapters": {
                    "parse-manifest": {"fail_attempts": 1, "outputs": {"manifest_ref": "x"}},
                    "quarantine-manifest": {"outputs": {"quarantine_id": "Q-1"}},
                    "verify-customs-hs": {"outputs": {"hs_band": "x"}},
                    "screen-sanctions": {"outputs": {"sanction_ok": False}},
                    "tax-estimate": {"outputs": {"duty_note": "x"}},
                    "carrier-slot": {"outputs": {"slot_id": "x"}},
                    "route-quote": {"outputs": {"freight_note": "x"}},
                    "build-clearance": {"outputs": {"packet_id": "x"}},
                    "issue-bol": {"outputs": {"bol_number": "x"}},
                },
                "expect": {"status": "completed", "outputs": {"quarantine-manifest": {"quarantine_id": "Q-1"}}},
            },
        ]
    }
    designs.append({
        "campaign_id": "I05",
        "name": "International freight customs clearance",
        "domain": "Logistics",
        "complexity": "Intermediate",
        "length_category": "Medium",
        "bundle": "stage2-i05-freight-clearance",
        "spec": i05_spec,
        "suite": i05_suite,
        "requirements_count": 10,
        "architecture_decisions": 6,
        "control_flow_decisions": 2,
        "failure_scenarios": 2,
        "supported_features": ["Multi-step linear parallel arms (2x2)", "on_error terminal", "Signal wait + restart_at_wait", "Verified overlap (min_parallel: 2)"],
        "unsupported_requirements": ["Branching inside a parallel arm", "Error routes inside parallel arms"],
        "differentiator": "First workflow with multi-step (2-node) sequential chains inside each parallel arm plus post-join signal wait and SQLite restart.",
        "requirements": [
            "R1: Parse manifest; quarantine on error.",
            "R2: Verify HS tariff band.",
            "R3-R4: Arm A — screen sanctions then estimate customs duty.",
            "R5-R6: Arm B — reserve carrier slot then quote route.",
            "R7: Join both arms into clearance packet.",
            "R8: Wait for broker approval (durable across SQLite restart).",
            "R9: Issue bill of lading.",
        ],
        "remaining_implementation": ["Customs EDI/HS lookup", "OFAC/sanctions screening API", "Carrier booking API", "Broker portal auth", "PDF BOL generation"],
        "saturation_boundary": "Multi-step linear parallel arms + durable wait verified; sanctions denial cannot branch directly inside Arm A.",
    })

    # I06: Telecommunications — Intermediate / Long (12 ops) — MAX 4-arm fork width!
    i06_spec = {
        "schema_version": 2,
        "namespace": "campaign",
        "id": "subscriber-provisioning",
        "version": "1.0.0",
        "name": "Telecom subscriber 4-arm provisioning",
        "inputs": ["order_id", "plan_code", "region"],
        "steps": [
            {"id": "validate-order", "effect": "pure", "inputs": {"oid": "workflow.inputs.order_id", "plan": "workflow.inputs.plan_code"}, "outputs": {"order_key": "string"}},
            {"id": "check-line-capacity", "effect": "pure", "inputs": {"region": "workflow.inputs.region"}, "outputs": {"node_id": "string"}},
            {"id": "assign-number", "effect": "pure", "inputs": {"node": "steps.check-line-capacity.outputs.node_id"}, "outputs": {"msisdn": "string"}},
            {"id": "reserve-bandwidth", "effect": "pure", "inputs": {"node": "steps.check-line-capacity.outputs.node_id"}, "outputs": {"bw_slot": "string"}},
            {"id": "configure-voicemail", "effect": "pure", "inputs": {"oid": "steps.validate-order.outputs.order_key"}, "outputs": {"vm_box": "string"}},
            {"id": "provision-callerid", "effect": "pure", "inputs": {"oid": "steps.validate-order.outputs.order_key"}, "outputs": {"cid_tag": "string"}},
            {"id": "activate-profile", "effect": "pure",
             "inputs": {"msisdn": "steps.assign-number.outputs.msisdn", "bw": "steps.reserve-bandwidth.outputs.bw_slot", "vm": "steps.configure-voicemail.outputs.vm_box", "cid": "steps.provision-callerid.outputs.cid_tag"},
             "outputs": {"profile_ref": "string"}},
            {"id": "await-install-confirm", "wait_timeout": "2s", "outputs": {"tech_id": "string"}},
            {"id": "verify-dialtone", "effect": "pure", "max_attempts": 2, "timeout": "5s",
             "inputs": {"profile": "steps.activate-profile.outputs.profile_ref", "tech": "steps.await-install-confirm.outputs.tech_id"},
             "outputs": {"ready": "boolean", "diag_note": "string"}},
            {"id": "send-activation", "effect": "simulated",
             "inputs": {"profile": "steps.activate-profile.outputs.profile_ref", "diag": "steps.verify-dialtone.outputs.diag_note"},
             "outputs": {"welcome_id": "string"}},
            {"id": "open-field-ticket", "effect": "simulated",
             "inputs": {"profile": "steps.activate-profile.outputs.profile_ref", "diag": "steps.verify-dialtone.outputs.diag_note"},
             "outputs": {"ticket_id": "string"}},
            {"id": "reject-bad-order", "effect": "simulated",
             "inputs": {"oid": "workflow.inputs.order_id"},
             "outputs": {"reject_ref": "string"}},
        ],
        "routes": [
            {"from": "validate-order", "to": "check-line-capacity"},
            {"from": "validate-order", "to": "reject-bad-order", "on_error": True},
            {"from": "check-line-capacity", "to": "assign-number"},
            {"from": "check-line-capacity", "to": "reserve-bandwidth"},
            {"from": "check-line-capacity", "to": "configure-voicemail"},
            {"from": "check-line-capacity", "to": "provision-callerid"},
            {"from": "assign-number", "to": "activate-profile"},
            {"from": "reserve-bandwidth", "to": "activate-profile"},
            {"from": "configure-voicemail", "to": "activate-profile"},
            {"from": "provision-callerid", "to": "activate-profile"},
            {"from": "activate-profile", "to": "await-install-confirm"},
            {"from": "await-install-confirm", "to": "verify-dialtone"},
            {"from": "verify-dialtone", "to": "send-activation", "when": {"output": "ready", "equals": True}},
            {"from": "verify-dialtone", "to": "open-field-ticket", "when": {"output": "ready", "equals": False}},
        ],
    }
    i06_suite = {
        "cases": [
            {
                "name": "four-arm-parallel-activated",
                "inputs": {"order_id": "TEL-1", "plan_code": "FIBER-1G", "region": "HYD"},
                "signals": {"await-install-confirm": {"tech_id": "TCH-9"}},
                "adapters": {
                    "validate-order": {"outputs": {"order_key": "OK-1"}},
                    "check-line-capacity": {"outputs": {"node_id": "OLT-3"}},
                    "assign-number": {"delay_ms": 120, "outputs": {"msisdn": "+910001"}},
                    "reserve-bandwidth": {"delay_ms": 120, "outputs": {"bw_slot": "BW-1G"}},
                    "configure-voicemail": {"delay_ms": 120, "outputs": {"vm_box": "VM-1"}},
                    "provision-callerid": {"delay_ms": 120, "outputs": {"cid_tag": "CID-1"}},
                    "activate-profile": {"outputs": {"profile_ref": "PRF-1"}},
                    "verify-dialtone": {"fail_attempts": 1, "outputs": {"ready": True, "diag_note": "ok-2nd"}},
                    "send-activation": {"outputs": {"welcome_id": "WLC-1"}},
                    "open-field-ticket": {"outputs": {"ticket_id": "UNUSED"}},
                    "reject-bad-order": {"outputs": {"reject_ref": "UNUSED"}},
                },
                "expect": {"status": "completed", "min_parallel": 4, "outputs": {"send-activation": {"welcome_id": "WLC-1"}}},
            },
            {
                "name": "dialtone-fail-opens-ticket",
                "inputs": {"order_id": "TEL-2", "plan_code": "FIBER-1G", "region": "HYD"},
                "signals": {"await-install-confirm": {"tech_id": "TCH-9"}},
                "adapters": {
                    "validate-order": {"outputs": {"order_key": "OK-2"}},
                    "check-line-capacity": {"outputs": {"node_id": "OLT-3"}},
                    "assign-number": {"outputs": {"msisdn": "+910002"}},
                    "reserve-bandwidth": {"outputs": {"bw_slot": "BW-1G"}},
                    "configure-voicemail": {"outputs": {"vm_box": "VM-2"}},
                    "provision-callerid": {"outputs": {"cid_tag": "CID-2"}},
                    "activate-profile": {"outputs": {"profile_ref": "PRF-2"}},
                    "verify-dialtone": {"outputs": {"ready": False, "diag_note": "no-sync"}},
                    "send-activation": {"outputs": {"welcome_id": "UNUSED"}},
                    "open-field-ticket": {"outputs": {"ticket_id": "FLD-2"}},
                    "reject-bad-order": {"outputs": {"reject_ref": "UNUSED"}},
                },
                "expect": {"status": "completed", "outputs": {"open-field-ticket": {"ticket_id": "FLD-2"}}},
            },
        ]
    }
    designs.append({
        "campaign_id": "I06",
        "name": "Telecom subscriber 4-arm provisioning",
        "domain": "Telecommunications",
        "complexity": "Intermediate",
        "length_category": "Long",
        "bundle": "stage2-i06-telecom-provision",
        "spec": i06_spec,
        "suite": i06_suite,
        "requirements_count": 12,
        "architecture_decisions": 7,
        "control_flow_decisions": 4,
        "failure_scenarios": 2,
        "supported_features": ["EXACT max fork width (4 arms, min_parallel: 4)", "on_error terminal", "Signal wait", "Retry on verification", "Post-verify binary routing"],
        "unsupported_requirements": ["Rollback of already-allocated telecom resources if dialtone fails (compensation disallowed on branched graphs)"],
        "differentiator": "Hits EXACT maximum supported fork width (4 concurrent arms) verified with min_parallel: 4 in a 12-step DAG with signal wait and routing.",
        "requirements": [f"R{i+1}: Telecom provisioning step {s['id']}." for i, s in enumerate(i06_spec["steps"])],
        "remaining_implementation": ["OSS/BSS provisioning APIs", "OLT bandwidth reservation", "SIP/dialtone probe", "Rollback of reserved number/bandwidth on failure (unsupported on branched DAGs)"],
        "saturation_boundary": "Max 4-arm fork verified; real-world telecom rollback on partial activation failure cannot be paired with branching in authoring.",
    })

    # I07: Energy management — Intermediate / Long (15 ops — just below 16 boundary!)
    i07_spec = {
        "schema_version": 2,
        "namespace": "campaign",
        "id": "grid-dispatch-schedule",
        "version": "1.0.0",
        "name": "Regional grid dispatch scheduling",
        "inputs": ["window_id", "zone_code"],
        "steps": [
            {"id": "forecast-load", "effect": "pure", "inputs": {"wid": "workflow.inputs.window_id", "zone": "workflow.inputs.zone_code"}, "outputs": {"load_mw": "string"}},
            {"id": "fallback-safe-plan", "effect": "simulated", "inputs": {"zone": "workflow.inputs.zone_code"}, "outputs": {"safe_plan_id": "string"}},
            {"id": "verify-reserves", "effect": "pure", "inputs": {"load": "steps.forecast-load.outputs.load_mw"}, "outputs": {"reserve_band": "string"}},
            {"id": "check-solar", "effect": "pure", "inputs": {"zone": "workflow.inputs.zone_code"}, "outputs": {"solar_raw": "string"}},
            {"id": "adjust-solar", "effect": "pure", "inputs": {"raw": "steps.check-solar.outputs.solar_raw"}, "outputs": {"solar_mw": "string"}},
            {"id": "check-wind", "effect": "pure", "inputs": {"zone": "workflow.inputs.zone_code"}, "outputs": {"wind_raw": "string"}},
            {"id": "adjust-wind", "effect": "pure", "inputs": {"raw": "steps.check-wind.outputs.wind_raw"}, "outputs": {"wind_mw": "string"}},
            {"id": "check-hydro", "effect": "pure", "inputs": {"zone": "workflow.inputs.zone_code"}, "outputs": {"hydro_raw": "string"}},
            {"id": "adjust-hydro", "effect": "pure", "inputs": {"raw": "steps.check-hydro.outputs.hydro_raw"}, "outputs": {"hydro_mw": "string"}},
            {"id": "optimize-dispatch", "effect": "pure",
             "inputs": {"res": "steps.verify-reserves.outputs.reserve_band", "s": "steps.adjust-solar.outputs.solar_mw", "w": "steps.adjust-wind.outputs.wind_mw", "h": "steps.adjust-hydro.outputs.hydro_mw"},
             "outputs": {"plan_doc": "string"}},
            {"id": "check-constraint", "effect": "pure", "inputs": {"plan": "steps.optimize-dispatch.outputs.plan_doc"}, "outputs": {"feasible": "boolean"}},
            {"id": "issue-curtailment", "effect": "simulated", "inputs": {"plan": "steps.optimize-dispatch.outputs.plan_doc"}, "outputs": {"alert_ref": "string"}},
            {"id": "await-operator-ack", "wait_timeout": "2s", "outputs": {"operator": "string"}},
            {"id": "commit-schedule", "effect": "simulated", "inputs": {"plan": "steps.optimize-dispatch.outputs.plan_doc", "op": "steps.await-operator-ack.outputs.operator"}, "outputs": {"sched_id": "string"}},
            {"id": "notify-substations", "effect": "simulated", "inputs": {"sched": "steps.commit-schedule.outputs.sched_id"}, "outputs": {"ack_summary": "string"}},
        ],
        "routes": [
            {"from": "forecast-load", "to": "verify-reserves"},
            {"from": "forecast-load", "to": "fallback-safe-plan", "on_error": True},
            {"from": "verify-reserves", "to": "check-solar"},
            {"from": "verify-reserves", "to": "check-wind"},
            {"from": "verify-reserves", "to": "check-hydro"},
            {"from": "check-solar", "to": "adjust-solar"},
            {"from": "check-wind", "to": "adjust-wind"},
            {"from": "check-hydro", "to": "adjust-hydro"},
            {"from": "adjust-solar", "to": "optimize-dispatch"},
            {"from": "adjust-wind", "to": "optimize-dispatch"},
            {"from": "adjust-hydro", "to": "optimize-dispatch"},
            {"from": "optimize-dispatch", "to": "check-constraint"},
            {"from": "check-constraint", "to": "issue-curtailment", "when": {"output": "feasible", "equals": False}},
            {"from": "check-constraint", "to": "await-operator-ack", "when": {"output": "feasible", "equals": True}},
            {"from": "await-operator-ack", "to": "commit-schedule"},
            {"from": "commit-schedule", "to": "notify-substations"},
        ],
    }
    i07_suite = {
        "cases": [
            {
                "name": "feasible-3x2-parallel-committed",
                "inputs": {"window_id": "W-20261231-18", "zone_code": "WEST-1"},
                "signals": {"await-operator-ack": {"operator": "OP-7"}},
                "adapters": {
                    "forecast-load": {"outputs": {"load_mw": "4200"}},
                    "fallback-safe-plan": {"outputs": {"safe_plan_id": "UNUSED"}},
                    "verify-reserves": {"outputs": {"reserve_band": "R-500"}},
                    "check-solar": {"delay_ms": 80, "outputs": {"solar_raw": "900"}},
                    "adjust-solar": {"delay_ms": 80, "outputs": {"solar_mw": "850"}},
                    "check-wind": {"delay_ms": 80, "outputs": {"wind_raw": "700"}},
                    "adjust-wind": {"delay_ms": 80, "outputs": {"wind_mw": "680"}},
                    "check-hydro": {"delay_ms": 80, "outputs": {"hydro_raw": "1200"}},
                    "adjust-hydro": {"delay_ms": 80, "outputs": {"hydro_mw": "1180"}},
                    "optimize-dispatch": {"outputs": {"plan_doc": "PLAN-18"}},
                    "check-constraint": {"outputs": {"feasible": True}},
                    "issue-curtailment": {"outputs": {"alert_ref": "UNUSED"}},
                    "commit-schedule": {"outputs": {"sched_id": "SCH-18"}},
                    "notify-substations": {"outputs": {"ack_summary": "ALL-ACK"}},
                },
                "expect": {"status": "completed", "min_parallel": 3, "outputs": {"notify-substations": {"ack_summary": "ALL-ACK"}}},
            },
            {
                "name": "infeasible-curtailment",
                "inputs": {"window_id": "W-PEAK", "zone_code": "WEST-1"},
                "adapters": {
                    "forecast-load": {"outputs": {"load_mw": "9900"}},
                    "fallback-safe-plan": {"outputs": {"safe_plan_id": "UNUSED"}},
                    "verify-reserves": {"outputs": {"reserve_band": "R-LOW"}},
                    "check-solar": {"outputs": {"solar_raw": "0"}},
                    "adjust-solar": {"outputs": {"solar_mw": "0"}},
                    "check-wind": {"outputs": {"wind_raw": "100"}},
                    "adjust-wind": {"outputs": {"wind_mw": "90"}},
                    "check-hydro": {"outputs": {"hydro_raw": "500"}},
                    "adjust-hydro": {"outputs": {"hydro_mw": "480"}},
                    "optimize-dispatch": {"outputs": {"plan_doc": "DEFICIT"}},
                    "check-constraint": {"outputs": {"feasible": False}},
                    "issue-curtailment": {"outputs": {"alert_ref": "CURT-1"}},
                    "commit-schedule": {"outputs": {"sched_id": "x"}},
                    "notify-substations": {"outputs": {"ack_summary": "x"}},
                },
                "expect": {"status": "completed", "outputs": {"issue-curtailment": {"alert_ref": "CURT-1"}}},
            },
        ]
    }
    designs.append({
        "campaign_id": "I07",
        "name": "Regional grid dispatch scheduling",
        "domain": "Energy management",
        "complexity": "Intermediate",
        "length_category": "Long",
        "bundle": "stage2-i07-grid-dispatch",
        "spec": i07_spec,
        "suite": i07_suite,
        "requirements_count": 15,
        "architecture_decisions": 7,
        "control_flow_decisions": 4,
        "failure_scenarios": 2,
        "supported_features": ["15-step DAG (limit-1 probe)", "3x2 multi-step parallel arms", "min_parallel: 3", "on_error fallback", "Conditional branch", "Signal wait"],
        "unsupported_requirements": ["Real numeric MW optimization ports", "Iterative re-dispatch loop on infeasible plan"],
        "differentiator": "15-step boundary neighbor (limit-1) combining 3 multi-step parallel generation arms, constraint branching, operator signal, and fallback plan.",
        "requirements": [f"R{i+1}: Grid dispatch operation {s['id']}." for i, s in enumerate(i07_spec["steps"])],
        "remaining_implementation": ["SCADA telemetry feeds", "Linear programming optimizer", "Substation ICCP protocol", "Operator console & auth"],
        "saturation_boundary": "Just below 16-step cap; real grid dispatch requires numeric vectors and iterative re-solve loops.",
    })

    # I08: Infrastructure maintenance — Intermediate / Long (16 ops — EXACT 16-step dense DAG!)
    i08_spec = {
        "schema_version": 2,
        "namespace": "campaign",
        "id": "bridge-inspection-campaign",
        "version": "1.0.0",
        "name": "Bridge structural inspection and closure DAG",
        "inputs": ["bridge_id", "inspection_code"],
        "steps": [
            {"id": "intake-ticket", "effect": "pure", "inputs": {"bid": "workflow.inputs.bridge_id", "code": "workflow.inputs.inspection_code"}, "outputs": {"ticket_key": "string"}},
            {"id": "escalate-emergency", "effect": "simulated", "inputs": {"bid": "workflow.inputs.bridge_id"}, "outputs": {"esc_id": "string"}},
            {"id": "verify-permit", "effect": "pure", "inputs": {"t": "steps.intake-ticket.outputs.ticket_key"}, "outputs": {"permit_ref": "string"}},
            {"id": "scan-deck", "effect": "pure", "inputs": {"p": "steps.verify-permit.outputs.permit_ref"}, "outputs": {"deck_raw": "string"}},
            {"id": "score-deck", "effect": "pure", "inputs": {"d": "steps.scan-deck.outputs.deck_raw"}, "outputs": {"deck_score": "string"}},
            {"id": "scan-piers", "effect": "pure", "inputs": {"p": "steps.verify-permit.outputs.permit_ref"}, "outputs": {"pier_raw": "string"}},
            {"id": "score-piers", "effect": "pure", "inputs": {"d": "steps.scan-piers.outputs.pier_raw"}, "outputs": {"pier_score": "string"}},
            {"id": "scan-cables", "effect": "pure", "inputs": {"p": "steps.verify-permit.outputs.permit_ref"}, "outputs": {"cable_raw": "string"}},
            {"id": "score-cables", "effect": "pure", "inputs": {"d": "steps.scan-cables.outputs.cable_raw"}, "outputs": {"cable_score": "string"}},
            {"id": "scan-bearings", "effect": "pure", "inputs": {"p": "steps.verify-permit.outputs.permit_ref"}, "outputs": {"bear_raw": "string"}},
            {"id": "score-bearings", "effect": "pure", "inputs": {"d": "steps.scan-bearings.outputs.bear_raw"}, "outputs": {"bear_score": "string"}},
            {"id": "score-structural-risk", "effect": "pure",
             "inputs": {"a": "steps.score-deck.outputs.deck_score", "b": "steps.score-piers.outputs.pier_score", "c": "steps.score-cables.outputs.cable_score", "d": "steps.score-bearings.outputs.bear_score"},
             "outputs": {"close": "boolean", "risk_note": "string"}},
            {"id": "issue-closure-order", "effect": "simulated", "inputs": {"note": "steps.score-structural-risk.outputs.risk_note"}, "outputs": {"closure_id": "string"}},
            {"id": "await-engineer-review", "wait_timeout": "2s", "outputs": {"eng_id": "string"}},
            {"id": "schedule-repair", "effect": "simulated", "inputs": {"note": "steps.score-structural-risk.outputs.risk_note", "eng": "steps.await-engineer-review.outputs.eng_id"}, "outputs": {"work_order": "string"}},
            {"id": "archive-report", "effect": "simulated", "inputs": {"wo": "steps.schedule-repair.outputs.work_order"}, "outputs": {"archive_ref": "string"}},
        ],
        "routes": [
            {"from": "intake-ticket", "to": "verify-permit"},
            {"from": "intake-ticket", "to": "escalate-emergency", "on_error": True},
            {"from": "verify-permit", "to": "scan-deck"},
            {"from": "verify-permit", "to": "scan-piers"},
            {"from": "verify-permit", "to": "scan-cables"},
            {"from": "verify-permit", "to": "scan-bearings"},
            {"from": "scan-deck", "to": "score-deck"},
            {"from": "scan-piers", "to": "score-piers"},
            {"from": "scan-cables", "to": "score-cables"},
            {"from": "scan-bearings", "to": "score-bearings"},
            {"from": "score-deck", "to": "score-structural-risk"},
            {"from": "score-piers", "to": "score-structural-risk"},
            {"from": "score-cables", "to": "score-structural-risk"},
            {"from": "score-bearings", "to": "score-structural-risk"},
            {"from": "score-structural-risk", "to": "issue-closure-order", "when": {"output": "close", "equals": True}},
            {"from": "score-structural-risk", "to": "await-engineer-review", "when": {"output": "close", "equals": False}},
            {"from": "await-engineer-review", "to": "schedule-repair"},
            {"from": "schedule-repair", "to": "archive-report"},
        ],
    }
    i08_suite = {
        "cases": [
            {
                "name": "dense-4x2-parallel-repair",
                "inputs": {"bridge_id": "BR-404", "inspection_code": "ANN-26"},
                "signals": {"await-engineer-review": {"eng_id": "PE-12"}},
                "adapters": {
                    "intake-ticket": {"outputs": {"ticket_key": "TK-404"}},
                    "escalate-emergency": {"outputs": {"esc_id": "UNUSED"}},
                    "verify-permit": {"outputs": {"permit_ref": "PM-404"}},
                    "scan-deck": {"delay_ms": 80, "outputs": {"deck_raw": "ok"}},
                    "score-deck": {"delay_ms": 80, "outputs": {"deck_score": "8"}},
                    "scan-piers": {"delay_ms": 80, "outputs": {"pier_raw": "ok"}},
                    "score-piers": {"delay_ms": 80, "outputs": {"pier_score": "7"}},
                    "scan-cables": {"delay_ms": 80, "outputs": {"cable_raw": "ok"}},
                    "score-cables": {"delay_ms": 80, "outputs": {"cable_score": "9"}},
                    "scan-bearings": {"delay_ms": 80, "outputs": {"bear_raw": "ok"}},
                    "score-bearings": {"delay_ms": 80, "outputs": {"bear_score": "8"}},
                    "score-structural-risk": {"outputs": {"close": False, "risk_note": "moderate"}},
                    "issue-closure-order": {"outputs": {"closure_id": "UNUSED"}},
                    "schedule-repair": {"outputs": {"work_order": "WO-404"}},
                    "archive-report": {"outputs": {"archive_ref": "ARC-404"}},
                },
                "expect": {"status": "completed", "min_parallel": 4, "outputs": {"archive-report": {"archive_ref": "ARC-404"}}},
            },
            {
                "name": "critical-risk-closure",
                "inputs": {"bridge_id": "BR-911", "inspection_code": "URG-26"},
                "adapters": {
                    "intake-ticket": {"outputs": {"ticket_key": "TK-911"}},
                    "escalate-emergency": {"outputs": {"esc_id": "UNUSED"}},
                    "verify-permit": {"outputs": {"permit_ref": "PM-911"}},
                    "scan-deck": {"outputs": {"deck_raw": "crack"}},
                    "score-deck": {"outputs": {"deck_score": "2"}},
                    "scan-piers": {"outputs": {"pier_raw": "scour"}},
                    "score-piers": {"outputs": {"pier_score": "1"}},
                    "scan-cables": {"outputs": {"cable_raw": "rust"}},
                    "score-cables": {"outputs": {"cable_score": "3"}},
                    "scan-bearings": {"outputs": {"bear_raw": "seized"}},
                    "score-bearings": {"outputs": {"bear_score": "2"}},
                    "score-structural-risk": {"outputs": {"close": True, "risk_note": "critical"}},
                    "issue-closure-order": {"outputs": {"closure_id": "CLS-911"}},
                    "schedule-repair": {"outputs": {"work_order": "x"}},
                    "archive-report": {"outputs": {"archive_ref": "x"}},
                },
                "expect": {"status": "completed", "outputs": {"issue-closure-order": {"closure_id": "CLS-911"}}},
            },
        ]
    }
    designs.append({
        "campaign_id": "I08",
        "name": "Bridge structural inspection and closure DAG",
        "domain": "Infrastructure maintenance",
        "complexity": "Intermediate",
        "length_category": "Long",
        "bundle": "stage2-i08-bridge-inspection",
        "spec": i08_spec,
        "suite": i08_suite,
        "requirements_count": 16,
        "architecture_decisions": 8,
        "control_flow_decisions": 5,
        "failure_scenarios": 2,
        "supported_features": ["EXACT 16-step max DAG", "18 transitions", "4x2 parallel inspection arms (min_parallel: 4)", "on_error terminal", "Conditional branch", "Signal wait"],
        "unsupported_requirements": ["Archival step after closure branch (would require alternative merge, rejected)"],
        "differentiator": "Maximum-length (16 steps) AND highest-density (18 edges, 4x2 parallel arms) fully qualified Intermediate workflow.",
        "requirements": [f"R{i+1}: Bridge inspection step {s['id']}." for i, s in enumerate(i08_spec["steps"])],
        "remaining_implementation": ["Drone/LiDAR image analysis", "Structural scoring models", "DOT closure notification API", "Alternative merge for shared archival step"],
        "saturation_boundary": "At 16-step ceiling with 4x2 parallel arms; adding shared post-branch archival requires alternative merge (unsupported).",
    })

    # I09: Disaster response — Intermediate / Extreme (32 ops)
    i09_steps = [{"id": "declare-incident", "effect": "pure", "inputs": {"inc": "workflow.inputs.incident_id"}, "outputs": {"inc_key": "string"}}]
    i09_routes = []
    tracks = ["north", "south", "east", "west"]
    stages = ["assess", "clear-route", "stage-supplies", "open-shelter", "assign-medics", "verify-comms", "report-headcount"]
    for t in tracks:
        prev = "declare-incident"
        for st in stages:
            sid = f"{t}-{st}"
            i09_steps.append({"id": sid, "effect": "pure", "inputs": {"ref": f"steps.{prev}.outputs.out" if prev != "declare-incident" else "steps.declare-incident.outputs.inc_key"}, "outputs": {"out": "string"}})
            i09_routes.append({"from": prev, "to": sid})
            prev = sid
    # 1 + 28 = 29; add 3 closing ops = 32
    i09_steps.append({"id": "aggregate-readiness", "effect": "pure", "inputs": {t: f"steps.{t}-report-headcount.outputs.out" for t in tracks}, "outputs": {"all_ready": "boolean"}})
    for t in tracks:
        i09_routes.append({"from": f"{t}-report-headcount", "to": "aggregate-readiness"})
    i09_steps.append({"id": "publish-briefing", "effect": "simulated", "inputs": {"ok": "steps.aggregate-readiness.outputs.all_ready"}, "outputs": {"brief_id": "string"}})
    i09_steps.append({"id": "activate-mutual-aid", "effect": "simulated", "inputs": {"ok": "steps.aggregate-readiness.outputs.all_ready"}, "outputs": {"aid_ref": "string"}})
    i09_routes.append({"from": "aggregate-readiness", "to": "publish-briefing", "when": {"output": "all_ready", "equals": True}})
    i09_routes.append({"from": "aggregate-readiness", "to": "activate-mutual-aid", "when": {"output": "all_ready", "equals": False}})
    i09_spec = {
        "schema_version": 2,
        "namespace": "campaign",
        "id": "regional-shelter-activation",
        "version": "1.0.0",
        "name": "Regional disaster shelter activation (4 zones)",
        "inputs": ["incident_id"],
        "steps": i09_steps,
        "routes": i09_routes,
    }
    designs.append({
        "campaign_id": "I09",
        "name": "Regional disaster shelter activation (4 zones)",
        "domain": "Disaster response",
        "complexity": "Intermediate",
        "length_category": "Extreme",
        "bundle": "stage2-i09-shelter-32",
        "expected_unsupported": True,
        "spec": i09_spec,
        "suite": None,
        "requirements_count": 32,
        "architecture_decisions": 6,
        "control_flow_decisions": 5,
        "failure_scenarios": 2,
        "supported_features": ["4-arm parallel topology pattern itself is valid when <=16 total steps"],
        "unsupported_requirements": ["32 steps > 16 maxItems/maxGraphSteps", "34 transitions > 32 (2*maxGraphSteps) transition cap"],
        "differentiator": "Representative 32-operation Extreme Intermediate workflow; exceeds BOTH step limit (32>16) and transition limit (34>32).",
        "requirements": [f"R{i+1}: Disaster response op {s['id']}." for i, s in enumerate(i09_steps)],
        "mapping_notes": "Preserved full 32-op 4-zone design. Can be split into 4 independent zone workflows (7 ops each) + 1 aggregator workflow (4 ops), requiring app-owned fan-out/join.",
        "remaining_implementation": ["Cross-workflow 4-zone parallel launcher & barrier", "GIS hazard feeds", "Shelter inventory DB", "Emergency radio/SMS dispatch"],
        "saturation_boundary": "Single-package limit exceeded on both nodes (32>16) and edges (34>32). Decomposing into 5 packages loses engine-enforced parallel join.",
    })

    # I10: Aerospace operations — Intermediate / Extreme (50 ops)
    i10_steps = [{"id": "open-countdown", "effect": "pure", "inputs": {"mission": "workflow.inputs.mission_id"}, "outputs": {"cnt_key": "string"}}]
    i10_routes = []
    subsystems = ["propulsion", "avionics", "telemetry", "range-safety", "weather"]
    checks = ["power-on", "self-test", "sensor-sync", "cal-verify", "link-lock", "margin-calc", "fault-clear", "redundancy", "signoff"]
    for sub in subsystems:
        prev = "open-countdown"
        for ck in checks:
            sid = f"{sub[:4]}-{ck}"
            i10_steps.append({"id": sid, "effect": "pure", "inputs": {"ref": f"steps.{prev}.outputs.out" if prev != "open-countdown" else "steps.open-countdown.outputs.cnt_key"}, "outputs": {"out": "string"}})
            i10_routes.append({"from": prev, "to": sid})
            prev = sid
    # 1 + 45 = 46; add 4 closing ops = 50
    i10_steps.append({"id": "poll-go-nogo", "effect": "pure", "inputs": {f"s{i}": f"steps.{sub[:4]}-signoff.outputs.out" for i, sub in enumerate(subsystems)}, "outputs": {"go": "boolean"}})
    for sub in subsystems:
        i10_routes.append({"from": f"{sub[:4]}-signoff", "to": "poll-go-nogo"})
    i10_steps.append({"id": "await-flight-director", "wait_timeout": "30s", "outputs": {"fd_code": "string"}})
    i10_steps.append({"id": "authorize-terminal-count", "effect": "simulated", "inputs": {"fd": "steps.await-flight-director.outputs.fd_code"}, "outputs": {"auth_id": "string"}})
    i10_steps.append({"id": "hold-and-scrub", "effect": "simulated", "inputs": {"go": "steps.poll-go-nogo.outputs.go"}, "outputs": {"scrub_id": "string"}})
    i10_routes.append({"from": "poll-go-nogo", "to": "await-flight-director", "when": {"output": "go", "equals": True}})
    i10_routes.append({"from": "await-flight-director", "to": "authorize-terminal-count"})
    i10_routes.append({"from": "poll-go-nogo", "to": "hold-and-scrub", "when": {"output": "go", "equals": False}})
    i10_spec = {
        "schema_version": 2,
        "namespace": "campaign",
        "id": "launch-readiness-checklist",
        "version": "1.0.0",
        "name": "Orbital launch readiness 5-subsystem poll",
        "inputs": ["mission_id"],
        "steps": i10_steps,
        "routes": i10_routes,
    }
    designs.append({
        "campaign_id": "I10",
        "name": "Orbital launch readiness 5-subsystem poll",
        "domain": "Aerospace operations",
        "complexity": "Intermediate",
        "length_category": "Extreme",
        "bundle": "stage2-i10-launch-readiness-50",
        "expected_unsupported": True,
        "spec": i10_spec,
        "suite": None,
        "requirements_count": 50,
        "architecture_decisions": 7,
        "control_flow_decisions": 6,
        "failure_scenarios": 3,
        "supported_features": ["Each subsystem track (9 ops) fits individually inside a 16-step package"],
        "unsupported_requirements": ["50 steps > 16 step limit", "53 transitions > 32 transition limit", "5-arm parallel fork > 4 max fork width"],
        "differentiator": "Representative 50-operation Extreme Intermediate workflow hitting THREE simultaneous caps: steps (50>16), edges (53>32), and fork width (5>4).",
        "requirements": [f"R{i+1}: Launch readiness check {s['id']}." for i, s in enumerate(i10_steps)],
        "mapping_notes": "Intentionally preserved 5-subsystem 50-op graph. Could split into 5 independent 9-op subsystem packages + 1 coordinator, losing unified execution.",
        "remaining_implementation": ["Cross-workflow barrier for 5 subsystems", "Real-time telemetry streaming", "Flight-director console & multi-party sign-off", "Hardware interlocks"],
        "saturation_boundary": "Exceeds step cap (3.1x), edge cap (1.7x), and fork width cap (5 vs 4).",
    })

    return designs
