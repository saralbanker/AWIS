#!/usr/bin/env bash
# Local, offline replay. Each lane retains its own scope and raw output.
set -euo pipefail
umask 077
repo=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
cd "$repo"
if [[ $(uname -s) != Linux || $(id -u) == 0 ]]; then
    echo 'Managed qualification requires Linux and a non-root user.' >&2
    exit 2
fi
if [[ -n $(git status --porcelain) ]]; then
    echo 'Run this gate from a clean checkout so the revision identifies the tested source.' >&2
    exit 2
fi
revision=$(git rev-parse HEAD)
parent=$(cd -- "${1:-${TMPDIR:-/tmp}}" && pwd)
proof=$(mktemp -d "$parent/awis-workflows.XXXXXXXX")
echo "Evidence in $proof"
export TMPDIR="$proof" PYTHONDONTWRITEBYTECODE=1
export GOFLAGS= GOWORK=off GOTOOLCHAIN=local GOPROXY=off GONOPROXY=none
unset PYTHONOPTIMIZE OPENAI_API_KEY ANTHROPIC_API_KEY
printf '%s\n' "$revision" > "$proof/revision.txt"
go version > "$proof/go.txt"
gen="$proof/awis-gen"
run() {
    local lane=$1 status=0 started=$SECONDS
    shift
    printf '%q ' "$@" > "$proof/$lane.command"
    printf '\n' >> "$proof/$lane.command"
    "$@" > "$proof/$lane.stdout" 2> "$proof/$lane.stderr" || status=$?
    printf '%s\t%s\t%s\n' "$lane" "$status" "$((SECONDS-started))" | tee -a "$proof/status.tsv"
    if (( status != 0 )); then
        echo "Check $proof/$lane.stderr and $proof/$lane.stdout" >&2
        exit "$status"
    fi
}

run build-generator go build -mod=readonly -o "$gen" ./cmd/awis-gen
run build-cli go build -mod=readonly -o "$proof/awis" ./cmd/awis
run packages go test -mod=readonly -count=1 -race -json ./cmd/awis-gen ./internal/workflowgen \
    ./internal/authoring/... ./internal/authormcp ./workflowhost ./internal/managedhost \
    ./examples/parcel/... ./examples/reservation/...
run stdio python3 examples/authoring/mcp_development.py "$proof/awis"
run reservation "$gen" qualify -spec examples/reservation/requirements.json \
    -out examples/reservation/generated -app examples/reservation -test TestWorkshopReservation
run parcel bash examples/parcel/qualify.sh "$proof"

# The editorial example intentionally has no prebuilt generated package.
src="$repo/examples/editorial"
mkdir "$proof/editorial"
(
    cd "$proof/editorial"
    cp "$src/story.json" .
    run editorial-inspect "$gen" inspect -spec story.json -step review
    run editorial-generate "$gen" generate -spec story.json -out generated
    run editorial-init go mod init example.test/editorial
    run editorial-module go mod edit -require=github.com/awis/awis@v0.0.0 -replace="github.com/awis/awis=$repo"
    cp "$repo/go.sum" "$src"/testdata/*.go .
    run editorial-tidy go mod tidy
    run editorial-race go test -race -mod=readonly -count=1 -json ./...
    run editorial-accept "$gen" qualify -spec story.json -out generated -app . -test TestEditorialAcceptance
    evidence=$(python3 -c 'import json, sys; print(json.load(sys.stdin)["evidence_directory"])' < "$proof/editorial-accept.stdout")
    run editorial-routes python3 "$src/check_routes.py" "$evidence/application.jsonl"
    run editorial-independent "$gen" qualify -spec story.json -out generated -app . -test TestEditorialHeldOut
)
# Preserve the historical script. Point its machine-specific GEN variable
# at this run's binary in the private scratch copy.
export AWIS_GEN="$gen"
sed 's/^GEN=.*/GEN="$AWIS_GEN"/' testdata/workflow-engineering/verification/awis-gen-negative-controls.sh > "$proof/controls.sh"
run controls bash "$proof/controls.sh"
run generation bash examples/generation/qualify-linux.sh "$proof"
run authoring bash examples/authoring/qualify.sh "$proof"
run managed python3 testdata/workflow-engineering/awis-corrected-experiment/run-managed.py \
    --modules "$(go env GOMODCACHE)" --cache "$(go env GOCACHE)" --output "$proof/managed"
if [[ $revision != "$(git rev-parse HEAD)" || -n $(git status --porcelain) ]]; then
    echo 'Checkout changed during qualification. Review the changes and rerun.' >&2
    exit 1
fi
echo "Finished $revision. Inspect status.tsv (lane, exit status, seconds) and the individual test logs, including skips."
