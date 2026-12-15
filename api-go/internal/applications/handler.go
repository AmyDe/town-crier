package applications

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/AmyDe/town-crier/api-go/internal/auth"
	"github.com/AmyDe/town-crier/api-go/internal/sharelink"
)

// appStore is the consumer-side store the application read handler uses.
type appStore interface {
	GetByAuthorityAndName(ctx context.Context, authorityCode, name string) (PlanningApplication, bool, error)
}

// snapshotRefresher is the consumer-side view of the saved-application
// refresh-on-tap side effect. It is declared here, not imported from
// savedapplications, because savedapplications already imports this package;
// structural typing lets *savedapplications.SnapshotRefresher satisfy it without
// an import cycle.
type snapshotRefresher interface {
	RefreshSnapshot(ctx context.Context, userID string, app PlanningApplication) error
}

// authoritySlugResolver resolves between an authority slug and its area id (which
// equals the authority id / stringified authority_code). It is the narrow
// consumer-side view of *authorities.Lookup, which satisfies it structurally.
type authoritySlugResolver interface {
	SlugToAreaID(slug string) (int, bool)
	SlugForAreaID(id int) (string, bool)
}

// hideChecker reports whether an address is left off the public endpoints.
// *addresshides.PostgresStore satisfies it.
type hideChecker interface {
	Hidden(ctx context.Context, authorityCode, address, postcode string) (bool, error)
}

// handler serves the single-application read endpoints.
type handler struct {
	store     appStore
	refresher snapshotRefresher
	resolver  authoritySlugResolver
	hides     hideChecker
	logger    *slog.Logger
}

// Routes registers the application read endpoints. The {name...}/{ref...}
// wildcards match the remainder of the path so a PlanIt case reference containing
// slashes (e.g. "24/0123/FUL") is captured whole. The refresher is optional (nil
// disables refresh-on-tap); resolver is required (it computes authoritySlug and
// resolves the by-slug route); the by-slug route is registered only when hides
// is non-nil, so it is never served without the hide check. The literal
// "by-slug" segment makes that pattern strictly more specific than
// {authorityCode}, so Go 1.22's ServeMux accepts both without a conflict panic.
func Routes(mux *http.ServeMux, store appStore, refresher snapshotRefresher, resolver authoritySlugResolver, hides hideChecker, logger *slog.Logger) {
	h := &handler{store: store, refresher: refresher, resolver: resolver, hides: hides, logger: logger}
	mux.HandleFunc("GET /v1/applications/{authorityCode}/{name...}", h.getByAuthorityAndName)
	if hides != nil {
		mux.HandleFunc("GET /v1/applications/by-slug/{authoritySlug}/{ref...}", h.getBySlug)
	}
}

// getByAuthorityAndName point-reads an application by (authorityCode, name) and
// returns it, or a bodyless 404 when it is not in the store — there is no PlanIt
// fallback. This route is authed.
func (h *handler) getByAuthorityAndName(w http.ResponseWriter, r *http.Request) {
	authorityCode := r.PathValue("authorityCode")
	name := r.PathValue("name")

	app, found, err := h.store.GetByAuthorityAndName(r.Context(), authorityCode, name)
	if err != nil {
		serverError(w, r, h.logger, "read application", err)
		return
	}
	if !found {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	// Refresh-on-tap is best-effort: failures are logged and never fail the read.
	if h.refresher != nil {
		if userID := auth.Subject(r.Context()); userID != "" {
			if err := h.refresher.RefreshSnapshot(r.Context(), userID, app); err != nil {
				h.logger.WarnContext(r.Context(), "refresh-on-tap failed", "user", userID, "uid", app.UID, "error", err)
			}
		}
	}

	result := ResultOf(app)
	result.AuthoritySlug = resolveAuthoritySlugFor(r.Context(), h.resolver, h.logger, "authority slug", app)
	writeJSON(w, r, h.logger, result)
}

// getBySlug point-reads an application by (authoritySlug, ref) and returns exactly
// the same body as the authed by-id read (including authoritySlug). It is
// ANONYMOUS and public: no auth/user data is read and refresh-on-tap never runs.
// An unknown slug or unknown ref, or an application an address hide covers,
// returns a bodyless 404 (the envelope is backfilled by middleware.ErrorBody,
// same as the by-id not-found path). A failed hide check is an error, so a
// database fault never publishes a hidden address.
func (h *handler) getBySlug(w http.ResponseWriter, r *http.Request) {
	sharelink.Record(r)

	slug := r.PathValue("authoritySlug")
	ref := r.PathValue("ref")

	areaID, ok := h.resolver.SlugToAreaID(slug)
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	authorityCode := strconv.Itoa(areaID)
	app, found, err := h.store.GetByAuthorityAndName(r.Context(), authorityCode, ref)
	if err != nil {
		serverError(w, r, h.logger, "read application by slug", err)
		return
	}
	if !found {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	hidden, err := h.hides.Hidden(r.Context(), authorityCode, app.Address, deref(app.Postcode))
	if err != nil {
		serverError(w, r, h.logger, "hide check for application by slug", err)
		return
	}
	if hidden {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	result := ResultOf(app)
	result.AuthoritySlug = resolveAuthoritySlugFor(r.Context(), h.resolver, h.logger, "authority slug", app)
	writeJSON(w, r, h.logger, result)
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
