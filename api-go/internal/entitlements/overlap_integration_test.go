//go:build integration

package entitlements

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/platform/postgres/pgtest"
)

func TestPostgresStore_StripeOverlapCandidates(t *testing.T) {
	pool := pgtest.New(t)
	pgtest.Truncate(t, pool, "subscription_grants")
	ctx := context.Background()
	store := NewPostgresStore()
	now := time.Now().UTC()

	add := func(user string, source Source, externalID string, status Status) {
		t.Helper()
		if _, err := store.Upsert(ctx, pool, Grant{
			UserID: user, Source: source, ExternalID: externalID, Tier: TierPro, Status: status, LastEventAt: now,
		}); err != nil {
			t.Fatal(err)
		}
	}
	add("apple-overlap", SourceStripe, "sub_a", StatusGrace)
	add("apple-overlap", SourceApple, "otid_a", StatusActive)
	add("lifetime-overlap", SourceStripe, "sub_l", StatusActive)
	add("lifetime-overlap", SourceStripeLifetime, "pi_l", StatusActive)
	add("stripe-only", SourceStripe, "sub_o", StatusActive)
	add("offer", SourceStripe, "sub_c", StatusActive)
	add("offer", SourceOfferCode, "code:offer", StatusActive)
	add("ended-stripe", SourceStripe, "sub_e", StatusExpired)
	add("ended-stripe", SourceApple, "otid_e", StatusActive)
	add("ended-apple", SourceStripe, "sub_x", StatusActive)
	add("ended-apple", SourceApple, "otid_x", StatusExpired)

	got, err := store.StripeOverlapCandidates(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"apple-overlap", "lifetime-overlap"}; !slices.Equal(got, want) {
		t.Errorf("candidates = %v, want %v", got, want)
	}
}
