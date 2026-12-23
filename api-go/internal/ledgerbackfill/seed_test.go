package ledgerbackfill

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
)

func TestRun_LedgerAuthoritativeNeitherExpiresNorInventsGrants(t *testing.T) {
	t.Parallel()
	end := future
	ledger := &fakeLedger{
		// A row written from a Stripe grant, and an earlier backfill grant the
		// row no longer describes.
		cache: entitlements.Cache{Tier: entitlements.TierPro, SubscriptionExpiry: &end, SubscriptionProductID: "pro_monthly"},
		grants: []entitlements.Grant{
			{Source: entitlements.SourceStripe, ExternalID: "sub_1", Tier: entitlements.TierPro, Status: entitlements.StatusActive, PeriodEnd: &end},
			{Source: entitlements.SourceApple, ExternalID: "o1", Tier: entitlements.TierPersonal, Status: entitlements.StatusActive, PeriodEnd: &end, LastEventAt: eventAt},
		},
	}
	runner := New(fakeCandidates{ids: []string{"u1"}}, fakeRedemptions{}, ledger,
		slog.New(slog.DiscardHandler), func() time.Time { return now }, LedgerAuthoritative())

	if _, _, err := runner.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(ledger.changes) != 0 {
		t.Errorf("changes = %+v, want none", ledger.changes)
	}
}

func TestSeeder_ClassifiesTheRowLikeTheBackfill(t *testing.T) {
	t.Parallel()
	end := future
	prepare, err := Seeder(fakeRedemptions{}, func() time.Time { return now })(context.Background(), "u1")
	if err != nil {
		t.Fatal(err)
	}

	got := prepare(entitlements.Cache{Tier: entitlements.TierPro, SubscriptionExpiry: &end})

	if len(got) != 1 || got[0].Source != entitlements.SourceAdmin || got[0].ExternalID != "backfill:u1" || got[0].Event.EventType != "seed" {
		t.Errorf("seed = %+v", got)
	}
}

func TestSeeder_ErrorOmitsTheUserID(t *testing.T) {
	t.Parallel()
	_, err := Seeder(fakeRedemptions{errFor: "secret-user"}, time.Now)(context.Background(), "secret-user")
	if err == nil || err.Error() != "load redemptions: db down" {
		t.Errorf("err = %v", err)
	}
}
