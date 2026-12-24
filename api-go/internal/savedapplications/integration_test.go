//go:build integration

package savedapplications

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/applications"
	"github.com/AmyDe/town-crier/api-go/internal/auth"
	"github.com/AmyDe/town-crier/api-go/internal/platform/postgres/pgtest"
)

// Integration tests are NOT parallel: they share the docker-compose DB and the
// pgtest advisory lock serialises them.
func newSavedPGStore(t *testing.T) *PostgresStore {
	t.Helper()
	pool := pgtest.New(t)
	pgtest.Truncate(t, pool, "saved_applications")
	return NewPostgresStore(pool)
}

func pgApp(name string, areaID int) applications.PlanningApplication {
	return applications.PlanningApplication{
		Name:          name,
		UID:           "uid-" + name,
		AreaName:      "Testshire",
		AreaID:        areaID,
		Address:       "1 Test Street",
		Description:   "test application",
		LastDifferent: time.Date(2026, 6, 27, 10, 0, 0, 0, time.UTC),
	}
}

func assertSavedAppEqual(t *testing.T, got, want SavedApplication) {
	t.Helper()
	if !got.SavedAt.Equal(want.SavedAt) {
		t.Errorf("SavedAt: got %v, want %v", got.SavedAt, want.SavedAt)
	}
	g, w := got, want
	g.SavedAt, w.SavedAt = time.Time{}, time.Time{}
	if (g.Application == nil) != (w.Application == nil) {
		t.Errorf("Application nil mismatch: got %v, want %v", g.Application, w.Application)
		return
	}
	if g.Application != nil {
		ga, wa := *g.Application, *w.Application
		if !ga.LastDifferent.Equal(wa.LastDifferent) {
			t.Errorf("Application.LastDifferent: got %v, want %v", ga.LastDifferent, wa.LastDifferent)
		}
		ga.LastDifferent, wa.LastDifferent = time.Time{}, time.Time{}
		if !reflect.DeepEqual(ga, wa) {
			t.Errorf("Application mismatch:\n got  = %+v\nwant = %+v", ga, wa)
		}
		g.Application, w.Application = nil, nil
	}
	if !reflect.DeepEqual(g, w) {
		t.Errorf("SavedApplication mismatch:\n got  = %+v\nwant = %+v", g, w)
	}
}

func TestSavedPostgresStore_SaveGetByUserID(t *testing.T) {
	ctx := context.Background()
	store := newSavedPGStore(t)

	app := pgApp("24/00001/FUL", 100)
	savedAt := time.Date(2026, 6, 27, 10, 0, 0, 0, time.UTC)
	want := NewSavedApplication("auth0|u1", app, savedAt)

	if err := store.Save(ctx, want); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, err := store.GetByUserID(ctx, "auth0|u1")
	if err != nil {
		t.Fatalf("GetByUserID: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("GetByUserID: got %d records, want 1", len(got))
	}
	assertSavedAppEqual(t, got[0], want)
}

func TestSavedPostgresStore_Exists(t *testing.T) {
	ctx := context.Background()
	store := newSavedPGStore(t)

	app := pgApp("24/00001/FUL", 100)
	sa := NewSavedApplication("auth0|u1", app, time.Now())

	exists, err := store.Exists(ctx, "auth0|u1", sa.ApplicationUID)
	if err != nil {
		t.Fatalf("Exists before save: %v", err)
	}
	if exists {
		t.Error("Exists before save: got true, want false")
	}

	if err := store.Save(ctx, sa); err != nil {
		t.Fatalf("Save: %v", err)
	}

	exists, err = store.Exists(ctx, "auth0|u1", sa.ApplicationUID)
	if err != nil {
		t.Fatalf("Exists after save: %v", err)
	}
	if !exists {
		t.Error("Exists after save: got false, want true")
	}
}

func TestSavedPostgresStore_Delete(t *testing.T) {
	ctx := context.Background()
	store := newSavedPGStore(t)

	app := pgApp("24/00001/FUL", 100)
	sa := NewSavedApplication("auth0|u1", app, time.Now())

	if err := store.Save(ctx, sa); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := store.Delete(ctx, "auth0|u1", sa.ApplicationUID); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	exists, err := store.Exists(ctx, "auth0|u1", sa.ApplicationUID)
	if err != nil || exists {
		t.Fatalf("Exists after delete: got (%v, %v)", exists, err)
	}
	if err := store.Delete(ctx, "auth0|u1", sa.ApplicationUID); err != nil {
		t.Fatalf("Delete again: %v", err)
	}
}

func TestSavedPostgresStore_Delete_CollapsedSlashUID(t *testing.T) {
	ctx := context.Background()
	store := newSavedPGStore(t)

	app := pgApp("Bromley/23/00178//CON6", 299)
	for _, user := range []string{"auth0|u1", "auth0|u2"} {
		if err := store.Save(ctx, NewSavedApplication(user, app, time.Now())); err != nil {
			t.Fatalf("Save %s: %v", user, err)
		}
	}

	if err := store.Delete(ctx, "auth0|u1", "299/Bromley/23/00178/CON6"); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	uid := "299/Bromley/23/00178//CON6"
	if exists, err := store.Exists(ctx, "auth0|u1", uid); err != nil || exists {
		t.Errorf("u1 Exists after collapsed delete: got (%v, %v), want (false, nil)", exists, err)
	}
	if exists, err := store.Exists(ctx, "auth0|u2", uid); err != nil || !exists {
		t.Errorf("u2 Exists after u1 delete: got (%v, %v), want (true, nil)", exists, err)
	}
}

func TestSavedPostgresStore_GetByUserID_OrderedAndScoped(t *testing.T) {
	ctx := context.Background()
	store := newSavedPGStore(t)

	t1 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	t3 := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)

	// Insert out of order to exercise the ORDER BY.
	for _, sa := range []SavedApplication{
		NewSavedApplication("auth0|u1", pgApp("app-b", 100), t2),
		NewSavedApplication("auth0|u1", pgApp("app-a", 100), t1),
		NewSavedApplication("auth0|other", pgApp("app-c", 100), t3),
	} {
		if err := store.Save(ctx, sa); err != nil {
			t.Fatalf("Save %s: %v", sa.ApplicationUID, err)
		}
	}

	got, err := store.GetByUserID(ctx, "auth0|u1")
	if err != nil {
		t.Fatalf("GetByUserID: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("GetByUserID: got %d records, want 2", len(got))
	}
	if got[0].ApplicationUID != NewSavedApplication("auth0|u1", pgApp("app-a", 100), t1).ApplicationUID {
		t.Errorf("first record: got %q, want app-a uid", got[0].ApplicationUID)
	}
}

func TestSavedPostgresStore_Save_Upsert(t *testing.T) {
	ctx := context.Background()
	store := newSavedPGStore(t)

	app := pgApp("24/00001/FUL", 100)
	sa := NewSavedApplication("auth0|u1", app, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	if err := store.Save(ctx, sa); err != nil {
		t.Fatalf("Save first: %v", err)
	}

	state := "Permitted"
	app.AppState = &state
	updated := NewSavedApplication("auth0|u1", app, time.Date(2026, 6, 27, 0, 0, 0, 0, time.UTC))
	if err := store.Save(ctx, updated); err != nil {
		t.Fatalf("Save updated: %v", err)
	}

	got, err := store.GetByUserID(ctx, "auth0|u1")
	if err != nil {
		t.Fatalf("GetByUserID: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("GetByUserID after upsert: got %d records, want 1", len(got))
	}
	assertSavedAppEqual(t, got[0], updated)
}

func TestSavedPostgresStore_UserIDsForApplication(t *testing.T) {
	ctx := context.Background()
	store := newSavedPGStore(t)

	app := pgApp("24/00001/FUL", 100)
	now := time.Date(2026, 6, 27, 0, 0, 0, 0, time.UTC)

	for _, userID := range []string{"auth0|u1", "auth0|u2", "auth0|u3"} {
		sa := NewSavedApplication(userID, app, now)
		if err := store.Save(ctx, sa); err != nil {
			t.Fatalf("Save %s: %v", userID, err)
		}
	}
	// One user in a different authority (200) saves an application with the same uid.
	otherApp := pgApp("24/00001/FUL", 200)
	sa := NewSavedApplication("auth0|u4", otherApp, now)
	if err := store.Save(ctx, sa); err != nil {
		t.Fatalf("Save u4 (authority 200): %v", err)
	}

	got, err := store.UserIDsForApplication(ctx, app.CanonicalUID(), 100)
	if err != nil {
		t.Fatalf("UserIDsForApplication: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("UserIDsForApplication: got %d users, want 3 (authority 100 only)", len(got))
	}
	for _, uid := range got {
		if uid == "auth0|u4" {
			t.Errorf("UserIDsForApplication: auth0|u4 (authority 200) leaked into authority 100 result")
		}
	}
}

func TestSavedPostgresStore_UserIDsForApplication_EmptyForMismatch(t *testing.T) {
	ctx := context.Background()
	store := newSavedPGStore(t)

	app := pgApp("24/00001/FUL", 100)
	sa := NewSavedApplication("auth0|u1", app, time.Now())
	if err := store.Save(ctx, sa); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, err := store.UserIDsForApplication(ctx, app.CanonicalUID(), 999)
	if err != nil {
		t.Fatalf("UserIDsForApplication wrong authority: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("UserIDsForApplication wrong authority: got %v, want empty", got)
	}
}

func TestSavedPostgresStore_DeleteAllByUserID(t *testing.T) {
	ctx := context.Background()
	store := newSavedPGStore(t)

	now := time.Date(2026, 6, 27, 0, 0, 0, 0, time.UTC)
	for _, sa := range []SavedApplication{
		NewSavedApplication("auth0|u1", pgApp("app-a", 100), now),
		NewSavedApplication("auth0|u1", pgApp("app-b", 100), now),
		NewSavedApplication("auth0|other", pgApp("app-c", 100), now),
	} {
		if err := store.Save(ctx, sa); err != nil {
			t.Fatalf("Save %s: %v", sa.ApplicationUID, err)
		}
	}

	if err := store.DeleteAllByUserID(ctx, "auth0|u1"); err != nil {
		t.Fatalf("DeleteAllByUserID: %v", err)
	}
	left, err := store.GetByUserID(ctx, "auth0|u1")
	if err != nil {
		t.Fatalf("GetByUserID u1: %v", err)
	}
	if len(left) != 0 {
		t.Errorf("expected 0 records for u1 after DeleteAll, got %d", len(left))
	}
	other, err := store.GetByUserID(ctx, "auth0|other")
	if err != nil {
		t.Fatalf("GetByUserID other: %v", err)
	}
	if len(other) != 1 {
		t.Errorf("expected other's record untouched, got %d", len(other))
	}
}

func TestSavedPostgresStore_CountsByUsers_Integration(t *testing.T) {
	ctx := context.Background()
	store := newSavedPGStore(t)

	now := time.Date(2026, 6, 27, 0, 0, 0, 0, time.UTC)
	// u1 saves two apps, u2 saves one, u3 (queried) saves none, u4 (not queried).
	for _, sa := range []SavedApplication{
		NewSavedApplication("auth0|u1", pgApp("app-a", 100), now),
		NewSavedApplication("auth0|u1", pgApp("app-b", 100), now),
		NewSavedApplication("auth0|u2", pgApp("app-c", 100), now),
		NewSavedApplication("auth0|u4", pgApp("app-d", 100), now),
	} {
		if err := store.Save(ctx, sa); err != nil {
			t.Fatalf("Save %s: %v", sa.ApplicationUID, err)
		}
	}

	got, err := store.CountsByUsers(ctx, []string{"auth0|u1", "auth0|u2", "auth0|u3"})
	if err != nil {
		t.Fatalf("CountsByUsers: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("map size: got %d, want 2 (u3 absent, u4 excluded)", len(got))
	}
	if got["auth0|u1"] != 2 {
		t.Errorf("u1: got %d, want 2", got["auth0|u1"])
	}
	if got["auth0|u2"] != 1 {
		t.Errorf("u2: got %d, want 1", got["auth0|u2"])
	}
	if _, ok := got["auth0|u3"]; ok {
		t.Error("u3 (no saved rows) must be absent from the map")
	}
}

func TestSavedPostgresStore_Count_Integration(t *testing.T) {
	ctx := context.Background()
	store := newSavedPGStore(t)

	if got, err := store.Count(ctx, nil); err != nil || got != 0 {
		t.Fatalf("Count empty: got (%d, %v), want (0, nil)", got, err)
	}

	now := time.Date(2026, 6, 27, 0, 0, 0, 0, time.UTC)
	for _, sa := range []SavedApplication{
		NewSavedApplication("auth0|u1", pgApp("app-a", 100), now),
		NewSavedApplication("auth0|u1", pgApp("app-b", 100), now),
		NewSavedApplication("auth0|u2", pgApp("app-c", 100), now),
	} {
		if err := store.Save(ctx, sa); err != nil {
			t.Fatalf("Save %s: %v", sa.ApplicationUID, err)
		}
	}

	got, err := store.Count(ctx, nil)
	if err != nil {
		t.Fatalf("Count: %v", err)
	}
	if got != 3 {
		t.Errorf("Count = %d, want 3", got)
	}

	excluded, err := store.Count(ctx, []string{"auth0|u1"})
	if err != nil {
		t.Fatalf("Count excluding: %v", err)
	}
	if excluded != 1 {
		t.Errorf("Count excluding u1 = %d, want 1", excluded)
	}
}

func TestSavedPostgresStore_NilSnapshot(t *testing.T) {
	ctx := context.Background()
	store := newSavedPGStore(t)

	sa := SavedApplication{
		UserID:         "auth0|u1",
		ApplicationUID: "100/24/legacy",
		AuthorityID:    100,
		SavedAt:        time.Date(2026, 6, 27, 0, 0, 0, 0, time.UTC),
		Application:    nil,
	}
	if err := store.Save(ctx, sa); err != nil {
		t.Fatalf("Save nil snapshot: %v", err)
	}
	got, err := store.GetByUserID(ctx, "auth0|u1")
	if err != nil || len(got) != 1 {
		t.Fatalf("GetByUserID: got (%v, %v)", got, err)
	}
	if got[0].Application != nil {
		t.Errorf("round-trip nil snapshot: got non-nil Application %+v", got[0].Application)
	}
}

func TestSavedPostgresStore_BodylessSaveThenList(t *testing.T) {
	ctx := auth.WithSubject(context.Background(), "auth0|u1")
	pool := pgtest.New(t)
	pgtest.Truncate(t, pool, "saved_applications", "applications")
	apps := applications.NewPostgresStore(pool)
	app := pgApp("Bromley/23/00178//CON6", 299)
	if err := apps.Upsert(ctx, app); err != nil {
		t.Fatalf("Upsert: %v", err)
	}
	mux := http.NewServeMux()
	Routes(mux, NewPostgresStore(pool), apps, time.Now, slog.New(slog.DiscardHandler))

	// The edge merges the "//" before the request reaches the API.
	put := httptest.NewRecorder()
	mux.ServeHTTP(put, httptest.NewRequestWithContext(ctx, http.MethodPut,
		"/v1/me/saved-applications/299%2FBromley%2F23%2F00178%2FCON6", http.NoBody))
	if put.Code != http.StatusNoContent {
		t.Fatalf("PUT status: got %d, want 204 (body %s)", put.Code, put.Body)
	}

	get := httptest.NewRecorder()
	mux.ServeHTTP(get, httptest.NewRequestWithContext(ctx, http.MethodGet, "/v1/me/saved-applications", http.NoBody))
	var got []struct {
		ApplicationUID string `json:"applicationUid"`
	}
	if err := json.Unmarshal(get.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode list (status %d): %v", get.Code, err)
	}
	if len(got) != 1 || got[0].ApplicationUID != app.CanonicalUID() {
		t.Errorf("list: got %+v, want %q", got, app.CanonicalUID())
	}
}
