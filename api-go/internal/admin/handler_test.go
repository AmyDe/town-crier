package admin

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/notifications"
	"github.com/AmyDe/town-crier/api-go/internal/offercodes"
	"github.com/AmyDe/town-crier/api-go/internal/platform"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptionevents"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptions"
)

var errBoom = errors.New("boom")

type fakeNotifCounts struct {
	counts map[string]notifications.NotificationCounts
	totals notifications.NotificationTotals
	gotIDs []string

	gotExcluded []string
}

func (f *fakeNotifCounts) CountsByUsers(_ context.Context, userIDs []string) (map[string]notifications.NotificationCounts, error) {
	f.gotIDs = userIDs
	return f.counts, nil
}

func (f *fakeNotifCounts) Totals(_ context.Context, excluded []string) (notifications.NotificationTotals, error) {
	f.gotExcluded = excluded
	return f.totals, nil
}

type fakeSavedCounts struct {
	counts map[string]int
	total  int
	gotIDs []string

	gotExcluded []string
}

func (f *fakeSavedCounts) CountsByUsers(_ context.Context, userIDs []string) (map[string]int, error) {
	f.gotIDs = userIDs
	return f.counts, nil
}

func (f *fakeSavedCounts) Count(_ context.Context, excluded []string) (int, error) {
	f.gotExcluded = excluded
	return f.total, nil
}

type fakeDeviceCounts struct {
	counts map[string]int
	total  int
	gotIDs []string

	gotExcluded []string
}

func (f *fakeDeviceCounts) CountsByUsers(_ context.Context, userIDs []string) (map[string]int, error) {
	f.gotIDs = userIDs
	return f.counts, nil
}

func (f *fakeDeviceCounts) Count(_ context.Context, excluded []string) (int, error) {
	f.gotExcluded = excluded
	return f.total, nil
}

type fakeRedemptions struct {
	byUser map[string][]offercodes.RedeemedOfferCode
	gotIDs []string
}

func (f *fakeRedemptions) RedeemedByUsers(_ context.Context, userIDs []string) (map[string][]offercodes.RedeemedOfferCode, error) {
	f.gotIDs = userIDs
	return f.byUser, nil
}

type fakeAdminStore struct {
	byEmail    map[string]*profiles.UserProfile
	saved      *profiles.UserProfile
	page       profiles.Page
	candidates []*profiles.UserProfile
	stats      profiles.UserStats

	excludedIDs     []string
	excludedAmong   map[string]bool
	setFlagUserID   string
	setFlagValue    bool
	setFlagCalls    int
	flagEmail       *string
	domains         []profiles.ExcludedDomain
	domainErr       error
	stripe          map[string][]entitlements.Grant
	gotCandidateIDs []string

	gotSearch   string
	gotPageSize int
	gotToken    string

	// order, when non-nil, has "save" appended on every Save call — shared with
	// a fakeTierSync's order slice so a test can assert call ordering between
	// the two collaborators (see TestGrant_Auth0SyncsOnceAfterSaveAndFailureIs500).
	order *[]string

	saveErr error

	// version and beforeSave model the store's optimistic version check.
	version    int
	saveCalls  int
	beforeSave func(f *fakeAdminStore)
}

func (f *fakeAdminStore) PaidCandidates(_ context.Context) ([]*profiles.UserProfile, error) {
	return f.candidates, nil
}

func (f *fakeAdminStore) ExcludedUserIDs(_ context.Context) ([]string, error) {
	return f.excludedIDs, nil
}

func (f *fakeAdminStore) ExcludedAmong(_ context.Context, _ []string) (map[string]bool, error) {
	return f.excludedAmong, nil
}

func (f *fakeAdminStore) SetExcludeFromStats(_ context.Context, userID string, excluded bool) (*string, error) {
	if userID == "missing" {
		return nil, profiles.ErrNotFound
	}
	f.setFlagCalls++
	f.setFlagUserID, f.setFlagValue = userID, excluded
	return f.flagEmail, nil
}

func (f *fakeAdminStore) AddExcludedDomain(_ context.Context, domain string) error {
	if f.domainErr != nil {
		return f.domainErr
	}
	f.domains = append(f.domains, profiles.ExcludedDomain{Domain: domain, CreatedAt: time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)})
	return nil
}

func (f *fakeAdminStore) RemoveExcludedDomain(_ context.Context, domain string) error {
	for i, d := range f.domains {
		if d.Domain == domain {
			f.domains = append(f.domains[:i], f.domains[i+1:]...)
			return nil
		}
	}
	return profiles.ErrNotFound
}

func (f *fakeAdminStore) ListExcludedDomains(_ context.Context) ([]profiles.ExcludedDomain, error) {
	return f.domains, nil
}

func (f *fakeAdminStore) StripeGrants(_ context.Context, userIDs []string) (map[string][]entitlements.Grant, error) {
	f.gotCandidateIDs = userIDs
	return f.stripe, nil
}

func (f *fakeAdminStore) UserStats(_ context.Context, _ time.Time) (profiles.UserStats, error) {
	return f.stats, nil
}

func (f *fakeAdminStore) GetByEmail(_ context.Context, email string) (*profiles.UserProfile, error) {
	p, ok := f.byEmail[email]
	if !ok {
		return nil, profiles.ErrNotFound
	}
	cp := *p
	cp.Version = f.version
	return &cp, nil
}

func (f *fakeAdminStore) Save(_ context.Context, p *profiles.UserProfile) error {
	f.saveCalls++
	if f.order != nil {
		*f.order = append(*f.order, "save")
	}
	if f.beforeSave != nil {
		f.beforeSave(f)
	}
	if f.saveErr != nil {
		return f.saveErr
	}
	if p.Version != f.version {
		return platform.ErrCASPreconditionFailed
	}
	f.version++
	p.Version = f.version
	f.saved = p
	return nil
}

func (f *fakeAdminStore) List(_ context.Context, emailSearch string, pageSize int, continuationToken string) (profiles.Page, error) {
	f.gotSearch = emailSearch
	f.gotPageSize = pageSize
	f.gotToken = continuationToken
	return f.page, nil
}

type fakeTierSync struct {
	gotTier string
	calls   int
	err     error

	// order, when non-nil, has "auth0" appended on every UpdateSubscriptionTier
	// call — shared with a fakeAdminStore's order slice, see fakeAdminStore.order.
	order *[]string
}

func (f *fakeTierSync) UpdateSubscriptionTier(_ context.Context, _, tier string) error {
	f.calls++
	f.gotTier = tier
	if f.order != nil {
		*f.order = append(*f.order, "auth0")
	}
	if f.err != nil {
		return f.err
	}
	return nil
}

type fakeOfferStore struct {
	saved []offercodes.OfferCode

	listed        []offercodes.ListedOfferCode
	listErr       error
	gotLabel      *string
	gotLimit      int
	listCallCount int
}

func (f *fakeOfferStore) Save(_ context.Context, c offercodes.OfferCode) error {
	f.saved = append(f.saved, c)
	return nil
}

func (f *fakeOfferStore) List(_ context.Context, labelFilter *string, limit int) ([]offercodes.ListedOfferCode, error) {
	f.listCallCount++
	f.gotLabel = labelFilter
	f.gotLimit = limit
	if f.listErr != nil {
		return nil, f.listErr
	}
	return f.listed, nil
}

type fakeGenerator struct {
	codes []string
	i     int
}

func (f *fakeGenerator) Generate() (string, error) {
	c := f.codes[f.i]
	f.i++
	return c, nil
}

func newTestHandler(store profileAdminStore, notifCounts notificationCounts, auth0 tierSync, codes offerCodeStore, gen codeGenerator, now time.Time) *handler {
	return &handler{
		profiles:    store,
		notifCounts: notifCounts,
		auth0:       auth0,
		codes:       codes,
		generator:   gen,
		now:         func() time.Time { return now },
		logger:      slog.New(slog.DiscardHandler),
	}
}

func activeCode(code string, redeemedAt time.Time) offercodes.RedeemedOfferCode {
	at := redeemedAt
	return offercodes.RedeemedOfferCode{
		Code: code, Tier: profiles.TierPro, DurationDays: 30, RedeemedAt: &at,
	}
}

func expiredCode(code string, redeemedAt time.Time) offercodes.RedeemedOfferCode {
	at := redeemedAt
	return offercodes.RedeemedOfferCode{
		Code: code, Tier: profiles.TierPro, DurationDays: 30, RedeemedAt: &at,
	}
}

func serve(t *testing.T, hf http.HandlerFunc, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	var rdr *strings.Reader
	if body != "" {
		rdr = strings.NewReader(body)
	} else {
		rdr = strings.NewReader("")
	}
	req := httptest.NewRequestWithContext(context.Background(), method, target, rdr)
	rec := httptest.NewRecorder()
	hf(rec, req)
	return rec
}

func freeProfile(t *testing.T) *profiles.UserProfile {
	t.Helper()
	p, err := profiles.NewProfile("auth0|u1", "u@example.com", time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("NewProfile: %v", err)
	}
	return p
}

func TestGrant_ActivatesPaidTier(t *testing.T) {
	t.Parallel()

	store := &fakeAdminStore{byEmail: map[string]*profiles.UserProfile{"u@example.com": freeProfile(t)}}
	auth0 := &fakeTierSync{}
	h := newTestHandler(store, &fakeNotifCounts{}, auth0, &fakeOfferStore{}, &fakeGenerator{}, time.Now())

	rec := serve(t, h.grantSubscription, http.MethodPut, "/v1/admin/subscriptions", `{"email":"u@example.com","tier":"Pro"}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
	if got := rec.Body.String(); got != `{"userId":"auth0|u1","email":"u@example.com","tier":"Pro"}` {
		t.Errorf("body = %s", got)
	}
	if store.saved == nil || store.saved.Tier != profiles.TierPro || store.saved.SubscriptionExpiry == nil {
		t.Errorf("profile not activated: %+v", store.saved)
	}
	if !store.saved.SubscriptionExpiry.Equal(profiles.AdminGrantExpiry) {
		t.Errorf("expiry = %v, want far future", store.saved.SubscriptionExpiry)
	}
	if auth0.calls != 1 || auth0.gotTier != "Pro" {
		t.Errorf("auth0 sync = %+v", auth0)
	}
}

func TestGrant_FreeExpiresSubscription(t *testing.T) {
	t.Parallel()

	paid := freeProfile(t)
	paid.ActivateSubscription(profiles.TierPro, time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC))
	store := &fakeAdminStore{byEmail: map[string]*profiles.UserProfile{"u@example.com": paid}}
	h := newTestHandler(store, &fakeNotifCounts{}, &fakeTierSync{}, &fakeOfferStore{}, &fakeGenerator{}, time.Now())

	rec := serve(t, h.grantSubscription, http.MethodPut, "/v1/admin/subscriptions", `{"email":"u@example.com","tier":"Free"}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := rec.Body.String(); got != `{"userId":"auth0|u1","email":"u@example.com","tier":"Free"}` {
		t.Errorf("body = %s", got)
	}
	if store.saved.Tier != profiles.TierFree || store.saved.SubscriptionExpiry != nil {
		t.Errorf("subscription not expired: %+v", store.saved)
	}
}

func TestGrant_Auth0SyncsOnceAfterSaveAndFailureIs500(t *testing.T) {
	t.Parallel()

	var order []string
	store := &fakeAdminStore{byEmail: map[string]*profiles.UserProfile{"u@example.com": freeProfile(t)}, order: &order}
	auth0 := &fakeTierSync{err: errBoom, order: &order}
	h := newTestHandler(store, &fakeNotifCounts{}, auth0, &fakeOfferStore{}, &fakeGenerator{}, time.Now())

	rec := serve(t, h.grantSubscription, http.MethodPut, "/v1/admin/subscriptions", `{"email":"u@example.com","tier":"Pro"}`)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if store.saved == nil || store.saved.Tier != profiles.TierPro {
		t.Errorf("profile not saved before the auth0 sync: %+v", store.saved)
	}
	if len(order) != 2 || order[0] != "save" || order[1] != "auth0" {
		t.Errorf("call order = %v, want [save auth0]", order)
	}
}

func TestGrant_Auth0NotSyncedWhenEverySaveConflicts(t *testing.T) {
	t.Parallel()

	var order []string
	store := &fakeAdminStore{
		byEmail: map[string]*profiles.UserProfile{"u@example.com": freeProfile(t)},
		order:   &order,
		saveErr: platform.ErrCASPreconditionFailed,
	}
	auth0 := &fakeTierSync{order: &order}
	h := newTestHandler(store, &fakeNotifCounts{}, auth0, &fakeOfferStore{}, &fakeGenerator{}, time.Now())

	rec := serve(t, h.grantSubscription, http.MethodPut, "/v1/admin/subscriptions", `{"email":"u@example.com","tier":"Pro"}`)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if auth0.calls != 0 {
		t.Errorf("auth0 calls = %d, want 0 when no save committed", auth0.calls)
	}
}

func TestGrant_EmailNotFound(t *testing.T) {
	t.Parallel()

	store := &fakeAdminStore{byEmail: map[string]*profiles.UserProfile{}}
	h := newTestHandler(store, &fakeNotifCounts{}, &fakeTierSync{}, &fakeOfferStore{}, &fakeGenerator{}, time.Now())

	rec := serve(t, h.grantSubscription, http.MethodPut, "/v1/admin/subscriptions", `{"email":"missing@example.com","tier":"Pro"}`)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	if rec.Body.Len() != 0 {
		t.Errorf("404 body = %q, want empty (backfilled downstream)", rec.Body.String())
	}
}

func TestGrant_InvalidTier(t *testing.T) {
	t.Parallel()

	store := &fakeAdminStore{byEmail: map[string]*profiles.UserProfile{"u@example.com": freeProfile(t)}}
	h := newTestHandler(store, &fakeNotifCounts{}, &fakeTierSync{}, &fakeOfferStore{}, &fakeGenerator{}, time.Now())

	rec := serve(t, h.grantSubscription, http.MethodPut, "/v1/admin/subscriptions", `{"email":"u@example.com","tier":"Bronze"}`)

	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rec.Code)
	}
}

func TestListUsers_ReturnsPage(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 6, 30, 12, 0, 0, 0, time.UTC)
	// p1: watch-zone count, 2 unread of 57 notifications, 3 saved, 1 device, and
	// two redeemed offer codes — one expired, one still active.
	created1 := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	p1, _ := profiles.NewProfile("auth0|u1", "u@example.com", created1)
	wz := 2
	p1.WatchZoneCount = &wz
	// p2: legacy nil watch-zone count, no notifications, no saved/devices, and no
	// offer code (absent from every enrichment map).
	created2 := time.Date(2026, 2, 2, 10, 0, 0, 0, time.UTC)
	p2, _ := profiles.NewProfile("auth0|u2", "b@example.com", created2)
	p2.Tier = profiles.TierPro

	store := &fakeAdminStore{page: profiles.Page{Profiles: []*profiles.UserProfile{p1, p2}, ContinuationToken: "next"}, excludedAmong: map[string]bool{"auth0|u1": true}}
	counts := &fakeNotifCounts{counts: map[string]notifications.NotificationCounts{
		"auth0|u1": {Total: 57, Unread: 2},
	}}
	saved := &fakeSavedCounts{counts: map[string]int{"auth0|u1": 3}}
	devices := &fakeDeviceCounts{counts: map[string]int{"auth0|u1": 1}}
	redemptions := &fakeRedemptions{byUser: map[string][]offercodes.RedeemedOfferCode{
		"auth0|u1": {
			expiredCode("OLDEXPIRED", now.Add(-40*24*time.Hour)),
			activeCode("NOWACTIVE", now.Add(-1*24*time.Hour)),
		},
	}}
	h := newTestHandler(store, counts, &fakeTierSync{}, &fakeOfferStore{}, &fakeGenerator{}, now)
	h.savedCounts = saved
	h.deviceCounts = devices
	h.redemptions = redemptions

	rec := serve(t, h.listUsers, http.MethodGet, "/v1/admin/users?search=example&pageSize=50", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
	want := `{"items":[` +
		`{"userId":"auth0|u1","email":"u@example.com","tier":"Free","watchZoneCount":2,"createdAt":"2026-01-01T09:00:00Z","lastActiveAt":"2026-01-01T09:00:00Z","notificationTotal":57,"notificationUnread":2,"savedCount":3,"deviceCount":1,"offerCode":"NOWACTIVE","excludedFromStats":true},` +
		`{"userId":"auth0|u2","email":"b@example.com","tier":"Pro","watchZoneCount":null,"createdAt":"2026-02-02T10:00:00Z","lastActiveAt":"2026-02-02T10:00:00Z","notificationTotal":0,"notificationUnread":0,"savedCount":0,"deviceCount":0,"offerCode":null,"excludedFromStats":false}` +
		`],"continuationToken":"next"}`
	if got := rec.Body.String(); got != want {
		t.Errorf("body =\n  %s\nwant\n  %s", got, want)
	}
	if store.gotSearch != "example" || store.gotPageSize != 50 {
		t.Errorf("forwarded search=%q pageSize=%d", store.gotSearch, store.gotPageSize)
	}
	// Each enrichment batches the whole page's user ids into a single lookup.
	for name, got := range map[string][]string{
		"notifs":      counts.gotIDs,
		"saved":       saved.gotIDs,
		"devices":     devices.gotIDs,
		"redemptions": redemptions.gotIDs,
	} {
		if len(got) != 2 || got[0] != "auth0|u1" || got[1] != "auth0|u2" {
			t.Errorf("%s lookup ids = %v, want [auth0|u1 auth0|u2]", name, got)
		}
	}
}

// TestListUsers_NilEnrichmentStores skips every enrichment when its store is
// unwired (store-less local boot): the row still renders with zero counts and a
// null offer code, never a panic or 500.
func TestListUsers_NilEnrichmentStores(t *testing.T) {
	t.Parallel()

	created := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	p, _ := profiles.NewProfile("auth0|u1", "u@example.com", created)
	store := &fakeAdminStore{page: profiles.Page{Profiles: []*profiles.UserProfile{p}}}
	// notifCounts nil too — every enrichment store is unwired.
	h := newTestHandler(store, nil, &fakeTierSync{}, &fakeOfferStore{}, &fakeGenerator{}, time.Now())

	rec := serve(t, h.listUsers, http.MethodGet, "/v1/admin/users", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
	want := `{"items":[` +
		`{"userId":"auth0|u1","email":"u@example.com","tier":"Free","watchZoneCount":null,"createdAt":"2026-01-01T09:00:00Z","lastActiveAt":"2026-01-01T09:00:00Z","notificationTotal":0,"notificationUnread":0,"savedCount":0,"deviceCount":0,"offerCode":null,"excludedFromStats":false}` +
		`],"continuationToken":null}`
	if got := rec.Body.String(); got != want {
		t.Errorf("body =\n  %s\nwant\n  %s", got, want)
	}
}

func TestListUsers_DefaultsAndNullToken(t *testing.T) {
	t.Parallel()

	store := &fakeAdminStore{page: profiles.Page{Profiles: nil, ContinuationToken: ""}}
	counts := &fakeNotifCounts{}
	h := newTestHandler(store, counts, &fakeTierSync{}, &fakeOfferStore{}, &fakeGenerator{}, time.Now())

	rec := serve(t, h.listUsers, http.MethodGet, "/v1/admin/users", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if got := rec.Body.String(); got != `{"items":[],"continuationToken":null}` {
		t.Errorf("body = %s", got)
	}
	if store.gotPageSize != 20 {
		t.Errorf("default pageSize = %d, want 20", store.gotPageSize)
	}
	// An empty page must not trigger a counts lookup at all.
	if counts.gotIDs != nil {
		t.Errorf("empty page issued a counts lookup for %v", counts.gotIDs)
	}
}

func TestListUsers_InvalidPageSize(t *testing.T) {
	t.Parallel()

	h := newTestHandler(&fakeAdminStore{}, &fakeNotifCounts{}, &fakeTierSync{}, &fakeOfferStore{}, &fakeGenerator{}, time.Now())
	rec := serve(t, h.listUsers, http.MethodGet, "/v1/admin/users?pageSize=abc", "")
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rec.Code)
	}
}

func TestGenerate_HappyPath(t *testing.T) {
	t.Parallel()

	offerStore := &fakeOfferStore{}
	gen := &fakeGenerator{codes: []string{"ABCDEFGHJKMN", "NPQRSTVWXYZ0"}}
	now := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	h := newTestHandler(&fakeAdminStore{}, &fakeNotifCounts{}, &fakeTierSync{}, offerStore, gen, now)

	rec := serve(t, h.generateOfferCodes, http.MethodPost, "/v1/admin/offer-codes",
		`{"count":2,"tier":"Pro","durationDays":30,"label":"creator-campaign","maxRedemptions":5}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/plain" {
		t.Errorf("content-type = %q", ct)
	}
	if got := rec.Body.String(); got != "ABCD-EFGH-JKMN\nNPQR-STVW-XYZ0\n" {
		t.Errorf("body = %q", got)
	}
	// The stored codes are canonical (un-hyphenated), carry the label and
	// redemption cap from the request, for the granted tier.
	if len(offerStore.saved) != 2 || offerStore.saved[0].Code != "ABCDEFGHJKMN" || offerStore.saved[0].Tier != profiles.TierPro {
		t.Errorf("saved = %+v", offerStore.saved)
	}
	if offerStore.saved[0].Label != "creator-campaign" || offerStore.saved[0].MaxRedemptions != 5 {
		t.Errorf("saved label/maxRedemptions = %+v", offerStore.saved[0])
	}
}

// TestGenerate_DefaultsMaxRedemptionsToOne confirms that omitting
// maxRedemptions mints a single-use code (maxRedemptions=1).
func TestGenerate_DefaultsMaxRedemptionsToOne(t *testing.T) {
	t.Parallel()

	offerStore := &fakeOfferStore{}
	gen := &fakeGenerator{codes: []string{"ABCDEFGHJKMN"}}
	h := newTestHandler(&fakeAdminStore{}, &fakeNotifCounts{}, &fakeTierSync{}, offerStore, gen, time.Now())

	rec := serve(t, h.generateOfferCodes, http.MethodPost, "/v1/admin/offer-codes",
		`{"count":1,"tier":"Pro","durationDays":30,"label":"single-use"}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
	if len(offerStore.saved) != 1 || offerStore.saved[0].MaxRedemptions != 1 {
		t.Errorf("saved = %+v, want MaxRedemptions=1", offerStore.saved)
	}
}

func TestGenerate_ValidationErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		body string
		want string
	}{
		{"count too low", `{"count":0,"tier":"Pro","durationDays":30,"label":"l"}`, `{"error":"Count must be between 1 and 1000. (Parameter 'command')\nActual value was 0.","message":null}`},
		{"count too high", `{"count":2000,"tier":"Pro","durationDays":30,"label":"l"}`, `{"error":"Count must be between 1 and 1000. (Parameter 'command')\nActual value was 2000.","message":null}`},
		{"free tier", `{"count":1,"tier":"Free","durationDays":30,"label":"l"}`, `{"error":"Offer codes cannot grant the Free tier. (Parameter 'command')","message":null}`},
		{"duration too high", `{"count":1,"tier":"Pro","durationDays":400,"label":"l"}`, `{"error":"DurationDays must be between 1 and 365. (Parameter 'command')\nActual value was 400.","message":null}`},
		{"label missing", `{"count":1,"tier":"Pro","durationDays":30}`, `{"error":"Label is required. (Parameter 'command')","message":null}`},
		{"label blank", `{"count":1,"tier":"Pro","durationDays":30,"label":"   "}`, `{"error":"Label is required. (Parameter 'command')","message":null}`},
		{"maxRedemptions zero", `{"count":1,"tier":"Pro","durationDays":30,"label":"l","maxRedemptions":0}`, `{"error":"MaxRedemptions must be between 1 and 10000. (Parameter 'command')\nActual value was 0.","message":null}`},
		{"maxRedemptions too high", `{"count":1,"tier":"Pro","durationDays":30,"label":"l","maxRedemptions":10001}`, `{"error":"MaxRedemptions must be between 1 and 10000. (Parameter 'command')\nActual value was 10001.","message":null}`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			h := newTestHandler(&fakeAdminStore{}, &fakeNotifCounts{}, &fakeTierSync{}, &fakeOfferStore{}, &fakeGenerator{}, time.Now())
			rec := serve(t, h.generateOfferCodes, http.MethodPost, "/v1/admin/offer-codes", tc.body)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", rec.Code)
			}
			if got := rec.Body.String(); got != tc.want {
				t.Errorf("body = %q\nwant %q", got, tc.want)
			}
		})
	}
}

func paidCandidate(userID string, tier profiles.SubscriptionTier, expiry *time.Time, grace *time.Time, otid *string) *profiles.UserProfile {
	return &profiles.UserProfile{
		UserID:                userID,
		Tier:                  tier,
		SubscriptionExpiry:    expiry,
		GracePeriodExpiry:     grace,
		OriginalTransactionID: otid,
	}
}

func lifetimeCandidate(userID string, subExpiry *time.Time, subTxn *string) *profiles.UserProfile {
	lifeTxn := "life-" + userID
	purchased := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	return &profiles.UserProfile{
		UserID:                        userID,
		Tier:                          profiles.TierPro,
		SubscriptionExpiry:            subExpiry,
		OriginalTransactionID:         subTxn,
		LifetimeTier:                  profiles.TierPro,
		LifetimeOriginalTransactionID: &lifeTxn,
		LifetimePurchasedAt:           &purchased,
	}
}

func annualCandidate(userID string, expiry *time.Time, otid *string) *profiles.UserProfile {
	product := subscriptions.ProductProAnnual
	p := paidCandidate(userID, profiles.TierPro, expiry, nil, otid)
	p.SubscriptionProductID = &product
	return p
}

func trialCandidate(userID string, expiry *time.Time, otid *string) *profiles.UserProfile {
	p := paidCandidate(userID, profiles.TierPersonal, expiry, nil, otid)
	p.SubscriptionInTrial = true
	return p
}

func TestClassifyPaying_TrialExcludedFromAppStore(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 9, 19, 12, 0, 0, 0, time.UTC)
	future := now.Add(7 * 24 * time.Hour)
	txn := "trial-orig"

	got := classifyPaying([]*profiles.UserProfile{trialCandidate("auth0|trial", &future, &txn)}, nil, now)

	want := statsPaying{EffectivePaid: 1, InTrial: 1}
	if got != want {
		t.Errorf("classifyPaying = %+v, want %+v", got, want)
	}
}

func TestClassifyPaying_LifetimeWinsOverTrial(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 9, 19, 12, 0, 0, 0, time.UTC)
	future := now.Add(7 * 24 * time.Hour)
	subTxn := "sub-orig"
	p := lifetimeCandidate("auth0|life-trial", &future, &subTxn)
	p.SubscriptionInTrial = true

	got := classifyPaying([]*profiles.UserProfile{p}, nil, now)

	want := statsPaying{EffectivePaid: 1, Lifetime: 1}
	if got != want {
		t.Errorf("classifyPaying = %+v, want %+v", got, want)
	}
}

func TestClassifyPaying_LifetimeWinsOverSubscriptionBuckets(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 9, 19, 12, 0, 0, 0, time.UTC)
	past := now.Add(-24 * time.Hour)
	subTxn := "sub-orig"

	got := classifyPaying([]*profiles.UserProfile{
		lifetimeCandidate("auth0|only", nil, nil),
		lifetimeCandidate("auth0|lapsed-sub", &past, &subTxn),
	}, nil, now)

	want := statsPaying{EffectivePaid: 2, Lifetime: 2}
	if got != want {
		t.Errorf("classifyPaying = %+v, want %+v", got, want)
	}
}

func TestClassifyPaying_AnnualCountsInsideAppStoreAndByTier(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 9, 19, 12, 0, 0, 0, time.UTC)
	future := now.Add(30 * 24 * time.Hour)
	monthlyProduct := subscriptions.ProductProMonthly
	monthlyTxn, annualTxn := "orig-m", "orig-a"
	monthly := paidCandidate("auth0|monthly", profiles.TierPro, &future, nil, &monthlyTxn)
	monthly.SubscriptionProductID = &monthlyProduct

	got := classifyPaying([]*profiles.UserProfile{monthly, annualCandidate("auth0|annual", &future, &annualTxn)}, nil, now)

	want := statsPaying{
		EffectivePaid:     2,
		AppStore:          2,
		AppStoreByTier:    statsAppStoreByTier{Pro: 2},
		AppStoreProAnnual: 1,
		Plans: statsPlans{
			ProMonthly: statsPlan{Count: 1, RenewalUnknown: 1},
			ProAnnual:  statsPlan{Count: 1, RenewalUnknown: 1},
		},
		RenewalUnknown: 2,
	}
	if got != want {
		t.Errorf("classifyPaying = %+v, want %+v", got, want)
	}
}

// TestStats_ReturnsPinnedContract exercises the full aggregate: the paying
// buckets classified via EffectiveTier (an App Store Pro, an App Store
// Personal, a comped, a lapsed and an in-grace candidate), the user/tier/
// signup/activity blocks, and the reach totals — asserting the exact pinned
// JSON contract the CLI mirror depends on, including the appStoreByTier split
// (whose Personal+Pro sum must equal appStore).
func TestStats_ReturnsPinnedContract(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 6, 30, 12, 0, 0, 0, time.UTC)
	future := now.Add(30 * 24 * time.Hour)
	past := now.Add(-1 * time.Hour)
	txn := "1000000000000001"
	txn2 := "1000000000000002"
	txn3 := "1000000000000003"
	txn4 := "1000000000000004"

	recent := time.Date(2026, 6, 30, 9, 0, 0, 0, time.UTC)
	recentEmail := "new@example.com"
	store := &fakeAdminStore{
		stats: profiles.UserStats{
			Total:           100,
			ByTier:          map[string]int{"Free": 70, "Personal": 20, "Pro": 10},
			Signups24h:      5,
			Signups7d:       12,
			Signups30d:      30,
			MostRecent:      &profiles.RecentSignup{UserID: "auth0|new", Email: &recentEmail, CreatedAt: recent},
			Active24h:       8,
			Active7d:        20,
			ZeroWatchZones:  15,
			NoEmail:         3,
			TotalWatchZones: 250,
		},
		candidates: []*profiles.UserProfile{
			paidCandidate("auth0|appstore", profiles.TierPro, &future, nil, &txn),                // effective-paid + appStore + Pro
			paidCandidate("auth0|appstore-personal", profiles.TierPersonal, &future, nil, &txn2), // effective-paid + appStore + Personal
			paidCandidate("auth0|comped", profiles.TierPersonal, &future, nil, nil),              // effective-paid + comped
			paidCandidate("auth0|lapsed", profiles.TierPro, &past, nil, nil),                     // lapsed (expired, no grace)
			paidCandidate("auth0|grace", profiles.TierPro, &past, &future, nil),                  // effective-paid via live grace + comped + inGrace
			lifetimeCandidate("auth0|lifetime", nil, nil),                                        // effective-paid + lifetime
			annualCandidate("auth0|annual", &future, &txn3),                                      // effective-paid + appStore + Pro + annual
			trialCandidate("auth0|trial", &future, &txn4),                                        // effective-paid + inTrial only
		},
	}
	counts := &fakeNotifCounts{totals: notifications.NotificationTotals{Sent: 9000, Unread: 1200}}
	h := newTestHandler(store, counts, &fakeTierSync{}, &fakeOfferStore{}, &fakeGenerator{}, now)
	h.savedCounts = &fakeSavedCounts{total: 500}
	h.deviceCounts = &fakeDeviceCounts{total: 300}
	h.redemptions = &fakeRedemptions{}

	rec := serve(t, h.stats, http.MethodGet, "/v1/admin/stats", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
	want := `{` +
		`"users":{"total":100,"byTier":{"Free":70,"Personal":20,"Pro":10}},` +
		`"paying":{"effectivePaid":7,"appStore":3,"comped":2,"lapsed":1,"inGrace":1,"appStoreByTier":{"Personal":1,"Pro":2},"lifetime":1,"appStoreProAnnual":1,"inTrial":1,"stripe":0,"plans":{"personalMonthly":{"count":1,"renewalOff":0,"renewalUnknown":1},"proMonthly":{"count":1,"renewalOff":0,"renewalUnknown":1},"proAnnual":{"count":1,"renewalOff":0,"renewalUnknown":1}},"renewalUnknown":3},` +
		`"signups":{"last24h":5,"last7d":12,"last30d":30,"mostRecent":{"userId":"auth0|new","email":"new@example.com","createdAt":"2026-06-30T09:00:00Z"}},` +
		`"activity":{"active24h":8,"active7d":20,"zeroWatchZones":15,"noEmail":3},` +
		`"reach":{"watchZones":250,"savedApplications":500,"deviceRegistrations":300,"notificationsSent":9000,"notificationsUnread":1200},` +
		`"excluded":{"total":0,"byDomain":0,"byFlag":0}` +
		`}`
	if got := rec.Body.String(); got != want {
		t.Errorf("body =\n  %s\nwant\n  %s", got, want)
	}
}

// TestStats_NoUsers_NullMostRecentAndNilStores renders the empty base with a
// null mostRecent and skips the reach stores when unwired (nil), never panicking.
func TestStats_NoUsers_NullMostRecentAndNilStores(t *testing.T) {
	t.Parallel()

	store := &fakeAdminStore{stats: profiles.UserStats{}} // Total 0, MostRecent nil, ByTier nil
	// notifCounts nil and saved/device readers left unset (nil): the reach block
	// must fall back to zeros without a nil dereference.
	h := newTestHandler(store, nil, &fakeTierSync{}, &fakeOfferStore{}, &fakeGenerator{}, time.Now())

	rec := serve(t, h.stats, http.MethodGet, "/v1/admin/stats", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
	want := `{` +
		`"users":{"total":0,"byTier":{"Free":0,"Personal":0,"Pro":0}},` +
		`"paying":{"effectivePaid":0,"appStore":0,"comped":0,"lapsed":0,"inGrace":0,"appStoreByTier":{"Personal":0,"Pro":0},"lifetime":0,"appStoreProAnnual":0,"inTrial":0,"stripe":0,"plans":{"personalMonthly":{"count":0,"renewalOff":0,"renewalUnknown":0},"proMonthly":{"count":0,"renewalOff":0,"renewalUnknown":0},"proAnnual":{"count":0,"renewalOff":0,"renewalUnknown":0}},"renewalUnknown":0},` +
		`"signups":{"last24h":0,"last7d":0,"last30d":0,"mostRecent":null},` +
		`"activity":{"active24h":0,"active7d":0,"zeroWatchZones":0,"noEmail":0},` +
		`"reach":{"watchZones":0,"savedApplications":0,"deviceRegistrations":0,"notificationsSent":0,"notificationsUnread":0},` +
		`"excluded":{"total":0,"byDomain":0,"byFlag":0}` +
		`}`
	if got := rec.Body.String(); got != want {
		t.Errorf("body =\n  %s\nwant\n  %s", got, want)
	}
}

func TestListOfferCodes_ReturnsPinnedShape(t *testing.T) {
	t.Parallel()

	created := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
	lastRedeemed := time.Date(2026, 6, 15, 10, 0, 0, 0, time.UTC)
	offerStore := &fakeOfferStore{listed: []offercodes.ListedOfferCode{
		{
			OfferCode: offercodes.OfferCode{
				Code: "ABCDEFGHJKMN", Tier: profiles.TierPro, DurationDays: 30,
				CreatedAt: created, Label: "creator-campaign", MaxRedemptions: 3, RedemptionCount: 2,
			},
			LastRedeemedAt: &lastRedeemed,
		},
		{
			OfferCode: offercodes.OfferCode{
				Code: "NPQRSTVWXYZ0", Tier: profiles.TierPersonal, DurationDays: 7,
				CreatedAt: created, Label: "unused", MaxRedemptions: 1, RedemptionCount: 0,
			},
			LastRedeemedAt: nil,
		},
	}}
	h := newTestHandler(&fakeAdminStore{}, &fakeNotifCounts{}, &fakeTierSync{}, offerStore, &fakeGenerator{}, time.Now())

	rec := serve(t, h.listOfferCodes, http.MethodGet, "/v1/admin/offer-codes", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
	want := `[` +
		`{"code":"ABCD-EFGH-JKMN","label":"creator-campaign","tier":"Pro","durationDays":30,"maxRedemptions":3,"redemptionCount":2,"createdAt":"2026-06-01T09:00:00Z","lastRedeemedAt":"2026-06-15T10:00:00Z"},` +
		`{"code":"NPQR-STVW-XYZ0","label":"unused","tier":"Personal","durationDays":7,"maxRedemptions":1,"redemptionCount":0,"createdAt":"2026-06-01T09:00:00Z","lastRedeemedAt":null}` +
		`]`
	if got := rec.Body.String(); got != want {
		t.Errorf("body =\n  %s\nwant\n  %s", got, want)
	}
	// Default limit applies when the query omits ?limit.
	if offerStore.gotLimit != defaultListLimit {
		t.Errorf("limit = %d, want default %d", offerStore.gotLimit, defaultListLimit)
	}
	if offerStore.gotLabel != nil {
		t.Errorf("label filter = %v, want nil (no ?label given)", offerStore.gotLabel)
	}
}

func TestListOfferCodes_FiltersByLabelAndLimit(t *testing.T) {
	t.Parallel()

	offerStore := &fakeOfferStore{listed: []offercodes.ListedOfferCode{}}
	h := newTestHandler(&fakeAdminStore{}, &fakeNotifCounts{}, &fakeTierSync{}, offerStore, &fakeGenerator{}, time.Now())

	rec := serve(t, h.listOfferCodes, http.MethodGet, "/v1/admin/offer-codes?label=creator&limit=10", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
	if got := rec.Body.String(); got != "[]" {
		t.Errorf("body = %q, want []", got)
	}
	if offerStore.gotLabel == nil || *offerStore.gotLabel != "creator" {
		t.Errorf("label filter = %v, want \"creator\"", offerStore.gotLabel)
	}
	if offerStore.gotLimit != 10 {
		t.Errorf("limit = %d, want 10", offerStore.gotLimit)
	}
}

func TestListOfferCodes_InvalidLimit(t *testing.T) {
	t.Parallel()

	h := newTestHandler(&fakeAdminStore{}, &fakeNotifCounts{}, &fakeTierSync{}, &fakeOfferStore{}, &fakeGenerator{}, time.Now())
	rec := serve(t, h.listOfferCodes, http.MethodGet, "/v1/admin/offer-codes?limit=abc", "")
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rec.Code)
	}
}

func TestListOfferCodes_StoreError(t *testing.T) {
	t.Parallel()

	offerStore := &fakeOfferStore{listErr: errBoom}
	h := newTestHandler(&fakeAdminStore{}, &fakeNotifCounts{}, &fakeTierSync{}, offerStore, &fakeGenerator{}, time.Now())
	rec := serve(t, h.listOfferCodes, http.MethodGet, "/v1/admin/offer-codes", "")
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rec.Code)
	}
}

type spyNotifier struct {
	calls []spyCall
}

type spyCall struct {
	before, after subscriptionevents.Snapshot
	source        subscriptionevents.Source
}

func (s *spyNotifier) Changed(_ context.Context, before, after subscriptionevents.Snapshot, source subscriptionevents.Source) {
	s.calls = append(s.calls, spyCall{before, after, source})
}

func TestGrant_NotifiesOnceAfterSave(t *testing.T) {
	t.Parallel()

	store := &fakeAdminStore{byEmail: map[string]*profiles.UserProfile{"u@example.com": freeProfile(t)}}
	spy := &spyNotifier{}
	h := newTestHandler(store, &fakeNotifCounts{}, &fakeTierSync{}, &fakeOfferStore{}, &fakeGenerator{}, time.Now())
	h.notifier = spy

	rec := serve(t, h.grantSubscription, http.MethodPut, "/v1/admin/subscriptions", `{"email":"u@example.com","tier":"Pro"}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if len(spy.calls) != 1 {
		t.Fatalf("calls = %d, want 1", len(spy.calls))
	}
	c := spy.calls[0]
	wantBefore := subscriptionevents.Snapshot{Tier: profiles.TierFree, Plan: subscriptionevents.PlanNone}
	wantAfter := subscriptionevents.Snapshot{Tier: profiles.TierPro, Plan: subscriptionevents.PlanComped}
	if c.source != subscriptionevents.SourceAdmin || c.before != wantBefore || c.after != wantAfter {
		t.Errorf("call = %+v", c)
	}
}

func TestGrant_DoesNotNotifyWhenSaveFails(t *testing.T) {
	t.Parallel()

	store := &fakeAdminStore{byEmail: map[string]*profiles.UserProfile{"u@example.com": freeProfile(t)}, saveErr: errBoom}
	spy := &spyNotifier{}
	h := newTestHandler(store, &fakeNotifCounts{}, &fakeTierSync{}, &fakeOfferStore{}, &fakeGenerator{}, time.Now())
	h.notifier = spy

	rec := serve(t, h.grantSubscription, http.MethodPut, "/v1/admin/subscriptions", `{"email":"u@example.com","tier":"Pro"}`)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d", rec.Code)
	}
	if len(spy.calls) != 0 {
		t.Errorf("calls = %d, want 0", len(spy.calls))
	}
}

func TestGrant_RetriesAfterVersionConflict(t *testing.T) {
	t.Parallel()

	store := &fakeAdminStore{byEmail: map[string]*profiles.UserProfile{"u@example.com": freeProfile(t)}}
	conflicts := 2
	store.beforeSave = func(f *fakeAdminStore) {
		if conflicts > 0 {
			conflicts--
			f.version++
		}
	}
	h := newTestHandler(store, &fakeNotifCounts{}, &fakeTierSync{}, &fakeOfferStore{}, &fakeGenerator{}, time.Now())

	rec := serve(t, h.grantSubscription, http.MethodPut, "/v1/admin/subscriptions", `{"email":"u@example.com","tier":"Pro"}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
	if store.saved == nil || store.saved.Tier != profiles.TierPro {
		t.Errorf("profile not activated: %+v", store.saved)
	}
}

func TestGrant_FailsAfterThreeVersionConflicts(t *testing.T) {
	t.Parallel()

	store := &fakeAdminStore{byEmail: map[string]*profiles.UserProfile{"u@example.com": freeProfile(t)}}
	store.beforeSave = func(f *fakeAdminStore) { f.version++ }
	h := newTestHandler(store, &fakeNotifCounts{}, &fakeTierSync{}, &fakeOfferStore{}, &fakeGenerator{}, time.Now())

	rec := serve(t, h.grantSubscription, http.MethodPut, "/v1/admin/subscriptions", `{"email":"u@example.com","tier":"Pro"}`)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if store.saveCalls != 3 {
		t.Errorf("save calls = %d, want 3", store.saveCalls)
	}
}
