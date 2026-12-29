package platform

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"strings"
	"testing"
)

func testServiceAccount(t *testing.T) string {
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
	return string(raw)
}

func TestLoadConfig_Play(t *testing.T) {
	sa := testServiceAccount(t)
	t.Setenv("PLAY_BILLING_ENABLED", "true")
	t.Setenv("PLAY_PACKAGE_NAME", " uk.example.app ")
	t.Setenv("PLAY_SERVICE_ACCOUNT_JSON", sa)
	t.Setenv("PLAY_RTDN_AUDIENCE", "https://api.example/v1/webhooks/googleplay")
	t.Setenv("PLAY_RTDN_SERVICE_ACCOUNT", "push@example.iam.gserviceaccount.com")
	t.Setenv("PLAY_ALLOW_TEST_PURCHASES", "true")
	t.Setenv("STRIPE_ENABLED", "false")
	t.Setenv("SUBSCRIPTION_LEDGER_MODE", "primary")

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if !cfg.PlayBillingEnabled() || cfg.BillingEnabled() || cfg.PlayPackageName != "uk.example.app" ||
		cfg.PlayServiceAccountJSON.Expose() != sa || !cfg.PlayAllowTestPurchases ||
		cfg.PlayRTDNAudience != "https://api.example/v1/webhooks/googleplay" ||
		cfg.PlayRTDNServiceAccount != "push@example.iam.gserviceaccount.com" {
		t.Errorf("config = %+v", cfg)
	}
	if strings.Contains(fmt.Sprintf("%v %+v", cfg, cfg), "PRIVATE KEY") {
		t.Error("the service account is printed")
	}
}

func TestConfig_ValidatePlay(t *testing.T) {
	t.Parallel()
	complete := Config{
		SubscriptionLedgerMode: LedgerModePrimary,
		PlayEnabled:            true,
		PlayPackageName:        "uk.example.app",
		PlayServiceAccountJSON: NewSecret(testServiceAccount(t)),
		PlayRTDNAudience:       "aud",
		PlayRTDNServiceAccount: "push@example",
	}
	missing := complete
	missing.PlayPackageName, missing.PlayRTDNAudience, missing.PlayRTDNServiceAccount = "", "", ""
	missing.PlayServiceAccountJSON = NewSecret("")
	disabled, shadow := missing, missing
	disabled.PlayEnabled = false
	shadow.SubscriptionLedgerMode = LedgerModeShadow
	malformed := complete
	malformed.PlayServiceAccountJSON = NewSecret(`{"private_key": hunter2`)

	for name, tc := range map[string]struct {
		cfg  Config
		want []string
	}{
		"complete":  {cfg: complete},
		"disabled":  {cfg: disabled},
		"shadow":    {cfg: shadow},
		"missing":   {cfg: missing, want: []string{"PLAY_PACKAGE_NAME", "PLAY_SERVICE_ACCOUNT_JSON", "PLAY_RTDN_AUDIENCE", "PLAY_RTDN_SERVICE_ACCOUNT"}},
		"malformed": {cfg: malformed, want: []string{"PLAY_SERVICE_ACCOUNT_JSON"}},
	} {
		err := tc.cfg.validatePlay()
		if (err != nil) != (tc.want != nil) {
			t.Errorf("%s: err = %v", name, err)
			continue
		}
		for _, w := range tc.want {
			if !strings.Contains(err.Error(), w) {
				t.Errorf("%s: %v does not name %s", name, err, w)
			}
		}
		if err != nil && (strings.Contains(err.Error(), "hunter2") || strings.Contains(err.Error(), "character")) {
			t.Errorf("%s: %v quotes the value", name, err)
		}
	}
}

func TestLoadConfig_PlayMissingValuesFailsStartup(t *testing.T) {
	t.Setenv("PLAY_BILLING_ENABLED", "true")
	t.Setenv("SUBSCRIPTION_LEDGER_MODE", "primary")
	for _, name := range []string{"PLAY_PACKAGE_NAME", "PLAY_SERVICE_ACCOUNT_JSON", "PLAY_RTDN_AUDIENCE", "PLAY_RTDN_SERVICE_ACCOUNT"} {
		t.Setenv(name, "")
	}
	if _, err := LoadConfig(); err == nil {
		t.Fatal("started without the Play values")
	}
}
