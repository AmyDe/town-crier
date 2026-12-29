package subscriptionsweep

import (
	"testing"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
)

func TestLapsed_LeavesGooglePlayGrantsToGoogle(t *testing.T) {
	t.Parallel()
	for _, source := range []entitlements.Source{entitlements.SourceGoogle, entitlements.SourceGoogleLifetime} {
		if lapsed(entitlements.Grant{Source: source, Status: entitlements.StatusActive}) {
			t.Errorf("%s grant may be expired by the sweep", source)
		}
	}
}
