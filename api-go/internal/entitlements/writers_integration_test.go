//go:build integration

package entitlements_test

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AmyDe/town-crier/api-go/internal/admin"
	"github.com/AmyDe/town-crier/api-go/internal/auth"
	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/offercodes"
	"github.com/AmyDe/town-crier/api-go/internal/platform/postgres/pgtest"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptions"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptionsweep"
)

const (
	bundleID = "uk.towncrierapp.mobile"
	codeID   = "ABCDEFGHJKMN"
)

var writerNow = time.Date(2026, 6, 13, 12, 0, 0, 0, time.UTC)

type verifierFake map[string]string

func (v verifierFake) VerifyAndDecode(signed string) (string, error) { return v[signed], nil }

type writers struct {
	t        *testing.T
	pool     *pgxpool.Pool
	profiles *profiles.PostgresStore
	admins   *profiles.PostgresAdminStore
	codes    *offercodes.PostgresStore
	verifier verifierFake
	mux      *http.ServeMux
	sweep    *subscriptionsweep.Handler
	now      time.Time
	uuids    int
}

func newWriters(t *testing.T, pool *pgxpool.Pool, ledgerOn bool) *writers {
	t.Helper()
	pgtest.Truncate(t, pool, "users", "subscription_grants", "subscription_events",
		"offer_codes", "offer_code_redemptions", "apple_notifications")
	logger := slog.New(slog.DiscardHandler)
	w := &writers{
		t: t, pool: pool, now: writerNow, verifier: verifierFake{}, mux: http.NewServeMux(),
		profiles: profiles.NewPostgresStore(pool),
		admins:   profiles.NewPostgresAdminStore(pool),
		codes:    offercodes.NewPostgresStore(pool, logger),
	}
	clock := func() time.Time { return w.now }
	var shadow *entitlements.Shadow
	if ledgerOn {
		shadow = entitlements.NewShadow(entitlements.NewService(pool, logger, clock), logger)
	}
	auth0 := profiles.NoOpAuth0Client{}
	subscriptions.Routes(w.mux, w.verifier, w.profiles, w.admins, auth0,
		subscriptions.NewPostgresNotificationStore(pool, clock), bundleID, []string{"Production"}, nil, clock, logger,
		subscriptions.WithShadow(shadow))
	offercodes.Routes(w.mux, w.codes, w.profiles, auth0, nil, clock, logger, offercodes.WithShadow(shadow))
	admin.Routes(w.mux, "k", w.admins, nil, nil, nil, nil, auth0, nil, w.codes, offercodes.NewRandomGenerator(), clock, logger,
		admin.WithShadow(shadow))
	w.sweep = subscriptionsweep.New(w.admins, w.admins, auth0, nil, logger, clock, subscriptionsweep.WithShadow(shadow))
	return w
}

func (w *writers) seed(userID string, edit ...func(*profiles.UserProfile)) {
	w.t.Helper()
	p, err := profiles.NewProfile(userID, userID+"@example.com", writerNow)
	if err != nil {
		w.t.Fatal(err)
	}
	for _, e := range edit {
		e(p)
	}
	if err := w.profiles.Save(context.Background(), p); err != nil {
		w.t.Fatal(err)
	}
}

func appStore(otid string, end time.Time) func(*profiles.UserProfile) {
	return func(p *profiles.UserProfile) {
		p.LinkOriginalTransactionID(otid)
		p.ActivateAppStoreSubscription(profiles.TierPro, end, subscriptions.ProductProMonthly, false)
	}
}

func (w *writers) seedCode(maxRedemptions int) {
	w.t.Helper()
	c, err := offercodes.NewOfferCode(codeID, profiles.TierPro, 30, "campaign", maxRedemptions, writerNow)
	if err != nil {
		w.t.Fatal(err)
	}
	if err := w.codes.Save(context.Background(), c); err != nil {
		w.t.Fatal(err)
	}
}

func (w *writers) serve(userID, method, path, body string) {
	w.t.Helper()
	req := httptest.NewRequestWithContext(auth.WithSubject(context.Background(), userID), method, path, strings.NewReader(body))
	req.Header.Set("X-Admin-Key", "k")
	rec := httptest.NewRecorder()
	w.mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		w.t.Fatalf("%s %s = %d %s", method, path, rec.Code, rec.Body)
	}
}

func (w *writers) signTxn(name, otid string, end time.Time) {
	w.verifier[name] = fmt.Sprintf(`{"transactionId":"t","originalTransactionId":%q,"productId":%q,"bundleId":%q,"purchaseDate":1,"expiresDate":%d,"environment":"Production","signedDate":%d}`,
		otid, subscriptions.ProductProMonthly, bundleID, end.UnixMilli(), w.now.UnixMilli())
}

func (w *writers) notify(notifType, otid string, end, signed time.Time) {
	w.t.Helper()
	w.uuids++
	w.signTxn("INNER", otid, end)
	w.verifier["a.b.c"] = fmt.Sprintf(`{"notificationType":%q,"notificationUUID":"n%d","signedDate":%d,"data":{"signedTransactionInfo":"INNER"}}`,
		notifType, w.uuids, signed.UnixMilli())
	w.serve("", http.MethodPost, "/v1/webhooks/appstore", `{"signedPayload":"a.b.c"}`)
}

func (w *writers) enterGrace(otid string, end, graceEnd, signed time.Time) {
	w.t.Helper()
	w.signTxn("INNER", otid, end)
	w.verifier["RENEWAL"] = fmt.Sprintf(`{"autoRenewStatus":1,"gracePeriodExpiresDate":%d}`, graceEnd.UnixMilli())
	w.verifier["a.b.c"] = fmt.Sprintf(`{"notificationType":"DID_FAIL_TO_RENEW","subtype":"GRACE_PERIOD","notificationUUID":"grace","signedDate":%d,"data":{"signedTransactionInfo":"INNER","signedRenewalInfo":"RENEWAL"}}`,
		signed.UnixMilli())
	w.serve("", http.MethodPost, "/v1/webhooks/appstore", `{"signedPayload":"a.b.c"}`)
}

func (w *writers) verify(userID string, names ...string) {
	w.t.Helper()
	w.serve(userID, http.MethodPost, "/v1/subscriptions/verify", `{"signedTransactions":["`+strings.Join(names, `","`)+`"]}`)
}

func (w *writers) redeem() {
	w.t.Helper()
	w.serve("u1", http.MethodPost, "/v1/offer-codes/redeem", `{"code":"`+codeID+`"}`)
}

func (w *writers) adminGrant(userID, tier string) {
	w.t.Helper()
	w.serve("", http.MethodPut, "/v1/admin/subscriptions", `{"email":"`+userID+`@example.com","tier":"`+tier+`"}`)
}

func (w *writers) runSweep() {
	w.t.Helper()
	if _, err := w.sweep.Run(context.Background()); err != nil {
		w.t.Fatal(err)
	}
}

func (w *writers) column(sql string) []string {
	w.t.Helper()
	rows, err := w.pool.Query(context.Background(), sql)
	if err != nil {
		w.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			w.t.Fatal(err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		w.t.Fatal(err)
	}
	return out
}

func (w *writers) users() []string {
	return w.column(`SELECT (to_jsonb(u) - 'created_at' - 'app_account_token')::text FROM users u ORDER BY user_id`)
}

func (w *writers) grants() []string {
	return w.column(`SELECT concat_ws(' ', user_id, source, CASE source WHEN 'admin' THEN '-' ELSE external_id END,
		tier, status, coalesce(revoke_reason, '-')) FROM subscription_grants ORDER BY id`)
}

func (w *writers) events() []string {
	return w.column(`SELECT concat_ws(' ', source, event_type, outcome) FROM subscription_events ORDER BY id`)
}

func requireRows(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s = %q\nwant %q", what, got, want)
	}
}

func TestIntegration_Writers_ShadowLeavesUsersRowsAsTheyWere(t *testing.T) {
	pool := pgtest.New(t)
	end := writerNow.AddDate(0, 1, 0)
	for _, tc := range []struct {
		name   string
		act    func(w *writers)
		grants []string
		events []string
	}{
		{
			name: "webhook",
			act: func(w *writers) {
				w.seed("u1", appStore("otid", writerNow.Add(time.Hour)))
				w.notify("DID_RENEW", "otid", end, writerNow)
			},
			grants: []string{"u1 apple otid Pro active -"},
			events: []string{"apple DID_RENEW applied"},
		},
		{
			name: "verify",
			act: func(w *writers) {
				w.seed("u1")
				w.signTxn("PRO", "otid", end)
				w.verify("u1", "PRO")
			},
			grants: []string{"u1 apple otid Pro active -"},
			events: []string{"apple verify applied"},
		},
		{
			name: "redeem then heal",
			act: func(w *writers) {
				w.seed("u1")
				w.seedCode(1)
				w.redeem()
				w.redeem()
			},
			grants: []string{"u1 offer_code " + codeID + ":u1 Pro active -"},
			events: []string{"offer_code redeem applied", "offer_code heal applied"},
		},
		{
			name: "admin",
			act: func(w *writers) {
				w.seed("u1")
				w.adminGrant("u1", "Pro")
				w.now = w.now.Add(time.Minute)
				w.adminGrant("u1", "Personal")
			},
			grants: []string{"u1 admin - Pro revoked admin", "u1 admin - Personal active -"},
			events: []string{"admin grant applied", "admin grant applied", "admin grant applied"},
		},
		{
			name: "sweep",
			act: func(w *writers) {
				w.seed("u1")
				w.seedCode(1)
				w.redeem()
				w.now = w.now.AddDate(0, 2, 0)
				w.runSweep()
			},
			grants: []string{"u1 offer_code " + codeID + ":u1 Pro expired -"},
			events: []string{"offer_code redeem applied", "reconcile subscription_sweep applied"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			off := newWriters(t, pool, false)
			tc.act(off)
			want := off.users()
			if got := off.events(); len(got) != 0 {
				t.Fatalf("ledger off wrote %v", got)
			}

			on := newWriters(t, pool, true)
			tc.act(on)

			requireRows(t, "users", on.users(), want...)
			requireRows(t, "grants", on.grants(), tc.grants...)
			requireRows(t, "events", on.events(), tc.events...)
		})
	}
}

func TestIntegration_Writers_DifferenceFromTheUsersRowIsRecorded(t *testing.T) {
	w := newWriters(t, pgtest.New(t), true)
	end := writerNow.AddDate(0, 1, 0)
	w.seed("u1", appStore("otid", end))
	w.notify("DID_RENEW", "otid", end, writerNow)

	w.adminGrant("u1", "Free")

	requireRows(t, "grants", w.grants(), "u1 apple otid Pro active -")
	requireRows(t, "events", w.events(), "apple DID_RENEW applied", "admin grant_free applied", "admin shadow_compare shadow_mismatch")
}

func TestIntegration_Writers_OlderNotificationIsStale(t *testing.T) {
	w := newWriters(t, pgtest.New(t), true)
	end := writerNow.AddDate(0, 1, 0)
	w.seed("u1", appStore("otid", end))
	w.notify("DID_RENEW", "otid", end, writerNow)

	w.notify("EXPIRED", "otid", end, writerNow.Add(-time.Hour))

	requireRows(t, "grants", w.grants(), "u1 apple otid Pro active -")
	if got := w.events(); len(got) < 2 || got[1] != "apple EXPIRED ignored_stale" {
		t.Errorf("events = %q", got)
	}
}

func TestIntegration_Writers_RefundChangesOnlyItsOwnGrant(t *testing.T) {
	w := newWriters(t, pgtest.New(t), true)
	w.seed("u1", func(p *profiles.UserProfile) { p.LinkOriginalTransactionID("old") })
	w.seedCode(1)
	w.notify("DID_RENEW", "old", writerNow.Add(time.Hour), writerNow.Add(-time.Hour))
	w.now = w.now.Add(2 * time.Hour)
	w.redeem()

	w.notify("REFUND", "old", writerNow.Add(time.Hour), w.now)

	requireRows(t, "grants", w.grants(), "u1 apple old Pro revoked refund", "u1 offer_code "+codeID+":u1 Pro active -")
}

func TestIntegration_Writers_VerifyCannotTakeAnotherUsersGrant(t *testing.T) {
	w := newWriters(t, pgtest.New(t), true)
	end := writerNow.AddDate(0, 1, 0)
	w.seed("owner", appStore("theirs", end))
	w.seed("u1")
	w.signTxn("THEIRS", "theirs", end)
	w.verify("owner", "THEIRS")
	before := w.column(`SELECT row_to_json(g)::text FROM subscription_grants g`)
	w.signTxn("MINE", "mine", end.Add(time.Hour))
	w.signTxn("OLD_THEIRS", "theirs", writerNow.Add(-time.Hour))

	w.verify("u1", "MINE", "OLD_THEIRS")

	requireRows(t, "owner grant", w.column(`SELECT row_to_json(g)::text FROM subscription_grants g WHERE user_id = 'owner'`), before...)
	requireRows(t, "events", w.events(), "apple verify applied", "apple verify applied", "apple verify rejected")
}

func TestIntegration_Writers_DelayedRenewalAppliesAfterASweep(t *testing.T) {
	w := newWriters(t, pgtest.New(t), true)
	end := writerNow.Add(time.Hour)
	w.seed("u1", appStore("otid", end))
	w.notify("DID_RENEW", "otid", end, writerNow)
	w.now = writerNow.Add(3 * time.Hour)
	w.runSweep()
	requireRows(t, "swept", w.grants(), "u1 apple otid Pro expired -")

	w.notify("DID_RENEW", "otid", writerNow.AddDate(0, 1, 0), end)

	requireRows(t, "grants", w.grants(), "u1 apple otid Pro active -")
}

func TestIntegration_Writers_GracePeriodEndMatchesTheUsersRow(t *testing.T) {
	w := newWriters(t, pgtest.New(t), true)
	end := writerNow.Add(time.Hour)
	graceEnd := writerNow.AddDate(0, 0, 16)
	w.seed("u1", appStore("otid", end))
	w.notify("DID_RENEW", "otid", end, writerNow)

	w.enterGrace("otid", end, graceEnd, writerNow.Add(time.Minute))

	requireRows(t, "grace ends", w.column(`SELECT concat_ws(' ', u.grace_period_expiry = g.grace_until,
		extract(epoch FROM g.grace_until)::bigint) FROM users u JOIN subscription_grants g USING (user_id)`),
		fmt.Sprintf("t %d", graceEnd.Unix()))
	requireRows(t, "events", w.events(), "apple DID_RENEW applied", "apple DID_FAIL_TO_RENEW applied")
}

func TestIntegration_Writers_VerifyDuringGraceKeepsAccess(t *testing.T) {
	w := newWriters(t, pgtest.New(t), true)
	end := writerNow.Add(time.Hour)
	graceEnd := writerNow.AddDate(0, 0, 16)
	w.seed("u1", appStore("otid", end))
	w.notify("DID_RENEW", "otid", end, writerNow)
	w.enterGrace("otid", end, graceEnd, writerNow.Add(time.Minute))
	w.now = writerNow.Add(2 * time.Hour)
	w.signTxn("LAPSED", "otid", end)

	w.verify("u1", "LAPSED")

	requireRows(t, "access", w.column(`SELECT concat_ws(' ', u.tier, g.status, u.grace_period_expiry = g.grace_until,
		extract(epoch FROM g.grace_until)::bigint) FROM users u JOIN subscription_grants g USING (user_id)`),
		fmt.Sprintf("Pro grace t %d", graceEnd.Unix()))
	requireRows(t, "events", w.events(), "apple DID_RENEW applied", "apple DID_FAIL_TO_RENEW applied", "apple verify applied")
}
