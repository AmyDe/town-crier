// Package googleauth gets OAuth2 access tokens for a Google service account
// with the two-legged JWT-bearer flow.
package googleauth

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// ErrInvalidServiceAccount reports that a service-account JSON is malformed or
// does not carry a usable client email, token URI and RSA private key.
var ErrInvalidServiceAccount = errors.New("googleauth: invalid service account")

// ServiceAccountError says why NewProvider rejected a service-account JSON. It
// matches ErrInvalidServiceAccount and the cause in Err.
type ServiceAccountError struct {
	// Err is the cause, without any package prefix.
	Err error
}

func (e *ServiceAccountError) Error() string {
	return ErrInvalidServiceAccount.Error() + ": " + e.Err.Error()
}

// Unwrap exposes the sentinel and the cause to errors.Is and errors.As.
func (e *ServiceAccountError) Unwrap() []error {
	return []error{ErrInvalidServiceAccount, e.Err}
}

//nolint:gosec // G101: OAuth grant-type URI, not a hardcoded secret.
const jwtBearerGrant = "urn:ietf:params:oauth:grant-type:jwt-bearer"

// assertionTTL is the longest lifetime Google accepts for an assertion.
const assertionTTL = time.Hour

// tokenExpiryMargin refreshes a token before it expires, to absorb clock skew
// and the latency of the request that carries it.
const tokenExpiryMargin = 60 * time.Second

const maxTokenRespBytes = 64 << 10

type serviceAccount struct {
	ClientEmail string `json:"client_email"`
	PrivateKey  string `json:"private_key"`
	TokenURI    string `json:"token_uri"`
}

type jwtHeader struct {
	Alg string `json:"alg"`
	Typ string `json:"typ"`
}

type jwtClaims struct {
	Iss   string `json:"iss"`
	Scope string `json:"scope"`
	Aud   string `json:"aud"`
	Iat   int64  `json:"iat"`
	Exp   int64  `json:"exp"`
}

type tokenResponse struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   int    `json:"expires_in"`
}

// Provider gets and caches access tokens of one service account for one scope.
// It is safe for concurrent use.
type Provider struct {
	key         *rsa.PrivateKey
	clientEmail string
	tokenURI    string
	scope       string
	http        *http.Client
	now         func() time.Time

	mu        sync.Mutex
	cached    string
	expiresAt time.Time
}

// NewProvider parses a service-account JSON and returns a Provider of tokens for
// scope. httpClient calls the token endpoint named in the JSON and must set a
// timeout; now is the clock. The error is a *ServiceAccountError.
func NewProvider(saJSON []byte, scope string, httpClient *http.Client, now func() time.Time) (*Provider, error) {
	var sa serviceAccount
	if err := json.Unmarshal(saJSON, &sa); err != nil {
		return nil, &ServiceAccountError{Err: fmt.Errorf("parse json: %w", err)}
	}
	if sa.ClientEmail == "" {
		return nil, &ServiceAccountError{Err: errors.New("client_email is empty")}
	}
	if sa.TokenURI == "" {
		return nil, &ServiceAccountError{Err: errors.New("token_uri is empty")}
	}
	key, err := parseRSAPrivateKey([]byte(sa.PrivateKey))
	if err != nil {
		return nil, &ServiceAccountError{Err: err}
	}
	return &Provider{
		key:         key,
		clientEmail: sa.ClientEmail,
		tokenURI:    sa.TokenURI,
		scope:       scope,
		http:        httpClient,
		now:         now,
	}, nil
}

func parseRSAPrivateKey(pemBytes []byte) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode(pemBytes)
	if block == nil {
		return nil, errors.New("private_key is not PEM")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse pkcs8 private key: %w", err)
	}
	key, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("private_key is not an RSA key")
	}
	return key, nil
}

// Token returns the cached access token, or gets a new one when none is held or
// the cached one is close to expiry. A failure is not cached. Errors carry no
// package prefix, so that the caller can add its own; the error for a non-2xx
// reply includes the response body.
func (p *Provider) Token(ctx context.Context) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	now := p.now()
	if p.cached != "" && now.Before(p.expiresAt) {
		return p.cached, nil
	}

	token, lifetime, err := p.fetch(ctx, now)
	if err != nil {
		return "", err
	}
	p.cached = token
	p.expiresAt = now.Add(lifetime - tokenExpiryMargin)
	return token, nil
}

func (p *Provider) fetch(ctx context.Context, now time.Time) (token string, lifetime time.Duration, err error) {
	assertion, err := p.mintAssertion(now)
	if err != nil {
		return "", 0, err
	}

	form := url.Values{
		"grant_type": {jwtBearerGrant},
		"assertion":  {assertion},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.tokenURI, strings.NewReader(form.Encode()))
	if err != nil {
		return "", 0, fmt.Errorf("build token request: %w", err)
	}
	req.Header.Set("content-type", "application/x-www-form-urlencoded")

	resp, err := p.http.Do(req)
	if err != nil {
		return "", 0, fmt.Errorf("token request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxTokenRespBytes))
	if err != nil {
		return "", 0, fmt.Errorf("read token response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", 0, fmt.Errorf("token endpoint status %d: %s", resp.StatusCode, string(body))
	}

	var parsed tokenResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", 0, fmt.Errorf("parse token response: %w", err)
	}
	if parsed.AccessToken == "" {
		return "", 0, errors.New("token response carried no access_token")
	}
	return parsed.AccessToken, time.Duration(parsed.ExpiresIn) * time.Second, nil
}

func (p *Provider) mintAssertion(now time.Time) (string, error) {
	headerJSON, err := json.Marshal(jwtHeader{Alg: "RS256", Typ: "JWT"})
	if err != nil {
		return "", fmt.Errorf("marshal jwt header: %w", err)
	}
	claimsJSON, err := json.Marshal(jwtClaims{
		Iss:   p.clientEmail,
		Scope: p.scope,
		Aud:   p.tokenURI,
		Iat:   now.Unix(),
		Exp:   now.Add(assertionTTL).Unix(),
	})
	if err != nil {
		return "", fmt.Errorf("marshal jwt claims: %w", err)
	}

	signingInput := base64.RawURLEncoding.EncodeToString(headerJSON) + "." +
		base64.RawURLEncoding.EncodeToString(claimsJSON)

	digest := sha256.Sum256([]byte(signingInput))
	sig, err := rsa.SignPKCS1v15(rand.Reader, p.key, crypto.SHA256, digest[:])
	if err != nil {
		return "", fmt.Errorf("sign jwt: %w", err)
	}
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}
