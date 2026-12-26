package billing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
)

var (
	errInvalidPlan      = errors.New("billing: unknown plan")
	errNoBillingAccount = errors.New("billing: user has no stripe customer")
)

// alreadySubscribedError refuses a checkout that would bill a user twice.
type alreadySubscribedError struct{ source entitlements.Source }

func (e *alreadySubscribedError) Error() string { return "billing: already subscribed" }

// appStorePrefix starts every App Store product id.
const appStorePrefix = "uk.towncrierapp."

// blockingSource returns the payment source that already covers the user for
// good or renews by itself. The users row is read too, for an Apple purchase the
// ledger does not hold yet.
func blockingSource(p *profiles.UserProfile, grants []entitlements.Grant, now time.Time) entitlements.Source {
	var renewing entitlements.Source
	known := map[string]bool{}
	for _, g := range grants {
		known[g.ExternalID] = true
		if !covers(g, now) {
			continue
		}
		if g.IsLifetime() {
			return g.Source
		}
		renewing = g.Source
	}
	if id := p.LifetimeOriginalTransactionID; id != nil && p.LifetimeTier.IsPaid() && !known[*id] {
		return entitlements.SourceAppleLifetime
	}
	id, product := p.OriginalTransactionID, p.SubscriptionProductID
	autoRenew := p.SubscriptionAutoRenew == nil || *p.SubscriptionAutoRenew
	if renewing == "" && id != nil && !known[*id] && product != nil && strings.HasPrefix(*product, appStorePrefix) &&
		autoRenew && p.EffectiveTier(now).IsPaid() {
		return entitlements.SourceApple
	}
	return renewing
}

// checkout returns the URL of a Checkout Session for the plan.
func (s *Service) checkout(ctx context.Context, userID, planKey string) (string, error) {
	pl, ok := plans[planKey]
	if !ok {
		return "", errInvalidPlan
	}
	profile, err := s.users.Get(ctx, userID)
	if err != nil {
		return "", fmt.Errorf("load profile: %w", err)
	}
	grants, err := s.ledger.Grants(ctx, userID)
	if err != nil {
		return "", fmt.Errorf("list grants: %w", err)
	}
	now := s.now()
	if source := blockingSource(profile, grants, now); source != "" {
		return "", &alreadySubscribedError{source}
	}

	params := SessionParams{
		UserID:     userID,
		Plan:       pl.key,
		PriceID:    s.cfg.Prices.priceID(pl.key),
		Lifetime:   pl.lifetime(),
		SuccessURL: s.cfg.WebBaseURL + "/settings?checkout=success",
		CancelURL:  s.cfg.WebBaseURL + "/settings?checkout=cancelled",
		TermsURL:   s.cfg.WebBaseURL + "/legal/terms",
	}
	if !pl.lifetime() && !hadTrial(grants) {
		params.TrialDays = trialDays
	}

	stale := profile.StripeCustomerID
	if stale != nil {
		params.CustomerID = *stale
	} else if params.CustomerID, err = s.createCustomer(ctx, profile, nil); err != nil {
		return "", err
	}
	id, url, err := s.createSession(ctx, params, grants)
	if errors.Is(err, ErrCustomerMissing) && stale != nil {
		if params.CustomerID, err = s.createCustomer(ctx, profile, stale); err != nil {
			return "", err
		}
		id, url, err = s.createSession(ctx, params, grants)
	}
	if err != nil {
		return "", err
	}

	_, err = s.ledger.Note(ctx, userID, entitlements.Event{
		Source:          entitlements.EventSourceCheckout,
		EventType:       checkoutCreated,
		GrantExternalID: id,
		Outcome:         entitlements.OutcomeApplied,
	})
	if err != nil {
		return "", fmt.Errorf("record checkout: %w", err)
	}
	return url, nil
}

// hadTrial reports whether the user has had their one free trial. A trial that
// was refused for a non-UK card gave no access, so it does not count.
func hadTrial(grants []entitlements.Grant) bool {
	for _, g := range grants {
		if g.HadTrial && g.RevokeReason != entitlements.RevokeNonUKCard {
			return true
		}
	}
	return false
}

func (s *Service) createCustomer(ctx context.Context, p *profiles.UserProfile, stale *string) (string, error) {
	var email, previous string
	if p.Email != nil {
		email = *p.Email
	}
	if stale != nil {
		previous = *stale
	}
	id, err := s.stripe.CreateCustomer(ctx, p.UserID, email, idempotencyKey("customer", p.UserID, email, previous))
	if err != nil {
		return "", err
	}
	stored, err := s.users.SetStripeCustomerID(ctx, p.UserID, stale, id)
	if err != nil {
		return "", fmt.Errorf("store stripe customer: %w", err)
	}
	return stored, nil
}

// createSession keys the request on everything sent, the user's grants and the
// hour: a double click gets the same session, while a changed plan, a finished
// purchase or a later visit gets a new one.
func (s *Service) createSession(ctx context.Context, p SessionParams, grants []entitlements.Grant) (string, string, error) {
	sent, err := json.Marshal(p)
	if err != nil {
		return "", "", fmt.Errorf("encode checkout params: %w", err)
	}
	parts := []string{"checkout", string(sent), s.now().UTC().Format("2006-01-02T15")}
	for _, g := range grants {
		parts = append(parts, string(g.Source), g.ExternalID, string(g.Status))
	}
	return s.stripe.CreateCheckoutSession(ctx, p, idempotencyKey(parts...))
}

// portal returns the URL of a Customer Portal session.
func (s *Service) portal(ctx context.Context, userID string) (string, error) {
	profile, err := s.profile(ctx, userID)
	if err != nil {
		return "", err
	}
	if profile == nil || profile.StripeCustomerID == nil {
		return "", errNoBillingAccount
	}
	url, err := s.stripe.CreatePortalSession(ctx, *profile.StripeCustomerID, s.cfg.WebBaseURL+"/settings")
	if errors.Is(err, ErrCustomerMissing) {
		return "", errNoBillingAccount
	}
	return url, err
}
