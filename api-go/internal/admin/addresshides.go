package admin

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/addresshides"
	"github.com/AmyDe/town-crier/api-go/internal/httputil"
	"github.com/AmyDe/town-crier/api-go/internal/platform"
	"github.com/AmyDe/town-crier/api-go/internal/sharelink"
)

type addressHideStore interface {
	Preview(ctx context.Context, authorityCode, address string) ([]addresshides.Match, error)
	Add(ctx context.Context, authorityCode, address, note string) (addresshides.Hide, bool, error)
	List(ctx context.Context) ([]addresshides.Hide, error)
	Remove(ctx context.Context, id int64) (bool, error)
}

type authoritySlugResolver interface {
	SlugToAreaID(slug string) (int, bool)
}

type addressHideHandler struct {
	store    addressHideStore
	resolver authoritySlugResolver
	logger   *slog.Logger
}

type addressHideRequest struct {
	Authority string `json:"authority"`
	Address   string `json:"address"`
	Note      string `json:"note"`
}

type addressHide struct {
	ID            int64     `json:"id"`
	AuthorityCode string    `json:"authorityCode"`
	Address       string    `json:"address"`
	Note          string    `json:"note"`
	CreatedAt     time.Time `json:"createdAt"`
	MatchCount    int       `json:"matchCount"`
}

type addressHideMatch struct {
	PlanitName  string             `json:"planitName"`
	Address     string             `json:"address"`
	AppState    *string            `json:"appState"`
	StartDate   *platform.DateOnly `json:"startDate"`
	DecidedDate *platform.DateOnly `json:"decidedDate"`
	ShareURL    string             `json:"shareUrl"`
}

type addressHidePreview struct {
	AuthorityCode string             `json:"authorityCode"`
	Matches       []addressHideMatch `json:"matches"`
}

type addressHideAdded struct {
	Hide    addressHide        `json:"hide"`
	Matches []addressHideMatch `json:"matches"`
}

const noAddressMatches = "No applications match that address, so nothing was hidden."

// AddressHideRoutes registers the rules that leave an address off the public
// web pages, behind the shared admin key:
//
//   - GET /v1/admin/address-hides/preview?authority=<slug>&address=<text>
//     returns {"authorityCode", "matches"} and changes nothing.
//   - POST /v1/admin/address-hides takes {"authority", "address", "note"} and
//     returns {"hide", "matches"}: 201 for a new rule, 200 when the rule already
//     exists, 422 when no application matches, in which case nothing is stored.
//   - GET /v1/admin/address-hides returns every rule, newest first.
//   - DELETE /v1/admin/address-hides/{id} returns 204, or 404 for an unknown id.
//
// An unknown authority slug, an empty address or a non-integer id is 400.
func AddressHideRoutes(mux *http.ServeMux, adminKey string, store addressHideStore, resolver authoritySlugResolver, logger *slog.Logger) {
	h := &addressHideHandler{store: store, resolver: resolver, logger: logger}
	mux.HandleFunc("GET /v1/admin/address-hides/preview", requireAdminKey(adminKey, h.preview))
	mux.HandleFunc("POST /v1/admin/address-hides", requireAdminKey(adminKey, h.add))
	mux.HandleFunc("GET /v1/admin/address-hides", requireAdminKey(adminKey, h.list))
	mux.HandleFunc("DELETE /v1/admin/address-hides/{id}", requireAdminKey(adminKey, h.remove))
}

func (h *addressHideHandler) authorityCode(slug, address string) (string, bool) {
	areaID, ok := h.resolver.SlugToAreaID(slug)
	if !ok || strings.TrimSpace(address) == "" {
		return "", false
	}
	return strconv.Itoa(areaID), true
}

func (h *addressHideHandler) preview(w http.ResponseWriter, r *http.Request) {
	slug, address := r.URL.Query().Get("authority"), r.URL.Query().Get("address")
	code, ok := h.authorityCode(slug, address)
	if !ok {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	matches, err := h.store.Preview(r.Context(), code, address)
	if err != nil {
		failRequest(h.logger, w, r, "preview address hide", err)
		return
	}
	h.respond(w, r, http.StatusOK, addressHidePreview{AuthorityCode: code, Matches: toAddressHideMatches(slug, matches)})
}

func (h *addressHideHandler) add(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	var req addressHideRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	code, ok := h.authorityCode(req.Authority, req.Address)
	if !ok {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	// A rule that matches nothing is almost always a mistyped address, which
	// would leave the real one public.
	matches, err := h.store.Preview(r.Context(), code, req.Address)
	if err != nil {
		failRequest(h.logger, w, r, "preview address hide", err)
		return
	}
	if len(matches) == 0 {
		h.respond(w, r, http.StatusUnprocessableEntity, apiErrorResponse{Error: noAddressMatches})
		return
	}
	rule, created, err := h.store.Add(r.Context(), code, req.Address, req.Note)
	if err != nil {
		failRequest(h.logger, w, r, "add address hide", err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
		h.logger.InfoContext(r.Context(), "admin.address_hide_added",
			slog.Int64("id", rule.ID), slog.String("authorityCode", code), slog.Int("matches", len(matches)))
	}
	rule.MatchCount = len(matches)
	h.respond(w, r, status, addressHideAdded{Hide: toAddressHide(rule), Matches: toAddressHideMatches(req.Authority, matches)})
}

func (h *addressHideHandler) list(w http.ResponseWriter, r *http.Request) {
	rules, err := h.store.List(r.Context())
	if err != nil {
		failRequest(h.logger, w, r, "list address hides", err)
		return
	}
	out := make([]addressHide, 0, len(rules))
	for _, rule := range rules {
		out = append(out, toAddressHide(rule))
	}
	h.respond(w, r, http.StatusOK, out)
}

func (h *addressHideHandler) remove(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	removed, err := h.store.Remove(r.Context(), id)
	if err != nil {
		failRequest(h.logger, w, r, "remove address hide", err)
		return
	}
	if !removed {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	h.logger.InfoContext(r.Context(), "admin.address_hide_removed", slog.Int64("id", id))
	w.WriteHeader(http.StatusNoContent)
}

func (h *addressHideHandler) respond(w http.ResponseWriter, r *http.Request, status int, v any) {
	body, err := httputil.EncodeJSON(v)
	if err != nil {
		failRequest(h.logger, w, r, "encode address hide response", err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if _, err := w.Write(body); err != nil {
		h.logger.ErrorContext(r.Context(), "write admin response", "error", err)
	}
}

func toAddressHide(h addresshides.Hide) addressHide {
	return addressHide{
		ID: h.ID, AuthorityCode: h.AuthorityCode, Address: h.Address, Note: h.Note,
		CreatedAt: h.CreatedAt, MatchCount: h.MatchCount,
	}
}

func toAddressHideMatches(slug string, matches []addresshides.Match) []addressHideMatch {
	out := make([]addressHideMatch, 0, len(matches))
	for _, m := range matches {
		out = append(out, addressHideMatch{
			PlanitName:  m.PlanitName,
			Address:     m.Address,
			AppState:    m.AppState,
			StartDate:   platform.DateOnlyPtr(m.StartDate),
			DecidedDate: platform.DateOnlyPtr(m.DecidedDate),
			ShareURL:    sharelink.ApplicationURL(slug, m.PlanitName),
		})
	}
	return out
}
