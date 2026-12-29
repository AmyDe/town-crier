package main

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/AmyDe/town-crier/api-go/internal/auth"
	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/platform"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
)

func playTestConfig(t *testing.T) platform.Config {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(map[string]string{
		"client_email": "play@example.iam.gserviceaccount.com",
		"token_uri":    "https://oauth2.example/token",
		"private_key":  string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})),
	})
	if err != nil {
		t.Fatal(err)
	}
	return platform.Config{
		SubscriptionLedgerMode: platform.LedgerModePrimary,
		PlayEnabled:            true,
		PlayPackageName:        "uk.example.app",
		PlayServiceAccountJSON: platform.NewSecret(string(raw)),
	}
}

func TestBuildPlayBilling_OffUnlessEnabledAndPrimary(t *testing.T) {
	t.Parallel()
	logger := slog.New(slog.DiscardHandler)
	primary := entitlements.NewService(nil, logger, nil)
	on := playTestConfig(t)
	disabled, shadow := on, on
	disabled.PlayEnabled = false
	shadow.SubscriptionLedgerMode = platform.LedgerModeShadow
	for name, cfg := range map[string]platform.Config{"disabled": disabled, "shadow": shadow} {
		if buildPlayBilling(cfg, primary, nil, nil, nil, nil, nil, logger) != nil {
			t.Errorf("%s: built play billing", name)
		}
	}
	if buildPlayBilling(on, primary, nil, nil, nil, nil, nil, logger) == nil {
		t.Error("enabled in primary mode built none")
	}
}

func TestRouter_VerifyPlay(t *testing.T) {
	t.Parallel()
	logger := slog.New(slog.DiscardHandler)
	if _, ok := anonymousPatterns["POST /v1/subscriptions/verify-play"]; ok {
		t.Error("verify-play must need a token")
	}
	h := newRouter(staticValidator{claims: auth.Claims{Subject: "auth0|play"}}, nil, nil, profiles.NoOpAuth0Client{}, profiles.CascadeDeleters{}, profiles.ExportReaders{}, nil, nil, nil, nil, nil, nil, testGeocodeClient(t), testDesignationClient(t), nil, nil, "", "", nil, nil, "", nil, nil, nil, 60, 60, pollingAdminDeps{}, nil, nil, nil, nil, webhookDeps{}, nil, logger)

	if rec := serveReq(t, h, http.MethodPost, "/v1/subscriptions/verify-play", "", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("anonymous = %d, want 401", rec.Code)
	}
	rec := serveReq(t, h, http.MethodPost, "/v1/subscriptions/verify-play", "", "Bearer x")
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "billing_unavailable") {
		t.Errorf("off = %d %s", rec.Code, rec.Body.String())
	}
}

func TestRouter_GooglePlayWebhook(t *testing.T) {
	t.Parallel()
	logger := slog.New(slog.DiscardHandler)
	if _, ok := anonymousPatterns["POST /v1/webhooks/googleplay"]; !ok {
		t.Error("the Google Play webhook must be anonymous to Auth0")
	}
	off := newRouter(denyAllValidator{}, nil, nil, profiles.NoOpAuth0Client{}, profiles.CascadeDeleters{}, profiles.ExportReaders{}, nil, nil, nil, nil, nil, nil, testGeocodeClient(t), testDesignationClient(t), nil, nil, "", "", nil, nil, "", nil, nil, nil, 60, 60, pollingAdminDeps{}, nil, nil, nil, nil, webhookDeps{}, nil, logger)
	if rec := serveReq(t, off, http.MethodPost, "/v1/webhooks/googleplay", "", ""); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("off = %d, want 503", rec.Code)
	}

	cfg := playTestConfig(t)
	cfg.PlayRTDNAudience, cfg.PlayRTDNServiceAccount = "https://api.example/v1/webhooks/googleplay", "push@example.iam.gserviceaccount.com"
	play := buildPlayBilling(cfg, entitlements.NewService(nil, logger, nil), nil, nil, nil, nil, nil, logger)
	on := newRouter(denyAllValidator{}, nil, nil, profiles.NoOpAuth0Client{}, profiles.CascadeDeleters{}, profiles.ExportReaders{}, nil, nil, nil, nil, nil, nil, testGeocodeClient(t), testDesignationClient(t), nil, nil, "", "", nil, nil, "", nil, nil, nil, 60, 60, pollingAdminDeps{}, nil, nil, nil, nil, webhookDeps{}, nil, logger, withPlayBilling(play))
	// Neither request carries a usable token, so no key is fetched.
	for _, authorization := range []string{"", "Bearer not-a-token"} {
		if rec := serveReq(t, on, http.MethodPost, "/v1/webhooks/googleplay", "{}", authorization); rec.Code != http.StatusUnauthorized {
			t.Errorf("%q = %d, want 401", authorization, rec.Code)
		}
	}
}
