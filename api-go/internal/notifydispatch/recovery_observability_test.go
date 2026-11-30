package notifydispatch

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"
)

type expiryCall struct {
	at    time.Time
	count int
}

type fakeExpiryRecorder struct {
	calls []expiryCall
	err   error
}

func (f *fakeExpiryRecorder) RecordPushExpired(_ context.Context, at time.Time, count int) error {
	f.calls = append(f.calls, expiryCall{at, count})
	return f.err
}

type fakeRecoveryMetrics struct {
	recovered, expired, resent int
}

func (f *fakeRecoveryMetrics) PushRecovered(_ context.Context, n int)      { f.recovered += n }
func (f *fakeRecoveryMetrics) PushExpired(_ context.Context, n int)        { f.expired += n }
func (f *fakeRecoveryMetrics) PushResentInflight(_ context.Context, n int) { f.resent += n }

func TestPushCoalescer_Recover_RecordsOneExpiryEventWithCount(t *testing.T) {
	t.Parallel()
	old := recoverNow.Add(-13 * time.Hour)
	h := newRecoveryHarness(t,
		pendingRow("e-1", "auth0|alice", strp("z1"), old, nil),
		pendingRow("e-2", "auth0|alice", strp("z1"), old, nil),
		pendingRow("e-3", "auth0|bob", strp("z2"), old, nil),
	)
	rec := &fakeExpiryRecorder{}
	h.c.WithRecoveryReporting(rec, nil)

	if err := h.c.Recover(context.Background(), recoverNow); err != nil {
		t.Fatalf("Recover: %v", err)
	}
	if len(rec.calls) != 1 || rec.calls[0].count != 3 || !rec.calls[0].at.Equal(recoverNow) {
		t.Errorf("calls = %+v, want one call at recoverNow with count 3", rec.calls)
	}
}

func TestPushCoalescer_Recover_NoExpiryEventWhenNothingExpired(t *testing.T) {
	t.Parallel()
	h := newRecoveryHarness(t, pendingRow("n-1", "auth0|alice", strp("z1"), recoverNow.Add(-time.Hour), nil))
	rec := &fakeExpiryRecorder{}
	m := &fakeRecoveryMetrics{}
	h.c.WithRecoveryReporting(rec, m)

	if err := h.c.Recover(context.Background(), recoverNow); err != nil {
		t.Fatalf("Recover: %v", err)
	}
	if len(rec.calls) != 0 || m.expired != 0 {
		t.Errorf("calls = %+v expired counter = %d, want none", rec.calls, m.expired)
	}
}

func TestPushCoalescer_Recover_RecorderErrorIsLoggedAndRecoveryContinues(t *testing.T) {
	t.Parallel()
	h := newRecoveryHarness(t,
		pendingRow("old", "auth0|alice", strp("z1"), recoverNow.Add(-13*time.Hour), nil),
		pendingRow("n-1", "auth0|alice", strp("z1"), recoverNow.Add(-time.Hour), nil),
	)
	var buf bytes.Buffer
	h.c.logger = slog.New(slog.NewTextHandler(&buf, nil))
	h.c.WithRecoveryReporting(&fakeExpiryRecorder{err: errors.New("db down")}, nil)

	if err := h.c.Recover(context.Background(), recoverNow); err != nil {
		t.Fatalf("Recover: %v", err)
	}
	if !strings.Contains(buf.String(), "push.expired_event_failed") || !strings.Contains(buf.String(), "db down") {
		t.Errorf("log = %q, want recorder failure logged", buf.String())
	}
	if err := h.c.Flush(context.Background()); err != nil {
		t.Fatalf("Flush: %v", err)
	}
	if h.push.calls != 1 {
		t.Errorf("send calls = %d, want recovery to continue and send 1", h.push.calls)
	}
}

func TestPushCoalescer_Recover_CountsExpiredRecoveredAndResent(t *testing.T) {
	t.Parallel()
	created := recoverNow.Add(-time.Hour)
	attempted := recoverNow.Add(-30 * time.Minute)
	h := newRecoveryHarness(t,
		pendingRow("old-1", "auth0|alice", strp("z1"), recoverNow.Add(-13*time.Hour), nil),
		pendingRow("old-2", "auth0|alice", strp("z1"), recoverNow.Add(-14*time.Hour), nil),
		pendingRow("n-1", "auth0|alice", strp("z1"), created, nil),
		pendingRow("n-2", "auth0|bob", strp("z2"), created, &attempted),
		pendingRow("n-3", "auth0|bob", strp("z2"), created, &attempted),
	)
	m := &fakeRecoveryMetrics{}
	h.c.WithRecoveryReporting(nil, m)

	if err := h.c.Recover(context.Background(), recoverNow); err != nil {
		t.Fatalf("Recover: %v", err)
	}
	if m.expired != 2 || m.recovered != 3 || m.resent != 2 {
		t.Errorf("expired=%d recovered=%d resent=%d, want 2, 3, 2", m.expired, m.recovered, m.resent)
	}
}
