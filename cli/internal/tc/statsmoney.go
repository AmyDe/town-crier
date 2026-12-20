package tc

import "fmt"

const (
	defaultCommissionPct = 15
	vatPct               = 20
)

// planMoney is the revenue estimate for one set of payers. All amounts are
// integer pence; MRR is rounded once from the annualised figure.
type planMoney struct {
	MRR, ARR int
}

// moneyEstimate holds the three views of recurring revenue: gross at list
// price, an estimated net after VAT and store commission, and gross excluding
// plans whose auto-renew is known to be off. Lifetime purchases and trials are
// never part of it.
type moneyEstimate struct {
	Gross    planMoney
	Net      planMoney
	Renewing planMoney
}

// annualisedPence is the yearly revenue of the plans: monthly plans x 12 plus
// annual plans at their annual price.
func annualisedPence(personal, proMonthly, proAnnual int) int {
	return (personal*personalPence+proMonthly*proPence)*monthsPerYear + proAnnual*proAnnualPence
}

func mrrFromARR(arr int) int {
	return (arr + monthsPerYear/2) / monthsPerYear
}

// netPence removes VAT (gross / 1.2) and the store commission, rounding half up.
func netPence(gross, commissionPct int) int {
	den := 100 + vatPct
	return (gross*(100-commissionPct)*2 + den) / (den * 2)
}

func estimateMoney(p statsPlans, commissionPct int) moneyEstimate {
	grossARR := annualisedPence(p.PersonalMonthly.Count, p.ProMonthly.Count, p.ProAnnual.Count)
	renewingARR := annualisedPence(
		p.PersonalMonthly.Count-p.PersonalMonthly.RenewalOff,
		p.ProMonthly.Count-p.ProMonthly.RenewalOff,
		p.ProAnnual.Count-p.ProAnnual.RenewalOff)
	grossMRR := mrrFromARR(grossARR)
	return moneyEstimate{
		Gross:    planMoney{MRR: grossMRR, ARR: grossARR},
		Net:      planMoney{MRR: netPence(grossMRR, commissionPct), ARR: netPence(grossARR, commissionPct)},
		Renewing: planMoney{MRR: mrrFromARR(renewingARR), ARR: renewingARR},
	}
}

func moneyLines(p statsPaying, commissionPct int) []string {
	m := estimateMoney(*p.Plans, commissionPct)
	lines := []string{
		fmt.Sprintf("MRR (gross, list price): %s/mo, ARR %s/yr", formatPence(m.Gross.MRR), formatPence(m.Gross.ARR)),
		fmt.Sprintf("MRR (estimated net of %d%% VAT and %d%% store commission): %s/mo, ARR %s/yr",
			vatPct, commissionPct, formatPence(m.Net.MRR), formatPence(m.Net.ARR)),
		fmt.Sprintf("MRR (gross, excluding auto-renew off): %s/mo, ARR %s/yr", formatPence(m.Renewing.MRR), formatPence(m.Renewing.ARR)),
	}
	if p.RenewalUnknown != nil {
		lines = append(lines, fmt.Sprintf("Renewal status unknown: %d (counted as renewing)", *p.RenewalUnknown))
	}
	return append(lines, "Net is an estimate: Stripe fees are not modelled and the commission rate is an assumption.")
}
