// Package seopage serves the programmatic SEO pages (/planning, /planning/towns,
// /planning/leads, /planning/leads/<trade>, /planning/<authority>,
// /planning/<authority>/<town>) and /sitemap.xml live from
// Postgres. The routes sit behind the site build key: the public hostname is the
// Cloudflare apex Worker, which sends the key, so the API host never exposes
// duplicate content. Canonicals, JSON-LD URLs, sitemap locations and redirect
// targets always use the apex origin, never the request host.
package seopage

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/applications"
	"github.com/AmyDe/town-crier/api-go/internal/platform"
	"github.com/AmyDe/town-crier/api-go/internal/seocatalog"
)

const (
	listLimit    = 30
	cacheControl = "public, max-age=300"
	maxPathBytes = 256
)

type handler struct {
	store    Store
	buildKey string
	now      func() time.Time
	logger   *slog.Logger
}

// Routes registers GET /planning, GET /planning/{path...} and GET /sitemap.xml.
// A request without the matching X-Build-Key gets a bodyless 404. Keep the
// patterns in lockstep with anonymousPatterns in cmd/api/wiring.go.
func Routes(mux *http.ServeMux, s Store, buildKey string, now func() time.Time, logger *slog.Logger) {
	h := &handler{store: s, buildKey: buildKey, now: now, logger: logger}
	mux.HandleFunc("GET /planning", h.gated(h.servePage))
	mux.HandleFunc("GET /planning/{path...}", h.gated(h.servePage))
	mux.HandleFunc("GET /sitemap.xml", h.gated(h.serveSitemap))
}

func (h *handler) gated(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !applications.BuildKeyMatches(r, h.buildKey) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		next(w, r)
	}
}

func (h *handler) servePage(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimSuffix(r.PathValue("path"), "/")
	if len(path) > maxPathBytes {
		h.renderNotFound(w, r)
		return
	}
	ctx := r.Context()

	page, found, err := h.store.Page(ctx, path)
	if err != nil {
		h.fail(w, r, "read page", err)
		return
	}
	if !found {
		h.serveMissing(w, r, path)
		return
	}

	var (
		view    string
		data    any
		lastmod *time.Time
	)
	switch page.Kind {
	case seocatalog.KindHub:
		view = "hub"
		data, lastmod, err = h.hub(ctx)
	case seocatalog.KindTowns:
		view = "towns"
		data, lastmod, err = h.towns(ctx)
	case seocatalog.KindAuthority:
		view = "authority"
		data, lastmod, err = h.authority(ctx, page)
	case seocatalog.KindTown:
		view = "town"
		data, lastmod, err = h.town(ctx, page)
	case seocatalog.KindLeads:
		view = "leads"
		data, lastmod, err = h.leads(ctx, page)
	case seocatalog.KindTrade:
		view = "trade"
		data, lastmod, err = h.trade(ctx, page)
	default:
		h.renderNotFound(w, r)
		return
	}
	if err != nil {
		h.fail(w, r, "build "+view+" page", err)
		return
	}
	h.render(w, r, http.StatusOK, view, data, lastmod)
}

func (h *handler) serveMissing(w http.ResponseWriter, r *http.Request, path string) {
	target, ok, err := h.store.RedirectTarget(r.Context(), path)
	if err != nil {
		h.fail(w, r, "read redirect", err)
		return
	}
	if !ok {
		h.renderNotFound(w, r)
		return
	}
	w.Header().Set("Location", pagePath(target))
	w.Header().Set("Cache-Control", cacheControl)
	w.WriteHeader(http.StatusMovedPermanently)
}

func (h *handler) hub(ctx context.Context) (any, *time.Time, error) {
	pages, err := h.store.Pages(ctx, seocatalog.KindAuthority)
	if err != nil {
		return nil, nil, err
	}
	entries, err := h.store.Sitemap(ctx)
	if err != nil {
		return nil, nil, err
	}
	_, indexPublished, err := h.publishedTrades(ctx)
	if err != nil {
		return nil, nil, err
	}
	v, err := buildHubView(h.now(), pages, indexPublished)
	return v, newest(entries, ""), err
}

func (h *handler) towns(ctx context.Context) (any, *time.Time, error) {
	pages, err := h.store.Pages(ctx, seocatalog.KindTown)
	if err != nil {
		return nil, nil, err
	}
	entries, err := h.store.Sitemap(ctx)
	if err != nil {
		return nil, nil, err
	}
	v, err := buildTownsIndexView(h.now(), pages)
	return v, newest(entries, seocatalog.KindTown), err
}

func (h *handler) authority(ctx context.Context, page seocatalog.Page) (any, *time.Time, error) {
	apps, err := h.store.AuthorityApplications(ctx, page.AuthorityCode, listLimit)
	if err != nil {
		return nil, nil, err
	}
	lastmod, err := h.store.AuthorityLastmod(ctx, page.AuthorityCode)
	if err != nil {
		return nil, nil, err
	}
	breakdown, err := h.breakdown(ctx, page, "Work by trade in "+page.DisplayName)
	if err != nil {
		return nil, nil, err
	}
	v, err := buildAuthorityView(h.now(), page, apps, lastmod, breakdown)
	return v, lastmod, err
}

func (h *handler) town(ctx context.Context, page seocatalog.Page) (any, *time.Time, error) {
	apps, err := h.store.TownApplications(ctx, page.Path)
	if err != nil {
		return nil, nil, err
	}
	breakdown, err := h.breakdown(ctx, page, "Work by trade in and around "+page.DisplayName)
	if err != nil {
		return nil, nil, err
	}
	v, err := buildTownView(h.now(), page, apps, page.Lastmod, breakdown)
	return v, page.Lastmod, err
}

func (h *handler) leads(ctx context.Context, page seocatalog.Page) (any, *time.Time, error) {
	entries, err := h.store.Sitemap(ctx)
	if err != nil {
		return nil, nil, err
	}
	v, err := buildLeadsView(h.now(), page)
	return v, newest(entries, seocatalog.KindTrade), err
}

func (h *handler) trade(ctx context.Context, page seocatalog.Page) (any, *time.Time, error) {
	apps, err := h.store.TownApplications(ctx, page.Path)
	if err != nil {
		return nil, nil, err
	}
	authorityPages, err := h.store.Pages(ctx, seocatalog.KindAuthority)
	if err != nil {
		return nil, nil, err
	}
	tradePages, err := h.store.Pages(ctx, seocatalog.KindTrade)
	if err != nil {
		return nil, nil, err
	}
	v, err := buildTradeView(h.now(), page, apps, authoritySlugsByCode(authorityPages), tradePages)
	return v, page.Lastmod, err
}

// publishedTrades returns the group keys that have a trade page and whether the
// leads index is published, which it is exactly when any trade page is.
func (h *handler) publishedTrades(ctx context.Context) (map[string]bool, bool, error) {
	pages, err := h.store.Pages(ctx, seocatalog.KindTrade)
	if err != nil {
		return nil, false, err
	}
	published := make(map[string]bool, len(pages))
	for i := range pages {
		if group, ok := seocatalog.TradeGroupForSlug(strings.TrimPrefix(pages[i].Path, seocatalog.LeadsIndexSlug+"/")); ok {
			published[group] = true
		}
	}
	return published, len(pages) > 0, nil
}

func (h *handler) breakdown(ctx context.Context, page seocatalog.Page, heading string) (*tradeBreakdown, error) {
	if len(page.TradeCounts) == 0 {
		return nil, nil
	}
	published, indexPublished, err := h.publishedTrades(ctx)
	if err != nil {
		return nil, err
	}
	return buildBreakdown(heading, page.TradeCounts, published, indexPublished), nil
}

// newest is the latest lastmod among entries of the given kind ("" = any kind).
func newest(entries []SitemapEntry, kind string) *time.Time {
	var max *time.Time
	for i := range entries {
		e := &entries[i]
		if e.Lastmod == nil || (kind != "" && e.Kind != kind) {
			continue
		}
		if max == nil || e.Lastmod.After(*max) {
			max = e.Lastmod
		}
	}
	return max
}

func (h *handler) serveSitemap(w http.ResponseWriter, r *http.Request) {
	entries, err := rolledUpSitemap(r.Context(), h.store)
	if err != nil {
		h.fail(w, r, "read sitemap", err)
		return
	}
	body := renderSitemap(entries)
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	h.write(w, r, http.StatusOK, []byte(body), newest(entries, ""))
}

func (h *handler) renderNotFound(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, http.StatusNotFound, "notfound", buildNotFoundView(h.now()), nil)
}

// render executes the named template into a buffer first so a template error
// becomes a clean bodyless 500 rather than a half-written page.
func (h *handler) render(w http.ResponseWriter, r *http.Request, status int, name string, data any, lastmod *time.Time) {
	var buf bytes.Buffer
	if err := pageTemplates.ExecuteTemplate(&buf, name, data); err != nil {
		h.fail(w, r, "render "+name, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	h.write(w, r, status, buf.Bytes(), lastmod)
}

func (h *handler) write(w http.ResponseWriter, r *http.Request, status int, body []byte, lastmod *time.Time) {
	w.Header().Set("Cache-Control", cacheControl)
	if lastmod != nil {
		w.Header().Set("Last-Modified", lastmod.UTC().Format(http.TimeFormat))
	}
	w.WriteHeader(status)
	if _, err := w.Write(body); err != nil {
		h.logger.ErrorContext(r.Context(), "seo page write failed", "path", r.URL.Path, "error", err)
	}
}

// fail answers a bodyless error status chosen by platform.ClassifyRequestError
// (499 unlogged for a cancelled request, 503 for a timeout, otherwise 500).
func (h *handler) fail(w http.ResponseWriter, r *http.Request, op string, err error) {
	platform.RespondRequestError(w, r, h.logger, "seo page failed", err, "op", op, "path", r.URL.Path)
}
