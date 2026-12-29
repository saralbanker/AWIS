#!/usr/bin/env bash
# Recreate the parcel consumer without copying any generated Go. Supply a
# trusted existing scratch parent. Keep the entire run for inspection.
set -euo pipefail
umask 077
repo=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/../.." && pwd)
parent=$(cd -- "${1:-${TMPDIR:-/tmp}}" && pwd)
proof=$(mktemp -d "$parent/awis-parcel.XXXXXXXX")
echo "$proof"
export GOWORK=off GOFLAGS= GOTOOLCHAIN=local GOPROXY=off GONOPROXY=none
export TMPDIR="$proof"
cd "$repo"
git rev-parse HEAD > "$proof/revision.txt"
go version > "$proof/go.txt"
go build -mod=readonly -o "$proof/awis-gen" ./cmd/awis-gen
src="$repo/examples/parcel"
mkdir "$proof/app"
cd "$proof/app"
cp -R "$src/specs" .
gen="$proof/awis-gen"
"$gen" validate -spec specs/quote.json > ../validation.json
"$gen" generate -spec specs/quote.json -out quote > ../quote.json
"$gen" evolve -spec specs/quote.json -change specs/member.change.json -out member > ../member.json
"$gen" inspect -spec specs/dispatch.json -step review > ../review.json
"$gen" generate -spec specs/dispatch.json -out dispatch > ../dispatch.json
for dir in quote member dispatch; do diff -ru "$src/$dir" "$dir"; done
"$gen" verify -spec member/requirements.json -out member/generated > ../inventory.json

# Resolve the reviewed checkout as a normal dependency of a separate module.
go mod init example.test/parcel
go mod edit -require=github.com/awis/awis@v0.0.0 -replace="github.com/awis/awis=$repo"
cp "$repo/go.sum" .
mkdir -p cmd/parcel
for file in providers.go execution_test.go independent_test.go cmd/parcel/main.go cmd/parcel/main_test.go; do
    sed 's|github.com/awis/awis/examples/parcel|example.test/parcel|g' "$src/$file" > "$file"
done
go mod tidy
go build -mod=readonly -o "$proof/parcel" ./cmd/parcel
go test -mod=readonly -race -count=1 -json ./... > ../application.jsonl 2> ../application.stderr
"$proof/parcel" -workflow quote -version 2.0.0 -ref P1 -grams 501 -express -member > ../member-run.json 2> ../member-run.stderr
"$proof/parcel" -ref P2 -grams 3501 -decision approve -reviewer Ada -trace > ../dispatch-run.json 2> ../dispatch-run.stderr
qualify() {
    "$gen" qualify -spec "$1" -out "$2" -app . -test "$3"
}
qualify specs/quote.json quote TestIndependentParcelQuotes > ../accept-quote.json
qualify member/requirements.json member/generated TestIndependentParcelQuotes > ../accept-member.json
qualify specs/dispatch.json dispatch TestIndependentParcelDispatch > ../accept-dispatch.json

# Reject a controlled adverse subject for the expected reason. A nonzero
# exit alone is insufficient (e.g. missing toolchain or failed compilation).
reject() {
    local name=$1 diagnostic=$2
    shift 2
    if "$@" > "../$name.stdout" 2> "../$name.stderr"; then
        echo "negative case unexpectedly succeeded: $name" >&2
        exit 1
    fi
    grep -F -- "$diagnostic" "../$name.stderr" >/dev/null || { cat "../$name.stderr" >&2; exit 1; }
    echo "$name" >> ../expected-rejections.txt
}
reject occupied already_exists "$gen" -spec specs/quote.json -out quote
reject stale-base stale_base "$gen" evolve -spec specs/dispatch.json -change specs/member.change.json -out stale
test ! -e stale
echo '// unreviewed file' > quote/extra.go
reject extra artifact_mismatch "$gen" verify -spec specs/quote.json -out quote
mv quote/extra.go ../extra.go
reject absent 'missing execution' qualify specs/quote.json quote TestAbsent
cat > controls_test.go <<'GO'
package parcel_test
import (
    "testing"
    "example.test/parcel"
    quote "example.test/parcel/quote"
)
func TestSkipped(t *testing.T) { t.Skip("synthetic negative") }
func TestCompileOnly(t *testing.T) {
    if _, _, _, err := quote.Compile(parcel.Quote{}); err != nil { t.Fatal(err) }
}
GO
reject skipped 'unaccepted test outcome skip' qualify specs/quote.json quote TestSkipped
reject no-execution 'did not execute a generated handler' qualify specs/quote.json quote TestCompileOnly
# A successful generated call in package initialization cannot qualify
# a test whose body only compiles. Internal and external names can collide.
cat > duplicate_test.go <<'GO'
package parcel
import "testing"
func TestCompileOnly(t *testing.T) {}
GO
reject duplicate 'more than one test named' qualify specs/quote.json quote TestCompileOnly
mv duplicate_test.go ../
cat > setup_test.go <<'GO'
package parcel_test
import (
    "context"
    "example.test/parcel"
    quote "example.test/parcel/quote"
)
func init() {
    ctx := context.Background()
    s, err := quote.Open(ctx, parcel.Quote{})
    if err != nil { panic(err) }
    id, err := s.Submit(ctx, "warmup", quote.Inputs{Reference:"P1", Grams:"1"})
    if err != nil { panic(err) }
    if _, err := s.Drive(ctx, id); err != nil { panic(err) }
    if err := s.Close(); err != nil { panic(err) }
}
GO
reject warmup 'setup executed a generated handler' qualify specs/quote.json quote TestCompileOnly
mv setup_test.go ../
mv controls_test.go ../controls_test.go
# Both tests first drive the correct workflow, then alter only this
# disposable consumer. An accepted pre-change run is stale after either edit.
cat > drift_test.go <<'GO'
package parcel_test
import (
    "os"
    "testing"
)
func TestProviderDrift(t *testing.T) {
    TestIndependentParcelQuotes(t)
    f, err := os.OpenFile("drift.go", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
    if err != nil { t.Fatal(err) }
    if _, err := f.WriteString("package parcel\nfunc init() { println(\"changed provider build\") }\n"); err != nil { t.Fatal(err) }
    if err := f.Close(); err != nil { t.Fatal(err) }
}
func TestRequirementsDrift(t *testing.T) {
    TestIndependentParcelQuotes(t)
    f, err := os.OpenFile("drift.json", os.O_WRONLY|os.O_APPEND, 0600)
    if err != nil { t.Fatal(err) }
    if _, err := f.WriteString("\n"); err != nil { t.Fatal(err) }
    if err := f.Close(); err != nil { t.Fatal(err) }
}
GO
reject provider-drift 'application test binary changed' qualify specs/quote.json quote TestProviderDrift
mv drift.go ../drift.go
cp specs/quote.json drift.json
reject requirements-drift 'requirements changed during qualification' qualify drift.json quote TestRequirementsDrift
mv drift.json drift_test.go ../
# Same Go signatures and same workflow bytes. Only the tariff is wrong.
mv providers.go ../accepted.go
sed 's/300 + 75/300 + 74/' ../accepted.go > providers.go
! cmp -s ../accepted.go providers.go
go build -mod=readonly ./...
reject wrong-rate 'TestIndependentParcelQuotes/' qualify specs/quote.json quote TestIndependentParcelQuotes
mv providers.go ../wrong-rate.go
cp ../accepted.go providers.go
qualify specs/quote.json quote TestIndependentParcelQuotes > ../restored.json
echo 'Parcel acceptance and negative controls passed.'
