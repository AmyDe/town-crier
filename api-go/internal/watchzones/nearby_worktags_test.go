package watchzones

import (
	"net/http"
	"slices"
	"testing"
)

const (
	listPath     = "/v1/me/watch-zones/zone-1/applications"
	clustersPath = "/v1/me/watch-zones/zone-1/applications/clusters?bbox=-0.2,51.4,-0.05,51.6&zoom=12"
)

func TestApplications_RejectsUnknownWorkTagKeys(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		path     string
		wantCode string
	}{
		{"list unknown tag", listPath + "?tags=solar_pv,nope", "work_tag_invalid"},
		{"list unknown group", listPath + "?groups=nope", "work_tag_group_invalid"},
		{"list group key in tags", listPath + "?tags=green_energy", "work_tag_invalid"},
		{"clusters unknown tag", clustersPath + "&tags=nope", "work_tag_invalid"},
		{"clusters unknown group", clustersPath + "&groups=nope", "work_tag_group_invalid"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			apps := &fakeAppFinder{}
			mux := newNearbyMux(t, sortDeps(t, apps))

			rec := doReq(t, mux, http.MethodGet, tc.path, "")

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status: got %d, want 400; body=%s", rec.Code, rec.Body.String())
			}
			if got := errorCode(t, rec); got != tc.wantCode {
				t.Errorf("error code: got %q, want %q", got, tc.wantCode)
			}
			if apps.called || apps.inZoneCalled || apps.clustersCalled {
				t.Error("an invalid tag filter must not reach the store")
			}
		})
	}
}

func TestApplications_WorkTagFilterReachesTheStore(t *testing.T) {
	t.Parallel()
	green := []string{"solar_pv", "heat_pump", "ev_charging", "battery_storage"}
	cases := []struct {
		name  string
		query string
		want  []string
	}{
		{"tags", "?tags=heat_pump,solar_pv", []string{"solar_pv", "heat_pump"}},
		{"group", "?groups=green_energy", green},
		{"group matches its tags", "?tags=" + "solar_pv,heat_pump,ev_charging,battery_storage", green},
		{"tags and groups union without duplicates", "?groups=green_energy&tags=loft_dormer,solar_pv", append(slices.Clone(green), "loft_dormer")},
		{"empty values ignored", "?tags=solar_pv,,heat_pump,", []string{"solar_pv", "heat_pump"}},
		{"empty parameter is no filter", "?tags=&groups=", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			apps := &fakeAppFinder{}
			mux := newNearbyMux(t, sortDeps(t, apps))

			rec := doReq(t, mux, http.MethodGet, listPath+tc.query, "")

			if rec.Code != http.StatusOK {
				t.Fatalf("status: got %d, want 200; body=%s", rec.Code, rec.Body.String())
			}
			if tc.want != nil && !apps.inZoneCalled {
				t.Fatal("a tag filter must use the sort-aware finder")
			}
			if len(apps.lastTags) != len(tc.want) || (len(tc.want) > 0 && !slices.Equal(sortedCopy(apps.lastTags), sortedCopy(tc.want))) {
				t.Errorf("tags: got %v, want %v", apps.lastTags, tc.want)
			}
		})
	}
}

func sortedCopy(s []string) []string {
	c := slices.Clone(s)
	slices.Sort(c)
	return c
}

func TestApplications_WithoutWorkTagsKeepsTheLegacyPath(t *testing.T) {
	t.Parallel()
	apps := &fakeAppFinder{}
	mux := newNearbyMux(t, sortDeps(t, apps))

	rec := doReq(t, mux, http.MethodGet, listPath, "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status: got %d, want 200", rec.Code)
	}
	if !apps.called || apps.inZoneCalled {
		t.Error("a request without tags must keep using the legacy finder")
	}
}

func TestApplications_CustomShapeZoneWorkTagFilterReachesTheBoundaryFinder(t *testing.T) {
	t.Parallel()
	apps := &fakeAppFinder{}
	d := sortDeps(t, apps)
	d.store = &fakeZoneStore{zones: []WatchZone{mustCustomShapeZone(t)}}
	mux := newNearbyMux(t, d)

	rec := doReq(t, mux, http.MethodGet, listPath+"?groups=green_energy", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status: got %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	if !apps.boundaryZoneCalled || apps.boundaryCalled {
		t.Fatal("a tag filter on a custom-shape zone must use the sort-aware boundary finder")
	}
	if got := len(apps.lastBoundaryZoneQuery.Tags); got != 4 {
		t.Errorf("boundary tags: got %v, want the 4 green_energy tags", apps.lastBoundaryZoneQuery.Tags)
	}
}

func TestClusters_WorkTagFilterReachesTheStore(t *testing.T) {
	t.Parallel()
	t.Run("circle", func(t *testing.T) {
		t.Parallel()
		apps := &fakeAppFinder{}
		mux := newNearbyMux(t, sortDeps(t, apps))

		rec := doReq(t, mux, http.MethodGet, clustersPath+"&tags=heat_pump&groups=green_energy", "")

		if rec.Code != http.StatusOK {
			t.Fatalf("status: got %d, want 200; body=%s", rec.Code, rec.Body.String())
		}
		if got := apps.lastClusterQuery.Tags; len(got) != 4 {
			t.Errorf("tags: got %v, want the 4 green_energy tags", got)
		}
	})
	t.Run("boundary", func(t *testing.T) {
		t.Parallel()
		apps := &fakeAppFinder{}
		d := sortDeps(t, apps)
		d.store = &fakeZoneStore{zones: []WatchZone{mustCustomShapeZone(t)}}
		mux := newNearbyMux(t, d)

		rec := doReq(t, mux, http.MethodGet, clustersPath+"&tags=solar_pv", "")

		if rec.Code != http.StatusOK {
			t.Fatalf("status: got %d, want 200; body=%s", rec.Code, rec.Body.String())
		}
		if got := apps.lastBoundaryClusterQuery.Tags; !slices.Equal(got, []string{"solar_pv"}) {
			t.Errorf("tags: got %v, want [solar_pv]", got)
		}
	})
	t.Run("no tags", func(t *testing.T) {
		t.Parallel()
		apps := &fakeAppFinder{}
		mux := newNearbyMux(t, sortDeps(t, apps))

		doReq(t, mux, http.MethodGet, clustersPath, "")

		if apps.lastClusterQuery.Tags != nil {
			t.Errorf("tags: got %v, want nil", apps.lastClusterQuery.Tags)
		}
	})
}
