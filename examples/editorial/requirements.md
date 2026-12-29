# Editorial approval

Trim the slug, license and credit. A slug contains 1–24 ASCII lowercase
letters or digits, with single hyphens allowed between groups. Invalid
slugs fail the workflow before any rights decision.

Require a credit and either `staff` or `licensed`, case sensitive.
Other submissions produce `hold/<slug>`. Publish eligible unsponsored
stories directly. Eligible sponsored stories wait for a boolean decision.
A refusal produces `declined/<slug>`. Publication returns
`live/<slug> by <credit>`, preserving the credit's case and internal spaces.

The application exposes `Process(ctx, slug, license, credit, sponsored, approved)`.
The demonstration uses one ephemeral session per call, sends the decision
only after reaching the wait, and gives a reviewer 30 seconds. All effects
are synthetic. The caller would authenticate a real reviewer.

[story.json](story.json) captures the graph. The two successful routes share
one formatter. The [consumer](testdata/story.go) and tests live under
`testdata` so they can be built from scratch in a standalone module. Follow
the [Go quick start](../../docs/workflow-engineering/README.md) to run them.
