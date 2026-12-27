#!/usr/bin/env bash
set -euo pipefail

GEN="/home/virus/.gemini/antigravity-cli/brain/dccb3bb8-d489-435f-9ee7-47dce4c0845d/scratch/awis-gen"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

echo "=== Independent awis-gen negative controls ==="
echo "tmp=$TMP"

# 1. Absolute output path rejected
cat > "$TMP/ok.json" <<'EOF'
{
  "schema_version": 1,
  "id": "neg-ok",
  "version": "1.0.0",
  "name": "Neg Ok",
  "namespace": "neg",
  "inputs": ["x"],
  "steps": [
    {"id":"s1","effect":"pure","inputs":{"x":"workflow.inputs.x"},"outputs":{"y":"string"}}
  ]
}
EOF
if "$GEN" -workspace "$TMP" -spec ok.json -out "$TMP/abs_out" 2>"$TMP/e1.log"; then
  echo "FAIL: absolute -out should be rejected"; exit 1
else
  echo "PASS [abs-out]: $(cat "$TMP/e1.log")"
fi

# 2. Path traversal rejected
if "$GEN" -workspace "$TMP" -spec ok.json -out "../escape" 2>"$TMP/e2.log"; then
  echo "FAIL: traversal -out should be rejected"; exit 1
else
  echo "PASS [traversal-out]: $(cat "$TMP/e2.log")"
fi

# 3. Valid generation succeeds and repeat run is byte-identical
"$GEN" -workspace "$TMP" -spec ok.json -out "out1"
"$GEN" -workspace "$TMP" -spec ok.json -out "out2"
diff -ru "$TMP/out1" "$TMP/out2"
echo "PASS [determinism]: out1 == out2 byte-for-byte"

# 4. Occupied target rejected without overwriting existing file
echo "sentinel" > "$TMP/out1/sentinel.txt"
if "$GEN" -workspace "$TMP" -spec ok.json -out "out1" 2>"$TMP/e4.log"; then
  echo "FAIL: occupied -out should be rejected"; exit 1
else
  grep -q "^sentinel$" "$TMP/out1/sentinel.txt"
  echo "PASS [occupied-out]: $(cat "$TMP/e4.log")"
fi

# 5. Unknown retry field rejected
cat > "$TMP/retry.json" <<'EOF'
{
  "schema_version": 1,
  "id": "neg-retry",
  "version": "1.0.0",
  "name": "Neg Retry",
  "namespace": "neg",
  "inputs": ["x"],
  "steps": [
    {"id":"s1","effect":"pure","retry":3,"inputs":{"x":"workflow.inputs.x"},"outputs":{"y":"string"}}
  ]
}
EOF
if "$GEN" -workspace "$TMP" -spec retry.json -out "out_retry" 2>"$TMP/e5.log"; then
  echo "FAIL: unsupported retry field should be rejected"; exit 1
else
  test ! -e "$TMP/out_retry"
  echo "PASS [retry-rejected]: $(cat "$TMP/e5.log")"
fi

# 6. Incomplete boolean branch rejected
cat > "$TMP/half_route.json" <<'EOF'
{
  "schema_version": 1,
  "id": "neg-route",
  "version": "1.0.0",
  "name": "Neg Route",
  "namespace": "neg",
  "inputs": ["x"],
  "steps": [
    {"id":"s1","effect":"pure","inputs":{"x":"workflow.inputs.x"},"outputs":{"ok":"boolean"}},
    {"id":"s2","effect":"pure","inputs":{"x":"workflow.inputs.x"},"outputs":{"y":"string"}}
  ],
  "routes": [
    {"from":"s1","to":"s2","when":{"output":"ok","equals":true}}
  ]
}
EOF
if "$GEN" -workspace "$TMP" -spec half_route.json -out "out_route" 2>"$TMP/e6.log"; then
  echo "FAIL: incomplete route should be rejected"; exit 1
else
  test ! -e "$TMP/out_route"
  echo "PASS [incomplete-route]: $(cat "$TMP/e6.log")"
fi

# 7. Duplicate JSON key rejected
cat > "$TMP/dup.json" <<'EOF'
{"schema_version":1,"id":"a","id":"b","version":"1.0.0","name":"Dup","namespace":"neg","inputs":["x"],"steps":[{"id":"s1","effect":"pure","inputs":{"x":"workflow.inputs.x"},"outputs":{"y":"string"}}]}
EOF
if "$GEN" -workspace "$TMP" -spec dup.json -out "out_dup" 2>"$TMP/e7.log"; then
  echo "FAIL: duplicate key should be rejected"; exit 1
else
  test ! -e "$TMP/out_dup"
  echo "PASS [dup-key]: $(cat "$TMP/e7.log")"
fi

echo "=== All 7 independent awis-gen negative controls PASSED ==="
