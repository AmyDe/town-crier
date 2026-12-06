//go:build integration

package addresshides_test

import (
	"context"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AmyDe/town-crier/api-go/internal/addresshides"
	"github.com/AmyDe/town-crier/api-go/internal/applications"
	"github.com/AmyDe/town-crier/api-go/internal/platform/postgres/pgtest"
)

const millAddress = "The Old Mill, 3  High St."

func newStore(t *testing.T) (*addresshides.PostgresStore, *pgxpool.Pool) {
	t.Helper()
	pool := pgtest.New(t)
	pgtest.Truncate(t, pool, "applications", "address_hides")
	return addresshides.NewPostgresStore(pool), pool
}

func seed(t *testing.T, pool *pgxpool.Pool, areaID int, name, address string, start, decided *time.Time) {
	t.Helper()
	state := "Undecided"
	err := applications.NewPostgresStore(pool).Upsert(context.Background(), applications.PlanningApplication{
		Name:          name,
		UID:           "uid-" + strconv.Itoa(areaID) + "-" + name,
		AreaName:      "Testshire",
		AreaID:        areaID,
		Address:       address,
		Description:   "a planning application",
		AppState:      &state,
		StartDate:     start,
		DecidedDate:   decided,
		LastDifferent: time.Date(2026, 6, 26, 12, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("seed %s: %v", name, err)
	}
}

func day(year int, month time.Month, d int) *time.Time {
	v := time.Date(year, month, d, 0, 0, 0, 0, time.UTC)
	return &v
}

func matchNames(matches []addresshides.Match) []string {
	names := make([]string, 0, len(matches))
	for _, m := range matches {
		names = append(names, m.PlanitName)
	}
	return names
}

func TestPostgresStore_AddressKeyNormalises(t *testing.T) {
	_, pool := newStore(t)

	tests := []struct {
		name, a, b string
		same       bool
	}{
		{"case, punctuation and spacing", millAddress, "the old mill 3 high st", true},
		{"leading and trailing noise", "  (12 Example Road)  ", "12 example road", true},
		{"line breaks", "12 Example Road\r\nTestville", "12 Example Road, Testville", true},
		{"different house number", "12 Example Road", "1 Example Road", false},
		{"prefix only", "12 Example Road", "12 Example Road Testville", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var same bool
			if err := pool.QueryRow(context.Background(),
				"SELECT address_key($1) = address_key($2)", tt.a, tt.b).Scan(&same); err != nil {
				t.Fatalf("address_key: %v", err)
			}
			if same != tt.same {
				t.Errorf("address_key(%q) = address_key(%q) is %v, want %v", tt.a, tt.b, same, tt.same)
			}
		})
	}
}

func TestPostgresStore_Preview(t *testing.T) {
	store, pool := newStore(t)
	ctx := context.Background()
	seed(t, pool, 100, "OLDER", "the old mill 3 high st", day(2024, 1, 15), nil)
	seed(t, pool, 100, "DECIDED", millAddress, day(2023, 1, 1), day(2026, 2, 1))
	seed(t, pool, 100, "NEIGHBOUR", "The Old Mill, 4 High St.", day(2026, 3, 1), nil)
	seed(t, pool, 200, "ELSEWHERE", millAddress, day(2026, 3, 1), nil)
	seed(t, pool, 100, "NO-ADDRESS", "", day(2026, 3, 1), nil)

	got, err := store.Preview(ctx, "100", "THE OLD MILL - 3 High St")
	if err != nil {
		t.Fatalf("Preview: %v", err)
	}
	if names := matchNames(got); !slices.Equal(names, []string{"DECIDED", "OLDER"}) {
		t.Fatalf("names = %v, want [DECIDED OLDER]", names)
	}
	first := got[0]
	if first.Address != millAddress || first.AppState == nil || *first.AppState != "Undecided" {
		t.Errorf("match = %+v", first)
	}
	if first.StartDate == nil || !first.StartDate.Equal(*day(2023, 1, 1)) ||
		first.DecidedDate == nil || !first.DecidedDate.Equal(*day(2026, 2, 1)) {
		t.Errorf("dates = %v / %v", first.StartDate, first.DecidedDate)
	}

	blank, err := store.Preview(ctx, "100", "?!,.")
	if err != nil {
		t.Fatalf("Preview punctuation: %v", err)
	}
	if len(blank) != 0 {
		t.Errorf("punctuation-only address matched %v, want nothing", matchNames(blank))
	}
}

func TestPostgresStore_AddNewAndDuplicate(t *testing.T) {
	store, _ := newStore(t)
	ctx := context.Background()

	created, isNew, err := store.Add(ctx, "100", millAddress, "first note")
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	if !isNew || created.ID == 0 || created.AuthorityCode != "100" || created.Address != millAddress ||
		created.Note != "first note" || created.CreatedAt.IsZero() {
		t.Fatalf("created = %+v, isNew = %v", created, isNew)
	}

	again, isNew, err := store.Add(ctx, "100", "the old mill 3 high st", "second note")
	if err != nil {
		t.Fatalf("Add duplicate: %v", err)
	}
	if isNew || again.ID != created.ID || again.Address != millAddress || again.Note != "first note" ||
		!again.CreatedAt.Equal(created.CreatedAt) {
		t.Errorf("duplicate = %+v, isNew = %v, want the stored rule %+v", again, isNew, created)
	}

	other, isNew, err := store.Add(ctx, "200", millAddress, "")
	if err != nil {
		t.Fatalf("Add in another authority: %v", err)
	}
	if !isNew || other.ID == created.ID {
		t.Errorf("other authority = %+v, isNew = %v, want a separate rule", other, isNew)
	}
}

func TestPostgresStore_ListNewestFirstWithMatchCounts(t *testing.T) {
	store, pool := newStore(t)
	ctx := context.Background()

	empty, err := store.List(ctx)
	if err != nil {
		t.Fatalf("List empty: %v", err)
	}
	if empty == nil || len(empty) != 0 {
		t.Fatalf("empty list = %#v, want a non-nil empty slice", empty)
	}

	seed(t, pool, 100, "A", millAddress, nil, nil)
	seed(t, pool, 100, "B", "the old mill 3 high st", nil, nil)
	seed(t, pool, 200, "C", millAddress, nil, nil)
	first, _, err := store.Add(ctx, "100", millAddress, "n")
	if err != nil {
		t.Fatalf("Add first: %v", err)
	}
	second, _, err := store.Add(ctx, "100", "12 Example Road", "")
	if err != nil {
		t.Fatalf("Add second: %v", err)
	}

	got, err := store.List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got) != 2 || got[0].ID != second.ID || got[1].ID != first.ID {
		t.Fatalf("list = %+v, want newest first", got)
	}
	if got[0].MatchCount != 0 || got[1].MatchCount != 2 {
		t.Errorf("match counts = %d, %d, want 0, 2", got[0].MatchCount, got[1].MatchCount)
	}
	if got[1].AuthorityCode != "100" || got[1].Address != millAddress || got[1].Note != "n" || got[1].CreatedAt.IsZero() {
		t.Errorf("rule = %+v", got[1])
	}
}

func TestPostgresStore_RemoveFoundAndNotFound(t *testing.T) {
	store, _ := newStore(t)
	ctx := context.Background()
	rule, _, err := store.Add(ctx, "100", millAddress, "")
	if err != nil {
		t.Fatalf("Add: %v", err)
	}

	removed, err := store.Remove(ctx, rule.ID)
	if err != nil || !removed {
		t.Fatalf("Remove = %v, %v, want true", removed, err)
	}
	removed, err = store.Remove(ctx, rule.ID)
	if err != nil || removed {
		t.Fatalf("second Remove = %v, %v, want false", removed, err)
	}
	hidden, err := store.Hidden(ctx, "100", millAddress, "")
	if err != nil || hidden {
		t.Errorf("Hidden after Remove = %v, %v, want false", hidden, err)
	}
}

func TestPostgresStore_HiddenIsScopedToAuthorityAndExactAddress(t *testing.T) {
	store, _ := newStore(t)
	ctx := context.Background()
	if _, _, err := store.Add(ctx, "100", millAddress, ""); err != nil {
		t.Fatalf("Add: %v", err)
	}

	tests := []struct {
		name, authority, address string
		want                     bool
	}{
		{"as entered", "100", millAddress, true},
		{"differently punctuated", "100", "the old mill 3 high st", true},
		{"same address in another authority", "200", millAddress, false},
		{"neighbour", "100", "The Old Mill, 4 High St.", false},
		{"longer address", "100", millAddress + " Testville", false},
		{"empty address", "100", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := store.Hidden(ctx, tt.authority, tt.address, "")
			if err != nil {
				t.Fatalf("Hidden: %v", err)
			}
			if got != tt.want {
				t.Errorf("Hidden(%q, %q) = %v, want %v", tt.authority, tt.address, got, tt.want)
			}
		})
	}
}
