# Experimental invoice arithmetic

This policy applies to the two fresh invoice comparators, in versions 1.0.0 and 2.0.0. It follows the frozen invoice inputs, outputs, workflow stages, approval thresholds and failure rules.

- Store and transmit money as cents in the range 0 through 9,223,372,036,854,775,807. Keep the frozen rule that line quantity and unit price must each be at least one. A valid discount can reduce a payable amount to zero.
- Keep the existing checks on each quantity × unit price and the subtotal sum. The raw subtotal must fit even if the discount would make the final amount fit. The workflow publishes the subtotal as a required result.
- Compute a rounded ratio by scaling the quotient and remainder separately. For cents `c = q*d + r`, compute `q*n + (r*n + d/2)/d` with integer division. The fixed discount and tax rates satisfy `0 <= n <= d <= 10000`. The quotient and final rounded amount are at most `c`, and the remainder calculation is bounded by 99,995,000. The same calculation gives the 10% increment for EUR conversion. Adding that rounded increment to the original integer total gives the same half-up result as rounding 110%.
- Check the addition of tax to the discounted subtotal in validation. Check the addition of the EUR conversion increment in policy evaluation. Either error ends the workflow before reservation, posting, audit or review. Negative amounts at monetary handoffs also return errors.
- Compare the exact USD result with the inclusive approval threshold. Above it, write one review item with the exact amount. Budgets, reservations, journals and audit entries stay unchanged.

| Case | Subtotal | Tax | Currency total | USD-equivalent | Outcome |
| --- | ---: | ---: | ---: | ---: | --- |
| Normal USD, v1 and zero-discount v2 | 10000 | 800 | 10800 | 10800 | Post and leave 89200 in CC-ENG |
| Large EUR, v1 and zero-discount v2 | 100000000000000000 | 20000000000000000 | 120000000000000000 | 132000000000000000 | Manual review |
| EUR at the USD representation limit | 6987403058223315005 | 1397480611644663001 | 8384883669867978006 | 9223372036854775807 | Manual review |
| One cent above the USD representation limit after EUR conversion | 6987403058223315006 | 1397480611644663001 | 8384883669867978007 | 9223372036854775808 | Fail policy evaluation |
| EUR v2 with maximum subtotal and 50% discount | 9223372036854775807 | 922337203685477581 | 5534023222112865484 | 6087425544324152032 | Manual review |

The experimental policy chooses validation for product, subtotal and total overflow, and policy evaluation for FX overflow. The frozen safety cases require the same exact amounts and state assertions. The historical harness uses those assertions to detect defects. The corrected runner requires all of them to succeed. Supplemental tests cover negative inputs, exact limits, overflow by one cent, a large intermediate discount, a zero payable, and simulated budget, posting and audit failures. The separate oracle multiplies with arbitrary-precision integers before division.

The changes are in [handwritten domain code](comparators/w2-handwritten/invoice/domain.go#L282), [handwritten v1](comparators/w2-handwritten/invoice/workflow_v1.go), [handwritten v2](comparators/w2-handwritten/invoice/workflow_v2.go), [generated v1 application adapter](comparators/w2-generated/invoice/adapter_v1.go#L25) and [generated v2 application adapter](comparators/w2-generated/invoice/adapter_v2.go). The generated source trees and descriptors retain their original bytes.

Evidence covers fresh applications with simulated stores and controlled inputs, plus the named pre-mutation recovery cut. Existing historical databases and effects receive no migration or remediation in this experiment.
