//go:build integration

package applications

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AmyDe/town-crier/api-go/internal/platform/postgres/pgtest"
)

// TestNearPointHandler_Integration_RealPostGIS drives the full HTTP handler —
// param parsing, the store's KNN + ST_DWithin query, and JSON encoding —
// against real PostGIS (ADR 0032). Fakes cannot honestly model true KNN
// distance ordering or ST_DWithin's radius filter, so this pins the whole
// pipeline the way the anonymous iOS browse map actually exercises it:
// nearest-first ordering, the radius filter excluding a far application, and
// keyset pagination across pages with no overlap or gap.
func TestNearPointHandler_Integration_RealPostGIS(t *testing.T) {
	// Not run with t.Parallel(): newAppPGStore's pgtest.New holds a
	// process-wide advisory lock for the test's duration (see pgtest.New).
	store := newAppPGStore(t)
	ctx := context.Background()

	for _, a := range []PlanningApplication{
		at(pgApp("APP-100", 100), 100),
		at(pgApp("APP-500", 100), 500),
		at(pgApp("APP-FAR", 100), 50000), // outside every radius used below
	} {
		if err := store.Upsert(ctx, a); err != nil {
			t.Fatalf("Upsert %s: %v", a.Name, err)
		}
	}

	mux := http.NewServeMux()
	NearPointRoutes(mux, store, testResolver(), slog.New(slog.DiscardHandler))

	// limit=2: page 1 comes back FULL (2 rows), which always mints a
	// continuation cursor regardless of whether more rows truly exist
	// (FindNearbyPage's documented contract — see collectPage, zonepage.go);
	// page 2 then comes back short of the limit (1 row), which is what
	// actually reports exhaustion with an empty cursor.
	firstURL := "/v1/applications/near-point?lat=" + strconv.FormatFloat(pgCentreLat, 'f', -1, 64) +
		"&lng=" + strconv.FormatFloat(pgCentreLon, 'f', -1, 64) + "&radius=6000&limit=2"
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, firstURL, nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("page 1 status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
	var page1 []NearbyResult
	if err := json.Unmarshal(rec.Body.Bytes(), &page1); err != nil {
		t.Fatalf("page 1 body not a bare JSON array: %v; body = %s", err, rec.Body.String())
	}
	if len(page1) != 2 || page1[0].Name != "APP-100" || page1[1].Name != "APP-500" {
		t.Fatalf("page 1 = %+v, want [APP-100, APP-500] nearest-first", page1)
	}
	nextCursor := rec.Header().Get("X-Next-Cursor")
	if nextCursor == "" {
		t.Fatal("expected X-Next-Cursor after a full page")
	}

	secondURL := firstURL + "&cursor=" + nextCursor
	rec2 := httptest.NewRecorder()
	mux.ServeHTTP(rec2, httptest.NewRequestWithContext(ctx, http.MethodGet, secondURL, nil))

	if rec2.Code != http.StatusOK {
		t.Fatalf("page 2 status = %d, want 200; body = %s", rec2.Code, rec2.Body.String())
	}
	var page2 []NearbyResult
	if err := json.Unmarshal(rec2.Body.Bytes(), &page2); err != nil {
		t.Fatalf("page 2 body not a bare JSON array: %v; body = %s", err, rec2.Body.String())
	}
	// APP-FAR (50km) is excluded by the 6km radius, so page 2 is empty.
	if len(page2) != 0 {
		t.Fatalf("page 2 = %+v, want empty (APP-FAR excluded by radius)", page2)
	}
	if got := rec2.Header().Get("X-Next-Cursor"); got != "" {
		t.Fatalf("expected empty X-Next-Cursor at exhaustion, got %q", got)
	}
}

// TestNearPointHandler_Integration_SortRecent drives the full HTTP handler with
// ?sort=recent against real PostGIS (GH#912 Phase 2): RecentRealDateOrder
// ordering (including a NULL decided_date row sorting last, NULLS LAST) and the
// ST_DWithin radius filter both apply, and no X-Next-Cursor header is ever set
// (RecentNearPoint does not paginate — see its doc comment, store_postgres.go).
func TestNearPointHandler_Integration_SortRecent(t *testing.T) {
	// Not run with t.Parallel(): newAppPGStore's pgtest.New holds a
	// process-wide advisory lock for the test's duration (see pgtest.New).
	store := newAppPGStore(t)
	ctx := context.Background()

	decidedRecent := at(pgApp("DECIDED-RECENT", 100), 100)
	decidedRecent.DecidedDate = pgPtr(time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC))

	startedOnly := at(pgApp("STARTED-ONLY", 100), 200)
	startedOnly.StartDate = pgPtr(time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC))

	noDates := at(pgApp("NO-DATES", 100), 300) // neither date set: NULLS LAST tail

	farOutsideRadius := at(pgApp("APP-FAR", 100), 50000)
	farOutsideRadius.DecidedDate = pgPtr(time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)) // would sort first if not excluded

	for _, a := range []PlanningApplication{decidedRecent, startedOnly, noDates, farOutsideRadius} {
		if err := store.Upsert(ctx, a); err != nil {
			t.Fatalf("Upsert %s: %v", a.Name, err)
		}
	}

	mux := http.NewServeMux()
	NearPointRoutes(mux, store, testResolver(), slog.New(slog.DiscardHandler))

	url := "/v1/applications/near-point?lat=" + strconv.FormatFloat(pgCentreLat, 'f', -1, 64) +
		"&lng=" + strconv.FormatFloat(pgCentreLon, 'f', -1, 64) + "&radius=6000&sort=recent"
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, url, nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body = %s", rec.Code, rec.Body.String())
	}
	var results []NearbyResult
	if err := json.Unmarshal(rec.Body.Bytes(), &results); err != nil {
		t.Fatalf("body not a bare JSON array: %v; body = %s", err, rec.Body.String())
	}
	gotNames := make([]string, len(results))
	for i, r := range results {
		gotNames[i] = r.Name
	}
	want := []string{"DECIDED-RECENT", "STARTED-ONLY", "NO-DATES"}
	if len(gotNames) != len(want) {
		t.Fatalf("names = %v, want %v", gotNames, want)
	}
	for i := range want {
		if gotNames[i] != want[i] {
			t.Fatalf("names = %v, want %v", gotNames, want)
		}
	}
	if got := rec.Header().Get("X-Next-Cursor"); got != "" {
		t.Fatalf("expected no X-Next-Cursor for sort=recent, got %q", got)
	}
}

func seedThinRecent(t *testing.T) (*pgxpool.Pool, map[string]*PostgresStore) {
	t.Helper()
	pool := thinPool(t)
	pgtest.Truncate(t, pool, "address_hides")
	setThinSync(t, pool, true)
	ctx := context.Background()
	writer := NewPostgresStore(pool)

	day := func(m time.Month, d int) *time.Time { return pgPtr(time.Date(2026, m, d, 0, 0, 0, 0, time.UTC)) }
	seed := func(name string, authority int, metres float64, start *time.Time, decided *time.Time, address string) {
		t.Helper()
		a := at(pgApp(name, authority), metres)
		a.StartDate, a.DecidedDate, a.Address = start, decided, address
		if err := writer.Upsert(ctx, a); err != nil {
			t.Fatalf("Upsert %s: %v", name, err)
		}
	}
	seed("NEW-B", 100, 10, day(time.June, 1), nil, "1 Road")
	seed("NEW-A", 100, 20, day(time.June, 1), nil, "2 Road")
	seed("MID", 100, 30, day(time.March, 1), nil, "3 Road")
	seed("OLD-DECIDED-RECENTLY", 100, 40, day(time.January, 1), day(time.December, 1), "4 Road")
	seed("NO-START", 100, 50, nil, nil, "5 Road")
	seed("HIDDEN-NEWEST", 100, 60, day(time.July, 1), nil, "9 Hidden Lane")
	seed("FAR", 100, 50000, day(time.August, 1), nil, "6 Road")

	if _, err := pool.Exec(ctx,
		"INSERT INTO address_hides (authority_code, address, address_key) VALUES ('100', $1, address_key($1))",
		"9 Hidden Lane"); err != nil {
		t.Fatalf("seed hide: %v", err)
	}
	return pool, map[string]*PostgresStore{
		"thin":         NewPostgresStore(pool).WithReadPath(fixedReadPath{list: true}),
		"applications": NewPostgresStore(pool),
	}
}

func TestRecentNearPoint_ThinOrdersByStartDateNullsLastIgnoringDecidedDate(t *testing.T) {
	_, stores := seedThinRecent(t)
	got, err := stores["thin"].RecentNearPoint(context.Background(), pgCentreLat, pgCentreLon, 6000, 10)
	if err != nil {
		t.Fatalf("RecentNearPoint: %v", err)
	}
	assertNames(t, appNames(got), []string{"NEW-A", "NEW-B", "MID", "OLD-DECIDED-RECENTLY", "NO-START"})
}

func TestRecentNearPoint_ThinExcludesHiddenAndFillsToLimit(t *testing.T) {
	_, stores := seedThinRecent(t)
	got, err := stores["thin"].RecentNearPoint(context.Background(), pgCentreLat, pgCentreLon, 6000, 2)
	if err != nil {
		t.Fatalf("RecentNearPoint: %v", err)
	}
	assertNames(t, appNames(got), []string{"NEW-A", "NEW-B"})
}

func TestRecentNearPoint_ThinReadsOnlyApplicationLocationsToChooseRows(t *testing.T) {
	pool, stores := seedThinRecent(t)
	if _, err := pool.Exec(context.Background(), "DELETE FROM application_locations WHERE planit_name = 'MID'"); err != nil {
		t.Fatalf("delete thin row: %v", err)
	}
	got, err := stores["thin"].RecentNearPoint(context.Background(), pgCentreLat, pgCentreLon, 6000, 10)
	if err != nil {
		t.Fatalf("RecentNearPoint: %v", err)
	}
	assertNames(t, appNames(got), []string{"NEW-A", "NEW-B", "OLD-DECIDED-RECENTLY", "NO-START"})
}

func TestRecentNearPoint_FlagOffKeepsDecidedDateOrder(t *testing.T) {
	_, stores := seedThinRecent(t)
	got, err := stores["applications"].RecentNearPoint(context.Background(), pgCentreLat, pgCentreLon, 6000, 10)
	if err != nil {
		t.Fatalf("RecentNearPoint: %v", err)
	}
	assertNames(t, appNames(got), []string{"OLD-DECIDED-RECENTLY", "NEW-A", "NEW-B", "MID", "NO-START"})
}
