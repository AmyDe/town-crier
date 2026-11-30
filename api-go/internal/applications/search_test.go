package applications

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// errBoom is a fixed sentinel error for store-failure test cases.
var errBoom = errors.New("boom")

// fakeSearchStore is a hand-written searchStore fake: it records the exact
// arguments the handler passed through (query, authorityCode, lat, lon, limit)
// and returns a fixed result set, refine flag and error.
type fakeSearchStore struct {
	apps   []PlanningApplication
	refine bool
	err    error

	lastQuery         string
	lastAuthorityCode string
	lastLat           float64
	lastLon           float64
	lastLimit         int
	lastCtx           context.Context
	calls             int
}

func (f *fakeSearchStore) Search(ctx context.Context, query, authorityCode string, lat, lon float64, limit int) ([]PlanningApplication, bool, error) {
	f.calls++
	f.lastQuery = query
	f.lastAuthorityCode = authorityCode
	f.lastLat = lat
	f.lastLon = lon
	f.lastLimit = limit
	f.lastCtx = ctx
	return f.apps, f.refine, f.err
}

func serveSearch(t *testing.T, store searchStore, resolver authoritySlugResolver, path string) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	SearchRoutes(mux, store, resolver, slog.New(slog.DiscardHandler))
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, path, nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

// defaultSearchLat and defaultSearchLon are valid coordinates (central London)
// used by tests that don't specifically exercise lat/lon validation, so the
// mandatory-location requirement doesn't need repeating in every test case.
const (
	defaultSearchLat = "51.5074"
	defaultSearchLon = "-0.1278"
)

// searchPath builds the search endpoint path with q query-escaped and valid
// default lat/lon params (mandatory since GH#863 API section).
func searchPath(q string) string {
	return "/v1/applications/search?q=" + url.QueryEscape(q) +
		"&lat=" + defaultSearchLat + "&lon=" + defaultSearchLon
}

// TestSearchHandler_ValidatesQuery proves the <3-char minimum, its "looks like a
// reference" bypass (any digit), and the empty rejection, all as bodyless 400s
// that never reach the store.
func TestSearchHandler_ValidatesQuery(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		q         string
		wantCalls int
		wantOK    bool
	}{
		{"empty", "", 0, false},
		{"whitespace only", "   ", 0, false},
		{"two chars, no digit", "ab", 0, false},
		{"three chars, no digit", "abc", 1, true},
		{"one char with digit looks like a ref", "1", 1, true},
		{"two chars with digit looks like a ref", "24", 1, true},
		{"typical short reference", "24/1", 1, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			store := &fakeSearchStore{}
			rec := serveSearch(t, store, testResolver(), searchPath(tc.q))

			if store.calls != tc.wantCalls {
				t.Errorf("store calls: got %d, want %d", store.calls, tc.wantCalls)
			}
			wantStatus := http.StatusBadRequest
			if tc.wantOK {
				wantStatus = http.StatusOK
			}
			if rec.Code != wantStatus {
				t.Errorf("status: got %d, want %d", rec.Code, wantStatus)
			}
		})
	}
}

// TestSearchHandler_RejectsOversizeQuery proves an excessively long q is a 400
// that never reaches the store, so a single request cannot force an expensive
// similarity/ts_rank scan with a pathological input size.
func TestSearchHandler_RejectsOversizeQuery(t *testing.T) {
	t.Parallel()
	huge := strings.Repeat("a", searchMaxQueryLen+1)
	store := &fakeSearchStore{}
	rec := serveSearch(t, store, testResolver(), searchPath(huge))
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status: got %d, want 400", rec.Code)
	}
	if store.calls != 0 {
		t.Errorf("store calls: got %d, want 0", store.calls)
	}
}

// TestSearchHandler_ValidatesCoordinates proves lat/lon are mandatory
// (nearest-first ranking has no meaning without a query point): a missing, empty, or unparseable lat or lon is a bodyless 400
// that never reaches the store, mirroring validSearchQuery/
// resolveAuthorityParam's existing failure convention. A valid pair reaches
// the store unchanged.
func TestSearchHandler_ValidatesCoordinates(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		lat       string
		lon       string
		omitLat   bool
		omitLon   bool
		wantCalls int
		wantOK    bool
	}{
		{name: "valid coordinates", lat: "51.5074", lon: "-0.1278", wantCalls: 1, wantOK: true},
		{name: "missing lat", omitLat: true, lon: "-0.1278", wantCalls: 0, wantOK: false},
		{name: "missing lon", lat: "51.5074", omitLon: true, wantCalls: 0, wantOK: false},
		{name: "empty lat", lat: "", lon: "-0.1278", wantCalls: 0, wantOK: false},
		{name: "empty lon", lat: "51.5074", lon: "", wantCalls: 0, wantOK: false},
		{name: "unparseable lat", lat: "not-a-number", lon: "-0.1278", wantCalls: 0, wantOK: false},
		{name: "unparseable lon", lat: "51.5074", lon: "not-a-number", wantCalls: 0, wantOK: false},
		{name: "negative coordinates are valid floats", lat: "-33.8688", lon: "151.2093", wantCalls: 1, wantOK: true},
		{name: "NaN lat", lat: "NaN", lon: "-0.1278"},
		{name: "NaN lon", lat: "51.5074", lon: "NaN"},
		{name: "Inf lat", lat: "Inf", lon: "-0.1278"},
		{name: "-Inf lon", lat: "51.5074", lon: "-Inf"},
		{name: "lat above range", lat: "91", lon: "-0.1278"},
		{name: "lat below range", lat: "-91", lon: "-0.1278"},
		{name: "lon above range", lat: "51.5074", lon: "181"},
		{name: "lon below range", lat: "51.5074", lon: "-181"},
		{name: "boundary lat and lon are valid", lat: "90", lon: "-180", wantCalls: 1, wantOK: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			store := &fakeSearchStore{}
			path := "/v1/applications/search?q=abc"
			if !tc.omitLat {
				path += "&lat=" + url.QueryEscape(tc.lat)
			}
			if !tc.omitLon {
				path += "&lon=" + url.QueryEscape(tc.lon)
			}
			rec := serveSearch(t, store, testResolver(), path)

			if store.calls != tc.wantCalls {
				t.Errorf("store calls: got %d, want %d", store.calls, tc.wantCalls)
			}
			wantStatus := http.StatusBadRequest
			if tc.wantOK {
				wantStatus = http.StatusOK
			}
			if rec.Code != wantStatus {
				t.Errorf("status: got %d, want %d", rec.Code, wantStatus)
			}
		})
	}
}

// TestSearchHandler_ForwardsCoordinatesToStore proves the parsed lat/lon reach
// searchStore.Search unchanged.
func TestSearchHandler_ForwardsCoordinatesToStore(t *testing.T) {
	t.Parallel()
	store := &fakeSearchStore{}
	rec := serveSearch(t, store, testResolver(), "/v1/applications/search?q=abc&lat=51.5074&lon=-0.1278")
	if rec.Code != http.StatusOK {
		t.Fatalf("status: got %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	if store.lastLat != 51.5074 {
		t.Errorf("lat: got %v, want %v", store.lastLat, 51.5074)
	}
	if store.lastLon != -0.1278 {
		t.Errorf("lon: got %v, want %v", store.lastLon, -0.1278)
	}
}

// TestSearchHandler_ReturnsMappedResults proves the response envelope shape: the
// reference field is planit_name (Name), NOT uid — echoing uid would break the
// share-URL the client builds from it.
func TestSearchHandler_ReturnsMappedResults(t *testing.T) {
	t.Parallel()

	decided := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	app := PlanningApplication{
		Name:        "24/0123/FUL",
		UID:         "24-0123-FUL-uid-distinct-from-name",
		AreaName:    "City of London",
		AreaID:      471,
		Address:     "1 Test Street",
		Description: "an extension",
		AppState:    strPtr("Permitted"),
		DecidedDate: &decided,
	}
	store := &fakeSearchStore{apps: []PlanningApplication{app}}

	rec := serveSearch(t, store, testResolver(), searchPath("extension"))

	if rec.Code != http.StatusOK {
		t.Fatalf("status: got %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
		t.Errorf("content-type: got %q", ct)
	}

	var got SearchResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.Query != "extension" {
		t.Errorf("query: got %q, want %q", got.Query, "extension")
	}
	if len(got.Results) != 1 {
		t.Fatalf("results: got %d, want 1", len(got.Results))
	}
	r := got.Results[0]
	if r.Reference != app.Name {
		t.Errorf("reference: got %q, want planit_name %q (NOT uid %q)", r.Reference, app.Name, app.UID)
	}
	if r.AuthoritySlug != "city-of-london" {
		t.Errorf("authoritySlug: got %q, want %q", r.AuthoritySlug, "city-of-london")
	}
	if r.AuthorityName != app.AreaName {
		t.Errorf("authorityName: got %q, want %q", r.AuthorityName, app.AreaName)
	}
	if r.Address != app.Address {
		t.Errorf("address: got %q, want %q", r.Address, app.Address)
	}
	if r.AppState == nil || *r.AppState != "Permitted" {
		t.Errorf("appState: got %v, want Permitted", r.AppState)
	}
	if r.DecidedDate == nil || r.DecidedDate.String() != "2026-06-01" {
		t.Errorf("decidedDate: got %v, want 2026-06-01", r.DecidedDate)
	}
	if got.RefineQuery {
		t.Error("refineQuery: got true, want false")
	}
}

// TestSearchHandler_AuthorityParam proves the authority=<id-or-slug> filter
// resolves a numeric id straight through, resolves a known slug via the
// resolver, and 400s on an unresolvable slug (never reaching the store).
func TestSearchHandler_AuthorityParam(t *testing.T) {
	t.Parallel()

	t.Run("numeric id passes through unchanged", func(t *testing.T) {
		t.Parallel()
		store := &fakeSearchStore{}
		rec := serveSearch(t, store, testResolver(), searchPath("abc")+"&authority=471")
		if rec.Code != http.StatusOK {
			t.Fatalf("status: got %d, want 200", rec.Code)
		}
		if store.lastAuthorityCode != "471" {
			t.Errorf("authorityCode: got %q, want %q", store.lastAuthorityCode, "471")
		}
	})

	t.Run("known slug resolves to its area id", func(t *testing.T) {
		t.Parallel()
		store := &fakeSearchStore{}
		rec := serveSearch(t, store, testResolver(), searchPath("abc")+"&authority=city-of-london")
		if rec.Code != http.StatusOK {
			t.Fatalf("status: got %d, want 200", rec.Code)
		}
		if store.lastAuthorityCode != "471" {
			t.Errorf("authorityCode: got %q, want %q", store.lastAuthorityCode, "471")
		}
	})

	t.Run("unresolvable slug is a 400, store never called", func(t *testing.T) {
		t.Parallel()
		store := &fakeSearchStore{}
		rec := serveSearch(t, store, testResolver(), searchPath("abc")+"&authority=not-a-real-authority")
		if rec.Code != http.StatusBadRequest {
			t.Errorf("status: got %d, want 400", rec.Code)
		}
		if store.calls != 0 {
			t.Errorf("store calls: got %d, want 0", store.calls)
		}
	})

	t.Run("absent authority means no filter", func(t *testing.T) {
		t.Parallel()
		store := &fakeSearchStore{}
		rec := serveSearch(t, store, testResolver(), searchPath("abc"))
		if rec.Code != http.StatusOK {
			t.Fatalf("status: got %d, want 200", rec.Code)
		}
		if store.lastAuthorityCode != "" {
			t.Errorf("authorityCode: got %q, want empty (no filter)", store.lastAuthorityCode)
		}
	})
}

// TestSearchHandler_LimitClamping proves limit defaults to 20, is capped at 20,
// and non-numeric/non-positive values fall back to the default.
func TestSearchHandler_LimitClamping(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		raw       string
		wantLimit int
	}{
		{"unset defaults to 20", "", 20},
		{"within range", "5", 5},
		{"capped at 20", "9999", 20},
		{"zero falls back to default", "0", 20},
		{"negative falls back to default", "-3", 20},
		{"non-numeric falls back to default", "abc", 20},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			store := &fakeSearchStore{}
			path := searchPath("abc")
			if tc.raw != "" {
				path += "&limit=" + tc.raw
			}
			rec := serveSearch(t, store, testResolver(), path)
			if rec.Code != http.StatusOK {
				t.Fatalf("status: got %d, want 200", rec.Code)
			}
			if store.lastLimit != tc.wantLimit {
				t.Errorf("limit: got %d, want %d", store.lastLimit, tc.wantLimit)
			}
		})
	}
}

// TestSearchHandler_RefineQueryFlag proves the store's refine signal (more
// matches exist than the capped limit) surfaces on the wire as refineQuery.
func TestSearchHandler_RefineQueryFlag(t *testing.T) {
	t.Parallel()
	store := &fakeSearchStore{refine: true}
	rec := serveSearch(t, store, testResolver(), searchPath("abc"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status: got %d, want 200", rec.Code)
	}
	var got SearchResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !got.RefineQuery {
		t.Error("refineQuery: got false, want true")
	}
}

// TestSearchHandler_ResultsNeverNull proves an empty match set marshals to []
// not null.
func TestSearchHandler_ResultsNeverNull(t *testing.T) {
	t.Parallel()
	store := &fakeSearchStore{apps: nil}
	rec := serveSearch(t, store, testResolver(), searchPath("abc"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status: got %d, want 200", rec.Code)
	}
	if want := `"results":[]`; !strings.Contains(rec.Body.String(), want) {
		t.Errorf("body missing %q; body=%s", want, rec.Body.String())
	}
}

// TestSearchHandler_StoreErrorIsServerError proves a store failure is a bodyless
// 500, mirroring every other handler in this package.
func TestSearchHandler_StoreErrorIsServerError(t *testing.T) {
	t.Parallel()
	store := &fakeSearchStore{err: errBoom}
	rec := serveSearch(t, store, testResolver(), searchPath("abc"))
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status: got %d, want 500", rec.Code)
	}
}

// TestSearchHandler_AppliesRequestTimeout proves search wraps the store call in
// a bounded context.WithTimeout (tc-z5i5j): this is a public, unauthenticated
// endpoint sharing a Postgres pool with prod's core watch-zone/notification
// reads, so a pathological query must fail fast rather than hold a pool
// connection open indefinitely — defense-in-depth on top of the per-tier LIMIT
// bound in searchQuery, not a substitute for it.
func TestSearchHandler_AppliesRequestTimeout(t *testing.T) {
	t.Parallel()
	store := &fakeSearchStore{}
	rec := serveSearch(t, store, testResolver(), searchPath("abc"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status: got %d, want 200", rec.Code)
	}
	if store.lastCtx == nil {
		t.Fatal("store.Search was never called")
	}
	deadline, ok := store.lastCtx.Deadline()
	if !ok {
		t.Fatal("store.Search context has no deadline; want a bounded context.WithTimeout")
	}
	if remaining := time.Until(deadline); remaining <= 0 || remaining > searchTimeout {
		t.Errorf("deadline remaining = %v, want in (0, %v]", remaining, searchTimeout)
	}
}

// TestSearchHandler_AuthoritySlugFallback proves an application whose area id
// the resolver doesn't know falls back to slugifying its raw area name, exactly
// like the by-id/by-slug handlers.
func TestSearchHandler_AuthoritySlugFallback(t *testing.T) {
	t.Parallel()
	app := PlanningApplication{Name: "1/1", AreaName: "Some Unknown Council", AreaID: 999999}
	store := &fakeSearchStore{apps: []PlanningApplication{app}}
	rec := serveSearch(t, store, testResolver(), searchPath("abc"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status: got %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var got SearchResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(got.Results) != 1 {
		t.Fatalf("results: got %d, want 1", len(got.Results))
	}
	if want := "some-unknown-council"; got.Results[0].AuthoritySlug != want {
		t.Errorf("authoritySlug fallback: got %q, want %q", got.Results[0].AuthoritySlug, want)
	}
}
