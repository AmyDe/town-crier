//go:build integration

package erasure_test

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/erasure"
	"github.com/AmyDe/town-crier/api-go/internal/platform/postgres/pgtest"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
)

type noopStep struct{}

func (noopStep) EraseBilling(context.Context, string) error { return nil }

func (noopStep) DeleteAllByUserID(context.Context, string) error            { return nil }
func (noopStep) AnonymiseRedemptionsByUserID(context.Context, string) error { return nil }
func (noopStep) DeleteUser(context.Context, string) error                   { return nil }

// writeThenDelete lands a ledger write immediately before the profile delete.
type writeThenDelete struct {
	ledger   *entitlements.Service
	profiles erasure.ProfileDeleter
}

func (d writeThenDelete) Delete(ctx context.Context, userID string) error {
	_, err := d.ledger.Apply(ctx, userID, entitlements.Change{
		Source:     entitlements.SourceApple,
		ExternalID: "otid-late",
		EventAt:    time.Now(),
		Mutate: func(*entitlements.Grant) *entitlements.Grant {
			return &entitlements.Grant{Tier: entitlements.TierPro, Status: entitlements.StatusActive}
		},
		Event: entitlements.Event{Source: entitlements.EventSourceApple, EventType: "DID_RENEW", ExternalEventID: "n-late"},
	})
	if err != nil {
		return err
	}
	return d.profiles.Delete(ctx, userID)
}

func TestIntegration_Cascade_ErasesLedgerRowsWrittenDuringErasure(t *testing.T) {
	ctx := context.Background()
	pool := pgtest.New(t)
	pgtest.Truncate(t, pool, "users", "subscription_grants", "subscription_events")
	store := profiles.NewPostgresStore(pool)
	p, err := profiles.NewProfile("auth0|late", "", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save(ctx, p); err != nil {
		t.Fatal(err)
	}
	ledger := entitlements.NewService(pool, slog.New(slog.DiscardHandler), time.Now)

	noop := noopStep{}
	err = erasure.Cascade(ctx, "auth0|late", erasure.Deleters{
		Notifications:       noop,
		WatchZones:          noop,
		SavedApplications:   noop,
		DeviceRegistrations: noop,
		NotificationState:   noop,
		Webhooks:            noop,
		OfferCodes:          noop,
		Billing:             noop,
		SubscriptionLedger:  entitlements.NewEraser(pool),
		Profile:             writeThenDelete{ledger: ledger, profiles: store},
		Auth0:               noop,
		ProfileAbsent:       func(err error) bool { return errors.Is(err, profiles.ErrNotFound) },
	})
	if err != nil {
		t.Fatalf("Cascade: %v", err)
	}

	for _, table := range []string{"subscription_grants", "subscription_events"} {
		var n int
		if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM "+table+" WHERE user_id = $1", "auth0|late").Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n != 0 {
			t.Errorf("%s: %d rows left after erasure", table, n)
		}
	}
}
