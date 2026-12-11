package watchzones

import (
	"errors"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/applications"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
	"github.com/AmyDe/town-crier/api-go/internal/tagging"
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
		{"list group key in tags", listPath + "?tags=renewables", "work_tag_invalid"},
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
		{"group", "?groups=renewables", green},
		{"group matches its tags", "?tags=" + "solar_pv,heat_pump,ev_charging,battery_storage", green},
		{"tags and groups union without duplicates", "?groups=renewables&tags=loft_dormer,solar_pv", append(slices.Clone(green), "loft_dormer")},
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

	rec := doReq(t, mux, http.MethodGet, listPath+"?groups=renewables", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status: got %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	if !apps.boundaryZoneCalled || apps.boundaryCalled {
		t.Fatal("a tag filter on a custom-shape zone must use the sort-aware boundary finder")
	}
	if got := len(apps.lastBoundaryZoneQuery.Tags); got != 4 {
		t.Errorf("boundary tags: got %v, want the 4 renewables tags", apps.lastBoundaryZoneQuery.Tags)
	}
}

func TestClusters_WorkTagFilterReachesTheStore(t *testing.T) {
	t.Parallel()
	t.Run("circle", func(t *testing.T) {
		t.Parallel()
		apps := &fakeAppFinder{}
		mux := newNearbyMux(t, sortDeps(t, apps))

		rec := doReq(t, mux, http.MethodGet, clustersPath+"&tags=heat_pump&groups=renewables", "")

		if rec.Code != http.StatusOK {
			t.Fatalf("status: got %d, want 200; body=%s", rec.Code, rec.Body.String())
		}
		if got := apps.lastClusterQuery.Tags; len(got) != 4 {
			t.Errorf("tags: got %v, want the 4 renewables tags", got)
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

func lapsedProProfile(t *testing.T) *profiles.UserProfile {
	t.Helper()
	p := proProfile(t)
	expired := nearbyNow.Add(-24 * time.Hour)
	p.SubscriptionExpiry = &expired
	return p
}

func savedFilterZone(t *testing.T, custom bool, tags, groups []string) WatchZone {
	t.Helper()
	z := mustZone(t, "zone-1")
	if custom {
		z = mustCustomShapeZone(t)
	}
	z.WorkTags = tags
	z.WorkTagGroups = groups
	return z
}

func savedFilterDeps(apps *fakeAppFinder, zone WatchZone, profile *fakeProfileReader) nearbyDeps {
	return nearbyDeps{
		store:    &fakeZoneStore{zones: []WatchZone{zone}},
		apps:     apps,
		profiles: profile,
		unread:   &fakeUnread{},
	}
}

func TestApplications_SavedZoneFilterAppliesOnlyToPaidPro(t *testing.T) {
	t.Parallel()
	zoneTags := tagging.NormalizeTags(tagging.ExpandGroups([]string{"renewables"}))
	tiers := []struct {
		name    string
		profile func(*testing.T) *profiles.UserProfile
		active  bool
	}{
		{"free", freeProfile, false},
		{"personal", personalProfile, false},
		{"pro", proProfile, true},
		{"lapsed pro", lapsedProProfile, false},
	}
	for _, tier := range tiers {
		for _, custom := range []bool{false, true} {
			shape := "circle"
			if custom {
				shape = "custom"
			}
			t.Run(tier.name+"/"+shape+"/paramless", func(t *testing.T) {
				t.Parallel()
				apps := &fakeAppFinder{}
				zone := savedFilterZone(t, custom, nil, []string{"renewables"})
				mux := newNearbyMux(t, savedFilterDeps(apps, zone, &fakeProfileReader{profile: tier.profile(t)}))

				rec := doReq(t, mux, http.MethodGet, listPath, "")

				if rec.Code != http.StatusOK {
					t.Fatalf("status: got %d, want 200; body=%s", rec.Code, rec.Body.String())
				}
				switch {
				case tier.active && custom:
					if !apps.boundaryZoneCalled || apps.boundaryCalled {
						t.Fatal("active filter must use the sort-aware boundary finder")
					}
					q := apps.lastBoundaryZoneQuery
					if !slices.Equal(q.Tags, zoneTags) || q.Sort != applications.SortDistance || q.Limit != defaultNearbyLimit {
						t.Errorf("query: tags=%v sort=%v limit=%d", q.Tags, q.Sort, q.Limit)
					}
				case tier.active:
					if !apps.inZoneCalled || apps.called {
						t.Fatal("active filter must use the sort-aware finder")
					}
					if !slices.Equal(apps.lastTags, zoneTags) || apps.lastSort != applications.SortDistance || apps.lastLimit != defaultNearbyLimit {
						t.Errorf("query: tags=%v sort=%v limit=%d", apps.lastTags, apps.lastSort, apps.lastLimit)
					}
				case custom:
					if !apps.boundaryCalled || apps.boundaryZoneCalled {
						t.Error("inactive filter must keep the legacy boundary finder")
					}
				default:
					if !apps.called || apps.inZoneCalled || apps.lastTags != nil {
						t.Error("inactive filter must keep the legacy finder with no tags")
					}
				}
			})
			t.Run(tier.name+"/"+shape+"/clusters", func(t *testing.T) {
				t.Parallel()
				apps := &fakeAppFinder{}
				zone := savedFilterZone(t, custom, nil, []string{"renewables"})
				mux := newNearbyMux(t, savedFilterDeps(apps, zone, &fakeProfileReader{profile: tier.profile(t)}))

				rec := doReq(t, mux, http.MethodGet, clustersPath, "")

				if rec.Code != http.StatusOK {
					t.Fatalf("status: got %d, want 200; body=%s", rec.Code, rec.Body.String())
				}
				got := apps.lastClusterQuery.Tags
				if custom {
					got = apps.lastBoundaryClusterQuery.Tags
				}
				want := []string(nil)
				if tier.active {
					want = zoneTags
				}
				if !slices.Equal(got, want) {
					t.Errorf("cluster tags: got %v, want %v", got, want)
				}
			})
		}
	}
}

func TestApplications_SavedZoneFilterWithSortUsesDefaultSortedLimit(t *testing.T) {
	t.Parallel()
	apps := &fakeAppFinder{}
	zone := savedFilterZone(t, false, nil, []string{"renewables"})
	mux := newNearbyMux(t, savedFilterDeps(apps, zone, &fakeProfileReader{profile: proProfile(t)}))

	rec := doReq(t, mux, http.MethodGet, listPath+"?sort=newest", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status: got %d, want 200", rec.Code)
	}
	if apps.lastLimit != defaultSortedLimit {
		t.Errorf("limit: got %d, want %d", apps.lastLimit, defaultSortedLimit)
	}
	if want := tagging.NormalizeTags(tagging.ExpandGroups([]string{"renewables"})); !slices.Equal(apps.lastTags, want) {
		t.Errorf("tags: got %v, want %v", apps.lastTags, want)
	}
}

func TestApplications_SavedZoneFilterUnionsTagsAndGroups(t *testing.T) {
	t.Parallel()
	apps := &fakeAppFinder{}
	zone := savedFilterZone(t, false, []string{"loft_dormer"}, []string{"renewables"})
	mux := newNearbyMux(t, savedFilterDeps(apps, zone, &fakeProfileReader{profile: proProfile(t)}))

	doReq(t, mux, http.MethodGet, listPath, "")

	want := tagging.NormalizeTags(append(tagging.ExpandGroups([]string{"renewables"}), "loft_dormer"))
	if len(want) != 5 {
		t.Fatalf("fixture must union to 5 tags: %v", want)
	}
	if !slices.Equal(apps.lastTags, want) {
		t.Errorf("tags: got %v, want %v", apps.lastTags, want)
	}
}

func TestApplications_UnfilteredZoneNeverReadsTheProfile(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		groups []string
	}{
		{"no saved filter", nil},
		{"group outside the vocabulary", []string{"left_the_vocabulary"}},
	}
	for _, tc := range cases {
		for _, path := range []string{listPath, clustersPath} {
			t.Run(tc.name+" "+path, func(t *testing.T) {
				t.Parallel()
				apps := &fakeAppFinder{}
				reader := &fakeProfileReader{profile: proProfile(t)}
				zone := savedFilterZone(t, false, nil, tc.groups)
				mux := newNearbyMux(t, savedFilterDeps(apps, zone, reader))

				rec := doReq(t, mux, http.MethodGet, path, "")

				if rec.Code != http.StatusOK {
					t.Fatalf("status: got %d, want 200", rec.Code)
				}
				if got := reader.calls.Load(); got != 0 {
					t.Errorf("profile reads: got %d, want 0", got)
				}
				if apps.lastTags != nil || apps.lastClusterQuery.Tags != nil {
					t.Error("no tags expected")
				}
			})
		}
	}
}

func TestApplications_SavedZoneFilterIgnoresQueryTagsForPro(t *testing.T) {
	t.Parallel()
	apps := &fakeAppFinder{}
	zone := savedFilterZone(t, false, nil, []string{"renewables"})
	mux := newNearbyMux(t, savedFilterDeps(apps, zone, &fakeProfileReader{profile: proProfile(t)}))

	doReq(t, mux, http.MethodGet, listPath+"?tags=loft_dormer", "")

	want := tagging.NormalizeTags(tagging.ExpandGroups([]string{"renewables"}))
	if !slices.Equal(apps.lastTags, want) {
		t.Errorf("tags: got %v, want %v", apps.lastTags, want)
	}
}

func TestApplications_QueryTagsStillApplyWhenSavedFilterInactive(t *testing.T) {
	t.Parallel()
	apps := &fakeAppFinder{}
	zone := savedFilterZone(t, false, nil, []string{"renewables"})
	mux := newNearbyMux(t, savedFilterDeps(apps, zone, &fakeProfileReader{profile: freeProfile(t)}))

	doReq(t, mux, http.MethodGet, listPath+"?tags=loft_dormer", "")

	if !slices.Equal(apps.lastTags, []string{"loft_dormer"}) {
		t.Errorf("tags: got %v, want [loft_dormer]", apps.lastTags)
	}
}

func TestApplications_UnknownGroupOnSavedFilterZoneStill400(t *testing.T) {
	t.Parallel()
	for _, path := range []string{listPath + "?groups=nope", clustersPath + "&groups=nope"} {
		apps := &fakeAppFinder{}
		zone := savedFilterZone(t, false, nil, []string{"renewables"})
		mux := newNearbyMux(t, savedFilterDeps(apps, zone, &fakeProfileReader{profile: proProfile(t)}))

		rec := doReq(t, mux, http.MethodGet, path, "")

		if rec.Code != http.StatusBadRequest || errorCode(t, rec) != "work_tag_group_invalid" {
			t.Errorf("%s: got %d %q", path, rec.Code, errorCode(t, rec))
		}
	}
}

func TestApplications_ProfileReadErrorOnSavedFilterZoneIs500(t *testing.T) {
	t.Parallel()
	for _, path := range []string{listPath, clustersPath} {
		t.Run(path, func(t *testing.T) {
			t.Parallel()
			apps := &fakeAppFinder{}
			zone := savedFilterZone(t, false, nil, []string{"renewables"})
			mux := newNearbyMux(t, savedFilterDeps(apps, zone, &fakeProfileReader{err: errors.New("db down")}))

			rec := doReq(t, mux, http.MethodGet, path, "")

			if rec.Code != http.StatusInternalServerError {
				t.Fatalf("status: got %d, want 500", rec.Code)
			}
			if apps.called || apps.inZoneCalled || apps.clustersCalled {
				t.Error("a profile failure must not reach the store")
			}
		})
	}
}
