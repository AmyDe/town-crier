package tagging

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

type workTagsBody struct {
	Version int `json:"version"`
	Tags    []struct {
		Key   string `json:"key"`
		Label string `json:"label"`
	} `json:"tags"`
	Groups []struct {
		Key   string   `json:"key"`
		Label string   `json:"label"`
		Tags  []string `json:"tags"`
	} `json:"groups"`
}

func serveWorkTags(t *testing.T) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	Routes(mux, slog.New(slog.DiscardHandler))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/v1/work-tags", nil))
	return rec
}

func TestWorkTagsHandler_ReturnsVocabularyAndGroupsInOrder(t *testing.T) {
	t.Parallel()

	rec := serveWorkTags(t)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var body workTagsBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if body.Version != CurrentVersion {
		t.Errorf("version = %d, want %d", body.Version, CurrentVersion)
	}
	gotTags := make([]string, 0, len(body.Tags))
	for _, tag := range body.Tags {
		gotTags = append(gotTags, tag.Key)
		if tag.Label == "" {
			t.Errorf("tag %q has no label", tag.Key)
		}
	}
	wantTags := make([]string, 0, len(Tags()))
	for _, tag := range Tags() {
		wantTags = append(wantTags, tag.Key)
	}
	if !slices.Equal(gotTags, wantTags) {
		t.Errorf("tags = %v, want %v", gotTags, wantTags)
	}
	if len(body.Groups) != len(Groups()) {
		t.Fatalf("groups = %d, want %d", len(body.Groups), len(Groups()))
	}
	for i, g := range Groups() {
		got := body.Groups[i]
		if got.Key != g.Key || got.Label != g.Label || !slices.Equal(got.Tags, g.Tags) {
			t.Errorf("group %d = %+v, want %+v", i, got, g)
		}
	}
}

func TestWorkTagsHandler_IsCacheableForADay(t *testing.T) {
	t.Parallel()

	rec := serveWorkTags(t)
	if got := rec.Header().Get("Cache-Control"); got != "public, max-age=86400" {
		t.Errorf("Cache-Control = %q", got)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Errorf("Content-Type = %q", got)
	}
}
