//go:build integration

package applications_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AmyDe/town-crier/api-go/internal/addresshides"
	"github.com/AmyDe/town-crier/api-go/internal/applications"
	"github.com/AmyDe/town-crier/api-go/internal/platform/postgres/pgtest"
)

const (
	flagAddress  = "22A Example Road, N1 1AA"
	flagPostcode = "N1 1AA"
	waitDeadline = 10 * time.Second
)

type flagEnv struct {
	pool  *pgxpool.Pool
	store *applications.PostgresStore
	hides *addresshides.PostgresStore
}

func newFlagEnv(t *testing.T, syncOn bool) flagEnv {
	t.Helper()
	pool := pgtest.New(t)
	pgtest.Truncate(t, pool, "applications", "application_locations", "address_hides", "read_path_control")
	setFlagThinSync(t, pool, syncOn)
	return flagEnv{pool: pool, store: applications.NewPostgresStore(pool), hides: addresshides.NewPostgresStore(pool)}
}

func setFlagThinSync(t *testing.T, pool *pgxpool.Pool, on bool) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `INSERT INTO read_path_control (id, thin_sync, updated_at) VALUES (true, $1, now())
		ON CONFLICT (id) DO UPDATE SET thin_sync = EXCLUDED.thin_sync`, on); err != nil {
		t.Fatalf("set thin_sync: %v", err)
	}
}

func flagApp(name string, areaID int, address, postcode string) applications.PlanningApplication {
	lon, lat := -0.1, 51.5
	a := applications.PlanningApplication{
		Name:          name,
		UID:           "uid-" + name,
		AreaName:      "Testshire",
		AreaID:        areaID,
		Address:       address,
		Description:   "a planning application",
		Longitude:     &lon,
		Latitude:      &lat,
		LastDifferent: time.Date(2026, 6, 26, 12, 0, 0, 0, time.UTC),
	}
	if postcode != "" {
		a.Postcode = &postcode
	}
	return a
}

func (e flagEnv) upsert(t *testing.T, a applications.PlanningApplication) {
	t.Helper()
	if err := e.store.Upsert(context.Background(), a); err != nil {
		t.Fatalf("Upsert %s: %v", a.Name, err)
	}
}

func (e flagEnv) addExact(t *testing.T, authority, address string) int64 {
	t.Helper()
	h, _, err := e.hides.Add(context.Background(), authority, address, "")
	if err != nil {
		t.Fatalf("Add rule: %v", err)
	}
	return h.ID
}

func (e flagEnv) addPostcode(t *testing.T, postcodeKey, numberKey string) int64 {
	t.Helper()
	h, _, err := e.hides.AddPostcode(context.Background(), postcodeKey, numberKey, "")
	if err != nil {
		t.Fatalf("AddPostcode rule: %v", err)
	}
	return h.ID
}

func (e flagEnv) remove(t *testing.T, id int64) {
	t.Helper()
	if _, err := e.hides.Remove(context.Background(), id); err != nil {
		t.Fatalf("Remove rule: %v", err)
	}
}

func (e flagEnv) flags(t *testing.T, name string) (source, thin bool) {
	t.Helper()
	ctx := context.Background()
	if err := e.pool.QueryRow(ctx, "SELECT hidden FROM applications WHERE planit_name = $1", name).Scan(&source); err != nil {
		t.Fatalf("read applications.hidden for %s: %v", name, err)
	}
	if err := e.pool.QueryRow(ctx, "SELECT hidden FROM application_locations WHERE planit_name = $1", name).Scan(&thin); err != nil {
		t.Fatalf("read application_locations.hidden for %s: %v", name, err)
	}
	return source, thin
}

func (e flagEnv) wantFlags(t *testing.T, step, name string, want bool) {
	t.Helper()
	source, thin := e.flags(t, name)
	if source != want || thin != want {
		t.Errorf("%s: %s hidden = (applications %v, thin %v), want %v in both", step, name, source, thin, want)
	}
}

func (e flagEnv) thinRows(t *testing.T) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), "SELECT count(*) FROM application_locations").Scan(&n); err != nil {
		t.Fatalf("count thin rows: %v", err)
	}
	return n
}

func (e flagEnv) hiddenNames(t *testing.T, table string) []string {
	t.Helper()
	rows, err := e.pool.Query(context.Background(), "SELECT authority_code || '/' || planit_name FROM "+table+" WHERE hidden")
	if err != nil {
		t.Fatalf("read hidden from %s: %v", table, err)
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("collect hidden from %s: %v", table, err)
	}
	slices.Sort(names)
	return names
}

func TestHiddenFlag_UpsertCoveredThenUncovered(t *testing.T) {
	e := newFlagEnv(t, true)
	e.addExact(t, "100", flagAddress)

	e.upsert(t, flagApp("APP-1", 100, flagAddress, ""))
	e.wantFlags(t, "covered upsert", "APP-1", true)

	e.upsert(t, flagApp("APP-1", 100, "1 Other Street", ""))
	e.wantFlags(t, "uncovered upsert", "APP-1", false)

	e.upsert(t, flagApp("APP-1", 100, flagAddress, ""))
	e.wantFlags(t, "covered again", "APP-1", true)
}

func TestHiddenFlag_RuleChangesFlagRowsInTheSameTransaction(t *testing.T) {
	e := newFlagEnv(t, true)
	e.upsert(t, flagApp("EXACT", 100, flagAddress, ""))
	e.upsert(t, flagApp("POSTCODE-ONLY", 100, "22A Example Road", flagPostcode))
	e.upsert(t, flagApp("UNRELATED", 100, "1 Other Street", "ZZ9 9ZZ"))

	exactID := e.addExact(t, "100", flagAddress)
	e.wantFlags(t, "after Add", "EXACT", true)
	e.wantFlags(t, "after Add", "POSTCODE-ONLY", false)

	postcodeID := e.addPostcode(t, "n1 1aa", "22a")
	e.wantFlags(t, "after AddPostcode", "EXACT", true)
	e.wantFlags(t, "after AddPostcode", "POSTCODE-ONLY", true)
	e.wantFlags(t, "after AddPostcode", "UNRELATED", false)

	e.remove(t, exactID)
	e.wantFlags(t, "after Remove of one of two covering rules", "EXACT", true)

	e.remove(t, postcodeID)
	e.wantFlags(t, "after Remove of the last covering rule", "EXACT", false)
	e.wantFlags(t, "after Remove of the last covering rule", "POSTCODE-ONLY", false)
}

func TestHiddenFlag_RuleInsertIsVisibleOnlyInsideItsOwnTransaction(t *testing.T) {
	e := newFlagEnv(t, true)
	ctx := context.Background()
	e.upsert(t, flagApp("APP-1", 100, flagAddress, ""))

	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	if _, err := tx.Exec(ctx, "INSERT INTO address_hides (authority_code, address, address_key) VALUES ('100', $1, address_key($1))", flagAddress); err != nil {
		t.Fatalf("insert rule: %v", err)
	}
	var inside bool
	if err := tx.QueryRow(ctx, "SELECT hidden FROM applications WHERE planit_name = 'APP-1'").Scan(&inside); err != nil || !inside {
		t.Fatalf("flag inside the rule transaction = %v (err %v), want true", inside, err)
	}
	if source, thin := e.flags(t, "APP-1"); source || thin {
		t.Fatalf("flags outside the open transaction = (%v, %v), want false", source, thin)
	}

	if err := tx.Rollback(ctx); err != nil {
		t.Fatalf("rollback: %v", err)
	}
	e.wantFlags(t, "after rollback", "APP-1", false)
}

func TestHiddenFlag_HandSetFlagOnUncoveredRowIsRecomputed(t *testing.T) {
	e := newFlagEnv(t, true)
	e.upsert(t, flagApp("APP-1", 100, "1 Other Street", ""))

	if _, err := e.pool.Exec(context.Background(), "UPDATE applications SET hidden = true"); err != nil {
		t.Fatalf("hand-set hidden: %v", err)
	}

	e.wantFlags(t, "after hand-set", "APP-1", false)
}

func (e flagEnv) pid(t *testing.T, tx pgx.Tx) int {
	t.Helper()
	var pid int
	if err := tx.QueryRow(context.Background(), "SELECT pg_backend_pid()").Scan(&pid); err != nil {
		t.Fatalf("backend pid: %v", err)
	}
	return pid
}

func (e flagEnv) waitBlockedBy(t *testing.T, holderPID int) {
	t.Helper()
	deadline := time.Now().Add(waitDeadline)
	for time.Now().Before(deadline) {
		var n int
		if err := e.pool.QueryRow(context.Background(),
			`SELECT count(*) FROM pg_stat_activity WHERE wait_event_type = 'Lock' AND $1 = ANY(pg_blocking_pids(pid))`,
			holderPID).Scan(&n); err != nil {
			t.Fatalf("poll pg_stat_activity: %v", err)
		}
		if n > 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("no backend blocked by pid %d within %v", holderPID, waitDeadline)
}

func (e flagEnv) wait(t *testing.T, done <-chan error, what string) {
	t.Helper()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
	case <-time.After(waitDeadline):
		t.Fatalf("%s did not finish within %v", what, waitDeadline)
	}
}

func TestHiddenFlag_RaceOpenUpsertThenRuleAdded(t *testing.T) {
	e := newFlagEnv(t, true)
	ctx := context.Background()

	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	holder := e.pid(t, tx)
	if _, err := tx.Exec(ctx, `INSERT INTO applications (authority_code, planit_name, uid, area_name, area_id, address, location, last_different)
		VALUES ('100', 'APP-1', 'u1', 'A', 100, $1, ST_SetSRID(ST_MakePoint(-0.1, 51.5), 4326)::geography, now())`, flagAddress); err != nil {
		t.Fatalf("open upsert: %v", err)
	}

	done := make(chan error, 1)
	go func() {
		_, _, err := e.hides.Add(ctx, "100", flagAddress, "")
		done <- err
	}()
	e.waitBlockedBy(t, holder)
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit upsert: %v", err)
	}
	e.wait(t, done, "rule Add")

	e.wantFlags(t, "rule added while the upsert was open", "APP-1", true)
}

func TestHiddenFlag_RaceOpenRuleThenRowUpserted(t *testing.T) {
	e := newFlagEnv(t, true)
	ctx := context.Background()

	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })
	holder := e.pid(t, tx)
	if _, err := tx.Exec(ctx, "INSERT INTO address_hides (authority_code, address, address_key) VALUES ('100', $1, address_key($1))", flagAddress); err != nil {
		t.Fatalf("open rule: %v", err)
	}

	done := make(chan error, 1)
	go func() { done <- e.store.Upsert(ctx, flagApp("APP-1", 100, flagAddress, "")) }()
	e.waitBlockedBy(t, holder)
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit rule: %v", err)
	}
	e.wait(t, done, "Upsert")

	e.wantFlags(t, "row upserted while the rule was open", "APP-1", true)
}

func TestHiddenFlag_ThinSyncOffFlagsExistingThinRowsAndInsertsNone(t *testing.T) {
	e := newFlagEnv(t, false)
	ctx := context.Background()
	const xAddress = "22A Example Road, N1 1AA"
	const yAddress = "The Old Mill, 3  High St."
	const zAddress = "5 Sample Street"

	e.upsert(t, flagApp("X", 100, xAddress, ""))
	e.upsert(t, flagApp("Z", 100, "1 Other Street", ""))
	if _, err := e.pool.Exec(ctx, `INSERT INTO application_locations (authority_code, planit_name, uid, area_id, location)
		SELECT authority_code, planit_name, uid, area_id, location FROM applications`); err != nil {
		t.Fatalf("seed thin rows: %v", err)
	}
	e.addExact(t, "100", yAddress)
	e.upsert(t, flagApp("Y", 100, yAddress, ""))
	if n := e.thinRows(t); n != 2 {
		t.Fatalf("thin rows after a covered upsert with thin_sync off = %d, want 2 (no row inserted for Y)", n)
	}

	e.addExact(t, "100", xAddress)
	e.wantFlags(t, "rule added", "X", true)

	e.upsert(t, flagApp("Z", 100, zAddress, ""))
	e.addExact(t, "100", zAddress)
	e.wantFlags(t, "second rule added", "Z", true)
	if n := e.thinRows(t); n != 2 {
		t.Errorf("thin rows = %d, want 2", n)
	}
}

func TestHiddenFlag_ThinSyncOffCoveredUpsertFlagsExistingThinRow(t *testing.T) {
	e := newFlagEnv(t, false)
	ctx := context.Background()
	e.upsert(t, flagApp("X", 100, "1 Other Street", ""))
	if _, err := e.pool.Exec(ctx, `INSERT INTO application_locations (authority_code, planit_name, uid, area_id, location)
		SELECT authority_code, planit_name, uid, area_id, location FROM applications`); err != nil {
		t.Fatalf("seed thin row: %v", err)
	}
	e.addExact(t, "100", flagAddress)

	e.upsert(t, flagApp("X", 100, flagAddress, ""))

	e.wantFlags(t, "address moved under a rule", "X", true)
}

func (e flagEnv) failThinWrites(t *testing.T) {
	t.Helper()
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, "ALTER TABLE application_locations ADD CONSTRAINT application_locations_test_fail CHECK (false) NOT VALID"); err != nil {
		t.Fatalf("add failing constraint: %v", err)
	}
	t.Cleanup(func() {
		_, _ = e.pool.Exec(context.Background(), "ALTER TABLE application_locations DROP CONSTRAINT IF EXISTS application_locations_test_fail")
	})
}

func (e flagEnv) applicationRows(t *testing.T) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), "SELECT count(*) FROM applications").Scan(&n); err != nil {
		t.Fatalf("count applications: %v", err)
	}
	return n
}

func TestHiddenFlag_FailingThinWriteAbortsOnlyAHiddenRowsUpsert(t *testing.T) {
	e := newFlagEnv(t, true)
	e.addExact(t, "100", flagAddress)
	e.failThinWrites(t)

	if err := e.store.Upsert(context.Background(), flagApp("HIDDEN", 100, flagAddress, "")); err == nil {
		t.Error("Upsert of a hidden row succeeded with a failing thin write, want an error")
	}
	if n := e.applicationRows(t); n != 0 {
		t.Errorf("applications rows after the failed hidden upsert = %d, want 0", n)
	}

	e.upsert(t, flagApp("VISIBLE", 100, "1 Other Street", ""))
	if n := e.applicationRows(t); n != 1 {
		t.Errorf("applications rows after a visible upsert = %d, want 1", n)
	}
	if n := e.thinRows(t); n != 0 {
		t.Errorf("thin rows = %d, want 0", n)
	}
}

func TestHiddenFlag_FailingThinWriteRejectsAddingARuleOverAnExistingRow(t *testing.T) {
	e := newFlagEnv(t, true)
	e.upsert(t, flagApp("APP-1", 100, flagAddress, ""))
	e.failThinWrites(t)

	if _, _, err := e.hides.Add(context.Background(), "100", flagAddress, ""); err == nil {
		t.Fatal("Add succeeded although the thin write for the newly hidden row failed")
	}

	var rules int
	if err := e.pool.QueryRow(context.Background(), "SELECT count(*) FROM address_hides").Scan(&rules); err != nil || rules != 0 {
		t.Errorf("rules after the failed Add = %d (err %v), want 0", rules, err)
	}
	var hidden bool
	if err := e.pool.QueryRow(context.Background(), "SELECT hidden FROM applications WHERE planit_name = 'APP-1'").Scan(&hidden); err != nil || hidden {
		t.Errorf("applications.hidden after the failed Add = %v (err %v), want false", hidden, err)
	}
}

func TestHiddenFlag_StoredFlagsMatchTheRuleSemantics(t *testing.T) {
	e := newFlagEnv(t, true)

	seed := func(name string, areaID int, address, postcode string) {
		t.Helper()
		e.upsert(t, flagApp(name, areaID, address, postcode))
	}
	seed("EXACT-PLAIN", 100, "the old mill 3 high st", "")
	seed("EXACT-PUNCTUATED", 100, "The Old Mill, 3  High St.", "")
	seed("EXACT-UPPER", 100, "THE OLD MILL 3 HIGH ST", "")
	seed("EXACT-OTHER-AUTHORITY", 200, "The Old Mill, 3  High St.", "")
	seed("EXACT-NEAR-NUMBER", 100, "The Old Mill, 33 High St.", "")
	seed("PC-COLUMN", 100, "22A Example Road", "N1 1AA")
	seed("PC-COLUMN-LOWER-NOSPACE", 100, "22a Example Road", "n11aa")
	seed("PC-IN-ADDRESS", 100, "22A Example Road, N1 1AA", "")
	seed("PC-SPLIT-NUMBER", 100, "22 A Example Road", "N1 1AA")
	seed("PC-OTHER-AUTHORITY", 200, "22A Example Road", "N1 1AA")
	seed("PC-NO-LETTER", 100, "22 Example Road", "N1 1AA")
	seed("PC-LONGER-NUMBER", 100, "122A Example Road", "N1 1AA")
	seed("PC-NEAR-POSTCODE-COLUMN", 100, "22A Example Road", "EN1 1AA")
	seed("PC-NEAR-POSTCODE-ADDRESS", 100, "22A Example Road, EN1 1AA", "")
	seed("UNRELATED", 100, "1 Other Street", "ZZ9 9ZZ")

	e.addExact(t, "100", "The Old Mill, 3  High St.")
	e.addPostcode(t, "n1 1aa", "22a")

	want := []string{
		"100/EXACT-PLAIN", "100/EXACT-PUNCTUATED", "100/EXACT-UPPER",
		"100/PC-COLUMN", "100/PC-COLUMN-LOWER-NOSPACE", "100/PC-IN-ADDRESS", "100/PC-SPLIT-NUMBER",
		"200/PC-OTHER-AUTHORITY",
	}
	for _, table := range []string{"applications", "application_locations"} {
		if got := e.hiddenNames(t, table); !slices.Equal(got, want) {
			t.Errorf("%s hidden after rules added = %v, want %v", table, got, want)
		}
	}
}

func TestHiddenFlag_RaceExistingRowUpsertedWhileARuleChangeIsMidReflag(t *testing.T) {
	e := newFlagEnv(t, true)
	e.upsert(t, flagApp("APP-1", 100, flagAddress, ""))
	ctx, cancel := context.WithTimeout(context.Background(), waitDeadline)
	defer cancel()

	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	holder := e.pid(t, tx)
	if _, err := tx.Exec(ctx, "LOCK TABLE address_hides IN EXCLUSIVE MODE"); err != nil {
		t.Fatalf("lock address_hides: %v", err)
	}

	changed := flagApp("APP-1", 100, flagAddress, "")
	changed.Description = "a changed planning application"
	changed.LastDifferent = changed.LastDifferent.Add(time.Hour)
	done := make(chan error, 1)
	go func() { done <- e.store.Upsert(ctx, changed) }()
	e.waitBlockedBy(t, holder)

	if _, err := tx.Exec(ctx, "INSERT INTO address_hides (authority_code, address, address_key) VALUES ('100', $1, address_key($1))", flagAddress); err != nil {
		t.Fatalf("rule insert while an upsert of the covered row waits: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit rule: %v", err)
	}
	e.wait(t, done, "Upsert of the existing row")

	e.wantFlags(t, "existing row upserted during a rule change", "APP-1", true)
}
