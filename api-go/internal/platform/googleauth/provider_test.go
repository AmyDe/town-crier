package googleauth

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const testScope = "https://example.test/auth/one"

// newTestKeyPEM returns a fresh RSA-2048 key as a PKCS8 PEM block, with its
// public half to verify signatures.
func newTestKeyPEM(t *testing.T) (pemBytes []byte, pub *rsa.PublicKey) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	return pemOf(t, key), &key.PublicKey
}

func pemOf(t *testing.T, key any) []byte {
	t.Helper()
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatalf("marshal pkcs8: %v", err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
}

func newTestServiceAccountJSON(t *testing.T, email, tokenURI, privateKey string) []byte {
	t.Helper()
	raw, err := json.Marshal(map[string]string{
		"type":         "service_account",
		"client_email": email,
		"private_key":  privateKey,
		"token_uri":    tokenURI,
	})
	if err != nil {
		t.Fatalf("marshal service account: %v", err)
	}
	return raw
}

const testEmail = "sa@town-crier-test.iam.gserviceaccount.com"

func newTestProvider(t *testing.T, tokenURI, scope string, now func() time.Time) *Provider {
	t.Helper()
	pemBytes, _ := newTestKeyPEM(t)
	provider, err := NewProvider(newTestServiceAccountJSON(t, testEmail, tokenURI, string(pemBytes)), scope, &http.Client{}, now)
	if err != nil {
		t.Fatalf("NewProvider: %v", err)
	}
	return provider
}

func fixedClock() func() time.Time {
	return func() time.Time { return time.Unix(1_700_000_000, 0).UTC() }
}

func decodeSegment(t *testing.T, seg string) []byte {
	t.Helper()
	b, err := base64.RawURLEncoding.DecodeString(seg)
	if err != nil {
		t.Fatalf("base64url decode %q: %v", seg, err)
	}
	return b
}

func scopeOf(t *testing.T, assertion string) string {
	t.Helper()
	parts := strings.Split(assertion, ".")
	if len(parts) != 3 {
		t.Fatalf("assertion = %q, want a 3-part JWT", assertion)
	}
	var claims struct {
		Scope string `json:"scope"`
	}
	if err := json.Unmarshal(decodeSegment(t, parts[1]), &claims); err != nil {
		t.Fatalf("decode claims: %v", err)
	}
	return claims.Scope
}

func TestProvider_MintsValidRS256Assertion(t *testing.T) {
	t.Parallel()
	pemBytes, pub := newTestKeyPEM(t)
	now := time.Unix(1_700_000_000, 0).UTC()
	saJSON := newTestServiceAccountJSON(t, testEmail, "https://oauth2.googleapis.com/token", string(pemBytes))

	provider, err := NewProvider(saJSON, testScope, &http.Client{}, func() time.Time { return now })
	if err != nil {
		t.Fatalf("NewProvider: %v", err)
	}

	assertion, err := provider.mintAssertion(now)
	if err != nil {
		t.Fatalf("mintAssertion: %v", err)
	}

	parts := strings.Split(assertion, ".")
	if len(parts) != 3 {
		t.Fatalf("assertion must have 3 dot-separated parts, got %d", len(parts))
	}

	var header struct {
		Alg string `json:"alg"`
		Typ string `json:"typ"`
	}
	if err := json.Unmarshal(decodeSegment(t, parts[0]), &header); err != nil {
		t.Fatalf("decode header: %v", err)
	}
	if header.Alg != "RS256" || header.Typ != "JWT" {
		t.Errorf("header = %+v, want RS256 JWT", header)
	}

	var claims struct {
		Iss   string `json:"iss"`
		Scope string `json:"scope"`
		Aud   string `json:"aud"`
		Iat   int64  `json:"iat"`
		Exp   int64  `json:"exp"`
	}
	if err := json.Unmarshal(decodeSegment(t, parts[1]), &claims); err != nil {
		t.Fatalf("decode claims: %v", err)
	}
	if claims.Iss != testEmail {
		t.Errorf("iss = %q", claims.Iss)
	}
	if claims.Scope != testScope {
		t.Errorf("scope = %q, want %q", claims.Scope, testScope)
	}
	if claims.Aud != "https://oauth2.googleapis.com/token" {
		t.Errorf("aud = %q", claims.Aud)
	}
	if claims.Iat != now.Unix() {
		t.Errorf("iat = %d, want %d", claims.Iat, now.Unix())
	}
	if claims.Exp != now.Add(time.Hour).Unix() {
		t.Errorf("exp = %d, want %d", claims.Exp, now.Add(time.Hour).Unix())
	}

	signingInput := parts[0] + "." + parts[1]
	digest := sha256.Sum256([]byte(signingInput))
	if err := rsa.VerifyPKCS1v15(pub, crypto.SHA256, digest[:], decodeSegment(t, parts[2])); err != nil {
		t.Fatalf("signature failed to verify: %v", err)
	}
}

func TestProvider_ExchangesAssertionForAccessToken(t *testing.T) {
	t.Parallel()

	var gotGrant, gotAssertion, gotContentType string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		gotGrant = r.PostForm.Get("grant_type")
		gotAssertion = r.PostForm.Get("assertion")
		gotContentType = r.Header.Get("content-type")
		_, _ = w.Write([]byte(`{"access_token":"ya29.test","expires_in":3599,"token_type":"Bearer"}`))
	}))
	defer srv.Close()

	token, err := newTestProvider(t, srv.URL, testScope, fixedClock()).Token(context.Background())
	if err != nil {
		t.Fatalf("Token: %v", err)
	}
	if token != "ya29.test" {
		t.Errorf("token = %q, want ya29.test", token)
	}
	if want := "urn:ietf:params:oauth:grant-type:jwt-bearer"; gotGrant != want {
		t.Errorf("grant_type = %q, want %q", gotGrant, want)
	}
	if got := scopeOf(t, gotAssertion); got != testScope {
		t.Errorf("scope = %q, want %q", got, testScope)
	}
	if gotContentType != "application/x-www-form-urlencoded" {
		t.Errorf("content-type = %q", gotContentType)
	}
}

func TestProvider_NeverReturnsTokenOfAnotherScope(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "token-for-" + scopeOf(t, r.PostFormValue("assertion")),
			"expires_in":   3599,
		})
	}))
	defer srv.Close()

	const otherScope = "https://example.test/auth/two"
	one := newTestProvider(t, srv.URL, testScope, fixedClock())
	two := newTestProvider(t, srv.URL, otherScope, fixedClock())

	// The second round is served from each provider's cache.
	for range 2 {
		for scope, provider := range map[string]*Provider{testScope: one, otherScope: two} {
			token, err := provider.Token(context.Background())
			if err != nil {
				t.Fatalf("Token: %v", err)
			}
			if want := "token-for-" + scope; token != want {
				t.Errorf("token = %q, want %q", token, want)
			}
		}
	}
}

func TestProvider_CachesUntilSixtySecondsBeforeExpiry(t *testing.T) {
	t.Parallel()

	start := time.Unix(1_700_000_000, 0).UTC()
	tests := []struct {
		name      string
		elapsed   time.Duration
		wantCalls int
	}{
		{name: "immediately", elapsed: 0, wantCalls: 1},
		{name: "one second before the margin", elapsed: 3538 * time.Second, wantCalls: 1},
		{name: "at the margin", elapsed: 3539 * time.Second, wantCalls: 2},
		{name: "after expiry", elapsed: 2 * time.Hour, wantCalls: 2},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var calls int
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				calls++
				_, _ = w.Write([]byte(`{"access_token":"ya29.test","expires_in":3599}`))
			}))
			defer srv.Close()

			current := start
			provider := newTestProvider(t, srv.URL, testScope, func() time.Time { return current })
			if _, err := provider.Token(context.Background()); err != nil {
				t.Fatalf("first Token: %v", err)
			}
			current = start.Add(tc.elapsed)
			if _, err := provider.Token(context.Background()); err != nil {
				t.Fatalf("second Token: %v", err)
			}
			if calls != tc.wantCalls {
				t.Errorf("token endpoint calls = %d, want %d", calls, tc.wantCalls)
			}
		})
	}
}

func TestProvider_FailedExchangeIsNotCachedAndLeaksNothing(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		status int
		body   string
	}{
		{name: "rejected", status: http.StatusBadRequest, body: `{"error":"invalid_grant","error_description":"Invalid JWT Signature."}`},
		{name: "server error", status: http.StatusServiceUnavailable, body: `unavailable`},
		{name: "not json", status: http.StatusOK, body: `x`},
		{name: "no access token", status: http.StatusOK, body: `{"expires_in":3599}`},
		{name: "wrong field type", status: http.StatusOK, body: `{"access_token":"ya29.secret","expires_in":"soon"}`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var (
				calls     int
				assertion string
			)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				assertion = r.PostFormValue("assertion")
				if calls == 1 {
					w.WriteHeader(tc.status)
					_, _ = w.Write([]byte(tc.body))
					return
				}
				_, _ = w.Write([]byte(`{"access_token":"ya29.fresh","expires_in":3599}`))
			}))
			defer srv.Close()

			pemBytes, _ := newTestKeyPEM(t)
			saJSON := newTestServiceAccountJSON(t, testEmail, srv.URL, string(pemBytes))
			provider, err := NewProvider(saJSON, testScope, &http.Client{}, fixedClock())
			if err != nil {
				t.Fatalf("NewProvider: %v", err)
			}

			token, err := provider.Token(context.Background())
			if err == nil || token != "" {
				t.Fatalf("Token = %q, %v, want an error and no token", token, err)
			}
			assertNoSecrets(t, err.Error(), pemBytes, assertion, "ya29.secret")

			token, err = provider.Token(context.Background())
			if err != nil || token != "ya29.fresh" {
				t.Fatalf("Token after failure = %q, %v, want ya29.fresh", token, err)
			}
		})
	}
}

// assertNoSecrets fails when message holds a line of the PEM body or any of secrets.
func assertNoSecrets(t *testing.T, message string, pemBytes []byte, secrets ...string) {
	t.Helper()
	for _, line := range strings.Split(string(pemBytes), "\n") {
		if line != "" && !strings.HasPrefix(line, "-----") {
			secrets = append(secrets, line)
		}
	}
	for _, secret := range secrets {
		if secret != "" && strings.Contains(message, secret) {
			t.Errorf("message %q holds a secret", message)
		}
	}
}

func TestNewProvider_RejectsBadServiceAccount(t *testing.T) {
	t.Parallel()

	pemBytes, _ := newTestKeyPEM(t)
	key := string(pemBytes)
	ecKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate ecdsa key: %v", err)
	}
	const uri = "https://oauth2.googleapis.com/token"
	truncated := strings.Replace(key, "PRIVATE KEY-----\n", "PRIVATE KEY-----\nAAAA", 1)

	tests := []struct {
		name string
		json []byte
	}{
		{name: "invalid json", json: []byte("{not json")},
		{name: "no client_email", json: newTestServiceAccountJSON(t, "", uri, key)},
		{name: "no token_uri", json: newTestServiceAccountJSON(t, testEmail, "", key)},
		{name: "no private_key", json: newTestServiceAccountJSON(t, testEmail, uri, "")},
		{name: "not PEM", json: newTestServiceAccountJSON(t, testEmail, uri, "not a pem")},
		{name: "corrupt PKCS8", json: newTestServiceAccountJSON(t, testEmail, uri, truncated)},
		{name: "not RSA", json: newTestServiceAccountJSON(t, testEmail, uri, string(pemOf(t, ecKey)))},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			provider, err := NewProvider(tc.json, testScope, &http.Client{}, time.Now)
			if provider != nil {
				t.Error("provider != nil")
			}
			if !errors.Is(err, ErrInvalidServiceAccount) {
				t.Fatalf("err = %v, want ErrInvalidServiceAccount", err)
			}
			var saErr *ServiceAccountError
			if !errors.As(err, &saErr) {
				t.Fatalf("err = %v, want a *ServiceAccountError", err)
			}
			assertNoSecrets(t, err.Error(), pemBytes)
		})
	}
}
