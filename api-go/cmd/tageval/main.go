// Command tageval scores model deployments, and a keyword baseline, against the
// labelled work-tag eval set. It makes billed model calls and runs only by hand,
// from the api-go directory, signed in with "az login".
package main

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"slices"
	"strings"

	"github.com/AmyDe/town-crier/api-go/internal/tagging"
)

const batchSize = 25

type price struct{ input, output float64 }

// prices holds the Global list prices in US dollars per million tokens (Azure
// Retail Prices API, uksouth, 2026-12-03). Reasoning tokens bill as output.
var prices = map[string]price{
	"gpt-5-nano":   {input: 0.05, output: 0.40},
	"gpt-4.1-nano": {input: 0.10, output: 0.40},
	"gpt-oss-120b": {input: 0.15, output: 0.60},
}

type classifier interface {
	Classify(ctx context.Context, batch tagging.Batch) (tagging.Response, error)
}

type options struct {
	endpoint    string
	deployments []string
	reasoning   map[string]string
	data        string
}

type evalRow struct {
	Text      string   `json:"text"`
	AppType   string   `json:"app_type"`
	Tags      []string `json:"tags"`
	Dwellings int      `json:"dwellings"`
	Source    string   `json:"source"`
}

const randomSource = "random"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	err := run(ctx, os.Args[1:], os.Stdout, os.Stderr, func(cfg tagging.Config) (classifier, error) {
		return tagging.NewDefaultCredentialClient(cfg)
	})
	stop()
	if err != nil && !errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(os.Stderr, "tageval:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, out, errOut io.Writer, newClassifier func(tagging.Config) (classifier, error)) error {
	opts, err := parseOptions(args, errOut)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(opts.data)
	if err != nil {
		return fmt.Errorf("read eval data: %w", err)
	}
	rows, err := loadRows(bytes.NewReader(data))
	if err != nil {
		return err
	}

	baseline := make([]tagging.ItemResult, len(rows))
	for i, row := range rows {
		baseline[i] = tagging.ItemResult{OK: true, Tags: baselineTags(row.Text)}
	}
	baselineRandom := score(randomOnly(rows, baseline))

	logger := slog.New(slog.NewTextHandler(errOut, nil))
	var report strings.Builder
	var verdicts []verdict
	for _, deployment := range opts.deployments {
		effort := opts.reasoning[deployment]
		c, err := newClassifier(tagging.Config{Endpoint: opts.endpoint, Deployment: deployment, ReasoningEffort: effort})
		if err != nil {
			return fmt.Errorf("client for %s: %w", deployment, err)
		}
		logger.InfoContext(ctx, "tagging eval rows", "deployment", deployment, "rows", len(rows))
		result := evaluate(ctx, c, rows, logger.With("deployment", deployment))
		if err := ctx.Err(); err != nil {
			return err
		}
		all, random := score(rows, result.preds), score(randomOnly(rows, result.preds))
		writeDeployment(&report, deployment, effort, all, result)
		writeRandomTable(&report, random)
		v := judge(newMetrics(deployment, all, random, result), baselineRandom.tags)
		writeRuleCheck(&report, v)
		verdicts = append(verdicts, v)
	}

	writeBaseline(&report, score(rows, baseline))
	report.WriteString("\n")
	writeRandomTable(&report, baselineRandom)
	writeModelChoice(&report, verdicts)

	if _, err := io.WriteString(out, report.String()); err != nil {
		return fmt.Errorf("write report: %w", err)
	}
	return nil
}

func parseOptions(args []string, errOut io.Writer) (options, error) {
	flags := flag.NewFlagSet("tageval", flag.ContinueOnError)
	flags.SetOutput(errOut)
	endpoint := flags.String("endpoint", "", "OpenAI v1 base URL (required)")
	deployments := flags.String("deployments", "gpt-5-nano,gpt-4.1-nano,gpt-oss-120b", "comma-separated deployment names")
	reasoning := flags.String("reasoning", "", "comma-separated deployment=effort pairs")
	data := flags.String("data", "internal/tagging/testdata/eval.jsonl", "labelled eval set, one JSON object per line")
	if err := flags.Parse(args); err != nil {
		return options{}, err
	}
	if flags.NArg() > 0 {
		return options{}, fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}

	opts := options{endpoint: *endpoint, deployments: splitList(*deployments), reasoning: map[string]string{}, data: *data}
	if opts.endpoint == "" {
		return options{}, errors.New("-endpoint is required")
	}
	if len(opts.deployments) == 0 {
		return options{}, errors.New("-deployments is empty")
	}
	for _, pair := range splitList(*reasoning) {
		deployment, effort, _ := strings.Cut(pair, "=")
		if effort == "" || !slices.Contains(opts.deployments, deployment) {
			return options{}, fmt.Errorf("-reasoning %q is not deployment=effort for a listed deployment", pair)
		}
		opts.reasoning[deployment] = effort
	}
	return opts, nil
}

func splitList(s string) []string {
	var parts []string
	for part := range strings.SplitSeq(s, ",") {
		if part = strings.TrimSpace(part); part != "" {
			parts = append(parts, part)
		}
	}
	return parts
}

func loadRows(r io.Reader) ([]evalRow, error) {
	var rows []evalRow
	scanner := bufio.NewScanner(r)
	for line := 1; scanner.Scan(); line++ {
		if len(bytes.TrimSpace(scanner.Bytes())) == 0 {
			continue
		}
		var row evalRow
		if err := json.Unmarshal(scanner.Bytes(), &row); err != nil {
			return nil, fmt.Errorf("eval data line %d: %w", line, err)
		}
		row.Source = cmp.Or(row.Source, randomSource)
		rows = append(rows, row)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read eval data: %w", err)
	}
	if len(rows) == 0 {
		return nil, errors.New("eval data has no rows")
	}
	return rows, nil
}

type runResult struct {
	preds            []tagging.ItemResult
	usage            tagging.Usage
	billedRows       int
	failedBatches    int
	truncatedBatches int
}

// evaluate tags the rows in batches. The rows of a failed batch keep an empty
// result, and billedRows counts only rows whose batch reported token usage.
func evaluate(ctx context.Context, c classifier, rows []evalRow, logger *slog.Logger) runResult {
	result := runResult{preds: make([]tagging.ItemResult, len(rows))}
	start := 0
	for chunk := range slices.Chunk(rows, batchSize) {
		descriptions := make([]string, len(chunk))
		for i, row := range chunk {
			descriptions[i] = row.Text
		}
		resp, err := c.Classify(ctx, tagging.NewBatch(descriptions))
		result.usage.InputTokens += resp.Usage.InputTokens
		result.usage.OutputTokens += resp.Usage.OutputTokens
		result.usage.ReasoningTokens += resp.Usage.ReasoningTokens
		if resp.Usage != (tagging.Usage{}) {
			result.billedRows += len(chunk)
		}
		switch {
		case errors.Is(err, tagging.ErrTruncated):
			result.truncatedBatches++
		case err != nil:
			result.failedBatches++
		default:
			copy(result.preds[start:start+len(chunk)], resp.Items)
		}
		if err != nil {
			logger.ErrorContext(ctx, "batch failed", "firstRow", start+1, "error", err)
		}
		start += len(chunk)
	}
	return result
}

type counts struct{ tp, fp, fn int }

func ratio(numerator, denominator int) (float64, bool) {
	if denominator == 0 {
		return 0, false
	}
	return float64(numerator) / float64(denominator), true
}

func (c counts) precision() (float64, bool) { return ratio(c.tp, c.tp+c.fp) }

func (c counts) recall() (float64, bool) { return ratio(c.tp, c.tp+c.fn) }

func (c counts) f1() (float64, bool) { return ratio(2*c.tp, 2*c.tp+c.fp+c.fn) }

type scores struct {
	rows            int
	tags            map[string]counts
	dwellingMatches int
	failedItems     int
}

func (s scores) total() counts {
	var total counts
	for _, c := range s.tags {
		total.tp += c.tp
		total.fp += c.fp
		total.fn += c.fn
	}
	return total
}

func randomOnly(rows []evalRow, preds []tagging.ItemResult) ([]evalRow, []tagging.ItemResult) {
	var keptRows []evalRow
	var keptPreds []tagging.ItemResult
	for i, row := range rows {
		if row.Source == randomSource {
			keptRows = append(keptRows, row)
			keptPreds = append(keptPreds, preds[i])
		}
	}
	return keptRows, keptPreds
}

// score compares predictions with labels. A failed item predicts no tags and
// never matches the dwelling count.
func score(rows []evalRow, preds []tagging.ItemResult) scores {
	s := scores{rows: len(rows), tags: map[string]counts{}}
	for i, row := range rows {
		pred := preds[i]
		if !pred.OK {
			s.failedItems++
		} else if pred.Dwellings == row.Dwellings {
			s.dwellingMatches++
		}
		for _, tag := range tagging.LLMTags() {
			want, got := slices.Contains(row.Tags, tag), slices.Contains(pred.Tags, tag)
			c := s.tags[tag]
			switch {
			case want && got:
				c.tp++
			case got:
				c.fp++
			case want:
				c.fn++
			}
			s.tags[tag] = c
		}
	}
	return s
}

// costPer1000 prices the usage in US dollars per thousand applications. It
// reports false for a deployment with no known price or with no billed rows.
func costPer1000(deployment string, usage tagging.Usage, applications int) (float64, bool) {
	p, known := prices[deployment]
	if !known || applications == 0 {
		return 0, false
	}
	dollars := (float64(usage.InputTokens)*p.input + float64(usage.OutputTokens)*p.output) / 1e6
	return dollars / float64(applications) * 1000, true
}

func format(value float64, ok bool) string {
	if !ok {
		return "n/a"
	}
	return fmt.Sprintf("%.3f", value)
}

func writeTagTable(w *strings.Builder, s scores) {
	w.WriteString("| Tag | Support | Precision | Recall | F1 |\n|---|---:|---:|---:|---:|\n")
	for _, tag := range tagging.LLMTags() {
		c := s.tags[tag]
		fmt.Fprintf(w, "| %s | %d | %s | %s | %s |\n", tag, c.tp+c.fn, format(c.precision()), format(c.recall()), format(c.f1()))
	}
}

func writeRandomTable(w *strings.Builder, s scores) {
	fmt.Fprintf(w, "#### Random rows only\n\n%d rows.\n\n", s.rows)
	writeTagTable(w, s)
	w.WriteString("\n")
}

func writeDeployment(w *strings.Builder, deployment, effort string, s scores, r runResult) {
	fmt.Fprintf(w, "### %s", deployment)
	if effort != "" {
		fmt.Fprintf(w, " (reasoning_effort: %s)", effort)
	}
	w.WriteString("\n\n")
	writeTagTable(w, s)

	cost := "n/a"
	if dollars, ok := costPer1000(deployment, r.usage, r.billedRows); ok {
		cost = fmt.Sprintf("$%.4f", dollars)
	}
	w.WriteString("\n| Metric | Value |\n|---|---:|\n")
	fmt.Fprintf(w, "| Rows | %d |\n", s.rows)
	fmt.Fprintf(w, "| Micro-F1 | %s |\n", format(s.total().f1()))
	fmt.Fprintf(w, "| Dwelling count exact match | %s (%d/%d) |\n", format(ratio(s.dwellingMatches, s.rows)), s.dwellingMatches, s.rows)
	fmt.Fprintf(w, "| Failed items | %d |\n", s.failedItems)
	fmt.Fprintf(w, "| Failed batches | %d |\n", r.failedBatches)
	fmt.Fprintf(w, "| Truncated batches | %d |\n", r.truncatedBatches)
	fmt.Fprintf(w, "| Input tokens | %d |\n", r.usage.InputTokens)
	fmt.Fprintf(w, "| Output tokens (including reasoning) | %d |\n", r.usage.OutputTokens)
	fmt.Fprintf(w, "| Reasoning tokens | %d |\n", r.usage.ReasoningTokens)
	fmt.Fprintf(w, "| Cost per 1,000 applications | %s |\n\n", cost)
}

func writeBaseline(w *strings.Builder, s scores) {
	w.WriteString("### Keyword baseline\n\n")
	writeTagTable(w, s)
	w.WriteString("\n| Metric | Value |\n|---|---:|\n")
	fmt.Fprintf(w, "| Rows | %d |\n", s.rows)
	fmt.Fprintf(w, "| Micro-F1 | %s |\n", format(s.total().f1()))
}
