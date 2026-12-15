# Pilot workflow requirements

Implement each workflow at version 1.0.0. Its ID is the directory name. Use
the named operations from the domain catalog at version 1.0.0. The case files
define exact inputs, started step IDs in order, and final outputs or error
code. Match the wiring below for all inputs. Use the supplied operation
bodies and no external effects. A blank raw note fails in normalization
with no downstream calls.

Implement and accept workflows in this order.

1. **Notes / clean-note.** Normalize raw workflow input `text` as
   `normalize`. Return the resulting text.
2. **Notes / assigned-task.** Normalize raw workflow input `text`, then
   use the normalized text in `draft`. In `assign`, use that task and the
   workflow input `owner`. Return the assignment.
3. **Invoice / disposition-record.** Inspect workflow input `reference`
   as `inspect`. A true eligibility goes to `review` and then
   `archive-review`. A false eligibility goes to `hold` and then
   `archive-hold`. Use the inspected reference in the decision and archive
   operations. Each archive step uses the decision on its own path.
4. **Notes / supplied-task.** Draft directly from normalized workflow
   input `normalized`. Use step ID `draft`.
5. **Invoice / invoice-screen.** Inspect workflow input `reference` and
   return the inspected reference and eligibility. Use step ID `inspect`.
6. **Invoice / invoice-disposition.** Inspect the input reference. Route on
   eligibility to `review` or `hold`. Use the inspected reference and return
   the decision.
7. **Notes / note-summary.** Normalize raw workflow input `text`, then
   summarize the normalized text as `summarize`.
8. **Invoice / review-record.** Inspect the input reference, always review,
   and archive as `archive`. Use the inspected reference for both operations.
9. **Invoice / hold-record.** Inspect the input reference, always hold,
   and archive as `archive`. Use the inspected reference for both operations.
10. **Notes / supplied-assignment.** Assign the workflow input `proposal`
    to the workflow input `owner`. Use step ID `assign`.

Raw note text, normalized note text, and task proposals have distinct meanings.
An owner is a synthetic label. An invoice decision states the disposition
and reference. The archive result is a fixture string.
