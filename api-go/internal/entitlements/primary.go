package entitlements

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Errors returned by the writes that update the users row.
var (
	// ErrTransactionClaimed means the Apple original transaction id to be
	// cached belongs to another users row. Nothing was written.
	ErrTransactionClaimed = errors.New("entitlements: original transaction id claimed by another user")
	// ErrNoGrants means the user has no grant, so the users row was left alone.
	ErrNoGrants = errors.New("entitlements: user has no grants")
)

// Seeder prepares the changes that record what a users row already gives, for
// access the ledger may not hold. It runs before the transaction; the returned
// function runs on the locked row. Its errors must not embed user ids.
type Seeder func(ctx context.Context, userID string) (func(Cache) []Change, error)

// ServiceOption configures a Service.
type ServiceOption func(*Service)

// WithSeeder makes Write record access the users row gives and the ledger does
// not hold, before it applies its own changes.
func WithSeeder(seed Seeder) ServiceOption {
	return func(s *Service) { s.seeder = seed }
}

// WriteResult describes a committed write of the users cache.
type WriteResult struct {
	// Outcomes holds one entry per built change, in order.
	Outcomes []Outcome
	// Before and After are the users row around the write.
	Before, After Cache
	// Grants are all the user's grants after the write.
	Grants []Grant
}

// Unrecorded returns the seed changes that must be applied so that no access
// the users row gives at now is missing from grants: all of them for a user
// with no grants, otherwise only an Apple transaction with no grant of its own.
// A grant that exists, even revoked or expired, is never seeded over.
func Unrecorded(grants []Grant, seed []Change, now time.Time) []Change {
	held := make(map[Source]map[string]bool, len(grants))
	for _, g := range grants {
		if held[g.Source] == nil {
			held[g.Source] = map[string]bool{}
		}
		held[g.Source][g.ExternalID] = true
	}
	var out []Change
	for _, c := range seed {
		apple := c.Source == SourceApple || c.Source == SourceAppleLifetime
		if c.Mutate == nil || held[c.Source][c.ExternalID] || (len(grants) > 0 && !apple) {
			continue
		}
		g := c.Mutate(nil)
		if g == nil {
			continue
		}
		desired := *g
		desired.Source = c.Source
		if desired.GivesAccessAt(now) {
			out = append(out, c)
		}
	}
	return out
}

// Project returns the users row for the grants at now. The subscription fields
// describe the best non-lifetime grant and the lifetime fields the lifetime
// grants, so a subscription under an equal or higher lifetime tier stays
// recorded and either can be removed without the other. current supplies the
// original transaction id to keep when no Apple subscription gives access.
func Project(current Cache, grants []Grant, now time.Time) Cache {
	var subs, lifetimes []Grant
	for _, g := range grants {
		if g.IsLifetime() {
			lifetimes = append(lifetimes, g)
		} else {
			subs = append(subs, g)
		}
	}
	sub, life := Resolve(subs, now), Resolve(lifetimes, now)
	c := Cache{
		Tier:                          sub.Tier,
		SubscriptionExpiry:            sub.SubscriptionExpiry,
		GracePeriodExpiry:             sub.GracePeriodExpiry,
		SubscriptionProductID:         sub.SubscriptionProductID,
		SubscriptionInTrial:           sub.SubscriptionInTrial,
		OriginalTransactionID:         appleTransactionID(current.OriginalTransactionID, subs, now),
		LifetimeTier:                  life.LifetimeTier,
		LifetimeOriginalTransactionID: life.LifetimeOriginalTransactionID,
		LifetimePurchasedAt:           life.LifetimePurchasedAt,
	}
	if life.Tier.rank() > c.Tier.rank() {
		c.Tier = life.Tier
	}
	if sub.Source == SourceApple || sub.Source == SourceStripe || sub.Source == SourceGoogle {
		autoRenew := sub.AutoRenew
		c.SubscriptionAutoRenew = &autoRenew
	}
	return c
}

func appleTransactionID(current string, subs []Grant, now time.Time) string {
	var apple []Grant
	for _, g := range subs {
		if g.Source == SourceApple {
			apple = append(apple, g)
		}
	}
	if w := winner(apple, now); w != nil {
		return w.ExternalID
	}
	if current != "" || len(apple) == 0 {
		return current
	}
	latest := apple[0]
	for _, g := range apple[1:] {
		if g.LastEventAt.After(latest.LastEventAt) {
			latest = g
		}
	}
	return latest.ExternalID
}

// Write makes the ledger the writer of the users row: in one transaction it
// locks the row, applies the built changes to the user's grants, appends the
// events, and writes Project of all the grants to the row, bumping its version.
// Changes already recorded are skipped, and the row is still rewritten. It
// returns ErrUserNotFound, ErrTransactionClaimed, or ErrGrantOwnedByOther for a
// MustOwn change, in each case having written nothing.
func (s *Service) Write(ctx context.Context, userID string, build Builder) (WriteResult, error) {
	var seed func(Cache) []Change
	if s.seeder != nil {
		var err error
		if seed, err = s.seeder(ctx, userID); err != nil {
			return WriteResult{}, fmt.Errorf("prepare seed: %w", err)
		}
	}
	return s.write(ctx, userID, seed, build, false)
}

// Refresh is Write with no changes and no seeding, for a user whose grants may
// have ended. It returns ErrNoGrants, writing nothing, when there are none.
func (s *Service) Refresh(ctx context.Context, userID string) (WriteResult, error) {
	return s.write(ctx, userID, nil, func(Cache, []Grant) ([]Change, error) { return nil, nil }, true)
}

func (s *Service) write(ctx context.Context, userID string, seed func(Cache) []Change, build Builder, needGrants bool) (WriteResult, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return WriteResult{}, fmt.Errorf("begin ledger tx: %w", err)
	}
	defer tx.Rollback(context.WithoutCancel(ctx)) //nolint:errcheck // no-op after Commit

	before, err := lockCache(ctx, tx, userID)
	if err != nil {
		return WriteResult{}, err
	}
	grants, err := s.store.ListByUser(ctx, tx, userID)
	if err != nil {
		return WriteResult{}, err
	}
	if needGrants && len(grants) == 0 {
		return WriteResult{}, ErrNoGrants
	}
	if seed != nil {
		missing := Unrecorded(grants, seed(before), s.now())
		for _, c := range missing {
			if _, err := s.apply(ctx, tx, userID, c); err != nil {
				return WriteResult{}, err
			}
		}
		if len(missing) > 0 {
			if grants, err = s.store.ListByUser(ctx, tx, userID); err != nil {
				return WriteResult{}, err
			}
		}
	}
	changes, err := build(before, grants)
	if err != nil {
		return WriteResult{}, fmt.Errorf("build changes: %w", err)
	}

	res := WriteResult{Before: before}
	for _, c := range changes {
		outcome, err := s.apply(ctx, tx, userID, c)
		if err != nil {
			return WriteResult{}, err
		}
		res.Outcomes = append(res.Outcomes, outcome)
	}
	if res.Grants, err = s.store.ListByUser(ctx, tx, userID); err != nil {
		return WriteResult{}, err
	}
	res.After = Project(before, res.Grants, s.now())
	if err := writeCache(ctx, tx, userID, res.After); err != nil {
		return WriteResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return WriteResult{}, fmt.Errorf("commit ledger tx: %w", err)
	}
	return res, nil
}

const originalTransactionIndex = "users_original_transaction_id_unique"

func writeCache(ctx context.Context, tx pgx.Tx, userID string, c Cache) error {
	_, err := tx.Exec(ctx, `UPDATE users SET tier = $2, subscription_expiry = $3, grace_period_expiry = $4,
	subscription_product_id = $5, subscription_in_trial = $6, subscription_auto_renew = $7,
	original_transaction_id = $8, lifetime_tier = $9, lifetime_original_transaction_id = $10,
	lifetime_purchased_at = $11, version = version + 1
WHERE user_id = $1`,
		userID, string(c.Tier.normalised()), c.SubscriptionExpiry, c.GracePeriodExpiry,
		nullable(c.SubscriptionProductID), c.SubscriptionInTrial, c.SubscriptionAutoRenew,
		nullable(c.OriginalTransactionID), string(c.LifetimeTier.normalised()), nullable(c.LifetimeOriginalTransactionID),
		c.LifetimePurchasedAt)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.ConstraintName == originalTransactionIndex {
		return ErrTransactionClaimed
	}
	if err != nil {
		return fmt.Errorf("write subscription cache: %w", err)
	}
	return nil
}
