//go:build integration

package entitlements

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AmyDe/town-crier/api-go/internal/platform/postgres/pgtest"
)

// Tests here must not call t.Parallel: pgtest.New serialises them.

var intNow = time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)

func newIntStore(t *testing.T) (*PostgresStore, *pgxpool.Pool) {
	t.Helper()
	pool := pgtest.New(t)
	pgtest.Truncate(t, pool, "subscription_grants", "subscription_events")
	return NewPostgresStore(), pool
}

func intGrant(userID string, source Source, externalID string, mutate func(*Grant)) Grant {
	g := Grant{
		UserID:          userID,
		Source:          source,
		ExternalID:      externalID,
		Tier:            TierPro,
		ProductID:       "pro_monthly",
		BillingInterval: IntervalMonth,
		Status:          StatusActive,
		PeriodEnd:       ptr(intNow.Add(30 * 24 * time.Hour)),
		LastEventAt:     intNow,
	}
	if mutate != nil {
		mutate(&g)
	}
	return g
}

func TestPostgresStore_UpsertInsertsThenUpdatesBySourceExternalID(t *testing.T) {
	store, pool := newIntStore(t)
	ctx := context.Background()

	first, err := store.Upsert(ctx, pool, intGrant("u1", SourceStripe, "sub_1", func(g *Grant) { g.InTrial = true; g.HadTrial = true }))
	if err != nil {
		t.Fatalf("insert: %v", err)
	}
	if first.ID == 0 {
		t.Fatal("insert returned no ID")
	}
	if first.CreatedAt.IsZero() || first.UpdatedAt.IsZero() {
		t.Fatalf("store did not set timestamps: created %v updated %v", first.CreatedAt, first.UpdatedAt)
	}

	later := intNow.Add(time.Hour)
	second, err := store.Upsert(ctx, pool, intGrant("u1", SourceStripe, "sub_1", func(g *Grant) {
		g.Status = StatusGrace
		g.InTrial = false
		g.HadTrial = false
		g.AutoRenew = true
		g.LastEventAt = later
		g.CreatedAt = later
		g.UpdatedAt = later
	}))
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if second.ID != first.ID {
		t.Fatalf("ID changed: %d -> %d", first.ID, second.ID)
	}
	if second.Status != StatusGrace || !second.AutoRenew || second.InTrial {
		t.Fatalf("not updated: %+v", second)
	}
	if !second.HadTrial {
		t.Fatal("had_trial must stay true once set")
	}
	if !second.CreatedAt.Equal(first.CreatedAt) || !second.UpdatedAt.After(first.UpdatedAt) || !second.LastEventAt.Equal(later) {
		t.Fatalf("timestamps = created %v -> %v, updated %v -> %v, last %v",
			first.CreatedAt, second.CreatedAt, first.UpdatedAt, second.UpdatedAt, second.LastEventAt)
	}
	if second.UpdatedAt.Equal(later) {
		t.Fatal("store kept the caller's updated_at")
	}

	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM subscription_grants`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("rows = %d, err %v", n, err)
	}
}

func TestPostgresStore_UpsertRoundTripsAllFields(t *testing.T) {
	store, pool := newIntStore(t)
	ctx := context.Background()
	want := intGrant("u1", SourceAppleLifetime, "otid-1", func(g *Grant) {
		g.BillingInterval = IntervalLifetime
		g.PeriodEnd = nil
		g.GraceUntil = ptr(intNow.Add(time.Hour))
		g.PurchasedAt = ptr(intNow.Add(-time.Hour))
		g.RevokeReason = RevokeRefund
		g.Status = StatusRevoked
	})
	if _, err := store.Upsert(ctx, pool, want); err != nil {
		t.Fatal(err)
	}
	got, err := store.FindBySourceExternalID(ctx, pool, SourceAppleLifetime, "otid-1")
	if err != nil {
		t.Fatal(err)
	}
	if got.UserID != "u1" || got.Tier != TierPro || got.ProductID != "pro_monthly" ||
		got.BillingInterval != IntervalLifetime || got.Status != StatusRevoked ||
		got.PeriodEnd != nil || got.GraceUntil == nil || got.PurchasedAt == nil ||
		got.RevokeReason != RevokeRefund {
		t.Fatalf("round trip = %+v", got)
	}
}

func TestMigrations_RecurringGrantRequiresPeriodEnd(t *testing.T) {
	store, pool := newIntStore(t)
	ctx := context.Background()
	for _, interval := range []Interval{IntervalMonth, IntervalYear} {
		_, err := store.Upsert(ctx, pool, intGrant("u1", SourceStripe, "sub_"+string(interval), func(g *Grant) {
			g.BillingInterval = interval
			g.PeriodEnd = nil
		}))
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.ConstraintName != "subscription_grants_recurring_period_end_check" {
			t.Fatalf("%s grant with null period_end: err = %v, want check violation", interval, err)
		}
	}
	if _, err := store.Upsert(ctx, pool, intGrant("u1", SourceAdmin, "admin_1", func(g *Grant) {
		g.BillingInterval = ""
		g.PeriodEnd = nil
	})); err != nil {
		t.Fatalf("open-ended grant without interval rejected: %v", err)
	}
}

func TestPostgresStore_FindBySourceExternalIDNotFound(t *testing.T) {
	store, pool := newIntStore(t)
	_, err := store.FindBySourceExternalID(context.Background(), pool, SourceStripe, "missing")
	if !errors.Is(err, ErrGrantNotFound) {
		t.Fatalf("err = %v, want ErrGrantNotFound", err)
	}
}

func TestPostgresStore_ListByUserReturnsOnlyThatUsersGrants(t *testing.T) {
	store, pool := newIntStore(t)
	ctx := context.Background()
	for _, g := range []Grant{
		intGrant("u1", SourceStripe, "sub_1", nil),
		intGrant("u1", SourceApple, "otid_1", nil),
		intGrant("u2", SourceStripe, "sub_2", nil),
	} {
		if _, err := store.Upsert(ctx, pool, g); err != nil {
			t.Fatal(err)
		}
	}
	got, err := store.ListByUser(ctx, pool, "u1")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2", len(got))
	}
	none, err := store.ListByUser(ctx, pool, "nobody")
	if err != nil || len(none) != 0 {
		t.Fatalf("none = %v, err %v", none, err)
	}
}

func TestPostgresStore_AppendEventRejectsDuplicateExternalEventID(t *testing.T) {
	store, pool := newIntStore(t)
	ctx := context.Background()
	ev := Event{
		Source:          EventSourceStripe,
		ExternalEventID: "evt_1",
		EventType:       "customer.subscription.updated",
		Outcome:         OutcomeApplied,
		Detail:          []byte(`{"tier":"Pro"}`),
		OccurredAt:      intNow,
	}
	if err := store.AppendEvent(ctx, pool, ev); err != nil {
		t.Fatalf("first: %v", err)
	}
	if err := store.AppendEvent(ctx, pool, ev); !errors.Is(err, ErrDuplicateEvent) {
		t.Fatalf("second err = %v, want ErrDuplicateEvent", err)
	}
	exists, err := store.EventExists(ctx, pool, EventSourceStripe, "evt_1")
	if err != nil || !exists {
		t.Fatalf("exists = %v, err %v", exists, err)
	}
	exists, err = store.EventExists(ctx, pool, EventSourceStripe, "evt_2")
	if err != nil || exists {
		t.Fatalf("exists = %v, err %v", exists, err)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM subscription_events`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("rows = %d, err %v", n, err)
	}
}

func TestPostgresStore_AppendEventAllowsManyEventsWithoutExternalID(t *testing.T) {
	store, pool := newIntStore(t)
	ctx := context.Background()
	ev := Event{Source: EventSourceBackfill, EventType: "backfill", Outcome: OutcomeApplied, OccurredAt: intNow}
	for range 2 {
		if err := store.AppendEvent(ctx, pool, ev); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPostgresStore_AppendEventSameIDAcrossSourcesIsNotDuplicate(t *testing.T) {
	store, pool := newIntStore(t)
	ctx := context.Background()
	for _, src := range []EventSource{EventSourceStripe, EventSourceApple} {
		ev := Event{Source: src, ExternalEventID: "same", EventType: "x", Outcome: OutcomeApplied, OccurredAt: intNow}
		if err := store.AppendEvent(ctx, pool, ev); err != nil {
			t.Fatalf("%s: %v", src, err)
		}
	}
}

func TestPostgresStore_StripeDueForReconcileSelectsOnlyLiveStripeGrantsInWindow(t *testing.T) {
	store, pool := newIntStore(t)
	ctx := context.Background()
	in := func(d time.Duration) *time.Time { return ptr(intNow.Add(d)) }
	seed := []Grant{
		intGrant("u1", SourceStripe, "due_soon", func(g *Grant) { g.PeriodEnd = in(24 * time.Hour) }),
		intGrant("u2", SourceStripe, "overdue_active", func(g *Grant) { g.PeriodEnd = in(-2 * time.Hour) }),
		intGrant("u3", SourceStripe, "grace", func(g *Grant) { g.Status = StatusGrace; g.PeriodEnd = in(time.Hour) }),
		intGrant("u4", SourceStripe, "too_far", func(g *Grant) { g.PeriodEnd = in(72 * time.Hour) }),
		intGrant("u5", SourceStripe, "expired", func(g *Grant) { g.Status = StatusExpired; g.PeriodEnd = in(time.Hour) }),
		intGrant("u6", SourceStripe, "revoked", func(g *Grant) { g.Status = StatusRevoked; g.PeriodEnd = in(time.Hour) }),
		intGrant("u7", SourceApple, "apple_due", func(g *Grant) { g.PeriodEnd = in(time.Hour) }),
		intGrant("u8", SourceStripeLifetime, "pi_1", func(g *Grant) { g.BillingInterval = IntervalLifetime; g.PeriodEnd = nil }),
	}
	for _, g := range seed {
		if _, err := store.Upsert(ctx, pool, g); err != nil {
			t.Fatal(err)
		}
	}
	got, err := store.StripeDueForReconcile(ctx, pool, intNow, 48*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, g := range got {
		ids[g.ExternalID] = true
	}
	want := map[string]bool{"due_soon": true, "overdue_active": true, "grace": true}
	if len(ids) != len(want) {
		t.Fatalf("got %v, want %v", ids, want)
	}
	for id := range want {
		if !ids[id] {
			t.Fatalf("missing %s in %v", id, ids)
		}
	}
}

func TestMigrations_UsersBillingColumnsEnforceUniqueness(t *testing.T) {
	_, pool := newIntStore(t)
	ctx := context.Background()
	pgtest.Truncate(t, pool, "users")
	const ins = `INSERT INTO users (user_id, push_enabled, digest_day, tier, last_active_at, last_active_at_epoch,
		stripe_customer_id, app_account_token)
		VALUES ($1, true, 0, 'Free', now(), 0, $2, $3)`
	token := "7b0f6a0e-5f0e-4c6e-9c1b-2d6f3f0a1b11"
	if _, err := pool.Exec(ctx, ins, "u1", "cus_1", token); err != nil {
		t.Fatalf("first insert: %v", err)
	}
	if _, err := pool.Exec(ctx, ins, "u2", "cus_1", "8b0f6a0e-5f0e-4c6e-9c1b-2d6f3f0a1b11"); err == nil {
		t.Fatal("duplicate stripe_customer_id accepted")
	}
	if _, err := pool.Exec(ctx, ins, "u3", "cus_3", token); err == nil {
		t.Fatal("duplicate app_account_token accepted")
	}
	if _, err := pool.Exec(ctx, `INSERT INTO users (user_id, push_enabled, digest_day, tier, last_active_at, last_active_at_epoch)
		VALUES ('u4', true, 0, 'Free', now(), 0), ('u5', true, 0, 'Free', now(), 0)`); err != nil {
		t.Fatalf("null billing columns must not collide: %v", err)
	}
}

func TestPostgresStore_UpsertNeverMovesAGrantToAnotherUser(t *testing.T) {
	store, pool := newIntStore(t)
	ctx := context.Background()
	if _, err := store.Upsert(ctx, pool, intGrant("u1", SourceStripe, "sub_1", nil)); err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	_, err = store.Upsert(ctx, tx, intGrant("u2", SourceStripe, "sub_1", func(g *Grant) { g.Status = StatusRevoked }))
	if !errors.Is(err, ErrGrantOwnedByOther) {
		t.Fatalf("err = %v, want ErrGrantOwnedByOther", err)
	}
	got, err := store.FindBySourceExternalID(ctx, tx, SourceStripe, "sub_1")
	if err != nil {
		t.Fatalf("enclosing tx was aborted: %v", err)
	}
	if got.UserID != "u1" || got.Status != StatusActive {
		t.Fatalf("owner's grant changed: %+v", got)
	}
}
