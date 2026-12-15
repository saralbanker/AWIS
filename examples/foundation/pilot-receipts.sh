#!/usr/bin/env bash
set -euo pipefail
export LC_ALL=C

repo=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)
parent=$(cd -- "${1:-${TMPDIR:-/tmp}}" && pwd)
work=$(mktemp -d "$parent/awis-pilot-receipts.XXXXXX")
printf '%s\n' "$work"
cd "$repo"

go build -mod=readonly -trimpath -buildvcs=false -o "$work/foundation" ./examples/foundation
pilot=examples/foundation/testdata/pilot
for suite in "$pilot"/*/*/suite.json "$pilot"/invoice/*/upgrade/suite.json; do
    dir=${suite%/suite.json}
    domain=${dir#"$pilot/"}
    domain=${domain%%/*}
    case "$dir" in
        */upgrade)
            id=${dir%/upgrade}
            name=${id##*/}-1.1.0
            catalog=catalog-updated.json
            ;;
        *)
            name=${dir##*/}-1.0.0
            catalog=catalog.json
            ;;
    esac
    root="$work/$name"
    mkdir "$root"
    cp "$dir/plan.json" "$suite" "$root/"
    cp "$pilot/$domain/$catalog" "$root/catalog.json"
    "$work/foundation" -workspace "$root" build catalog.json plan.json package > "$root/lock.json"
    "$work/foundation" -workspace "$root" qualify catalog.json plan.json package suite.json > "$root/receipt.json"
    "$work/foundation" -workspace "$root" verify catalog.json plan.json package suite.json receipt.json > "$root/verified.json"
    cmp "$root/receipt.json" "$root/verified.json"
    python3 -c 'import json, sys; print(json.dumps(json.load(sys.stdin), separators=(",", ":")))' < "$root/receipt.json"
done > "$work/receipts.jsonl"
