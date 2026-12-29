package playbilling

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/platform"
)

// NewFromConfig returns the Service cfg describes, or nil, building no Google
// client, when Play billing is off. l must be the primary ledger and web is nil
// when web billing is off.
func NewFromConfig(cfg platform.Config, httpClient func() *http.Client, l ledger, users userStore, tokens accountTokenReader, auth0 tierSync, notify notifier, web webOverlap, logger *slog.Logger) *Service {
	if !cfg.PlayBillingEnabled() {
		return nil
	}
	outbound := httpClient()
	client, err := NewClient(cfg.PlayPackageName, []byte(cfg.PlayServiceAccountJSON.Expose()), outbound, "", time.Now)
	if err != nil {
		// LoadConfig has already refused an unusable service account.
		logger.Error("play billing is off", "error", err)
		return nil
	}
	svc := NewService(client, l, users, tokens, auth0, notify, web,
		Config{PackageName: cfg.PlayPackageName, AllowTestPurchases: cfg.PlayAllowTestPurchases}, time.Now, logger)
	verifier, err := newOIDCVerifier(cfg.PlayRTDNAudience, cfg.PlayRTDNServiceAccount, googleKeysURL, outbound)
	if err != nil {
		logger.Error("play notifications are off", "error", err)
		return svc
	}
	svc.push = verifier
	return svc
}
