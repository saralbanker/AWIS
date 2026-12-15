#!/usr/bin/env bash
set -euo pipefail

repo=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)
parent=$(cd -- "${1:-${TMPDIR:-/tmp}}" && pwd)
evidence=$(mktemp -d "$parent/awis-qualification.XXXXXX")
cd "$repo"
printf '%s\n' "$evidence"

go build -mod=readonly -o "$evidence/awis" ./cmd/awis

failed=0
record() {
    local artifact=$1 status=0
    shift
    "$@" > "$evidence/$artifact" 2> "$evidence/$artifact.stderr" || status=$?
    printf '%s\t%s\n' "$artifact" "$status" >> "$evidence/status.tsv"
    if (( status != 0 )); then
        printf 'Qualification failed in %s (exit %s)\n' "$artifact" "$status" >&2
        failed=1
    fi
}

record cli-workspace.txt bash examples/authoring/demo.sh "$evidence/awis" "$evidence"
record mcp.json python3 examples/authoring/mcp_demo.py "$evidence/awis"
record authoring.jsonl go test -mod=readonly -count=1 -json ./workflowhost ./internal/authoring/... ./internal/authormcp ./cmd/awis
record contract-composition.jsonl env AWIS_FOUNDATION_EVIDENCE="$evidence" go test -mod=readonly -count=1 -json ./examples/foundation
record engine.jsonl env LA_DEFERRED=0 go test -mod=readonly -count=1 -json ./internal/engine ./internal/storage \
    -run '^Test(LA|E1|DeliverSignal_|CrashDurability|Cancel|Compensation|Retry|Restart|ReadEventsRejectsRowAboveSchemaVersionCeiling|Rebuild(IsIdempotentAcrossNonEventedState|RefusesUnsupportedSchemaVersion)|ClaimStepReclaim_|Fixture[AB]_|Activatable_JoinGate_|Stall_|Hydrate_Retry|SignalScan_|SubmitExact|D17_)'
record execution-model.jsonl go test -mod=readonly -count=1 -json ./internal/engine -run '^TestExecutionModel'
record execution-crash.jsonl env LA_DEFERRED=1 go test -mod=readonly -count=1 -json ./internal/engine -run '^TestExecution(CrashCuts|StrandedStartRecovery)$'
record recovery-strict.jsonl env LA_DEFERRED=1 go test -mod=readonly -count=1 -json ./internal/engine -run '^TestLA_'
record recovery-acceptance.jsonl go test -mod=readonly -count=1 -json ./internal/engine \
    -run '^Test(Cancellation(WaitingRecovery|AfterWorkflowFailure|RecoveryReservation|ProcessExit|ExternalRequest)|FailureRouteSeededMatrix)'
exit "$failed"
