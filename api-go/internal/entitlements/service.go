package entitlements

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
)

// ErrUserNotFound means there is no users row, so nothing was written. An
// erased account must not regain ledger rows.
var ErrUserNotFound = errors.New("entitlements: user not found")

const (
	shadowCompareEventType = "shadow_compare"
	mismatchMessage        = "subscription ledger shadow mismatch"
)

// Change is one intended change to the grant keyed by (Source, ExternalID),
// with the audit event that describes it.
type Change struct {
	Source     Source
	ExternalID string
	// EventAt is when the source says this happened. A change older than the
	// grant's LastEventAt is recorded as ignored_stale and not applied.
	EventAt time.Time
	// KeepLastEventAt leaves an existing grant's LastEventAt alone, for changes
	// derived locally that must not make a late source event look stale. A new
	// grant takes EventAt.
	KeepLastEventAt bool
	// Reject records the event as rejected without touching the grant.
	Reject bool
	// MustOwn fails the whole call with ErrGrantOwnedByOther when the grant
	// belongs to another user, instead of recording the change as rejected.
	MustOwn bool
	// Mutate returns the desired grant, given the stored one or nil. UserID,
	// Source, ExternalID and LastEventAt are set by the Service. A nil Mutate,
	// or a nil result, records the event without changing a grant.
	Mutate func(existing *Grant) *Grant
	// Event supplies Source, EventType, ExternalEventID and OccurredAt (now
	// when zero); the Service sets the other fields. An ExternalEventID
	// identifies a single change.
	Event Event
}

// Builder computes changes from the user's cached state and grants, both read
// under the lock that the changes are written under. Its errors must not embed
// user or external ids.
type Builder func(Cache, []Grant) ([]Change, error)

// Result describes what an Apply did.
type Result struct {
	// Outcomes holds one entry per change, in order. OutcomeDuplicate means
	// nothing was changed or recorded for that change.
	Outcomes []Outcome
	// MismatchedFields names the parts of the users row that disagree with the
	// ledger. It is empty when they match or nothing was recorded.
	MismatchedFields []string
}

type database interface {
	DBTX
	Begin(ctx context.Context) (pgx.Tx, error)
}

// Service writes the ledger. Apply only compares it with the users row; Write
// and Refresh also write the row.
type Service struct {
	db     database
	store  *PostgresStore
	logger *slog.Logger
	now    func() time.Time
	seeder Seeder
}

// NewService returns a Service over the pool.
func NewService(db database, logger *slog.Logger, now func() time.Time, opts ...ServiceOption) *Service {
	s := &Service{db: db, store: NewPostgresStore(), logger: logger, now: now}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// Apply is ApplyFunc for changes that do not depend on the stored state.
func (s *Service) Apply(ctx context.Context, userID string, changes ...Change) (Result, error) {
	return s.ApplyFunc(ctx, userID, func(Cache, []Grant) ([]Change, error) { return changes, nil })
}

// ApplyFunc locks the user's row, applies the built changes to their grants,
// appends the events and compares the resolved entitlement with the row, all in
// one transaction. A difference appends a shadow_mismatch event and logs a
// warning. It returns ErrUserNotFound when there is no users row.
func (s *Service) ApplyFunc(ctx context.Context, userID string, build Builder) (Result, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("begin ledger tx: %w", err)
	}
	defer tx.Rollback(context.WithoutCancel(ctx)) //nolint:errcheck // no-op after Commit

	cache, err := lockCache(ctx, tx, userID)
	if err != nil {
		return Result{}, err
	}
	grants, err := s.store.ListByUser(ctx, tx, userID)
	if err != nil {
		return Result{}, err
	}
	changes, err := build(cache, grants)
	if err != nil {
		return Result{}, fmt.Errorf("build changes: %w", err)
	}

	var (
		res      Result
		recorded EventSource
	)
	for _, c := range changes {
		outcome, err := s.apply(ctx, tx, userID, c)
		if err != nil {
			return Result{}, err
		}
		res.Outcomes = append(res.Outcomes, outcome)
		if outcome != OutcomeDuplicate && recorded == "" {
			recorded = c.Event.Source
		}
	}

	var diff comparison
	if recorded != "" {
		if diff, err = s.compareCache(ctx, tx, userID, cache, recorded); err != nil {
			return Result{}, err
		}
		res.MismatchedFields = diff.Fields
	}
	if err := tx.Commit(ctx); err != nil {
		return Result{}, fmt.Errorf("commit ledger tx: %w", err)
	}
	if len(diff.Fields) > 0 {
		s.logger.WarnContext(ctx, mismatchMessage,
			"oldTier", diff.Old.Tier, "newTier", diff.New.Tier, "fields", diff.Fields)
	}
	return res, nil
}

func (s *Service) apply(ctx context.Context, tx pgx.Tx, userID string, c Change) (Outcome, error) {
	if c.Event.ExternalEventID != "" {
		seen, err := s.store.EventExists(ctx, tx, c.Event.Source, c.Event.ExternalEventID)
		if err != nil {
			return "", err
		}
		if seen {
			return OutcomeDuplicate, nil
		}
	}

	outcome, detail, err := s.applyGrant(ctx, tx, userID, c)
	if err != nil {
		return "", err
	}
	if c.MustOwn && outcome == OutcomeRejected && !c.Reject {
		return "", ErrGrantOwnedByOther
	}

	e := c.Event
	e.UserID, e.GrantExternalID, e.Outcome, e.Detail = userID, c.ExternalID, outcome, detail
	if e.OccurredAt.IsZero() {
		e.OccurredAt = s.now()
	}
	// ErrDuplicateEvent here means another transaction recorded the id after
	// the check above, so the grant change has to be rolled back.
	if err := s.store.AppendEvent(ctx, tx, e); err != nil {
		return "", err
	}
	return outcome, nil
}

var noGrantChange = []byte(`{"grantChange":"none"}`)

func (s *Service) applyGrant(ctx context.Context, tx pgx.Tx, userID string, c Change) (Outcome, []byte, error) {
	if c.Reject {
		return OutcomeRejected, nil, nil
	}
	var existing *Grant
	if c.ExternalID != "" {
		g, err := s.store.FindBySourceExternalID(ctx, tx, c.Source, c.ExternalID)
		switch {
		case err == nil:
			existing = &g
		case !errors.Is(err, ErrGrantNotFound):
			return "", nil, err
		}
	}
	if existing != nil && existing.UserID != userID {
		return OutcomeRejected, nil, nil
	}
	if c.Mutate == nil {
		return OutcomeApplied, noGrantChange, nil
	}
	if existing != nil && c.EventAt.Before(existing.LastEventAt) {
		return OutcomeIgnoredStale, nil, nil
	}

	var arg *Grant
	if existing != nil {
		copied := *existing
		arg = &copied
	}
	desired := c.Mutate(arg)
	if desired == nil {
		return OutcomeApplied, noGrantChange, nil
	}
	if c.ExternalID == "" {
		return "", nil, errors.New("entitlements: change has no grant key")
	}
	g := *desired
	g.UserID, g.Source, g.ExternalID, g.LastEventAt = userID, c.Source, c.ExternalID, c.EventAt
	if c.KeepLastEventAt && existing != nil {
		g.LastEventAt = existing.LastEventAt
	}
	stored, err := s.store.Upsert(ctx, tx, g)
	if errors.Is(err, ErrGrantOwnedByOther) {
		return OutcomeRejected, nil, nil
	}
	if err != nil {
		return "", nil, err
	}

	detail, err := json.Marshal(struct {
		Old *grantState `json:"old,omitempty"`
		New *grantState `json:"new"`
	}{Old: stateOf(existing), New: stateOf(&stored)})
	if err != nil {
		return "", nil, fmt.Errorf("encode event detail: %w", err)
	}
	return OutcomeApplied, detail, nil
}

// grantState is the part of a grant recorded in event detail. It must stay free
// of personal data and ids.
type grantState struct {
	Status    Status     `json:"status"`
	Tier      Tier       `json:"tier"`
	PeriodEnd *time.Time `json:"periodEnd"`
}

func stateOf(g *Grant) *grantState {
	if g == nil {
		return nil
	}
	st := &grantState{Status: g.Status, Tier: g.Tier}
	if g.PeriodEnd != nil {
		end := g.PeriodEnd.UTC()
		st.PeriodEnd = &end
	}
	return st
}

func (s *Service) compareCache(ctx context.Context, tx pgx.Tx, userID string, cache Cache, source EventSource) (comparison, error) {
	grants, err := s.store.ListByUser(ctx, tx, userID)
	if err != nil {
		return comparison{}, err
	}
	now := s.now()
	diff := compare(cache, Resolve(grants, now), now)
	if len(diff.Fields) == 0 {
		return diff, nil
	}
	detail, err := json.Marshal(struct {
		Old    accessState `json:"old"`
		New    accessState `json:"new"`
		Fields []string    `json:"fields"`
	}{diff.Old, diff.New, diff.Fields})
	if err != nil {
		return comparison{}, fmt.Errorf("encode mismatch detail: %w", err)
	}
	err = s.store.AppendEvent(ctx, tx, Event{
		UserID:     userID,
		Source:     source,
		EventType:  shadowCompareEventType,
		Outcome:    OutcomeShadowMismatch,
		Detail:     detail,
		OccurredAt: now,
	})
	return diff, err
}

func lockCache(ctx context.Context, tx pgx.Tx, userID string) (Cache, error) {
	var (
		c                                   Cache
		tier, lifetimeTier                  string
		productID, otid, lifetimeOriginalID *string
	)
	err := tx.QueryRow(ctx, `SELECT tier, subscription_expiry, grace_period_expiry, subscription_product_id,
	subscription_in_trial, subscription_auto_renew, original_transaction_id,
	lifetime_tier, lifetime_original_transaction_id, lifetime_purchased_at
FROM users WHERE user_id = $1 FOR UPDATE`, userID).Scan(
		&tier, &c.SubscriptionExpiry, &c.GracePeriodExpiry, &productID,
		&c.SubscriptionInTrial, &c.SubscriptionAutoRenew, &otid,
		&lifetimeTier, &lifetimeOriginalID, &c.LifetimePurchasedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Cache{}, ErrUserNotFound
	}
	if err != nil {
		return Cache{}, fmt.Errorf("lock user: %w", err)
	}
	c.Tier, c.LifetimeTier = Tier(tier), Tier(lifetimeTier)
	c.SubscriptionProductID = deref(productID)
	c.OriginalTransactionID = deref(otid)
	c.LifetimeOriginalTransactionID = deref(lifetimeOriginalID)
	return c, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// Record appends an event that belongs to no user and changes no grant. Its
// Outcome must be no_user, rejected or ignored; UserID is ignored. It returns
// OutcomeDuplicate, recording nothing, when the external event id is known.
func (s *Service) Record(ctx context.Context, e Event) (Outcome, error) {
	if e.Outcome != OutcomeNoUser && e.Outcome != OutcomeRejected && e.Outcome != OutcomeIgnored {
		return "", fmt.Errorf("entitlements: cannot record outcome %q without a user", e.Outcome)
	}
	e.UserID = ""
	if e.OccurredAt.IsZero() {
		e.OccurredAt = s.now()
	}
	err := s.store.AppendEvent(ctx, s.db, e)
	if errors.Is(err, ErrDuplicateEvent) {
		return OutcomeDuplicate, nil
	}
	if err != nil {
		return "", err
	}
	return e.Outcome, nil
}

// Owner returns the user holding the grant with externalID under one of the
// sources, or ErrGrantNotFound.
func (s *Service) Owner(ctx context.Context, externalID string, sources ...Source) (string, error) {
	for _, source := range sources {
		g, err := s.store.FindBySourceExternalID(ctx, s.db, source, externalID)
		if errors.Is(err, ErrGrantNotFound) {
			continue
		}
		if err != nil {
			return "", err
		}
		return g.UserID, nil
	}
	return "", ErrGrantNotFound
}
