//go:build integration

package main

import (
	"context"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/platform/postgres/pgtest"
	"github.com/AmyDe/town-crier/api-go/internal/polling"
)

func TestPushExpiryEvents_RecordsPollEvent(t *testing.T) {
	pool := pgtest.New(t)
	pgtest.Truncate(t, pool, "poll_event")
	ctx := context.Background()
	at := time.Date(2026, 11, 4, 9, 0, 0, 0, time.UTC)

	rec := pushExpiryEvents{events: polling.NewPostgresPollEventStore(pool)}
	if err := rec.RecordPushExpired(ctx, at, 4); err != nil {
		t.Fatal(err)
	}

	var detail int
	if err := pool.QueryRow(ctx, "SELECT detail FROM poll_event WHERE kind = 'push_expired' AND at = $1", at).Scan(&detail); err != nil {
		t.Fatal(err)
	}
	if detail != 4 {
		t.Errorf("detail = %d, want 4", detail)
	}
}
