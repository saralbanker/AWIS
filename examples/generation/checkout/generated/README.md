# Simulated checkout

Experimental AWIS Go package for commerce-demo/checkout at 1.0.0.
The qualification.json manifest and the files it lists are generated. Generate into a fresh
directory, review the differences and update the generated files explicitly.
Keep the application adapter and its tests in separate files.

Implement Adapter in Go and supply it to Open for a controlled in-memory
session. Call Submit with a request key and Inputs, Tick from one worker, and
inspect Instance or Events. Use Compile for direct integration with the
existing AWIS Go host. Run go test in a module that resolves github.com/awis/awis
to the compatible AWIS checkout.

| Operation | Declared effect |
| --- | --- |
| validate | pure |
| price | pure |
| reserve | simulated |
| pay | simulated |
| persist | simulated |
| receipt | simulated |

The effect column describes the required implementation. Native Go adapters
are trusted and supplied by the application. Each step gets one attempt.
This package supplies no adapter business rules, durable duplicate-request
ledger, retry policy, or automatic compensation. Review partial effects and
define reconciliation before connecting any live adapter.
