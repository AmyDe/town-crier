package subscriptions

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/AmyDe/town-crier/api-go/internal/auth"
	"github.com/AmyDe/town-crier/api-go/internal/platform"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
)

const (
	testBundleID = "uk.towncrierapp.mobile"
	testUserID   = "auth0|u1"
)

var testNow = time.Date(2026, 6, 13, 12, 0, 0, 0, time.UTC)

func futureExpiryMs() int64 { return testNow.AddDate(0, 1, 0).UnixMilli() }
func pastExpiryMs() int64   { return testNow.AddDate(0, -1, 0).UnixMilli() }

type fakeVerifier struct {
	results   map[string]string
	errs      map[string]error
	callCount int
}

func (f *fakeVerifier) VerifyAndDecode(signed string) (string, error) {
	f.callCount++
	if e, ok := f.errs[signed]; ok {
		return "", e
	}
	if j, ok := f.results[signed]; ok {
		return j, nil
	}
	return "", &JWSVerificationError{Message: "unmapped test jws"}
}

// versionedProfile models the store's optimistic version check for one profile.
type versionedProfile struct {
	version int
	// beforeSave runs at the start of each Save, to simulate a concurrent writer
	// (call concurrentWrite from it).
	beforeSave func()
	saveCalls  int
}

func (v *versionedProfile) concurrentWrite() { v.version++ }

func (v *versionedProfile) load(p *profiles.UserProfile) *profiles.UserProfile {
	if p == nil {
		return nil
	}
	cp := *p
	cp.Version = v.version
	return &cp
}

func (v *versionedProfile) check(p *profiles.UserProfile) error {
	v.saveCalls++
	if v.beforeSave != nil {
		v.beforeSave()
	}
	if p.Version != v.version {
		return platform.ErrCASPreconditionFailed
	}
	v.version++
	p.Version = v.version
	return nil
}

type fakeProfileByUser struct {
	versionedProfile
	profile *profiles.UserProfile
	getErr  error
	saveErr error
	saved   *profiles.UserProfile
}

func (f *fakeProfileByUser) Get(context.Context, string) (*profiles.UserProfile, error) {
	if f.getErr != nil {
		return nil, f.getErr
	}
	return f.load(f.profile), nil
}

func (f *fakeProfileByUser) Save(_ context.Context, p *profiles.UserProfile) error {
	if f.saveErr != nil {
		return f.saveErr
	}
	if err := f.check(p); err != nil {
		return err
	}
	f.saved = p
	if f.profile != nil {
		*f.profile = *p
	}
	return nil
}

type fakeProfileByTxn struct {
	versionedProfile
	// profile is returned for all txn lookups when profilesByTxnID is nil.
	profile *profiles.UserProfile
	// profilesByTxnID maps originalTransactionID to a profile, supporting
	// conflict tests where different txn ids resolve to different profiles.
	profilesByTxnID map[string]*profiles.UserProfile
	saveErr         error
	saved           *profiles.UserProfile
}

func (f *fakeProfileByTxn) GetByOriginalTransactionID(_ context.Context, txnID string) (*profiles.UserProfile, error) {
	if f.profilesByTxnID != nil {
		if p, ok := f.profilesByTxnID[txnID]; ok {
			return f.load(p), nil
		}
		return nil, profiles.ErrNotFound
	}
	if f.profile == nil {
		return nil, profiles.ErrNotFound
	}
	return f.load(f.profile), nil
}

func (f *fakeProfileByTxn) Save(_ context.Context, p *profiles.UserProfile) error {
	if f.saveErr != nil {
		return f.saveErr
	}
	if err := f.check(p); err != nil {
		return err
	}
	f.saved = p
	if f.profile != nil {
		*f.profile = *p
	}
	for _, stored := range f.profilesByTxnID {
		if stored.UserID == p.UserID {
			*stored = *p
		}
	}
	return nil
}

type fakeAuth0 struct {
	tiers []string
	err   error
}

func (f *fakeAuth0) UpdateSubscriptionTier(_ context.Context, _, tier string) error {
	f.tiers = append(f.tiers, tier)
	return f.err
}

type fakeIdempotency struct {
	processed map[string]bool
	marked    []string
}

func newFakeIdempotency() *fakeIdempotency {
	return &fakeIdempotency{processed: map[string]bool{}}
}

func (f *fakeIdempotency) IsProcessed(_ context.Context, uuid string) (bool, error) {
	return f.processed[uuid], nil
}

func (f *fakeIdempotency) MarkProcessed(_ context.Context, uuid string) error {
	f.marked = append(f.marked, uuid)
	return nil
}

type testDeps struct {
	verifier    *fakeVerifier
	byUser      *fakeProfileByUser
	byTxn       *fakeProfileByTxn
	auth0       *fakeAuth0
	idempotency *fakeIdempotency
	notifier    *spyNotifier
	mux         *http.ServeMux
}

// testAllowedEnvs is the default allowlist used by newTestDeps. It mirrors a
// production config that only accepts Production-environment transactions.
var testAllowedEnvs = []string{"Production"}

func newTestDeps() *testDeps {
	return newTestDepsWithEnvs(testAllowedEnvs)
}

func newTestDepsWithEnvs(allowedEnvs []string) *testDeps {
	return newTestDepsWithEnvsAndLogger(allowedEnvs, slog.New(slog.DiscardHandler))
}

// newTestDepsWithEnvsAndLogger wires the handler exactly like
// newTestDepsWithEnvs but with a caller-supplied logger, so tests can assert
// on emitted log lines.
func newTestDepsWithEnvsAndLogger(allowedEnvs []string, logger *slog.Logger) *testDeps {
	d := &testDeps{
		verifier:    &fakeVerifier{results: map[string]string{}, errs: map[string]error{}},
		byUser:      &fakeProfileByUser{},
		byTxn:       &fakeProfileByTxn{},
		auth0:       &fakeAuth0{},
		idempotency: newFakeIdempotency(),
		notifier:    &spyNotifier{},
		mux:         http.NewServeMux(),
	}
	Routes(d.mux, d.verifier, d.byUser, d.byTxn, d.auth0, d.idempotency, testBundleID, allowedEnvs, d.notifier,
		func() time.Time { return testNow }, logger)
	return d
}

func (d *testDeps) serve(t *testing.T, path, body string, authed bool) *httptest.ResponseRecorder {
	t.Helper()
	ctx := context.Background()
	if authed {
		ctx = auth.WithSubject(ctx, testUserID)
	}
	req := httptest.NewRequestWithContext(ctx, http.MethodPost, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	d.mux.ServeHTTP(rec, req)
	return rec
}

func freshProfile(t *testing.T) *profiles.UserProfile {
	t.Helper()
	p, err := profiles.NewProfile(testUserID, "u@example.com", testNow)
	if err != nil {
		t.Fatalf("NewProfile: %v", err)
	}
	return p
}

func txnJSON(productID, bundleID, origTxn string, expiresMs int64) string {
	return txnJSONEnv(productID, bundleID, origTxn, expiresMs, "Production")
}

func txnJSONEnv(productID, bundleID, origTxn string, expiresMs int64, environment string) string {
	return fmt.Sprintf(`{"transactionId":"t1","originalTransactionId":%q,"productId":%q,"bundleId":%q,"purchaseDate":1,"expiresDate":%d,"environment":%q}`,
		origTxn, productID, bundleID, expiresMs, environment)
}

func trialTxnJSON(productID string, expiresMs int64) string {
	return fmt.Sprintf(`{"transactionId":"t1","originalTransactionId":%q,"productId":%q,"bundleId":%q,"purchaseDate":1,"expiresDate":%d,"offerType":1,"offerDiscountType":"FREE_TRIAL","environment":"Production"}`,
		"orig-1", productID, testBundleID, expiresMs)
}

const lifetimePurchaseMs = 1_700_000_000_000

func lifetimeTxnJSON(productID, origTxn string, revocationMs int64) string {
	revocation := ""
	if revocationMs != 0 {
		revocation = fmt.Sprintf(`"revocationDate":%d,`, revocationMs)
	}
	return fmt.Sprintf(`{"transactionId":"t-life","originalTransactionId":%q,"productId":%q,"bundleId":%q,"purchaseDate":%d,%s"type":"Non-Consumable","environment":"Production"}`,
		origTxn, productID, testBundleID, lifetimePurchaseMs, revocation)
}

func verifyTier(t *testing.T, rec *httptest.ResponseRecorder) verifyResponse {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String())
	}
	var resp verifyResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return resp
}

func decodeError(t *testing.T, rec *httptest.ResponseRecorder) apiErrorResponse {
	t.Helper()
	var e apiErrorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &e); err != nil {
		t.Fatalf("decode error body %q: %v", rec.Body.String(), err)
	}
	return e
}

func TestVerify_PurchaseActivatesPro(t *testing.T) {
	t.Parallel()
	d := newTestDeps()
	d.byUser.profile = freshProfile(t)
	d.verifier.results["JWS_PRO"] = txnJSON(ProductProMonthly, testBundleID, "orig-1", futureExpiryMs())

	rec := d.serve(t, "/v1/subscriptions/verify", `{"signedTransaction":"JWS_PRO"}`, true)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String())
	}
	var resp verifyResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Tier != "Pro" {
		t.Errorf("tier = %q, want Pro", resp.Tier)
	}
	if resp.WatchZoneLimit != 2147483647 {
		t.Errorf("watchZoneLimit = %d, want 2147483647", resp.WatchZoneLimit)
	}
	if len(resp.Entitlements) != 3 {
		t.Errorf("entitlements = %v", resp.Entitlements)
	}
	if d.byUser.saved == nil || d.byUser.saved.Tier != profiles.TierPro {
		t.Error("profile not saved as Pro")
	}
	if d.byUser.saved.OriginalTransactionID == nil || *d.byUser.saved.OriginalTransactionID != "orig-1" {
		t.Error("original transaction id not linked")
	}
	if len(d.auth0.tiers) != 1 || d.auth0.tiers[0] != "Pro" {
		t.Errorf("auth0 sync = %v, want [Pro]", d.auth0.tiers)
	}
}

func TestVerify_LifetimeOnlyGrantsPro(t *testing.T) {
	t.Parallel()
	d := newTestDeps()
	d.byUser.profile = freshProfile(t)
	d.verifier.results["LIFE"] = lifetimeTxnJSON(ProductProLifetime, "life-1", 0)

	rec := d.serve(t, "/v1/subscriptions/verify", `{"signedTransaction":"LIFE"}`, true)

	resp := verifyTier(t, rec)
	if resp.Tier != "Pro" {
		t.Errorf("tier = %q, want Pro", resp.Tier)
	}
	if resp.SubscriptionExpiry != nil {
		t.Errorf("subscriptionExpiry = %v, want null", resp.SubscriptionExpiry)
	}
	saved := d.byUser.saved
	if saved == nil {
		t.Fatal("profile not saved")
	}
	if saved.LifetimeTier != profiles.TierPro || saved.Tier != profiles.TierPro {
		t.Errorf("LifetimeTier/Tier = %v/%v, want Pro/Pro", saved.LifetimeTier, saved.Tier)
	}
	if saved.SubscriptionExpiry != nil {
		t.Errorf("SubscriptionExpiry = %v, want nil", saved.SubscriptionExpiry)
	}
	if saved.LifetimeOriginalTransactionID == nil || *saved.LifetimeOriginalTransactionID != "life-1" {
		t.Errorf("LifetimeOriginalTransactionID = %v, want life-1", saved.LifetimeOriginalTransactionID)
	}
	if want := time.UnixMilli(lifetimePurchaseMs).UTC(); saved.LifetimePurchasedAt == nil || !saved.LifetimePurchasedAt.Equal(want) {
		t.Errorf("LifetimePurchasedAt = %v, want %v", saved.LifetimePurchasedAt, want)
	}
	if len(d.auth0.tiers) != 1 || d.auth0.tiers[0] != "Pro" {
		t.Errorf("auth0 sync = %v, want [Pro]", d.auth0.tiers)
	}
}

func TestVerify_LifetimeWithExpiredMonthlyStaysPro(t *testing.T) {
	t.Parallel()
	d := newTestDeps()
	d.byUser.profile = freshProfile(t)
	d.verifier.results["LIFE"] = lifetimeTxnJSON(ProductProLifetime, "life-1", 0)
	d.verifier.results["OLD"] = txnJSON(ProductProMonthly, testBundleID, "orig-old", pastExpiryMs())

	rec := d.serve(t, "/v1/subscriptions/verify", `{"signedTransactions":["OLD","LIFE"]}`, true)

	resp := verifyTier(t, rec)
	if resp.Tier != "Pro" {
		t.Errorf("tier = %q, want Pro (expired monthly must not drop lifetime)", resp.Tier)
	}
	if d.byUser.saved == nil || d.byUser.saved.LifetimeTier != profiles.TierPro || d.byUser.saved.Tier != profiles.TierPro {
		t.Errorf("saved = %+v, want lifetime Pro kept", d.byUser.saved)
	}
}

func TestVerify_LifetimeWithActiveMonthlyGrantsBoth(t *testing.T) {
	t.Parallel()
	d := newTestDeps()
	d.byUser.profile = freshProfile(t)
	d.verifier.results["LIFE"] = lifetimeTxnJSON(ProductProLifetime, "life-1", 0)
	d.verifier.results["SUB"] = txnJSON(ProductPersonalMonthly, testBundleID, "orig-sub", futureExpiryMs())

	rec := d.serve(t, "/v1/subscriptions/verify", `{"signedTransactions":["SUB","LIFE"]}`, true)

	resp := verifyTier(t, rec)
	if resp.Tier != "Pro" {
		t.Errorf("tier = %q, want Pro", resp.Tier)
	}
	saved := d.byUser.saved
	if saved.Tier != profiles.TierPro || saved.LifetimeTier != profiles.TierPro {
		t.Errorf("Tier/LifetimeTier = %v/%v, want Pro/Pro", saved.Tier, saved.LifetimeTier)
	}
	if saved.SubscriptionExpiry == nil {
		t.Error("SubscriptionExpiry = nil, want the Personal subscription window recorded")
	}
	if saved.OriginalTransactionID == nil || *saved.OriginalTransactionID != "orig-sub" {
		t.Errorf("OriginalTransactionID = %v, want orig-sub", saved.OriginalTransactionID)
	}
}

func TestVerify_RevokedLifetimeIsNotGranted(t *testing.T) {
	t.Parallel()
	d := newTestDeps()
	d.byUser.profile = freshProfile(t)
	d.verifier.results["LIFE"] = lifetimeTxnJSON(ProductProLifetime, "life-1", lifetimePurchaseMs+1000)

	rec := d.serve(t, "/v1/subscriptions/verify", `{"signedTransaction":"LIFE"}`, true)

	resp := verifyTier(t, rec)
	if resp.Tier != "Free" {
		t.Errorf("tier = %q, want Free", resp.Tier)
	}
	saved := d.byUser.saved
	if saved.LifetimeTier != profiles.TierFree || saved.LifetimeOriginalTransactionID != nil {
		t.Errorf("lifetime = %v/%v, want none", saved.LifetimeTier, saved.LifetimeOriginalTransactionID)
	}
}

func TestVerify_RevokedSubscriptionIsSkipped(t *testing.T) {
	t.Parallel()
	d := newTestDeps()
	d.byUser.profile = freshProfile(t)
	d.verifier.results["REV"] = fmt.Sprintf(`{"transactionId":"t1","originalTransactionId":"o1","productId":%q,"bundleId":%q,"purchaseDate":1,"expiresDate":%d,"revocationDate":2,"environment":"Production"}`,
		ProductProMonthly, testBundleID, futureExpiryMs())

	rec := d.serve(t, "/v1/subscriptions/verify", `{"signedTransaction":"REV"}`, true)

	if resp := verifyTier(t, rec); resp.Tier != "Free" {
		t.Errorf("tier = %q, want Free (revoked subscription must not grant)", resp.Tier)
	}
}

func TestVerify_RevokedThenActiveSubscriptionGrantsTier(t *testing.T) {
	t.Parallel()
	d := newTestDeps()
	d.byUser.profile = freshProfile(t)
	d.verifier.results["REV"] = fmt.Sprintf(`{"transactionId":"t0","originalTransactionId":"orig-rev","productId":%q,"bundleId":%q,"purchaseDate":1,"expiresDate":%d,"revocationDate":2,"environment":"Production"}`,
		ProductProMonthly, testBundleID, futureExpiryMs())
	d.verifier.results["SUB"] = txnJSON(ProductProMonthly, testBundleID, "orig-sub", futureExpiryMs())

	rec := d.serve(t, "/v1/subscriptions/verify", `{"signedTransactions":["REV","SUB"]}`, true)

	if resp := verifyTier(t, rec); resp.Tier != "Pro" {
		t.Errorf("tier = %q, want Pro", resp.Tier)
	}
	saved := d.byUser.saved
	if saved == nil || saved.OriginalTransactionID == nil || *saved.OriginalTransactionID != "orig-sub" {
		t.Errorf("saved = %+v, want OriginalTransactionID orig-sub", saved)
	}
}

func TestVerify_LifetimeThenActiveMonthlyGrantsBoth(t *testing.T) {
	t.Parallel()
	d := newTestDeps()
	d.byUser.profile = freshProfile(t)
	d.verifier.results["LIFE"] = lifetimeTxnJSON(ProductProLifetime, "life-1", 0)
	d.verifier.results["SUB"] = txnJSON(ProductPersonalMonthly, testBundleID, "orig-sub", futureExpiryMs())

	rec := d.serve(t, "/v1/subscriptions/verify", `{"signedTransactions":["LIFE","SUB"]}`, true)

	resp := verifyTier(t, rec)
	if resp.Tier != "Pro" {
		t.Errorf("tier = %q, want Pro", resp.Tier)
	}
	saved := d.byUser.saved
	if saved.Tier != profiles.TierPro || saved.LifetimeTier != profiles.TierPro {
		t.Errorf("Tier/LifetimeTier = %v/%v, want Pro/Pro", saved.Tier, saved.LifetimeTier)
	}
	if saved.SubscriptionExpiry == nil {
		t.Error("SubscriptionExpiry = nil, want the Personal subscription window recorded")
	}
	if saved.OriginalTransactionID == nil || *saved.OriginalTransactionID != "orig-sub" {
		t.Errorf("OriginalTransactionID = %v, want orig-sub", saved.OriginalTransactionID)
	}
}

func TestVerify_TwoActiveSameTierKeepsFirstSeen(t *testing.T) {
	t.Parallel()
	d := newTestDeps()
	d.byUser.profile = freshProfile(t)
	firstExpiry := testNow.AddDate(0, 1, 0)
	secondExpiry := testNow.AddDate(0, 2, 0)
	d.verifier.results["FIRST"] = txnJSON(ProductProMonthly, testBundleID, "orig-first", firstExpiry.UnixMilli())
	d.verifier.results["SECOND"] = txnJSON(ProductProMonthly, testBundleID, "orig-second", secondExpiry.UnixMilli())

	rec := d.serve(t, "/v1/subscriptions/verify", `{"signedTransactions":["FIRST","SECOND"]}`, true)

	resp := verifyTier(t, rec)
	if resp.Tier != "Pro" {
		t.Errorf("tier = %q, want Pro", resp.Tier)
	}
	if resp.SubscriptionExpiry == nil || !time.Time(*resp.SubscriptionExpiry).Equal(firstExpiry) {
		t.Errorf("response subscriptionExpiry = %v, want %v", resp.SubscriptionExpiry, firstExpiry)
	}
	saved := d.byUser.saved
	if saved == nil {
		t.Fatal("profile not saved")
	}
	if saved.SubscriptionExpiry == nil || !saved.SubscriptionExpiry.Equal(firstExpiry) {
		t.Errorf("saved SubscriptionExpiry = %v, want %v", saved.SubscriptionExpiry, firstExpiry)
	}
	if saved.OriginalTransactionID == nil || *saved.OriginalTransactionID != "orig-first" {
		t.Errorf("saved OriginalTransactionID = %v, want orig-first", saved.OriginalTransactionID)
	}
}

func TestVerify_LifetimeOwnedByAnotherUserConflicts(t *testing.T) {
	t.Parallel()
	d := newTestDeps()
	d.byUser.profile = freshProfile(t)
	otherUser, err := profiles.NewProfile("auth0|other", "other@example.com", testNow)
	if err != nil {
		t.Fatalf("NewProfile: %v", err)
	}
	d.byTxn.profilesByTxnID = map[string]*profiles.UserProfile{"life-claimed": otherUser}
	d.verifier.results["LIFE"] = lifetimeTxnJSON(ProductProLifetime, "life-claimed", 0)

	rec := d.serve(t, "/v1/subscriptions/verify", `{"signedTransaction":"LIFE"}`, true)

	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409 (body=%s)", rec.Code, rec.Body.String())
	}
	if got := decodeError(t, rec).Error; got != "transaction_already_claimed" {
		t.Errorf("error = %q, want transaction_already_claimed", got)
	}
	if d.byUser.saved != nil {
		t.Error("caller profile must not be saved on conflict")
	}
}

func TestVerify_SaveReportsClaimedTransactionConflicts(t *testing.T) {
	t.Parallel()
	d := newTestDeps()
	d.byUser.profile = freshProfile(t)
	d.byUser.saveErr = fmt.Errorf("save: %w", profiles.ErrTransactionClaimed)
	d.verifier.results["SUB"] = lifetimeTxnJSON(ProductProLifetime, "life-raced", 0)

	rec := d.serve(t, "/v1/subscriptions/verify", `{"signedTransaction":"SUB"}`, true)

	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409 (body=%s)", rec.Code, rec.Body.String())
	}
	if got := decodeError(t, rec).Error; got != "transaction_already_claimed" {
		t.Errorf("error = %q, want transaction_already_claimed", got)
	}
}

func TestVerify_LifetimeReVerifyBySameOwner(t *testing.T) {
	t.Parallel()
	d := newTestDeps()
	p := freshProfile(t)
	d.byUser.profile = p
	d.byTxn.profilesByTxnID = map[string]*profiles.UserProfile{"life-1": p}
	d.verifier.results["LIFE"] = lifetimeTxnJSON(ProductProLifetime, "life-1", 0)

	rec := d.serve(t, "/v1/subscriptions/verify", `{"signedTransaction":"LIFE"}`, true)

	if resp := verifyTier(t, rec); resp.Tier != "Pro" {
		t.Errorf("tier = %q, want Pro", resp.Tier)
	}
}

func TestVerify_LifetimeUnknownProductIsRejected(t *testing.T) {
	t.Parallel()
	d := newTestDeps()
	d.byUser.profile = freshProfile(t)
	d.verifier.results["LIFE"] = lifetimeTxnJSON("uk.towncrierapp.mystery.lifetime", "life-1", 0)

	rec := d.serve(t, "/v1/subscriptions/verify", `{"signedTransaction":"LIFE"}`, true)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (body=%s)", rec.Code, rec.Body.String())
	}
	if got := decodeError(t, rec).Error; got != "invalid_transaction_payload" {
		t.Errorf("error = %q, want invalid_transaction_payload", got)
	}
}

func TestVerify_AnnualStoresProductID(t *testing.T) {
	t.Parallel()
	d := newTestDeps()
	d.byUser.profile = freshProfile(t)
	d.verifier.results["ANNUAL"] = txnJSON(ProductProAnnual, testBundleID, "orig-annual", futureExpiryMs())

	rec := d.serve(t, "/v1/subscriptions/verify", `{"signedTransaction":"ANNUAL"}`, true)

	if resp := verifyTier(t, rec); resp.Tier != "Pro" {
		t.Errorf("tier = %q, want Pro", resp.Tier)
	}
	saved := d.byUser.saved
	if saved.Tier != profiles.TierPro {
		t.Errorf("Tier = %v, want Pro", saved.Tier)
	}
	if saved.SubscriptionProductID == nil || *saved.SubscriptionProductID != ProductProAnnual {
		t.Errorf("SubscriptionProductID = %v, want %s", saved.SubscriptionProductID, ProductProAnnual)
	}
}

func TestVerify_RestoreWithNoActiveSubscriptionKeepsLifetime(t *testing.T) {
	t.Parallel()
	d := newTestDeps()
	p := freshProfile(t)
	p.GrantLifetime(profiles.TierPro, "life-1", testNow.AddDate(0, -2, 0))
	d.byUser.profile = p
	d.verifier.results["OLD"] = txnJSON(ProductProMonthly, testBundleID, "orig-old", pastExpiryMs())

	rec := d.serve(t, "/v1/subscriptions/verify", `{"signedTransactions":["OLD"]}`, true)

	resp := verifyTier(t, rec)
	if resp.Tier != "Pro" {
		t.Errorf("tier = %q, want Pro", resp.Tier)
	}
	saved := d.byUser.saved
	if saved.LifetimeTier != profiles.TierPro || saved.Tier != profiles.TierPro {
		t.Errorf("LifetimeTier/Tier = %v/%v, want Pro/Pro (verify never revokes lifetime)", saved.LifetimeTier, saved.Tier)
	}
	if len(d.auth0.tiers) != 1 || d.auth0.tiers[0] != "Pro" {
		t.Errorf("auth0 sync = %v, want [Pro]", d.auth0.tiers)
	}
}

func TestVerify_RestoreAllLapsedExpires(t *testing.T) {
	t.Parallel()
	d := newTestDeps()
	p := freshProfile(t)
	p.ActivateSubscription(profiles.TierPro, testNow.AddDate(1, 0, 0))
	d.byUser.profile = p
	// Both restored transactions are already expired — the user is Free.
	d.verifier.results["A"] = txnJSON(ProductProMonthly, testBundleID, "o1", pastExpiryMs())
	d.verifier.results["B"] = txnJSON(ProductPersonalMonthly, testBundleID, "o2", pastExpiryMs())

	rec := d.serve(t, "/v1/subscriptions/verify", `{"signedTransactions":["A","B"]}`, true)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String())
	}
	var resp verifyResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp.Tier != "Free" || resp.WatchZoneLimit != 1 {
		t.Errorf("tier=%q limit=%d, want Free/1", resp.Tier, resp.WatchZoneLimit)
	}
	if resp.SubscriptionExpiry != nil {
		t.Errorf("subscriptionExpiry = %v, want null", resp.SubscriptionExpiry)
	}
}

func TestVerify_ErrorContract(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		body       string
		setup      func(d *testDeps)
		wantStatus int
		wantError  string
	}{
		{
			name:       "malformed body",
			body:       "{not json",
			setup:      func(d *testDeps) { d.byUser.profile = nil },
			wantStatus: http.StatusBadRequest,
			wantError:  "malformed_request",
		},
		{
			name:       "no signed transactions",
			body:       "{}",
			wantStatus: http.StatusBadRequest,
			wantError:  "malformed_request",
		},
		{
			name: "jws failure",
			body: `{"signedTransaction":"BAD"}`,
			setup: func(d *testDeps) {
				d.byUser.profile = freshProfile(t)
				d.verifier.errs["BAD"] = &JWSVerificationError{Message: "tampered"}
			},
			wantStatus: http.StatusUnauthorized,
			wantError:  "invalid_transaction",
		},
		{
			name: "bundle mismatch",
			body: `{"signedTransaction":"WRONGBUNDLE"}`,
			setup: func(d *testDeps) {
				d.byUser.profile = freshProfile(t)
				d.verifier.results["WRONGBUNDLE"] = txnJSON(ProductProMonthly, "com.someone.else", "o", futureExpiryMs())
			},
			wantStatus: http.StatusBadRequest,
			wantError:  "invalid_transaction_payload",
		},
		{
			name: "unknown product",
			body: `{"signedTransaction":"UNKNOWN"}`,
			setup: func(d *testDeps) {
				d.byUser.profile = freshProfile(t)
				d.verifier.results["UNKNOWN"] = txnJSON("com.example.bogus", testBundleID, "o", futureExpiryMs())
			},
			wantStatus: http.StatusBadRequest,
			wantError:  "invalid_transaction_payload",
		},
		{
			name: "user not found",
			body: `{"signedTransaction":"JWS"}`,
			setup: func(d *testDeps) {
				d.byUser.getErr = profiles.ErrNotFound
				d.verifier.results["JWS"] = txnJSON(ProductProMonthly, testBundleID, "o", futureExpiryMs())
			},
			wantStatus: http.StatusNotFound,
			wantError:  "user_not_found",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			d := newTestDeps()
			if tc.setup != nil {
				tc.setup(d)
			}
			rec := d.serve(t, "/v1/subscriptions/verify", tc.body, true)
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d (body=%s)", rec.Code, tc.wantStatus, rec.Body.String())
			}
			if got := decodeError(t, rec).Error; got != tc.wantError {
				t.Errorf("error = %q, want %q", got, tc.wantError)
			}
		})
	}
}

func notificationJSON(notifType, uuid, signedTxn string) string {
	return fmt.Sprintf(`{"notificationType":%q,"notificationUUID":%q,"data":{"signedTransactionInfo":%q}}`,
		notifType, uuid, signedTxn)
}

func renewalPrefJSON(subtype, uuid string) string {
	return fmt.Sprintf(`{"notificationType":"DID_CHANGE_RENEWAL_PREF","subtype":%q,"notificationUUID":%q,"data":{"signedTransactionInfo":"INNER"}}`,
		subtype, uuid)
}

func TestWebhook_SubscribedActivatesProfile(t *testing.T) {
	t.Parallel()
	d := newTestDeps()
	d.byTxn.profile = freshProfile(t)
	d.verifier.results["hdr.OUTER.sig"] = notificationJSON("SUBSCRIBED", "uuid-1", "INNER")
	d.verifier.results["INNER"] = txnJSON(ProductProMonthly, testBundleID, "orig-1", futureExpiryMs())

	rec := d.serve(t, "/v1/webhooks/appstore", `{"signedPayload":"hdr.OUTER.sig"}`, false)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String())
	}
	if d.byTxn.saved == nil || d.byTxn.saved.Tier != profiles.TierPro {
		t.Error("profile not activated to Pro")
	}
	if len(d.auth0.tiers) != 1 || d.auth0.tiers[0] != "Pro" {
		t.Errorf("auth0 sync = %v", d.auth0.tiers)
	}
	if len(d.idempotency.marked) != 1 || d.idempotency.marked[0] != "uuid-1" {
		t.Errorf("marked = %v, want [uuid-1]", d.idempotency.marked)
	}
}

// TestWebhook_Auth0UserNotFoundReturns200 pins the contract that a
// missing Auth0 user during the tier sync must not fail the webhook, since the
// Postgres profile (already saved) is the source of truth.
func TestWebhook_Auth0UserNotFoundReturns200(t *testing.T) {
	t.Parallel()
	d := newTestDeps()
	d.byTxn.profile = freshProfile(t)
	d.auth0.err = profiles.ErrAuth0UserNotFound
	d.verifier.results["hdr.OUTER.sig"] = notificationJSON("SUBSCRIBED", "uuid-webhook-404", "INNER")
	d.verifier.results["INNER"] = txnJSON(ProductProMonthly, testBundleID, "orig-1", futureExpiryMs())

	rec := d.serve(t, "/v1/webhooks/appstore", `{"signedPayload":"hdr.OUTER.sig"}`, false)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (missing Auth0 user must not fail the webhook), body=%s", rec.Code, rec.Body.String())
	}
	if d.byTxn.saved == nil || d.byTxn.saved.Tier != profiles.TierPro {
		t.Error("profile not saved despite missing Auth0 user")
	}
	if len(d.idempotency.marked) != 1 || d.idempotency.marked[0] != "uuid-webhook-404" {
		t.Errorf("marked = %v, want [uuid-webhook-404]", d.idempotency.marked)
	}
}

func TestWebhook_DuplicateIsNoOp(t *testing.T) {
	t.Parallel()
	d := newTestDeps()
	d.byTxn.profile = freshProfile(t)
	d.idempotency.processed["uuid-1"] = true
	d.verifier.results["hdr.OUTER.sig"] = notificationJSON("SUBSCRIBED", "uuid-1", "INNER")
	d.verifier.results["INNER"] = txnJSON(ProductProMonthly, testBundleID, "orig-1", futureExpiryMs())

	rec := d.serve(t, "/v1/webhooks/appstore", `{"signedPayload":"hdr.OUTER.sig"}`, false)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if d.byTxn.saved != nil {
		t.Error("duplicate should not save the profile")
	}
	if len(d.idempotency.marked) != 0 {
		t.Errorf("duplicate should not re-mark, got %v", d.idempotency.marked)
	}
}

func TestWebhook_UnknownSubscriberStillMarksProcessed(t *testing.T) {
	t.Parallel()
	d := newTestDeps()
	d.byTxn.profile = nil // no matching subscriber
	d.verifier.results["hdr.OUTER.sig"] = notificationJSON("DID_RENEW", "uuid-2", "INNER")
	d.verifier.results["INNER"] = txnJSON(ProductProMonthly, testBundleID, "orig-x", futureExpiryMs())

	rec := d.serve(t, "/v1/webhooks/appstore", `{"signedPayload":"hdr.OUTER.sig"}`, false)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if d.byTxn.saved != nil {
		t.Error("no subscriber should mean no save")
	}
	if len(d.idempotency.marked) != 1 {
		t.Errorf("should still mark processed, got %v", d.idempotency.marked)
	}
}

func TestWebhook_ErrorContract(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		body       string
		setup      func(d *testDeps)
		wantStatus int
		wantError  string
	}{
		{"malformed body", "{nope", nil, http.StatusBadRequest, "malformed_request"},
		{"empty payload", `{"signedPayload":""}`, nil, http.StatusBadRequest, "malformed_request"},
		{
			name: "jws failure",
			body: `{"signedPayload":"hdr.BAD.sig"}`,
			setup: func(d *testDeps) {
				d.verifier.errs["hdr.BAD.sig"] = &JWSVerificationError{Message: "bad chain"}
			},
			wantStatus: http.StatusUnauthorized,
			wantError:  "invalid_notification",
		},
		{
			name: "malformed notification payload",
			body: `{"signedPayload":"hdr.OUTER.sig"}`,
			setup: func(d *testDeps) {
				d.verifier.results["hdr.OUTER.sig"] = `{"notificationType":"SUBSCRIBED","notificationUUID":"u","data":{}}`
			},
			wantStatus: http.StatusBadRequest,
			wantError:  "invalid_notification_payload",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			d := newTestDeps()
			if tc.setup != nil {
				tc.setup(d)
			}
			rec := d.serve(t, "/v1/webhooks/appstore", tc.body, false)
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d (body=%s)", rec.Code, tc.wantStatus, rec.Body.String())
			}
			if got := decodeError(t, rec).Error; got != tc.wantError {
				t.Errorf("error = %q, want %q", got, tc.wantError)
			}
		})
	}
}

// spanStarter mimics otelhttp: it begins a server span on the request ctx so
// the webhook handler (further in) has a live span to stamp.
func spanStarter(next http.Handler) http.Handler {
	tracer := otel.Tracer("test")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, span := tracer.Start(r.Context(), "request")
		defer span.End()
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// serveWithSpan swaps in an in-memory global TracerProvider for one request.
// Callers must not use t.Parallel(): mutating the global provider is safe only
// while no sibling test body runs concurrently.
func (d *testDeps) serveWithSpan(t *testing.T, path, body string) (*httptest.ResponseRecorder, sdktrace.ReadOnlySpan) {
	t.Helper()

	prev := otel.GetTracerProvider()
	spanRec := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spanRec))
	otel.SetTracerProvider(tp)
	t.Cleanup(func() {
		_ = tp.Shutdown(context.Background())
		otel.SetTracerProvider(prev)
	})

	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	spanStarter(d.mux).ServeHTTP(rec, req)

	spans := spanRec.Ended()
	if len(spans) != 1 {
		t.Fatalf("expected 1 recorded span, got %d", len(spans))
	}
	return rec, spans[0]
}

func spanAttrString(span sdktrace.ReadOnlySpan, key string) (string, bool) {
	for _, kv := range span.Attributes() {
		if string(kv.Key) == key {
			return kv.Value.AsString(), true
		}
	}
	return "", false
}

func TestWebhook_StampsNotificationTypeOnRequestSpan(t *testing.T) {
	d := newTestDeps()
	d.byTxn.profile = freshProfile(t)
	d.verifier.results["hdr.OUTER.sig"] = notificationJSON("SUBSCRIBED", "uuid-1", "INNER")
	d.verifier.results["INNER"] = txnJSON(ProductProMonthly, testBundleID, "orig-1", futureExpiryMs())

	rec, span := d.serveWithSpan(t, "/v1/webhooks/appstore", `{"signedPayload":"hdr.OUTER.sig"}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String())
	}
	got, ok := spanAttrString(span, "assn.notification_type")
	if !ok || got != "SUBSCRIBED" {
		t.Errorf("assn.notification_type: got %q (present=%v), want %q", got, ok, "SUBSCRIBED")
	}
	if _, ok := spanAttrString(span, "assn.subtype"); ok {
		t.Error("assn.subtype: present, want absent when the notification carries no subtype")
	}
}

func TestWebhook_StampsSubtypeOnRequestSpanWhenPresent(t *testing.T) {
	d := newTestDeps()
	d.byTxn.profile = freshProfile(t)
	d.verifier.results["hdr.OUTER.sig"] = renewalPrefJSON("UPGRADE", "uuid-2")
	d.verifier.results["INNER"] = txnJSON(ProductProMonthly, testBundleID, "orig-1", futureExpiryMs())

	rec, span := d.serveWithSpan(t, "/v1/webhooks/appstore", `{"signedPayload":"hdr.OUTER.sig"}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String())
	}
	if got, ok := spanAttrString(span, "assn.notification_type"); !ok || got != "DID_CHANGE_RENEWAL_PREF" {
		t.Errorf("assn.notification_type: got %q (present=%v), want %q", got, ok, "DID_CHANGE_RENEWAL_PREF")
	}
	if got, ok := spanAttrString(span, "assn.subtype"); !ok || got != "UPGRADE" {
		t.Errorf("assn.subtype: got %q (present=%v), want %q", got, ok, "UPGRADE")
	}
}

// TestWebhook_StampsNotificationTypeEvenWhenIgnored pins the "including for
// notifications the handler ignores" requirement: an unknown subscriber is
// silently marked processed with no profile mutation, but the span must still
// carry the notification type — visibility into what Apple sent is the point.
func TestWebhook_StampsNotificationTypeEvenWhenIgnored(t *testing.T) {
	d := newTestDeps()
	d.byTxn.profile = nil // no matching subscriber
	d.verifier.results["hdr.OUTER.sig"] = notificationJSON("DID_RENEW", "uuid-3", "INNER")
	d.verifier.results["INNER"] = txnJSON(ProductProMonthly, testBundleID, "orig-x", futureExpiryMs())

	rec, span := d.serveWithSpan(t, "/v1/webhooks/appstore", `{"signedPayload":"hdr.OUTER.sig"}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String())
	}
	if got, ok := spanAttrString(span, "assn.notification_type"); !ok || got != "DID_RENEW" {
		t.Errorf("assn.notification_type: got %q (present=%v), want %q", got, ok, "DID_RENEW")
	}
}

func TestApplyNotification(t *testing.T) {
	t.Parallel()
	future := testNow.AddDate(0, 1, 0).UTC()
	tests := []struct {
		name        string
		notifType   string
		subtype     string
		productID   string
		startTier   profiles.SubscriptionTier
		wantErr     bool
		wantChanged bool
		wantTier    profiles.SubscriptionTier
		wantGrace   bool
		wantExpiry  bool // when true, assert SubscriptionExpiry == future
	}{
		{"subscribed", "SUBSCRIBED", "", ProductProMonthly, profiles.TierFree, false, true, profiles.TierPro, false, false},
		{"offer redeemed", "OFFER_REDEEMED", "", ProductProMonthly, profiles.TierFree, false, true, profiles.TierPro, false, false},
		{"did renew same product keeps tier", "DID_RENEW", "", ProductProMonthly, profiles.TierPro, false, true, profiles.TierPro, false, true},
		{"did renew lower product downgrades tier", "DID_RENEW", "", ProductPersonalMonthly, profiles.TierPro, false, true, profiles.TierPersonal, false, true},
		{"did renew unknown product errors", "DID_RENEW", "", "uk.towncrierapp.mystery.monthly", profiles.TierPro, true, false, profiles.TierPro, false, false},
		{"upgrade", "DID_CHANGE_RENEWAL_PREF", "UPGRADE", ProductProMonthly, profiles.TierPersonal, false, true, profiles.TierPro, false, false},
		{"downgrade no change", "DID_CHANGE_RENEWAL_PREF", "DOWNGRADE", ProductProMonthly, profiles.TierPro, false, false, profiles.TierPro, false, false},
		{"grace period", "DID_FAIL_TO_RENEW", "GRACE_PERIOD", ProductProMonthly, profiles.TierPro, false, true, profiles.TierPro, true, false},
		{"fail to renew expires", "DID_FAIL_TO_RENEW", "", ProductProMonthly, profiles.TierPro, false, true, profiles.TierFree, false, false},
		{"expired", "EXPIRED", "", ProductProMonthly, profiles.TierPro, false, true, profiles.TierFree, false, false},
		{"revoke", "REVOKE", "", ProductProMonthly, profiles.TierPro, false, true, profiles.TierFree, false, false},
		{"unknown type ignored", "PRICE_INCREASE", "", ProductProMonthly, profiles.TierPro, false, false, profiles.TierPro, false, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := freshProfile(t)
			p.Tier = tc.startTier
			notif := DecodedNotification{NotificationType: tc.notifType, Subtype: tc.subtype}
			txn := DecodedTransaction{ProductID: tc.productID, ExpiresDate: future}

			changed, err := applyNotification(p, notif, txn)
			if tc.wantErr {
				if err == nil {
					t.Fatal("applyNotification: want error, got nil")
				}
				if changed {
					t.Error("changed = true, want false on error")
				}
				if p.Tier != tc.startTier {
					t.Errorf("tier = %v after error, want unchanged %v", p.Tier, tc.startTier)
				}
				if p.SubscriptionExpiry != nil {
					t.Errorf("expiry = %v after error, want unmutated (nil)", p.SubscriptionExpiry)
				}
				if p.GracePeriodExpiry != nil {
					t.Error("grace period set after error, want unmutated")
				}
				return
			}
			if err != nil {
				t.Fatalf("applyNotification: %v", err)
			}
			if changed != tc.wantChanged {
				t.Errorf("changed = %v, want %v", changed, tc.wantChanged)
			}
			if p.Tier != tc.wantTier {
				t.Errorf("tier = %v, want %v", p.Tier, tc.wantTier)
			}
			if (p.GracePeriodExpiry != nil) != tc.wantGrace {
				t.Errorf("grace set = %v, want %v", p.GracePeriodExpiry != nil, tc.wantGrace)
			}
			if tc.wantExpiry && (p.SubscriptionExpiry == nil || !p.SubscriptionExpiry.Equal(future)) {
				t.Errorf("expiry = %v, want %v", p.SubscriptionExpiry, future)
			}
		})
	}
}

func TestVerify_RejectsSandboxTransactionInProduction(t *testing.T) {
	t.Parallel()
	d := newTestDeps() // allowedEnvs = ["Production"]
	d.byUser.profile = freshProfile(t)
	d.verifier.results["JWS_SANDBOX"] = txnJSONEnv(ProductProMonthly, testBundleID, "orig-1", futureExpiryMs(), "Sandbox")

	rec := d.serve(t, "/v1/subscriptions/verify", `{"signedTransaction":"JWS_SANDBOX"}`, true)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (body=%s)", rec.Code, rec.Body.String())
	}
	if got := decodeError(t, rec).Error; got != "invalid_transaction_payload" {
		t.Errorf("error = %q, want invalid_transaction_payload", got)
	}
	if d.byUser.saved != nil {
		t.Error("profile must not be saved on environment mismatch")
	}
	if len(d.auth0.tiers) != 0 {
		t.Error("auth0 must not be synced on environment mismatch")
	}
}

func TestVerify_AcceptsProductionTransaction(t *testing.T) {
	t.Parallel()
	d := newTestDeps() // allowedEnvs = ["Production"]
	d.byUser.profile = freshProfile(t)
	d.verifier.results["JWS_PROD"] = txnJSON(ProductProMonthly, testBundleID, "orig-1", futureExpiryMs())

	rec := d.serve(t, "/v1/subscriptions/verify", `{"signedTransaction":"JWS_PROD"}`, true)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String())
	}
	if d.byUser.saved == nil || d.byUser.saved.Tier != profiles.TierPro {
		t.Error("profile not saved as Pro")
	}
}

func TestVerify_AcceptsSandboxWhenConfiguredForSandbox(t *testing.T) {
	t.Parallel()
	d := newTestDepsWithEnvs([]string{"Sandbox"})
	d.byUser.profile = freshProfile(t)
	d.verifier.results["JWS_SANDBOX"] = txnJSONEnv(ProductProMonthly, testBundleID, "orig-1", futureExpiryMs(), "Sandbox")

	rec := d.serve(t, "/v1/subscriptions/verify", `{"signedTransaction":"JWS_SANDBOX"}`, true)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String())
	}
	if d.byUser.saved == nil || d.byUser.saved.Tier != profiles.TierPro {
		t.Error("profile not saved as Pro")
	}
}

func TestVerify_AcceptsBothEnvironmentsWhenAllowlistHasTwo(t *testing.T) {
	t.Parallel()
	allowBoth := []string{"Sandbox", "Production"}

	t.Run("accepts Production", func(t *testing.T) {
		t.Parallel()
		d := newTestDepsWithEnvs(allowBoth)
		d.byUser.profile = freshProfile(t)
		d.verifier.results["JWS_PROD"] = txnJSON(ProductProMonthly, testBundleID, "orig-1", futureExpiryMs())

		rec := d.serve(t, "/v1/subscriptions/verify", `{"signedTransaction":"JWS_PROD"}`, true)
		if rec.Code != http.StatusOK {
			t.Fatalf("Production status = %d, body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("accepts Sandbox", func(t *testing.T) {
		t.Parallel()
		d := newTestDepsWithEnvs(allowBoth)
		d.byUser.profile = freshProfile(t)
		d.verifier.results["JWS_SBX"] = txnJSONEnv(ProductProMonthly, testBundleID, "orig-2", futureExpiryMs(), "Sandbox")

		rec := d.serve(t, "/v1/subscriptions/verify", `{"signedTransaction":"JWS_SBX"}`, true)
		if rec.Code != http.StatusOK {
			t.Fatalf("Sandbox status = %d, body=%s", rec.Code, rec.Body.String())
		}
	})
}

func TestWebhook_IgnoresSandboxTransactionInProduction(t *testing.T) {
	t.Parallel()
	d := newTestDeps() // allowedEnvs = ["Production"]
	d.byTxn.profile = freshProfile(t)
	d.verifier.results["hdr.OUTER.sig"] = notificationJSON("SUBSCRIBED", "uuid-env1", "INNER_SBX")
	d.verifier.results["INNER_SBX"] = txnJSONEnv(ProductProMonthly, testBundleID, "orig-1", futureExpiryMs(), "Sandbox")

	rec := d.serve(t, "/v1/webhooks/appstore", `{"signedPayload":"hdr.OUTER.sig"}`, false)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String())
	}
	if d.byTxn.saved != nil {
		t.Error("profile must not be mutated when webhook environment mismatches")
	}
	if len(d.auth0.tiers) != 0 {
		t.Error("auth0 must not be synced when webhook environment mismatches")
	}
	// Notification must still be marked processed (Apple should not retry).
	if len(d.idempotency.marked) != 1 || d.idempotency.marked[0] != "uuid-env1" {
		t.Errorf("should still mark processed, got %v", d.idempotency.marked)
	}
}

func TestVerify_RejectsTransactionOwnedByAnotherUser(t *testing.T) {
	t.Parallel()
	d := newTestDeps()
	d.byUser.profile = freshProfile(t)

	otherUser, err := profiles.NewProfile("auth0|other", "other@example.com", testNow)
	if err != nil {
		t.Fatalf("NewProfile: %v", err)
	}
	d.byTxn.profilesByTxnID = map[string]*profiles.UserProfile{
		"orig-claimed": otherUser,
	}
	d.verifier.results["JWS_CONFLICT"] = txnJSON(ProductProMonthly, testBundleID, "orig-claimed", futureExpiryMs())

	rec := d.serve(t, "/v1/subscriptions/verify", `{"signedTransaction":"JWS_CONFLICT"}`, true)

	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409 (body=%s)", rec.Code, rec.Body.String())
	}
	if got := decodeError(t, rec).Error; got != "transaction_already_claimed" {
		t.Errorf("error = %q, want transaction_already_claimed", got)
	}
	if d.byUser.saved != nil {
		t.Error("caller profile must not be saved on conflict")
	}
	if len(d.auth0.tiers) != 0 {
		t.Error("auth0 must not be synced on conflict")
	}
}

func TestVerify_AllowsReVerifyBySameOwner(t *testing.T) {
	t.Parallel()
	d := newTestDeps()
	p := freshProfile(t) // UserID = testUserID = "auth0|u1"
	d.byUser.profile = p
	// Same user already owns the tx id — idempotent re-verify should succeed.
	d.byTxn.profilesByTxnID = map[string]*profiles.UserProfile{
		"orig-1": p,
	}
	d.verifier.results["JWS_REVERIFY"] = txnJSON(ProductProMonthly, testBundleID, "orig-1", futureExpiryMs())

	rec := d.serve(t, "/v1/subscriptions/verify", `{"signedTransaction":"JWS_REVERIFY"}`, true)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String())
	}
}

func TestVerify_AllowsFirstTimeClaim(t *testing.T) {
	t.Parallel()
	d := newTestDeps()
	d.byUser.profile = freshProfile(t)
	d.verifier.results["JWS_FIRST"] = txnJSON(ProductProMonthly, testBundleID, "orig-new", futureExpiryMs())

	rec := d.serve(t, "/v1/subscriptions/verify", `{"signedTransaction":"JWS_FIRST"}`, true)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String())
	}
	if d.byUser.saved == nil || d.byUser.saved.Tier != profiles.TierPro {
		t.Error("profile not saved as Pro on first claim")
	}
}

// TestWebhook_RejectsMalformedPayloadBeforeVerify uses the verifier call count
// to prove the expensive crypto path is never entered.
func TestWebhook_RejectsMalformedPayloadBeforeVerify(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		payload string
	}{
		{"no dots", "nodots"},
		{"one dot", "a.b"},
		{"three dots", "a.b.c.d"},
		{"empty first segment", ".b.c"},
		{"empty second segment", "a..c"},
		{"empty third segment", "a.b."},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			d := newTestDeps()
			body := `{"signedPayload":"` + tc.payload + `"}`
			rec := d.serve(t, "/v1/webhooks/appstore", body, false)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400 (body=%s)", rec.Code, rec.Body.String())
			}
			if got := decodeError(t, rec).Error; got != "malformed_request" {
				t.Errorf("error = %q, want malformed_request", got)
			}
			if d.verifier.callCount != 0 {
				t.Errorf("verifier called %d time(s), want 0 — expensive crypto must not run on malformed input", d.verifier.callCount)
			}
		})
	}
}

// TestWebhook_RejectsOversizedPayloadBeforeVerify uses the verifier call count
// to prove the expensive crypto path is never entered.
func TestWebhook_RejectsOversizedPayloadBeforeVerify(t *testing.T) {
	t.Parallel()
	d := newTestDeps()

	// Segments need not be valid base64: the size check must fire before decode.
	bigSeg := strings.Repeat("A", maxWebhookPayloadBytes+1)
	oversized := bigSeg + "." + bigSeg + "." + bigSeg

	body := `{"signedPayload":"` + oversized + `"}`
	// Post straight to the mux so the serve helper's body cap does not fire first.
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/webhooks/appstore", strings.NewReader(body))
	rec := httptest.NewRecorder()
	d.mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 (body=%s)", rec.Code, rec.Body.String())
	}
	if got := decodeError(t, rec).Error; got != "malformed_request" {
		t.Errorf("error = %q, want malformed_request", got)
	}
	if d.verifier.callCount != 0 {
		t.Errorf("verifier called %d time(s), want 0 — expensive crypto must not run on oversized input", d.verifier.callCount)
	}
}

// decodeJSONLogLines splits newline-delimited JSON log output into decoded
// records, skipping blank lines.
func decodeJSONLogLines(t *testing.T, raw []byte) []map[string]any {
	t.Helper()
	var lines []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		if line == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("decode log line %q: %v", line, err)
		}
		lines = append(lines, m)
	}
	return lines
}

// findLogLine returns the first decoded log record whose "msg" field matches
// msg, and whether one was found.
func findLogLine(lines []map[string]any, msg string) (map[string]any, bool) {
	for _, l := range lines {
		if l["msg"] == msg {
			return l, true
		}
	}
	return nil, false
}

// TestVerify_LogsOutcomeOnSuccess pins the observability requirement:
// a successful verify must emit a single info-level "subscription verify
// completed" log line reporting the resulting tier, how many signed
// transactions were submitted, and whether the call changed the stored tier
// — with no userID, JWS/transaction content, or Apple original transaction id
// anywhere in the record.
func TestVerify_LogsOutcomeOnSuccess(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	d := newTestDepsWithEnvsAndLogger(testAllowedEnvs, logger)
	d.byUser.profile = freshProfile(t) // starts Free
	d.verifier.results["JWS_PRO"] = txnJSON(ProductProMonthly, testBundleID, "orig-1", futureExpiryMs())

	rec := d.serve(t, "/v1/subscriptions/verify", `{"signedTransaction":"JWS_PRO"}`, true)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String())
	}

	line, ok := findLogLine(decodeJSONLogLines(t, buf.Bytes()), "subscription verify completed")
	if !ok {
		t.Fatalf("expected info log %q not found in log output: %s", "subscription verify completed", buf.String())
	}
	if line["level"] != "INFO" {
		t.Errorf("level = %v, want %q", line["level"], "INFO")
	}
	if line["tier"] != "Pro" {
		t.Errorf("tier = %v, want %q", line["tier"], "Pro")
	}
	if line["transactionCount"] != float64(1) {
		t.Errorf("transactionCount = %v, want 1", line["transactionCount"])
	}
	if line["tierChanged"] != true {
		t.Errorf("tierChanged = %v, want true (Free -> Pro)", line["tierChanged"])
	}
	for _, forbidden := range []string{"userID", "user", "signedTransaction", "originalTransactionId", "jws"} {
		if _, present := line[forbidden]; present {
			t.Errorf("log line must not contain %q, got %v", forbidden, line[forbidden])
		}
	}
	if strings.Contains(buf.String(), testUserID) {
		t.Errorf("log output must not contain the userID %q: %s", testUserID, buf.String())
	}
	if strings.Contains(buf.String(), "orig-1") {
		t.Errorf("log output must not contain the Apple original transaction id: %s", buf.String())
	}
	if strings.Contains(buf.String(), "JWS_PRO") {
		t.Errorf("log output must not contain the raw signed transaction: %s", buf.String())
	}
}

// TestVerify_LogsNoChangeOnIdempotentReVerify pins tierChanged=false for a
// re-verify that resolves to the same tier the profile already had.
func TestVerify_LogsNoChangeOnIdempotentReVerify(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	d := newTestDepsWithEnvsAndLogger(testAllowedEnvs, logger)
	p := freshProfile(t) // UserID = testUserID
	d.byUser.profile = p
	d.byTxn.profilesByTxnID = map[string]*profiles.UserProfile{"orig-1": p}
	d.verifier.results["JWS_REVERIFY"] = txnJSON(ProductProMonthly, testBundleID, "orig-1", futureExpiryMs())

	// First verify: Free -> Pro.
	rec := d.serve(t, "/v1/subscriptions/verify", `{"signedTransaction":"JWS_REVERIFY"}`, true)
	if rec.Code != http.StatusOK {
		t.Fatalf("first verify status = %d, body=%s", rec.Code, rec.Body.String())
	}
	buf.Reset()

	// Second verify with the same already-active transaction: Pro -> Pro, a no-op.
	rec = d.serve(t, "/v1/subscriptions/verify", `{"signedTransaction":"JWS_REVERIFY"}`, true)
	if rec.Code != http.StatusOK {
		t.Fatalf("second verify status = %d, body=%s", rec.Code, rec.Body.String())
	}

	line, ok := findLogLine(decodeJSONLogLines(t, buf.Bytes()), "subscription verify completed")
	if !ok {
		t.Fatalf("expected info log not found in log output: %s", buf.String())
	}
	if line["tier"] != "Pro" {
		t.Errorf("tier = %v, want %q", line["tier"], "Pro")
	}
	if line["tierChanged"] != false {
		t.Errorf("tierChanged = %v, want false (Pro -> Pro re-verify)", line["tierChanged"])
	}
}

// TestVerify_LogsOnly_NoInfoLogOnFailure asserts that a verify request that
// fails before reaching the success path (e.g. JWS verification failure)
// does not emit the "subscription verify completed" info log.
func TestVerify_LogsOnly_NoInfoLogOnFailure(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	d := newTestDepsWithEnvsAndLogger(testAllowedEnvs, logger)
	d.byUser.profile = freshProfile(t)
	d.verifier.errs["BAD"] = &JWSVerificationError{Message: "tampered"}

	rec := d.serve(t, "/v1/subscriptions/verify", `{"signedTransaction":"BAD"}`, true)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401 (body=%s)", rec.Code, rec.Body.String())
	}
	if _, ok := findLogLine(decodeJSONLogLines(t, buf.Bytes()), "subscription verify completed"); ok {
		t.Errorf("success log must not be emitted on a failed verify: %s", buf.String())
	}
}

// TestWebhook_WellFormedPayloadReachesVerifier asserts a structurally valid
// 3-segment JWS within the size bound still reaches the verifier.
func TestWebhook_WellFormedPayloadReachesVerifier(t *testing.T) {
	t.Parallel()
	d := newTestDeps()
	d.byTxn.profile = freshProfile(t)
	d.verifier.results["hdr.pay.sig"] = notificationJSON("SUBSCRIBED", "uuid-wf1", "INNER")
	d.verifier.results["INNER"] = txnJSON(ProductProMonthly, testBundleID, "orig-wf1", futureExpiryMs())

	rec := d.serve(t, "/v1/webhooks/appstore", `{"signedPayload":"hdr.pay.sig"}`, false)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String())
	}
	if d.verifier.callCount == 0 {
		t.Error("verifier was not called — well-formed payload must reach the verifier")
	}
}

func TestVerify_SetsSubscriptionInTrial(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		txns map[string]string
		body string
		want bool
		tier profiles.SubscriptionTier
	}{
		{
			name: "single free trial transaction",
			txns: map[string]string{"JWS_A": trialTxnJSON(ProductPersonalMonthly, futureExpiryMs())},
			body: `{"signedTransaction":"JWS_A"}`,
			want: true,
			tier: profiles.TierPersonal,
		},
		{
			name: "single full-price transaction",
			txns: map[string]string{"JWS_A": txnJSON(ProductPersonalMonthly, testBundleID, "orig-1", futureExpiryMs())},
			body: `{"signedTransaction":"JWS_A"}`,
			want: false,
			tier: profiles.TierPersonal,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d := newTestDeps()
			d.byUser.profile = freshProfile(t)
			for k, v := range tt.txns {
				d.verifier.results[k] = v
			}

			rec := d.serve(t, "/v1/subscriptions/verify", tt.body, true)

			verifyTier(t, rec)
			if d.byUser.saved == nil || d.byUser.saved.SubscriptionInTrial != tt.want {
				t.Errorf("saved SubscriptionInTrial = %v, want %v", d.byUser.saved != nil && d.byUser.saved.SubscriptionInTrial, tt.want)
			}
		})
	}
}

func TestVerify_HigherTierPaidWinsOverLowerTierTrial(t *testing.T) {
	t.Parallel()
	d := newTestDeps()
	d.byUser.profile = freshProfile(t)
	d.verifier.results["JWS_TRIAL"] = trialTxnJSON(ProductPersonalMonthly, futureExpiryMs())
	d.verifier.results["JWS_PAID"] = txnJSON(ProductProMonthly, testBundleID, "orig-1", futureExpiryMs())

	rec := d.serve(t, "/v1/subscriptions/verify", `{"signedTransactions":["JWS_TRIAL","JWS_PAID"]}`, true)

	if resp := verifyTier(t, rec); resp.Tier != "Pro" {
		t.Fatalf("tier = %q, want Pro", resp.Tier)
	}
	if d.byUser.saved == nil || d.byUser.saved.SubscriptionInTrial {
		t.Error("SubscriptionInTrial = true, want false (higher paid tier wins)")
	}
}

func TestVerify_RetriesSaveAfterVersionConflict(t *testing.T) {
	t.Parallel()
	d := newTestDeps()
	d.byUser.profile = freshProfile(t)
	conflicts := 2
	d.byUser.beforeSave = func() {
		if conflicts > 0 {
			conflicts--
			d.byUser.concurrentWrite()
		}
	}
	d.verifier.results["JWS_PRO"] = txnJSON(ProductProMonthly, testBundleID, "orig-1", futureExpiryMs())

	rec := d.serve(t, "/v1/subscriptions/verify", `{"signedTransaction":"JWS_PRO"}`, true)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String())
	}
	if d.byUser.saved == nil || d.byUser.saved.Tier != profiles.TierPro {
		t.Error("profile not saved as Pro")
	}
	if len(d.auth0.tiers) != 1 {
		t.Errorf("auth0 sync = %v, want exactly one call", d.auth0.tiers)
	}
}

func TestVerify_FailsAfterThreeVersionConflicts(t *testing.T) {
	t.Parallel()
	d := newTestDeps()
	d.byUser.profile = freshProfile(t)
	d.byUser.beforeSave = d.byUser.concurrentWrite
	d.verifier.results["JWS_PRO"] = txnJSON(ProductProMonthly, testBundleID, "orig-1", futureExpiryMs())

	rec := d.serve(t, "/v1/subscriptions/verify", `{"signedTransaction":"JWS_PRO"}`, true)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if d.byUser.saveCalls != 3 {
		t.Errorf("save calls = %d, want 3", d.byUser.saveCalls)
	}
	if len(d.auth0.tiers) != 0 {
		t.Errorf("auth0 sync = %v, want none", d.auth0.tiers)
	}
}

func TestVerify_DuringGracePeriod(t *testing.T) {
	t.Parallel()
	lapsed := testNow.Add(-time.Hour).Truncate(time.Millisecond)
	graceEnd := testNow.AddDate(0, 0, 10)
	txn := func(origTxn string, purchaseMs int64, expires time.Time, extra string) string {
		return fmt.Sprintf(`{"transactionId":"t","originalTransactionId":%q,"productId":%q,"bundleId":%q,"purchaseDate":%d,"expiresDate":%d,%s"environment":"Production"}`,
			origTxn, ProductProMonthly, testBundleID, purchaseMs, expires.UnixMilli(), extra)
	}
	revoked := fmt.Sprintf(`"revocationDate":%d,`, lapsed.UnixMilli())
	for name, tc := range map[string]struct {
		graceEnd time.Time
		txns     []string
		wantKept bool
	}{
		"lapsed transaction keeps access": {graceEnd, []string{txn("orig-1", 1, lapsed, "")}, true},
		"unknown product keeps access": {graceEnd, []string{
			strings.Replace(txn("orig-1", 1, lapsed, ""), ProductProMonthly, "unknown", 1)}, true},
		"latest purchase is not revoked":       {graceEnd, []string{txn("orig-1", 1, lapsed, revoked), txn("orig-1", 2, lapsed, "")}, true},
		"latest purchase is revoked":           {graceEnd, []string{txn("orig-1", 2, lapsed, revoked), txn("orig-1", 1, lapsed, "")}, false},
		"revoked":                              {graceEnd, []string{txn("orig-1", 1, lapsed, revoked)}, false},
		"different original transaction id":    {graceEnd, []string{txn("orig-2", 1, lapsed, "")}, false},
		"non-consumable is not a subscription": {graceEnd, []string{txn("orig-1", 1, lapsed, `"type":"Non-Consumable",`+revoked)}, false},
		"grace ends now":                       {testNow, []string{txn("orig-1", 1, lapsed, "")}, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := newTestDeps()
			p := freshProfile(t)
			p.LinkOriginalTransactionID("orig-1")
			p.ActivateAppStoreSubscription(profiles.TierPro, lapsed, ProductProMonthly, true)
			p.EnterGracePeriod(tc.graceEnd)
			d.byUser.profile = p
			signed := make([]string, len(tc.txns))
			for i, payload := range tc.txns {
				signed[i] = fmt.Sprintf("JWS%d", i)
				d.verifier.results[signed[i]] = payload
			}

			rec := d.serve(t, "/v1/subscriptions/verify", `{"signedTransactions":["`+strings.Join(signed, `","`)+`"]}`, true)

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String())
			}
			saved := d.byUser.saved
			if saved == nil {
				t.Fatal("profile not saved")
			}
			var resp verifyResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if !tc.wantKept {
				if saved.Tier != profiles.TierFree || saved.SubscriptionExpiry != nil || saved.GracePeriodExpiry != nil || resp.Tier != "Free" {
					t.Errorf("saved = %+v, response tier %q, want expired", saved, resp.Tier)
				}
				return
			}
			if saved.Tier != profiles.TierPro || resp.Tier != "Pro" || !saved.SubscriptionInTrial {
				t.Errorf("saved = %+v, response tier %q, want Pro", saved, resp.Tier)
			}
			if saved.SubscriptionExpiry == nil || !saved.SubscriptionExpiry.Equal(lapsed) ||
				saved.GracePeriodExpiry == nil || !saved.GracePeriodExpiry.Equal(tc.graceEnd) ||
				saved.SubscriptionProductID == nil || *saved.SubscriptionProductID != ProductProMonthly {
				t.Errorf("stored subscription changed: %+v", saved)
			}
		})
	}
}

func TestVerify_LiveRenewalClearsGracePeriod(t *testing.T) {
	t.Parallel()
	d := newTestDeps()
	p := freshProfile(t)
	p.LinkOriginalTransactionID("orig-1")
	p.ActivateAppStoreSubscription(profiles.TierPro, testNow.Add(-time.Hour), ProductProMonthly, false)
	p.EnterGracePeriod(testNow.AddDate(0, 0, 10))
	d.byUser.profile = p
	d.verifier.results["LIVE"] = txnJSON(ProductProMonthly, testBundleID, "orig-1", futureExpiryMs())

	rec := d.serve(t, "/v1/subscriptions/verify", `{"signedTransaction":"LIVE"}`, true)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String())
	}
	if saved := d.byUser.saved; saved == nil || saved.GracePeriodExpiry != nil || saved.Tier != profiles.TierPro {
		t.Errorf("saved = %+v", saved)
	}
}
