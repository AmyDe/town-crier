// Package ledgerbackfill writes subscription ledger grants for the entitlements
// already stored on users rows (WORKER_MODE=subscription-ledger-backfill). It
// never writes the users row and is safe to re-run in every ledger mode.
package ledgerbackfill

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/offercodes"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptions"
)

// eventAt dates every backfill change at the Unix epoch, so any live event wins
// and a re-run still refreshes grants that only the backfill has written.
var eventAt = time.Unix(0, 0).UTC()

type candidateStore interface {
	Candidates(ctx context.Context, backfilledAt time.Time) ([]string, error)
}

type redemptionReader interface {
	RedeemedByUserID(ctx context.Context, userID string) ([]offercodes.RedeemedOfferCode, error)
}

type ledger interface {
	ApplyFunc(ctx context.Context, userID string, build entitlements.Builder) (entitlements.Result, error)
}

// Runner backfills the ledger.
type Runner struct {
	candidates  candidateStore
	redemptions redemptionReader
	ledger      ledger
	logger      *slog.Logger
	now         func() time.Time
	// ledgerWrites means the users row is derived from the ledger.
	ledgerWrites bool
}

// Option configures a Runner.
type Option func(*Runner)

// LedgerAuthoritative is for primary ledger mode, where the users row is
// derived from the ledger: the run only records access the ledger does not hold
// and expires nothing.
func LedgerAuthoritative() Option {
	return func(r *Runner) { r.ledgerWrites = true }
}

// New returns a Runner. now decides whether a stored entitlement is still live.
func New(candidates candidateStore, redemptions redemptionReader, l ledger, logger *slog.Logger, now func() time.Time, opts ...Option) *Runner {
	r := &Runner{candidates: candidates, redemptions: redemptions, ledger: l, logger: logger, now: now}
	for _, opt := range opts {
		opt(r)
	}
	return r
}

// Seeder classifies a users row the same way the backfill does, for
// entitlements.WithSeeder.
func Seeder(redemptions redemptionReader, now func() time.Time) entitlements.Seeder {
	return func(ctx context.Context, userID string) (func(entitlements.Cache) []entitlements.Change, error) {
		redeemed, err := loadRedemptions(ctx, redemptions, userID)
		if err != nil {
			return nil, err
		}
		return func(cache entitlements.Cache) []entitlements.Change {
			seed := changes(userID, cache, nil, redeemed, now())
			for i := range seed {
				seed[i].Event.EventType = "seed"
			}
			return seed
		}, nil
	}
}

func loadRedemptions(ctx context.Context, reader redemptionReader, userID string) ([]offercodes.RedeemedOfferCode, error) {
	redeemed, err := reader.RedeemedByUserID(ctx, userID)
	if err != nil {
		// The store's wrapper names the user, so only its cause is returned.
		if cause := errors.Unwrap(err); cause != nil {
			err = cause
		}
		return nil, fmt.Errorf("load redemptions: %w", err)
	}
	return redeemed, nil
}

type totals struct {
	written, stale, rejected, mismatched, failed int
}

// Run visits every candidate user and returns how many were scanned and how
// many grants were written. A failed user is logged and skipped; the error
// reports how many failed.
func (r *Runner) Run(ctx context.Context) (users, written int, err error) {
	ids, err := r.candidates.Candidates(ctx, eventAt)
	if err != nil {
		return 0, 0, fmt.Errorf("list backfill candidates: %w", err)
	}
	var t totals
	for _, userID := range ids {
		if err := ctx.Err(); err != nil {
			return users, t.written, fmt.Errorf("backfill interrupted after %d users: %w", users, err)
		}
		users++
		r.backfill(ctx, userID, &t)
	}
	r.logger.InfoContext(ctx, "subscription ledger backfill complete",
		"users", users, "written", t.written, "stale", t.stale, "rejected", t.rejected,
		"mismatched", t.mismatched, "failed", t.failed)
	if t.failed > 0 {
		return users, t.written, fmt.Errorf("backfill failed for %d of %d users", t.failed, users)
	}
	return users, t.written, nil
}

func (r *Runner) backfill(ctx context.Context, userID string, t *totals) {
	redeemed, err := loadRedemptions(ctx, r.redemptions, userID)
	if err != nil {
		t.failed++
		r.logger.ErrorContext(ctx, "subscription ledger backfill failed for a user", "op", "load redemptions", "error", err)
		return
	}
	res, err := r.ledger.ApplyFunc(ctx, userID, func(cache entitlements.Cache, grants []entitlements.Grant) ([]entitlements.Change, error) {
		if r.ledgerWrites {
			return entitlements.Unrecorded(grants, changes(userID, cache, nil, redeemed, r.now()), r.now()), nil
		}
		return changes(userID, cache, grants, redeemed, r.now()), nil
	})
	if err != nil {
		t.failed++
		r.logger.ErrorContext(ctx, "subscription ledger backfill failed for a user", "op", "write ledger", "error", err)
		return
	}
	for _, o := range res.Outcomes {
		switch o {
		case entitlements.OutcomeApplied:
			t.written++
		case entitlements.OutcomeIgnoredStale:
			t.stale++
		case entitlements.OutcomeRejected:
			t.rejected++
		}
	}
	if len(res.MismatchedFields) > 0 {
		t.mismatched++
	}
}

// changes upserts the grants the users row describes and expires grants an
// earlier backfill wrote that the row no longer describes.
func changes(userID string, cache entitlements.Cache, existing []entitlements.Grant, redeemed []offercodes.RedeemedOfferCode, now time.Time) []entitlements.Change {
	var wanted []entitlements.Grant
	if g, ok := subscriptionGrant(userID, cache, redeemed, now); ok {
		wanted = append(wanted, g)
	}
	if g, ok := lifetimeGrant(cache); ok {
		wanted = append(wanted, g)
	}

	type key struct {
		source     entitlements.Source
		externalID string
	}
	kept := make(map[key]bool, len(wanted))
	event := entitlements.Event{Source: entitlements.EventSourceBackfill, EventType: "backfill"}
	var out []entitlements.Change
	for _, g := range wanted {
		kept[key{g.Source, g.ExternalID}] = true
		out = append(out, entitlements.Change{
			Source:     g.Source,
			ExternalID: g.ExternalID,
			EventAt:    eventAt,
			Mutate:     func(*entitlements.Grant) *entitlements.Grant { return &g },
			Event:      event,
		})
	}
	for _, g := range existing {
		live := g.Status == entitlements.StatusActive || g.Status == entitlements.StatusGrace
		if !live || !g.LastEventAt.Equal(eventAt) || kept[key{g.Source, g.ExternalID}] {
			continue
		}
		out = append(out, entitlements.Change{
			Source:     g.Source,
			ExternalID: g.ExternalID,
			EventAt:    eventAt,
			Mutate:     expire,
			Event:      event,
		})
	}
	return out
}

func expire(g *entitlements.Grant) *entitlements.Grant {
	if g == nil {
		return nil
	}
	g.Status, g.GraceUntil, g.InTrial = entitlements.StatusExpired, nil, false
	return g
}

func paid(t entitlements.Tier) bool {
	return t == entitlements.TierPersonal || t == entitlements.TierPro
}

// subscriptionGrant classifies the users row's subscription slot. A row with no
// product id was written by an offer code or an admin, even when an earlier
// Apple purchase left its original transaction id behind. A product id from
// outside the App Store is written only by the ledger, which therefore already
// holds that access, so it gives no grant.
func subscriptionGrant(userID string, c entitlements.Cache, redeemed []offercodes.RedeemedOfferCode, now time.Time) (entitlements.Grant, bool) {
	lifetimeCovers := c.LifetimeTier == entitlements.TierPro || c.LifetimeTier == c.Tier
	if !paid(c.Tier) || (c.SubscriptionExpiry == nil && lifetimeCovers) {
		return entitlements.Grant{}, false
	}
	if c.SubscriptionProductID != "" && !subscriptions.IsAppStoreProduct(c.SubscriptionProductID) {
		return entitlements.Grant{}, false
	}

	g := entitlements.Grant{
		Tier:       c.Tier,
		Status:     entitlements.StatusExpired,
		PeriodEnd:  c.SubscriptionExpiry,
		GraceUntil: c.GracePeriodExpiry,
	}
	switch {
	case c.SubscriptionExpiry == nil || c.SubscriptionExpiry.After(now):
		g.Status = entitlements.StatusActive
	case c.GracePeriodExpiry != nil && c.GracePeriodExpiry.After(now):
		g.Status = entitlements.StatusGrace
	}

	otid := c.OriginalTransactionID
	if otid != "" && c.SubscriptionProductID != "" {
		return appleGrant(g, c), true
	}
	if c.SubscriptionExpiry != nil && c.SubscriptionExpiry.Equal(profiles.AdminGrantExpiry) {
		return adminGrant(g, userID), true
	}
	if r, ok := redemptionEndingAt(redeemed, c.SubscriptionExpiry); ok {
		g.Tier = entitlements.Tier(r.Tier.String())
		g.Source, g.ExternalID = entitlements.SourceOfferCode, offercodes.GrantKey(r.Code, userID)
		return g, true
	}
	if otid != "" {
		return appleGrant(g, c), true
	}
	if r, ok := latestRedemption(redeemed); ok {
		g.Source, g.ExternalID = entitlements.SourceOfferCode, offercodes.GrantKey(r.Code, userID)
		return g, true
	}
	return adminGrant(g, userID), true
}

func appleGrant(g entitlements.Grant, c entitlements.Cache) entitlements.Grant {
	g.Source, g.ExternalID = entitlements.SourceApple, c.OriginalTransactionID
	g.ProductID = c.SubscriptionProductID
	if tier, err := subscriptions.TierForProduct(g.ProductID); err == nil {
		g.Tier = entitlements.Tier(tier.String())
	}
	// The table requires a period end for a monthly or yearly grant.
	if g.PeriodEnd != nil {
		g.BillingInterval = subscriptions.IntervalForProduct(g.ProductID)
	}
	g.InTrial, g.HadTrial = c.SubscriptionInTrial, c.SubscriptionInTrial
	g.AutoRenew = g.Status != entitlements.StatusExpired
	if c.SubscriptionAutoRenew != nil {
		g.AutoRenew = *c.SubscriptionAutoRenew
	}
	return g
}

func adminGrant(g entitlements.Grant, userID string) entitlements.Grant {
	g.Source, g.ExternalID = entitlements.SourceAdmin, "backfill:"+userID
	return g
}

func redemptionEndingAt(redeemed []offercodes.RedeemedOfferCode, end *time.Time) (offercodes.RedeemedOfferCode, bool) {
	for _, r := range redeemed {
		if end != nil && r.RedeemedAt != nil && r.RedeemedAt.UTC().AddDate(0, 0, r.DurationDays).Equal(*end) {
			return r, true
		}
	}
	return offercodes.RedeemedOfferCode{}, false
}

func latestRedemption(redeemed []offercodes.RedeemedOfferCode) (latest offercodes.RedeemedOfferCode, ok bool) {
	for _, r := range redeemed {
		if r.RedeemedAt != nil && (!ok || r.RedeemedAt.After(*latest.RedeemedAt)) {
			latest, ok = r, true
		}
	}
	return latest, ok
}

func lifetimeGrant(c entitlements.Cache) (entitlements.Grant, bool) {
	if c.LifetimeOriginalTransactionID == "" || !paid(c.LifetimeTier) {
		return entitlements.Grant{}, false
	}
	g := entitlements.Grant{
		Source:          entitlements.SourceAppleLifetime,
		ExternalID:      c.LifetimeOriginalTransactionID,
		Tier:            c.LifetimeTier,
		BillingInterval: entitlements.IntervalLifetime,
		Status:          entitlements.StatusActive,
		PurchasedAt:     c.LifetimePurchasedAt,
	}
	if g.Tier == entitlements.TierPro {
		g.ProductID = subscriptions.ProductProLifetime
	}
	return g, true
}
