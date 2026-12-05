//go:build integration

package applications

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"testing"
	"time"
)

type tagRow struct {
	tags     []string
	dwelling *int
	version  *int
	attempts int
	taggedAt *time.Time
}

func readTagRow(t *testing.T, s *PostgresStore, authority, name string) tagRow {
	t.Helper()
	var r tagRow
	err := s.db.QueryRow(context.Background(),
		`SELECT work_tags, dwelling_count::int, tag_version::int, tag_attempts::int, tagged_at
		 FROM applications WHERE authority_code = $1 AND planit_name = $2`, authority, name).
		Scan(&r.tags, &r.dwelling, &r.version, &r.attempts, &r.taggedAt)
	if err != nil {
		t.Fatalf("read tag columns: %v", err)
	}
	return r
}

func seedDated(t *testing.T, s *PostgresStore, name string, areaID int, start string) PlanningApplication {
	t.Helper()
	a := pgApp(name, areaID)
	d, err := time.Parse(time.DateOnly, start)
	if err != nil {
		t.Fatalf("parse date: %v", err)
	}
	a.StartDate = &d
	if err := s.Upsert(context.Background(), a); err != nil {
		t.Fatalf("Upsert %q: %v", name, err)
	}
	return a
}

func keyOf(a PlanningApplication) AppKey {
	return AppKey{UID: a.UID, AuthorityCode: strconv.Itoa(a.AreaID)}
}

func compareKeys(a, b AppKey) int {
	return cmp.Or(cmp.Compare(a.AuthorityCode, b.AuthorityCode), cmp.Compare(a.UID, b.UID))
}

func TestPostgresStore_Upsert_ResetsTagsWhenDescriptionChanges(t *testing.T) {
	s := newAppPGStore(t)
	ctx := context.Background()
	a := seedDated(t, s, "A/1", 10, "2026-12-01")
	if err := s.SaveTags(ctx, []TagResult{{Key: keyOf(a), Tags: []string{"solar_pv"}, Dwellings: 2, Version: 1}}); err != nil {
		t.Fatalf("SaveTags: %v", err)
	}
	if err := s.RecordTagFailure(ctx, []AppKey{keyOf(a)}); err != nil {
		t.Fatalf("RecordTagFailure: %v", err)
	}

	a.Description = "a different description"
	if err := s.Upsert(ctx, a); err != nil {
		t.Fatalf("Upsert: %v", err)
	}

	got := readTagRow(t, s, "10", "A/1")
	if got.tags != nil || got.dwelling != nil || got.version != nil || got.taggedAt != nil || got.attempts != 0 {
		t.Errorf("tag columns not reset: %+v", got)
	}
}

func TestPostgresStore_Upsert_KeepsTagsWhenDescriptionSame(t *testing.T) {
	s := newAppPGStore(t)
	ctx := context.Background()
	a := seedDated(t, s, "A/1", 10, "2026-12-01")
	if err := s.SaveTags(ctx, []TagResult{{Key: keyOf(a), Tags: []string{"solar_pv"}, Dwellings: 2, Version: 1}}); err != nil {
		t.Fatalf("SaveTags: %v", err)
	}
	if err := s.RecordTagFailure(ctx, []AppKey{keyOf(a)}); err != nil {
		t.Fatalf("RecordTagFailure: %v", err)
	}

	a.Address = "2 Other Street"
	if err := s.Upsert(ctx, a); err != nil {
		t.Fatalf("Upsert: %v", err)
	}

	got := readTagRow(t, s, "10", "A/1")
	if !slices.Equal(got.tags, []string{"solar_pv"}) || got.dwelling == nil || *got.dwelling != 2 ||
		got.version == nil || *got.version != 1 || got.taggedAt == nil || got.attempts != 1 {
		t.Errorf("tag columns changed: %+v", got)
	}
}

func TestPostgresStore_GetByUID_SelectsTags(t *testing.T) {
	s := newAppPGStore(t)
	ctx := context.Background()
	a := seedDated(t, s, "A/1", 10, "2026-12-01")
	untagged, _, err := s.GetByUID(ctx, a.UID, "10")
	if err != nil {
		t.Fatalf("GetByUID: %v", err)
	}
	if untagged.WorkTags != nil || untagged.DwellingCount != nil {
		t.Errorf("untagged = %v / %v, want nil", untagged.WorkTags, untagged.DwellingCount)
	}
	if err := s.SaveTags(ctx, []TagResult{{Key: keyOf(a), Tags: []string{"solar_pv", "other"}, Dwellings: 3, Version: 1}}); err != nil {
		t.Fatalf("SaveTags: %v", err)
	}
	got, _, err := s.GetByUID(ctx, a.UID, "10")
	if err != nil {
		t.Fatalf("GetByUID: %v", err)
	}
	if !slices.Equal(got.WorkTags, []string{"solar_pv", "other"}) || got.DwellingCount == nil || *got.DwellingCount != 3 {
		t.Errorf("tags = %v dwellings = %v", got.WorkTags, got.DwellingCount)
	}
	byName, _, err := s.GetByAuthorityAndName(ctx, "10", "A/1")
	if err != nil || !slices.Equal(byName.WorkTags, []string{"solar_pv", "other"}) {
		t.Errorf("GetByAuthorityAndName tags = %v, err %v", byName.WorkTags, err)
	}
}

func TestPostgresStore_UntaggedByKeys(t *testing.T) {
	s := newAppPGStore(t)
	ctx := context.Background()
	untagged := seedDated(t, s, "U/1", 10, "2026-12-01")
	old := seedDated(t, s, "O/1", 10, "2026-12-01")
	current := seedDated(t, s, "C/1", 10, "2026-12-01")
	exhausted := seedDated(t, s, "E/1", 10, "2026-12-01")
	sameUIDOtherAuthority := pgApp("U/1", 11)
	sameUIDOtherAuthority.UID = untagged.UID
	if err := s.Upsert(ctx, sameUIDOtherAuthority); err != nil {
		t.Fatalf("Upsert: %v", err)
	}
	notAsked := seedDated(t, s, "N/1", 10, "2026-12-01")

	if err := s.SaveTags(ctx, []TagResult{
		{Key: keyOf(old), Tags: []string{"other"}, Version: 1},
		{Key: keyOf(current), Tags: []string{"other"}, Version: 2},
	}); err != nil {
		t.Fatalf("SaveTags: %v", err)
	}
	for range 3 {
		if err := s.RecordTagFailure(ctx, []AppKey{keyOf(exhausted)}); err != nil {
			t.Fatalf("RecordTagFailure: %v", err)
		}
	}

	keys := []AppKey{keyOf(untagged), keyOf(old), keyOf(current), keyOf(exhausted)}
	got, err := s.UntaggedByKeys(ctx, keys, 2)
	if err != nil {
		t.Fatalf("UntaggedByKeys: %v", err)
	}
	var gotKeys []AppKey
	for _, c := range got {
		gotKeys = append(gotKeys, c.Key)
		if c.Description != "a planning application" {
			t.Errorf("Description = %q", c.Description)
		}
	}
	want := []AppKey{keyOf(untagged), keyOf(old)}
	slices.SortFunc(gotKeys, compareKeys)
	slices.SortFunc(want, compareKeys)
	if !slices.Equal(gotKeys, want) {
		t.Errorf("keys = %v, want %v (not asked: %v)", gotKeys, want, keyOf(notAsked))
	}
}

func TestPostgresStore_UntaggedRecent(t *testing.T) {
	s := newAppPGStore(t)
	ctx := context.Background()
	mid := seedDated(t, s, "M/1", 10, "2026-11-10")
	newest := seedDated(t, s, "N/1", 10, "2026-12-01")
	oldest := seedDated(t, s, "O/1", 10, "2026-10-20")
	outside := seedDated(t, s, "X/1", 10, "2026-09-01")
	current := seedDated(t, s, "C/1", 10, "2026-12-02")
	exhausted := seedDated(t, s, "E/1", 10, "2026-12-03")
	stale := seedDated(t, s, "S/1", 10, "2026-11-20")
	_ = outside

	if err := s.SaveTags(ctx, []TagResult{
		{Key: keyOf(current), Tags: []string{"other"}, Version: 2},
		{Key: keyOf(stale), Tags: []string{"other"}, Version: 1},
	}); err != nil {
		t.Fatalf("SaveTags: %v", err)
	}
	for range 3 {
		if err := s.RecordTagFailure(ctx, []AppKey{keyOf(exhausted)}); err != nil {
			t.Fatalf("RecordTagFailure: %v", err)
		}
	}

	since := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	got, err := s.UntaggedRecent(ctx, since, 10, 2)
	if err != nil {
		t.Fatalf("UntaggedRecent: %v", err)
	}
	var gotKeys []AppKey
	for _, c := range got {
		gotKeys = append(gotKeys, c.Key)
	}
	want := []AppKey{keyOf(newest), keyOf(stale), keyOf(mid), keyOf(oldest)}
	if !slices.Equal(gotKeys, want) {
		t.Errorf("keys = %v, want %v", gotKeys, want)
	}

	limited, err := s.UntaggedRecent(ctx, since, 2, 2)
	if err != nil || len(limited) != 2 {
		t.Errorf("limit 2: got %d rows, err %v", len(limited), err)
	}
}
