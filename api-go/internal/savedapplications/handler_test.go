package savedapplications

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/applications"
	"github.com/AmyDe/town-crier/api-go/internal/auth"
)

const user = "auth0|u"

type fakeSavedStore struct {
	rows       []SavedApplication
	exists     bool
	saved      []SavedApplication
	deletedUID []string
}

func (f *fakeSavedStore) Save(_ context.Context, sa SavedApplication) error {
	f.saved = append(f.saved, sa)
	f.rows = append(f.rows, sa)
	return nil
}
func (f *fakeSavedStore) Exists(_ context.Context, _, _ string) (bool, error) { return f.exists, nil }
func (f *fakeSavedStore) Delete(_ context.Context, _, uid string) error {
	f.deletedUID = append(f.deletedUID, uid)
	return nil
}
func (f *fakeSavedStore) GetByUserID(_ context.Context, _ string) ([]SavedApplication, error) {
	return f.rows, nil
}

type fakeApps struct {
	byUID              map[string]applications.PlanningApplication
	byAuthorityAndName map[string]applications.PlanningApplication
}

func (f *fakeApps) GetByUID(_ context.Context, uid, _ string) (applications.PlanningApplication, bool, error) {
	a, ok := f.byUID[uid]
	return a, ok, nil
}

func (f *fakeApps) GetByAuthorityAndName(_ context.Context, authorityCode, name string) (applications.PlanningApplication, bool, error) {
	key := authorityCode + "/" + name
	a, ok := f.byAuthorityAndName[key]
	return a, ok, nil
}

func testMux(t *testing.T, store savedStore, apps appStore) *http.ServeMux {
	t.Helper()
	mux := http.NewServeMux()
	now := func() time.Time { return time.Date(2026, 6, 13, 8, 0, 0, 0, time.UTC) }
	Routes(mux, store, apps, now, slog.New(slog.DiscardHandler))
	return mux
}

func doReq(t *testing.T, mux *http.ServeMux, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(auth.WithSubject(context.Background(), user), method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

const validSaveBody = `{"name":"24/0123/FUL","uid":"ABC-1","areaName":"City of London","areaId":471,"address":"1 St","description":"d","lastDifferent":"2026-03-02T09:30:00+00:00"}`

func TestHandler_Save_LooksUpMasterAndWritesBookmark(t *testing.T) {
	t.Parallel()
	store := &fakeSavedStore{exists: false}
	app := testApp(t)
	apps := &fakeApps{byAuthorityAndName: map[string]applications.PlanningApplication{"471/24/0123/FUL": app}}
	rec := doReq(t, testMux(t, store, apps), http.MethodPut, "/v1/me/saved-applications/whatever-path-uid", validSaveBody)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status: got %d, want 204 (body %s)", rec.Code, rec.Body)
	}
	if len(store.saved) != 1 || store.saved[0].ApplicationUID != "471/24/0123/FUL" {
		t.Errorf("saved row not keyed on canonical uid: %+v", store.saved)
	}
}

func TestHandler_Save_IdempotentWhenAlreadySaved(t *testing.T) {
	t.Parallel()
	app := testApp(t)
	store := &fakeSavedStore{exists: true}
	apps := &fakeApps{byAuthorityAndName: map[string]applications.PlanningApplication{"471/24/0123/FUL": app}}
	rec := doReq(t, testMux(t, store, apps), http.MethodPut, "/v1/me/saved-applications/x", validSaveBody)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status: got %d", rec.Code)
	}
	if len(store.saved) != 0 {
		t.Errorf("must not re-save when already saved: %+v", store.saved)
	}
}

func TestHandler_Save_MissingUidOrName(t *testing.T) {
	t.Parallel()
	tests := map[string]string{
		"missing uid":  `{"name":"n","uid":"","areaId":1,"areaName":"a","address":"x","description":"d","lastDifferent":"2026-03-02T09:30:00+00:00"}`,
		"missing name": `{"name":" ","uid":"u","areaId":1,"areaName":"a","address":"x","description":"d","lastDifferent":"2026-03-02T09:30:00+00:00"}`,
	}
	for name, body := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			store := &fakeSavedStore{}
			rec := doReq(t, testMux(t, store, &fakeApps{}), http.MethodPut, "/v1/me/saved-applications/x", body)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status: got %d, want 400", rec.Code)
			}
			var got map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if got["error"] != invalidBodyMessage {
				t.Errorf("error: got %v", got["error"])
			}
			if v, ok := got["message"]; !ok || v != nil {
				t.Errorf("message must be present and null: %v", v)
			}
			if len(store.saved) != 0 {
				t.Error("invalid save must not persist")
			}
		})
	}
}

func TestHandler_Delete(t *testing.T) {
	t.Parallel()
	store := &fakeSavedStore{}
	rec := doReq(t, testMux(t, store, &fakeApps{}), http.MethodDelete, "/v1/me/saved-applications/471/24/0123/FUL", "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status: got %d, want 204", rec.Code)
	}
	if len(store.deletedUID) != 1 || store.deletedUID[0] != "471/24/0123/FUL" {
		t.Errorf("deleted uid: %+v", store.deletedUID)
	}
}

func TestHandler_List(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 6, 13, 8, 0, 0, 0, time.UTC)
	store := &fakeSavedStore{rows: []SavedApplication{NewSavedApplication(user, testApp(t), now)}}
	rec := doReq(t, testMux(t, store, &fakeApps{}), http.MethodGet, "/v1/me/saved-applications", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status: got %d", rec.Code)
	}
	var got []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode (must be a JSON array): %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(got))
	}
	if got[0]["applicationUid"] != "471/24/0123/FUL" {
		t.Errorf("applicationUid: %v", got[0]["applicationUid"])
	}
	app, ok := got[0]["application"].(map[string]any)
	if !ok || app["uid"] != "ABC-24-0123" {
		t.Errorf("embedded application not rendered: %+v", got[0]["application"])
	}
}

func TestHandler_List_EmptyArray(t *testing.T) {
	t.Parallel()
	rec := doReq(t, testMux(t, &fakeSavedStore{}, &fakeApps{}), http.MethodGet, "/v1/me/saved-applications", "")
	if body := strings.TrimSpace(rec.Body.String()); body != `[]` {
		t.Errorf("empty list must be [], got %s", body)
	}
}

func TestHandler_List_BackfillsNilSnapshotFromMaster(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 6, 13, 8, 0, 0, 0, time.UTC)
	legacy := SavedApplication{UserID: user, ApplicationUID: "471/24/0123/FUL", AuthorityID: 471, SavedAt: now, Application: nil}
	store := &fakeSavedStore{rows: []SavedApplication{legacy}}
	apps := &fakeApps{byUID: map[string]applications.PlanningApplication{"471/24/0123/FUL": testApp(t)}}

	rec := doReq(t, testMux(t, store, apps), http.MethodGet, "/v1/me/saved-applications", "")

	var got []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(got) != 1 || got[0]["applicationUid"] != "471/24/0123/FUL" {
		t.Fatalf("backfilled row not rendered: %+v", got)
	}
	app, ok := got[0]["application"].(map[string]any)
	if !ok || app["uid"] != "ABC-24-0123" {
		t.Errorf("snapshot not embedded after backfill: %+v", got[0]["application"])
	}
	if len(store.saved) != 1 || store.saved[0].Application == nil {
		t.Errorf("backfilled row must be persisted: %+v", store.saved)
	}
}

func TestHandler_List_SkipsRowWhenMasterGone(t *testing.T) {
	t.Parallel()
	legacy := SavedApplication{UserID: user, ApplicationUID: "gone", AuthorityID: 471, Application: nil}
	store := &fakeSavedStore{rows: []SavedApplication{legacy}}
	rec := doReq(t, testMux(t, store, &fakeApps{}), http.MethodGet, "/v1/me/saved-applications", "")

	if body := strings.TrimSpace(rec.Body.String()); body != `[]` {
		t.Errorf("row with missing master must be skipped, got %s", body)
	}
}

func TestHandler_List_ReKeysLegacyUidToCanonical(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 6, 13, 8, 0, 0, 0, time.UTC)
	app := testApp(t)
	legacy := SavedApplication{UserID: user, ApplicationUID: "ABC-1", AuthorityID: 471, SavedAt: now, Application: &app}
	store := &fakeSavedStore{rows: []SavedApplication{legacy}, exists: false}

	rec := doReq(t, testMux(t, store, &fakeApps{}), http.MethodGet, "/v1/me/saved-applications", "")

	var got []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(got) != 1 || got[0]["applicationUid"] != "471/24/0123/FUL" {
		t.Fatalf("legacy uid not re-keyed to canonical: %+v", got)
	}
	if len(store.saved) != 1 || store.saved[0].ApplicationUID != "471/24/0123/FUL" {
		t.Errorf("canonical doc not written: %+v", store.saved)
	}
	if len(store.deletedUID) != 1 || store.deletedUID[0] != "ABC-1" {
		t.Errorf("legacy doc not deleted: %+v", store.deletedUID)
	}
}

func TestHandler_List_DedupsLegacyAndCanonicalPair(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 6, 13, 8, 0, 0, 0, time.UTC)
	app := testApp(t)
	legacy := SavedApplication{UserID: user, ApplicationUID: "ABC-1", AuthorityID: 471, SavedAt: now, Application: &app}
	canonical := NewSavedApplication(user, testApp(t), now)
	store := &fakeSavedStore{rows: []SavedApplication{legacy, canonical}, exists: true}

	rec := doReq(t, testMux(t, store, &fakeApps{}), http.MethodGet, "/v1/me/saved-applications", "")

	var got []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(got) != 1 || got[0]["applicationUid"] != "471/24/0123/FUL" {
		t.Fatalf("legacy+canonical pair must collapse to one row: %+v", got)
	}
	if len(store.deletedUID) != 1 || store.deletedUID[0] != "ABC-1" {
		t.Errorf("legacy duplicate not dropped: %+v", store.deletedUID)
	}
}

func TestSave_DoesNotWriteMasterRecordForUnknownApplication(t *testing.T) {
	t.Parallel()
	store := &fakeSavedStore{}
	apps := &fakeApps{}
	rec := doReq(t, testMux(t, store, apps), http.MethodPut, "/v1/me/saved-applications/unknown", validSaveBody)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status: got %d, want 404", rec.Code)
	}
	if len(store.saved) != 0 {
		t.Errorf("must not write bookmark for unknown application: %+v", store.saved)
	}
}

func TestSave_PersistsBookmarkForKnownApplication(t *testing.T) {
	t.Parallel()
	app := testApp(t)
	apps := &fakeApps{byAuthorityAndName: map[string]applications.PlanningApplication{"471/24/0123/FUL": app}}
	store := &fakeSavedStore{exists: false}
	rec := doReq(t, testMux(t, store, apps), http.MethodPut, "/v1/me/saved-applications/x", validSaveBody)

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status: got %d, want 204", rec.Code)
	}
	if len(store.saved) != 1 {
		t.Fatalf("expected 1 bookmark saved, got %d", len(store.saved))
	}
	if store.saved[0].ApplicationUID != "471/24/0123/FUL" {
		t.Errorf("bookmark uid: got %q, want %q", store.saved[0].ApplicationUID, "471/24/0123/FUL")
	}
	if store.saved[0].UserID != user {
		t.Errorf("bookmark userID: got %q, want %q", store.saved[0].UserID, user)
	}
}

func TestSave_RejectsForgedApplication(t *testing.T) {
	t.Parallel()
	forgedBody := `{"name":"24/9999/FUL","uid":"forged-uid","areaName":"City of London","areaId":471,"address":"FORGED ADDRESS","description":"FORGED DESCRIPTION","latitude":51.5,"longitude":-0.12,"lastDifferent":"2026-03-02T09:30:00+00:00"}`
	apps := &fakeApps{} // no master record for (471, "24/9999/FUL")
	store := &fakeSavedStore{}

	rec := doReq(t, testMux(t, store, apps), http.MethodPut, "/v1/me/saved-applications/forged", forgedBody)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status: got %d, want 404 — forged application must be rejected", rec.Code)
	}
	if len(store.saved) != 0 {
		t.Errorf("must not write bookmark for forged application: %+v", store.saved)
	}
}

func TestHandler_Save_IdentityFromPath(t *testing.T) {
	t.Parallel()
	const prefix = "/v1/me/saved-applications/"
	tests := map[string]struct {
		path, body, key, name string
	}{
		"encoded slashes":       {path: "471%2F24%2F0123%2FFUL", key: "471/24/0123/FUL", name: "24/0123/FUL"},
		"raw slashes":           {path: "471/24/0123/FUL", key: "471/24/0123/FUL", name: "24/0123/FUL"},
		"name with many parts":  {path: "471%2FBromley%2F23%2F00178%2FCON6%2FA", key: "471/Bromley/23/00178/CON6/A", name: "Bromley/23/00178/CON6/A"},
		"empty object body":     {path: "471%2F24%2F0123%2FFUL", body: `{}`, key: "471/24/0123/FUL", name: "24/0123/FUL"},
		"blank uid and name":    {path: "471%2F24%2F0123%2FFUL", body: `{"uid":" ","name":""}`, key: "471/24/0123/FUL", name: "24/0123/FUL"},
		"body wins over path":   {path: "9%2Fother", body: validSaveBody, key: "471/24/0123/FUL", name: "24/0123/FUL"},
		"unused field is bogus": {path: "x", body: `{"uid":"u","name":"24/0123/FUL","areaId":471,"startDate":"nope","lastDifferent":7}`, key: "471/24/0123/FUL", name: "24/0123/FUL"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			app := testApp(t)
			app.Name = tc.name
			store := &fakeSavedStore{}
			apps := &fakeApps{byAuthorityAndName: map[string]applications.PlanningApplication{tc.key: app}}

			rec := doReq(t, testMux(t, store, apps), http.MethodPut, prefix+tc.path, tc.body)

			if rec.Code != http.StatusNoContent {
				t.Fatalf("status: got %d, want 204 (body %s)", rec.Code, rec.Body)
			}
			if len(store.saved) != 1 || store.saved[0].ApplicationUID != tc.key || store.saved[0].UserID != user {
				t.Errorf("saved: got %+v, want one row for %q", store.saved, tc.key)
			}
		})
	}
}

func TestHandler_Save_BodylessAlreadySaved(t *testing.T) {
	t.Parallel()
	store := &fakeSavedStore{exists: true}
	apps := &fakeApps{byAuthorityAndName: map[string]applications.PlanningApplication{"471/24/0123/FUL": testApp(t)}}

	rec := doReq(t, testMux(t, store, apps), http.MethodPut, "/v1/me/saved-applications/471%2F24%2F0123%2FFUL", "")

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status: got %d, want 204", rec.Code)
	}
	if len(store.saved) != 0 {
		t.Errorf("must not re-save: %+v", store.saved)
	}
}

func TestHandler_Save_BodylessRejections(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		path    string
		status  int
		message string
	}{
		"unknown application": {"471%2Fnope", http.StatusNotFound, applicationNotFoundMessage},
		"no slash":            {"471", http.StatusBadRequest, invalidUIDMessage},
		"non-integer area":    {"abc%2F24", http.StatusBadRequest, invalidUIDMessage},
		"empty area":          {"%2F24", http.StatusBadRequest, invalidUIDMessage},
		"zero area":           {"0%2F24", http.StatusBadRequest, invalidUIDMessage},
		"negative area":       {"-1%2F24", http.StatusBadRequest, invalidUIDMessage},
		"empty name":          {"471%2F", http.StatusBadRequest, invalidUIDMessage},
		"blank name":          {"471%2F%20%20", http.StatusBadRequest, invalidUIDMessage},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			store := &fakeSavedStore{}

			rec := doReq(t, testMux(t, store, &fakeApps{}), http.MethodPut, "/v1/me/saved-applications/"+tc.path, "")

			if rec.Code != tc.status {
				t.Fatalf("status: got %d, want %d", rec.Code, tc.status)
			}
			want := `{"error":"` + tc.message + `","message":null}`
			if got := strings.TrimSpace(rec.Body.String()); got != want {
				t.Errorf("body: got %s, want %s", got, want)
			}
			if len(store.saved) != 0 {
				t.Errorf("must not persist: %+v", store.saved)
			}
		})
	}
}

func TestHandler_Save_MalformedOrOversizedBody(t *testing.T) {
	t.Parallel()
	tests := map[string]string{
		"malformed json": `{"uid":`,
		"oversized":      strings.Repeat(" ", maxBodyBytes+1),
	}
	for name, body := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			store := &fakeSavedStore{}
			apps := &fakeApps{byAuthorityAndName: map[string]applications.PlanningApplication{"471/24/0123/FUL": testApp(t)}}

			rec := doReq(t, testMux(t, store, apps), http.MethodPut, "/v1/me/saved-applications/471%2F24%2F0123%2FFUL", body)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status: got %d, want 400", rec.Code)
			}
			if len(store.saved) != 0 {
				t.Errorf("must not persist: %+v", store.saved)
			}
		})
	}
}
