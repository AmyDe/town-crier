package tc

import (
	"strings"
	"testing"
)

func referencePlans() statsPlans {
	return statsPlans{
		PersonalMonthly: statsPlan{Count: 2},
		ProMonthly:      statsPlan{Count: 1},
		ProAnnual:       statsPlan{Count: 3, RenewalOff: 1},
	}
}

func TestEstimateMoney_ReferenceCase(t *testing.T) {
	t.Parallel()
	got := estimateMoney(referencePlans(), 15)

	want := moneyEstimate{
		Gross:    planMoney{MRR: 1647, ARR: 19761},
		Net:      planMoney{MRR: 1167, ARR: 13997},
		Renewing: planMoney{MRR: 1397, ARR: 16762},
	}
	if got != want {
		t.Errorf("estimateMoney = %+v, want %+v", got, want)
	}
}

func TestEstimateMoney_CommissionAndEmpty(t *testing.T) {
	t.Parallel()
	if got := estimateMoney(statsPlans{}, 15); got != (moneyEstimate{}) {
		t.Errorf("empty plans = %+v, want zero", got)
	}
	zero := estimateMoney(referencePlans(), 0)
	if zero.Net.ARR != (19761*100+60)/120 {
		t.Errorf("0%% commission net ARR = %d", zero.Net.ARR)
	}
}

func TestRenderStats_MoneyBlockWithPlans(t *testing.T) {
	t.Parallel()
	s := sampleStats()
	plans := referencePlans()
	unknown := 4
	stripe := 2
	s.Paying.Plans = &plans
	s.Paying.RenewalUnknown = &unknown
	s.Paying.Stripe = &stripe
	s.Excluded = &statsExcluded{Total: 5, ByDomain: 3, ByFlag: 2}

	var sb strings.Builder
	renderStats(&sb, s, 15)
	out := sb.String()

	for _, want := range []string{
		"MRR (gross, list price): £16.47/mo, ARR £197.61/yr",
		"MRR (estimated net of 20% VAT and 15% store commission): £11.67/mo, ARR £139.97/yr",
		"MRR (gross, excluding auto-renew off): £13.97/mo, ARR £167.62/yr",
		"Renewal status unknown: 4 (counted as renewing)",
		"Net is an estimate",
		"Paying (Stripe): 2",
		"Accounts: 5 (3 by email domain, 2 by flag)",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("render missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Est. MRR") {
		t.Errorf("legacy MRR line must not render when plans are present:\n%s", out)
	}
}

func TestRenderStats_CommissionFlagChangesNet(t *testing.T) {
	t.Parallel()
	s := sampleStats()
	plans := referencePlans()
	s.Paying.Plans = &plans

	var sb strings.Builder
	renderStats(&sb, s, 30)

	if !strings.Contains(sb.String(), "20% VAT and 30% store commission") {
		t.Errorf("commission not reflected:\n%s", sb.String())
	}
}

func TestRenderStats_OlderAPIOmitsExcludedAndKeepsLegacyMRR(t *testing.T) {
	t.Parallel()
	var sb strings.Builder
	renderStats(&sb, sampleStats(), 15)
	out := sb.String()
	if strings.Contains(out, "Excluded") || !strings.Contains(out, "Est. MRR: £35.91/mo") {
		t.Errorf("older API render wrong:\n%s", out)
	}
}

func TestRenderStats_AnnualLineCountsEveryStore(t *testing.T) {
	t.Parallel()
	s := sampleStats()
	plans := referencePlans()
	plans.ProAnnual.Count = 3
	s.Paying.Plans = &plans
	s.Paying.AppStoreProAnnual = intptr(1)

	var sb strings.Builder
	renderStats(&sb, s, defaultCommissionPct)

	if want := "Annual plans: 3 × £29.99 = £89.97/yr"; !strings.Contains(sb.String(), want) {
		t.Errorf("render missing %q:\n%s", want, sb.String())
	}
}
