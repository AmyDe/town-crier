package main

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"testing"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/platform"
)

func playWorkerConfig(t *testing.T) platform.Config {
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
		PlayRTDNAudience:       "https://api.example/v1/webhooks/googleplay",
		PlayRTDNServiceAccount: "push@example.iam.gserviceaccount.com",
	}
}

func TestBuildPlayReconcile(t *testing.T) {
	t.Parallel()
	primary := &stores{primary: entitlements.NewService(nil, discardLogger(), nil)}
	on := playWorkerConfig(t)
	disabled := on
	disabled.PlayEnabled = false

	if buildPlayReconcile(on, "play-reconcile", primary, nil, nil, discardLogger()) == nil {
		t.Error("play on built no runner")
	}
	for name, got := range map[string]any{
		"disabled":     buildPlayReconcile(disabled, "play-reconcile", primary, nil, nil, discardLogger()),
		"not primary":  buildPlayReconcile(on, "play-reconcile", &stores{}, nil, nil, discardLogger()),
		"another mode": buildPlayReconcile(on, "digest", primary, nil, nil, discardLogger()),
	} {
		if got != nil {
			t.Errorf("%s: built a runner", name)
		}
	}
}

func TestBuildWorkerBilling_PlayReconcile(t *testing.T) {
	t.Parallel()
	st := &stores{primary: entitlements.NewService(nil, discardLogger(), nil)}
	cfg := playWorkerConfig(t)
	cfg.StripeEnabled = true
	if buildWorkerBilling(cfg, "play-reconcile", st, nil, discardLogger()) == nil {
		t.Error("play-reconcile cannot cancel a Stripe subscription")
	}
	cfg.PlayEnabled = false
	if buildWorkerBilling(cfg, "play-reconcile", st, nil, discardLogger()) != nil {
		t.Error("built billing with Play off")
	}
}
