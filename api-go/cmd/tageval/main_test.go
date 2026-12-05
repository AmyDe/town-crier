package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/AmyDe/town-crier/api-go/internal/tagging"
)

func TestParseOptions_Defaults(t *testing.T) {
	t.Parallel()

	got, err := parseOptions([]string{"-endpoint", "https://x.example/openai/v1/"}, io.Discard)
	if err != nil {
		t.Fatalf("parseOptions: %v", err)
	}

	want := options{
		endpoint:    "https://x.example/openai/v1/",
		deployments: []string{"gpt-5-nano", "gpt-4.1-nano", "gpt-oss-120b"},
		reasoning:   map[string]string{},
		data:        "internal/tagging/testdata/eval.jsonl",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("parseOptions = %+v, want %+v", got, want)
	}
}

func TestParseOptions_Lists(t *testing.T) {
	t.Parallel()

	got, err := parseOptions([]string{
		"-endpoint", "https://x.example/", "-deployments", "a, b", "-reasoning", "a=minimal,b=low", "-data", "d.jsonl",
	}, io.Discard)
	if err != nil {
		t.Fatalf("parseOptions: %v", err)
	}

	if !slices.Equal(got.deployments, []string{"a", "b"}) || got.data != "d.jsonl" ||
		!reflect.DeepEqual(got.reasoning, map[string]string{"a": "minimal", "b": "low"}) {
		t.Errorf("parseOptions = %+v", got)
	}
}

func TestParseOptions_Rejects(t *testing.T) {
	t.Parallel()

	endpoint := []string{"-endpoint", "https://x.example/"}
	tests := map[string][]string{
		"no endpoint":                    nil,
		"unknown flag":                   {"-nope"},
		"stray argument":                 slices.Concat(endpoint, []string{"extra"}),
		"empty deployments":              slices.Concat(endpoint, []string{"-deployments", " , "}),
		"reasoning without effort":       slices.Concat(endpoint, []string{"-reasoning", "gpt-5-nano"}),
		"reasoning with empty effort":    slices.Concat(endpoint, []string{"-reasoning", "gpt-5-nano="}),
		"reasoning for other deployment": slices.Concat(endpoint, []string{"-reasoning", "gpt-6=low"}),
	}
	for name, args := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if _, err := parseOptions(args, io.Discard); err == nil {
				t.Errorf("parseOptions(%v) succeeded", args)
			}
		})
	}
}

func TestLoadRows(t *testing.T) {
	t.Parallel()

	got, err := loadRows(strings.NewReader(`{"text":"New porch","app_type":"Full","tags":["front_extension_porch"],"dwellings":0}

{"text":"Two houses","app_type":"","tags":["new_dwellings"],"dwellings":2,"source":"keyword"}
`))
	if err != nil {
		t.Fatalf("loadRows: %v", err)
	}

	want := []evalRow{
		{Text: "New porch", AppType: "Full", Tags: []string{"front_extension_porch"}, Source: "random"},
		{Text: "Two houses", Tags: []string{"new_dwellings"}, Dwellings: 2, Source: "keyword"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("loadRows = %+v", got)
	}
}

func TestLoadRows_Rejects(t *testing.T) {
	t.Parallel()

	for name, data := range map[string]string{"empty": "", "bad line": "{"} {
		if _, err := loadRows(strings.NewReader(data)); err == nil {
			t.Errorf("%s: loadRows succeeded", name)
		}
	}
}

func approx(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestScore(t *testing.T) {
	t.Parallel()

	rows := []evalRow{
		{Tags: []string{"solar_pv", "boundary"}},
		{Tags: []string{"solar_pv"}},
		{Tags: []string{"new_dwellings"}, Dwellings: 3},
		{Tags: []string{"demolition"}},
	}
	preds := []tagging.ItemResult{
		{OK: true, Tags: []string{"solar_pv"}},
		{OK: true, Tags: []string{"boundary"}},
		{OK: true, Tags: []string{"new_dwellings"}, Dwellings: 2},
		{},
	}

	got := score(rows, preds)

	if got.rows != 4 || got.failedItems != 1 {
		t.Errorf("rows = %d, failed = %d", got.rows, got.failedItems)
	}
	if want := (counts{tp: 1, fn: 1}); got.tags["solar_pv"] != want {
		t.Errorf("solar_pv = %+v, want %+v", got.tags["solar_pv"], want)
	}
	if want := (counts{fp: 1, fn: 1}); got.tags["boundary"] != want {
		t.Errorf("boundary = %+v, want %+v", got.tags["boundary"], want)
	}
	total := got.total()
	if want := (counts{tp: 2, fp: 1, fn: 3}); total != want {
		t.Errorf("total = %+v, want %+v", total, want)
	}
	if f1, ok := total.f1(); !ok || !approx(f1, 0.5) {
		t.Errorf("micro F1 = %v, %t, want 0.5", f1, ok)
	}
	if got.dwellingMatches != 2 {
		t.Errorf("dwelling matches = %d, want 2 (a failed item never matches)", got.dwellingMatches)
	}
}

func TestCounts_Ratios(t *testing.T) {
	t.Parallel()

	c := counts{tp: 3, fp: 1, fn: 2}
	if p, _ := c.precision(); !approx(p, 0.75) {
		t.Errorf("precision = %v", p)
	}
	if r, _ := c.recall(); !approx(r, 0.6) {
		t.Errorf("recall = %v", r)
	}
	if f, _ := c.f1(); !approx(f, 2.0/3.0) {
		t.Errorf("f1 = %v", f)
	}
	var none counts
	_, p := none.precision()
	_, r := none.recall()
	_, f := none.f1()
	if p || r || f {
		t.Error("empty counts report a ratio")
	}
}

func TestCostPer1000(t *testing.T) {
	t.Parallel()

	usage := tagging.Usage{InputTokens: 100_000, OutputTokens: 20_000, ReasoningTokens: 15_000}
	tests := []struct {
		deployment string
		apps       int
		want       float64
		ok         bool
	}{
		{"gpt-5-nano", 500, 0.026, true},
		{"gpt-4.1-nano", 500, 0.036, true},
		{"gpt-oss-120b", 500, 0.054, true},
		{"unknown", 500, 0, false},
		{"gpt-5-nano", 0, 0, false},
	}
	for _, tt := range tests {
		got, ok := costPer1000(tt.deployment, usage, tt.apps)
		if ok != tt.ok || !approx(got, tt.want) {
			t.Errorf("costPer1000(%s, %d) = %v, %t, want %v, %t", tt.deployment, tt.apps, got, ok, tt.want, tt.ok)
		}
	}
}

type fakeClassifier struct {
	sizes      []int
	failOn     int
	truncateOn int
}

func (f *fakeClassifier) Classify(_ context.Context, batch tagging.Batch) (tagging.Response, error) {
	f.sizes = append(f.sizes, batch.Len())
	if len(f.sizes) == f.failOn {
		return tagging.Response{}, errors.New("status 500")
	}
	if len(f.sizes) == f.truncateOn {
		return tagging.Response{Usage: tagging.Usage{OutputTokens: 4000}}, fmt.Errorf("classify: %w", tagging.ErrTruncated)
	}
	items := make([]tagging.ItemResult, batch.Len())
	for i := range items {
		items[i] = tagging.ItemResult{OK: true, Tags: []string{"solar_pv"}}
	}
	return tagging.Response{Items: items, Usage: tagging.Usage{InputTokens: 1000, OutputTokens: 100, ReasoningTokens: 10}}, nil
}

func TestEvaluate_BatchesAndContinuesAfterFailure(t *testing.T) {
	t.Parallel()

	rows := make([]evalRow, 60)
	fake := &fakeClassifier{failOn: 2}
	var errOut bytes.Buffer

	got := evaluate(t.Context(), fake, rows, slog.New(slog.NewTextHandler(&errOut, nil)))

	if !slices.Equal(fake.sizes, []int{25, 25, 10}) {
		t.Errorf("batch sizes = %v", fake.sizes)
	}
	if len(got.preds) != 60 || !got.preds[0].OK || got.preds[25].OK || got.preds[49].OK || !got.preds[50].OK {
		t.Errorf("predictions do not follow batch outcomes")
	}
	if got.failedBatches != 1 || got.billedRows != 35 {
		t.Errorf("failed batches = %d, billed rows = %d", got.failedBatches, got.billedRows)
	}
	if want := (tagging.Usage{InputTokens: 2000, OutputTokens: 200, ReasoningTokens: 20}); got.usage != want {
		t.Errorf("usage = %+v", got.usage)
	}
	if !strings.Contains(errOut.String(), "status 500") {
		t.Errorf("stderr = %q", errOut.String())
	}
}

func TestEvaluate_CountsTruncatedBatchesApart(t *testing.T) {
	t.Parallel()

	fake := &fakeClassifier{failOn: 2, truncateOn: 3}

	got := evaluate(t.Context(), fake, make([]evalRow, 60), slog.New(slog.DiscardHandler))

	if got.truncatedBatches != 1 || got.failedBatches != 1 || got.billedRows != 35 || got.preds[50].OK {
		t.Errorf("truncated = %d, failed = %d, billed rows = %d", got.truncatedBatches, got.failedBatches, got.billedRows)
	}
}

func writeData(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "eval.jsonl")
	data := `{"text":"Installation of solar panels","app_type":"Full","tags":["solar_pv"],"dwellings":0}` + "\n"
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatalf("write data: %v", err)
	}
	return path
}

func TestRun_PrintsEveryDeploymentAndTheBaseline(t *testing.T) {
	t.Parallel()

	var configs []tagging.Config
	newClassifier := func(cfg tagging.Config) (classifier, error) {
		configs = append(configs, cfg)
		return &fakeClassifier{}, nil
	}
	var out bytes.Buffer

	err := run(t.Context(), []string{
		"-endpoint", "https://x.example/", "-deployments", "gpt-5-nano,mystery",
		"-reasoning", "gpt-5-nano=minimal", "-data", writeData(t),
	}, &out, io.Discard, newClassifier)
	if err != nil {
		t.Fatalf("run: %v", err)
	}

	wantConfigs := []tagging.Config{
		{Endpoint: "https://x.example/", Deployment: "gpt-5-nano", ReasoningEffort: "minimal"},
		{Endpoint: "https://x.example/", Deployment: "mystery"},
	}
	if !slices.Equal(configs, wantConfigs) {
		t.Errorf("configs = %+v", configs)
	}
	for _, want := range []string{
		"### gpt-5-nano (reasoning_effort: minimal)",
		"### mystery",
		"### Keyword baseline",
		"| Tag | Support | Precision | Recall | F1 |",
		"| solar_pv | 1 | 1.000 | 1.000 | 1.000 |",
		"| conservatory | 0 | n/a | n/a | n/a |",
		"| Micro-F1 | 1.000 |",
		"| Dwelling count exact match | 1.000 (1/1) |",
		"| Failed items | 0 |",
		"| Failed batches | 0 |",
		"| Truncated batches | 0 |",
		"| Input tokens | 1000 |",
		"| Output tokens (including reasoning) | 100 |",
		"| Reasoning tokens | 10 |",
		"| Cost per 1,000 applications | $0.0900 |",
		"| Cost per 1,000 applications | n/a |",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out.String())
		}
	}
	deployments, rest, _ := strings.Cut(out.String(), "### Keyword baseline")
	for heading, want := range map[string]int{"#### Random rows only": 2, "#### Rule check": 2} {
		if got := strings.Count(deployments, heading); got != want {
			t.Errorf("deployment sections hold %q %d times, want %d", heading, got, want)
		}
	}
	baseline, choice, found := strings.Cut(rest, "### Model choice")
	if !found || !strings.Contains(choice, "| mystery | fail |") || !strings.Contains(choice, "Chosen deployment: **gpt-5-nano**") {
		t.Errorf("model choice section = %q", choice)
	}
	if !strings.Contains(baseline, "#### Random rows only") || strings.Contains(baseline, "Rule check") {
		t.Errorf("baseline section = %q", baseline)
	}
	for _, unwanted := range []string{"tokens", "Cost", "Dwelling", "Failed"} {
		if strings.Contains(baseline, unwanted) {
			t.Errorf("baseline section mentions %q", unwanted)
		}
	}
}

func TestRun_Errors(t *testing.T) {
	t.Parallel()

	fail := func(tagging.Config) (classifier, error) { return nil, errors.New("no credential") }
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	ok := func(tagging.Config) (classifier, error) { return &fakeClassifier{}, nil }
	args := []string{"-endpoint", "https://x.example/", "-data", writeData(t)}

	if err := run(t.Context(), args, io.Discard, io.Discard, fail); err == nil {
		t.Error("run ignored a client error")
	}
	if err := run(t.Context(), []string{"-endpoint", "https://x.example/", "-data", "missing.jsonl"}, io.Discard, io.Discard, ok); err == nil {
		t.Error("run ignored a missing data file")
	}
	if err := run(cancelled, args, io.Discard, io.Discard, ok); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled run = %v", err)
	}
}
