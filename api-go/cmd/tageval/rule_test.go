package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/AmyDe/town-crier/api-go/internal/tagging"
)

// passingMetrics has micro-F1 0.850, and its one well-supported tag beats
// randomBaseline.
func passingMetrics(deployment string) metrics {
	return metrics{
		deployment: deployment,
		all:        counts{tp: 85, fp: 15, fn: 15},
		random:     map[string]counts{"trees": {tp: 9, fp: 1, fn: 1}},
		cost:       0.05,
	}
}

func randomBaseline() map[string]counts {
	return map[string]counts{"trees": {tp: 8, fp: 2, fn: 2}}
}

func TestJudge(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		change func(*metrics)
		want   []string
	}{
		"passes":                  {change: func(*metrics) {}},
		"micro-F1 at the minimum": {change: func(m *metrics) { m.all = counts{tp: 80, fp: 20, fn: 20} }},
		"micro-F1 below the minimum": {
			change: func(m *metrics) { m.all = counts{tp: 79, fp: 21, fn: 21} },
			want:   []string{"micro-F1 0.790 is below 0.80"},
		},
		"micro-F1 undefined": {
			change: func(m *metrics) { m.all = counts{} },
			want:   []string{"micro-F1 n/a is below 0.80"},
		},
		"cost at the maximum": {change: func(m *metrics) { m.cost = 0.12 }},
		"cost above the maximum": {
			change: func(m *metrics) { m.cost = 0.13 },
			want:   []string{"cost per 1,000 $0.1300 is above $0.12"},
		},
		"cost unknown": {
			change: func(m *metrics) { m.cost, m.noCost = 0, "no list price" },
			want:   []string{"cost per 1,000 unknown (no list price)"},
		},
		"tag equal to the baseline": {
			change: func(m *metrics) { m.random = map[string]counts{"trees": {tp: 8, fp: 2, fn: 2}} },
			want:   []string{"random-rows F1 not above the baseline: trees (0.800, baseline 0.800)"},
		},
		"tag below ten random rows is not compared": {
			change: func(m *metrics) { m.random = map[string]counts{"trees": {fn: 9}} },
		},
		"every condition fails": {
			change: func(m *metrics) {
				m.all = counts{tp: 1, fn: 1}
				m.cost = 1
				m.random = map[string]counts{"trees": {fn: 10}}
			},
			want: []string{
				"micro-F1 0.667 is below 0.80",
				"cost per 1,000 $1.0000 is above $0.12",
				"random-rows F1 not above the baseline: trees (0.000, baseline 0.800)",
			},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			m := passingMetrics("a")
			tt.change(&m)

			got := judge(m, randomBaseline())

			if !slices.Equal(got.failures, tt.want) || got.passed() != (len(tt.want) == 0) {
				t.Errorf("failures = %q, passed = %t, want %q", got.failures, got.passed(), tt.want)
			}
		})
	}
}

func TestJudge_ListsEveryFailingTagInVocabularyOrder(t *testing.T) {
	t.Parallel()

	m := passingMetrics("a")
	m.random = map[string]counts{"trees": {fn: 10}, "solar_pv": {tp: 10, fn: 10}}
	baseline := map[string]counts{"trees": {tp: 10}, "solar_pv": {tp: 20}}

	got := judge(m, baseline)

	want := []string{"random-rows F1 not above the baseline: solar_pv (0.667, baseline 1.000), trees (0.000, baseline 1.000)"}
	if !slices.Equal(got.failures, want) {
		t.Errorf("failures = %q, want %q", got.failures, want)
	}
}

func TestChoose(t *testing.T) {
	t.Parallel()

	candidate := func(name string, tp int, cost float64) metrics {
		m := passingMetrics(name)
		m.all = counts{tp: tp, fp: 100 - tp, fn: 100 - tp}
		m.cost = cost
		return m
	}
	tests := map[string]struct {
		candidates []metrics
		want       string
	}{
		"only one passes": {
			candidates: []metrics{candidate("weak", 70, 0.01), candidate("good", 85, 0.10)},
			want:       "good",
		},
		"cheapest within the margin of the best": {
			candidates: []metrics{candidate("best", 90, 0.10), candidate("near", 88, 0.05), candidate("far", 87, 0.01)},
			want:       "near",
		},
		"a failing deployment does not set the best": {
			candidates: []metrics{candidate("dear", 99, 0.50), candidate("good", 85, 0.10), candidate("cheap", 84, 0.02)},
			want:       "cheap",
		},
		"none passes": {candidates: []metrics{candidate("weak", 70, 0.01), candidate("dear", 90, 0.50)}},
		"none ran":    {},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var verdicts []verdict
			for _, m := range tt.candidates {
				verdicts = append(verdicts, judge(m, randomBaseline()))
			}

			got, ok := choose(verdicts)

			if got != tt.want || ok != (tt.want != "") {
				t.Errorf("choose = %q, %t, want %q", got, ok, tt.want)
			}
		})
	}
}

func TestNewMetrics_SaysWhyTheCostIsUnknown(t *testing.T) {
	t.Parallel()

	usage := tagging.Usage{InputTokens: 100_000, OutputTokens: 20_000}
	tests := []struct {
		deployment string
		run        runResult
		cost       float64
		noCost     string
	}{
		{deployment: "gpt-5-nano", run: runResult{usage: usage, billedRows: 500}, cost: 0.026},
		{deployment: "mystery", run: runResult{usage: usage, billedRows: 500}, noCost: "no list price for this deployment"},
		{deployment: "gpt-5-nano", noCost: "no token usage reported"},
	}
	for _, tt := range tests {
		got := newMetrics(tt.deployment, scores{}, scores{}, tt.run)
		if !approx(got.cost, tt.cost) || got.noCost != tt.noCost {
			t.Errorf("newMetrics(%s) cost = %v, noCost = %q", tt.deployment, got.cost, got.noCost)
		}
	}
}

func TestRandomOnly(t *testing.T) {
	t.Parallel()

	rows := []evalRow{{Text: "a", Source: "random"}, {Text: "b", Source: "keyword"}, {Text: "c", Source: "random"}}
	preds := []tagging.ItemResult{{Dwellings: 1}, {Dwellings: 2}, {Dwellings: 3}}

	gotRows, gotPreds := randomOnly(rows, preds)

	if len(gotRows) != 2 || len(gotPreds) != 2 || gotRows[1].Text != "c" || gotPreds[1].Dwellings != 3 {
		t.Errorf("randomOnly = %+v, %+v", gotRows, gotPreds)
	}
}

func TestWriteModelChoice(t *testing.T) {
	t.Parallel()

	dear := passingMetrics("dear")
	dear.cost = 0.5
	tests := map[string]struct {
		candidates []metrics
		want       []string
	}{
		"one passes": {
			candidates: []metrics{passingMetrics("good"), dear},
			want: []string{
				"### Model choice",
				"| good | pass | 0.850 | $0.0500 | none |",
				"| dear | fail | 0.850 | $0.5000 | cost per 1,000 $0.5000 is above $0.12 |",
				"Chosen deployment: **good**",
			},
		},
		"none passes": {
			candidates: []metrics{dear},
			want:       []string{"No deployment passes the model choice rule."},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var verdicts []verdict
			for _, m := range tt.candidates {
				verdicts = append(verdicts, judge(m, randomBaseline()))
			}
			var out strings.Builder

			writeModelChoice(&out, verdicts)

			for _, want := range tt.want {
				if !strings.Contains(out.String(), want) {
					t.Errorf("output lacks %q:\n%s", want, out.String())
				}
			}
		})
	}
}
