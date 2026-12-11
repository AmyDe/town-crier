package watchzones

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/applications"
	"github.com/AmyDe/town-crier/api-go/internal/auth"
	"github.com/AmyDe/town-crier/api-go/internal/httputil"
	"github.com/AmyDe/town-crier/api-go/internal/notifications"
	"github.com/AmyDe/town-crier/api-go/internal/platform"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
	"github.com/AmyDe/town-crier/api-go/internal/tagging"
)

// The iOS client routes any 403 on create to the paywall, so a prose body is
// enough.
const quotaExceededMessage = "Watch zone quota exceeded. Upgrade your subscription for more zones."

// errProfileCASNotWired signals a wiring bug: create refuses to run an
// unprotected quota check without the CAS-backed profile store.
var errProfileCASNotWired = errors.New("profile CAS store not wired")

// profileReader loads the caller's profile so the create handler can read the
// subscription tier for the watch-zone quota check.
type profileReader interface {
	Get(ctx context.Context, userID string) (*profiles.UserProfile, error)
}

// appFinder runs the spatial lookups behind the per-zone applications list and
// the map clusters. Lookups are authority-agnostic,
// so a border-spanning zone surfaces neighbour-authority apps. Circle zones use
// FindNearbyPage, FindInZonePage and FindClustersInZone (ST_DWithin); custom-shape
// zones use the *Boundary* counterparts (ST_Covers against the polygon).
type appFinder interface {
	FindNearbyPage(ctx context.Context, latitude, longitude, radiusMetres float64, limit int, cursor string) ([]applications.PlanningApplication, string, error)
	FindInZonePage(ctx context.Context, q applications.InZoneQuery) ([]applications.PlanningApplication, string, error)
	FindClustersInZone(ctx context.Context, q applications.ClusterQuery) ([]applications.Cluster, error)
	FindInBoundaryPage(ctx context.Context, latitude, longitude float64, boundary []applications.Coordinate, limit int, cursor string) ([]applications.PlanningApplication, string, error)
	FindClustersInBoundary(ctx context.Context, q applications.BoundaryClusterQuery) ([]applications.Cluster, error)
	FindInBoundaryZonePage(ctx context.Context, q applications.InBoundaryQuery) ([]applications.PlanningApplication, string, error)
}

// unreadReader batches the per-application latest-unread lookup (read_at IS NULL).
type unreadReader interface {
	GetLatestUnreadByApplications(ctx context.Context, userID string, applicationUIDs []string) (map[string]notifications.LatestUnread, error)
}

// NearbyRoutes registers POST /v1/me/watch-zones (create), GET
// /v1/me/watch-zones/{zoneId}/applications and GET
// /v1/me/watch-zones/{zoneId}/applications/clusters. newID mints the zone id (a
// GUID in production); now stamps the zone's creation time.
func NearbyRoutes(
	mux *http.ServeMux,
	store zoneStore,
	profileReader profileReader,
	apps appFinder,
	unread unreadReader,
	newID func() string,
	now func() time.Time,
	logger *slog.Logger,
	opts ...Option,
) {
	h := &handler{
		store:    store,
		profiles: profileReader,
		apps:     apps,
		unread:   unread,
		newID:    newID,
		now:      now,
		logger:   logger,
	}
	for _, opt := range opts {
		opt(h)
	}
	mux.HandleFunc("POST /v1/me/watch-zones", h.create)
	mux.HandleFunc("GET /v1/me/watch-zones/{zoneId}/applications", h.applications)
	mux.HandleFunc("GET /v1/me/watch-zones/{zoneId}/applications/clusters", h.clusters)
}

// createRequest is the POST body. The optional flags default to true.
// Boundary is an optional GeoJSON polygon: when present,
// Latitude/Longitude/RadiusMetres are ignored and derived server-side from
// the boundary's centroid and enclosing radius instead (see create and
// (createRequest).valid).
type createRequest struct {
	Name                string           `json:"name"`
	Latitude            float64          `json:"latitude"`
	Longitude           float64          `json:"longitude"`
	RadiusMetres        float64          `json:"radiusMetres"`
	PushEnabled         *bool            `json:"pushEnabled"`
	EmailInstantEnabled *bool            `json:"emailInstantEnabled"`
	Boundary            *boundaryGeoJSON `json:"boundary"`
	WorkTags            []string         `json:"workTags"`
	WorkTagGroups       []string         `json:"workTagGroups"`
}

// maxRadiusMetres is the server-side ceiling for a watch-zone radius. It matches
// the top-tier iOS UI ceiling (10 km). If a larger radius tier is ever offered,
// bump this value server-side first before shipping the iOS change.
const maxRadiusMetres = 10_000

// Bounded so a dense urban zone cannot blow the server write timeout. The
// param-less path keeps the 500 default as a backward-compat contract.
const (
	defaultNearbyLimit = 500
	defaultSortedLimit = 150
	maxNearbyLimit     = 500
)

const invalidCursorMessage = "Invalid cursor."

const invalidSortMessage = "Invalid sort."

const invalidStatusMessage = "Invalid status filter."

const invalidBBoxMessage = "Invalid bbox."

const invalidZoomMessage = "Invalid zoom."

const invalidUnreadMessage = "Invalid unread filter."

// "All" is not a real status filter, so it does not conflict with ?unread=true.
const filterConflictMessage = "status and unread filters are mutually exclusive."

// A boundary-carrying request skips the circle checks: create overwrites its
// Latitude/Longitude/RadiusMetres from the boundary and validates the shape there.
func (req createRequest) valid() bool {
	if strings.TrimSpace(req.Name) == "" {
		return false
	}
	if req.Boundary != nil {
		return true
	}
	if math.IsNaN(req.Latitude) || math.IsInf(req.Latitude, 0) {
		return false
	}
	if math.IsNaN(req.Longitude) || math.IsInf(req.Longitude, 0) {
		return false
	}
	if math.IsNaN(req.RadiusMetres) || math.IsInf(req.RadiusMetres, 0) {
		return false
	}
	if req.RadiusMetres <= 0 || req.RadiusMetres > maxRadiusMetres {
		return false
	}
	if req.Latitude < -90 || req.Latitude > 90 {
		return false
	}
	if req.Longitude < -180 || req.Longitude > 180 {
		return false
	}
	return true
}

// createResult is the POST /v1/me/watch-zones response. Latitude, Longitude,
// RadiusMetres and Boundary reflect the persisted zone, so a boundary-carrying
// request gets back the server-derived centroid and enclosing radius.
type createResult struct {
	Latitude     float64          `json:"latitude"`
	Longitude    float64          `json:"longitude"`
	RadiusMetres float64          `json:"radiusMetres"`
	Boundary     *boundaryGeoJSON `json:"boundary"`
	// WorkTags and WorkTagGroups echo the persisted filter, never null.
	WorkTags      []string `json:"workTags"`
	WorkTagGroups []string `json:"workTagGroups"`
	// NearbyApplications is always an empty array, kept so the wire shape is stable.
	NearbyApplications []applications.NearbyResult `json:"nearbyApplications"`
}

// create implements POST /v1/me/watch-zones: validate (400), gate a
// boundary-carrying request on the caller's tier (403
// boundary_requires_paid_tier) and shape/radius (400 boundary_invalid /
// boundary_too_large), enforce the tier's watch-zone quota (403), persist the
// zone, and return 201 Created. nearbyApplications is always empty: no client
// reads it, and the spatial query it needed could fail after the zone was saved.
func (h *handler) create(w http.ResponseWriter, r *http.Request) {
	userID := auth.Subject(r.Context())

	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	var req createRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if !req.valid() {
		h.writeError(w, r, http.StatusBadRequest, invalidPayloadMessage)
		return
	}

	if code, message := validateWorkTagKeys(req.WorkTags, req.WorkTagGroups); code != "" {
		h.writeErrorCode(w, r, http.StatusBadRequest, code, message)
		return
	}

	profile, err := h.profiles.Get(r.Context(), userID)
	if err != nil || profile == nil {
		// A missing profile is a 500 — the iOS app always registers on first launch.
		h.serverError(w, r, "load profile for quota check", err)
		return
	}
	tier := profile.EffectiveTier(h.now())

	if (len(req.WorkTags) > 0 || len(req.WorkTagGroups) > 0) && !tier.IsPaidPro() {
		h.writeErrorCode(w, r, http.StatusForbidden, workTagsRequireProCode, workTagsRequireProMessage)
		return
	}

	// Overwriting Latitude/Longitude/RadiusMetres with the boundary's derived
	// values lets the circle-shaped NewWatchZone step below run unchanged.
	var boundary Boundary
	if req.Boundary != nil {
		if !tier.AllowsCustomBoundary() {
			h.writeErrorCode(w, r, http.StatusForbidden, boundaryRequiresPaidTierCode, boundaryRequiresPaidTierMessage)
			return
		}
		b, berr := NewBoundary(req.Boundary.vertices())
		if berr != nil {
			h.writeErrorCode(w, r, http.StatusBadRequest, boundaryInvalidCode, boundaryInvalidMessage)
			return
		}
		radius := b.EnclosingRadiusMetres()
		if radius > maxRadiusMetres || radius > tier.MaxZoneRadiusMetres() {
			h.writeErrorCode(w, r, http.StatusBadRequest, boundaryTooLargeCode, boundaryTooLargeMessage)
			return
		}
		boundary = b
		req.Latitude, req.Longitude = b.Centroid()
		req.RadiusMetres = radius
	}

	// A nil profileCAS is a wiring bug; fail closed rather than run an
	// unprotected count-then-save.
	if h.profileCAS == nil {
		h.serverError(w, r, "quota gate", errProfileCASNotWired)
		return
	}
	ok, casErr := h.atomicQuotaIncrement(r.Context(), userID, tier.WatchZoneLimit())
	if casErr != nil {
		h.serverError(w, r, "atomic quota check", casErr)
		return
	}
	if !ok {
		h.writeError(w, r, http.StatusForbidden, quotaExceededMessage)
		return
	}

	zone, err := NewWatchZone(
		h.newID(), userID, req.Name,
		req.Latitude, req.Longitude, req.RadiusMetres,
		h.now(),
		boolOrTrue(req.PushEnabled), boolOrTrue(req.EmailInstantEnabled))
	if err != nil {
		h.serverError(w, r, "build watch zone", err)
		return
	}
	zone.Boundary = boundary
	zone.WorkTags = tagging.NormalizeTags(req.WorkTags)
	zone.WorkTagGroups = tagging.NormalizeGroups(req.WorkTagGroups)
	if err := h.store.Save(r.Context(), zone); err != nil {
		if errors.Is(err, ErrDuplicateName) {
			h.writeErrorCode(w, r, http.StatusConflict, zoneNameTakenCode, zoneNameTakenMessage)
			return
		}
		h.serverError(w, r, "save watch zone", err)
		return
	}
	if h.metrics != nil {
		h.metrics.WatchZoneCreated(r.Context())
	}

	h.writeCreated(w, r, "/v1/me/watch-zones/"+zone.ID, createResult{
		Latitude:           zone.Latitude,
		Longitude:          zone.Longitude,
		RadiusMetres:       zone.RadiusMetres,
		Boundary:           boundaryToGeoJSON(zone.Boundary),
		WorkTags:           emptyIfNil(zone.WorkTags),
		WorkTagGroups:      emptyIfNil(zone.WorkTagGroups),
		NearbyApplications: []applications.NearbyResult{},
	})
}

// latestUnreadEventWire is the per-row unread descriptor on the applications
// list: { type, decision, createdAt }. type is the NotificationEventType name.
type latestUnreadEventWire struct {
	Type      string              `json:"type"`
	Decision  *string             `json:"decision"`
	CreatedAt platform.DotNetTime `json:"createdAt"`
}

// applications implements GET /v1/me/watch-zones/{zoneId}/applications: load the
// zone (404 if absent), find the applications in it, and augment each row with
// its latest unread notification.
func (h *handler) applications(w http.ResponseWriter, r *http.Request) {
	userID := auth.Subject(r.Context())
	zoneID := r.PathValue("zoneId")

	zone, err := h.store.Get(r.Context(), userID, zoneID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		h.serverError(w, r, "load watch zone", err)
		return
	}

	sort, sortPresent, sortOK := parseSort(r.URL.Query().Get("sort"))
	if !sortOK {
		h.writeError(w, r, http.StatusBadRequest, invalidSortMessage)
		return
	}

	status, statusOK := parseStatus(r.URL.Query().Get("status"))
	if !statusOK {
		h.writeError(w, r, http.StatusBadRequest, invalidStatusMessage)
		return
	}

	unreadFilter, unreadOK := parseUnread(r.URL.Query().Get("unread"))
	if !unreadOK {
		h.writeError(w, r, http.StatusBadRequest, invalidUnreadMessage)
		return
	}

	// Status and unread are mutually exclusive; reject both together before any
	// query (a status="" means no real filter, so it never conflicts).
	if status != "" && unreadFilter {
		h.writeError(w, r, http.StatusBadRequest, filterConflictMessage)
		return
	}

	tags, ok := h.browseTags(w, r, userID, zone)
	if !ok {
		return
	}

	cursor, ok := decodeCursor(r.URL.Query().Get("cursor"))
	if !ok {
		h.writeError(w, r, http.StatusBadRequest, invalidCursorMessage)
		return
	}

	apps, nextCursor, err := h.findZonePage(r.Context(), userID, zone, sort, sortPresent, status, unreadFilter, tags, r.URL.Query().Get("limit"), cursor)
	if err != nil {
		// A stale, sort-mismatched or filter-mismatched cursor is a client error
		// (400), not a 500: the keyset cursor is only valid for the sort AND filter
		// it was minted under.
		if errors.Is(err, applications.ErrCursorInvalid) ||
			errors.Is(err, applications.ErrCursorSortMismatch) ||
			errors.Is(err, applications.ErrCursorFilterMismatch) {
			h.writeError(w, r, http.StatusBadRequest, invalidCursorMessage)
			return
		}
		h.serverError(w, r, "find applications in zone", err)
		return
	}

	// Unread is purely read_at IS NULL, independent of any notification_state
	// row, so this runs unconditionally.
	uids := make([]string, 0, len(apps))
	for _, a := range apps {
		uids = append(uids, a.UID)
	}
	unread, err := h.unread.GetLatestUnreadByApplications(r.Context(), userID, uids)
	if err != nil {
		h.serverError(w, r, "load latest unread", err)
		return
	}

	results := make([]applications.Result, 0, len(apps))
	for _, a := range apps {
		row := applications.ResultOf(a)
		if lu, ok := unread[a.UID]; ok {
			raw, err := json.Marshal(latestUnreadEventWire{
				Type:      string(lu.EventType),
				Decision:  lu.Decision,
				CreatedAt: platform.DotNetTime(lu.CreatedAt),
			})
			if err != nil {
				h.serverError(w, r, "encode latest unread", err)
				return
			}
			row.LatestUnreadEvent = raw
		}
		results = append(results, row)
	}
	// Hand the opaque continuation token back via the response header (not the
	// body, which stays a bare []Result so existing clients are untouched). Set it
	// before writeJSON, which calls WriteHeader. Omitted when the page is the last.
	if nextCursor != "" {
		w.Header().Set("X-Next-Cursor", encodeCursor(nextCursor))
	}
	h.writeJSON(w, r, http.StatusOK, results)
}

// findZonePage keeps the legacy nearest-first finder at the 500 default only for
// a truly param-less request (no ?sort=, status, unread or tag filter),
// preserving that contract byte for byte. A param-less request that carries only
// the zone's saved tag filter uses the sort-aware finder (distance order) at the
// same 500 default; any other sort or filter uses it at the 150 default.
// Custom-shape zones branch the same way on the boundary finders.
func (h *handler) findZonePage(ctx context.Context, userID string, zone WatchZone, sort applications.Sort, sortPresent bool, status string, unread bool, tags []string, rawLimit, cursor string) ([]applications.PlanningApplication, string, error) {
	paramless := !sortPresent && status == "" && !unread
	legacy := paramless && len(tags) == 0
	defaultLimit := defaultSortedLimit
	if paramless {
		defaultLimit = defaultNearbyLimit
	}
	if zone.IsCustomShape() {
		if legacy {
			limit := parseLimit(rawLimit, defaultNearbyLimit)
			return h.apps.FindInBoundaryPage(ctx, zone.Latitude, zone.Longitude, boundaryCoordinates(zone.Boundary), limit, cursor)
		}
		limit := parseLimit(rawLimit, defaultLimit)
		return h.apps.FindInBoundaryZonePage(ctx, applications.InBoundaryQuery{
			UserID:    userID,
			Latitude:  zone.Latitude,
			Longitude: zone.Longitude,
			Boundary:  boundaryCoordinates(zone.Boundary),
			Sort:      sort,
			Status:    status,
			Unread:    unread,
			Tags:      tags,
			Limit:     limit,
			Cursor:    cursor,
		})
	}
	if legacy {
		limit := parseLimit(rawLimit, defaultNearbyLimit)
		return h.apps.FindNearbyPage(ctx, zone.Latitude, zone.Longitude, zone.RadiusMetres, limit, cursor)
	}
	limit := parseLimit(rawLimit, defaultLimit)
	return h.apps.FindInZonePage(ctx, applications.InZoneQuery{
		UserID:       userID,
		Latitude:     zone.Latitude,
		Longitude:    zone.Longitude,
		RadiusMetres: zone.RadiusMetres,
		Sort:         sort,
		Status:       status,
		Unread:       unread,
		Tags:         tags,
		Limit:        limit,
		Cursor:       cursor,
	})
}

// clusters implements GET /v1/me/watch-zones/{zoneId}/applications/clusters:
// 404 if the zone is not owned, 400 for a malformed ?bbox=, ?zoom= or ?status=,
// else the grid-aggregated clusters for the viewport as a JSON array. The
// zoom -> grid-size policy lives here, not in the store, so density can be tuned
// without a store change.
func (h *handler) clusters(w http.ResponseWriter, r *http.Request) {
	userID := auth.Subject(r.Context())
	zoneID := r.PathValue("zoneId")

	zone, err := h.store.Get(r.Context(), userID, zoneID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		h.serverError(w, r, "load watch zone", err)
		return
	}

	box, ok := applications.ParseBBox(r.URL.Query().Get("bbox"))
	if !ok {
		h.writeError(w, r, http.StatusBadRequest, invalidBBoxMessage)
		return
	}

	gridSize, coalesce, ok := parseZoom(r.URL.Query().Get("zoom"))
	if !ok {
		h.writeError(w, r, http.StatusBadRequest, invalidZoomMessage)
		return
	}

	// ?status= filters on the raw app_state; "All"/absent means no filter, any
	// other non-vocabulary value is a clean 400 (same vocabulary as the list).
	status, ok := parseStatus(r.URL.Query().Get("status"))
	if !ok {
		h.writeError(w, r, http.StatusBadRequest, invalidStatusMessage)
		return
	}

	tags, ok := h.browseTags(w, r, userID, zone)
	if !ok {
		return
	}

	var clusters []applications.Cluster
	if zone.IsCustomShape() {
		clusters, err = h.apps.FindClustersInBoundary(r.Context(), applications.BoundaryClusterQuery{
			Boundary:                 boundaryCoordinates(zone.Boundary),
			West:                     box.West,
			South:                    box.South,
			East:                     box.East,
			North:                    box.North,
			GridSizeDegrees:          gridSize,
			Status:                   status,
			Tags:                     tags,
			CoalesceThresholdDegrees: coalesce,
		})
	} else {
		clusters, err = h.apps.FindClustersInZone(r.Context(), applications.ClusterQuery{
			Latitude:                 zone.Latitude,
			Longitude:                zone.Longitude,
			RadiusMetres:             zone.RadiusMetres,
			West:                     box.West,
			South:                    box.South,
			East:                     box.East,
			North:                    box.North,
			GridSizeDegrees:          gridSize,
			Status:                   status,
			Tags:                     tags,
			CoalesceThresholdDegrees: coalesce,
		})
	}
	if err != nil {
		h.serverError(w, r, "find clusters in zone", err)
		return
	}
	// Encode a bare JSON array, never null, for an empty viewport.
	if clusters == nil {
		clusters = []applications.Cluster{}
	}
	h.writeJSON(w, r, http.StatusOK, clusters)
}

// parseZoom resolves ?zoom= to a grid cell size via
// applications.GridDegreesForZoom. An absent or non-integer value is rejected
// locally; an out-of-range one is rejected by GridDegreesForZoom — either way a
// garbage zoom is a clean 400, never a silent default.
func parseZoom(raw string) (grid, coalesce float64, ok bool) {
	if raw == "" {
		return 0, 0, false
	}
	z, err := strconv.Atoi(raw)
	if err != nil {
		return 0, 0, false
	}
	grid, ok = applications.GridDegreesForZoom(z)
	if !ok {
		return 0, 0, false
	}
	return grid, applications.CoalesceDegreesForZoom(z), true
}

// parseLimit resolves ?limit= to a bounded page size: absent, non-numeric or
// non-positive falls back to def, and anything above maxNearbyLimit clamps. It
// never rejects, so a client that omits or fat-fingers the parameter still gets
// a sane page.
func parseLimit(raw string, def int) int {
	if raw == "" {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 {
		return def
	}
	if n > maxNearbyLimit {
		return maxNearbyLimit
	}
	return n
}

// parseSort resolves ?sort= to a supported Sort, defaulting an absent value to
// SortDistance with present=false. ok is false for an unsupported value.
func parseSort(raw string) (sort applications.Sort, present, ok bool) {
	if raw == "" {
		return applications.SortDistance, false, true
	}
	s := applications.Sort(raw)
	return s, true, s.Supported()
}

// parseStatus resolves ?status= to an app_state filter value. An absent value or
// the sentinel "All" both mean "no status filter" (returns "", ok). A recognised
// app_state value passes through. Any other value is an unsupported filter (ok ==
// false) so the handler returns a clean 400 rather than silently ignoring it.
func parseStatus(raw string) (status string, ok bool) {
	if raw == "" || raw == "All" {
		return "", true
	}
	if applications.StatusSupported(raw) {
		return raw, true
	}
	return "", false
}

// parseUnread resolves ?unread= to the unread-only filter flag. "true" turns it
// on; "false" or absent leave it off. Any other value is rejected (ok == false)
// so a typo'd flag is a clean 400 rather than being silently treated as off.
func parseUnread(raw string) (unread, ok bool) {
	switch raw {
	case "":
		return false, true
	case "true":
		return true, true
	case "false":
		return false, true
	default:
		return false, false
	}
}

// decodeCursor base64url-decodes an opaque ?cursor= value into the store's raw
// keyset continuation token (backend-agnostic; sort-aware for the ?sort= path).
// An empty value means the first page (ok). A malformed value is rejected
// (ok == false) so a garbage cursor is a clean 400, not a silent reset to the
// first page.
func decodeCursor(raw string) (string, bool) {
	if raw == "" {
		return "", true
	}
	b, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return "", false
	}
	return string(b), true
}

// encodeCursor base64url-encodes the store's raw keyset continuation token for
// the X-Next-Cursor response header — header- and URL-safe, unpadded.
func encodeCursor(token string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(token))
}

// atomicQuotaIncrement claims one slot in the user's watch-zone quota with a
// bounded CAS retry loop on the profile. It returns (true, nil) when the slot was
// claimed, (false, nil) when the quota is exhausted or retries run out
// (quota-exceeded is the safe failure mode), or (false, err) on a store failure.
func (h *handler) atomicQuotaIncrement(ctx context.Context, userID string, limit int) (bool, error) {
	for range maxCASRetries {
		profile, etag, err := h.profileCAS.GetWithETag(ctx, userID)
		if err != nil {
			return false, fmt.Errorf("read profile for quota CAS: %w", err)
		}
		if profile == nil {
			return false, errors.New("profile not found for quota check")
		}

		// Unlimited tier: no slot to claim.
		if limit >= math.MaxInt32 {
			return true, nil
		}

		// A legacy profile has no counter yet, so seed it from the live zone count.
		var currentCount int
		if profile.WatchZoneCount == nil {
			existing, lerr := h.store.GetByUserID(ctx, userID)
			if lerr != nil {
				return false, fmt.Errorf("lazy-init zone count: %w", lerr)
			}
			currentCount = len(existing)
		} else {
			currentCount = *profile.WatchZoneCount
		}

		if currentCount >= limit {
			return false, nil
		}

		newCount := currentCount + 1
		updated := *profile
		updated.WatchZoneCount = &newCount

		err = h.profileCAS.UpdateZoneCountWithCAS(ctx, userID, &updated, etag)
		if err == nil {
			return true, nil
		}
		if errors.Is(err, platform.ErrCASPreconditionFailed) {
			continue
		}
		return false, fmt.Errorf("quota CAS replace: %w", err)
	}
	// Exhausted retries: conservative 403.
	return false, nil
}

// boundaryCoordinates re-encodes the ring into the applications package's
// Coordinate type, because applications cannot import watchzones.
func boundaryCoordinates(b Boundary) []applications.Coordinate {
	out := make([]applications.Coordinate, len(b))
	for i, v := range b {
		out[i] = applications.Coordinate{Longitude: v.Longitude, Latitude: v.Latitude}
	}
	return out
}

func boolOrTrue(p *bool) bool {
	if p == nil {
		return true
	}
	return *p
}

func (h *handler) writeCreated(w http.ResponseWriter, r *http.Request, location string, v any) {
	body, err := httputil.EncodeJSON(v)
	if err != nil {
		h.serverError(w, r, "encode response", err)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Location", location)
	w.WriteHeader(http.StatusCreated)
	if _, err := w.Write(body); err != nil {
		h.logger.ErrorContext(r.Context(), "write response", "error", err)
	}
}

// parseBrowseTags resolves ?tags= and ?groups= (comma-separated keys, empty
// items ignored) to the browse tag filter: the groups' tags joined with the
// tags, deduplicated, in vocabulary order. It is nil when neither is given. An
// unknown key writes a 400 and returns false.
func (h *handler) parseBrowseTags(w http.ResponseWriter, r *http.Request) ([]string, bool) {
	tags := splitKeys(r.URL.Query().Get("tags"))
	groups := splitKeys(r.URL.Query().Get("groups"))
	if code, message := validateWorkTagKeys(tags, groups); code != "" {
		h.writeErrorCode(w, r, http.StatusBadRequest, code, message)
		return nil, false
	}
	return tagging.NormalizeTags(append(tagging.ExpandGroups(groups), tags...)), true
}

// browseTags resolves the tag filter for a zone browse request. The query
// parameters are always validated; they are used only when the zone's saved
// filter is inactive. The saved filter is active for an effective paid Pro caller
// on a zone with a non-empty effective filter, and then replaces them. The
// profile is read only for such zones.
func (h *handler) browseTags(w http.ResponseWriter, r *http.Request, userID string, zone WatchZone) ([]string, bool) {
	queryTags, ok := h.parseBrowseTags(w, r)
	if !ok {
		return nil, false
	}
	zoneTags := zone.EffectiveWorkTags()
	if len(zoneTags) == 0 {
		return queryTags, true
	}
	profile, err := h.profiles.Get(r.Context(), userID)
	if err != nil {
		h.serverError(w, r, "load profile for work filter", err)
		return nil, false
	}
	if profile == nil || !profile.EffectiveTier(h.now()).IsPaidPro() {
		return queryTags, true
	}
	return tagging.NormalizeTags(zoneTags), true
}

func splitKeys(raw string) []string {
	var keys []string
	for _, k := range strings.Split(raw, ",") {
		if k = strings.TrimSpace(k); k != "" {
			keys = append(keys, k)
		}
	}
	return keys
}
