//go:build integration

package applications

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AmyDe/town-crier/api-go/internal/platform/postgres/pgtest"
)

func seedHiddenAndVisibleSource(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	pgtest.Truncate(t, pool, "applications", "address_hides")
	lon, lat := pt(-0.1, 51.5)
	if _, err := pool.Exec(ctx, "INSERT INTO address_hides (authority_code, address, address_key) VALUES ('100', $1, address_key($1))", "22A Example Road, N1 1AA"); err != nil {
		t.Fatalf("seed rule: %v", err)
	}
	seedSource(t, pool,
		locRow{code: "100", name: "HIDDEN", uid: "u1", area: 1, lon: lon, lat: lat},
		locRow{code: "100", name: "VISIBLE", uid: "u2", area: 1, lon: lon, lat: lat},
	)
	if _, err := pool.Exec(ctx, "UPDATE applications SET address = '22A Example Road, N1 1AA' WHERE planit_name = 'HIDDEN'"); err != nil {
		t.Fatalf("set address: %v", err)
	}
}

func thinHidden(t *testing.T, pool *pgxpool.Pool, name string) bool {
	t.Helper()
	var hidden bool
	if err := pool.QueryRow(context.Background(), "SELECT hidden FROM application_locations WHERE planit_name = $1", name).Scan(&hidden); err != nil {
		t.Fatalf("read thin hidden for %s: %v", name, err)
	}
	return hidden
}

func TestApplicationLocationsLoad_CopiesHidden(t *testing.T) {
	pool := thinPool(t)
	seedHiddenAndVisibleSource(t, pool)

	if _, err := newTestLocations(t, pool).Load(context.Background()); err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if !thinHidden(t, pool, "HIDDEN") {
		t.Error("thin hidden for the covered row = false, want true")
	}
	if thinHidden(t, pool, "VISIBLE") {
		t.Error("thin hidden for the uncovered row = true, want false")
	}
}

func TestApplicationLocationsReconcile_RepairsWrongHidden(t *testing.T) {
	pool := thinPool(t)
	ctx := context.Background()
	seedHiddenAndVisibleSource(t, pool)
	l := newTestLocations(t, pool)
	if _, err := l.Load(ctx); err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	setThinSync(t, pool, true)
	if _, err := pool.Exec(ctx, "UPDATE application_locations SET hidden = NOT hidden"); err != nil {
		t.Fatalf("corrupt thin hidden: %v", err)
	}

	first, err := l.Reconcile(ctx, true)
	if err != nil {
		t.Fatalf("Reconcile() error = %v", err)
	}

	if first.Upserted != 2 {
		t.Errorf("Upserted = %d, want 2", first.Upserted)
	}
	if !thinHidden(t, pool, "HIDDEN") || thinHidden(t, pool, "VISIBLE") {
		t.Error("thin hidden not repaired to match applications")
	}
	second, err := l.Reconcile(ctx, true)
	if err != nil {
		t.Fatalf("second Reconcile() error = %v", err)
	}
	if second.Upserted != 0 {
		t.Errorf("second run Upserted = %d, want 0", second.Upserted)
	}
}
