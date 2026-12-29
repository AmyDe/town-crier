package playbilling

import (
	"context"
	"errors"
	"fmt"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
)

// ownerHints is what a purchase says about whose it is. Any field can be empty.
type ownerHints struct {
	token            string
	accountID        string
	linkedToken      string
	expiredAccountID string
	expiredToken     string
}

// owner returns the profile the purchase belongs to, or nil when nobody can be
// named. The order matters: the account id says who was signed in at the moment
// of buying, so it outranks the holder of the replaced token.
func (s *Service) owner(ctx context.Context, h ownerHints, callerUserID string) (*profiles.UserProfile, error) {
	rules := []func() (*profiles.UserProfile, error){
		func() (*profiles.UserProfile, error) { return s.holder(ctx, h.token) },
		func() (*profiles.UserProfile, error) { return s.byAccountID(ctx, h.accountID) },
		func() (*profiles.UserProfile, error) { return s.holder(ctx, h.linkedToken) },
		func() (*profiles.UserProfile, error) { return s.byAccountID(ctx, h.expiredAccountID) },
		func() (*profiles.UserProfile, error) { return s.holder(ctx, h.expiredToken) },
		func() (*profiles.UserProfile, error) { return s.profile(ctx, callerUserID) },
	}
	for _, rule := range rules {
		if p, err := rule(); err != nil || p != nil {
			return p, err
		}
	}
	return nil, nil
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

func (s *Service) byAccountID(ctx context.Context, accountID string) (*profiles.UserProfile, error) {
	if accountID == "" {
		return nil, nil
	}
	p, err := s.tokens.GetByAppAccountToken(ctx, accountID)
	if errors.Is(err, profiles.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("find subscriber by account id: %w", err)
	}
	return p, nil
}

// holderID returns the user holding the Google Play grant for token, or "".
func (s *Service) holderID(ctx context.Context, token string) (string, error) {
	if token == "" {
		return "", nil
	}
	userID, err := s.ledger.Owner(ctx, token, entitlements.SourceGoogle, entitlements.SourceGoogleLifetime)
	if errors.Is(err, entitlements.ErrGrantNotFound) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("find purchase holder: %w", err)
	}
	return userID, nil
}

func (s *Service) holder(ctx context.Context, token string) (*profiles.UserProfile, error) {
	userID, err := s.holderID(ctx, token)
	if err != nil {
		return nil, err
	}
	return s.profile(ctx, userID)
}
