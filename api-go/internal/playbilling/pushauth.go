package playbilling

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/auth0/go-jwt-middleware/v3/core"
	"github.com/auth0/go-jwt-middleware/v3/jwks"
	"github.com/auth0/go-jwt-middleware/v3/validator"
)

const (
	googleKeysURL   = "https://www.googleapis.com/oauth2/v3/certs"
	googleIssuer    = "https://accounts.google.com"
	pushKeyCacheTTL = 15 * time.Minute
	pushClockSkew   = 30 * time.Second
)

// errPushKeysUnavailable means the sender could not be checked, so the message
// must be delivered again.
var errPushKeysUnavailable = errors.New("playbilling: google signing keys unavailable")

// pushVerifier checks the bearer token on a Pub/Sub push.
type pushVerifier interface {
	verify(ctx context.Context, token string) error
}

// oidcVerifier accepts Google-signed tokens for one audience from one service
// account. Both matter: any Google Cloud customer can mint a token with our
// audience.
type oidcVerifier struct {
	validator *validator.Validator
}

type pushIdentity struct {
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	want          string
}

func (p *pushIdentity) Validate(context.Context) error {
	if p.Email != p.want || !p.EmailVerified {
		return errors.New("token is not from the push service account")
	}
	return nil
}

// newOIDCVerifier makes no request: the keys are fetched on first use.
func newOIDCVerifier(audience, serviceAccount, keysURL string, client *http.Client) (*oidcVerifier, error) {
	if audience == "" || serviceAccount == "" {
		return nil, errors.New("push audience and service account are required")
	}
	issuer, err := url.Parse(googleIssuer)
	if err != nil {
		return nil, fmt.Errorf("parse issuer url: %w", err)
	}
	keys, err := url.Parse(keysURL)
	if err != nil {
		return nil, fmt.Errorf("parse keys url: %w", err)
	}
	provider, err := jwks.NewCachingProvider(
		jwks.WithIssuerURL(issuer),
		jwks.WithCustomJWKSURI(keys),
		jwks.WithCustomClient(client),
		jwks.WithCacheTTL(pushKeyCacheTTL),
	)
	if err != nil {
		return nil, fmt.Errorf("build jwks provider: %w", err)
	}
	v, err := validator.New(
		validator.WithKeyFunc(provider.KeyFunc),
		validator.WithAlgorithm(validator.RS256),
		validator.WithIssuers([]string{googleIssuer, "accounts.google.com"}),
		validator.WithAudience(audience),
		validator.WithAllowedClockSkew(pushClockSkew),
		validator.WithCustomClaims(func() *pushIdentity { return &pushIdentity{want: serviceAccount} }),
	)
	if err != nil {
		return nil, fmt.Errorf("build jwt validator: %w", err)
	}
	return &oidcVerifier{validator: v}, nil
}

func (o *oidcVerifier) verify(ctx context.Context, token string) error {
	validated, err := o.validator.ValidateToken(ctx, token)
	var invalid *core.ValidationError
	if errors.As(err, &invalid) && invalid.Code == core.ErrorCodeJWKSFetchFailed {
		return fmt.Errorf("%w: %w", errPushKeysUnavailable, err)
	}
	if err != nil {
		return fmt.Errorf("validate push token: %w", err)
	}
	// The library accepts a token that never expires.
	claims, ok := validated.(*validator.ValidatedClaims)
	if !ok || claims.RegisteredClaims.Expiry == 0 {
		return errors.New("push token has no expiry")
	}
	return nil
}
