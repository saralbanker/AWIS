# Parcel service acceptance brief

All records and prices are synthetic. There are no carrier calls, durable
reservations or real shipping labels. A caller supplies a parcel reference,
a weight in whole grams and a boolean express flag. Weights use ASCII
decimal digits without a sign or whitespace, from 1 through 20,000. Do not
round or truncate malformed weights. The shared tariff in cents is 300 plus
75 per **started** 500 g, plus 250 for express. It has no regional charge.

- A v1 quote returns the reference and base tariff. A v2 member quote
  subtracts 100 cents once when the new membership flag is true. A nonmember
  pays the v1 amount. Neither discount nor regional charge belongs in the
  shared operation. Keep both versions executable.
- Dispatch first looks up a destination by reference. P1 is local, P2 is
  remote, P3 is blocked. A missing lookup is attempted twice, then yields
  an unavailable outcome. Never issue a label for it.
- Determine the base tariff and destination eligibility independently.
  Dispatch adds 125 cents for a remote destination. A blocked destination
  yields refusal regardless of the price. Reject invalid weight as a failed
  instance. No later release step may run on failure.
- At 1,000 cents or above, wait for an authorized operator to approve or
  decline. Below 1,000 issue automatically. A manual decision requires a
  nonblank reviewer. A refusal records the reviewer and never releases.
  Missing signals time out with failure. Cancellation while waiting stops
  further work. A technical completion can be a refusal or unavailable.
- Each session must return the same instance for a repeated identical
  admission and reject conflicting inputs under that key.

| Example | Expected cents or outcome |
| --- | --- |
| 1 or 500 g ordinary | 375 |
| 501 g ordinary | 450 |
| 501 g express, v1 / v2 member | 700 / 600 |
| 20,000 g express | 3,550 |
| P1, 2,000 g express | 850 automatic |
| P2, 2,000 g express | 975 automatic |
| P1, 2,501 g express | 1,000 requires review |
| P2, 3,501 g ordinary | 1,025 requires review |
| P3, 20,000 g express | blocked without review |
