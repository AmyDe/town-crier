package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/auth0/go-jwt-middleware/v3/validator"
)

func discardLogger() *slog.Logger { return slog.New(slog.DiscardHandler) }

func TestNewAuth0Validator_DenyAllWhenUnconfigured(t *testing.T) {
	t.Parallel()

	// With no Auth0 domain/audience the validator must deny every token rather
	// than fail open, without any network call.
	tests := []struct {
		name     string
		domain   string
		audience string
	}{
		{"both empty", "", ""},
		{"domain only", "town-crier.eu.auth0.com", ""},
		{"audience only", "", "https://api.towncrierapp.uk"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			v, err := NewAuth0Validator(tc.domain, tc.audience, discardLogger())
			if err != nil {
				t.Fatalf("NewAuth0Validator: %v", err)
			}
			if _, err := v.ValidateToken(context.Background(), "any-token"); !errors.Is(err, ErrUnconfigured) {
				t.Errorf("ValidateToken err = %v, want ErrUnconfigured", err)
			}
		})
	}
}

func TestNewAuth0Validator_ConfiguredBuildsRealValidator(t *testing.T) {
	t.Parallel()

	v, err := NewAuth0Validator("town-crier.eu.auth0.com", "https://api.towncrierapp.uk", discardLogger())
	if err != nil {
		t.Fatalf("NewAuth0Validator: %v", err)
	}
	if v == nil {
		t.Fatal("NewAuth0Validator returned nil validator")
	}

	// A cancelled context keeps any lazy JWKS fetch off the network.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = v.ValidateToken(ctx, "any-token")
	if err == nil {
		t.Fatal("ValidateToken accepted a malformed token")
	}
	if errors.Is(err, ErrUnconfigured) {
		t.Errorf("ValidateToken err = %v, want a validation error from the real validator", err)
	}
}

func TestClaimsFromValidated(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		claims  any
		want    string
		wantErr bool
	}{
		{
			name: "valid claims expose sub",
			claims: &validator.ValidatedClaims{
				RegisteredClaims: validator.RegisteredClaims{Subject: "auth0|abc123"},
			},
			want: "auth0|abc123",
		},
		{
			name: "empty subject is rejected",
			claims: &validator.ValidatedClaims{
				RegisteredClaims: validator.RegisteredClaims{Subject: ""},
			},
			wantErr: true,
		},
		{
			name:    "unexpected claims type is rejected",
			claims:  "not claims",
			wantErr: true,
		},
		{
			name:    "nil claims is rejected",
			claims:  nil,
			wantErr: true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, err := claimsFromValidated(tc.claims)
			if (err != nil) != tc.wantErr {
				t.Fatalf("claimsFromValidated err = %v, wantErr = %v", err, tc.wantErr)
			}
			if got.Subject != tc.want {
				t.Errorf("subject = %q, want %q", got.Subject, tc.want)
			}
		})
	}
}

func TestClaimsFromValidated_MapsCustomClaims(t *testing.T) {
	t.Parallel()

	in := &validator.ValidatedClaims{
		RegisteredClaims: validator.RegisteredClaims{Subject: "auth0|abc"},
		CustomClaims: &profileClaims{
			Email:            "u@example.com",
			EmailVerified:    true,
			SubscriptionTier: "Pro",
		},
	}
	got, err := claimsFromValidated(in)
	if err != nil {
		t.Fatalf("claimsFromValidated: %v", err)
	}
	if got.Email != "u@example.com" || !got.EmailVerified || got.SubscriptionTier != "Pro" {
		t.Errorf("custom claims not mapped: %+v", got)
	}
}

const (
	testIssuer   = "https://tenant.example/"
	testAudience = "https://api.example"
)

var testSigningKey = []byte("0123456789abcdef0123456789abcdef")

func signTestToken(t *testing.T, claims map[string]any) string {
	t.Helper()
	enc := base64.RawURLEncoding
	header, err := json.Marshal(map[string]string{"alg": "HS256", "typ": "JWT"})
	if err != nil {
		t.Fatalf("marshal header: %v", err)
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	signingInput := enc.EncodeToString(header) + "." + enc.EncodeToString(payload)
	mac := hmac.New(sha256.New, testSigningKey)
	mac.Write([]byte(signingInput))
	return signingInput + "." + enc.EncodeToString(mac.Sum(nil))
}

func newLocalValidator(t *testing.T) *Auth0Validator {
	t.Helper()
	inner, err := validator.New(
		validator.WithKeyFunc(func(context.Context) (any, error) { return testSigningKey, nil }),
		validator.WithAlgorithm(validator.HS256),
		validator.WithIssuer(testIssuer),
		validator.WithAudience(testAudience),
		validator.WithCustomClaims(func() validator.CustomClaims { return &profileClaims{} }),
	)
	if err != nil {
		t.Fatalf("validator.New: %v", err)
	}
	return &Auth0Validator{inner: inner}
}

func TestAuth0Validator_GrantType(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		gty     any
		wantErr bool
	}{
		{"client-credentials rejected", "client-credentials", true},
		{"no gty accepted", nil, false},
		{"password accepted", "password", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			claims := map[string]any{
				"iss": testIssuer,
				"aud": testAudience,
				"sub": "auth0|abc123",
				"exp": time.Now().Add(time.Hour).Unix(),
			}
			if tc.gty != nil {
				claims["gty"] = tc.gty
			}
			got, err := newLocalValidator(t).ValidateToken(context.Background(), signTestToken(t, claims))
			if tc.wantErr {
				if err == nil {
					t.Fatal("ValidateToken accepted a client-credentials token")
				}
				return
			}
			if err != nil {
				t.Fatalf("ValidateToken: %v", err)
			}
			if got.Subject != "auth0|abc123" {
				t.Errorf("Subject = %q", got.Subject)
			}
		})
	}
}
