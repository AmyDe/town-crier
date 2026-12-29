package playbilling

import (
	"context"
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
	Grants(ctx context.Context, userID string) ([]entitlements.Grant, error)
	Owner(ctx context.Context, externalID string, sources ...entitlements.Source) (string, error)
	Seen(ctx context.Context, source entitlements.EventSource, externalEventID string) (bool, error)
	GoogleDueForReconcile(ctx context.Context, window time.Duration) ([]entitlements.Grant, error)
	GoogleOverlapCandidates(ctx context.Context) ([]string, error)
}

type userStore interface {
	Get(ctx context.Context, userID string) (*profiles.UserProfile, error)
}

type accountTokenReader interface {
	GetByAppAccountToken(ctx context.Context, token string) (*profiles.UserProfile, error)
}

type tierSync interface {
	UpdateSubscriptionTier(ctx context.Context, userID, tier string) error
}

type notifier interface {
	Changed(ctx context.Context, before, after subscriptionevents.Snapshot, source subscriptionevents.Source)
	Alert(ctx context.Context, kind subscriptionevents.AlertKind, source subscriptionevents.Source)
}

// webOverlap is web billing's side of a purchase in two places.
type webOverlap interface {
	SettleOverlap(ctx context.Context, userID string) error
}

// Config is what playbilling needs beyond its collaborators.
type Config struct {
	// PackageName is the only app whose notifications are applied.
	PackageName string
	// AllowTestPurchases accepts licence testers' free purchases.
	AllowTestPurchases bool
}

// Service applies Google Play's state to the subscription ledger.
type Service struct {
	play   playAPI
	ledger ledger
	users  userStore
	tokens accountTokenReader
	auth0  tierSync
	notify notifier
	web    webOverlap
	// push is nil when notifications cannot be authenticated.
	push   pushVerifier
	cfg    Config
	now    func() time.Time
	logger *slog.Logger
}

// NewService returns a Service. l must write the users row, so it belongs to
// primary ledger mode. web is nil when web billing is off.
func NewService(client playAPI, l ledger, users userStore, tokens accountTokenReader, auth0 tierSync, notify notifier, web webOverlap, cfg Config, now func() time.Time, logger *slog.Logger) *Service {
	return &Service{play: client, ledger: l, users: users, tokens: tokens, auth0: auth0, notify: notify, web: web, cfg: cfg, now: now, logger: logger}
}

func (s *Service) alert(ctx context.Context, kind subscriptionevents.AlertKind) {
	s.logger.WarnContext(ctx, "play billing needs attention", "kind", string(kind))
	s.notify.Alert(ctx, kind, subscriptionevents.SourceGooglePlay)
}
