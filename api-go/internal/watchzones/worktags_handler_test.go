package watchzones

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/AmyDe/town-crier/api-go/internal/profiles"
	"github.com/AmyDe/town-crier/api-go/internal/tagging"
)

type zoneTagsWire struct {
	WorkTags      []string `json:"workTags"`
	WorkTagGroups []string `json:"workTagGroups"`
}

func allTagKeys() []string {
	keys := make([]string, 0, len(tagging.Tags()))
	for _, tag := range tagging.Tags() {
		keys = append(keys, tag.Key)
	}
	return keys
}

func allGroupKeys() []string {
	keys := make([]string, 0, len(tagging.Groups()))
	for _, g := range tagging.Groups() {
		keys = append(keys, g.Key)
	}
	return keys
}

func errorCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var env apiErrorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode error envelope %q: %v", rec.Body.String(), err)
	}
	return env.Error
}

func createWithTags(t *testing.T, profile *profiles.UserProfile, tagsJSON string) (*httptest.ResponseRecorder, *fakeZoneStore) {
	t.Helper()
	store := &fakeZoneStore{}
	mux := newNearbyMux(t, nearbyDeps{
		store: store, profiles: &fakeProfileReader{profile: profile}, apps: &fakeAppFinder{}, unread: &fakeUnread{},
	})
	body := `{"name":"Tagged","latitude":51.5,"longitude":-0.12,"radiusMetres":1000` + tagsJSON + `}`
	return doReq(t, mux, http.MethodPost, "/v1/me/watch-zones", body), store
}

func TestCreate_WorkTags_UnknownTagIs400(t *testing.T) {
	t.Parallel()
	rec, store := createWithTags(t, proProfile(t), `,"workTags":["solar_pv","nope"]`)
	if rec.Code != http.StatusBadRequest || errorCode(t, rec) != "work_tag_invalid" {
		t.Fatalf("got %d %s, want 400 work_tag_invalid", rec.Code, rec.Body)
	}
	if store.saved != nil {
		t.Error("zone must not be saved")
	}
}

func TestCreate_WorkTags_UnknownGroupIs400(t *testing.T) {
	t.Parallel()
	rec, _ := createWithTags(t, proProfile(t), `,"workTagGroups":["nope"]`)
	if rec.Code != http.StatusBadRequest || errorCode(t, rec) != "work_tag_group_invalid" {
		t.Fatalf("got %d %s, want 400 work_tag_group_invalid", rec.Code, rec.Body)
	}
}

func TestCreate_WorkTags_ValidationRunsBeforeTierGate(t *testing.T) {
	t.Parallel()
	rec, _ := createWithTags(t, personalProfile(t), `,"workTags":["nope"]`)
	if rec.Code != http.StatusBadRequest || errorCode(t, rec) != "work_tag_invalid" {
		t.Fatalf("got %d %s, want 400 work_tag_invalid", rec.Code, rec.Body)
	}
}

func TestCreate_WorkTags_NonProTierIs403(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		profile func(*testing.T) *profiles.UserProfile
		fields  string
	}{
		{"personal tags", personalProfile, `,"workTags":["solar_pv"]`},
		{"personal groups", personalProfile, `,"workTagGroups":["renewables"]`},
		{"free tags", freeProfile, `,"workTags":["solar_pv"]`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rec, store := createWithTags(t, tc.profile(t), tc.fields)
			if rec.Code != http.StatusForbidden || errorCode(t, rec) != "work_tags_require_pro" {
				t.Fatalf("got %d %s, want 403 work_tags_require_pro", rec.Code, rec.Body)
			}
			if store.saved != nil {
				t.Error("zone must not be saved")
			}
		})
	}
}

func TestCreate_WorkTags_EmptyOrNullListsAreAllowedForNonPro(t *testing.T) {
	t.Parallel()
	rec, store := createWithTags(t, personalProfile(t), `,"workTags":null,"workTagGroups":[]`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("got %d %s, want 201", rec.Code, rec.Body)
	}
	if store.saved == nil || len(store.saved.WorkTags) != 0 || len(store.saved.WorkTagGroups) != 0 {
		t.Errorf("saved = %+v", store.saved)
	}
}

func TestCreate_WorkTags_NoLimitOnCount(t *testing.T) {
	t.Parallel()
	fields := `,"workTags":` + mustJSON(t, allTagKeys()) + `,"workTagGroups":` + mustJSON(t, allGroupKeys())
	rec, store := createWithTags(t, proProfile(t), fields)
	if rec.Code != http.StatusCreated {
		t.Fatalf("got %d %s, want 201", rec.Code, rec.Body)
	}
	if len(store.saved.WorkTags) != 32 || len(store.saved.WorkTagGroups) != 14 {
		t.Errorf("saved %d tags, %d groups, want 32 and 14", len(store.saved.WorkTags), len(store.saved.WorkTagGroups))
	}
}

func TestCreate_WorkTags_DuplicatesRemovedStoredAsSentAndReturned(t *testing.T) {
	t.Parallel()
	rec, store := createWithTags(t, proProfile(t),
		`,"workTags":["solar_pv","conservatory","solar_pv"],"workTagGroups":["renewables","renewables"]`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("got %d %s, want 201", rec.Code, rec.Body)
	}
	if want := []string{"conservatory", "solar_pv"}; !slices.Equal(store.saved.WorkTags, want) {
		t.Errorf("saved tags = %v, want %v", store.saved.WorkTags, want)
	}
	if want := []string{"renewables"}; !slices.Equal(store.saved.WorkTagGroups, want) {
		t.Errorf("saved groups = %v, want %v (never expanded)", store.saved.WorkTagGroups, want)
	}
	var got zoneTagsWire
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !slices.Equal(got.WorkTags, []string{"conservatory", "solar_pv"}) || !slices.Equal(got.WorkTagGroups, []string{"renewables"}) {
		t.Errorf("response = %+v", got)
	}
}

func TestCreate_WorkTags_ResponseAlwaysHasBothArrays(t *testing.T) {
	t.Parallel()
	rec, _ := createWithTags(t, freeProfile(t), ``)
	if rec.Code != http.StatusCreated {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `"workTags":[]`) || !strings.Contains(body, `"workTagGroups":[]`) {
		t.Errorf("body = %s", body)
	}
}

func patchMux(t *testing.T, z WatchZone, profile *profiles.UserProfile) (*http.ServeMux, *fakeZoneStore) {
	t.Helper()
	store := &fakeZoneStore{zones: []WatchZone{z}}
	mux := http.NewServeMux()
	Routes(mux, store, slog.New(slog.DiscardHandler), WithProfileReader(&fakeProfileReader{profile: profile}))
	return mux, store
}

func patchTags(t *testing.T, z WatchZone, profile *profiles.UserProfile, body string) (*httptest.ResponseRecorder, *fakeZoneStore) {
	t.Helper()
	mux, store := patchMux(t, z, profile)
	return doReq(t, mux, http.MethodPatch, "/v1/me/watch-zones/"+z.ID, body), store
}

func patchedTags(t *testing.T, rec *httptest.ResponseRecorder) zoneTagsWire {
	t.Helper()
	var got struct {
		Zone zoneTagsWire `json:"zone"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return got.Zone
}

func TestPatch_WorkTags_UnknownKeysAre400(t *testing.T) {
	t.Parallel()
	tests := []struct{ name, body, code string }{
		{"tag", `{"workTags":["nope"]}`, "work_tag_invalid"},
		{"group", `{"workTagGroups":["nope"]}`, "work_tag_group_invalid"},
		{"tag first when both bad", `{"workTags":["nope"],"workTagGroups":["nope"]}`, "work_tag_invalid"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rec, store := patchTags(t, testZone(t), personalProfile(t), tc.body)
			if rec.Code != http.StatusBadRequest || errorCode(t, rec) != tc.code {
				t.Fatalf("got %d %s, want 400 %s", rec.Code, rec.Body, tc.code)
			}
			if store.saved != nil {
				t.Error("zone must not be saved")
			}
		})
	}
}

func TestPatch_WorkTags_NonProTierIs403(t *testing.T) {
	t.Parallel()
	for _, body := range []string{`{"workTags":["solar_pv"]}`, `{"workTagGroups":["renewables"]}`} {
		rec, store := patchTags(t, testZone(t), personalProfile(t), body)
		if rec.Code != http.StatusForbidden || errorCode(t, rec) != "work_tags_require_pro" {
			t.Fatalf("%s: got %d %s, want 403 work_tags_require_pro", body, rec.Code, rec.Body)
		}
		if store.saved != nil {
			t.Error("zone must not be saved")
		}
	}
}

func TestPatch_WorkTags_NonProCanClearAndEditOtherFields(t *testing.T) {
	t.Parallel()
	z := testZone(t)
	z.WorkTags = []string{"solar_pv"}
	for _, body := range []string{`{"workTags":null}`, `{"workTagGroups":[]}`, `{"name":"Renamed"}`} {
		rec, _ := patchTags(t, z, personalProfile(t), body)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: got %d %s, want 200", body, rec.Code, rec.Body)
		}
	}
}

func TestPatch_WorkTags_ProSetsDeduplicatesAndNoLimit(t *testing.T) {
	t.Parallel()
	body := `{"workTags":` + mustJSON(t, append(allTagKeys(), "solar_pv")) + `,"workTagGroups":` + mustJSON(t, allGroupKeys()) + `}`
	rec, store := patchTags(t, testZone(t), proProfile(t), body)
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
	if len(store.saved.WorkTags) != 32 || len(store.saved.WorkTagGroups) != 14 {
		t.Errorf("saved %d tags, %d groups, want 32 and 14", len(store.saved.WorkTags), len(store.saved.WorkTagGroups))
	}
	got := patchedTags(t, rec)
	if len(got.WorkTags) != 32 || len(got.WorkTagGroups) != 14 {
		t.Errorf("response = %+v", got)
	}
}

func TestPatch_WorkTags_NullClears(t *testing.T) {
	t.Parallel()
	z := testZone(t)
	z.WorkTags = []string{"solar_pv"}
	z.WorkTagGroups = []string{"renewables"}
	rec, store := patchTags(t, z, proProfile(t), `{"workTags":null,"workTagGroups":null}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
	if len(store.saved.WorkTags) != 0 || len(store.saved.WorkTagGroups) != 0 {
		t.Errorf("saved = %+v", store.saved)
	}
	if body := rec.Body.String(); !strings.Contains(body, `"workTags":[]`) || !strings.Contains(body, `"workTagGroups":[]`) {
		t.Errorf("body = %s", body)
	}
}

func TestPatch_WorkTags_OmittedFieldIsUnchanged(t *testing.T) {
	t.Parallel()
	z := testZone(t)
	z.WorkTags = []string{"solar_pv"}
	z.WorkTagGroups = []string{"renewables"}
	rec, store := patchTags(t, z, proProfile(t), `{"workTags":["conservatory"]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
	if !slices.Equal(store.saved.WorkTags, []string{"conservatory"}) {
		t.Errorf("tags = %v", store.saved.WorkTags)
	}
	if !slices.Equal(store.saved.WorkTagGroups, []string{"renewables"}) {
		t.Errorf("omitted groups changed: %v", store.saved.WorkTagGroups)
	}
}

func TestPatch_WorkTags_NotAnArrayIs400(t *testing.T) {
	t.Parallel()
	rec, _ := patchTags(t, testZone(t), proProfile(t), `{"workTags":"solar_pv"}`)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("got %d %s, want 400", rec.Code, rec.Body)
	}
}

func TestPatch_WorkTags_NoProfileReaderWiredIs500(t *testing.T) {
	t.Parallel()
	z := testZone(t)
	mux := http.NewServeMux()
	Routes(mux, &fakeZoneStore{zones: []WatchZone{z}}, slog.New(slog.DiscardHandler))
	rec := doReq(t, mux, http.MethodPatch, "/v1/me/watch-zones/"+z.ID, `{"workTags":["solar_pv"]}`)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("got %d, want 500", rec.Code)
	}
}

func TestList_ReturnsWorkTagsAndGroups(t *testing.T) {
	t.Parallel()
	z := testZone(t)
	z.WorkTags = []string{"solar_pv"}
	store := &fakeZoneStore{zones: []WatchZone{z, testZoneNamed(t, "zone-2")}}
	rec := doReq(t, testMux(t, store), http.MethodGet, "/v1/me/watch-zones", "")
	var got struct {
		Zones []zoneTagsWire `json:"zones"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !slices.Equal(got.Zones[0].WorkTags, []string{"solar_pv"}) {
		t.Errorf("zone 0 = %+v", got.Zones[0])
	}
	if got.Zones[1].WorkTags == nil || got.Zones[1].WorkTagGroups == nil {
		t.Errorf("zone 1 must carry empty arrays, got %+v", got.Zones[1])
	}
}

func testZoneNamed(t *testing.T, id string) WatchZone {
	t.Helper()
	z := testZone(t)
	z.ID = id
	z.Name = id
	return z
}

func TestPatch_WorkTags_PersonalResendsStoredUnchanged_OK(t *testing.T) {
	t.Parallel()
	z := testZone(t)
	z.WorkTags = []string{"solar_pv"}
	z.WorkTagGroups = []string{"renewables"}
	rec, store := patchTags(t, z, personalProfile(t), `{"name":"Renamed","workTags":["solar_pv"],"workTagGroups":["renewables"]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d %s, want 200", rec.Code, rec.Body)
	}
	if store.saved.Name != "Renamed" {
		t.Errorf("name = %q, want Renamed", store.saved.Name)
	}
	if !slices.Equal(store.saved.WorkTags, []string{"solar_pv"}) || !slices.Equal(store.saved.WorkTagGroups, []string{"renewables"}) {
		t.Errorf("lists changed: %v %v", store.saved.WorkTags, store.saved.WorkTagGroups)
	}
}

func TestPatch_WorkTags_PersonalResendsReordered_OK(t *testing.T) {
	t.Parallel()
	z := testZone(t)
	z.WorkTags = []string{"conservatory", "solar_pv"}
	z.WorkTagGroups = []string{"builders", "renewables"}
	rec, store := patchTags(t, z, personalProfile(t),
		`{"workTags":["solar_pv","conservatory","solar_pv"],"workTagGroups":["renewables","builders","renewables"]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d %s, want 200", rec.Code, rec.Body)
	}
	if !slices.Equal(store.saved.WorkTags, []string{"conservatory", "solar_pv"}) || !slices.Equal(store.saved.WorkTagGroups, []string{"builders", "renewables"}) {
		t.Errorf("lists changed: %v %v", store.saved.WorkTags, store.saved.WorkTagGroups)
	}
}

func TestPatch_WorkTags_PersonalChangesStored_403(t *testing.T) {
	t.Parallel()
	z := testZone(t)
	z.WorkTags = []string{"solar_pv"}
	rec, store := patchTags(t, z, personalProfile(t), `{"workTags":["heat_pump"]}`)
	if rec.Code != http.StatusForbidden || errorCode(t, rec) != "work_tags_require_pro" {
		t.Fatalf("got %d %s, want 403 work_tags_require_pro", rec.Code, rec.Body)
	}
	if store.saved != nil {
		t.Error("zone must not be saved")
	}
}

func TestPatch_WorkTags_PersonalClears_OK(t *testing.T) {
	t.Parallel()
	z := testZone(t)
	z.WorkTags = []string{"solar_pv"}
	z.WorkTagGroups = []string{"renewables"}
	rec, store := patchTags(t, z, personalProfile(t), `{"workTags":[],"workTagGroups":[]}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("got %d %s, want 200", rec.Code, rec.Body)
	}
	if len(store.saved.WorkTags) != 0 || len(store.saved.WorkTagGroups) != 0 {
		t.Errorf("saved = %+v", store.saved)
	}
}
