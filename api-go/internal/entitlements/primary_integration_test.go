//go:build integration

package entitlements

import (
	"context"
	"errors"
	"testing"
	"time"
)

func (f serviceFixture) access(t *testing.T, userID string) (tier string, expiry *time.Time, version int) {
	t.Helper()
	if err := f.pool.QueryRow(context.Background(),
		`SELECT tier, subscription_expiry, version FROM users WHERE user_id = $1`, userID).Scan(&tier, &expiry, &version); err != nil {
		t.Fatal(err)
	}
	return tier, expiry, version
}

func (f serviceFixture) count(t *testing.T, table string) int {
	t.Helper()
	var n int
	if err := f.pool.QueryRow(context.Background(), `SELECT count(*) FROM `+table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (f serviceFixture) seedFreeUser(t *testing.T, userID string) {
	t.Helper()
	f.exec(t, `INSERT INTO users (user_id, push_enabled, digest_day, tier, last_active_at, last_active_at_epoch)
		VALUES ($1, true, 0, 'Free', $2, 0)`, userID, intNow)
}

func proChange(externalID, eventID string) Change {
	return Change{
		Source: SourceApple, ExternalID: externalID, EventAt: intNow,
		Mutate: func(*Grant) *Grant {
			end := intEnd
			return &Grant{Tier: TierPro, ProductID: "pro_monthly", BillingInterval: IntervalMonth, Status: StatusActive, PeriodEnd: &end}
		},
		Event: Event{Source: EventSourceApple, EventType: "DID_RENEW", ExternalEventID: eventID},
	}
}

func builds(changes ...Change) Builder {
	return func(Cache, []Grant) ([]Change, error) { return changes, nil }
}

func TestWrite_CommitsGrantEventAndCacheTogether(t *testing.T) {
	f := newServiceFixture(t)
	f.seedFreeUser(t, "u1")

	res, err := f.svc.Write(context.Background(), "u1", builds(proChange("o1", "e1")))
	if err != nil {
		t.Fatal(err)
	}
	tier, expiry, version := f.access(t, "u1")
	if tier != "Pro" || expiry == nil || !expiry.Equal(intEnd) || version != 1 {
		t.Errorf("row = %s %v v%d", tier, expiry, version)
	}
	if res.Before.Tier != TierFree || res.After.Tier != TierPro || len(res.Grants) != 1 {
		t.Errorf("result = %+v", res)
	}
	events := f.events(t)
	if len(events) != 1 || events[0].Outcome != "applied" {
		t.Errorf("events = %+v", events)
	}

	res, err = f.svc.Write(context.Background(), "u1", builds(proChange("o1", "e1")))
	if err != nil {
		t.Fatal(err)
	}
	if res.Outcomes[0] != OutcomeDuplicate || res.After.Tier != TierPro || f.count(t, "subscription_events") != 1 {
		t.Errorf("duplicate = %+v", res)
	}
}

func TestWrite_RollsBackEverythingWhenTheCacheWriteFails(t *testing.T) {
	f := newServiceFixture(t)
	f.seedFreeUser(t, "u1")
	f.seedFreeUser(t, "u2")
	f.exec(t, `UPDATE users SET original_transaction_id = 'o1' WHERE user_id = 'u2'`)
	before := f.usersRow(t, "u1")

	_, err := f.svc.Write(context.Background(), "u1", builds(proChange("o1", "e1")))
	if !errors.Is(err, ErrTransactionClaimed) {
		t.Fatalf("err = %v, want ErrTransactionClaimed", err)
	}
	if f.usersRow(t, "u1") != before || f.count(t, "subscription_grants") != 0 || f.count(t, "subscription_events") != 0 {
		t.Error("a failed write left something behind")
	}
}

func TestWrite_MustOwnAbortsOnAnotherUsersGrant(t *testing.T) {
	f := newServiceFixture(t)
	f.seedFreeUser(t, "u1")
	f.seedFreeUser(t, "u2")
	if _, err := f.svc.Write(context.Background(), "u2", builds(proChange("o1", "e1"))); err != nil {
		t.Fatal(err)
	}
	c := proChange("o1", "")
	c.MustOwn = true
	if _, err := f.svc.Write(context.Background(), "u1", builds(c)); !errors.Is(err, ErrGrantOwnedByOther) {
		t.Fatalf("err = %v", err)
	}
	if f.count(t, "subscription_events") != 1 {
		t.Error("an aborted write recorded an event")
	}
}

func seederFor(changes ...Change) Seeder {
	return func(context.Context, string) (func(Cache) []Change, error) {
		return func(Cache) []Change { return changes }, nil
	}
}

func TestWrite_SeedsAccessTheLedgerDoesNotHold(t *testing.T) {
	f := newServiceFixture(t)
	f.seedPaidUser(t, "u1")
	seed := proChange("seeded", "")
	seed.EventAt = time.Unix(0, 0)
	seed.Event = Event{Source: EventSourceBackfill, EventType: "seed"}
	svc := NewService(f.pool, f.svc.logger, f.svc.now, WithSeeder(seederFor(seed)))

	admin := Change{Source: SourceAdmin, ExternalID: "a1", EventAt: intNow,
		Mutate: func(*Grant) *Grant {
			end := intEnd
			return &Grant{Tier: TierPersonal, Status: StatusActive, PeriodEnd: &end}
		},
		Event: Event{Source: EventSourceAdmin, EventType: "grant"}}
	res, err := svc.Write(context.Background(), "u1", builds(admin))
	if err != nil {
		t.Fatal(err)
	}
	if res.After.Tier != TierPro || f.count(t, "subscription_grants") != 2 {
		t.Errorf("after = %+v", res.After)
	}
}

func TestRefresh(t *testing.T) {
	f := newServiceFixture(t)
	f.seedPaidUser(t, "u1")
	before := f.usersRow(t, "u1")
	if _, err := f.svc.Refresh(context.Background(), "u1"); !errors.Is(err, ErrNoGrants) {
		t.Fatalf("err = %v, want ErrNoGrants", err)
	}
	if f.usersRow(t, "u1") != before {
		t.Error("refresh without grants changed the row")
	}

	past, later := intNow.Add(-time.Hour), intEnd
	f.exec(t, `UPDATE users SET subscription_expiry = $1 WHERE user_id = 'u1'`, past)
	for _, g := range []Grant{
		{UserID: "u1", Source: SourceApple, ExternalID: "o1", Tier: TierPro, BillingInterval: IntervalMonth, Status: StatusActive, PeriodEnd: &past, LastEventAt: past},
		{UserID: "u1", Source: SourceOfferCode, ExternalID: "c:u1", Tier: TierPersonal, Status: StatusActive, PeriodEnd: &later, LastEventAt: past},
	} {
		if _, err := f.store.Upsert(context.Background(), f.pool, g); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.svc.Refresh(context.Background(), "u1"); err != nil {
		t.Fatal(err)
	}
	if tier, expiry, _ := f.access(t, "u1"); tier != "Personal" || expiry == nil || !expiry.Equal(later) {
		t.Errorf("row = %s %v", tier, expiry)
	}
}
