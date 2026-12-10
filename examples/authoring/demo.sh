#!/usr/bin/env bash
set -euo pipefail

if [[ $# -lt 1 || $# -gt 2 ]]; then
    echo "Usage: $0 <awis-binary> [existing-output-parent]" >&2
    exit 2
fi

awis=$1
parent=${2:-${TMPDIR:-/tmp}}
source_dir=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
workspace=$(mktemp -d "$parent/awis-authoring.XXXXXX")
cp -- "$source_dir"/*.intent.yaml "$source_dir"/*-cases.json "$source_dir/review-approve.json" "$workspace/"

"$awis" --json author discover > "$workspace/catalog.json"
"$awis" --json author inspect prepare-request@1.0.0 > "$workspace/prepare-component.json"

"$awis" --json author create --workspace "$workspace" --intent review.intent.yaml --out review --check > "$workspace/review-create.json"
"$awis" --json author test --workspace "$workspace" review --fixture review-cases.json > "$workspace/review-test.json"
"$awis" --json author execute --workspace "$workspace" review --profile fixture \
    --inputs review-approve.json --request-key review-demo-001 > "$workspace/review-execute.json"
"$awis" --json author create --workspace "$workspace" --intent review.intent.yaml --out review-repeat --check > "$workspace/review-repeat.json"
cmp "$workspace/review/workflow.yaml" "$workspace/review-repeat/workflow.yaml"
cmp "$workspace/review/awis.lock.json" "$workspace/review-repeat/awis.lock.json"

for variant in direct routed; do
    "$awis" --json author create --workspace "$workspace" --intent "$variant.intent.yaml" \
        --out "$variant" --check > "$workspace/$variant-create.json"
    "$awis" --json author test --workspace "$workspace" "$variant" \
        --fixture "$variant-cases.json" > "$workspace/$variant-test.json"
done

printf '%s\n' "$workspace"
