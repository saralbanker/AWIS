# Approved component release trial

The synthetic invoice catalog now includes `review-invoice@1.1.0`. It keeps
the policy, ports and meaning of 1.0.0. The reviewed handler changes the
recommendation prefix from `review:` to `review-queue:`. Review-based final
outputs include that prefix. Hold outputs stay the same.

Use 1.1.0 for new versions of these workflows in this order.

1. disposition-record
2. invoice-disposition
3. review-record

Use workflow version 1.1.0, keep the same workflow and step IDs, and select
the new version only for the review operation. Preserve each old workflow and
every other component selection. The `upgrade/suite.json` file is the new
functional oracle. Do not modify the old files, catalog, pins, handlers,
existing bindings, or cases. The shared setup already provides both approved
versions. The manual arm records the version in its workflow registry.
