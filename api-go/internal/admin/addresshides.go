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
	PreviewPostcode(ctx context.Context, postcodeKey, numberKey string) ([]addresshides.Match, error)
	AddPostcode(ctx context.Context, postcodeKey, numberKey, note string) (addresshides.Hide, bool, error)
	List(ctx context.Context) ([]addresshides.Hide, error)
	Remove(ctx context.Context, id int64) (bool, error)
}

type authoritySlugResolver interface {
	SlugToAreaID(slug string) (int, bool)
	SlugForAreaID(id int) (string, bool)
}

type addressHideHandler struct {
	store    addressHideStore
	resolver authoritySlugResolver
	logger   *slog.Logger
}

type addressHideRequest struct {
	Authority string `json:"authority"`
	Address   string `json:"address"`
	Postcode  string `json:"postcode"`
	Number    string `json:"number"`
	Note      string `json:"note"`
}

type addressHide struct {
	ID            int64     `json:"id"`
	AuthorityCode *string   `json:"authorityCode"`
	Address       *string   `json:"address"`
	Postcode      *string   `json:"postcode"`
	Number        *string   `json:"number"`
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
	AuthorityCode *string            `json:"authorityCode"`
	Postcode      *string            `json:"postcode"`
	Number        *string            `json:"number"`
	Matches       []addressHideMatch `json:"matches"`
}

type addressHideAdded struct {
	Hide    addressHide        `json:"hide"`
	Matches []addressHideMatch `json:"matches"`
}

const noAddressMatches = "No applications match that address, so nothing was hidden."

// AddressHideRoutes registers the rules that leave a property off the public
// web pages, behind the shared admin key. A rule is one of two kinds: an
// authority slug with an exact address, or a UK postcode with a house number
// (such as 22 or 22A) that matches in any authority, including for applications
// that do not exist yet.
//
//   - GET /v1/admin/address-hides/preview?authority=<slug>&address=<text> or
//     ?postcode=<postcode>&number=<number> returns {"authorityCode", "postcode",
//     "number", "matches"} (the fields of the other kind are null) and changes
//     nothing.
//   - POST /v1/admin/address-hides takes {"authority", "address", "note"} or
//     {"postcode", "number", "note"} and returns {"hide", "matches"}: 201 for a
//     new rule, 200 when the rule already exists. An address rule that matches
//     no application is 422 and stores nothing. A postcode rule that matches
//     nothing is stored.
//   - GET /v1/admin/address-hides returns every rule, newest first, as {"id",
//     "authorityCode", "address", "postcode", "number", "note", "createdAt",
//     "matchCount"}. The fields of the other kind are null.
//   - DELETE /v1/admin/address-hides/{id} returns 204, or 404 for an unknown id.
//
// Both sets of fields or neither, an unknown authority slug, an empty address,
// an invalid postcode or number, or a non-integer id is 400.
func AddressHideRoutes(mux *http.ServeMux, adminKey string, store addressHideStore, resolver authoritySlugResolver, logger *slog.Logger) {
	h := &addressHideHandler{store: store, resolver: resolver, logger: logger}
	mux.HandleFunc("GET /v1/admin/address-hides/preview", requireAdminKey(adminKey, h.preview))
	mux.HandleFunc("POST /v1/admin/address-hides", requireAdminKey(adminKey, h.add))
	mux.HandleFunc("GET /v1/admin/address-hides", requireAdminKey(adminKey, h.list))
	mux.HandleFunc("DELETE /v1/admin/address-hides/{id}", requireAdminKey(adminKey, h.remove))
}

// hideTarget is a validated rule: an address rule (authorityCode, address) or a
// postcode rule (postcodeKey, numberKey).
type hideTarget struct {
	authorityCode, address string
	postcodeKey, numberKey string
}

func (t hideTarget) isPostcode() bool { return t.postcodeKey != "" }

// parseHideTarget accepts exactly one complete set of fields: authority and
// address, or postcode and number.
func (h *addressHideHandler) parseHideTarget(req addressHideRequest) (hideTarget, bool) {
	authority, address := strings.TrimSpace(req.Authority), strings.TrimSpace(req.Address)
	postcode, number := strings.TrimSpace(req.Postcode), strings.TrimSpace(req.Number)
	addressKind := authority != "" || address != ""
	postcodeKind := postcode != "" || number != ""
	switch {
	case addressKind == postcodeKind:
		return hideTarget{}, false
	case addressKind:
		areaID, ok := h.resolver.SlugToAreaID(authority)
		if !ok || address == "" {
			return hideTarget{}, false
		}
		return hideTarget{authorityCode: strconv.Itoa(areaID), address: req.Address}, true
	}
	postcodeKey, err := addresshides.NormalisePostcode(postcode)
	if err != nil {
		return hideTarget{}, false
	}
	numberKey, err := addresshides.NormaliseNumber(number)
	if err != nil {
		return hideTarget{}, false
	}
	return hideTarget{postcodeKey: postcodeKey, numberKey: numberKey}, true
}

func (h *addressHideHandler) previewTarget(ctx context.Context, t hideTarget) ([]addresshides.Match, error) {
	if t.isPostcode() {
		return h.store.PreviewPostcode(ctx, t.postcodeKey, t.numberKey)
	}
	return h.store.Preview(ctx, t.authorityCode, t.address)
}

func (h *addressHideHandler) preview(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	target, ok := h.parseHideTarget(addressHideRequest{
		Authority: q.Get("authority"), Address: q.Get("address"), Postcode: q.Get("postcode"), Number: q.Get("number"),
	})
	if !ok {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	matches, err := h.previewTarget(r.Context(), target)
	if err != nil {
		failRequest(h.logger, w, r, "preview address hide", err)
		return
	}
	out := addressHidePreview{Matches: h.toMatches(matches)}
	if target.isPostcode() {
		out.Postcode, out.Number = displayPostcode(target.postcodeKey), &target.numberKey
	} else {
		out.AuthorityCode = &target.authorityCode
	}
	h.respond(w, r, http.StatusOK, out)
}

func (h *addressHideHandler) add(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	var req addressHideRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	target, ok := h.parseHideTarget(req)
	if !ok {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	matches, err := h.previewTarget(r.Context(), target)
	if err != nil {
		failRequest(h.logger, w, r, "preview address hide", err)
		return
	}
	// An address rule that matches nothing is almost always a mistyped address,
	// which would leave the real one public. A postcode rule may cover
	// applications that arrive later.
	if len(matches) == 0 && !target.isPostcode() {
		h.respond(w, r, http.StatusUnprocessableEntity, apiErrorResponse{Error: noAddressMatches})
		return
	}
	var (
		rule    addresshides.Hide
		created bool
	)
	if target.isPostcode() {
		rule, created, err = h.store.AddPostcode(r.Context(), target.postcodeKey, target.numberKey, req.Note)
	} else {
		rule, created, err = h.store.Add(r.Context(), target.authorityCode, target.address, req.Note)
	}
	if err != nil {
		failRequest(h.logger, w, r, "add address hide", err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
		h.logger.InfoContext(r.Context(), "admin.address_hide_added",
			slog.Int64("id", rule.ID), slog.Bool("postcodeRule", target.isPostcode()), slog.Int("matches", len(matches)))
	}
	rule.MatchCount = len(matches)
	h.respond(w, r, status, addressHideAdded{Hide: toAddressHide(rule), Matches: h.toMatches(matches)})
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
	out := addressHide{ID: h.ID, Note: h.Note, CreatedAt: h.CreatedAt, MatchCount: h.MatchCount}
	if h.PostcodeKey != "" {
		out.Postcode, out.Number = displayPostcode(h.PostcodeKey), &h.NumberKey
		return out
	}
	out.AuthorityCode, out.Address = &h.AuthorityCode, &h.Address
	return out
}

func displayPostcode(key string) *string {
	pc := strings.ToUpper(key)
	return &pc
}

func (h *addressHideHandler) toMatches(matches []addresshides.Match) []addressHideMatch {
	out := make([]addressHideMatch, 0, len(matches))
	for _, m := range matches {
		var slug string
		if areaID, err := strconv.Atoi(m.AuthorityCode); err == nil {
			slug, _ = h.resolver.SlugForAreaID(areaID)
		}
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
