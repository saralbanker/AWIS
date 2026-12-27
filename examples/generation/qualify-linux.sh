#!/usr/bin/env bash
set -euo pipefail

if [[ $(uname -s) != Linux ]]; then
    echo "This qualification requires Linux." >&2
    exit 1
fi
repo=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)
parent=$(cd -- "${1:-${TMPDIR:-/tmp}}" && pwd)
evidence=$(mktemp -d "$parent/awis-linux-generation.XXXXXX")
printf 'Evidence directory: %s\n' "$evidence"
exec > >(tee "$evidence/run.log") 2>&1
cd "$repo"
git rev-parse HEAD
uname -sm
go version
go mod download all

# Preserve the checkout and use a separate module for all three applications.
# The module setup above is the only step that can download dependencies.
export GOPROXY=off GOSUMDB=off GOWORK=off GOTOOLCHAIN=local
unset ANTHROPIC_API_KEY OPENAI_API_KEY
go build -mod=readonly -o "$evidence/awis-gen" ./cmd/awis-gen
go test -mod=readonly -race -count=1 -v ./internal/workflowgen ./examples/generation/calibration
consumer="$evidence/consumer"
mkdir "$consumer"
cat > "$consumer/go.mod" <<MOD
module example.test/qualification

go 1.26

require github.com/awis/awis v0.0.0

replace github.com/awis/awis => "$repo"
MOD
cp go.sum "$consumer/go.sum"
cp examples/generation/specs/*.json "$consumer/"
cd "$consumer"

generate() {
    "$evidence/awis-gen" -spec "$1" -out "$2"
}

reject() {
    local diagnostic=$1
    shift
    if "$@" > "$evidence/rejected.txt" 2>&1; then
        printf 'Unexpected success: %s\n' "$*" >&2
        exit 1
    fi
    cat "$evidence/rejected.txt"
    grep -F -- "$diagnostic" "$evidence/rejected.txt"
}

for demo in checkout release calibration; do
    mkdir "$demo"
    generate "$demo.json" "$demo/generated"
    generate "$demo.json" "$demo-repeat"
    diff -r "$demo/generated" "$demo-repeat"
    diff -r "$repo/examples/generation/$demo/generated" "$demo/generated"
    for source in "$repo/examples/generation/$demo/"*.go; do
        sed 's|"github.com/awis/awis/examples/generation/|"example.test/qualification/|' \
            "$source" > "$demo/${source##*/}"
    done
done
go mod tidy
go build -mod=readonly ./checkout/generated ./release/generated ./calibration/generated
go test -mod=readonly -race -count=1 -v ./checkout ./release ./calibration

printf '{"schema_version": 2}\n' > invalid.json
reject 'schema_version 1' generate invalid.json invalid-output
test ! -e invalid-output
ln -s "$evidence" linked
reject 'normal relative workspace path' generate calibration.json linked/escape
reject 'normal relative workspace path' generate calibration.json ../escape
test ! -e "$evidence/escape"

# Compare application bytes before and after moving only generated files.
cp calibration/adapter.go "$evidence/adapter.before"
cp calibration/acceptance_test.go "$evidence/acceptance.before"
reject 'destination already exists' generate calibration-v2.json calibration/generated
diff -r calibration/generated calibration-repeat
generate calibration-v2.json calibration-next
mv calibration/generated "$evidence/calibration-v1"
mv calibration-next calibration/generated
cmp "$evidence/adapter.before" calibration/adapter.go
cmp "$evidence/acceptance.before" calibration/acceptance_test.go
go build -mod=readonly ./calibration/...
AWIS_CALIBRATION_REVISION=2 go test -mod=readonly -race -count=1 -v ./calibration/...

# Generator accepts the new contract, but the old application adapter must
# fail compilation at the input field it used. Build its package separately.
sed 's/"reference":"workflow.inputs.reference"/"target":"workflow.inputs.reference"/' \
    calibration-v2.json > incompatible.json
generate incompatible.json calibration-incompatible
mv calibration/generated "$evidence/calibration-v2"
mv calibration-incompatible calibration/generated
go build -mod=readonly ./calibration/generated
reject 'input.Reference undefined' go build -mod=readonly ./calibration
mv calibration/generated "$evidence/calibration-incompatible"
mv "$evidence/calibration-v2" calibration/generated
go build -mod=readonly ./calibration/...
printf 'Application files preserved and compatible revision restored.\n'
printf 'Linux generation lifecycle passed.\n'
