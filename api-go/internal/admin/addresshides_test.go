package admin

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/addresshides"
)

type addedHide struct{ authorityCode, address, note string }

type postcodeCall struct{ postcodeKey, numberKey, note string }

type fakeAddressHides struct {
	matches  []addresshides.Match
	rule     addresshides.Hide
	created  bool
	list     []addresshides.Hide
	removed  bool
	err      error
	previews []addedHide
	adds     []addedHide
	removes  []int64
	lists    int

	postcodePreviews []postcodeCall
	postcodeAdds     []postcodeCall
}

func (f *fakeAddressHides) Preview(_ context.Context, authorityCode, address string) ([]addresshides.Match, error) {
	f.previews = append(f.previews, addedHide{authorityCode: authorityCode, address: address})
	return f.matches, f.err
}

func (f *fakeAddressHides) Add(_ context.Context, authorityCode, address, note string) (addresshides.Hide, bool, error) {
	f.adds = append(f.adds, addedHide{authorityCode, address, note})
	return f.rule, f.created, f.err
}

func (f *fakeAddressHides) PreviewPostcode(_ context.Context, postcodeKey, numberKey string) ([]addresshides.Match, error) {
	f.postcodePreviews = append(f.postcodePreviews, postcodeCall{postcodeKey: postcodeKey, numberKey: numberKey})
	return f.matches, f.err
}

func (f *fakeAddressHides) AddPostcode(_ context.Context, postcodeKey, numberKey, note string) (addresshides.Hide, bool, error) {
	f.postcodeAdds = append(f.postcodeAdds, postcodeCall{postcodeKey, numberKey, note})
	return f.rule, f.created, f.err
}

func (f *fakeAddressHides) List(context.Context) ([]addresshides.Hide, error) {
	f.lists++
	return f.list, f.err
}

func (f *fakeAddressHides) Remove(_ context.Context, id int64) (bool, error) {
	f.removes = append(f.removes, id)
	return f.removed, f.err
}

func (f *fakeAddressHides) calls() int {
	return len(f.previews) + len(f.adds) + len(f.removes) + f.lists + len(f.postcodePreviews) + len(f.postcodeAdds)
}

type fakeSlugResolver map[string]int

func (f fakeSlugResolver) SlugToAreaID(slug string) (int, bool) {
	id, ok := f[slug]
	return id, ok
}

func (f fakeSlugResolver) SlugForAreaID(id int) (string, bool) {
	for slug, areaID := range f {
		if areaID == id {
			return slug, true
		}
	}
	return "", false
}

const (
	hidesPath   = "/v1/admin/address-hides"
	previewPath = hidesPath + "/preview?authority=testshire&address=12+Example+Road"
	hideBody    = `{"authority":"testshire","address":"12 Example Road","note":"privacy@ request"}`
)

func oneMatch() []addresshides.Match {
	state := "Undecided"
	start := time.Date(2026, 3, 2, 0, 0, 0, 0, time.UTC)
	return []addresshides.Match{{AuthorityCode: "100", PlanitName: "AB/12 3/FUL", Address: "12 Example Road", AppState: &state, StartDate: &start}}
}

func storedRule() addresshides.Hide {
	return addresshides.Hide{
		ID: 7, AuthorityCode: "100", Address: "12 Example Road", Note: "privacy@ request",
		CreatedAt: time.Date(2026, 5, 1, 9, 30, 0, 0, time.UTC),
	}
}

const matchJSON = `{"planitName":"AB/12 3/FUL","address":"12 Example Road","appState":"Undecided",` +
	`"startDate":"2026-03-02","decidedDate":null,` +
	`"shareUrl":"https://share.towncrierapp.uk/a/testshire/AB/12%203/FUL"}`

const ruleJSON = `{"id":7,"authorityCode":"100","address":"12 Example Road","postcode":null,"number":null,` +
	`"note":"privacy@ request",` +
	`"createdAt":"2026-05-01T09:30:00Z","matchCount":1}`

func serveHides(t *testing.T, store *fakeAddressHides, method, target, key, body string) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	AddressHideRoutes(mux, "k", store, fakeSlugResolver{"testshire": 100}, slog.New(slog.DiscardHandler))
	req := httptest.NewRequestWithContext(t.Context(), method, target, strings.NewReader(body))
	if key != "" {
		req.Header.Set(adminKeyHeader, key)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func assertJSONBody(t *testing.T, rec *httptest.ResponseRecorder, want string) {
	t.Helper()
	if got := rec.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Errorf("Content-Type = %q", got)
	}
	if got := rec.Body.String(); got != want {
		t.Errorf("body =\n%s\nwant\n%s", got, want)
	}
}

func TestAddressHides_PreviewReturnsMatchesWithShareURLs(t *testing.T) {
	t.Parallel()
	store := &fakeAddressHides{matches: oneMatch()}

	rec := serveHides(t, store, http.MethodGet, previewPath, "k", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	assertJSONBody(t, rec, `{"authorityCode":"100","postcode":null,"number":null,"matches":[`+matchJSON+`]}`)
	if want := []addedHide{{authorityCode: "100", address: "12 Example Road"}}; !slices.Equal(store.previews, want) {
		t.Errorf("previews = %v, want %v", store.previews, want)
	}
	if len(store.adds) != 0 {
		t.Errorf("adds = %v, want none", store.adds)
	}
}

func TestAddressHides_PreviewWithoutMatchesIsAnEmptyArray(t *testing.T) {
	t.Parallel()

	rec := serveHides(t, &fakeAddressHides{}, http.MethodGet, previewPath, "k", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	assertJSONBody(t, rec, `{"authorityCode":"100","postcode":null,"number":null,"matches":[]}`)
}

func TestAddressHides_PreviewRejectsBadQuery(t *testing.T) {
	t.Parallel()
	for _, query := range []string{
		"", "?authority=testshire", "?authority=testshire&address=", "?authority=testshire&address=+++",
		"?address=12+Example+Road", "?authority=nowhere&address=12+Example+Road",
	} {
		store := &fakeAddressHides{matches: oneMatch()}
		rec := serveHides(t, store, http.MethodGet, hidesPath+"/preview"+query, "k", "")
		if rec.Code != http.StatusBadRequest || store.calls() != 0 {
			t.Errorf("%q: status = %d store calls = %d", query, rec.Code, store.calls())
		}
	}
}

func TestAddressHides_AddStatusReflectsWhetherTheRuleIsNew(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		created bool
		want    int
	}{
		{"new rule", true, http.StatusCreated},
		{"existing rule", false, http.StatusOK},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			store := &fakeAddressHides{matches: oneMatch(), rule: storedRule(), created: tt.created}

			rec := serveHides(t, store, http.MethodPost, hidesPath, "k", hideBody)

			if rec.Code != tt.want {
				t.Fatalf("status = %d, want %d", rec.Code, tt.want)
			}
			assertJSONBody(t, rec, `{"hide":`+ruleJSON+`,"matches":[`+matchJSON+`]}`)
			if want := []addedHide{{"100", "12 Example Road", "privacy@ request"}}; !slices.Equal(store.adds, want) {
				t.Errorf("adds = %v, want %v", store.adds, want)
			}
		})
	}
}

func TestAddressHides_AddRejectsBadBody(t *testing.T) {
	t.Parallel()
	for _, body := range []string{
		"", "not json", `{}`, `{"authority":"testshire"}`, `{"authority":"testshire","address":"  "}`,
		`{"address":"12 Example Road"}`, `{"authority":"nowhere","address":"12 Example Road"}`,
		`{"authority":"testshire","address":"` + strings.Repeat("a", maxBodyBytes) + `"}`,
	} {
		store := &fakeAddressHides{matches: oneMatch()}
		rec := serveHides(t, store, http.MethodPost, hidesPath, "k", body)
		if rec.Code != http.StatusBadRequest || store.calls() != 0 {
			t.Errorf("%.60q: status = %d store calls = %d", body, rec.Code, store.calls())
		}
	}
}

func TestAddressHides_AddWithoutMatchesStoresNothing(t *testing.T) {
	t.Parallel()
	store := &fakeAddressHides{}

	rec := serveHides(t, store, http.MethodPost, hidesPath, "k", hideBody)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422", rec.Code)
	}
	assertJSONBody(t, rec, `{"error":"No applications match that address, so nothing was hidden.","message":null}`)
	if len(store.adds) != 0 {
		t.Errorf("adds = %v, want none", store.adds)
	}
}

func TestAddressHides_ListIsABareArray(t *testing.T) {
	t.Parallel()
	rule := storedRule()
	rule.MatchCount = 1
	older := addresshides.Hide{ID: 3, AuthorityCode: "200", Address: "14 Example Road", CreatedAt: rule.CreatedAt.Add(-time.Hour)}

	rec := serveHides(t, &fakeAddressHides{list: []addresshides.Hide{rule, older}}, http.MethodGet, hidesPath, "k", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	assertJSONBody(t, rec, `[`+ruleJSON+`,{"id":3,"authorityCode":"200","address":"14 Example Road","postcode":null,"number":null,"note":"",`+
		`"createdAt":"2026-05-01T08:30:00Z","matchCount":0}]`)

	empty := serveHides(t, &fakeAddressHides{}, http.MethodGet, hidesPath, "k", "")
	assertJSONBody(t, empty, `[]`)
}

func TestAddressHides_Remove(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, id string
		removed  bool
		want     int
		wantIDs  []int64
	}{
		{"found", "7", true, http.StatusNoContent, []int64{7}},
		{"unknown", "8", false, http.StatusNotFound, []int64{8}},
		{"not an integer", "seven", true, http.StatusBadRequest, nil},
		{"overflow", "99999999999999999999", true, http.StatusBadRequest, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			store := &fakeAddressHides{removed: tt.removed}

			rec := serveHides(t, store, http.MethodDelete, hidesPath+"/"+tt.id, "k", "")

			if rec.Code != tt.want || !slices.Equal(store.removes, tt.wantIDs) {
				t.Errorf("status = %d removes = %v, want %d %v", rec.Code, store.removes, tt.want, tt.wantIDs)
			}
			if rec.Body.Len() != 0 {
				t.Errorf("body = %q, want empty", rec.Body.String())
			}
		})
	}
}

var addressHideRequests = []struct{ method, target, body string }{
	{http.MethodGet, previewPath, ""},
	{http.MethodPost, hidesPath, hideBody},
	{http.MethodGet, hidesPath, ""},
	{http.MethodDelete, hidesPath + "/7", ""},
}

func TestAddressHides_RequireAdminKey(t *testing.T) {
	t.Parallel()
	for _, r := range addressHideRequests {
		for _, key := range []string{"", "wrong"} {
			store := &fakeAddressHides{matches: oneMatch(), removed: true}
			rec := serveHides(t, store, r.method, r.target, key, r.body)
			if rec.Code != http.StatusUnauthorized || store.calls() != 0 {
				t.Errorf("%s %s key %q: status = %d store calls = %d", r.method, r.target, key, rec.Code, store.calls())
			}
		}
	}
}

func TestAddressHides_StoreErrorIs500(t *testing.T) {
	t.Parallel()
	for _, r := range addressHideRequests {
		store := &fakeAddressHides{matches: oneMatch(), err: errors.New("db down")}
		rec := serveHides(t, store, r.method, r.target, "k", r.body)
		if rec.Code != http.StatusInternalServerError || rec.Body.Len() != 0 {
			t.Errorf("%s %s: status = %d body = %q", r.method, r.target, rec.Code, rec.Body.String())
		}
	}
}

func TestAddressHides_AddFailureAfterPreviewIs500(t *testing.T) {
	t.Parallel()
	store := &failingAdd{fakeAddressHides{matches: oneMatch()}}
	mux := http.NewServeMux()
	AddressHideRoutes(mux, "k", store, fakeSlugResolver{"testshire": 100}, slog.New(slog.DiscardHandler))
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, hidesPath, strings.NewReader(hideBody))
	req.Header.Set(adminKeyHeader, "k")
	rec := httptest.NewRecorder()

	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError || json.Valid(rec.Body.Bytes()) {
		t.Errorf("status = %d body = %q", rec.Code, rec.Body.String())
	}
}

type failingAdd struct{ fakeAddressHides }

func (f *failingAdd) Add(context.Context, string, string, string) (addresshides.Hide, bool, error) {
	return addresshides.Hide{}, false, errors.New("db down")
}

const postcodeRuleJSON = `{"id":8,"authorityCode":null,"address":null,"postcode":"AB1 2CD","number":"22a",` +
	`"note":"","createdAt":"2026-05-01T09:30:00Z","matchCount":0}`

func postcodeRule() addresshides.Hide {
	return addresshides.Hide{
		ID: 8, PostcodeKey: "ab1 2cd", NumberKey: "22a",
		CreatedAt: time.Date(2026, 5, 1, 9, 30, 0, 0, time.UTC),
	}
}

func TestAddressHides_PostcodePreviewNormalisesAndReturnsMatches(t *testing.T) {
	t.Parallel()
	store := &fakeAddressHides{matches: oneMatch()}

	rec := serveHides(t, store, http.MethodGet, hidesPath+"/preview?postcode=ab12cd&number=22A", "k", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	assertJSONBody(t, rec, `{"authorityCode":null,"postcode":"AB1 2CD","number":"22a","matches":[`+matchJSON+`]}`)
	if want := []postcodeCall{{postcodeKey: "ab1 2cd", numberKey: "22a"}}; !slices.Equal(store.postcodePreviews, want) {
		t.Errorf("postcode previews = %v, want %v", store.postcodePreviews, want)
	}
}

func TestAddressHides_PostcodeAddStoresARuleThatMatchesNothing(t *testing.T) {
	t.Parallel()
	store := &fakeAddressHides{rule: postcodeRule(), created: true}

	rec := serveHides(t, store, http.MethodPost, hidesPath, "k", `{"postcode":"AB1 2CD","number":"22A"}`)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201", rec.Code)
	}
	assertJSONBody(t, rec, `{"hide":`+postcodeRuleJSON+`,"matches":[]}`)
	if want := []postcodeCall{{"ab1 2cd", "22a", ""}}; !slices.Equal(store.postcodeAdds, want) {
		t.Errorf("postcode adds = %v, want %v", store.postcodeAdds, want)
	}
}

func TestAddressHides_PostcodeAddExistingRuleIs200(t *testing.T) {
	t.Parallel()
	store := &fakeAddressHides{rule: postcodeRule(), created: false}

	rec := serveHides(t, store, http.MethodPost, hidesPath, "k", `{"postcode":"AB1 2CD","number":"22a","note":"x"}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
}

func TestAddressHides_PostcodeRulesRejectBadInput(t *testing.T) {
	t.Parallel()
	posts := []string{
		`{"postcode":"nope","number":"22"}`,
		`{"postcode":"AB1 2CD","number":"22-24"}`,
		`{"postcode":"AB1 2CD"}`,
		`{"number":"22"}`,
		`{"postcode":"AB1 2CD","number":"22","authority":"testshire","address":"12 Example Road"}`,
		`{"postcode":"AB1 2CD","number":"22","address":"12 Example Road"}`,
		`{"authority":"testshire","address":"12 Example Road","number":"22"}`,
	}
	for _, body := range posts {
		store := &fakeAddressHides{matches: oneMatch()}
		rec := serveHides(t, store, http.MethodPost, hidesPath, "k", body)
		if rec.Code != http.StatusBadRequest || store.calls() != 0 {
			t.Errorf("POST %s: status = %d store calls = %d", body, rec.Code, store.calls())
		}
	}
	gets := []string{
		"?postcode=nope&number=22", "?postcode=AB1+2CD&number=x", "?postcode=AB1+2CD", "?number=22",
		"?postcode=AB1+2CD&number=22&authority=testshire&address=12+Example+Road",
		"?postcode=AB1+2CD&number=22&authority=testshire",
	}
	for _, query := range gets {
		store := &fakeAddressHides{matches: oneMatch()}
		rec := serveHides(t, store, http.MethodGet, hidesPath+"/preview"+query, "k", "")
		if rec.Code != http.StatusBadRequest || store.calls() != 0 {
			t.Errorf("GET %s: status = %d store calls = %d", query, rec.Code, store.calls())
		}
	}
}

func TestAddressHides_PostcodeMatchesLinkToTheirOwnAuthority(t *testing.T) {
	t.Parallel()
	store := &fakeAddressHides{matches: oneMatch()}

	rec := serveHides(t, store, http.MethodGet, hidesPath+"/preview?postcode=AB1+2CD&number=12", "k", "")

	if !strings.Contains(rec.Body.String(), `/a/testshire/AB/12%203/FUL`) {
		t.Errorf("body = %s, want a share URL on the match's own authority", rec.Body.String())
	}
}
