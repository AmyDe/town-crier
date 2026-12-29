package worker

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

type fakePlayReconcile struct {
	runs int
	err  error
}

func (f *fakePlayReconcile) Run(context.Context) (int, int, int, error) {
	f.runs++
	return 5, 2, 1, f.err
}

func TestRun_PlayReconcileExitCodes(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		runner *fakePlayReconcile
		want   int
	}{
		"billing off": {nil, 0},
		"success":     {&fakePlayReconcile{}, 0},
		"failure":     {&fakePlayReconcile{err: errors.New("google down")}, 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var opts []Option
			if tc.runner != nil {
				opts = append(opts, WithPlayReconcile(tc.runner))
			}
			code := Run(context.Background(), "play-reconcile", nil, nil, nil, nil, nil, nil, nil, nil, slog.New(slog.DiscardHandler), opts...)
			if code != tc.want || (tc.runner != nil && tc.runner.runs != 1) {
				t.Errorf("exit = %d, want %d", code, tc.want)
			}
		})
	}
}

func TestRun_PlayReconcileSpanCounts(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder)))
	t.Cleanup(func() { otel.SetTracerProvider(previous) })

	Run(context.Background(), "play-reconcile", nil, nil, nil, nil, nil, nil, nil, nil, slog.New(slog.DiscardHandler),
		WithPlayReconcile(&fakePlayReconcile{}))

	got := map[string]int64{}
	for _, span := range recorder.Ended() {
		if span.Name() != "Play Reconcile Cycle" {
			continue
		}
		for _, a := range span.Attributes() {
			got[string(a.Key)] = a.Value.AsInt64()
		}
	}
	for key, want := range map[string]int64{
		"play_reconcile.checked_count": 5, "play_reconcile.failed_count": 2, "play_reconcile.acknowledged_count": 1,
	} {
		if got[key] != want {
			t.Errorf("%s = %d, want %d", key, got[key], want)
		}
	}
}
