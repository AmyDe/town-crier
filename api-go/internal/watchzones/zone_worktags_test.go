package watchzones

import (
	"slices"
	"testing"
	"time"
)

func tagZone(t *testing.T) WatchZone {
	t.Helper()
	z, err := NewWatchZone("z1", "u1", "Home", 51.5, -0.12, 500, time.Unix(0, 0), true, true)
	if err != nil {
		t.Fatalf("NewWatchZone: %v", err)
	}
	z.WorkTags = []string{"conservatory"}
	z.WorkTagGroups = []string{"green_energy"}
	return z
}

func TestWithUpdates_PreservesWorkTagsWhenOmitted(t *testing.T) {
	t.Parallel()

	name := "Renamed"
	got, err := tagZone(t).WithUpdates(ZoneUpdate{Name: &name})
	if err != nil {
		t.Fatalf("WithUpdates: %v", err)
	}
	if !slices.Equal(got.WorkTags, []string{"conservatory"}) || !slices.Equal(got.WorkTagGroups, []string{"green_energy"}) {
		t.Errorf("tags = %v, groups = %v", got.WorkTags, got.WorkTagGroups)
	}
}

func TestWithUpdates_ReplacesAndClearsWorkTags(t *testing.T) {
	t.Parallel()

	tags := []string{"solar_pv", "solar_pv"}
	groups := []string{}
	got, err := tagZone(t).WithUpdates(ZoneUpdate{WorkTags: &tags, WorkTagGroups: &groups})
	if err != nil {
		t.Fatalf("WithUpdates: %v", err)
	}
	if !slices.Equal(got.WorkTags, []string{"solar_pv"}) {
		t.Errorf("WorkTags = %v, want [solar_pv]", got.WorkTags)
	}
	if len(got.WorkTagGroups) != 0 {
		t.Errorf("WorkTagGroups = %v, want empty", got.WorkTagGroups)
	}
}

func TestWithBoundary_PreservesWorkTags(t *testing.T) {
	t.Parallel()

	got, err := tagZone(t).WithBoundary([]Coordinate{
		{Longitude: -0.12, Latitude: 51.5}, {Longitude: -0.11, Latitude: 51.5}, {Longitude: -0.11, Latitude: 51.51},
	})
	if err != nil {
		t.Fatalf("WithBoundary: %v", err)
	}
	if !slices.Equal(got.WorkTags, []string{"conservatory"}) || !slices.Equal(got.WorkTagGroups, []string{"green_energy"}) {
		t.Errorf("tags = %v, groups = %v", got.WorkTags, got.WorkTagGroups)
	}
}

func TestWatchZone_EffectiveWorkTags(t *testing.T) {
	t.Parallel()

	z := tagZone(t)
	got := z.EffectiveWorkTags()
	for _, want := range []string{"conservatory", "solar_pv", "heat_pump", "ev_charging", "battery_storage"} {
		if !slices.Contains(got, want) {
			t.Errorf("EffectiveWorkTags() = %v, missing %q", got, want)
		}
	}
	z.WorkTagGroups = []string{"removed_group"}
	z.WorkTags = nil
	if got := z.EffectiveWorkTags(); len(got) != 0 {
		t.Errorf("unknown group must expand to nothing, got %v", got)
	}
}
