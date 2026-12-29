package playbilling

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/platform"
)

const cancelSub = "cancel sub DEVELOPER_REQUESTED_STOP_PAYMENTS"

func (f *fixture) eraser() *Eraser {
	return NewEraser(f.play, f.ledger)
}

func TestEraser_CancelsEverySubscriptionThatCanStillCharge(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	grant := func(id string, source entitlements.Source, status entitlements.Status, renews bool) entitlements.Grant {
		g := seedGrant(userID, id, source)
		g.Status, g.AutoRenew = status, renews
		return g
	}
	f.ledger.grants = []entitlements.Grant{
		grant("sub", entitlements.SourceGoogle, entitlements.StatusActive, true),
		grant("cancelled-running", entitlements.SourceGoogle, entitlements.StatusActive, false),
		grant("grace", entitlements.SourceGoogle, entitlements.StatusGrace, true),
		grant("held", entitlements.SourceGoogle, entitlements.StatusExpired, true),
		grant("ended", entitlements.SourceGoogle, entitlements.StatusExpired, false),
		grant("revoked", entitlements.SourceGoogle, entitlements.StatusRevoked, false),
		grant("life", entitlements.SourceGoogleLifetime, entitlements.StatusActive, false),
		grant("apple", entitlements.SourceApple, entitlements.StatusActive, true),
	}

	if err := f.eraser().EraseBilling(context.Background(), userID); err != nil {
		t.Fatal(err)
	}

	want := []string{
		cancelSub,
		"cancel cancelled-running DEVELOPER_REQUESTED_STOP_PAYMENTS",
		"cancel grace DEVELOPER_REQUESTED_STOP_PAYMENTS",
		"cancel held DEVELOPER_REQUESTED_STOP_PAYMENTS",
	}
	if !slices.Equal(f.play.calls, want) {
		t.Errorf("calls = %v", f.play.calls)
	}
}

func TestEraser_ARefusedCancelIsDecidedByTheState(t *testing.T) {
	t.Parallel()
	in := func(state string) *Subscription {
		s := activeSub(ProductPro, "monthly")
		s.State = state
		return &s
	}
	for name, tc := range map[string]struct {
		cancel, fetch error
		atGoogle      *Subscription
		wantErr       bool
	}{
		"unknown to cancel":  {cancel: ErrMissing},
		"cancelled":          {cancel: ErrRejected, atGoogle: in(stateCanceled)},
		"expired":            {cancel: ErrRejected, atGoogle: in(stateExpired)},
		"never paid":         {cancel: ErrRejected, atGoogle: in(statePurchaseCanceled)},
		"unknown to fetch":   {cancel: ErrRejected},
		"still active":       {cancel: ErrRejected, atGoogle: in(stateActive), wantErr: true},
		"on hold":            {cancel: ErrRejected, atGoogle: in(stateOnHold), wantErr: true},
		"paused":             {cancel: ErrRejected, atGoogle: in(statePaused), wantErr: true},
		"fetch refused":      {cancel: ErrRejected, fetch: ErrRejected, wantErr: true},
		"google unavailable": {cancel: ErrUnavailable, atGoogle: in(stateExpired), wantErr: true},
	} {
		f := newFixture(t)
		f.ledger.grants = []entitlements.Grant{seedGrant(userID, "sub", entitlements.SourceGoogle)}
		if tc.atGoogle != nil {
			f.play.subs["sub"] = *tc.atGoogle
		}
		f.play.failOn[cancelSub] = tc.cancel
		f.play.failOn["get sub"] = tc.fetch

		err := f.eraser().EraseBilling(context.Background(), userID)

		if (err != nil) != tc.wantErr {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestEraser_LedgerFailureAborts(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.ledger.err = errors.New("db down")
	if err := f.eraser().EraseBilling(context.Background(), userID); err == nil {
		t.Error("want the failure")
	}
}

func TestNewEraserFromConfig(t *testing.T) {
	t.Parallel()
	usable := platform.Config{PlayPackageName: "uk.example.app", PlayServiceAccountJSON: platform.NewSecret(string(serviceAccountJSON(t, "https://oauth2.example/token")))}
	for name, tc := range map[string]struct {
		cfg    platform.Config
		builds bool
	}{
		"play off, credentials kept": {usable, true},
		"no credentials":             {platform.Config{}, false},
		"no package":                 {platform.Config{PlayServiceAccountJSON: usable.PlayServiceAccountJSON}, false},
		"malformed":                  {platform.Config{PlayPackageName: "uk.example.app", PlayServiceAccountJSON: platform.NewSecret("{nope-secret")}, false},
	} {
		ledger := &fakeLedger{}
		e := NewEraserFromConfig(tc.cfg, ledger)

		if err := e.EraseBilling(context.Background(), userID); err != nil {
			t.Errorf("%s: a user with no Google grant: %v", name, err)
		}
		ledger.grants = []entitlements.Grant{seedGrant(userID, "life", entitlements.SourceGoogleLifetime)}
		if err := e.EraseBilling(context.Background(), userID); err != nil {
			t.Errorf("%s: a lifetime needs no call: %v", name, err)
		}
		client, err := e.client()
		if (client != nil) != tc.builds || (err == nil) != tc.builds {
			t.Errorf("%s: client = %v, %v", name, client != nil, err)
		}
		if !tc.builds {
			ledger.grants = []entitlements.Grant{seedGrant(userID, "erase-token", entitlements.SourceGoogle)}
			err := e.EraseBilling(context.Background(), userID)
			if err == nil {
				t.Errorf("%s: a chargeable grant must fail loudly", name)
			} else {
				if strings.Contains(err.Error(), "nope-secret") || strings.Contains(err.Error(), "erase-token") {
					t.Errorf("%s: secret in %v", name, err)
				}
			}
		}
	}
}
