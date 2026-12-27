#!/usr/bin/env bash
set -euo pipefail

if [ "$#" -ne 3 ]; then
    echo "usage: $0 <archive-root> <complete-go-module-cache> <new-output-directory>" >&2
    exit 2
fi
fixtures=$(cd "$(dirname "$0")" && pwd)
repo=$(git -C "$fixtures" rev-parse --show-toplevel)
archives=$(realpath "$1")
modules=$(realpath "$2")
mkdir -- "$3"
output=$(realpath "$3")
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
(
    cd "$archives"
    sha256sum -c <<'SUMS'
a7221ab6fcda0bf82fc0ff631f91e4f2adfa0594c130577857049d18034226a5  awis-unified-architecture/trial-preservation.tar.gz
76d54f010385d43b59a400a12c285f1de218283ec6ddbb71f26cddbf97b470cb  awis-linux-safety-332d0a1.tar.gz
9ce3434cfe1ceac9be1d6ce87e1745a7a5afcf691f79a3716825e352b07cde32  awis-unified-architecture/corrected-experimental-evidence.tar.gz
SUMS
)
git clone --quiet --no-local --no-checkout "$repo" "$scratch/AWIS-generation"
git -C "$scratch/AWIS-generation" checkout --quiet -B multi-file-workflow-generation-foundation 332d0a189df36819d00f9f79978c2782af332e9a
mkdir -p "$scratch"/{AWIS-productivity-trial,awis-unified-architecture}
cp "$fixtures/evidence-preservation.sha256" "$scratch/awis-unified-architecture/"
cp "$archives/awis-unified-architecture/trial-preservation.tar.gz" "$scratch/awis-unified-architecture/"
tar -xzpf "$archives/awis-unified-architecture/trial-preservation.tar.gz" -C "$scratch/AWIS-productivity-trial"
tar -xzf "$archives/awis-linux-safety-332d0a1.tar.gz" -C "$scratch"
(
    cd "$scratch/awis-linux-safety"
    sha256sum -c --quiet MANIFEST.sha256
)
cp -R "$repo/docs/workflow-engineering/awis-review" "$scratch/AWIS-generation/docs/"
cp "$archives/AWIS-generation/docs/awis-review/AWIS-founder-review.zip" "$scratch/AWIS-generation/docs/awis-review/"
tar -xzf "$archives/awis-unified-architecture/corrected-experimental-evidence.tar.gz" -C "$scratch" \
    awis-corrected-experiment/run.py awis-corrected-experiment/comparators awis-corrected-experiment/fixtures
export PYTHONDONTWRITEBYTECODE=1
python3 "$scratch/awis-linux-safety/run.py" --workspace "$scratch" --modules "$modules" --output "$output/historical"
python3 "$scratch/awis-corrected-experiment/run.py" --workspace "$scratch" --modules "$modules" --output "$output/corrected"
