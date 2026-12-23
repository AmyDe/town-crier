package platform

import (
	"strings"
	"testing"
)

func TestLoadConfig_SubscriptionLedgerMode(t *testing.T) {
	tests := []struct {
		name, raw string
		want      LedgerMode
		wantErr   string
	}{
		{"unset", "", LedgerModeOff, ""},
		{"off", "off", LedgerModeOff, ""},
		{"shadow", "shadow", LedgerModeShadow, ""},
		{"case and space", " Shadow ", LedgerModeShadow, ""},
		{"primary", "primary", LedgerModePrimary, ""},
		{"unknown", "on", "", "want off, shadow or primary"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("SUBSCRIPTION_LEDGER_MODE", tc.raw)

			cfg, err := LoadConfig()

			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) || !strings.Contains(err.Error(), "SUBSCRIPTION_LEDGER_MODE") {
					t.Fatalf("err = %v, want one containing %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("LoadConfig: %v", err)
			}
			if cfg.SubscriptionLedgerMode != tc.want {
				t.Errorf("mode = %q, want %q", cfg.SubscriptionLedgerMode, tc.want)
			}
		})
	}
}
