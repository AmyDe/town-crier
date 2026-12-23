package profiles

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

var viewNow = time.Date(2026, 6, 11, 12, 0, 0, 0, time.UTC)

func viewProfile(t *testing.T, mutate func(*UserProfile)) *UserProfile {
	t.Helper()
	p, err := NewProfile("auth0|view", "", viewNow)
	if err != nil {
		t.Fatalf("NewProfile: %v", err)
	}
	if mutate != nil {
		mutate(p)
	}
	return p
}

func getMe(t *testing.T, p *UserProfile, opts ...Option) (int, map[string]any) {
	t.Helper()
	store := newFakeStore()
	store.byID[p.UserID] = p
	h := newTestHandler(store, newFakeAuth0())
	for _, o := range opts {
		o(h)
	}
	rec := httptest.NewRecorder()
	h.get(rec, withSubject(http.MethodGet, "/v1/me", p.UserID, ""))
	if rec.Code != http.StatusOK {
		return rec.Code, nil
	}
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	return rec.Code, got
}

type wantView struct {
	source    any
	autoRenew bool
	periodEnd any
}

func checkView(t *testing.T, got map[string]any, want wantView) {
	t.Helper()
	for key, value := range map[string]any{
		"subscriptionSource":    want.source,
		"subscriptionAutoRenew": want.autoRenew,
		"subscriptionPeriodEnd": want.periodEnd,
	} {
		actual, present := got[key]
		if !present || actual != value {
			t.Errorf("%s = %v (present %v), want %v", key, actual, present, value)
		}
	}
}

func TestHandler_Get_SubscriptionViewFromProfile(t *testing.T) {
	t.Parallel()
	end := viewNow.Add(30 * 24 * time.Hour)
	const wireEnd = "2026-07-11T12:00:00+00:00"
	past := viewNow.Add(-time.Hour)
	appStore := func(p *UserProfile) {
		p.LinkOriginalTransactionID("otid")
		p.ActivateAppStoreSubscription(TierPro, end, "uk.towncrierapp.pro.monthly", false)
	}

	tests := []struct {
		name   string
		mutate func(*UserProfile)
		want   wantView
	}{
		{"free", nil, wantView{}},
		{"apple with unknown auto-renew", appStore, wantView{"apple", true, wireEnd}},
		{"apple renewing", func(p *UserProfile) { appStore(p); p.SetAutoRenew(true) }, wantView{"apple", true, wireEnd}},
		{"apple cancelled", func(p *UserProfile) { appStore(p); p.SetAutoRenew(false) }, wantView{"apple", false, wireEnd}},
		{"apple in grace reports the period end", func(p *UserProfile) {
			appStore(p)
			p.SubscriptionExpiry = &past
			p.EnterGracePeriod(end)
		}, wantView{"apple", true, "2026-06-11T11:00:00+00:00"}},
		{"apple expired", func(p *UserProfile) { appStore(p); p.SubscriptionExpiry = &past }, wantView{}},
		{"offer code", func(p *UserProfile) { p.ActivateSubscription(TierPro, end) }, wantView{"offer_code", false, wireEnd}},
		{"offer code after an old apple subscription", func(p *UserProfile) {
			appStore(p)
			p.SetAutoRenew(true)
			p.ExpireSubscription()
			p.ActivateSubscription(TierPro, end)
		}, wantView{"offer_code", false, wireEnd}},
		{"admin", func(p *UserProfile) { p.ActivateSubscription(TierPro, AdminGrantExpiry) }, wantView{"admin", false, nil}},
		{"lifetime", func(p *UserProfile) { p.GrantLifetime(TierPro, "life", viewNow) }, wantView{"apple_lifetime", false, nil}},
		{"lifetime beats a subscription of the same tier", func(p *UserProfile) {
			p.GrantLifetime(TierPro, "life", viewNow)
			appStore(p)
		}, wantView{"apple_lifetime", false, nil}},
		{"a higher subscription beats lifetime", func(p *UserProfile) {
			p.GrantLifetime(TierPersonal, "life", viewNow)
			appStore(p)
		}, wantView{"apple", true, wireEnd}},
		{"lifetime outlives an expired higher subscription", func(p *UserProfile) {
			p.GrantLifetime(TierPersonal, "life", viewNow)
			appStore(p)
			p.SubscriptionExpiry = &past
		}, wantView{"apple_lifetime", false, nil}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, got := getMe(t, viewProfile(t, tc.mutate))
			checkView(t, got, tc.want)
		})
	}
}

func TestHandler_Get_AppAccountToken(t *testing.T) {
	t.Parallel()
	token := "0b7a2c4e-1111-4222-8333-944445555666"

	_, got := getMe(t, viewProfile(t, func(p *UserProfile) { p.AppAccountToken = &token }))

	if got["appAccountToken"] != token {
		t.Errorf("appAccountToken = %v", got["appAccountToken"])
	}
}

type fakeSubscriptionReader struct {
	source    string
	autoRenew bool
	periodEnd *time.Time
	err       error
}

func (f fakeSubscriptionReader) ActiveSubscription(context.Context, string) (string, bool, *time.Time, error) {
	return f.source, f.autoRenew, f.periodEnd, f.err
}

func TestHandler_Get_SubscriptionViewFromReader(t *testing.T) {
	t.Parallel()
	end := viewNow.Add(48 * time.Hour)
	paid := func(p *UserProfile) { p.ActivateSubscription(TierPro, viewNow.Add(72*time.Hour)) }

	tests := []struct {
		name   string
		mutate func(*UserProfile)
		reader fakeSubscriptionReader
		want   wantView
	}{
		{"reader wins", paid, fakeSubscriptionReader{source: "stripe", autoRenew: true, periodEnd: &end},
			wantView{"stripe", true, "2026-06-13T12:00:00+00:00"}},
		{"no grant falls back to the profile", paid, fakeSubscriptionReader{},
			wantView{"offer_code", false, "2026-06-14T12:00:00+00:00"}},
		{"a free profile has no source", nil, fakeSubscriptionReader{source: "stripe", autoRenew: true, periodEnd: &end},
			wantView{}},
		{"admin grant without end", paid, fakeSubscriptionReader{source: "admin", periodEnd: &AdminGrantExpiry},
			wantView{"admin", false, nil}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, got := getMe(t, viewProfile(t, tc.mutate), WithSubscriptionReader(tc.reader))
			checkView(t, got, tc.want)
		})
	}
}

func TestHandler_Get_SubscriptionReaderFailureIsServerError(t *testing.T) {
	t.Parallel()
	p := viewProfile(t, func(p *UserProfile) { p.ActivateSubscription(TierPro, viewNow.Add(time.Hour)) })

	code, _ := getMe(t, p, WithSubscriptionReader(fakeSubscriptionReader{err: errors.New("db down")}))

	if code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", code)
	}
}
