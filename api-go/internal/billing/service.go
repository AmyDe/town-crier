package billing

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptionevents"
)

type ledger interface {
	Write(ctx context.Context, userID string, build entitlements.Builder) (entitlements.WriteResult, error)
	Record(ctx context.Context, e entitlements.Event) (entitlements.Outcome, error)
	Note(ctx context.Context, userID string, e entitlements.Event) (entitlements.Outcome, error)
	Seen(ctx context.Context, source entitlements.EventSource, externalEventID string) (bool, error)
	Grants(ctx context.Context, userID string) ([]entitlements.Grant, error)
	Owner(ctx context.Context, externalID string, sources ...entitlements.Source) (string, error)
	Events(ctx context.Context, userID string) ([]entitlements.Event, error)
	StripeDueForReconcile(ctx context.Context, window time.Duration) ([]entitlements.Grant, error)
	StripeOverlapCandidates(ctx context.Context) ([]string, error)
}

type userStore interface {
	Get(ctx context.Context, userID string) (*profiles.UserProfile, error)
	SetStripeCustomerID(ctx context.Context, userID string, previous *string, customerID string) (string, error)
	UserIDByStripeCustomerID(ctx context.Context, customerID string) (string, error)
}

type tierSync interface {
	UpdateSubscriptionTier(ctx context.Context, userID, tier string) error
}

type notifier interface {
	Changed(ctx context.Context, before, after subscriptionevents.Snapshot, source subscriptionevents.Source)
	Alert(ctx context.Context, kind subscriptionevents.AlertKind, source subscriptionevents.Source)
}

// Config is what billing needs beyond its collaborators. WebBaseURL has no
// trailing slash.
type Config struct {
	Prices        Prices
	WebhookSecret string
	WebBaseURL    string
}

// Service sells plans and applies Stripe's state to the subscription ledger.
type Service struct {
	stripe stripeAPI
	ledger ledger
	users  userStore
	auth0  tierSync
	notify notifier
	cfg    Config
	now    func() time.Time
	logger *slog.Logger
}

// NewService returns a Service. l must write the users row, so it belongs to
// primary ledger mode.
func NewService(client stripeAPI, l ledger, users userStore, auth0 tierSync, notify notifier, cfg Config, now func() time.Time, logger *slog.Logger) *Service {
	return &Service{stripe: client, ledger: l, users: users, auth0: auth0, notify: notify, cfg: cfg, now: now, logger: logger}
}

// profile returns nil when userID is empty or has no users row.
func (s *Service) profile(ctx context.Context, userID string) (*profiles.UserProfile, error) {
	if userID == "" {
		return nil, nil
	}
	p, err := s.users.Get(ctx, userID)
	if errors.Is(err, profiles.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load subscriber: %w", err)
	}
	return p, nil
}

// write applies the built changes and then tells the owner and Auth0. Auth0 is
// synced even when nothing changed, because a retry can follow a sync that
// failed after the write committed.
func (s *Service) write(ctx context.Context, profile *profiles.UserProfile, build entitlements.Builder) (entitlements.WriteResult, error) {
	res, err := s.ledger.Write(ctx, profile.UserID, build)
	if err != nil {
		return res, fmt.Errorf("write subscription ledger: %w", err)
	}
	before, after := *profile, *profile
	before.ApplyLedger(res.Before)
	after.ApplyLedger(res.After)
	s.notify.Changed(ctx, subscriptionevents.SnapshotOf(&before), subscriptionevents.SnapshotOf(&after), subscriptionevents.SourceStripe)

	err = s.auth0.UpdateSubscriptionTier(ctx, profile.UserID, after.Tier.String())
	if errors.Is(err, profiles.ErrAuth0UserNotFound) {
		s.logger.WarnContext(ctx, "auth0 user missing for subscription profile")
		return res, nil
	}
	if err != nil {
		return res, fmt.Errorf("sync auth0 tier: %w", err)
	}
	return res, nil
}

func (s *Service) alert(ctx context.Context, kind subscriptionevents.AlertKind) {
	s.logger.WarnContext(ctx, "billing needs attention", "kind", string(kind))
	s.notify.Alert(ctx, kind, subscriptionevents.SourceStripe)
}
