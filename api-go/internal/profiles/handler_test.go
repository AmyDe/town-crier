package profiles

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/AmyDe/town-crier/api-go/internal/auth"
	"github.com/AmyDe/town-crier/api-go/internal/platform"
)

// fakeStore is a hand-written profile store for handler tests. It models the
// optimistic version check: Get returns a copy carrying the stored version, and
// Save fails with ErrCASPreconditionFailed when that version is stale.
type fakeStore struct {
	byID      map[string]*UserProfile
	versions  map[string]int
	saveErr   error
	getErr    error
	deleteErr error
	saved     []*UserProfile
	deleted   []string
	activity  []string

	// beforeSave runs at the start of each Save, to simulate a concurrent writer.
	beforeSave func(f *fakeStore)
}

func newFakeStore() *fakeStore {
	return &fakeStore{byID: map[string]*UserProfile{}, versions: map[string]int{}}
}

func (f *fakeStore) Get(_ context.Context, userID string) (*UserProfile, error) {
	if f.getErr != nil {
		return nil, f.getErr
	}
	p, ok := f.byID[userID]
	if !ok {
		return nil, ErrNotFound
	}
	cp := *p
	cp.IsNew = false
	cp.Version = f.versions[userID]
	return &cp, nil
}

// concurrentWrite simulates another writer saving the profile since it was read.
func (f *fakeStore) concurrentWrite(userID string) {
	f.versions[userID]++
}

func (f *fakeStore) Save(_ context.Context, p *UserProfile) error {
	if f.beforeSave != nil {
		f.beforeSave(f)
	}
	if f.saveErr != nil {
		return f.saveErr
	}
	_, exists := f.byID[p.UserID]
	cp := *p
	switch {
	case p.IsNew && exists:
		return platform.ErrCASPreconditionFailed
	case p.IsNew:
		f.versions[p.UserID] = 0
	case !exists || f.versions[p.UserID] != p.Version:
		return platform.ErrCASPreconditionFailed
	default:
		f.versions[p.UserID]++
	}
	cp.IsNew = false
	cp.Version = f.versions[p.UserID]
	p.IsNew = false
	p.Version = cp.Version
	f.byID[p.UserID] = &cp
	f.saved = append(f.saved, &cp)
	return nil
}

func (f *fakeStore) RecordActivity(_ context.Context, userID string, at time.Time) error {
	p, ok := f.byID[userID]
	if !ok {
		return nil
	}
	p.LastActiveAt = at
	f.activity = append(f.activity, userID)
	return nil
}

func (f *fakeStore) Delete(_ context.Context, userID string) error {
	if f.deleteErr != nil {
		return f.deleteErr
	}
	if _, ok := f.byID[userID]; !ok {
		return ErrNotFound
	}
	delete(f.byID, userID)
	f.deleted = append(f.deleted, userID)
	return nil
}

// fakeAuth0 records management calls for assertion.
type fakeAuth0 struct {
	tierUpdates  map[string]string
	deletedUsers []string
	updateErr    error
	deleteErr    error
}

func newFakeAuth0() *fakeAuth0 { return &fakeAuth0{tierUpdates: map[string]string{}} }

func (f *fakeAuth0) UpdateSubscriptionTier(_ context.Context, userID, tier string) error {
	if f.updateErr != nil {
		return f.updateErr
	}
	f.tierUpdates[userID] = tier
	return nil
}

func (f *fakeAuth0) DeleteUser(_ context.Context, userID string) error {
	if f.deleteErr != nil {
		return f.deleteErr
	}
	f.deletedUsers = append(f.deletedUsers, userID)
	return nil
}

// fakeChildDeleter is a hand-written per-container cascade deleter. When calls is
// non-nil it appends "<label>:<userID>" on each invocation, so a test can assert
// both coverage (which containers were erased) and order across a shared log.
type fakeChildDeleter struct {
	label string
	calls *[]string
	err   error
}

func (f fakeChildDeleter) DeleteAllByUserID(_ context.Context, userID string) error {
	if f.calls != nil {
		*f.calls = append(*f.calls, f.label+":"+userID)
	}
	return f.err
}

// fakeRedemptionAnonymiser is a hand-written offer-code redemption anonymiser.
// When calls is non-nil it appends "offerCodes:<userID>" on each invocation, so
// a test can assert the GDPR offer-code scrub runs in the cascade.
type fakeRedemptionAnonymiser struct {
	calls *[]string
	err   error
}

func (f fakeRedemptionAnonymiser) AnonymiseRedemptionsByUserID(_ context.Context, userID string) error {
	if f.calls != nil {
		*f.calls = append(*f.calls, "offerCodes:"+userID)
	}
	return f.err
}

type fakeBillingEraser struct{ calls *[]string }

func (f fakeBillingEraser) EraseBilling(_ context.Context, userID string) error {
	if f.calls != nil {
		*f.calls = append(*f.calls, "billing:"+userID)
	}
	return nil
}

// recordingCascade builds a CascadeDeleters whose deleters all append to the
// shared calls log (pass nil for a no-op cascade). Individual deleters can be
// overwritten by a test to inject a failure in one container.
func recordingCascade(calls *[]string) CascadeDeleters {
	return CascadeDeleters{
		Notifications:       fakeChildDeleter{label: "notifications", calls: calls},
		WatchZones:          fakeChildDeleter{label: "watchZones", calls: calls},
		SavedApplications:   fakeChildDeleter{label: "savedApplications", calls: calls},
		DeviceRegistrations: fakeChildDeleter{label: "deviceRegistrations", calls: calls},
		NotificationState:   fakeChildDeleter{label: "notificationState", calls: calls},
		Webhooks:            fakeChildDeleter{label: "webhooks", calls: calls},
		OfferCodes:          fakeRedemptionAnonymiser{calls: calls},
		Billing:             fakeBillingEraser{calls: calls},
		SubscriptionLedger:  fakeChildDeleter{label: "subscriptionLedger", calls: calls},
	}
}

func newTestHandler(store profileStore, a0 Auth0Manager) *handler {
	return newTestHandlerCascade(store, a0, recordingCascade(nil))
}

func newTestHandlerCascade(store profileStore, a0 Auth0Manager, cascade CascadeDeleters) *handler {
	now := func() time.Time { return time.Date(2026, 6, 11, 12, 0, 0, 0, time.UTC) }
	return newHandler(store, a0, cascade, ExportReaders{}, now, slog.New(slog.DiscardHandler))
}

// newTestHandlerExport builds a handler with the export readers wired, for the
// GDPR-export tests.
func newTestHandlerExport(store profileStore, a0 Auth0Manager, readers ExportReaders) *handler {
	now := func() time.Time { return time.Date(2026, 6, 11, 12, 0, 0, 0, time.UTC) }
	return newHandler(store, a0, CascadeDeleters{}, readers, now, slog.New(slog.DiscardHandler))
}

// withSubject builds a request carrying an authenticated subject in context, as
// the auth middleware would after validating the bearer token.
func withSubject(method, target, sub, body string) *http.Request {
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	r := httptest.NewRequestWithContext(context.Background(), method, target, reader)
	return r.WithContext(auth.WithSubject(r.Context(), sub))
}

func TestHandler_CreateProfile_ReturnsOkCamelCase(t *testing.T) {
	t.Parallel()

	store := newFakeStore()
	h := newTestHandler(store, newFakeAuth0())

	rec := httptest.NewRecorder()
	h.create(rec, withSubject(http.MethodPost, "/v1/me", "auth0|new", ""))

	if rec.Code != http.StatusOK {
		t.Fatalf("status: got %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
		t.Errorf("content-type: got %q", ct)
	}

	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	// { userId, pushEnabled, tier } in camelCase, tier as string.
	if got["userId"] != "auth0|new" {
		t.Errorf("userId: got %v", got["userId"])
	}
	if got["pushEnabled"] != true {
		t.Errorf("pushEnabled: got %v, want true", got["pushEnabled"])
	}
	if got["tier"] != "Free" {
		t.Errorf("tier: got %v, want Free", got["tier"])
	}
	if len(store.saved) != 1 {
		t.Errorf("expected profile persisted once, got %d", len(store.saved))
	}
}

func TestHandler_CreateProfile_Idempotent(t *testing.T) {
	t.Parallel()

	store := newFakeStore()
	existing, _ := NewProfile("auth0|abc", "user@example.com", time.Now())
	store.byID["auth0|abc"] = existing
	h := newTestHandler(store, newFakeAuth0())

	rec := httptest.NewRecorder()
	h.create(rec, withSubject(http.MethodPost, "/v1/me", "auth0|abc", ""))

	if rec.Code != http.StatusOK {
		t.Fatalf("status: got %d, want 200", rec.Code)
	}
	// Re-creating an existing profile must not register a second one.
	for _, p := range store.saved {
		if p.UserID == "auth0|abc" {
			// allowed only if email backfill occurred; here email already set, so
			// no save should happen.
			t.Errorf("existing profile re-saved unexpectedly")
		}
	}
}

func TestHandler_GetProfile_OkAndNotFound(t *testing.T) {
	t.Parallel()

	store := newFakeStore()
	p := &UserProfile{
		UserID:       "auth0|abc",
		Preferences:  NotificationPreferences{PushEnabled: true, DigestDay: time.Wednesday, EmailDigestEnabled: true, SavedDecisionPush: false, SavedDecisionEmail: true},
		Tier:         TierPersonal,
		LastActiveAt: time.Now(),
	}
	store.byID["auth0|abc"] = p
	h := newTestHandler(store, newFakeAuth0())

	rec := httptest.NewRecorder()
	h.get(rec, withSubject(http.MethodGet, "/v1/me", "auth0|abc", ""))
	if rec.Code != http.StatusOK {
		t.Fatalf("get status: got %d, want 200", rec.Code)
	}
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	// camelCase; DigestDay serialised as the enum NAME.
	if got["userId"] != "auth0|abc" || got["digestDay"] != "Wednesday" || got["tier"] != "Personal" {
		t.Errorf("body wrong: %v", got)
	}
	if got["savedDecisionPush"] != false || got["savedDecisionEmail"] != true {
		t.Errorf("saved-decision flags wrong: %v", got)
	}

	// Missing profile -> bodyless 404 (the error envelope is backfilled by
	// middleware, not the handler).
	rec2 := httptest.NewRecorder()
	h.get(rec2, withSubject(http.MethodGet, "/v1/me", "auth0|missing", ""))
	if rec2.Code != http.StatusNotFound {
		t.Errorf("get missing: got %d, want 404", rec2.Code)
	}
	if rec2.Body.Len() != 0 {
		t.Errorf("404 should be bodyless (middleware backfills), got %q", rec2.Body.String())
	}
}

func TestHandler_GetProfile_ReportsEffectiveTierForLapsedPaid(t *testing.T) {
	t.Parallel()

	store := newFakeStore()
	past := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC) // before the handler clock (2026-06-11)
	store.byID["auth0|lapsed"] = &UserProfile{
		UserID:             "auth0|lapsed",
		Preferences:        DefaultPreferences(),
		Tier:               TierPro,
		SubscriptionExpiry: &past,
		LastActiveAt:       time.Now(),
	}
	h := newTestHandler(store, newFakeAuth0())

	rec := httptest.NewRecorder()
	h.get(rec, withSubject(http.MethodGet, "/v1/me", "auth0|lapsed", ""))
	if rec.Code != http.StatusOK {
		t.Fatalf("status: got %d, want 200", rec.Code)
	}
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	// GET /v1/me must report the EFFECTIVE tier so the iOS app (which re-resolves
	// tier from this endpoint) sees the lapsed Pro grant as Free.
	if got["tier"] != "Free" {
		t.Errorf("tier: got %v, want Free (lapsed Pro reads as effective Free)", got["tier"])
	}
}

func TestHandler_CreateProfile_ReportsEffectiveTierForLapsedPaid(t *testing.T) {
	t.Parallel()

	store := newFakeStore()
	past := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	existing, _ := NewProfile("auth0|lapsed", "user@example.com", time.Now())
	existing.Tier = TierPro
	existing.SubscriptionExpiry = &past
	store.byID["auth0|lapsed"] = existing
	h := newTestHandler(store, newFakeAuth0())

	rec := httptest.NewRecorder()
	h.create(rec, withSubject(http.MethodPost, "/v1/me", "auth0|lapsed", ""))
	if rec.Code != http.StatusOK {
		t.Fatalf("status: got %d, want 200", rec.Code)
	}
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got["tier"] != "Free" {
		t.Errorf("tier: got %v, want Free (lapsed Pro reads as effective Free)", got["tier"])
	}
}

func patchPreferences(t *testing.T, stored NotificationPreferences, body string) NotificationPreferences {
	t.Helper()

	store := newFakeStore()
	existing, _ := NewProfile("auth0|abc", "", time.Now())
	existing.Preferences = stored
	store.byID["auth0|abc"] = existing
	h := newTestHandler(store, newFakeAuth0())

	rec := httptest.NewRecorder()
	h.patch(rec, withSubject(http.MethodPatch, "/v1/me", "auth0|abc", body))
	if rec.Code != http.StatusOK {
		t.Fatalf("patch status: got %d, want 200", rec.Code)
	}
	if len(store.saved) == 0 {
		t.Fatal("profile was not saved")
	}
	return store.saved[len(store.saved)-1].Preferences
}

func TestHandler_PatchProfile_KeepsStoredPreferencesTheBodyOmits(t *testing.T) {
	t.Parallel()

	stored := NotificationPreferences{
		PushEnabled:        true,
		DigestDay:          time.Friday,
		EmailDigestEnabled: false,
		SavedDecisionPush:  false,
		SavedDecisionEmail: false,
	}
	got := patchPreferences(t, stored, `{"pushEnabled":false}`)

	want := stored
	want.PushEnabled = false
	if got != want {
		t.Errorf("preferences: got %+v, want %+v", got, want)
	}
}

func TestHandler_PatchProfile_SetsEveryFieldWhenBodyHasAll(t *testing.T) {
	t.Parallel()

	stored := NotificationPreferences{PushEnabled: true, DigestDay: time.Friday, EmailDigestEnabled: true, SavedDecisionPush: true, SavedDecisionEmail: true}
	body := `{"pushEnabled":false,"digestDay":"Wednesday","emailDigestEnabled":false,"savedDecisionPush":false,"savedDecisionEmail":false}`
	got := patchPreferences(t, stored, body)

	want := NotificationPreferences{DigestDay: time.Wednesday}
	if got != want {
		t.Errorf("preferences: got %+v, want %+v", got, want)
	}
}

func TestHandler_PatchProfile_EmptyBodyChangesNothing(t *testing.T) {
	t.Parallel()

	stored := NotificationPreferences{PushEnabled: false, DigestDay: time.Saturday, EmailDigestEnabled: false, SavedDecisionPush: true, SavedDecisionEmail: false}
	for _, body := range []string{``, `{}`} {
		if got := patchPreferences(t, stored, body); got != stored {
			t.Errorf("body %q: got %+v, want %+v", body, got, stored)
		}
	}
}

func TestHandler_PatchProfile_AcceptsDigestDayAsString(t *testing.T) {
	t.Parallel()

	store := newFakeStore()
	existing, _ := NewProfile("auth0|abc", "", time.Now())
	store.byID["auth0|abc"] = existing
	h := newTestHandler(store, newFakeAuth0())

	body := `{"pushEnabled":true,"digestDay":"Wednesday","emailDigestEnabled":true,"savedDecisionPush":true,"savedDecisionEmail":true}`
	rec := httptest.NewRecorder()
	h.patch(rec, withSubject(http.MethodPatch, "/v1/me", "auth0|abc", body))

	if rec.Code != http.StatusOK {
		t.Fatalf("patch status: got %d, want 200", rec.Code)
	}
	var got map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if got["digestDay"] != "Wednesday" {
		t.Errorf("digestDay: got %v, want Wednesday", got["digestDay"])
	}
}

func TestHandler_PatchProfile_AcceptsDigestDayAsInt(t *testing.T) {
	t.Parallel()

	store := newFakeStore()
	existing, _ := NewProfile("auth0|abc", "", time.Now())
	store.byID["auth0|abc"] = existing
	h := newTestHandler(store, newFakeAuth0())

	// The API accepts digestDay as an integer in addition to the weekday name;
	// the handler must accept both.
	body := `{"pushEnabled":true,"digestDay":3}`
	rec := httptest.NewRecorder()
	h.patch(rec, withSubject(http.MethodPatch, "/v1/me", "auth0|abc", body))

	if rec.Code != http.StatusOK {
		t.Fatalf("patch status: got %d, want 200", rec.Code)
	}
	var got map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if got["digestDay"] != "Wednesday" {
		t.Errorf("digestDay from int 3: got %v, want Wednesday", got["digestDay"])
	}
}

func TestHandler_PatchProfile_DigestDayIntBounds(t *testing.T) {
	t.Parallel()
	tests := []struct {
		day        string
		wantStatus int
		wantDay    string
	}{
		{day: "0", wantStatus: http.StatusOK, wantDay: "Sunday"},
		{day: "6", wantStatus: http.StatusOK, wantDay: "Saturday"},
		{day: "-1", wantStatus: http.StatusBadRequest},
		{day: "7", wantStatus: http.StatusBadRequest},
		{day: "9", wantStatus: http.StatusBadRequest},
	}
	for _, tc := range tests {
		t.Run(tc.day, func(t *testing.T) {
			t.Parallel()
			store := newFakeStore()
			existing, _ := NewProfile("auth0|abc", "", time.Now())
			store.byID["auth0|abc"] = existing
			h := newTestHandler(store, newFakeAuth0())

			body := `{"pushEnabled":true,"digestDay":` + tc.day + `}`
			rec := httptest.NewRecorder()
			h.patch(rec, withSubject(http.MethodPatch, "/v1/me", "auth0|abc", body))

			if rec.Code != tc.wantStatus {
				t.Fatalf("patch status: got %d, want %d", rec.Code, tc.wantStatus)
			}
			if tc.wantStatus != http.StatusOK {
				return
			}
			var got map[string]any
			_ = json.Unmarshal(rec.Body.Bytes(), &got)
			if got["digestDay"] != tc.wantDay {
				t.Errorf("digestDay: got %v, want %s", got["digestDay"], tc.wantDay)
			}
		})
	}
}

func TestHandler_PatchProfile_NotFound(t *testing.T) {
	t.Parallel()

	h := newTestHandler(newFakeStore(), newFakeAuth0())
	rec := httptest.NewRecorder()
	h.patch(rec, withSubject(http.MethodPatch, "/v1/me", "auth0|missing", `{"pushEnabled":true}`))
	if rec.Code != http.StatusNotFound {
		t.Errorf("patch missing: got %d, want 404", rec.Code)
	}
}

func TestHandler_DeleteProfile_CascadesEveryContainerThenProfileThenAuth0(t *testing.T) {
	t.Parallel()

	store := newFakeStore()
	existing, _ := NewProfile("auth0|abc", "", time.Now())
	store.byID["auth0|abc"] = existing
	a0 := newFakeAuth0()
	var calls []string
	h := newTestHandlerCascade(store, a0, recordingCascade(&calls))

	rec := httptest.NewRecorder()
	h.delete(rec, withSubject(http.MethodDelete, "/v1/me", "auth0|abc", ""))

	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete status: got %d, want 204", rec.Code)
	}
	if rec.Body.Len() != 0 {
		t.Errorf("204 should be bodyless, got %q", rec.Body.String())
	}
	// Complete UK GDPR Art. 17 erasure: every per-user container is cleared, in a
	// fixed order, before the profile document is removed.
	want := []string{
		"notifications:auth0|abc",
		"watchZones:auth0|abc",
		"savedApplications:auth0|abc",
		"deviceRegistrations:auth0|abc",
		"notificationState:auth0|abc",
		"webhooks:auth0|abc",
		"offerCodes:auth0|abc",
		"billing:auth0|abc",
		"subscriptionLedger:auth0|abc",
		"subscriptionLedger:auth0|abc",
	}
	if !slices.Equal(calls, want) {
		t.Errorf("cascade coverage/order: got %v, want %v", calls, want)
	}
	if len(store.deleted) != 1 || store.deleted[0] != "auth0|abc" {
		t.Errorf("profile not deleted from store: %v", store.deleted)
	}
	if len(a0.deletedUsers) != 1 || a0.deletedUsers[0] != "auth0|abc" {
		t.Errorf("auth0 user not deleted: %v", a0.deletedUsers)
	}
}

// A child-container erasure failure must abort the cascade before the profile and
// the Auth0 user are touched, so the account stays intact and a repeat DELETE can
// retry the erasure (no partial, irrecoverable deletion).
func TestHandler_DeleteProfile_ChildCascadeFailureLeavesProfileAndAuth0Intact(t *testing.T) {
	t.Parallel()

	store := newFakeStore()
	existing, _ := NewProfile("auth0|abc", "", time.Now())
	store.byID["auth0|abc"] = existing
	a0 := newFakeAuth0()
	cascade := recordingCascade(nil)
	cascade.WatchZones = fakeChildDeleter{label: "watchZones", err: errors.New("db down")}
	h := newTestHandlerCascade(store, a0, cascade)

	rec := httptest.NewRecorder()
	h.delete(rec, withSubject(http.MethodDelete, "/v1/me", "auth0|abc", ""))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("delete status: got %d, want 500", rec.Code)
	}
	if len(store.deleted) != 0 {
		t.Errorf("profile must survive a child-cascade failure, got deleted %v", store.deleted)
	}
	if len(a0.deletedUsers) != 0 {
		t.Errorf("auth0 user must survive a child-cascade failure, got deleted %v", a0.deletedUsers)
	}
}

// An offer-code anonymise failure must abort the cascade before the profile and
// the Auth0 user are touched, so the back-reference stays scrubbable on a repeat
// DELETE rather than the account being half-erased.
func TestHandler_DeleteProfile_OfferCodeAnonymiseFailureLeavesProfileAndAuth0Intact(t *testing.T) {
	t.Parallel()

	store := newFakeStore()
	existing, _ := NewProfile("auth0|abc", "", time.Now())
	store.byID["auth0|abc"] = existing
	a0 := newFakeAuth0()
	cascade := recordingCascade(nil)
	cascade.OfferCodes = fakeRedemptionAnonymiser{err: errors.New("db down")}
	h := newTestHandlerCascade(store, a0, cascade)

	rec := httptest.NewRecorder()
	h.delete(rec, withSubject(http.MethodDelete, "/v1/me", "auth0|abc", ""))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("delete status: got %d, want 500", rec.Code)
	}
	if len(store.deleted) != 0 {
		t.Errorf("profile must survive an offer-code anonymise failure, got deleted %v", store.deleted)
	}
	if len(a0.deletedUsers) != 0 {
		t.Errorf("auth0 user must survive an offer-code anonymise failure, got deleted %v", a0.deletedUsers)
	}
}

func TestHandler_DeleteProfile_WebhookDeleteFailureLeavesProfileAndAuth0Intact(t *testing.T) {
	t.Parallel()

	store := newFakeStore()
	existing, _ := NewProfile("auth0|abc", "", time.Now())
	store.byID["auth0|abc"] = existing
	a0 := newFakeAuth0()
	cascade := recordingCascade(nil)
	cascade.Webhooks = fakeChildDeleter{label: "webhooks", err: errors.New("db down")}
	h := newTestHandlerCascade(store, a0, cascade)

	rec := httptest.NewRecorder()
	h.delete(rec, withSubject(http.MethodDelete, "/v1/me", "auth0|abc", ""))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("delete status: got %d, want 500", rec.Code)
	}
	if len(store.deleted) != 0 || len(a0.deletedUsers) != 0 {
		t.Errorf("profile and auth0 must survive, deleted %v and %v", store.deleted, a0.deletedUsers)
	}
}

// Auth0 is deleted last: an Auth0 Management-API failure must not strand
// un-erased data, so by the time it runs every container and the profile row
// are already gone.
func TestHandler_DeleteProfile_Auth0DeletedAfterAllUserData(t *testing.T) {
	t.Parallel()

	store := newFakeStore()
	existing, _ := NewProfile("auth0|abc", "", time.Now())
	store.byID["auth0|abc"] = existing
	a0 := newFakeAuth0()
	a0.deleteErr = errors.New("auth0 m2m down")
	var calls []string
	h := newTestHandlerCascade(store, a0, recordingCascade(&calls))

	rec := httptest.NewRecorder()
	h.delete(rec, withSubject(http.MethodDelete, "/v1/me", "auth0|abc", ""))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("delete status: got %d, want 500", rec.Code)
	}
	if len(calls) != 10 {
		t.Errorf("all child containers and the offer-code anonymise must run before the auth0 step, got %v", calls)
	}
	if len(store.deleted) != 1 {
		t.Errorf("profile must be erased before the auth0 step, got %v", store.deleted)
	}
}

func TestHandler_DeleteProfile_MissingProfileStillRunsCascadeAndAuth0(t *testing.T) {
	t.Parallel()

	a0 := newFakeAuth0()
	var calls []string
	h := newTestHandlerCascade(newFakeStore(), a0, recordingCascade(&calls))
	rec := httptest.NewRecorder()
	h.delete(rec, withSubject(http.MethodDelete, "/v1/me", "auth0|missing", ""))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("delete missing: got %d, want 204", rec.Code)
	}
	if rec.Body.Len() != 0 {
		t.Errorf("204 should be bodyless, got %q", rec.Body.String())
	}
	if len(calls) != 10 {
		t.Errorf("cascade should run for a missing profile: %v", calls)
	}
	if len(a0.deletedUsers) != 1 || a0.deletedUsers[0] != "auth0|missing" {
		t.Errorf("auth0 delete should run for a missing profile: %v", a0.deletedUsers)
	}
}

func TestHandler_DeleteProfile_RetryAfterAuth0FailureSucceeds(t *testing.T) {
	t.Parallel()

	store := newFakeStore()
	existing, _ := NewProfile("auth0|abc", "", time.Now())
	store.byID["auth0|abc"] = existing
	a0 := newFakeAuth0()
	a0.deleteErr = errors.New("auth0 down")
	h := newTestHandlerCascade(store, a0, recordingCascade(nil))

	rec := httptest.NewRecorder()
	h.delete(rec, withSubject(http.MethodDelete, "/v1/me", "auth0|abc", ""))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("first delete: got %d, want 500", rec.Code)
	}
	if len(store.deleted) != 1 {
		t.Fatalf("profile should be gone after the first attempt: %v", store.deleted)
	}

	a0.deleteErr = nil
	rec = httptest.NewRecorder()
	h.delete(rec, withSubject(http.MethodDelete, "/v1/me", "auth0|abc", ""))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("retry delete: got %d, want 204", rec.Code)
	}
	if len(a0.deletedUsers) != 1 || a0.deletedUsers[0] != "auth0|abc" {
		t.Errorf("auth0 user not deleted on retry: %v", a0.deletedUsers)
	}
}

func TestHandler_ExportData_NestedContract(t *testing.T) {
	t.Parallel()

	store := newFakeStore()
	email := "user@example.com"
	expiry := time.Date(2099, 12, 31, 0, 0, 0, 0, time.UTC)
	p := &UserProfile{
		UserID:             "auth0|abc",
		Email:              &email,
		Preferences:        NotificationPreferences{PushEnabled: true, DigestDay: time.Friday, EmailDigestEnabled: true, SavedDecisionPush: true, SavedDecisionEmail: false},
		ZonePreferences:    map[string]ZonePreferences{"z1": {NewApplicationPush: true, NewApplicationEmail: false, DecisionPush: true, DecisionEmail: true}},
		Tier:               TierPro,
		SubscriptionExpiry: &expiry,
		LastActiveAt:       time.Now(),
	}
	store.byID["auth0|abc"] = p
	h := newTestHandler(store, newFakeAuth0())

	rec := httptest.NewRecorder()
	h.exportData(rec, withSubject(http.MethodGet, "/v1/me/data", "auth0|abc", ""))

	if rec.Code != http.StatusOK {
		t.Fatalf("export status: got %d, want 200", rec.Code)
	}
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if got["userId"] != "auth0|abc" || got["email"] != "user@example.com" {
		t.Errorf("top-level wrong: %v", got)
	}
	np, ok := got["notificationPreferences"].(map[string]any)
	if !ok {
		t.Fatalf("notificationPreferences missing/not object: %v", got["notificationPreferences"])
	}
	if np["digestDay"] != "Friday" || np["savedDecisionEmail"] != false {
		t.Errorf("notificationPreferences wrong: %v", np)
	}
	zps, ok := np["zonePreferences"].([]any)
	if !ok || len(zps) != 1 {
		t.Fatalf("zonePreferences should be a 1-element array: %v", np["zonePreferences"])
	}
	zp := zps[0].(map[string]any)
	if zp["zoneId"] != "z1" || zp["newApplicationEmail"] != false {
		t.Errorf("exported zone prefs wrong: %v", zp)
	}
	sub, ok := got["subscription"].(map[string]any)
	if !ok || sub["tier"] != "Pro" {
		t.Errorf("subscription wrong: %v", got["subscription"])
	}
	// Timestamps use a numeric offset — "+00:00", never Go's RFC 3339 "Z".
	if sub["expiresAt"] != "2099-12-31T00:00:00+00:00" {
		t.Errorf("expiresAt wire format: got %v, want 2099-12-31T00:00:00+00:00", sub["expiresAt"])
	}
	if sub["gracePeriodExpiresAt"] != nil {
		t.Errorf("gracePeriodExpiresAt: got %v, want null", sub["gracePeriodExpiresAt"])
	}
	// This handler is built with no export readers (newTestHandler passes a
	// zero ExportReaders), so the child collections must still render as empty
	// arrays — never null.
	for _, k := range []string{"watchZones", "notifications", "savedApplications", "deviceRegistrations", "offerCodeRedemptions"} {
		arr, ok := got[k].([]any)
		if !ok {
			t.Errorf("%s should be an array, got %v", k, got[k])
			continue
		}
		if len(arr) != 0 {
			t.Errorf("%s should be empty with no readers, got %v", k, arr)
		}
	}
}

// TestHandler_ExportData_PopulatedChildCollections drives the export end-to-end
// through the handler with the readers wired: every child collection is present,
// non-empty, and correctly shaped in the HTTP response body.
func TestHandler_ExportData_PopulatedChildCollections(t *testing.T) {
	t.Parallel()

	store := newFakeStore()
	store.byID["auth0|abc"] = &UserProfile{
		UserID:       "auth0|abc",
		Preferences:  DefaultPreferences(),
		Tier:         TierPro,
		LastActiveAt: time.Now(),
	}
	h := newTestHandlerExport(store, newFakeAuth0(), populatedReaders(t))

	rec := httptest.NewRecorder()
	h.exportData(rec, withSubject(http.MethodGet, "/v1/me/data", "auth0|abc", ""))
	if rec.Code != http.StatusOK {
		t.Fatalf("export status: got %d, want 200", rec.Code)
	}
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	for _, k := range []string{"watchZones", "notifications", "savedApplications", "deviceRegistrations", "offerCodeRedemptions"} {
		arr, ok := got[k].([]any)
		if !ok {
			t.Errorf("%s should be an array, got %v", k, got[k])
			continue
		}
		if len(arr) == 0 {
			t.Errorf("%s should be populated, got empty", k)
		}
	}
}

func TestHandler_ExportData_NotFound(t *testing.T) {
	t.Parallel()

	h := newTestHandler(newFakeStore(), newFakeAuth0())
	rec := httptest.NewRecorder()
	h.exportData(rec, withSubject(http.MethodGet, "/v1/me/data", "auth0|missing", ""))
	if rec.Code != http.StatusNotFound {
		t.Errorf("export missing: got %d, want 404", rec.Code)
	}
}

// conflictingWrites makes the next n Saves lose a race: another writer upgrades
// the stored tier to Pro just before each one.
func conflictingWrites(store *fakeStore, userID string, n int) {
	store.beforeSave = func(f *fakeStore) {
		if n == 0 {
			return
		}
		n--
		f.byID[userID].Tier = TierPro
		f.concurrentWrite(userID)
	}
}

func TestHandler_PatchProfile_RetriesAfterConflictAndKeepsConcurrentTier(t *testing.T) {
	t.Parallel()

	store := newFakeStore()
	existing, _ := NewProfile("auth0|abc", "", time.Now())
	store.byID["auth0|abc"] = existing
	conflictingWrites(store, "auth0|abc", 2)
	h := newTestHandler(store, newFakeAuth0())

	rec := httptest.NewRecorder()
	h.patch(rec, withSubject(http.MethodPatch, "/v1/me", "auth0|abc", `{"pushEnabled":false}`))

	if rec.Code != http.StatusOK {
		t.Fatalf("patch status: got %d, want 200", rec.Code)
	}
	got := store.byID["auth0|abc"]
	if got.Tier != TierPro {
		t.Errorf("Tier: got %v, want %v (concurrent write must survive)", got.Tier, TierPro)
	}
	if got.Preferences.PushEnabled {
		t.Error("PushEnabled: got true, want false")
	}
}

func TestHandler_PatchProfile_GivesUpAfterThreeConflicts(t *testing.T) {
	t.Parallel()

	store := newFakeStore()
	existing, _ := NewProfile("auth0|abc", "", time.Now())
	store.byID["auth0|abc"] = existing
	conflictingWrites(store, "auth0|abc", 3)
	h := newTestHandler(store, newFakeAuth0())

	rec := httptest.NewRecorder()
	h.patch(rec, withSubject(http.MethodPatch, "/v1/me", "auth0|abc", `{"pushEnabled":false}`))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("patch status: got %d, want 500", rec.Code)
	}
}

func TestHandler_PutZonePreferences_RetriesAfterConflict(t *testing.T) {
	t.Parallel()

	store := newFakeStore()
	existing, _ := NewProfile("auth0|abc", "", time.Now())
	store.byID["auth0|abc"] = existing
	conflictingWrites(store, "auth0|abc", 1)
	h := newTestHandler(store, newFakeAuth0())

	req := withSubject(http.MethodPut, "/v1/me/watch-zones/z1/preferences", "auth0|abc", `{"newApplicationPush":false}`)
	req.SetPathValue("zoneId", "z1")
	rec := httptest.NewRecorder()
	h.putZonePreferences(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("put status: got %d, want 200", rec.Code)
	}
	if store.byID["auth0|abc"].Tier != TierPro {
		t.Error("concurrent tier write was overwritten")
	}
}

func TestHandler_CreateProfile_RacingFirstSaveReturnsExistingProfile(t *testing.T) {
	t.Parallel()

	store := newFakeStore()
	raced, _ := NewProfile("auth0|abc", "", time.Now())
	store.beforeSave = func(f *fakeStore) {
		if _, ok := f.byID["auth0|abc"]; !ok {
			f.byID["auth0|abc"] = raced
		}
	}
	h := newTestHandler(store, newFakeAuth0())

	rec := httptest.NewRecorder()
	h.create(rec, withSubject(http.MethodPost, "/v1/me", "auth0|abc", ""))

	if rec.Code != http.StatusOK {
		t.Fatalf("create status: got %d, want 200", rec.Code)
	}
}

func TestHandler_StoreErrorStatusFollowsRequestContext(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		cancelled bool
		err       error
		want      int
	}{
		{"cancelled with query canceled", true, &pgconn.PgError{Code: "57014"}, 499},
		{"cancelled with context canceled", true, context.Canceled, 499},
		{"live with statement timeout", false, &pgconn.PgError{Code: "57014"}, http.StatusServiceUnavailable},
		{"live with generic error", false, errors.New("db down"), http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			store := newFakeStore()
			store.getErr = fmt.Errorf("get profile: %w", tt.err)
			h := newTestHandler(store, newFakeAuth0())
			ctx, cancel := context.WithCancel(t.Context())
			if tt.cancelled {
				cancel()
			}
			defer cancel()
			req := withSubject(http.MethodGet, "/v1/me", "auth0|u1", "").WithContext(auth.WithSubject(ctx, "auth0|u1"))
			rec := httptest.NewRecorder()
			h.get(rec, req)
			if rec.Code != tt.want {
				t.Errorf("status = %d, want %d", rec.Code, tt.want)
			}
		})
	}
}
