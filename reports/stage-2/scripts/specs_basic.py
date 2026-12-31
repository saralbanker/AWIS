#!/usr/bin/env python3
"""Basic primary workflow designs (B02-B10; B01 retained as external baseline)."""

from campaign_lib import make_linear_spec, make_linear_suite


def _chain_steps(defs):
    """Build chained step tuples where each step can pull previous output + workflow inputs."""
    out = []
    for item in defs:
        out.append(item)
    return out


def get_basic_designs():
    designs = []

    # B02: Education — Basic / Short (3 ops), Schema 2 with boolean input
    b02_spec = {
        "schema_version": 2,
        "namespace": "campaign",
        "id": "course-enrollment-check",
        "version": "1.0.0",
        "name": "Course enrollment eligibility check",
        "inputs": ["student_id", "course_code", "prerequisite_waived"],
        "input_types": {"prerequisite_waived": "boolean"},
        "steps": [
            {
                "id": "verify-standing",
                "effect": "pure",
                "inputs": {
                    "student_id": "workflow.inputs.student_id",
                    "waived": "workflow.inputs.prerequisite_waived",
                },
                "outputs": {"standing": "string", "eligible": "boolean"},
            },
            {
                "id": "check-seat-availability",
                "effect": "pure",
                "inputs": {
                    "course_code": "workflow.inputs.course_code",
                    "eligible": "steps.verify-standing.outputs.eligible",
                },
                "outputs": {"seat_token": "string", "available": "boolean"},
            },
            {
                "id": "confirm-roster-entry",
                "effect": "pure",
                "inputs": {
                    "standing": "steps.verify-standing.outputs.standing",
                    "seat_token": "steps.check-seat-availability.outputs.seat_token",
                    "available": "steps.check-seat-availability.outputs.available",
                },
                "outputs": {"confirmation": "string"},
            },
        ],
    }
    b02_suite = {
        "cases": [
            {
                "name": "waived-enroll-ok",
                "inputs": {"student_id": "STU-104", "course_code": "CS-301", "prerequisite_waived": True},
                "adapters": {
                    "verify-standing": {"inputs": {"student_id": "STU-104", "waived": True}, "outputs": {"standing": "good", "eligible": True}},
                    "check-seat-availability": {"inputs": {"course_code": "CS-301", "eligible": True}, "outputs": {"seat_token": "SEAT-9", "available": True}},
                    "confirm-roster-entry": {"inputs": {"standing": "good", "seat_token": "SEAT-9", "available": True}, "outputs": {"confirmation": "ENROLLED-CS301"}},
                },
                "expect": {
                    "status": "completed",
                    "outputs": {"confirm-roster-entry": {"confirmation": "ENROLLED-CS301"}},
                    "events": [
                        {"type": "StepCompleted", "step": "verify-standing", "attempt": 1},
                        {"type": "StepCompleted", "step": "check-seat-availability", "attempt": 1},
                        {"type": "StepCompleted", "step": "confirm-roster-entry", "attempt": 1},
                        {"type": "WorkflowCompleted"},
                    ],
                },
            },
            {
                "name": "unwaived-bool-false-propagation",
                "inputs": {"student_id": "STU-202", "course_code": "CS-401", "prerequisite_waived": False},
                "adapters": {
                    "verify-standing": {"inputs": {"student_id": "STU-202", "waived": False}, "outputs": {"standing": "probation", "eligible": False}},
                    "check-seat-availability": {"inputs": {"course_code": "CS-401", "eligible": False}, "outputs": {"seat_token": "NONE", "available": False}},
                    "confirm-roster-entry": {"inputs": {"standing": "probation", "seat_token": "NONE", "available": False}, "outputs": {"confirmation": "WAITLISTED"}},
                },
                "expect": {"status": "completed", "outputs": {"confirm-roster-entry": {"confirmation": "WAITLISTED"}}},
            },
            {
                "name": "seat-lookup-failure",
                "inputs": {"student_id": "STU-104", "course_code": "CS-301", "prerequisite_waived": True},
                "adapters": {
                    "verify-standing": {"outputs": {"standing": "good", "eligible": True}},
                    "check-seat-availability": {"fail_attempts": 1, "outputs": {"seat_token": "x", "available": False}},
                    "confirm-roster-entry": {"outputs": {"confirmation": "x"}},
                },
                "expect": {"status": "failed", "events": [{"type": "StepFailed", "step": "check-seat-availability", "code": "handler_error"}]},
            },
        ]
    }
    designs.append({
        "campaign_id": "B02",
        "name": "Course enrollment eligibility check",
        "domain": "Education",
        "complexity": "Basic",
        "length_category": "Short",
        "bundle": "stage2-b02-course-enrollment",
        "spec": b02_spec,
        "suite": b02_suite,
        "requirements_count": 5,
        "architecture_decisions": 2,
        "control_flow_decisions": 0,
        "failure_scenarios": 1,
        "supported_features": ["Sequential chain", "Schema 2 typed boolean workflow input", "Typed boolean inter-step propagation", "Shared upstream output"],
        "unsupported_requirements": [],
        "differentiator": "Unlike B01 (single string port linear 2-step), exercises Schema 2 boolean workflow input and typed boolean propagation across 3 steps with multi-port assembly.",
        "requirements": [
            "R1: Accept student_id (string), course_code (string), and prerequisite_waived (boolean).",
            "R2: Verify student academic standing and produce standing label and eligible flag.",
            "R3: Check seat availability using course_code and eligibility flag.",
            "R4: Confirm roster entry combining standing, seat token, and availability.",
            "R5: Fail cleanly if any lookup returns an error.",
        ],
        "remaining_implementation": ["SIS database query for standing", "Course seat counter & locking/idempotency", "Roster persistence & email notification", "Student authentication/authorization"],
        "saturation_boundary": "100% of sequential typed orchestration generated; remaining work is exclusively registrar domain logic and SIS persistence.",
    })

    # B03: Subscription management — Basic / Short (5 ops), Schema 1 compatibility check!
    b03_spec = make_linear_spec(
        "subscription-tier-quote",
        "Subscription tier proration quote",
        ["account_id", "target_plan", "billing_region"],
        [
            ("lookup-account", "pure", {"account_id": "workflow.inputs.account_id"}, {"current_plan": "string", "cycle_day": "string"}),
            ("fetch-plan-rate", "pure", {"target_plan": "workflow.inputs.target_plan", "region": "workflow.inputs.billing_region"}, {"base_rate": "string", "currency": "string"}),
            ("compute-proration", "pure", {"current_plan": "steps.lookup-account.outputs.current_plan", "cycle_day": "steps.lookup-account.outputs.cycle_day", "base_rate": "steps.fetch-plan-rate.outputs.base_rate"}, {"prorated_amount": "string"}),
            ("format-invoice-preview", "pure", {"account_id": "workflow.inputs.account_id", "amount": "steps.compute-proration.outputs.prorated_amount", "currency": "steps.fetch-plan-rate.outputs.currency"}, {"preview_doc": "string"}),
            ("emit-quote-summary", "pure", {"preview": "steps.format-invoice-preview.outputs.preview_doc", "plan": "workflow.inputs.target_plan"}, {"quote_ref": "string", "summary": "string"}),
        ],
        schema_version=1,
    )
    designs.append({
        "campaign_id": "B03",
        "name": "Subscription tier proration quote",
        "domain": "Subscription management",
        "complexity": "Basic",
        "length_category": "Short",
        "bundle": "stage2-b03-subscription-quote",
        "spec": b03_spec,
        "suite": make_linear_suite(b03_spec, {"account_id": "ACC-77", "target_plan": "pro-annual", "billing_region": "IN"}, fail_step="compute-proration", concurrency=4),
        "requirements_count": 6,
        "architecture_decisions": 2,
        "control_flow_decisions": 0,
        "failure_scenarios": 1,
        "supported_features": ["Schema 1 compatibility", "5-step sequential pipeline", "Multi-port string propagation", "Concurrent instance execution"],
        "unsupported_requirements": ["Numeric/decimal currency types (string-only ports in Schema 1)"],
        "differentiator": "Exercises legacy Schema 1 (experimental-go-fixture-v1) profile with 5 steps, multi-input fan-in from workflow inputs and multiple ancestors, and 4-instance concurrency.",
        "requirements": [
            "R1: Accept account_id, target_plan, and billing_region.",
            "R2: Look up current plan and billing cycle day.",
            "R3: Fetch regional base rate and currency code.",
            "R4: Compute prorated amount using decimal-safe arithmetic (string-encoded at port boundary).",
            "R5: Format preview document and emit quote reference + summary.",
            "R6: Abort cleanly if proration fails.",
        ],
        "remaining_implementation": ["Exact decimal/currency math (no integer/decimal port type)", "Billing catalog API integration", "Tax lookup", "Quote TTL persistence"],
        "saturation_boundary": "Schema 1 produces full sequential plumbing without Result struct or typed booleans; money arithmetic remains string-serialized application code.",
    })

    # B04: Customer onboarding — Basic / Medium (6 ops)
    b04_spec = make_linear_spec(
        "customer-welcome-prep",
        "Customer onboarding welcome preparation",
        ["full_name", "email", "country_code"],
        [
            ("validate-email", "pure", {"email": "workflow.inputs.email"}, {"normalized_email": "string", "domain": "string"}),
            ("normalize-profile", "pure", {"full_name": "workflow.inputs.full_name", "email": "steps.validate-email.outputs.normalized_email"}, {"display_name": "string"}),
            ("assign-region", "pure", {"country_code": "workflow.inputs.country_code", "domain": "steps.validate-email.outputs.domain"}, {"region": "string", "locale": "string"}),
            ("generate-account-code", "pure", {"display_name": "steps.normalize-profile.outputs.display_name", "region": "steps.assign-region.outputs.region"}, {"account_code": "string"}),
            ("prepare-welcome-brief", "pure", {"display_name": "steps.normalize-profile.outputs.display_name", "locale": "steps.assign-region.outputs.locale", "account_code": "steps.generate-account-code.outputs.account_code"}, {"welcome_text": "string"}),
            ("record-onboarding-ticket", "pure", {"account_code": "steps.generate-account-code.outputs.account_code", "email": "steps.validate-email.outputs.normalized_email", "brief": "steps.prepare-welcome-brief.outputs.welcome_text"}, {"ticket_id": "string"}),
        ],
    )
    designs.append({
        "campaign_id": "B04",
        "name": "Customer onboarding welcome preparation",
        "domain": "Customer onboarding",
        "complexity": "Basic",
        "length_category": "Medium",
        "bundle": "stage2-b04-customer-onboarding",
        "spec": b04_spec,
        "suite": make_linear_suite(b04_spec, {"full_name": "Maya Patel", "email": "maya@example.org", "country_code": "IN"}, fail_step="assign-region"),
        "requirements_count": 7,
        "architecture_decisions": 2,
        "control_flow_decisions": 0,
        "failure_scenarios": 1,
        "supported_features": ["6-step sequential chain", "Long-range ancestor data references", "Multiple outputs per step"],
        "unsupported_requirements": [],
        "differentiator": "First Medium-length Basic workflow; heavily reuses early step outputs (validate-email) across 4 downstream steps to verify ancestor propagation.",
        "requirements": [
            "R1: Validate and normalize email and extract domain.",
            "R2: Normalize customer display name.",
            "R3: Assign service region and locale from country and domain.",
            "R4: Generate deterministic account code.",
            "R5: Render localized welcome brief.",
            "R6: Record onboarding ticket linking account code, email, and brief.",
            "R7: Fail if region assignment fails.",
        ],
        "remaining_implementation": ["RFC email verification/MX check", "Locale templates", "CRM ticket creation API", "Unique account code generator & collision guard"],
        "saturation_boundary": "Orchestration and typed data wiring saturated; all domain formatting and CRM I/O remain application-owned.",
    })

    # B05: Media publication — Basic / Medium (8 ops)
    b05_spec = make_linear_spec(
        "article-format-pipeline",
        "Article manuscript formatting pipeline",
        ["manuscript_id", "author_name", "section"],
        [
            ("ingest-manuscript", "pure", {"manuscript_id": "workflow.inputs.manuscript_id"}, {"raw_body": "string"}),
            ("strip-markup", "pure", {"raw_body": "steps.ingest-manuscript.outputs.raw_body"}, {"clean_text": "string"}),
            ("extract-headings", "pure", {"clean_text": "steps.strip-markup.outputs.clean_text"}, {"toc": "string", "title": "string"}),
            ("check-word-count", "pure", {"clean_text": "steps.strip-markup.outputs.clean_text"}, {"word_band": "string"}),
            ("generate-slug", "pure", {"title": "steps.extract-headings.outputs.title", "section": "workflow.inputs.section"}, {"slug": "string"}),
            ("build-excerpt", "pure", {"clean_text": "steps.strip-markup.outputs.clean_text", "word_band": "steps.check-word-count.outputs.word_band"}, {"excerpt": "string"}),
            ("assign-archive-key", "pure", {"slug": "steps.generate-slug.outputs.slug", "author": "workflow.inputs.author_name"}, {"archive_key": "string"}),
            ("stage-draft-bundle", "pure", {"archive_key": "steps.assign-archive-key.outputs.archive_key", "toc": "steps.extract-headings.outputs.toc", "excerpt": "steps.build-excerpt.outputs.excerpt"}, {"bundle_ref": "string"}),
        ],
    )
    designs.append({
        "campaign_id": "B05",
        "name": "Article manuscript formatting pipeline",
        "domain": "Media publication",
        "complexity": "Basic",
        "length_category": "Medium",
        "bundle": "stage2-b05-article-format",
        "spec": b05_spec,
        "suite": make_linear_suite(b05_spec, {"manuscript_id": "MS-901", "author_name": "R. Rao", "section": "science"}, fail_step="strip-markup"),
        "requirements_count": 8,
        "architecture_decisions": 2,
        "control_flow_decisions": 0,
        "failure_scenarios": 1,
        "supported_features": ["8-step sequential pipeline", "Multi-stage artifact enrichment"],
        "unsupported_requirements": [],
        "differentiator": "8-step linear content-processing ETL with zero branching; tests mid-length contract volume and large string payload handoff obligations.",
        "requirements": [
            "R1: Ingest raw manuscript by ID.",
            "R2: Strip unsafe markup.",
            "R3: Extract title and table of contents.",
            "R4: Measure word count band.",
            "R5: Generate canonical URL slug.",
            "R6: Build publication excerpt.",
            "R7: Assign deterministic archive key.",
            "R8: Stage final draft bundle reference.",
        ],
        "remaining_implementation": ["HTML sanitizer library", "NLP/excerpt builder", "Object storage write", "Slug uniqueness check", "Large payload storage (qualification caps port values at 256 bytes)"],
        "saturation_boundary": "Generated Go contracts cover pipeline wiring completely; note 256-byte qualification string cap forces simulated summaries rather than real article bodies.",
    })

    # B06: Inventory management — Basic / Medium (10 ops)
    b06_steps = [
        ("scan-manifest", "pure", {"manifest_ref": "workflow.inputs.manifest_ref"}, {"raw_lines": "string"}),
        ("parse-sku-list", "pure", {"raw_lines": "steps.scan-manifest.outputs.raw_lines"}, {"sku_list": "string"}),
        ("normalize-warehouse", "pure", {"warehouse": "workflow.inputs.warehouse_code"}, {"wh_key": "string"}),
        ("check-unit-labels", "pure", {"sku_list": "steps.parse-sku-list.outputs.sku_list"}, {"unit_status": "string"}),
        ("reconcile-shelf-count", "pure", {"wh_key": "steps.normalize-warehouse.outputs.wh_key", "sku_list": "steps.parse-sku-list.outputs.sku_list"}, {"count_sheet": "string"}),
        ("compute-variance-label", "pure", {"count_sheet": "steps.reconcile-shelf-count.outputs.count_sheet"}, {"variance_label": "string"}),
        ("tag-audit-status", "pure", {"variance": "steps.compute-variance-label.outputs.variance_label", "units": "steps.check-unit-labels.outputs.unit_status"}, {"audit_tag": "string"}),
        ("format-audit-sheet", "pure", {"sheet": "steps.reconcile-shelf-count.outputs.count_sheet", "tag": "steps.tag-audit-status.outputs.audit_tag"}, {"formatted_sheet": "string"}),
        ("summarize-exceptions", "pure", {"variance": "steps.compute-variance-label.outputs.variance_label", "wh_key": "steps.normalize-warehouse.outputs.wh_key"}, {"exception_note": "string"}),
        ("archive-audit-log", "pure", {"sheet": "steps.format-audit-sheet.outputs.formatted_sheet", "note": "steps.summarize-exceptions.outputs.exception_note", "auditor": "workflow.inputs.auditor_id"}, {"archive_id": "string"}),
    ]
    b06_spec = make_linear_spec("stock-audit-intake", "Warehouse stock audit intake", ["manifest_ref", "warehouse_code", "auditor_id"], b06_steps)
    designs.append({
        "campaign_id": "B06",
        "name": "Warehouse stock audit intake",
        "domain": "Inventory management",
        "complexity": "Basic",
        "length_category": "Medium",
        "bundle": "stage2-b06-stock-audit",
        "spec": b06_spec,
        "suite": make_linear_suite(b06_spec, {"manifest_ref": "MAN-44", "warehouse_code": "BLR-2", "auditor_id": "AUD-11"}, fail_step="reconcile-shelf-count", concurrency=4),
        "requirements_count": 10,
        "architecture_decisions": 2,
        "control_flow_decisions": 0,
        "failure_scenarios": 1,
        "supported_features": ["10-step sequential pipeline", "Multi-input step fan-in", "4-instance concurrency"],
        "unsupported_requirements": ["Batch/collection SKU array types (serialized as strings)"],
        "differentiator": "Top edge of Medium length (10 ops) with zero orchestration complexity; demonstrates linear growth of generated contracts and bindings.",
        "requirements": [f"R{i+1}: Perform {s[0].replace('-', ' ')} for warehouse audit." for i, s in enumerate(b06_steps)],
        "remaining_implementation": ["Barcode scanner integration", "WMS database queries", "Structured SKU list parsing", "Numeric variance calculation", "Audit log immutability/WORM storage"],
        "saturation_boundary": "Pure sequential control flow saturated; structured array/numeric SKU records require JSON-inside-string marshaling.",
    })

    # B07: Environmental monitoring — Basic / Long (12 ops)
    b07_steps = [
        ("receive-reading", "pure", {"payload": "workflow.inputs.raw_reading"}, {"reading_id": "string"}),
        ("validate-sensor-id", "pure", {"sensor_id": "workflow.inputs.sensor_id"}, {"sensor_tag": "string"}),
        ("normalize-station-code", "pure", {"station": "workflow.inputs.station_code"}, {"station_key": "string"}),
        ("check-unit-format", "pure", {"reading_id": "steps.receive-reading.outputs.reading_id"}, {"unit_ok": "string"}),
        ("calibrate-particulate", "pure", {"reading_id": "steps.receive-reading.outputs.reading_id", "sensor_tag": "steps.validate-sensor-id.outputs.sensor_tag"}, {"pm_value": "string"}),
        ("calibrate-ozone", "pure", {"reading_id": "steps.receive-reading.outputs.reading_id", "sensor_tag": "steps.validate-sensor-id.outputs.sensor_tag"}, {"o3_value": "string"}),
        ("calibrate-no2", "pure", {"reading_id": "steps.receive-reading.outputs.reading_id", "sensor_tag": "steps.validate-sensor-id.outputs.sensor_tag"}, {"no2_value": "string"}),
        ("compute-index-band", "pure", {"pm": "steps.calibrate-particulate.outputs.pm_value", "o3": "steps.calibrate-ozone.outputs.o3_value", "no2": "steps.calibrate-no2.outputs.no2_value"}, {"aqi_band": "string"}),
        ("classify-advisory", "pure", {"aqi_band": "steps.compute-index-band.outputs.aqi_band"}, {"advisory": "string"}),
        ("format-public-bulletin", "pure", {"station_key": "steps.normalize-station-code.outputs.station_key", "advisory": "steps.classify-advisory.outputs.advisory"}, {"bulletin": "string"}),
        ("attach-timestamp-label", "pure", {"bulletin": "steps.format-public-bulletin.outputs.bulletin", "unit_ok": "steps.check-unit-format.outputs.unit_ok"}, {"stamped": "string"}),
        ("store-daily-digest", "pure", {"stamped": "steps.attach-timestamp-label.outputs.stamped", "station_key": "steps.normalize-station-code.outputs.station_key"}, {"digest_ref": "string"}),
    ]
    b07_spec = make_linear_spec("air-quality-report", "Air quality monitoring daily digest", ["raw_reading", "sensor_id", "station_code"], b07_steps)
    designs.append({
        "campaign_id": "B07",
        "name": "Air quality monitoring daily digest",
        "domain": "Environmental monitoring",
        "complexity": "Basic",
        "length_category": "Long",
        "bundle": "stage2-b07-air-quality",
        "spec": b07_spec,
        "suite": make_linear_suite(b07_spec, {"raw_reading": "PM=42;O3=18;NO2=27", "sensor_id": "SNS-88", "station_code": "MUM-04"}, fail_step="calibrate-ozone"),
        "requirements_count": 12,
        "architecture_decisions": 2,
        "control_flow_decisions": 0,
        "failure_scenarios": 1,
        "supported_features": ["12-step sequential pipeline", "Multi-sensor fan-in aggregation step"],
        "unsupported_requirements": ["Floating-point sensor calibration ports (string-encoded)"],
        "differentiator": "Long but architecturally basic (12 sequential steps, zero branches/retries/waits); separates length cost from orchestration complexity.",
        "requirements": [f"R{i+1}: Execute {s[0].replace('-', ' ')} in daily air-quality digest." for i, s in enumerate(b07_steps)],
        "remaining_implementation": ["Sensor telemetry protocol", "Floating-point calibration curves", "EPA/CPCB AQI formula", "Time-series DB insert", "Public bulletin cache invalidation"],
        "saturation_boundary": "Full sequential orchestration generated; calibration math and numeric telemetry types remain application-owned.",
    })

    # B08: Manufacturing — Basic / Long (16 ops — EXACT maxGraphSteps BOUNDARY!)
    b08_names = [
        ("order-intake", {"order_ref": "workflow.inputs.order_ref"}, {"order_key": "string"}),
        ("verify-bom-revision", {"order_key": "steps.order-intake.outputs.order_key"}, {"bom_rev": "string"}),
        ("check-lot-format", {"lot_code": "workflow.inputs.lot_code"}, {"lot_key": "string"}),
        ("record-raw-alloy", {"lot_key": "steps.check-lot-format.outputs.lot_key"}, {"alloy_spec": "string"}),
        ("record-heat-number", {"lot_key": "steps.check-lot-format.outputs.lot_key"}, {"heat_no": "string"}),
        ("verify-machine-code", {"machine_id": "workflow.inputs.machine_id"}, {"machine_ok": "string"}),
        ("record-tooling-tag", {"machine_ok": "steps.verify-machine-code.outputs.machine_ok"}, {"tooling_tag": "string"}),
        ("check-coolant-spec", {"machine_ok": "steps.verify-machine-code.outputs.machine_ok"}, {"coolant_ok": "string"}),
        ("verify-gauge-calibration", {"tooling_tag": "steps.record-tooling-tag.outputs.tooling_tag"}, {"gauge_cert": "string"}),
        ("record-operator-badge", {"operator_id": "workflow.inputs.operator_id"}, {"badge_ok": "string"}),
        ("record-shift-window", {"badge_ok": "steps.record-operator-badge.outputs.badge_ok"}, {"shift_tag": "string"}),
        ("compute-batch-code", {"bom_rev": "steps.verify-bom-revision.outputs.bom_rev", "heat_no": "steps.record-heat-number.outputs.heat_no"}, {"batch_code": "string"}),
        ("format-qc-sheet", {"batch_code": "steps.compute-batch-code.outputs.batch_code", "gauge_cert": "steps.verify-gauge-calibration.outputs.gauge_cert", "alloy_spec": "steps.record-raw-alloy.outputs.alloy_spec"}, {"qc_sheet": "string"}),
        ("tag-packaging-spec", {"batch_code": "steps.compute-batch-code.outputs.batch_code", "coolant_ok": "steps.check-coolant-spec.outputs.coolant_ok"}, {"pkg_spec": "string"}),
        ("generate-barcode-label", {"batch_code": "steps.compute-batch-code.outputs.batch_code", "shift_tag": "steps.record-shift-window.outputs.shift_tag"}, {"barcode": "string"}),
        ("finalize-traveler-packet", {"qc_sheet": "steps.format-qc-sheet.outputs.qc_sheet", "pkg_spec": "steps.tag-packaging-spec.outputs.pkg_spec", "barcode": "steps.generate-barcode-label.outputs.barcode"}, {"traveler_id": "string"}),
    ]
    b08_steps = [(n, "pure", im, om) for n, im, om in b08_names]
    b08_spec = make_linear_spec("batch-traveler-compile", "Manufacturing batch traveler compilation", ["order_ref", "lot_code", "machine_id", "operator_id"], b08_steps)
    designs.append({
        "campaign_id": "B08",
        "name": "Manufacturing batch traveler compilation",
        "domain": "Manufacturing",
        "complexity": "Basic",
        "length_category": "Long",
        "bundle": "stage2-b08-batch-traveler",
        "spec": b08_spec,
        "suite": make_linear_suite(b08_spec, {"order_ref": "WO-550", "lot_code": "LOT-A12", "machine_id": "CNC-7", "operator_id": "OP-31"}, fail_step="verify-gauge-calibration", concurrency=8),
        "requirements_count": 16,
        "architecture_decisions": 2,
        "control_flow_decisions": 0,
        "failure_scenarios": 1,
        "supported_features": ["Exact 16-step maximum chain", "15 sequential edges", "8-instance concurrency"],
        "unsupported_requirements": [],
        "differentiator": "Sits on the EXACT maxGraphSteps=16 / maxItems=16 generation limit as a pure sequential chain — establishes the maximum generated Basic workflow length.",
        "requirements": [f"R{i+1}: Record/verify {n.replace('-', ' ')} on shop-floor batch traveler." for i, (n, _, _) in enumerate(b08_names)],
        "remaining_implementation": ["ERP BOM API", "MES machine telemetry", "Gauge calibration registry", "Barcode/ZPL printer driver", "GMP/ISO digital signature"],
        "saturation_boundary": "EXACTLY AT maxItems=16 / maxGraphSteps=16 step cap. Adding a 17th manufacturing check fails generation.",
    })

    # B09: Procurement — Basic / Extreme (17 ops — FIRST UNSUPPORTED LENGTH BOUNDARY!)
    b09_names = [
        ("receive-requisition", {"req_ref": "workflow.inputs.req_ref"}, {"req_key": "string"}),
        ("verify-cost-center", {"req_key": "steps.receive-requisition.outputs.req_key"}, {"cc_code": "string"}),
        ("check-budget-code", {"cc_code": "steps.verify-cost-center.outputs.cc_code"}, {"budget_key": "string"}),
        ("normalize-vendor-id", {"vendor_id": "workflow.inputs.vendor_id"}, {"vendor_key": "string"}),
        ("check-vendor-status", {"vendor_key": "steps.normalize-vendor-id.outputs.vendor_key"}, {"vendor_state": "string"}),
        ("fetch-tax-profile", {"vendor_key": "steps.normalize-vendor-id.outputs.vendor_key"}, {"tax_id": "string"}),
        ("validate-item-catalog", {"req_key": "steps.receive-requisition.outputs.req_key"}, {"item_spec": "string"}),
        ("verify-unit-price", {"item_spec": "steps.validate-item-catalog.outputs.item_spec"}, {"price_ref": "string"}),
        ("compute-line-subtotal", {"price_ref": "steps.verify-unit-price.outputs.price_ref"}, {"subtotal": "string"}),
        ("compute-freight-estimate", {"vendor_key": "steps.normalize-vendor-id.outputs.vendor_key"}, {"freight": "string"}),
        ("compute-tax-amount", {"subtotal": "steps.compute-line-subtotal.outputs.subtotal", "tax_id": "steps.fetch-tax-profile.outputs.tax_id"}, {"tax_amt": "string"}),
        ("compute-grand-total", {"subtotal": "steps.compute-line-subtotal.outputs.subtotal", "freight": "steps.compute-freight-estimate.outputs.freight", "tax_amt": "steps.compute-tax-amount.outputs.tax_amt"}, {"total": "string"}),
        ("attach-payment-terms", {"vendor_state": "steps.check-vendor-status.outputs.vendor_state"}, {"terms": "string"}),
        ("attach-delivery-schedule", {"req_key": "steps.receive-requisition.outputs.req_key"}, {"schedule": "string"}),
        ("format-po-header", {"budget_key": "steps.check-budget-code.outputs.budget_key", "vendor_key": "steps.normalize-vendor-id.outputs.vendor_key"}, {"po_header": "string"}),
        ("format-po-body", {"po_header": "steps.format-po-header.outputs.po_header", "total": "steps.compute-grand-total.outputs.total", "terms": "steps.attach-payment-terms.outputs.terms", "schedule": "steps.attach-delivery-schedule.outputs.schedule"}, {"po_body": "string"}),
        ("finalize-po-packet", {"po_body": "steps.format-po-body.outputs.po_body"}, {"po_id": "string"}),
    ]
    b09_spec = make_linear_spec("po-document-assembly", "Purchase order document assembly", ["req_ref", "vendor_id"], [(n, "pure", im, om) for n, im, om in b09_names])

    # Decomposed supported alternative: Part 1 (9 ops) + Part 2 (8 ops) — TWO independent workflows!
    b09_p1 = make_linear_spec("po-assembly-part-one", "PO assembly part 1 (intake and pricing)", ["req_ref", "vendor_id"], [(n, "pure", im, om) for n, im, om in b09_names[:9]])
    b09_p2 = make_linear_spec(
        "po-assembly-part-two",
        "PO assembly part 2 (totals and final packet)",
        ["req_key", "vendor_key", "vendor_state", "budget_key", "tax_id", "subtotal"],
        [
            ("compute-freight-estimate", "pure", {"vendor_key": "workflow.inputs.vendor_key"}, {"freight": "string"}),
            ("compute-tax-amount", "pure", {"subtotal": "workflow.inputs.subtotal", "tax_id": "workflow.inputs.tax_id"}, {"tax_amt": "string"}),
            ("compute-grand-total", "pure", {"subtotal": "workflow.inputs.subtotal", "freight": "steps.compute-freight-estimate.outputs.freight", "tax_amt": "steps.compute-tax-amount.outputs.tax_amt"}, {"total": "string"}),
            ("attach-payment-terms", "pure", {"vendor_state": "workflow.inputs.vendor_state"}, {"terms": "string"}),
            ("attach-delivery-schedule", "pure", {"req_key": "workflow.inputs.req_key"}, {"schedule": "string"}),
            ("format-po-header", "pure", {"budget_key": "workflow.inputs.budget_key", "vendor_key": "workflow.inputs.vendor_key"}, {"po_header": "string"}),
            ("format-po-body", "pure", {"po_header": "steps.format-po-header.outputs.po_header", "total": "steps.compute-grand-total.outputs.total", "terms": "steps.attach-payment-terms.outputs.terms", "schedule": "steps.attach-delivery-schedule.outputs.schedule"}, {"po_body": "string"}),
            ("finalize-po-packet", "pure", {"po_body": "steps.format-po-body.outputs.po_body"}, {"po_id": "string"}),
        ],
    )
    designs.append({
        "campaign_id": "B09",
        "name": "Purchase order document assembly",
        "domain": "Procurement",
        "complexity": "Basic",
        "length_category": "Extreme",
        "bundle": "stage2-b09-po-assembly-17",
        "expected_unsupported": True,
        "spec": b09_spec,
        "suite": None,
        "requirements_count": 17,
        "architecture_decisions": 2,
        "control_flow_decisions": 0,
        "failure_scenarios": 1,
        "supported_features": ["Individually representable as 2 separate workflows (9+8 ops)"],
        "unsupported_requirements": ["17 steps in a single generated workflow (maxItems=16 in workflowgen/spec.go, maxGraphSteps=16 in internal/authoring/compose.go)"],
        "differentiator": "Exact first unsupported length value (17 sequential ops, Basic complexity). Proves the 16-step ceiling hits even trivial linear chains.",
        "requirements": [f"R{i+1}: Execute {n.replace('-', ' ')} during PO assembly." for i, (n, _, _) in enumerate(b09_names)],
        "mapping_notes": "Primary 17-step spec intentionally NOT shrunk. Two independent packages (9+8 ops) generated separately to measure decomposition overhead.",
        "remaining_implementation": ["Application-owned orchestrator chaining part-1 outputs into part-2 inputs (no native sub-workflow composition)", "ERP vendor/tax APIs", "Decimal pricing math", "PO PDF rendering"],
        "saturation_boundary": "HARD STOP at 17 steps in both workflowgen/spec.go and internal/authoring/compose.go. Planning cannot bypass 16-step cap in one package.",
        "alternatives": [
            {"id": "p1", "label": "Decomposed Part 1 (9 ops)", "kind": "decomposed_subworkflow", "bundle": "stage2-b09-alt-p1", "spec": b09_p1, "suite": make_linear_suite(b09_p1, {"req_ref": "REQ-1", "vendor_id": "V-9"}), "semantic_gap": "Requires app-owned handoff of 6 intermediate outputs to Part 2."},
            {"id": "p2", "label": "Decomposed Part 2 (8 ops)", "kind": "decomposed_subworkflow", "bundle": "stage2-b09-alt-p2", "spec": b09_p2, "suite": make_linear_suite(b09_p2, {"req_key": "RK", "vendor_key": "VK", "vendor_state": "active", "budget_key": "BK", "tax_id": "T1", "subtotal": "100"}), "semantic_gap": "Not a single coordinated durable execution; cross-workflow failure does not roll back Part 1."},
        ],
    })

    # B10: Healthcare administration — Basic / Extreme (24 ops)
    b10_labels = [
        "register-patient", "verify-photo-id", "capture-demographics", "normalize-address",
        "record-emergency-contact", "check-insurance-card", "verify-member-number", "fetch-payer-code",
        "confirm-copay-tier", "capture-referral-ref", "record-primary-physician", "assign-mrn-tag",
        "screen-allergy-list", "record-medication-list", "capture-chief-complaint", "assign-triage-band",
        "check-consent-privacy", "check-consent-treatment", "check-consent-billing", "assign-clinic-room",
        "generate-wristband-tag", "attach-visit-summary", "format-intake-packet", "archive-intake-record",
    ]
    b10_tuples = []
    for i, lbl in enumerate(b10_labels):
        if i == 0:
            im = {"patient_ref": "workflow.inputs.patient_ref"}
        else:
            im = {"prev": f"steps.{b10_labels[i-1]}.outputs.out_{i-1}"}
        b10_tuples.append((lbl, "pure", im, {f"out_{i}": "string"}))
    b10_spec = make_linear_spec("clinic-intake-checklist", "Outpatient clinic intake checklist", ["patient_ref"], b10_tuples)

    b10_p1_tuples = b10_tuples[:12]
    b10_p2_tuples = []
    for i, lbl in enumerate(b10_labels[12:]):
        im = {"handoff": "workflow.inputs.handoff"} if i == 0 else {"prev": f"steps.{b10_labels[12+i-1]}.outputs.out_{i-1}"}
        b10_p2_tuples.append((lbl, "pure", im, {f"out_{i}": "string"}))
    b10_p1 = make_linear_spec("clinic-intake-part-one", "Clinic intake part 1 (registration)", ["patient_ref"], b10_p1_tuples)
    b10_p2 = make_linear_spec("clinic-intake-part-two", "Clinic intake part 2 (clinical packet)", ["handoff"], b10_p2_tuples)
    designs.append({
        "campaign_id": "B10",
        "name": "Outpatient clinic intake checklist",
        "domain": "Healthcare administration",
        "complexity": "Basic",
        "length_category": "Extreme",
        "bundle": "stage2-b10-clinic-intake-24",
        "expected_unsupported": True,
        "spec": b10_spec,
        "suite": None,
        "requirements_count": 24,
        "architecture_decisions": 2,
        "control_flow_decisions": 0,
        "failure_scenarios": 1,
        "supported_features": ["Decomposable into 2 independent 12-step packages"],
        "unsupported_requirements": ["24 steps in a single generated workflow (exceeds maxItems=16 / maxGraphSteps=16 by 8 steps)"],
        "differentiator": "Representative 24-operation extreme-length sequential Basic workflow across clinical administration.",
        "requirements": [f"R{i+1}: Complete {lbl.replace('-', ' ')} for outpatient intake." for i, lbl in enumerate(b10_labels)],
        "mapping_notes": "Primary 24-step spec rejected as expected. Decomposed into 12+12 independent packages (not one coordinated execution).",
        "remaining_implementation": ["Cross-workflow coordination", "HL7/FHIR EHR adapter", "HIPAA audit & encryption", "PHI access control", "Wristband printer driver"],
        "saturation_boundary": "Single-workflow cap is 16; 24-step linear checklist requires manual split into >=2 packages plus application-owned chaining.",
        "alternatives": [
            {"id": "p1", "label": "Decomposed Part 1 (12 ops)", "kind": "decomposed_subworkflow", "bundle": "stage2-b10-alt-p1", "spec": b10_p1, "suite": make_linear_suite(b10_p1, {"patient_ref": "PT-9001"}), "semantic_gap": "Stops at MRN assignment; app must launch Part 2."},
            {"id": "p2", "label": "Decomposed Part 2 (12 ops)", "kind": "decomposed_subworkflow", "bundle": "stage2-b10-alt-p2", "spec": b10_p2, "suite": make_linear_suite(b10_p2, {"handoff": "MRN-9001"}), "semantic_gap": "Separate SQLite history/instance ID; no atomic intake transaction."},
        ],
    })

    return designs
