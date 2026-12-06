package tagging

import (
	"log/slog"
	"net/http"

	"github.com/AmyDe/town-crier/api-go/internal/httputil"
)

type workTagWire struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}

type workTagGroupWire struct {
	Key   string   `json:"key"`
	Label string   `json:"label"`
	Tags  []string `json:"tags"`
}

type workTagsWire struct {
	Version int                `json:"version"`
	Tags    []workTagWire      `json:"tags"`
	Groups  []workTagGroupWire `json:"groups"`
}

// Routes registers GET /v1/work-tags, which lists the tag vocabulary and the
// tag groups for clients. The response is public and static, so it carries a
// one-day cache lifetime.
func Routes(mux *http.ServeMux, logger *slog.Logger) {
	body, err := httputil.EncodeJSON(vocabularyWire())
	mux.HandleFunc("GET /v1/work-tags", func(w http.ResponseWriter, r *http.Request) {
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=86400")
		if _, werr := w.Write(body); werr != nil {
			logger.ErrorContext(r.Context(), "write work tags response", "error", werr)
		}
	})
}

func vocabularyWire() workTagsWire {
	tags := Tags()
	out := workTagsWire{
		Version: CurrentVersion,
		Tags:    make([]workTagWire, len(tags)),
		Groups:  make([]workTagGroupWire, 0, len(groups)),
	}
	for i, t := range tags {
		out.Tags[i] = workTagWire(t)
	}
	for _, g := range Groups() {
		out.Groups = append(out.Groups, workTagGroupWire(g))
	}
	return out
}
