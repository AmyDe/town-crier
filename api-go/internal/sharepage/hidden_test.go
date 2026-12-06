package sharepage

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
)

type hideCheck struct{ authorityCode, address, postcode string }

type fakeHides struct {
	hidden bool
	err    error

	mu     sync.Mutex
	checks []hideCheck
}

func (f *fakeHides) Hidden(_ context.Context, authorityCode, address, postcode string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.checks = append(f.checks, hideCheck{authorityCode, address, postcode})
	return f.hidden, f.err
}

const (
	hiddenAddress     = "The Old Mill, 3 High St."
	hiddenPostcode    = "AB1 2CD"
	hiddenDescription = "Erection of a garden room beside the millrace."
)

func hiddenFixture(t *testing.T) *fakeStore {
	t.Helper()
	app := coordApp(t)
	app.Address = hiddenAddress
	app.Description = hiddenDescription
	postcode := hiddenPostcode
	app.Postcode = &postcode
	return &fakeStore{app: app, found: true}
}

func serveSharePage(t *testing.T, hides hideChecker, clicks clickRecorder, path string) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	Routes(mux, hiddenFixture(t), &fakeResolver{slugs: map[string]int{"croydon": 165}}, hides, clicks, slog.New(slog.DiscardHandler))
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
	for k, v := range humanHeaders() {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestServe_HiddenAddress_RendersNeutralPage(t *testing.T) {
	t.Parallel()
	hides := &fakeHides{hidden: true}
	clicks := &fakeClickRecorder{}

	rec := serveSharePage(t, hides, clicks, sharePath)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != "public, max-age=3600" {
		t.Errorf("Cache-Control = %q, want public, max-age=3600", got)
	}
	if got := rec.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Errorf("Content-Type = %q", got)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"<title>Planning application &middot; Town Crier</title>",
		`<meta name="robots" content="noindex,follow">`,
		"<h1>This application isn't shown on the web</h1>",
		"<p>You can find it in the Town Crier app or on the council's planning register.</p>",
		`href="/go/app-store"`,
		`href="https://towncrierapp.uk/planning"`,
		"Planning data provided by PlanIt (planit.org.uk)",
		"Map data © OpenStreetMap contributors.",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body is missing %q", want)
		}
	}
	for _, banned := range []string{
		hiddenAddress, "Old Mill", hiddenDescription, "millrace", "23/03456/FUL", "CR0 1AB",
		"og:image", "og:description", `name="description"`, "<img", "/og/", "2024",
	} {
		if strings.Contains(body, banned) {
			t.Errorf("body must not contain %q", banned)
		}
	}
	if len(clicks.clicks) != 0 {
		t.Errorf("recorded visits = %v, want none", clicks.clicks)
	}
	if want := []hideCheck{{"165", hiddenAddress, hiddenPostcode}}; !slices.Equal(hides.checks, want) {
		t.Errorf("hide checks = %v, want %v", hides.checks, want)
	}
}

func TestServe_HideCheckError_Returns500WithoutPage(t *testing.T) {
	t.Parallel()
	clicks := &fakeClickRecorder{}

	rec := serveSharePage(t, &fakeHides{err: errors.New("db down")}, clicks, sharePath)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if rec.Body.Len() != 0 {
		t.Errorf("body = %q, want empty", rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != "" {
		t.Errorf("Cache-Control = %q, want none", got)
	}
	if len(clicks.clicks) != 0 {
		t.Errorf("recorded visits = %v, want none", clicks.clicks)
	}
}

func serveHiddenCard(t *testing.T, hides hideChecker) (*httptest.ResponseRecorder, *fakeImageStore, *fakeTiles) {
	t.Helper()
	cache := newFakeImageStore()
	cache.data["165/23/03456/FUL.png"] = []byte("cached card")
	tiles := &fakeTiles{}
	mux := http.NewServeMux()
	ImageRoutes(mux, hiddenFixture(t), &fakeResolver{slugs: map[string]int{"croydon": 165}}, hides, tiles, cache, slog.New(slog.DiscardHandler))
	return serveOG(t, mux, ogPath), cache, tiles
}

func TestImageServe_HiddenAddress_NotFoundNoStoreWithoutReadingCache(t *testing.T) {
	t.Parallel()
	hides := &fakeHides{hidden: true}

	rec, cache, tiles := serveHiddenCard(t, hides)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
	if rec.Body.Len() != 0 {
		t.Errorf("body = %q, want empty", rec.Body.String())
	}
	if cache.getCalls != 0 || cache.putCalls != 0 || tiles.calls != 0 {
		t.Errorf("cache gets = %d puts = %d tiles = %d, want 0", cache.getCalls, cache.putCalls, tiles.calls)
	}
	if want := []hideCheck{{"165", hiddenAddress, hiddenPostcode}}; !slices.Equal(hides.checks, want) {
		t.Errorf("hide checks = %v, want %v", hides.checks, want)
	}
}

func TestImageServe_HideCheckError_Returns500WithoutReadingCache(t *testing.T) {
	t.Parallel()

	rec, cache, tiles := serveHiddenCard(t, &fakeHides{err: errors.New("db down")})

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if rec.Body.Len() != 0 {
		t.Errorf("body = %q, want empty", rec.Body.String())
	}
	if cache.getCalls != 0 || tiles.calls != 0 {
		t.Errorf("cache gets = %d tiles = %d, want 0", cache.getCalls, tiles.calls)
	}
}
