package main

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AmyDe/town-crier/api-go/internal/addresshides"
	"github.com/AmyDe/town-crier/api-go/internal/applications"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
)

type fakeHideStore struct{ hidden bool }

func (fakeHideStore) Preview(context.Context, string, string) ([]addresshides.Match, error) {
	return nil, nil
}

func (fakeHideStore) Add(context.Context, string, string, string) (addresshides.Hide, bool, error) {
	return addresshides.Hide{}, false, nil
}

func (fakeHideStore) PreviewPostcode(context.Context, string, string) ([]addresshides.Match, error) {
	return nil, nil
}

func (fakeHideStore) AddPostcode(context.Context, string, string, string) (addresshides.Hide, bool, error) {
	return addresshides.Hide{}, false, nil
}

func (fakeHideStore) List(context.Context) ([]addresshides.Hide, error) { return nil, nil }

func (fakeHideStore) Remove(context.Context, int64) (bool, error) { return true, nil }

func (f fakeHideStore) Hidden(context.Context, string, string, string) (bool, error) {
	return f.hidden, nil
}

func newAddressHideRouter(t *testing.T, hides addressHideStore) http.Handler {
	t.Helper()
	app := applications.PlanningApplication{
		Name: "23/03456/FUL", UID: "croydon-23-03456-FUL", AreaName: "Croydon", AreaID: 301,
		Address: "12 Example Road",
	}
	return newRouter(denyAllValidator{}, []string{"https://towncrierapp.uk"}, nil, profiles.NoOpAuth0Client{}, profiles.CascadeDeleters{}, profiles.ExportReaders{}, nil, nil, nil, nil, foundAppStore{app: app}, nil, testGeocodeClient(t), testDesignationClient(t), nil, nil, "s3cret", "", nil, nil, "", nil, nil, nil, 60, 60, pollingAdminDeps{}, nil, nil, nil, nil, webhookDeps{}, hides, slog.New(slog.DiscardHandler))
}

func TestAnonymousPatterns_IncludesAddressHideRoutes(t *testing.T) {
	t.Parallel()

	for _, pattern := range []string{
		"GET /v1/admin/address-hides/preview",
		"POST /v1/admin/address-hides",
		"GET /v1/admin/address-hides",
		"DELETE /v1/admin/address-hides/{id}",
	} {
		if _, ok := anonymousPatterns[pattern]; !ok {
			t.Errorf("anonymousPatterns must include %q", pattern)
		}
	}
}

func TestRouter_AddressHidesAreAnonymousToAuth0AndGatedByAdminKey(t *testing.T) {
	t.Parallel()
	h := newAddressHideRouter(t, fakeHideStore{})

	tests := []struct {
		method, target, body string
		want                 int
	}{
		{http.MethodGet, "/v1/admin/address-hides/preview?authority=croydon&address=12+Example+Road", "", http.StatusOK},
		{http.MethodPost, "/v1/admin/address-hides", `{"authority":"croydon","address":"12 Example Road"}`, http.StatusUnprocessableEntity},
		{http.MethodGet, "/v1/admin/address-hides", "", http.StatusOK},
		{http.MethodDelete, "/v1/admin/address-hides/1", "", http.StatusNoContent},
	}
	for _, tt := range tests {
		for key, want := range map[string]int{"s3cret": tt.want, "wrong": http.StatusUnauthorized, "": http.StatusUnauthorized} {
			req := httptest.NewRequestWithContext(t.Context(), tt.method, tt.target, strings.NewReader(tt.body))
			if key != "" {
				req.Header.Set("X-Admin-Key", key)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != want {
				t.Errorf("%s %s key %q: status = %d body = %s, want %d", tt.method, tt.target, key, rec.Code, rec.Body.String(), want)
			}
		}
	}
}

func TestRouter_HiddenAddressIsLeftOffSharePageAndCard(t *testing.T) {
	t.Parallel()
	h := newAddressHideRouter(t, fakeHideStore{hidden: true})

	page := serveReq(t, h, http.MethodGet, "/a/croydon/23/03456/FUL", "", "")
	if page.Code != http.StatusOK || strings.Contains(page.Body.String(), "12 Example Road") {
		t.Errorf("share page status = %d body = %s", page.Code, page.Body.String())
	}
	card := serveReq(t, h, http.MethodGet, "/og/croydon/23/03456/FUL.png", "", "")
	if card.Code != http.StatusNotFound {
		t.Errorf("card status = %d, want 404", card.Code)
	}
}

func TestRouter_SharePagesAreNotServedWithoutAHideStore(t *testing.T) {
	t.Parallel()
	h := newAddressHideRouter(t, nil)

	for _, path := range []string{"/a/croydon/23/03456/FUL", "/og/croydon/23/03456/FUL.png"} {
		if rec := serveReq(t, h, http.MethodGet, path, "", ""); rec.Code != http.StatusUnauthorized {
			t.Errorf("GET %s status = %d, want 401 (unwired)", path, rec.Code)
		}
	}
}
