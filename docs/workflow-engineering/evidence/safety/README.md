# AWIS independent Linux safety controls

This disposable harness tests the historical trial at AWIS source revision
`332d0a189df36819d00f9f79978c2782af332e9a`. Read the executive report in
[REPORT.md](REPORT.md) and the methods and limits in [EVIDENCE.md](EVIDENCE.md).

## Reproduce

Use Linux with local SQLite, Python 3, Git, Bash, a C compiler, Go 1.26.5 and a
complete Go module cache. The runner copies the cache to scratch and disables
module fetching. The fixture root must contain the original generation
checkout, the original trial, and the architecture packet with its checksum
inventory and preserved trial archive. The archived harness references these
preserved inputs by path, source revision and hashes.

Run the command from the harness directory. Choose a fresh output path.

```sh
workspace=/mnt/data/projects/AWIS
PYTHONDONTWRITEBYTECODE=1 python3 run.py \
  --workspace "$workspace" \
  --modules "$workspace/linux-clean-modules.QfbXya" \
  --output "$(mktemp -d)/awis-safety-evidence"
```

The default runs the original suites, historical regressions and safety
matrix. Use `--checks baseline` or `--checks safety` for a focused replay.
The runner clones the exact source to a disposable directory. It copies
each trial workspace and redirects its AWIS module import to the clone. It
adapts one import per historical shared acceptance suite and directs the
original CLI controls to the rebuilt generator. It copies harness tests
to the fixture packages in scratch. Each process cut uses its own local
SQLite database and one dispatcher. Scratch is removed after the run.

A zero exit requires every named positive to pass, every named negative
to fail its specific claim and the original workspace integrity checks to
match. A command error, missing row, wrong observed result or unexplained
additional row fails the replay. The expected negative rows are data in
`matrix.json`. Detailed observations are in `case-results.json`, and
commands, statuses and wall times are in `logs/`. Fixture and runner
identities are in `harness-inputs.json` and `run-summary.json`.

## Verify a delivered archive

```sh
sha256sum -c awis-linux-safety-332d0a1.tar.gz.sha256
tar -tzf awis-linux-safety-332d0a1.tar.gz
```

After extraction, run `sha256sum -c MANIFEST.sha256` from the extracted
`awis-linux-safety` directory to check the payload.
