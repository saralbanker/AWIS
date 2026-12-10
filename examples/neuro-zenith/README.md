# Neuro-Zenith notes to calendar

Run the Checkpoint 2 demo on Linux as a non-root user with Go, Node.js,
PostgreSQL with pgvector, and a clean Neuro-Zenith checkout at
`c04a2e47ca6d1f05c60580dd4d260be254e0d4ce` with server dependencies installed.
The checkout is the qualified local recovery source. Its PostgreSQL repositories
and nine migrations differ from Neuro-Zenith's older GitHub main.

```sh
go build -o /tmp/neuro-zenith-awis ./apps/neuro-zenith
unshare --map-current-user --user --net \
  examples/neuro-zenith/demo.sh /path/to/neuro-checkout /tmp/neuro-zenith-awis
```

When PostgreSQL 18 or later uses a separately installed pgvector, set
`AWIS_PGVECTOR_PREFIX` to the directory containing the `usr` subtree for
that installation. The demo creates a fresh socket-only cluster, applies
Neuro-Zenith's bootstrap prerequisites and migrations, seeds its test actors
and notes, and stops the cluster on exit.

The app passes a fixed version to the AWIS child. AWIS compiles its trusted
intent against a host-supplied catalog and asks the parent to prepare, persist,
and read the projection. The pipe carries operation names and acknowledgements.
Note content, identity, scope, SQL, and database configuration stay in
Neuro-Zenith's process. The demo accepts explicit structured note lines such as
`- [ ] Submit project review @due(2027-01-04)`, interpreted at midnight UTC.

The app rechecks active workspace and project access before using the note,
checks the prepared snapshot before writing, and self-assigns tasks so they
appear in the member-scoped calendar. Persistence locks the note and commits
the task rows and activity entry together. Identical actor, note, project,
title and due date reuse matching tasks while their derivation metadata is
present. Calendar dates come from the existing task projection.

The demo invokes the app's PostgreSQL repositories in process. The existing
HTTP route and background worker require a separate rollout decision, including
how to prevent duplicate writes across the legacy worker and AWIS, what to do
after task deletion, and how to deliver real-time notifications. The local
flow uses explicit replay with a fresh AWIS instance after a lost response.

`TestApplicationAuthoringMatchesManualV1` parses the compact manual V1 version
and checks that it equals the compiled intent. The demo separately times direct
application orchestration and AWIS orchestration with the same handlers and
replayed task rows.
