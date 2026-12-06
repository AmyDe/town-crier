package addresshides

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AmyDe/town-crier/api-go/internal/applications"
)

// PostgresStore reads and writes the address_hides table.
type PostgresStore struct {
	pool *pgxpool.Pool
}

// NewPostgresStore returns a store over the pool.
func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

// The empty-key guard stops an address of punctuation alone from matching every
// application that has no address.
const previewQuery = `SELECT authority_code, planit_name, address, app_state, start_date, decided_date
FROM applications
WHERE authority_code = $1 AND address_key(address) = address_key($2) AND address_key($2) <> ''
ORDER BY ` + applications.RecentRealDateOrder

// Preview returns the applications that a rule for address in the authority
// covers, ordered by applications.RecentRealDateOrder. An address with no ASCII
// letter or digit matches nothing.
func (s *PostgresStore) Preview(ctx context.Context, authorityCode, address string) ([]Match, error) {
	matches, err := s.collectMatches(ctx, previewQuery, authorityCode, address)
	if err != nil {
		return nil, fmt.Errorf("address matches in %q: %w", authorityCode, err)
	}
	return matches, nil
}

var previewPostcodeQuery = `SELECT authority_code, planit_name, address, app_state, start_date, decided_date
FROM applications a
WHERE ` + applications.PostcodeCandidates("$1::text", "a.address", "a.postcode") + `
  AND ` + applications.PostcodeRuleCovers("$1::text", "$2::text", "a.address", "a.postcode") + `
ORDER BY ` + applications.RecentRealDateOrder

// PreviewPostcode returns the applications that a postcode rule covers, ordered
// by applications.RecentRealDateOrder. postcodeKey and numberKey must come from
// NormalisePostcode and NormaliseNumber.
func (s *PostgresStore) PreviewPostcode(ctx context.Context, postcodeKey, numberKey string) ([]Match, error) {
	matches, err := s.collectMatches(ctx, previewPostcodeQuery, postcodeKey, numberKey)
	if err != nil {
		return nil, fmt.Errorf("postcode rule matches: %w", err)
	}
	return matches, nil
}

func (s *PostgresStore) collectMatches(ctx context.Context, query string, args ...any) ([]Match, error) {
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Match, error) {
		var m Match
		err := row.Scan(&m.AuthorityCode, &m.PlanitName, &m.Address, &m.AppState, &m.StartDate, &m.DecidedDate)
		return m, err
	})
}

const (
	hideColumns = "id, coalesce(authority_code, ''), coalesce(address, ''), coalesce(postcode_key, ''), coalesce(number_key, ''), note, created_at"

	insertHideQuery = `INSERT INTO address_hides (authority_code, address, address_key, note)
VALUES ($1, $2, address_key($2), $3)
ON CONFLICT (authority_code, address_key) DO NOTHING
RETURNING ` + hideColumns

	existingHideQuery = "SELECT " + hideColumns +
		" FROM address_hides WHERE authority_code = $1 AND address_key = address_key($2)"

	insertPostcodeHideQuery = `INSERT INTO address_hides (postcode_key, number_key, note)
VALUES ($1, $2, $3)
ON CONFLICT (postcode_key, number_key) DO NOTHING
RETURNING ` + hideColumns

	existingPostcodeHideQuery = "SELECT " + hideColumns +
		" FROM address_hides WHERE postcode_key = $1 AND number_key = $2"
)

func scanHide(row pgx.Row, extra ...any) (Hide, error) {
	var h Hide
	dest := append([]any{&h.ID, &h.AuthorityCode, &h.Address, &h.PostcodeKey, &h.NumberKey, &h.Note, &h.CreatedAt}, extra...)
	if err := row.Scan(dest...); err != nil {
		return Hide{}, err
	}
	h.CreatedAt = h.CreatedAt.UTC()
	return h, nil
}

// Add stores a rule and reports true. When the authority already has a rule for
// the address, it returns that rule unchanged and reports false.
func (s *PostgresStore) Add(ctx context.Context, authorityCode, address, note string) (Hide, bool, error) {
	h, err := scanHide(s.pool.QueryRow(ctx, insertHideQuery, authorityCode, address, note))
	if err == nil {
		return h, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return Hide{}, false, fmt.Errorf("insert address hide in %q: %w", authorityCode, err)
	}
	h, err = scanHide(s.pool.QueryRow(ctx, existingHideQuery, authorityCode, address))
	if err != nil {
		return Hide{}, false, fmt.Errorf("read existing address hide in %q: %w", authorityCode, err)
	}
	return h, false, nil
}

// AddPostcode stores a postcode rule and reports true. When the rule already
// exists, it returns the stored rule unchanged and reports false. A rule that
// covers no application yet is stored all the same.
func (s *PostgresStore) AddPostcode(ctx context.Context, postcodeKey, numberKey, note string) (Hide, bool, error) {
	h, err := scanHide(s.pool.QueryRow(ctx, insertPostcodeHideQuery, postcodeKey, numberKey, note))
	if err == nil {
		return h, true, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return Hide{}, false, fmt.Errorf("insert postcode hide: %w", err)
	}
	h, err = scanHide(s.pool.QueryRow(ctx, existingPostcodeHideQuery, postcodeKey, numberKey))
	if err != nil {
		return Hide{}, false, fmt.Errorf("read existing postcode hide: %w", err)
	}
	return h, false, nil
}

var listHidesQuery = `SELECT ` + hideColumns + `,
  CASE WHEN h.postcode_key IS NULL
  THEN (SELECT count(*) FROM applications a
        WHERE a.authority_code = h.authority_code AND address_key(a.address) = h.address_key)
  ELSE (SELECT count(*) FROM applications a
        WHERE ` + applications.PostcodeCandidates("h.postcode_key", "a.address", "a.postcode") + `
          AND ` + applications.PostcodeRuleCovers("h.postcode_key", "h.number_key", "a.address", "a.postcode") + `)
  END
FROM address_hides h
ORDER BY created_at DESC, id DESC`

// List returns every rule, newest first, each with its current MatchCount.
func (s *PostgresStore) List(ctx context.Context) ([]Hide, error) {
	rows, err := s.pool.Query(ctx, listHidesQuery)
	if err != nil {
		return nil, fmt.Errorf("query address hides: %w", err)
	}
	hides, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Hide, error) {
		var count int
		h, err := scanHide(row, &count)
		h.MatchCount = count
		return h, err
	})
	if err != nil {
		return nil, fmt.Errorf("read address hides: %w", err)
	}
	return hides, nil
}

// Remove deletes the rule with the id and reports whether it existed.
func (s *PostgresStore) Remove(ctx context.Context, id int64) (bool, error) {
	tag, err := s.pool.Exec(ctx, "DELETE FROM address_hides WHERE id = $1", id)
	if err != nil {
		return false, fmt.Errorf("delete address hide %d: %w", id, err)
	}
	return tag.RowsAffected() > 0, nil
}

var hiddenQuery = `SELECT EXISTS (SELECT 1 FROM address_hides h
WHERE ` + applications.HideCovers("$1::text", "$2::text", "$3::text") + `)`

// Hidden reports whether a rule covers an application with the authority,
// address and postcode. The postcode may be empty.
func (s *PostgresStore) Hidden(ctx context.Context, authorityCode, address, postcode string) (bool, error) {
	var hidden bool
	if err := s.pool.QueryRow(ctx, hiddenQuery, authorityCode, address, postcode).Scan(&hidden); err != nil {
		return false, fmt.Errorf("check address hide in %q: %w", authorityCode, err)
	}
	return hidden, nil
}
