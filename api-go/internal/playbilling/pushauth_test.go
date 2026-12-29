package playbilling

import (
	"context"
	"crypto"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"maps"
	"math/big"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

const (
	testPushAudience = "https://api.example/v1/webhooks/googleplay"
	testPushEmail    = "push@example.iam.gserviceaccount.com"
)

type jwksServer struct {
	*httptest.Server
	key     *rsa.PrivateKey
	fetches atomic.Int32
	status  atomic.Int32
}

func newJWKSServer(t *testing.T) *jwksServer {
	t.Helper()
	s := &jwksServer{key: newRSAKey(t)}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		s.fetches.Add(1)
		if status := s.status.Load(); status != 0 {
			w.WriteHeader(int(status))
			return
		}
		enc := base64.RawURLEncoding
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kty": "RSA", "kid": "k1", "alg": "RS256", "use": "sig",
			"n": enc.EncodeToString(s.key.N.Bytes()),
			"e": enc.EncodeToString(big.NewInt(int64(s.key.E)).Bytes()),
		}}})
	}))
	t.Cleanup(s.Close)
	return s
}

func newRSAKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func pushClaims(edit map[string]any) map[string]any {
	claims := map[string]any{
		"iss": "https://accounts.google.com", "aud": testPushAudience,
		"email": testPushEmail, "email_verified": true,
		"iat": time.Now().Unix(), "exp": time.Now().Add(time.Hour).Unix(),
	}
	maps.Copy(claims, edit)
	for k, v := range claims {
		if v == nil {
			delete(claims, k)
		}
	}
	return claims
}

func signingInput(t *testing.T, alg string, claims map[string]any) string {
	t.Helper()
	header, err := json.Marshal(map[string]string{"alg": alg, "typ": "JWT", "kid": "k1"})
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	return base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(payload)
}

func signRS256(t *testing.T, key *rsa.PrivateKey, claims map[string]any) string {
	t.Helper()
	input := signingInput(t, "RS256", claims)
	sum := sha256.Sum256([]byte(input))
	sig, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	return input + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func TestOIDCVerifier(t *testing.T) {
	t.Parallel()
	srv := newJWKSServer(t)
	v, err := newOIDCVerifier(testPushAudience, testPushEmail, srv.URL, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	if n := srv.fetches.Load(); n != 0 {
		t.Fatalf("building the verifier fetched the keys %d times", n)
	}
	other := newRSAKey(t)
	signed := func(edit map[string]any) string { return signRS256(t, srv.key, pushClaims(edit)) }

	hs256 := signingInput(t, "HS256", pushClaims(nil))
	mac := hmac.New(sha256.New, srv.key.N.Bytes())
	mac.Write([]byte(hs256))
	hs256 += "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))

	for name, tc := range map[string]struct {
		token string
		ok    bool
	}{
		"valid":                 {signed(nil), true},
		"issuer without scheme": {signed(map[string]any{"iss": "accounts.google.com"}), true},
		"wrong issuer":          {signed(map[string]any{"iss": "https://accounts.example"}), false},
		"wrong audience":        {signed(map[string]any{"aud": "https://other.example"}), false},
		"wrong email":           {signed(map[string]any{"email": "someone@example.iam.gserviceaccount.com"}), false},
		"email not verified":    {signed(map[string]any{"email_verified": false}), false},
		"email_verified absent": {signed(map[string]any{"email_verified": nil}), false},
		"expired":               {signed(map[string]any{"exp": time.Now().Add(-time.Hour).Unix()}), false},
		"no expiry":             {signed(map[string]any{"exp": nil}), false},
		"wrong key":             {signRS256(t, other, pushClaims(nil)), false},
		"unsigned":              {signingInput(t, "none", pushClaims(nil)) + ".", false},
		"hs256":                 {hs256, false},
		"not a token":           {"nonsense", false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			err := v.verify(context.Background(), tc.token)
			if (err == nil) != tc.ok {
				t.Errorf("err = %v, want ok %v", err, tc.ok)
			}
			if errors.Is(err, errPushKeysUnavailable) {
				t.Errorf("a bad token reads as a key failure: %v", err)
			}
		})
	}
}

func TestOIDCVerifier_KeyFetchFailureIsRetryable(t *testing.T) {
	t.Parallel()
	srv := newJWKSServer(t)
	srv.status.Store(http.StatusInternalServerError)
	v, err := newOIDCVerifier(testPushAudience, testPushEmail, srv.URL, srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	token := signRS256(t, srv.key, pushClaims(nil))

	if err := v.verify(context.Background(), token); !errors.Is(err, errPushKeysUnavailable) {
		t.Fatalf("err = %v", err)
	}
	srv.status.Store(0)
	if err := v.verify(context.Background(), token); err != nil {
		t.Errorf("after recovery: %v", err)
	}
}

func TestNewOIDCVerifier_NeedsAudienceAndAccount(t *testing.T) {
	t.Parallel()
	for _, tc := range [][2]string{{"", testPushEmail}, {testPushAudience, ""}} {
		if _, err := newOIDCVerifier(tc[0], tc[1], "https://keys.example", http.DefaultClient); err == nil {
			t.Errorf("audience %q, account %q: built a verifier", tc[0], tc[1])
		}
	}
}
