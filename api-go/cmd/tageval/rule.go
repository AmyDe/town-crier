package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/AmyDe/town-crier/api-go/internal/tagging"
)

const (
	minMicroF1       = 0.80
	microF1Margin    = 0.02
	minRandomSupport = 10
	maxCostPer1000   = 0.12
)

// ratioSlack keeps a value that sits exactly on a threshold on the passing side
// despite floating-point rounding.
const ratioSlack = 1e-9

type metrics struct {
	deployment string
	all        counts
	random     map[string]counts
	cost       float64
	noCost     string
}

func newMetrics(deployment string, all, random scores, r runResult) metrics {
	m := metrics{deployment: deployment, all: all.total(), random: random.tags}
	cost, ok := costPer1000(deployment, r.usage, r.billedRows)
	switch _, priced := prices[deployment]; {
	case ok:
		m.cost = cost
	case !priced:
		m.noCost = "no list price for this deployment"
	default:
		m.noCost = "no token usage reported"
	}
	return m
}

type tagComparison struct {
	tag          string
	support      int
	f1, baseline float64
}

func (c tagComparison) passed() bool { return c.f1 > c.baseline }

type verdict struct {
	metrics
	tags     []tagComparison
	failures []string
}

func (v verdict) passed() bool { return len(v.failures) == 0 }

func (m metrics) microF1OK() bool {
	f1, ok := m.all.f1()
	return ok && f1 >= minMicroF1-ratioSlack
}

func (m metrics) costOK() bool {
	return m.noCost == "" && m.cost <= maxCostPer1000+ratioSlack
}

func judge(m metrics, baseline map[string]counts) verdict {
	v := verdict{metrics: m}
	if !m.microF1OK() {
		v.failures = append(v.failures, fmt.Sprintf("micro-F1 %s is below %.2f", format(m.all.f1()), minMicroF1))
	}
	switch {
	case m.noCost != "":
		v.failures = append(v.failures, fmt.Sprintf("cost per 1,000 unknown (%s)", m.noCost))
	case !m.costOK():
		v.failures = append(v.failures, fmt.Sprintf("cost per 1,000 $%.4f is above $%.2f", m.cost, maxCostPer1000))
	}

	var behind []string
	for _, tag := range tagging.LLMTags() {
		c := m.random[tag]
		support := c.tp + c.fn
		if support < minRandomSupport {
			continue
		}
		f1, _ := c.f1()
		base, _ := baseline[tag].f1()
		comparison := tagComparison{tag: tag, support: support, f1: f1, baseline: base}
		v.tags = append(v.tags, comparison)
		if !comparison.passed() {
			behind = append(behind, fmt.Sprintf("%s (%.3f, baseline %.3f)", tag, f1, base))
		}
	}
	if len(behind) > 0 {
		v.failures = append(v.failures, "random-rows F1 not above the baseline: "+strings.Join(behind, ", "))
	}
	return v
}

func choose(verdicts []verdict) (string, bool) {
	passing := slices.DeleteFunc(slices.Clone(verdicts), func(v verdict) bool { return !v.passed() })
	if len(passing) == 0 {
		return "", false
	}
	microF1 := func(v verdict) float64 {
		f1, _ := v.all.f1()
		return f1
	}
	best := microF1(slices.MaxFunc(passing, func(a, b verdict) int { return cmp.Compare(microF1(a), microF1(b)) }))
	contenders := slices.DeleteFunc(passing, func(v verdict) bool { return best-microF1(v) > microF1Margin+ratioSlack })
	return slices.MinFunc(contenders, func(a, b verdict) int { return cmp.Compare(a.cost, b.cost) }).deployment, true
}

func formatCost(m metrics) string {
	if m.noCost != "" {
		return "n/a"
	}
	return fmt.Sprintf("$%.4f", m.cost)
}

func passFail(passed bool) string {
	if passed {
		return "pass"
	}
	return "fail"
}

func writeRuleCheck(w *strings.Builder, v verdict) {
	w.WriteString("#### Rule check\n\n| Condition | Value | Required | Result |\n|---|---:|---:|---|\n")
	fmt.Fprintf(w, "| Micro-F1 (all rows) | %s | ≥ %.2f | %s |\n", format(v.all.f1()), minMicroF1, passFail(v.microF1OK()))
	cost := formatCost(v.metrics)
	if v.noCost != "" {
		cost += " (" + v.noCost + ")"
	}
	fmt.Fprintf(w, "| Cost per 1,000 applications | %s | ≤ $%.2f | %s |\n", cost, maxCostPer1000, passFail(v.costOK()))
	for _, c := range v.tags {
		fmt.Fprintf(w, "| %s F1 (%d random rows) | %.3f | > %.3f (baseline) | %s |\n", c.tag, c.support, c.f1, c.baseline, passFail(c.passed()))
	}
	if len(v.tags) == 0 {
		fmt.Fprintf(w, "\nNo tag has %d or more random rows.\n", minRandomSupport)
	}
	w.WriteString("\n")
}

func writeModelChoice(w *strings.Builder, verdicts []verdict) {
	w.WriteString("### Model choice\n\n| Deployment | Result | Micro-F1 | Cost per 1,000 | Failing conditions |\n|---|---|---:|---:|---|\n")
	for _, v := range verdicts {
		failures := "none"
		if !v.passed() {
			failures = strings.Join(v.failures, "; ")
		}
		fmt.Fprintf(w, "| %s | %s | %s | %s | %s |\n", v.deployment, passFail(v.passed()), format(v.all.f1()), formatCost(v.metrics), failures)
	}
	chosen, ok := choose(verdicts)
	if !ok {
		w.WriteString("\nNo deployment passes the model choice rule.\n")
		return
	}
	fmt.Fprintf(w, "\nChosen deployment: **%s** (the cheapest passing deployment within %.2f micro-F1 of the best passing one).\n", chosen, microF1Margin)
}
