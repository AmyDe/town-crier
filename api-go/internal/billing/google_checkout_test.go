package billing

import (
	"net/http"
	"testing"

	"github.com/AmyDe/town-crier/api-go/internal/profiles"
)

func TestCheckout_APlayProductWithAnOldAppleIDDoesNotReadAsApple(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	end := testNow.Add(20 * day)
	f.users.profile.LinkOriginalTransactionID("old-apple")
	f.users.profile.ActivateAppStoreSubscription(profiles.TierPro, end, "play_pro_monthly", false)

	if status, body, _ := f.checkout(PlanProMonthly); status != http.StatusOK {
		t.Errorf("got %d %+v", status, body)
	}
}
