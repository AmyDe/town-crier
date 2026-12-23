//go:build integration

package entitlements

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AmyDe/town-crier/api-go/internal/platform/postgres/pgtest"
)

type serviceFixture struct {
	svc   *Service
	store *PostgresStore
	pool  *pgxpool.Pool
	logs  *bytes.Buffer
}

func newServiceFixture(t *testing.T) serviceFixture {
	t.Helper()
	store, pool := newIntStore(t)
	pgtest.Truncate(t, pool, "users")
	logs := &bytes.Buffer{}
	svc := NewService(pool, slog.New(slog.NewJSONHandler(logs, nil)), func() time.Time { return intNow })
	return serviceFixture{svc: svc, store: store, pool: pool, logs: logs}
}

var intEnd = intNow.Add(30 * 24 * time.Hour)

// seedPaidUser stores a users row that agrees with intGrant.
func (f serviceFixture) seedPaidUser(t *testing.T, userID string) {
	t.Helper()
	f.exec(t, `INSERT INTO users (user_id, push_enabled, digest_day, tier, last_active_at, last_active_at_epoch,
		subscription_expiry, subscription_product_id) VALUES ($1, true, 0, 'Pro', $2, 0, $3, 'pro_monthly')`,
		userID, intNow, intEnd)
}

func (f serviceFixture) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := f.pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func (f serviceFixture) usersRow(t *testing.T, userID string) string {
	t.Helper()
	var row string
	if err := f.pool.QueryRow(context.Background(),
		`SELECT ctid::text || xmin::text || row_to_json(u)::text FROM users u WHERE user_id = $1`, userID).Scan(&row); err != nil {
		t.Fatal(err)
	}
	return row
}

type storedEvent struct {
	UserID, Source, ExternalEventID, EventType, GrantExternalID, Outcome, Detail string
}

func (f serviceFixture) events(t *testing.T) []storedEvent {
	t.Helper()
	rows, err := f.pool.Query(context.Background(), `SELECT COALESCE(user_id, ''), source, COALESCE(external_event_id, ''),
		event_type, COALESCE(grant_external_id, ''), outcome, COALESCE(detail::text, '') FROM subscription_events ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []storedEvent
	for rows.Next() {
		var e storedEvent
		if err := rows.Scan(&e.UserID, &e.Source, &e.ExternalEventID, &e.EventType, &e.GrantExternalID, &e.Outcome, &e.Detail); err != nil {
			t.Fatal(err)
		}
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func (f serviceFixture) grant(t *testing.T, source Source, externalID string) Grant {
	t.Helper()
	g, err := f.store.FindBySourceExternalID(context.Background(), f.pool, source, externalID)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func setGrant(want Grant) func(*Grant) *Grant {
	return func(*Grant) *Grant { g := want; return &g }
}

func appleChange(externalID, eventID string, at time.Time, mutate func(*Grant)) Change {
	return Change{
		Source:     SourceApple,
		ExternalID: externalID,
		EventAt:    at,
		Mutate:     setGrant(intGrant("", SourceApple, "", mutate)),
		Event:      Event{Source: EventSourceApple, ExternalEventID: eventID, EventType: "DID_RENEW"},
	}
}

func TestService_ApplyWritesGrantAndEventAndLeavesUsersRowAlone(t *testing.T) {
	f := newServiceFixture(t)
	f.seedPaidUser(t, "u1")
	before := f.usersRow(t, "u1")

	res, err := f.svc.Apply(context.Background(), "u1", appleChange("otid-1", "n-1", intNow, nil))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(res.Outcomes, []Outcome{OutcomeApplied}) || len(res.MismatchedFields) != 0 {
		t.Fatalf("result = %+v", res)
	}
	g := f.grant(t, SourceApple, "otid-1")
	if g.UserID != "u1" || !g.LastEventAt.Equal(intNow) {
		t.Fatalf("grant = %+v", g)
	}
	events := f.events(t)
	if len(events) != 1 {
		t.Fatalf("events = %+v", events)
	}
	e := events[0]
	if e.UserID != "u1" || e.Source != "apple" || e.ExternalEventID != "n-1" || e.EventType != "DID_RENEW" ||
		e.GrantExternalID != "otid-1" || e.Outcome != "applied" {
		t.Fatalf("event = %+v", e)
	}
	if strings.Contains(e.Detail, "u1") || strings.Contains(e.Detail, "otid-1") || !strings.Contains(e.Detail, `"status": "active"`) {
		t.Fatalf("detail = %s", e.Detail)
	}
	if after := f.usersRow(t, "u1"); after != before {
		t.Fatalf("users row changed:\n%s\n%s", before, after)
	}
}

func TestService_DetailRecordsOldAndNewGrantState(t *testing.T) {
	f := newServiceFixture(t)
	f.seedPaidUser(t, "u1")
	ctx := context.Background()
	for _, c := range []Change{
		appleChange("otid-1", "n-1", intNow, nil),
		appleChange("otid-1", "n-2", intNow, func(g *Grant) { g.Status = StatusExpired; g.Tier = TierPersonal }),
	} {
		if _, err := f.svc.Apply(ctx, "u1", c); err != nil {
			t.Fatal(err)
		}
	}
	var detail map[string]map[string]string
	if err := json.Unmarshal([]byte(f.events(t)[1].Detail), &detail); err != nil {
		t.Fatal(err)
	}
	if detail["old"]["status"] != "active" || detail["old"]["tier"] != "Pro" || detail["new"]["status"] != "expired" ||
		detail["new"]["tier"] != "Personal" || detail["new"]["periodEnd"] != intEnd.Format(time.RFC3339Nano) {
		t.Fatalf("detail = %v", detail)
	}
}

func TestService_ApplyRollsEverythingBackOnFailure(t *testing.T) {
	f := newServiceFixture(t)
	f.seedPaidUser(t, "u1")

	_, err := f.svc.Apply(context.Background(), "u1",
		appleChange("otid-1", "n-1", intNow, nil),
		appleChange("otid-2", "n-2", intNow, func(g *Grant) { g.PeriodEnd = nil }))
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		t.Fatalf("err = %v, want a database error", err)
	}
	if strings.Contains(err.Error(), "otid") || strings.Contains(err.Error(), "u1") {
		t.Errorf("error embeds an id: %v", err)
	}
	var grants int
	if err := f.pool.QueryRow(context.Background(), `SELECT count(*) FROM subscription_grants`).Scan(&grants); err != nil {
		t.Fatal(err)
	}
	if grants != 0 || len(f.events(t)) != 0 {
		t.Fatalf("grants = %d, events = %+v", grants, f.events(t))
	}
}

func TestService_DuplicateEventChangesNothing(t *testing.T) {
	f := newServiceFixture(t)
	f.seedPaidUser(t, "u1")
	ctx := context.Background()
	if _, err := f.svc.Apply(ctx, "u1", appleChange("otid-1", "n-1", intNow, nil)); err != nil {
		t.Fatal(err)
	}
	f.exec(t, `UPDATE users SET tier = 'Personal'`)

	res, err := f.svc.Apply(ctx, "u1", appleChange("otid-1", "n-1", intNow.Add(time.Hour),
		func(g *Grant) { g.Status = StatusRevoked }))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(res.Outcomes, []Outcome{OutcomeDuplicate}) {
		t.Fatalf("result = %+v", res)
	}
	if g := f.grant(t, SourceApple, "otid-1"); g.Status != StatusActive {
		t.Fatalf("grant = %+v", g)
	}
	if events := f.events(t); len(events) != 1 {
		t.Fatalf("events = %+v", events)
	}
}

func TestService_StaleEventIsIgnoredButEqualTimeApplies(t *testing.T) {
	f := newServiceFixture(t)
	f.seedPaidUser(t, "u1")
	ctx := context.Background()
	apply := func(eventID string, at time.Time, status Status) Outcome {
		res, err := f.svc.Apply(ctx, "u1", appleChange("otid-1", eventID, at, func(g *Grant) { g.Status = status }))
		if err != nil {
			t.Fatal(err)
		}
		return res.Outcomes[0]
	}
	apply("n-1", intNow, StatusActive)

	if got := apply("n-2", intNow.Add(-time.Second), StatusRevoked); got != OutcomeIgnoredStale {
		t.Fatalf("earlier event outcome = %s", got)
	}
	if g := f.grant(t, SourceApple, "otid-1"); g.Status != StatusActive || !g.LastEventAt.Equal(intNow) {
		t.Fatalf("grant after stale = %+v", g)
	}
	if got := apply("n-3", intNow, StatusExpired); got != OutcomeApplied {
		t.Fatalf("equal-time outcome = %s", got)
	}
	if events := f.events(t); events[1].Outcome != "ignored_stale" {
		t.Fatalf("events = %+v", events)
	}
}

func TestService_KeepLastEventAt(t *testing.T) {
	f := newServiceFixture(t)
	f.seedPaidUser(t, "u1")
	ctx := context.Background()
	if _, err := f.svc.Apply(ctx, "u1", appleChange("otid-1", "n-1", intNow, nil)); err != nil {
		t.Fatal(err)
	}
	sweep := appleChange("otid-1", "", intNow.Add(48*time.Hour), func(g *Grant) { g.Status = StatusExpired })
	sweep.KeepLastEventAt = true
	if _, err := f.svc.Apply(ctx, "u1", sweep); err != nil {
		t.Fatal(err)
	}
	if g := f.grant(t, SourceApple, "otid-1"); g.Status != StatusExpired || !g.LastEventAt.Equal(intNow) {
		t.Fatalf("grant = %+v", g)
	}

	first := appleChange("otid-2", "", intNow, nil)
	first.KeepLastEventAt = true
	if _, err := f.svc.Apply(ctx, "u1", first); err != nil {
		t.Fatal(err)
	}
	if g := f.grant(t, SourceApple, "otid-2"); !g.LastEventAt.Equal(intNow) {
		t.Fatalf("new grant last_event_at = %v", g.LastEventAt)
	}
}

func TestService_AuditOnlyChangeLeavesGrantAlone(t *testing.T) {
	f := newServiceFixture(t)
	f.seedPaidUser(t, "u1")
	ctx := context.Background()
	if _, err := f.svc.Apply(ctx, "u1", appleChange("otid-1", "n-1", intNow, nil)); err != nil {
		t.Fatal(err)
	}
	audit := Change{
		Source: SourceApple, ExternalID: "otid-1", EventAt: intNow.Add(time.Hour),
		Event: Event{Source: EventSourceApple, ExternalEventID: "n-2", EventType: "PRICE_INCREASE"},
	}
	declined := audit
	declined.Mutate = func(*Grant) *Grant { return nil }
	declined.Event.ExternalEventID = "n-3"

	res, err := f.svc.Apply(ctx, "u1", audit, declined)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(res.Outcomes, []Outcome{OutcomeApplied, OutcomeApplied}) {
		t.Fatalf("result = %+v", res)
	}
	if g := f.grant(t, SourceApple, "otid-1"); !g.LastEventAt.Equal(intNow) {
		t.Fatalf("grant = %+v", g)
	}
	for _, e := range f.events(t)[1:] {
		if e.Detail != `{"grantChange": "none"}` {
			t.Fatalf("detail = %s", e.Detail)
		}
	}
}

func TestService_AnotherUsersGrantIsRejectedAndUntouched(t *testing.T) {
	f := newServiceFixture(t)
	f.seedPaidUser(t, "owner")
	f.seedPaidUser(t, "other")
	ctx := context.Background()
	if _, err := f.svc.Apply(ctx, "owner", appleChange("otid-1", "n-1", intNow, nil)); err != nil {
		t.Fatal(err)
	}
	res, err := f.svc.Apply(ctx, "other", appleChange("otid-1", "n-2", intNow.Add(time.Hour),
		func(g *Grant) { g.Status = StatusRevoked }))
	if err != nil {
		t.Fatal(err)
	}
	if res.Outcomes[0] != OutcomeRejected {
		t.Fatalf("result = %+v", res)
	}
	if g := f.grant(t, SourceApple, "otid-1"); g.UserID != "owner" || g.Status != StatusActive {
		t.Fatalf("grant = %+v", g)
	}
	if e := f.events(t)[1]; e.UserID != "other" || e.Outcome != "rejected" {
		t.Fatalf("event = %+v", e)
	}
}

func TestService_CallerRejectedChangeWritesOnlyTheEvent(t *testing.T) {
	f := newServiceFixture(t)
	f.seedPaidUser(t, "u1")
	c := appleChange("otid-1", "n-1", intNow, nil)
	c.Reject = true

	res, err := f.svc.Apply(context.Background(), "u1", c)
	if err != nil {
		t.Fatal(err)
	}
	if res.Outcomes[0] != OutcomeRejected {
		t.Fatalf("result = %+v", res)
	}
	_, err = f.store.FindBySourceExternalID(context.Background(), f.pool, SourceApple, "otid-1")
	if !errors.Is(err, ErrGrantNotFound) {
		t.Fatalf("err = %v, want ErrGrantNotFound", err)
	}
	if e := f.events(t)[0]; e.Outcome != "rejected" || e.UserID != "u1" {
		t.Fatalf("event = %+v", e)
	}
}

func TestService_BuilderSeesLockedCacheAndGrants(t *testing.T) {
	f := newServiceFixture(t)
	f.seedPaidUser(t, "u1")
	f.exec(t, `UPDATE users SET original_transaction_id = 'otid-1', subscription_auto_renew = true`)
	ctx := context.Background()
	if _, err := f.store.Upsert(ctx, f.pool, intGrant("u1", SourceApple, "otid-1", nil)); err != nil {
		t.Fatal(err)
	}

	_, err := f.svc.ApplyFunc(ctx, "u1", func(c Cache, grants []Grant) ([]Change, error) {
		if c.Tier != TierPro || c.LifetimeTier != TierFree || c.OriginalTransactionID != "otid-1" ||
			c.SubscriptionProductID != "pro_monthly" || c.SubscriptionAutoRenew == nil || !*c.SubscriptionAutoRenew ||
			c.SubscriptionExpiry == nil || !c.SubscriptionExpiry.Equal(intEnd) {
			t.Errorf("cache = %+v", c)
		}
		if len(grants) != 1 || grants[0].ExternalID != "otid-1" {
			t.Errorf("grants = %+v", grants)
		}
		return nil, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if events := f.events(t); len(events) != 0 {
		t.Fatalf("events = %+v", events)
	}

	boom := errors.New("boom")
	_, err = f.svc.ApplyFunc(ctx, "u1", func(Cache, []Grant) ([]Change, error) { return nil, boom })
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
}

func TestService_DifferenceWritesShadowMismatch(t *testing.T) {
	f := newServiceFixture(t)
	f.seedPaidUser(t, "u1")
	f.exec(t, `UPDATE users SET tier = 'Personal'`)
	before := f.usersRow(t, "u1")

	res, err := f.svc.Apply(context.Background(), "u1", appleChange("otid-secret", "n-1", intNow, nil))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(res.MismatchedFields, []string{"tier"}) {
		t.Fatalf("result = %+v", res)
	}
	events := f.events(t)
	if len(events) != 2 {
		t.Fatalf("events = %+v", events)
	}
	m := events[1]
	if m.UserID != "u1" || m.Source != "apple" || m.EventType != "shadow_compare" || m.ExternalEventID != "" ||
		m.GrantExternalID != "" || m.Outcome != "shadow_mismatch" {
		t.Fatalf("mismatch event = %+v", m)
	}
	var detail struct {
		Old, New struct{ Tier, AccessEnd string }
		Fields   []string
	}
	if err := json.Unmarshal([]byte(m.Detail), &detail); err != nil {
		t.Fatal(err)
	}
	if detail.Old.Tier != "Personal" || detail.New.Tier != "Pro" || detail.Old.AccessEnd == "" || !slices.Equal(detail.Fields, []string{"tier"}) {
		t.Fatalf("detail = %s", m.Detail)
	}
	logged := f.logs.String()
	if !strings.Contains(logged, "subscription ledger shadow mismatch") || !strings.Contains(logged, `"level":"WARN"`) {
		t.Fatalf("log = %s", logged)
	}
	if strings.Contains(logged, "u1") || strings.Contains(logged, "otid-secret") {
		t.Fatalf("log embeds an id: %s", logged)
	}
	if after := f.usersRow(t, "u1"); after != before {
		t.Fatal("users row changed")
	}
}

func TestService_MissingUserWritesNothing(t *testing.T) {
	f := newServiceFixture(t)
	_, err := f.svc.Apply(context.Background(), "gone", appleChange("otid-1", "n-1", intNow, nil))
	if !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("err = %v, want ErrUserNotFound", err)
	}
	var grants int
	if err := f.pool.QueryRow(context.Background(), `SELECT count(*) FROM subscription_grants`).Scan(&grants); err != nil {
		t.Fatal(err)
	}
	if grants != 0 || len(f.events(t)) != 0 {
		t.Fatalf("grants = %d, events = %d", grants, len(f.events(t)))
	}
}

func TestService_RecordAppendsAnEventWithoutAUser(t *testing.T) {
	f := newServiceFixture(t)
	ctx := context.Background()
	e := Event{UserID: "ignored", Source: EventSourceApple, ExternalEventID: "n-1", EventType: "SUBSCRIBED", Outcome: OutcomeNoUser}

	got, err := f.svc.Record(ctx, e)
	if err != nil || got != OutcomeNoUser {
		t.Fatalf("Record = %s, %v", got, err)
	}
	got, err = f.svc.Record(ctx, e)
	if err != nil || got != OutcomeDuplicate {
		t.Fatalf("second Record = %s, %v", got, err)
	}
	events := f.events(t)
	if len(events) != 1 || events[0].UserID != "" || events[0].Outcome != "no_user" {
		t.Fatalf("events = %+v", events)
	}
	if _, err := f.svc.Record(ctx, Event{Source: EventSourceApple, EventType: "x", Outcome: OutcomeApplied}); err == nil {
		t.Fatal("Record accepted an applied outcome")
	}
}

func TestService_Owner(t *testing.T) {
	f := newServiceFixture(t)
	ctx := context.Background()
	if _, err := f.store.Upsert(ctx, f.pool, intGrant("u1", SourceAppleLifetime, "otid-1", func(g *Grant) {
		g.BillingInterval = IntervalLifetime
		g.PeriodEnd = nil
	})); err != nil {
		t.Fatal(err)
	}
	got, err := f.svc.Owner(ctx, "otid-1", SourceApple, SourceAppleLifetime)
	if err != nil || got != "u1" {
		t.Fatalf("Owner = %q, %v", got, err)
	}
	if _, err := f.svc.Owner(ctx, "otid-1", SourceApple); !errors.Is(err, ErrGrantNotFound) {
		t.Fatalf("err = %v, want ErrGrantNotFound", err)
	}
}

func TestService_Record_IgnoredEventWithoutAUser(t *testing.T) {
	f := newServiceFixture(t)
	event := Event{Source: EventSourceStripe, ExternalEventID: "evt_1", EventType: "invoice.paid", Outcome: OutcomeIgnored}

	got, err := f.svc.Record(context.Background(), event)
	if err != nil || got != OutcomeIgnored {
		t.Fatalf("Record = %q, %v, want ignored", got, err)
	}
	seen, err := f.store.EventExists(context.Background(), f.pool, EventSourceStripe, "evt_1")
	if err != nil || !seen {
		t.Fatalf("EventExists = %v, %v", seen, err)
	}
}
