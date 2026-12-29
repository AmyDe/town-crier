package ledgerbackfill

import (
	"context"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
)

func TestSeeder_NeverSeedsAGooglePlayProduct(t *testing.T) {
	t.Parallel()
	end := future
	prepare, err := Seeder(fakeRedemptions{}, func() time.Time { return now })(context.Background(), "u1")
	if err != nil {
		t.Fatal(err)
	}
	for _, product := range []string{"play_personal_monthly", "play_pro_monthly", "play_pro_annual", "play_pro_lifetime"} {
		got := prepare(entitlements.Cache{Tier: entitlements.TierPro, SubscriptionExpiry: &end,
			OriginalTransactionID: "old-apple", SubscriptionProductID: product})
		if len(got) != 0 {
			t.Errorf("%s: seed = %+v, want none", product, got)
		}
	}
}
