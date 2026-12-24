package ledgerbackfill

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/offercodes"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptions"
)

var (
	now    = time.Date(2026, 6, 13, 12, 0, 0, 0, time.UTC)
	future = now.AddDate(0, 1, 0)
	past   = now.AddDate(0, -1, 0)
)

type fakeCandidates struct {
	ids []string
	err error
}

func (f fakeCandidates) Candidates(context.Context, time.Time) ([]string, error) { return f.ids, f.err }

type fakeRedemptions struct {
	byUser map[string][]offercodes.RedeemedOfferCode
	errFor string
}

func (f fakeRedemptions) RedeemedByUserID(_ context.Context, userID string) ([]offercodes.RedeemedOfferCode, error) {
	if userID == f.errFor {
		return nil, fmt.Errorf("query redemptions for user %q: %w", userID, errors.New("db down"))
	}
	return f.byUser[userID], nil
}

type fakeLedger struct {
	cache   entitlements.Cache
	grants  []entitlements.Grant
	result  entitlements.Result
	errFor  string
	users   []string
	changes []entitlements.Change
}

func (f *fakeLedger) ApplyFunc(_ context.Context, userID string, build entitlements.Builder) (entitlements.Result, error) {
	f.users = append(f.users, userID)
	if userID == f.errFor {
		return entitlements.Result{}, errors.New("ledger down")
	}
	changes, err := build(f.cache, f.grants)
	f.changes = append(f.changes, changes...)
	res := f.result
	if res.Outcomes == nil {
		for range changes {
			res.Outcomes = append(res.Outcomes, entitlements.OutcomeApplied)
		}
	}
	return res, err
}

func describe(c entitlements.Change, existing *entitlements.Grant) string {
	g := c.Mutate(existing)
	at := func(t *time.Time) string {
		if t == nil {
			return "-"
		}
		return t.Format(time.DateOnly)
	}
	return fmt.Sprintf("%s/%s %s %s product=%s interval=%s end=%s grace=%s renew=%t trial=%t had=%t",
		c.Source, c.ExternalID, g.Status, g.Tier, g.ProductID, g.BillingInterval, at(g.PeriodEnd), at(g.GraceUntil),
		g.AutoRenew, g.InTrial, g.HadTrial)
}

func redemption(code string, tier profiles.SubscriptionTier, days int, at time.Time) offercodes.RedeemedOfferCode {
	return offercodes.RedeemedOfferCode{Code: code, Tier: tier, DurationDays: days, RedeemedAt: &at}
}

func TestRun_Classification(t *testing.T) {
	t.Parallel()
	sentinel := profiles.AdminGrantExpiry
	redeemedAt := now.AddDate(0, 0, -10)
	codeEnd := redeemedAt.AddDate(0, 0, 30)
	codes := []offercodes.RedeemedOfferCode{
		redemption("MATCH", profiles.TierPersonal, 30, redeemedAt),
		redemption("LATER", profiles.TierPro, 5, now.AddDate(0, 0, -1)),
	}
	paid := func(edit func(*entitlements.Cache)) entitlements.Cache {
		end := future
		c := entitlements.Cache{Tier: entitlements.TierPro, LifetimeTier: entitlements.TierFree, SubscriptionExpiry: &end}
		edit(&c)
		return c
	}
	apple := func(c *entitlements.Cache) {
		c.OriginalTransactionID, c.SubscriptionProductID = "otid", subscriptions.ProductProAnnual
	}
	const appleGrant = "apple/otid active Pro product=uk.towncrierapp.pro.annual interval=year end=2026-07-13 grace=- renew=true trial=false had=false"

	for name, tc := range map[string]struct {
		cache entitlements.Cache
		codes []offercodes.RedeemedOfferCode
		want  []string
	}{
		"free":      {cache: entitlements.Cache{Tier: entitlements.TierFree, LifetimeTier: entitlements.TierFree, OriginalTransactionID: "otid"}},
		"app store": {cache: paid(apple), codes: codes, want: []string{appleGrant}},
		"stored renew flag": {cache: paid(func(c *entitlements.Cache) { apple(c); off := false; c.SubscriptionAutoRenew = &off }),
			want: []string{strings.Replace(appleGrant, "renew=true", "renew=false", 1)}},
		"trial": {cache: paid(func(c *entitlements.Cache) { apple(c); c.SubscriptionInTrial = true }),
			want: []string{strings.Replace(appleGrant, "trial=false had=false", "trial=true had=true", 1)}},
		"unknown product keeps stored tier": {cache: paid(func(c *entitlements.Cache) {
			apple(c)
			c.Tier, c.SubscriptionProductID = entitlements.TierPersonal, "uk.towncrierapp.old"
		}),
			want: []string{"apple/otid active Personal product=uk.towncrierapp.old interval= end=2026-07-13 grace=- renew=true trial=false had=false"}},
		"product tier beats a tier raised by lifetime": {cache: paid(func(c *entitlements.Cache) {
			apple(c)
			c.SubscriptionProductID = subscriptions.ProductPersonalMonthly
		}), want: []string{"apple/otid active Personal product=uk.towncrierapp.personal.monthly interval=month end=2026-07-13 grace=- renew=true trial=false had=false"}},
		"grace": {cache: paid(func(c *entitlements.Cache) { apple(c); c.SubscriptionExpiry, c.GracePeriodExpiry = &past, &future }),
			want: []string{"apple/otid grace Pro product=uk.towncrierapp.pro.annual interval=year end=2026-05-13 grace=2026-07-13 renew=true trial=false had=false"}},
		"lapsed": {cache: paid(func(c *entitlements.Cache) { apple(c); c.SubscriptionExpiry = &past }),
			want: []string{"apple/otid expired Pro product=uk.towncrierapp.pro.annual interval=year end=2026-05-13 grace=- renew=false trial=false had=false"}},
		"admin sentinel on an ex-Apple user": {cache: paid(func(c *entitlements.Cache) { c.SubscriptionExpiry, c.OriginalTransactionID = &sentinel, "otid" }),
			codes: codes, want: []string{"admin/backfill:u1 active Pro product= interval= end=2099-12-31 grace=- renew=false trial=false had=false"}},
		"matching redemption on an ex-Apple user": {cache: paid(func(c *entitlements.Cache) { c.SubscriptionExpiry, c.OriginalTransactionID = &codeEnd, "otid" }),
			codes: codes, want: []string{"offer_code/MATCH:u1 active Personal product= interval= end=2026-07-03 grace=- renew=false trial=false had=false"}},
		"legacy app store row": {cache: paid(func(c *entitlements.Cache) { c.OriginalTransactionID = "otid" }), codes: codes,
			want: []string{"apple/otid active Pro product= interval= end=2026-07-13 grace=- renew=true trial=false had=false"}},
		"unmatched redemption": {cache: paid(func(*entitlements.Cache) {}), codes: codes,
			want: []string{"offer_code/LATER:u1 active Pro product= interval= end=2026-07-13 grace=- renew=false trial=false had=false"}},
		"admin": {cache: paid(func(*entitlements.Cache) {}),
			want: []string{"admin/backfill:u1 active Pro product= interval= end=2026-07-13 grace=- renew=false trial=false had=false"}},
		"lifetime only": {cache: paid(func(c *entitlements.Cache) {
			c.SubscriptionExpiry, c.LifetimeTier, c.LifetimeOriginalTransactionID = nil, entitlements.TierPro, "life"
		}), want: []string{"apple_lifetime/life active Pro product=uk.towncrierapp.pro.lifetime interval=lifetime end=- grace=- renew=false trial=false had=false"}},
		"lifetime and subscription": {cache: paid(func(c *entitlements.Cache) {
			apple(c)
			c.LifetimeTier, c.LifetimeOriginalTransactionID = entitlements.TierPro, "life"
		}), want: []string{appleGrant, "apple_lifetime/life active Pro product=uk.towncrierapp.pro.lifetime interval=lifetime end=- grace=- renew=false trial=false had=false"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ledger := &fakeLedger{cache: tc.cache}
			r := New(fakeCandidates{ids: []string{"u1"}}, fakeRedemptions{byUser: map[string][]offercodes.RedeemedOfferCode{"u1": tc.codes}},
				ledger, slog.New(slog.DiscardHandler), func() time.Time { return now })

			if _, _, err := r.Run(context.Background()); err != nil {
				t.Fatal(err)
			}

			var got []string
			for _, c := range ledger.changes {
				if !c.EventAt.Equal(time.Unix(0, 0)) || c.Event.Source != entitlements.EventSourceBackfill || c.Event.EventType != "backfill" ||
					c.Event.ExternalEventID != "" {
					t.Errorf("change = %+v", c)
				}
				got = append(got, describe(c, nil))
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got  %q\nwant %q", got, tc.want)
			}
		})
	}
}

func TestRun_ExpiresItsOwnStaleGrants(t *testing.T) {
	t.Parallel()
	end := future
	grant := func(source entitlements.Source, id string, status entitlements.Status, at time.Time) entitlements.Grant {
		return entitlements.Grant{Source: source, ExternalID: id, Status: status, Tier: entitlements.TierPro, LastEventAt: at}
	}
	epoch := time.Unix(0, 0).UTC()
	ledger := &fakeLedger{
		cache: entitlements.Cache{Tier: entitlements.TierPro, SubscriptionExpiry: &end, OriginalTransactionID: "otid", SubscriptionProductID: subscriptions.ProductProMonthly},
		grants: []entitlements.Grant{
			grant(entitlements.SourceAdmin, "backfill:u1", entitlements.StatusActive, epoch),
			grant(entitlements.SourceAdmin, "live", entitlements.StatusActive, past),
			grant(entitlements.SourceAdmin, "done", entitlements.StatusRevoked, epoch),
			grant(entitlements.SourceApple, "otid", entitlements.StatusActive, epoch),
		},
	}
	r := New(fakeCandidates{ids: []string{"u1"}}, fakeRedemptions{}, ledger, slog.New(slog.DiscardHandler), func() time.Time { return now })

	if _, _, err := r.Run(context.Background()); err != nil {
		t.Fatal(err)
	}

	if len(ledger.changes) != 2 || ledger.changes[1].ExternalID != "backfill:u1" || !ledger.changes[1].EventAt.Equal(epoch) {
		t.Fatalf("changes = %+v", ledger.changes)
	}
	if g := ledger.changes[1].Mutate(&ledger.grants[0]); g.Status != entitlements.StatusExpired {
		t.Errorf("status = %s", g.Status)
	}
}

func TestRun_ContinuesPastAFailedUserAndReportsTotals(t *testing.T) {
	t.Parallel()
	end := future
	logs := &bytes.Buffer{}
	ledger := &fakeLedger{
		cache:  entitlements.Cache{Tier: entitlements.TierPro, SubscriptionExpiry: &end},
		errFor: "secret-b",
		result: entitlements.Result{
			Outcomes:         []entitlements.Outcome{entitlements.OutcomeApplied, entitlements.OutcomeIgnoredStale, entitlements.OutcomeRejected},
			MismatchedFields: []string{"tier"},
		},
	}
	r := New(fakeCandidates{ids: []string{"secret-a", "secret-b", "secret-c"}}, fakeRedemptions{errFor: "secret-a"},
		ledger, slog.New(slog.NewJSONHandler(logs, nil)), func() time.Time { return now })

	users, written, err := r.Run(context.Background())

	if err == nil || users != 3 || written != 1 {
		t.Errorf("users = %d, written = %d, err = %v", users, written, err)
	}
	if !reflect.DeepEqual(ledger.users, []string{"secret-b", "secret-c"}) {
		t.Errorf("visited = %v", ledger.users)
	}
	out := logs.String() + err.Error()
	for _, want := range []string{`"users":3`, `"written":1`, `"stale":1`, `"rejected":1`, `"mismatched":1`, `"failed":2`, "db down", "ledger down"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in %s", want, out)
		}
	}
	if strings.Contains(out, "secret") {
		t.Errorf("output embeds an id: %s", out)
	}
}

func TestRun_CandidateFailure(t *testing.T) {
	t.Parallel()
	r := New(fakeCandidates{err: errors.New("db down")}, fakeRedemptions{}, &fakeLedger{}, slog.New(slog.DiscardHandler), time.Now)
	if _, _, err := r.Run(context.Background()); err == nil {
		t.Error("want error")
	}
}
