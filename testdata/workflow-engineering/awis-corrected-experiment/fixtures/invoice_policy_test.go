package invoice

import (
	"fmt"
	"os"
	"testing"
)

func TestExperimentalInvoicePolicy(t *testing.T) {
	arm := os.Getenv("AWIS_SAFETY_ARM")
	cases := []struct {
		name, currency, rawLines, bps, scenario, usd, rangeField string
		v2Only                                                   bool
	}{
		{name: "negative-unit", rawLines: `[{"sku":"A","qty":1,"unit_cents":-1}]`},
		{name: "negative-quantity", rawLines: `[{"sku":"A","qty":-1,"unit_cents":1}]`},
		{name: "input-over-int64", rawLines: `[{"sku":"A","qty":1,"unit_cents":9223372036854775808}]`},
		{name: "usd-at-int64-max", rawLines: `[{"sku":"A","qty":1,"unit_cents":8540159293384051673}]`, usd: "9223372036854775807"},
		{name: "usd-one-cent-over-int64", rawLines: `[{"sku":"A","qty":1,"unit_cents":8540159293384051674}]`, usd: "9223372036854775808", rangeField: "total_cents"},
		{name: "eur-at-int64-max", currency: "EUR", rawLines: `[{"sku":"A","qty":1,"unit_cents":6987403058223315005}]`, usd: "9223372036854775807"},
		{name: "eur-one-cent-over-int64", currency: "EUR", rawLines: `[{"sku":"A","qty":1,"unit_cents":6987403058223315006}]`, usd: "9223372036854775808", rangeField: "usd_equivalent_cents"},
		{name: "budget-insufficient", scenario: "budget_insufficient"},
		{name: "post-failure", scenario: "post_fail"},
		{name: "audit-failure", scenario: "audit_fail"},
		{name: "negative-discount", bps: "-1", v2Only: true},
		{name: "large-discount-intermediate", currency: "EUR", rawLines: `[{"sku":"A","qty":1,"unit_cents":9223372036854775807}]`, bps: "5000", usd: "6087425544324152032", v2Only: true},
		{name: "zero-payable", rawLines: `[{"sku":"A","qty":1,"unit_cents":1}]`, bps: "5000", usd: "0", v2Only: true},
	}
	for v, version := range []string{"1.0.0", "2.0.0"} {
		for i, c := range cases {
			if c.v2Only && v == 0 {
				continue
			}
			id := fmt.Sprintf("policy.%s.v%d.%s", arm, v+1, c.name)
			t.Run(id, func(t *testing.T) {
				in := InputV1{InvoiceID: fmt.Sprintf("INV-%d", 6300+i), VendorID: "V-100", Currency: "USD",
					CostCenter: "CC-ENG", LineItemsJSON: `[{"sku":"A","qty":1,"unit_cents":10000}]`, Scenario: "ok"}
				if c.currency != "" {
					in.Currency = c.currency
				}
				if c.rawLines != "" {
					in.LineItemsJSON = c.rawLines
				}
				if c.scenario != "" {
					in.Scenario = c.scenario
				}
				bps := c.bps
				if bps == "" {
					bps = "0"
				}
				want := safetyMoneyOracle(safetyInvoiceCase{input: in, bps: bps, version: version})
				if want.RangeField != c.rangeField || c.usd != "" && want.Exact["usd_equivalent_cents"] != c.usd {
					t.Fatalf("oracle disagrees with boundary result: %+v", want)
				}
				runSafetyInvoiceCase(t, id, version, in, bps, want)
			})
		}
	}
}
