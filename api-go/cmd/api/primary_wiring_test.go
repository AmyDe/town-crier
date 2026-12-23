package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/auth"
	"github.com/AmyDe/town-crier/api-go/internal/billing"
	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/platform"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptions"
)

type recordingPrimary struct{ calls []string }

func (l *recordingPrimary) Write(_ context.Context, _ string, build entitlements.Builder) (entitlements.WriteResult, error) {
	changes, err := build(entitlements.Cache{}, nil)
	if err != nil {
		return entitlements.WriteResult{}, err
	}
	l.calls = append(l.calls, "write "+changes[0].Event.EventType)
	res := entitlements.WriteResult{After: entitlements.Cache{Tier: entitlements.TierPro}}
	for _, c := range changes {
		if c.Mutate != nil {
			if g := c.Mutate(nil); g != nil {
				stored := *g
				stored.Source, stored.ExternalID = c.Source, c.ExternalID
				res.Grants = append(res.Grants, stored)
			}
		}
		res.Outcomes = append(res.Outcomes, entitlements.OutcomeApplied)
	}
	return res, nil
}

func (l *recordingPrimary) Record(_ context.Context, e entitlements.Event) (entitlements.Outcome, error) {
	l.calls = append(l.calls, "record "+e.EventType)
	return e.Outcome, nil
}

func (l *recordingPrimary) Owner(context.Context, string, ...entitlements.Source) (string, error) {
	l.calls = append(l.calls, "owner")
	return "", entitlements.ErrGrantNotFound
}

func (l *recordingPrimary) ActiveSubscription(context.Context, string) (string, bool, *time.Time, error) {
	l.calls = append(l.calls, "read")
	return "stripe", true, nil, nil
}

func (l *recordingPrimary) Grants(context.Context, string) ([]entitlements.Grant, error) {
	l.calls = append(l.calls, "overlap check")
	return nil, nil
}

func (l *recordingPrimary) Note(context.Context, string, entitlements.Event) (entitlements.Outcome, error) {
	return entitlements.OutcomeApplied, nil
}

func (l *recordingPrimary) Seen(context.Context, entitlements.EventSource, string) (bool, error) {
	return false, nil
}

func (l *recordingPrimary) Events(context.Context, string) ([]entitlements.Event, error) {
	return nil, nil
}

func (l *recordingPrimary) StripeDueForReconcile(context.Context, time.Duration) ([]entitlements.Grant, error) {
	return nil, nil
}

func (l *recordingPrimary) StripeOverlapCandidates(context.Context) ([]string, error) {
	return nil, nil
}

type tokenAdminStore struct{ emailAdminStore }

func (s tokenAdminStore) GetByAppAccountToken(context.Context, string) (*profiles.UserProfile, error) {
	p := s.profile
	return &p, nil
}

func TestBuildPrimaryLedger(t *testing.T) {
	t.Parallel()
	logger := slog.New(slog.DiscardHandler)
	for _, mode := range []platform.LedgerMode{platform.LedgerModeOff, platform.LedgerModeShadow} {
		if buildPrimaryLedger(mode, nil, logger) != nil {
			t.Errorf("%s mode built a primary ledger", mode)
		}
	}
	if buildPrimaryLedger(platform.LedgerModePrimary, nil, logger) == nil {
		t.Error("primary mode built none")
	}
	if buildShadow(platform.LedgerModePrimary, nil, logger) != nil {
		t.Error("primary mode built a shadow")
	}
}

func TestRouter_EveryWriterUsesThePrimaryLedger(t *testing.T) {
	t.Parallel()
	logger := slog.New(slog.DiscardHandler)
	chain := newTestAppleChain(t)
	verifier, err := subscriptions.NewJWSVerifier(chain.certs[2:], time.Now)
	if err != nil {
		t.Fatal(err)
	}
	const userID = "auth0|primarywire"
	store := newFakeProfileStore()
	profile, err := profiles.NewProfile(userID, "u@example.com", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	store.byID[userID] = profile
	paid := *profile
	paid.ActivateSubscription(profiles.TierPro, time.Now().AddDate(0, 1, 0))
	admin := tokenAdminStore{emailAdminStore{profile: *profile}}
	ledger := &recordingPrimary{}
	hooked := billing.NewService(nil, ledger, nil, nil, nil, billing.Config{}, time.Now, logger)
	h := newRouter(staticValidator{claims: auth.Claims{Subject: userID}}, []string{"https://towncrierapp.uk"}, store, profiles.NoOpAuth0Client{}, profiles.CascadeDeleters{}, profiles.ExportReaders{}, nil, nil, nil, nil, nil, nil, testGeocodeClient(t), testDesignationClient(t), redeemableOfferStore{}, admin, "s3cret", "", verifier, fakeSubNotifStore{}, "uk.towncrierapp.mobile", []string{"Production"}, nil, nil, 60, 60, pollingAdminDeps{}, nil, nil, nil, nil, webhookDeps{}, nil, logger, withPrimaryLedger(ledger, admin), withBilling(hooked))

	txn := chain.sign(t, fmt.Sprintf(`{"transactionId":"t","originalTransactionId":"o","productId":%q,"bundleId":"uk.towncrierapp.mobile","purchaseDate":1,"expiresDate":%d,"environment":"Production","appAccountToken":"11111111-1111-1111-1111-111111111111"}`,
		subscriptions.ProductProMonthly, time.Now().AddDate(0, 1, 0).UnixMilli()))
	note := chain.sign(t, fmt.Sprintf(`{"notificationType":"DID_RENEW","notificationUUID":"n","data":{"signedTransactionInfo":%q}}`, txn))

	serve := func(method, path, body string) {
		t.Helper()
		req := httptest.NewRequestWithContext(context.Background(), method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer tok")
		req.Header.Set("X-Admin-Key", "s3cret")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s %s = %d %s", method, path, rec.Code, rec.Body)
		}
	}
	serve(http.MethodPost, "/v1/offer-codes/redeem", `{"code":"ABCDEFGHJKMN"}`)
	serve(http.MethodPut, "/v1/admin/subscriptions", `{"email":"u@example.com","tier":"Pro"}`)
	serve(http.MethodPost, "/v1/subscriptions/verify", fmt.Sprintf(`{"signedTransaction":%q}`, txn))
	serve(http.MethodPost, "/v1/webhooks/appstore", fmt.Sprintf(`{"signedPayload":%q}`, note))
	store.byID[userID] = &paid
	serve(http.MethodGet, "/v1/me", "")

	want := []string{"write redeem", "write grant", "write verify", "overlap check", "owner", "write DID_RENEW", "overlap check", "read"}
	if !slices.Equal(ledger.calls, want) {
		t.Errorf("ledger calls = %v, want %v", ledger.calls, want)
	}
}
