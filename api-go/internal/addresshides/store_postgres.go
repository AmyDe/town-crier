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
const previewQuery = `SELECT planit_name, address, app_state, start_date, decided_date
FROM applications
WHERE authority_code = $1 AND address_key(address) = address_key($2) AND address_key($2) <> ''
ORDER BY ` + applications.RecentRealDateOrder

// Preview returns the applications that a rule for address in the authority
// covers, ordered by applications.RecentRealDateOrder. An address with no ASCII
// letter or digit matches nothing.
func (s *PostgresStore) Preview(ctx context.Context, authorityCode, address string) ([]Match, error) {
	rows, err := s.pool.Query(ctx, previewQuery, authorityCode, address)
	if err != nil {
		return nil, fmt.Errorf("query address matches in %q: %w", authorityCode, err)
	}
	matches, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Match, error) {
		var m Match
		err := row.Scan(&m.PlanitName, &m.Address, &m.AppState, &m.StartDate, &m.DecidedDate)
		return m, err
	})
	if err != nil {
		return nil, fmt.Errorf("read address matches in %q: %w", authorityCode, err)
	}
	return matches, nil
}

const (
	hideColumns = "id, authority_code, address, note, created_at"

	insertHideQuery = `INSERT INTO address_hides (authority_code, address, address_key, note)
VALUES ($1, $2, address_key($2), $3)
ON CONFLICT (authority_code, address_key) DO NOTHING
RETURNING ` + hideColumns

	existingHideQuery = "SELECT " + hideColumns +
		" FROM address_hides WHERE authority_code = $1 AND address_key = address_key($2)"
)

func scanHide(row pgx.Row, extra ...any) (Hide, error) {
	var h Hide
	dest := append([]any{&h.ID, &h.AuthorityCode, &h.Address, &h.Note, &h.CreatedAt}, extra...)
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

const listHidesQuery = `SELECT ` + hideColumns + `,
  (SELECT count(*) FROM applications a
   WHERE a.authority_code = h.authority_code AND address_key(a.address) = h.address_key)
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

const hiddenQuery = `SELECT EXISTS (SELECT 1 FROM address_hides
WHERE authority_code = $1 AND address_key = address_key($2))`

// Hidden reports whether a rule covers address in the authority.
func (s *PostgresStore) Hidden(ctx context.Context, authorityCode, address string) (bool, error) {
	var hidden bool
	if err := s.pool.QueryRow(ctx, hiddenQuery, authorityCode, address).Scan(&hidden); err != nil {
		return false, fmt.Errorf("check address hide in %q: %w", authorityCode, err)
	}
	return hidden, nil
}
