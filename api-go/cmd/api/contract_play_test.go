package main

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/playbilling"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptionevents"
)

// contractPlayAPI answers one active, unacknowledged Pro subscription.
type contractPlayAPI struct{}

func (contractPlayAPI) Subscription(context.Context, string) (playbilling.Subscription, error) {
	return playbilling.Subscription{
		State:      "SUBSCRIPTION_STATE_ACTIVE",
		AckPending: true,
		AccountID:  "00000000-0000-4000-8000-0000000000b1",
		StartTime:  time.Date(2026, 4, 1, 10, 15, 30, 0, time.UTC),
		Items: []playbilling.LineItem{{
			ProductID: playbilling.ProductPro, BasePlanID: "annual",
			ExpiryTime: time.Date(2099, 6, 1, 0, 0, 0, 0, time.UTC), AutoRenew: true,
		}},
	}, nil
}

func (contractPlayAPI) Product(context.Context, string) (playbilling.ProductPurchase, error) {
	return playbilling.ProductPurchase{}, playbilling.ErrMissing
}

func (contractPlayAPI) VoidedPurchases(context.Context, string) (playbilling.VoidedPage, error) {
	return playbilling.VoidedPage{}, nil
}

func (contractPlayAPI) AcknowledgeSubscription(context.Context, string, string) error { return nil }

func (contractPlayAPI) AcknowledgeProduct(context.Context, string, string) error { return nil }

func (contractPlayAPI) CancelSubscription(context.Context, string, playbilling.CancellationType) error {
	return nil
}

type contractLedger struct{ grants []entitlements.Grant }

func (l *contractLedger) Write(_ context.Context, userID string, build entitlements.Builder) (entitlements.WriteResult, error) {
	changes, err := build(entitlements.Cache{}, l.grants)
	if err != nil {
		return entitlements.WriteResult{}, err
	}
	res := entitlements.WriteResult{}
	for _, c := range changes {
		g := c.Mutate(nil)
		g.UserID, g.Source, g.ExternalID = userID, c.Source, c.ExternalID
		l.grants = append(l.grants, *g)
		res.Outcomes = append(res.Outcomes, entitlements.OutcomeApplied)
	}
	res.Grants = l.grants
	return res, nil
}

func (l *contractLedger) Grants(context.Context, string) ([]entitlements.Grant, error) {
	return l.grants, nil
}

func (l *contractLedger) Record(_ context.Context, e entitlements.Event) (entitlements.Outcome, error) {
	return e.Outcome, nil
}

func (l *contractLedger) Note(_ context.Context, _ string, e entitlements.Event) (entitlements.Outcome, error) {
	return e.Outcome, nil
}

func (l *contractLedger) Owner(context.Context, string, ...entitlements.Source) (string, error) {
	return "", entitlements.ErrGrantNotFound
}

func (l *contractLedger) Seen(context.Context, entitlements.EventSource, string) (bool, error) {
	return false, nil
}

func (l *contractLedger) GoogleDueForReconcile(context.Context, time.Duration) ([]entitlements.Grant, error) {
	return nil, nil
}

func (l *contractLedger) GoogleOverlapCandidates(context.Context) ([]string, error) { return nil, nil }

type contractAccountTokens struct{ *fakeProfileStore }

func (s contractAccountTokens) GetByAppAccountToken(context.Context, string) (*profiles.UserProfile, error) {
	return s.byID[contractUser], nil
}

type silentNotifier struct{}

func (silentNotifier) Changed(context.Context, subscriptionevents.Snapshot, subscriptionevents.Snapshot, subscriptionevents.Source) {
}

func (silentNotifier) Alert(context.Context, subscriptionevents.AlertKind, subscriptionevents.Source) {
}

func playWorld() *contractWorld {
	w := newContractWorld(profiles.TierPro)
	w.ledger = &contractLedger{}
	w.play = playbilling.NewService(contractPlayAPI{}, w.ledger, w.profiles,
		contractAccountTokens{w.profiles}, profiles.NoOpAuth0Client{}, silentNotifier{}, nil,
		playbilling.Config{}, time.Now, slog.New(slog.DiscardHandler))
	return w
}

func playContractCases() []contractCase {
	return []contractCase{
		{
			name: "play-purchase-verify", route: "POST /v1/subscriptions/verify-play",
			path: "/v1/subscriptions/verify-play", status: http.StatusOK,
			setup: playWorld, request: true, response: true,
			// The ledger keeps its own product id, so only the token is comparable.
			stored: func(w *contractWorld) map[string]any {
				if len(w.ledger.grants) != 1 {
					return nil
				}
				return map[string]any{"purchases": []any{map[string]any{
					"productId": playbilling.ProductPro, "purchaseToken": w.ledger.grants[0].ExternalID,
				}}}
			},
		},
		getCase("billing-status-play", "GET /v1/billing/status", "/v1/billing/status", playWorld),
	}
}
