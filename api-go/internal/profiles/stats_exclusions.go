package profiles

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/jackc/pgx/v5"
)

// ErrInvalidDomain means a value is not a plain DNS domain name.
var ErrInvalidDomain = errors.New("profiles: invalid domain")

var domainPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)

// NormalizeExcludedDomain trims, lower-cases and strips one leading "@" from
// raw, returning ErrInvalidDomain unless the result is a dotted DNS name.
func NormalizeExcludedDomain(raw string) (string, error) {
	d := strings.ToLower(strings.TrimSpace(raw))
	d = strings.TrimPrefix(d, "@")
	if len(d) > 253 || !domainPattern.MatchString(d) {
		return "", fmt.Errorf("%w: %q", ErrInvalidDomain, raw)
	}
	return d, nil
}

// ExcludedDomain is an email domain whose accounts are left out of admin stats.
type ExcludedDomain struct {
	Domain    string
	CreatedAt time.Time
}

// ExcludedUserIDs returns the user ids of every account excluded from stats, by
// flag or by email domain.
func (s *PostgresAdminStore) ExcludedUserIDs(ctx context.Context) ([]string, error) {
	rows, err := s.db.Query(ctx, pgExcludedUserIDsQuery)
	if err != nil {
		return nil, fmt.Errorf("query excluded user ids: %w", err)
	}
	return collectStrings(rows, "excluded user ids")
}

// ExcludedAmong returns the subset of userIDs excluded from stats.
func (s *PostgresAdminStore) ExcludedAmong(ctx context.Context, userIDs []string) (map[string]bool, error) {
	out := make(map[string]bool)
	if len(userIDs) == 0 {
		return out, nil
	}
	rows, err := s.db.Query(ctx, pgExcludedAmongQuery, userIDs)
	if err != nil {
		return nil, fmt.Errorf("query excluded among users: %w", err)
	}
	ids, err := collectStrings(rows, "excluded among users")
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		out[id] = true
	}
	return out, nil
}

func collectStrings(rows pgx.Rows, what string) ([]string, error) {
	defer rows.Close()
	var out []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, fmt.Errorf("scan %s: %w", what, err)
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%s rows: %w", what, err)
	}
	return out, nil
}

const pgSetExcludeFromStatsQuery = "UPDATE users SET exclude_from_stats = $2 WHERE user_id = $1 RETURNING email"

// SetExcludeFromStats sets the exclude_from_stats flag with a column-scoped
// update, leaving version and every other column untouched, and returns the
// account's email (nil when it has none). It returns ErrNotFound when no such
// user exists.
func (s *PostgresAdminStore) SetExcludeFromStats(ctx context.Context, userID string, excluded bool) (*string, error) {
	var email *string
	err := s.db.QueryRow(ctx, pgSetExcludeFromStatsQuery, userID, excluded).Scan(&email)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("set exclude from stats: %w", err)
	}
	return email, nil
}

// AddExcludedDomain adds a normalised domain; adding an existing one is a no-op.
func (s *PostgresAdminStore) AddExcludedDomain(ctx context.Context, domain string) error {
	if _, err := s.db.Exec(ctx, "INSERT INTO stats_excluded_domains (domain) VALUES ($1) ON CONFLICT DO NOTHING", domain); err != nil {
		return fmt.Errorf("add excluded domain: %w", err)
	}
	return nil
}

// RemoveExcludedDomain removes a domain, returning ErrNotFound when it is not listed.
func (s *PostgresAdminStore) RemoveExcludedDomain(ctx context.Context, domain string) error {
	tag, err := s.db.Exec(ctx, "DELETE FROM stats_excluded_domains WHERE domain = $1", domain)
	if err != nil {
		return fmt.Errorf("remove excluded domain: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ListExcludedDomains returns every excluded domain ordered by name.
func (s *PostgresAdminStore) ListExcludedDomains(ctx context.Context) ([]ExcludedDomain, error) {
	rows, err := s.db.Query(ctx, "SELECT domain, created_at FROM stats_excluded_domains ORDER BY domain")
	if err != nil {
		return nil, fmt.Errorf("list excluded domains: %w", err)
	}
	defer rows.Close()
	var out []ExcludedDomain
	for rows.Next() {
		var d ExcludedDomain
		if err := rows.Scan(&d.Domain, &d.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan excluded domain: %w", err)
		}
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("excluded domain rows: %w", err)
	}
	return out, nil
}

// StripeGrants returns the active-or-grace Stripe and Google Play ledger grants
// of the given users, keyed by user id.
func (s *PostgresAdminStore) StripeGrants(ctx context.Context, userIDs []string) (map[string][]entitlements.Grant, error) {
	grants, err := entitlements.NewPostgresStore().StoreGrantsByUsers(ctx, s.db, userIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[string][]entitlements.Grant)
	for _, g := range grants {
		out[g.UserID] = append(out[g.UserID], g)
	}
	return out, nil
}
