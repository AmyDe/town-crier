//go:build integration

package ledgerbackfill

import (
	"context"
	"log/slog"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/offercodes"
	"github.com/AmyDe/town-crier/api-go/internal/platform/postgres/pgtest"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptions"
)

type backfillFixture struct {
	t        *testing.T
	pool     *pgxpool.Pool
	profiles *profiles.PostgresStore
	codes    *offercodes.PostgresStore
	service  *entitlements.Service
	runner   *Runner
}

func newBackfillFixture(t *testing.T) backfillFixture {
	t.Helper()
	pool := pgtest.New(t)
	pgtest.Truncate(t, pool, "users", "subscription_grants", "subscription_events", "offer_codes", "offer_code_redemptions")
	logger := slog.New(slog.DiscardHandler)
	clock := func() time.Time { return now }
	f := backfillFixture{
		t: t, pool: pool,
		profiles: profiles.NewPostgresStore(pool),
		codes:    offercodes.NewPostgresStore(pool, logger),
		service:  entitlements.NewService(pool, logger, clock),
	}
	f.runner = New(NewPostgresCandidates(pool), f.codes, f.service, logger, clock)
	return f
}

func (f backfillFixture) seed(userID string, edit func(*profiles.UserProfile)) {
	f.t.Helper()
	p, err := profiles.NewProfile(userID, "", now)
	if err != nil {
		f.t.Fatal(err)
	}
	edit(p)
	if err := f.profiles.Save(context.Background(), p); err != nil {
		f.t.Fatal(err)
	}
}

func (f backfillFixture) update(userID string, edit func(*profiles.UserProfile)) {
	f.t.Helper()
	p, err := f.profiles.Get(context.Background(), userID)
	if err != nil {
		f.t.Fatal(err)
	}
	edit(p)
	if err := f.profiles.Save(context.Background(), p); err != nil {
		f.t.Fatal(err)
	}
}

func (f backfillFixture) run() {
	f.t.Helper()
	if _, _, err := f.runner.Run(context.Background()); err != nil {
		f.t.Fatal(err)
	}
}

func (f backfillFixture) column(sql string) []string {
	f.t.Helper()
	rows, err := f.pool.Query(context.Background(), sql)
	if err != nil {
		f.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			f.t.Fatal(err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		f.t.Fatal(err)
	}
	return out
}

func (f backfillFixture) grants() []string {
	return f.column(`SELECT concat_ws(' ', user_id, source, external_id, tier, status) FROM subscription_grants
		ORDER BY user_id, source, external_id`)
}

func (f backfillFixture) grantValues() []string {
	return f.column(`SELECT (to_jsonb(g) - 'updated_at')::text FROM subscription_grants g ORDER BY id`)
}

func (f backfillFixture) users() []string {
	return f.column(`SELECT xmin::text || row_to_json(u)::text FROM users u ORDER BY user_id`)
}

func requireRows(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s = %q\nwant %q", what, got, want)
	}
}

func TestIntegration_Backfill_EveryClassTwice(t *testing.T) {
	f := newBackfillFixture(t)
	ctx := context.Background()
	code, err := offercodes.NewOfferCode("ABCDEFGHJKMN", profiles.TierPro, 30, "campaign", 2, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.codes.Save(ctx, code); err != nil {
		t.Fatal(err)
	}
	end := now.AddDate(0, 1, 0)
	f.seed("apple", func(p *profiles.UserProfile) {
		p.LinkOriginalTransactionID("otid")
		p.ActivateAppStoreSubscription(profiles.TierPro, end, subscriptions.ProductProAnnual, false)
	})
	f.seed("admin", func(p *profiles.UserProfile) { p.ActivateSubscription(profiles.TierPro, profiles.AdminGrantExpiry) })
	f.seed("life", func(p *profiles.UserProfile) { p.GrantLifetime(profiles.TierPro, "life-otid", now) })
	f.seed("free", func(*profiles.UserProfile) {})
	redeemedAt := now.AddDate(0, 0, -1)
	for _, user := range []string{"code-a", "code-b"} {
		if err := f.codes.RedeemWithCAS(ctx, code.Code, user, redeemedAt); err != nil {
			t.Fatal(err)
		}
		f.seed(user, func(p *profiles.UserProfile) { p.ActivateSubscription(profiles.TierPro, redeemedAt.AddDate(0, 0, 30)) })
	}
	users := f.users()

	f.run()
	want := []string{
		"admin admin backfill:admin Pro active",
		"apple apple otid Pro active",
		"code-a offer_code ABCDEFGHJKMN:code-a Pro active",
		"code-b offer_code ABCDEFGHJKMN:code-b Pro active",
		"life apple_lifetime life-otid Pro active",
	}
	requireRows(t, "grants", f.grants(), want...)
	values := f.grantValues()
	f.run()

	requireRows(t, "grants after re-run", f.grantValues(), values...)
	requireRows(t, "events",
		f.column(`SELECT concat_ws(' ', source, outcome, count(*)) FROM subscription_events GROUP BY source, outcome`),
		"backfill applied 10")
	requireRows(t, "users", f.users(), users...)
}

func TestIntegration_Backfill_LiveEventWinsAndOwnRowsRefresh(t *testing.T) {
	f := newBackfillFixture(t)
	end := now.AddDate(0, 1, 0)
	for _, user := range []string{"live", "own"} {
		f.seed(user, func(p *profiles.UserProfile) {
			p.LinkOriginalTransactionID("otid-" + user)
			p.ActivateAppStoreSubscription(profiles.TierPro, end, subscriptions.ProductProMonthly, false)
		})
	}
	f.run()
	_, err := f.service.Apply(context.Background(), "live", entitlements.Change{
		Source: entitlements.SourceApple, ExternalID: "otid-live", EventAt: now,
		Mutate: func(g *entitlements.Grant) *entitlements.Grant { g.Status = entitlements.StatusRevoked; return g },
		Event:  entitlements.Event{Source: entitlements.EventSourceApple, EventType: "REFUND"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, user := range []string{"live", "own"} {
		f.update(user, func(p *profiles.UserProfile) {
			p.ActivateAppStoreSubscription(profiles.TierPersonal, end, subscriptions.ProductPersonalMonthly, false)
		})
	}

	f.run()

	requireRows(t, "grants", f.grants(), "live apple otid-live Pro revoked", "own apple otid-own Personal active")
	requireRows(t, "stale",
		f.column(`SELECT user_id FROM subscription_events WHERE source = 'backfill' AND outcome = 'ignored_stale'`), "live")
}

func TestIntegration_Backfill_SlotClassChange(t *testing.T) {
	f := newBackfillFixture(t)
	f.seed("switch", func(p *profiles.UserProfile) { p.ActivateSubscription(profiles.TierPro, profiles.AdminGrantExpiry) })
	f.seed("removed", func(p *profiles.UserProfile) { p.ActivateSubscription(profiles.TierPro, profiles.AdminGrantExpiry) })
	f.run()
	f.update("switch", func(p *profiles.UserProfile) {
		p.LinkOriginalTransactionID("otid")
		p.ActivateAppStoreSubscription(profiles.TierPro, now.AddDate(0, 1, 0), subscriptions.ProductProMonthly, false)
	})
	f.update("removed", func(p *profiles.UserProfile) { p.ExpireSubscription() })

	f.run()

	requireRows(t, "grants", f.grants(),
		"removed admin backfill:removed Pro expired",
		"switch admin backfill:switch Pro expired",
		"switch apple otid Pro active")
}
