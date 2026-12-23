package main

import (
	"testing"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/platform"
)

func TestBuildWorkerBilling(t *testing.T) {
	t.Parallel()
	st := &stores{primary: entitlements.NewService(nil, discardLogger(), nil)}
	on := platform.Config{SubscriptionLedgerMode: platform.LedgerModePrimary, StripeEnabled: true}
	for _, mode := range []string{"stripe-reconcile", "appstore-reconcile"} {
		if buildWorkerBilling(on, mode, st, nil, discardLogger()) == nil {
			t.Errorf("%s built no billing", mode)
		}
		off := platform.Config{SubscriptionLedgerMode: platform.LedgerModePrimary}
		if buildWorkerBilling(off, mode, st, nil, discardLogger()) != nil {
			t.Errorf("%s built billing while off", mode)
		}
	}
	if buildWorkerBilling(on, "digest", st, nil, discardLogger()) != nil {
		t.Error("another mode built billing")
	}
	if got := appleOptions(buildWorkerBilling(on, "appstore-reconcile", st, nil, discardLogger())); len(got) != 1 {
		t.Errorf("apple options = %d, want the activation hook", len(got))
	}
	if got := appleOptions(nil); len(got) != 0 {
		t.Errorf("apple options with billing off = %d", len(got))
	}
}
