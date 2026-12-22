package entitlements

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"
)

type fakeLedger struct {
	err     error
	calls   int
	userID  string
	changes []Change
	event   Event
	ctxErr  error
	timeout time.Duration
	owner   string
}

func (f *fakeLedger) observe(ctx context.Context) {
	f.calls++
	f.ctxErr = ctx.Err()
	if d, ok := ctx.Deadline(); ok {
		f.timeout = time.Until(d)
	}
}

func (f *fakeLedger) Apply(ctx context.Context, userID string, changes ...Change) (Result, error) {
	f.observe(ctx)
	f.userID, f.changes = userID, changes
	return Result{}, f.err
}

func (f *fakeLedger) ApplyFunc(ctx context.Context, userID string, _ Builder) (Result, error) {
	f.observe(ctx)
	f.userID = userID
	return Result{}, f.err
}

func (f *fakeLedger) Record(ctx context.Context, e Event) (Outcome, error) {
	f.observe(ctx)
	f.event = e
	return e.Outcome, f.err
}

func (f *fakeLedger) Owner(ctx context.Context, _ string, _ ...Source) (string, error) {
	f.observe(ctx)
	return f.owner, f.err
}

func shadowCalls() map[string]func(*Shadow, context.Context) {
	event := Event{Source: EventSourceApple, EventType: "DID_RENEW", ExternalEventID: "secret-event", Outcome: OutcomeNoUser}
	return map[string]func(*Shadow, context.Context){
		"apply": func(s *Shadow, ctx context.Context) {
			s.Apply(ctx, "secret-user", Change{Source: SourceApple, ExternalID: "secret-otid", Event: event})
		},
		"apply func": func(s *Shadow, ctx context.Context) {
			s.ApplyFunc(ctx, "secret-user", EventSourceApple, "DID_RENEW", nil)
		},
		"record": func(s *Shadow, ctx context.Context) { s.Record(ctx, event) },
	}
}

func TestShadow_DetachesFromTheCallerAndBoundsTheWrite(t *testing.T) {
	t.Parallel()
	for name, call := range shadowCalls() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ledger := &fakeLedger{}
			logs := &bytes.Buffer{}
			ctx, cancel := context.WithCancel(context.Background())
			cancel()

			call(NewShadow(ledger, slog.New(slog.NewJSONHandler(logs, nil))), ctx)

			if ledger.calls != 1 || ledger.ctxErr != nil {
				t.Fatalf("calls = %d, ctx err = %v", ledger.calls, ledger.ctxErr)
			}
			if ledger.timeout <= 0 || ledger.timeout > 5*time.Second {
				t.Errorf("timeout = %v", ledger.timeout)
			}
			if logs.Len() != 0 {
				t.Errorf("logged on success: %s", logs)
			}
		})
	}
}

func TestShadow_LogsFailureWithoutIDs(t *testing.T) {
	t.Parallel()
	for name, call := range shadowCalls() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			logs := &bytes.Buffer{}

			call(NewShadow(&fakeLedger{err: errors.New("db down")}, slog.New(slog.NewJSONHandler(logs, nil))), context.Background())

			got := logs.String()
			for _, want := range []string{`"level":"ERROR"`, "subscription ledger shadow write failed", "db down", "DID_RENEW", `"source":"apple"`} {
				if !strings.Contains(got, want) {
					t.Errorf("log misses %q: %s", want, got)
				}
			}
			if strings.Contains(got, "secret") {
				t.Errorf("log embeds an id: %s", got)
			}
		})
	}
}

func TestShadow_NilIsOff(t *testing.T) {
	t.Parallel()
	for _, call := range shadowCalls() {
		call(nil, context.Background())
	}
}

func TestShadow_Owner(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		ledger     *fakeLedger
		wantUser   string
		wantOK     bool
		wantLogged bool
	}{
		"found":     {ledger: &fakeLedger{owner: "u1"}, wantUser: "u1", wantOK: true},
		"not found": {ledger: &fakeLedger{err: ErrGrantNotFound}},
		"failure":   {ledger: &fakeLedger{err: errors.New("db down")}, wantLogged: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			logs := &bytes.Buffer{}
			ctx, cancel := context.WithCancel(context.Background())
			cancel()

			user, ok := NewShadow(tc.ledger, slog.New(slog.NewJSONHandler(logs, nil))).Owner(ctx, "secret-otid", SourceApple)

			if user != tc.wantUser || ok != tc.wantOK {
				t.Errorf("Owner = %q, %v", user, ok)
			}
			if tc.ledger.ctxErr != nil || tc.ledger.timeout <= 0 || tc.ledger.timeout > 5*time.Second {
				t.Errorf("ctx err = %v, timeout = %v", tc.ledger.ctxErr, tc.ledger.timeout)
			}
			if (logs.Len() > 0) != tc.wantLogged || strings.Contains(logs.String(), "secret") {
				t.Errorf("logs = %s", logs)
			}
		})
	}

	var off *Shadow
	if _, ok := off.Owner(context.Background(), "otid", SourceApple); ok {
		t.Error("a nil Shadow found an owner")
	}
}
