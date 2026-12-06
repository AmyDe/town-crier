package watchzones

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const pgUniqueViolationCode = "23505"

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolationCode
}

type querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Store is the full watch-zone store method set, accepted by cmd/api's wiring.
type Store interface {
	GetByUserID(ctx context.Context, userID string) ([]WatchZone, error)
	Get(ctx context.Context, userID, zoneID string) (WatchZone, error)
	Save(ctx context.Context, z WatchZone) error
	Delete(ctx context.Context, userID, zoneID string) error
	DeleteAllByUserID(ctx context.Context, userID string) error
	FindZonesContaining(ctx context.Context, latitude, longitude float64) ([]WatchZone, error)
}

var _ Store = (*PostgresStore)(nil)

// PostgresStore reads and writes watch zones in the Postgres `watch_zones` table.
type PostgresStore struct {
	db querier
}

// NewPostgresStore returns a store over the given pgx pool (or any querier).
func NewPostgresStore(db querier) *PostgresStore {
	return &PostgresStore{db: db}
}

// pgZoneColumns is the read projection. The order MUST match scanZone.
const pgZoneColumns = "id::text, user_id, name, ST_Y(location::geometry), " +
	"ST_X(location::geometry), radius_metres, created_at, " +
	"push_enabled, email_instant_enabled, ST_AsGeoJSON(boundary), " +
	"work_tags, work_tag_groups"

// scanZone applies the domain invariants (NewWatchZone, NewBoundary) to a row
// read from the database.
func scanZone(row pgx.Row) (WatchZone, error) {
	var (
		id, userID, name       string
		latitude, longitude    float64
		radiusMetres           float64
		createdAt              time.Time
		pushEnabled, emailFlag bool
		boundaryGeoJSON        *string
		workTags, workGroups   []string
	)
	if err := row.Scan(&id, &userID, &name, &latitude, &longitude, &radiusMetres,
		&createdAt, &pushEnabled, &emailFlag, &boundaryGeoJSON, &workTags, &workGroups); err != nil {
		return WatchZone{}, err
	}
	zone, err := NewWatchZone(id, userID, name, latitude, longitude, radiusMetres,
		createdAt, pushEnabled, emailFlag)
	if err != nil {
		return WatchZone{}, err
	}
	zone.WorkTags = nonNilStrings(workTags)
	zone.WorkTagGroups = nonNilStrings(workGroups)
	if boundaryGeoJSON != nil {
		boundary, err := decodeBoundaryGeoJSON(*boundaryGeoJSON)
		if err != nil {
			return WatchZone{}, fmt.Errorf("hydrate watch zone %q boundary: %w", id, err)
		}
		zone.Boundary = boundary
	}
	return zone, nil
}

func nonNilStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// nullIfEmpty binds an empty list as SQL NULL.
func nullIfEmpty(s []string) []string {
	if len(s) == 0 {
		return nil
	}
	return s
}

// boundaryGeoJSON is the GeoJSON Polygon wire representation of a Boundary
// ring: a single exterior ring, [longitude, latitude] coordinate order
// (GeoJSON/RFC 7946 convention). The store round-trips it as text for
// ST_GeomFromGeoJSON/ST_AsGeoJSON; the HTTP handlers use it directly in
// request and response bodies. Single outer ring only, like Boundary.
type boundaryGeoJSON struct {
	Type        string         `json:"type"`
	Coordinates [][][2]float64 `json:"coordinates"`
}

// boundaryToGeoJSON renders b as its GeoJSON Polygon wire representation, or
// nil for a circle zone (nil/empty Boundary) -- the "no shape" value at every
// layer that uses this type, matching a NULL boundary column here and a null
// "boundary" JSON field at the HTTP layer.
func boundaryToGeoJSON(b Boundary) *boundaryGeoJSON {
	if len(b) == 0 {
		return nil
	}
	ring := make([][2]float64, len(b))
	for i, v := range b {
		ring[i] = [2]float64{v.Longitude, v.Latitude}
	}
	return &boundaryGeoJSON{Type: "Polygon", Coordinates: [][][2]float64{ring}}
}

// vertices extracts the outer ring as raw, UNVALIDATED Coordinates -- callers
// must pass them through NewBoundary (directly, or via WithBoundary /
// WithUpdates) before trusting them as a valid shape.
func (g boundaryGeoJSON) vertices() []Coordinate {
	if len(g.Coordinates) == 0 {
		return nil
	}
	ring := g.Coordinates[0]
	out := make([]Coordinate, len(ring))
	for i, pt := range ring {
		out[i] = Coordinate{Longitude: pt[0], Latitude: pt[1]}
	}
	return out
}

// encodeBoundaryGeoJSON renders b as the GeoJSON text ST_GeomFromGeoJSON(...)
// expects. A nil or empty Boundary (a circle zone) encodes to a nil *string,
// which the caller binds as SQL NULL so ST_GeomFromGeoJSON(NULL)::geography
// also yields NULL -- clearing any previously-persisted boundary on update.
func encodeBoundaryGeoJSON(b Boundary) (*string, error) {
	g := boundaryToGeoJSON(b)
	if g == nil {
		return nil, nil
	}
	raw, err := json.Marshal(g)
	if err != nil {
		return nil, fmt.Errorf("encode boundary geojson: %w", err)
	}
	s := string(raw)
	return &s, nil
}

// decodeBoundaryGeoJSON parses ST_AsGeoJSON(boundary)'s text back into a
// Boundary, re-validating it through NewBoundary. raw is never the empty
// string in practice -- scanZone only calls this when the boundary column
// scanned non-NULL.
func decodeBoundaryGeoJSON(raw string) (Boundary, error) {
	var g boundaryGeoJSON
	if err := json.Unmarshal([]byte(raw), &g); err != nil {
		return nil, fmt.Errorf("decode boundary geojson: %w", err)
	}
	vertices := g.vertices()
	if len(vertices) == 0 {
		return nil, nil
	}
	return NewBoundary(vertices)
}

// scanZoneRow adapts scanZone to pgx.CollectRows over a multi-row result.
func scanZoneRow(row pgx.CollectableRow) (WatchZone, error) {
	return scanZone(row)
}

const pgGetByUserIDQuery = "SELECT " + pgZoneColumns +
	" FROM watch_zones WHERE user_id = $1 ORDER BY id"

// GetByUserID returns all of the user's zones, ordered by id for determinism.
func (s *PostgresStore) GetByUserID(ctx context.Context, userID string) ([]WatchZone, error) {
	rows, err := s.db.Query(ctx, pgGetByUserIDQuery, userID)
	if err != nil {
		return nil, fmt.Errorf("query watch zones for %q: %w", userID, err)
	}
	zones, err := pgx.CollectRows(rows, scanZoneRow)
	if err != nil {
		return nil, fmt.Errorf("query watch zones for %q: %w", userID, err)
	}
	return zones, nil
}

const pgGetZoneQuery = "SELECT " + pgZoneColumns +
	" FROM watch_zones WHERE user_id = $1 AND id = $2::uuid"

// Get point-reads a single zone. A miss surfaces as ErrNotFound.
func (s *PostgresStore) Get(ctx context.Context, userID, zoneID string) (WatchZone, error) {
	z, err := scanZone(s.db.QueryRow(ctx, pgGetZoneQuery, userID, zoneID))
	if errors.Is(err, pgx.ErrNoRows) {
		return WatchZone{}, ErrNotFound
	}
	if err != nil {
		return WatchZone{}, fmt.Errorf("read watch zone %q: %w", zoneID, err)
	}
	return z, nil
}

const pgSaveZoneQuery = `
INSERT INTO watch_zones (
	id, user_id, name, location, radius_metres,
	push_enabled, email_instant_enabled, created_at, boundary,
	work_tags, work_tag_groups
) VALUES (
	$1::uuid, $2, $3, ST_SetSRID(ST_MakePoint($4, $5), 4326)::geography,
	$6, $7, $8, $9, ST_GeomFromGeoJSON($10)::geography,
	$11, $12
)
ON CONFLICT (id) DO UPDATE SET
	user_id = EXCLUDED.user_id,
	name = EXCLUDED.name,
	location = EXCLUDED.location,
	radius_metres = EXCLUDED.radius_metres,
	push_enabled = EXCLUDED.push_enabled,
	email_instant_enabled = EXCLUDED.email_instant_enabled,
	created_at = EXCLUDED.created_at,
	boundary = EXCLUDED.boundary,
	work_tags = EXCLUDED.work_tags,
	work_tag_groups = EXCLUDED.work_tag_groups`

// Save upserts the zone keyed on its id, overwriting every column. A circle
// zone writes a NULL boundary, which clears any stored polygon. A name that the
// user already has on another zone returns ErrDuplicateName.
func (s *PostgresStore) Save(ctx context.Context, z WatchZone) error {
	boundaryGeoJSON, err := encodeBoundaryGeoJSON(z.Boundary)
	if err != nil {
		return fmt.Errorf("encode watch zone %q boundary: %w", z.ID, err)
	}
	_, err = s.db.Exec(ctx, pgSaveZoneQuery,
		z.ID, z.UserID, z.Name, z.Longitude, z.Latitude, z.RadiusMetres,
		z.PushEnabled, z.EmailInstantEnabled, z.CreatedAt, boundaryGeoJSON,
		nullIfEmpty(z.WorkTags), nullIfEmpty(z.WorkTagGroups),
	)
	if err != nil {
		if isUniqueViolation(err) {
			return ErrDuplicateName
		}
		return fmt.Errorf("upsert watch zone %q: %w", z.ID, err)
	}
	return nil
}

const pgDeleteZoneQuery = "DELETE FROM watch_zones WHERE user_id = $1 AND id = $2::uuid"

// Delete removes a zone. A miss surfaces as ErrNotFound.
func (s *PostgresStore) Delete(ctx context.Context, userID, zoneID string) error {
	tag, err := s.db.Exec(ctx, pgDeleteZoneQuery, userID, zoneID)
	if err != nil {
		return fmt.Errorf("delete watch zone %q: %w", zoneID, err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

const pgDeleteAllByUserIDQuery = "DELETE FROM watch_zones WHERE user_id = $1"

// DeleteAllByUserID removes every watch zone owned by the user (account-deletion
// cascade). Deleting zero rows is not an error.
func (s *PostgresStore) DeleteAllByUserID(ctx context.Context, userID string) error {
	if _, err := s.db.Exec(ctx, pgDeleteAllByUserIDQuery, userID); err != nil {
		return fmt.Errorf("delete all watch zones for %q: %w", userID, err)
	}
	return nil
}

const pgFindZonesContainingQuery = "SELECT " + pgZoneColumns +
	" FROM watch_zones WHERE " +
	"(boundary IS NULL AND ST_DWithin(location, ST_SetSRID(ST_MakePoint($1, $2), 4326)::geography, radius_metres)) " +
	"OR (boundary IS NOT NULL AND ST_Covers(boundary, ST_SetSRID(ST_MakePoint($1, $2), 4326)::geography)) " +
	"ORDER BY id"

// FindZonesContaining returns every watch zone (across all users, all authorities)
// that contains the point (latitude, longitude): a circle zone (boundary IS NULL)
// via ST_DWithin against its centre and radius, a custom-shape zone (boundary IS
// NOT NULL) via ST_Covers against its polygon. ST_Covers, not ST_Intersects or
// ST_Contains, is deliberate: the application is a point, and ST_Covers includes a
// point exactly on the boundary edge while being well-defined for geography. Each
// branch is served by its own GiST index (watch_zones_location_gist,
// watch_zones_boundary_gist) — the notify hot path. Zones are hydrated through
// NewWatchZone.
func (s *PostgresStore) FindZonesContaining(ctx context.Context, latitude, longitude float64) ([]WatchZone, error) {
	rows, err := s.db.Query(ctx, pgFindZonesContainingQuery, longitude, latitude)
	if err != nil {
		return nil, fmt.Errorf("find zones containing point: %w", err)
	}
	zones, err := pgx.CollectRows(rows, scanZoneRow)
	if err != nil {
		return nil, fmt.Errorf("find zones containing point: %w", err)
	}
	return zones, nil
}
