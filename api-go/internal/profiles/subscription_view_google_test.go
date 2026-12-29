package profiles

import (
	"context"
	"testing"
	"time"
)

func TestHandler_Get_GooglePlayRowsWithoutALedgerReader(t *testing.T) {
	t.Parallel()
	end := viewNow.Add(30 * 24 * time.Hour)
	const wireEnd = "2026-07-11T12:00:00+00:00"

	_, got := getMe(t, viewProfile(t, func(p *UserProfile) {
		p.ActivateAppStoreSubscription(TierPro, end, "play_pro_annual", false)
		p.SetAutoRenew(true)
	}))

	checkView(t, got, wantView{"google", true, wireEnd})
}

type stubSubscriptionReader struct{ source string }

func (s stubSubscriptionReader) ActiveSubscription(context.Context, string) (string, bool, *time.Time, error) {
	return s.source, false, nil, nil
}

func TestHandler_Get_SubscriptionInTrial(t *testing.T) {
	t.Parallel()
	end := viewNow.Add(30 * 24 * time.Hour)
	trialling := func(productID string) func(*UserProfile) {
		return func(p *UserProfile) {
			p.ActivateAppStoreSubscription(TierPro, end, productID, false)
			p.SubscriptionInTrial = true
		}
	}
	tests := []struct {
		name   string
		mutate func(*UserProfile)
		source string
		want   bool
	}{
		{"google trial", trialling("play_pro_monthly"), "google", true},
		{"apple trial", trialling("uk.towncrierapp.pro.monthly"), "apple", true},
		{"stripe trial", trialling("pro_monthly"), "stripe", true},
		{"not in trial", func(p *UserProfile) {
			p.ActivateAppStoreSubscription(TierPro, end, "play_pro_monthly", false)
		}, "google", false},
		{"a lifetime gives the tier", trialling("play_pro_monthly"), "google_lifetime", false},
		{"an offer code gives the tier", trialling("play_pro_monthly"), "offer_code", false},
		{"free", func(p *UserProfile) { p.SubscriptionInTrial = true }, "google", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, got := getMe(t, viewProfile(t, tc.mutate), WithSubscriptionReader(stubSubscriptionReader{tc.source}))

			value, present := got["subscriptionInTrial"]
			if tc.want && value != true {
				t.Errorf("subscriptionInTrial = %v, want true", value)
			}
			if !tc.want && present {
				t.Errorf("subscriptionInTrial = %v, want absent", value)
			}
		})
	}
}
