package profiles

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// PostgresAdminStore serves the admin surface's cross-user profile operations.
type PostgresAdminStore struct {
	db querier
}

// NewPostgresAdminStore returns an admin store over the given pgx pool (or any
// querier).
func NewPostgresAdminStore(db querier) *PostgresAdminStore {
	return &PostgresAdminStore{db: db}
}

func collectUsers(rows pgx.Rows) ([]*UserProfile, error) {
	defer rows.Close()
	var profiles []*UserProfile
	for rows.Next() {
		p, _, err := scanUserRow(rows)
		if err != nil {
			return nil, err
		}
		profiles = append(profiles, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return profiles, nil
}

const pgAdminSelectCols = "SELECT " + userSelectCols + " FROM users "

// GetByEmail returns the profile whose email matches exactly, or ErrNotFound.
// Email is not unique at the schema level (e.g. an account deleted and
// recreated can leave a stale row behind), so the query orders by created_at
// descending to deterministically pick the most-recently-created row — the
// live account — rather than letting Postgres return an arbitrary match.
// created_at alone is not a unique tiebreak: the 0016 backfill stamped every
// pre-existing row with the same migration-run timestamp, so two duplicate
// rows from before that migration can tie on created_at. user_id (the primary
// key) breaks the tie deterministically, same as List's compound sort.
func (s *PostgresAdminStore) GetByEmail(ctx context.Context, email string) (*UserProfile, error) {
	rows, err := s.db.Query(ctx, pgAdminSelectCols+"WHERE email = $1 ORDER BY created_at DESC, user_id DESC LIMIT 1", email)
	if err != nil {
		return nil, fmt.Errorf("query profile by email: %w", err)
	}
	profiles, err := collectUsers(rows)
	if err != nil {
		return nil, fmt.Errorf("decode profile by email: %w", err)
	}
	if len(profiles) == 0 {
		return nil, ErrNotFound
	}
	return profiles[0], nil
}

// GetByOriginalTransactionID returns the profile whose Apple original
// transaction id matches, or ErrNotFound. It matches either the subscription
// original_transaction_id or the lifetime_original_transaction_id column. The
// App Store Server Notification webhook locates the subscriber by this
// cross-user lookup.
func (s *PostgresAdminStore) GetByOriginalTransactionID(ctx context.Context, originalTransactionID string) (*UserProfile, error) {
	rows, err := s.db.Query(ctx, pgAdminSelectCols+"WHERE original_transaction_id = $1 OR lifetime_original_transaction_id = $1 LIMIT 1", originalTransactionID)
	if err != nil {
		return nil, fmt.Errorf("query profile by original transaction id: %w", err)
	}
	profiles, err := collectUsers(rows)
	if err != nil {
		return nil, fmt.Errorf("decode profile by original transaction id: %w", err)
	}
	if len(profiles) == 0 {
		return nil, ErrNotFound
	}
	return profiles[0], nil
}

// GetByAppAccountToken returns the profile holding the app account token, or
// ErrNotFound, also for a token that is not a UUID.
func (s *PostgresAdminStore) GetByAppAccountToken(ctx context.Context, token string) (*UserProfile, error) {
	id, err := uuid.Parse(token)
	if err != nil {
		return nil, ErrNotFound
	}
	rows, err := s.db.Query(ctx, pgAdminSelectCols+"WHERE app_account_token = $1", id.String())
	if err != nil {
		return nil, fmt.Errorf("query profile by app account token: %w", err)
	}
	profiles, err := collectUsers(rows)
	if err != nil {
		return nil, fmt.Errorf("decode profile by app account token: %w", err)
	}
	if len(profiles) == 0 {
		return nil, ErrNotFound
	}
	return profiles[0], nil
}

// ByDigestDay returns every profile whose configured digest day matches day
// and whose weekly digest ledger is unset or older than notSentSince. The digest
// day is stored as the int weekday value (Sunday=0 … Saturday=6).
func (s *PostgresAdminStore) ByDigestDay(ctx context.Context, day time.Weekday, notSentSince time.Time) ([]*UserProfile, error) {
	rows, err := s.db.Query(ctx,
		pgAdminSelectCols+"WHERE digest_day = $1 AND (last_weekly_digest_at IS NULL OR last_weekly_digest_at < $2) ORDER BY user_id",
		int(day), notSentSince)
	if err != nil {
		return nil, fmt.Errorf("query profiles by digest day: %w", err)
	}
	profiles, err := collectUsers(rows)
	if err != nil {
		return nil, fmt.Errorf("decode profiles by digest day: %w", err)
	}
	return profiles, nil
}

// MarkWeeklyDigestSent records that the weekly digest reached userID at the
// given time. The column-scoped update leaves version and every other column
// untouched. It returns ErrNotFound when no such user exists.
func (s *PostgresAdminStore) MarkWeeklyDigestSent(ctx context.Context, userID string, at time.Time) error {
	tag, err := s.db.Exec(ctx, "UPDATE users SET last_weekly_digest_at = $2 WHERE user_id = $1", userID, at)
	if err != nil {
		return fmt.Errorf("mark weekly digest sent: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// A grant ends at the later of period_end and grace_until, or at last_event_at
// when revoked. An expired grant takes the latest of all three: the ledger
// backfill and sweep expire grants without moving last_event_at.
const pgDormantQuery = pgAdminSelectCols + `u WHERE last_active_at_epoch < $1 AND NOT EXISTS (
	SELECT 1 FROM subscription_grants g WHERE g.user_id = u.user_id AND CASE g.status
		WHEN 'revoked' THEN g.last_event_at
		WHEN 'expired' THEN GREATEST(g.last_event_at, g.period_end, g.grace_until)
		ELSE GREATEST(g.period_end, g.grace_until)
	END > $2)`

// Dormant returns every profile last active strictly before cutoff that holds
// no subscription grant ending after planEndedAfter. The filter runs
// server-side on last_active_at_epoch (the numeric Unix-millisecond mirror)
// which sorts unambiguously — the Go-side LastActiveAt.Before(cutoff) check
// below is the final authority (it guards against any residual clock drift or
// NULL epoch).
func (s *PostgresAdminStore) Dormant(ctx context.Context, cutoff, planEndedAfter time.Time) ([]*UserProfile, error) {
	rows, err := s.db.Query(ctx, pgDormantQuery, cutoff.UnixMilli(), planEndedAfter)
	if err != nil {
		return nil, fmt.Errorf("query dormant profiles: %w", err)
	}
	candidates, err := collectUsers(rows)
	if err != nil {
		return nil, fmt.Errorf("decode dormant profiles: %w", err)
	}
	dormant := make([]*UserProfile, 0, len(candidates))
	for _, p := range candidates {
		if p.LastActiveAt.Before(cutoff) {
			dormant = append(dormant, p)
		}
	}
	return dormant, nil
}

// LapsedPaid returns every profile whose stored tier is paid but whose
// EffectiveTier(now) has collapsed to Free. It loads paid-tier rows in SQL, then
// applies the domain rule in Go so the expiry/grace-period logic is never
// re-expressed in SQL.
func (s *PostgresAdminStore) LapsedPaid(ctx context.Context, now time.Time) ([]*UserProfile, error) {
	rows, err := s.db.Query(ctx, pgAdminSelectCols+"WHERE tier != 'Free'")
	if err != nil {
		return nil, fmt.Errorf("query lapsed paid profiles: %w", err)
	}
	candidates, err := collectUsers(rows)
	if err != nil {
		return nil, fmt.Errorf("decode lapsed paid profiles: %w", err)
	}
	lapsed := make([]*UserProfile, 0)
	for _, p := range candidates {
		if p.Tier.IsPaid() && p.EffectiveTier(now) == TierFree {
			lapsed = append(lapsed, p)
		}
	}
	return lapsed, nil
}

// PaidCandidates loads every stats-counted profile whose stored tier is paid
// (tier != 'Free'), unfiltered by expiry: the caller classifies each in Go via
// EffectiveTier(now) so the expiry/grace rule is never re-expressed in SQL.
// Accounts excluded from stats are omitted.
func (s *PostgresAdminStore) PaidCandidates(ctx context.Context) ([]*UserProfile, error) {
	rows, err := s.db.Query(ctx, pgPaidCandidatesQuery)
	if err != nil {
		return nil, fmt.Errorf("query paid candidates: %w", err)
	}
	candidates, err := collectUsers(rows)
	if err != nil {
		return nil, fmt.Errorf("decode paid candidates: %w", err)
	}
	return candidates, nil
}

// RecentSignup identifies the single most-recently-created user for the admin
// stats "signups" block. Email is nil when the account has none (e.g. a
// Sign-in-with-Apple user who withheld it).
type RecentSignup struct {
	UserID    string
	Email     *string
	CreatedAt time.Time
}

// UserStats is the admin-dashboard aggregate over stats-counted users (those
// not excluded by flag or domain): whole-base counts computed in SQL and
// returned as a plain struct. The paying breakdown is deliberately NOT here; it
// is classified in Go from PaidCandidates via EffectiveTier. now is injected by
// the caller (never SQL now()).
type UserStats struct {
	Total            int
	ByTier           map[string]int
	Signups24h       int
	Signups7d        int
	Signups30d       int
	MostRecent       *RecentSignup
	Active24h        int
	Active7d         int
	ZeroWatchZones   int
	NoEmail          int
	TotalWatchZones  int
	ExcludedByDomain int
	ExcludedByFlag   int
}

// pgExcludedDomainMatch is true when the exact domain of u.email (the part after
// the last @) is listed in stats_excluded_domains. A NULL or @-less email never
// matches.
const pgExcludedDomainMatch = `EXISTS (SELECT 1 FROM stats_excluded_domains d WHERE d.domain = lower(substring(u.email from '@([^@]*)$')))`

// pgExcluded is the single definition of "excluded from stats", evaluated at
// query time against a users row aliased as u.
const pgExcluded = `(u.exclude_from_stats OR ` + pgExcludedDomainMatch + `)`

const pgPaidCandidatesQuery = "SELECT " + userSelectCols + " FROM users u WHERE tier != 'Free' AND NOT " + pgExcluded

// pgUserStatsScalarQuery computes the scalar aggregates in one pass. The signup
// and activity windows compare against caller-supplied cutoffs ($1 = now-24h,
// $2 = now-7d, $3 = now-30d). Column order MUST match the scan in UserStats.
const pgUserStatsScalarQuery = `
SELECT
    count(*),
    count(*) FILTER (WHERE u.created_at > $1),
    count(*) FILTER (WHERE u.created_at > $2),
    count(*) FILTER (WHERE u.created_at > $3),
    count(*) FILTER (WHERE u.last_active_at > $1),
    count(*) FILTER (WHERE u.last_active_at > $2),
    count(*) FILTER (WHERE u.email IS NULL)
FROM users u
WHERE NOT ` + pgExcluded

const pgUserStatsTierQuery = "SELECT u.tier, count(*) FROM users u WHERE NOT " + pgExcluded + " GROUP BY u.tier"

const pgUserStatsMostRecentQuery = "SELECT u.user_id, u.email, u.created_at FROM users u WHERE NOT " + pgExcluded + " ORDER BY u.created_at DESC LIMIT 1"

// pgUserStatsZonesQuery counts real watch_zones rows, not the cached
// users.watch_zone_count. Column order: users with no zones, total zones.
const pgUserStatsZonesQuery = `
SELECT
    count(*) FILTER (WHERE s.zones = 0),
    COALESCE(sum(s.zones), 0)::bigint
FROM (
    SELECT (SELECT count(*) FROM watch_zones z WHERE z.user_id = u.user_id) AS zones
    FROM users u
    WHERE NOT ` + pgExcluded + `
) s`

// pgUserStatsExcludedQuery splits excluded accounts by cause with no double
// counting: a domain match wins over the flag. Column order: by domain, by flag.
const pgUserStatsExcludedQuery = `
SELECT
    count(*) FILTER (WHERE s.by_domain),
    count(*) FILTER (WHERE s.by_flag AND NOT s.by_domain)
FROM (
    SELECT u.exclude_from_stats AS by_flag, ` + pgExcludedDomainMatch + ` AS by_domain
    FROM users u
) s`

const pgExcludedUserIDsQuery = "SELECT u.user_id FROM users u WHERE " + pgExcluded + " ORDER BY u.user_id"

const pgExcludedAmongQuery = "SELECT u.user_id FROM users u WHERE u.user_id = ANY($1) AND " + pgExcluded

// UserStats returns the aggregate for GET /v1/admin/stats and the subscription
// webhook totals over stats-counted users. now is the caller's clock; the 24h/7d/30d cutoffs are derived from it
// in Go so the SQL carries no now().
func (s *PostgresAdminStore) UserStats(ctx context.Context, now time.Time) (UserStats, error) {
	cutoff24h := now.Add(-24 * time.Hour)
	cutoff7d := now.Add(-7 * 24 * time.Hour)
	cutoff30d := now.Add(-30 * 24 * time.Hour)

	scalarRows, err := s.db.Query(ctx, pgUserStatsScalarQuery, cutoff24h, cutoff7d, cutoff30d)
	if err != nil {
		return UserStats{}, fmt.Errorf("query user stats: %w", err)
	}
	stats, err := pgx.CollectExactlyOneRow(scalarRows, func(row pgx.CollectableRow) (UserStats, error) {
		var us UserStats
		if scanErr := row.Scan(
			&us.Total,
			&us.Signups24h, &us.Signups7d, &us.Signups30d,
			&us.Active24h, &us.Active7d,
			&us.NoEmail,
		); scanErr != nil {
			return UserStats{}, scanErr
		}
		return us, nil
	})
	if err != nil {
		return UserStats{}, fmt.Errorf("scan user stats: %w", err)
	}
	stats.ByTier = map[string]int{"Free": 0, "Personal": 0, "Pro": 0}

	tierRows, err := s.db.Query(ctx, pgUserStatsTierQuery)
	if err != nil {
		return UserStats{}, fmt.Errorf("query user stats tiers: %w", err)
	}
	defer tierRows.Close()
	for tierRows.Next() {
		var (
			tier  string
			count int
		)
		if scanErr := tierRows.Scan(&tier, &count); scanErr != nil {
			return UserStats{}, fmt.Errorf("scan user stats tier: %w", scanErr)
		}
		stats.ByTier[tier] = count
	}
	if scanErr := tierRows.Err(); scanErr != nil {
		return UserStats{}, fmt.Errorf("user stats tier rows: %w", scanErr)
	}

	recent, err := s.mostRecentSignup(ctx)
	if err != nil {
		return UserStats{}, err
	}
	stats.MostRecent = recent

	zoneRows, err := s.db.Query(ctx, pgUserStatsZonesQuery)
	if err != nil {
		return UserStats{}, fmt.Errorf("query user stats watch zones: %w", err)
	}
	if stats.ZeroWatchZones, stats.TotalWatchZones, err = collectTwoInts(zoneRows); err != nil {
		return UserStats{}, fmt.Errorf("scan user stats watch zones: %w", err)
	}

	excludedRows, err := s.db.Query(ctx, pgUserStatsExcludedQuery)
	if err != nil {
		return UserStats{}, fmt.Errorf("query user stats exclusions: %w", err)
	}
	if stats.ExcludedByDomain, stats.ExcludedByFlag, err = collectTwoInts(excludedRows); err != nil {
		return UserStats{}, fmt.Errorf("scan user stats exclusions: %w", err)
	}
	return stats, nil
}

func collectTwoInts(rows pgx.Rows) (first, second int, err error) {
	type pair struct{ a, b int }
	p, err := pgx.CollectExactlyOneRow(rows, func(row pgx.CollectableRow) (pair, error) {
		var v pair
		return v, row.Scan(&v.a, &v.b)
	})
	return p.a, p.b, err
}

// mostRecentSignup reads the newest-created stats-counted user, returning nil
// (not an error) when there is none.
func (s *PostgresAdminStore) mostRecentSignup(ctx context.Context) (*RecentSignup, error) {
	rows, err := s.db.Query(ctx, pgUserStatsMostRecentQuery)
	if err != nil {
		return nil, fmt.Errorf("query most recent signup: %w", err)
	}
	defer rows.Close()
	if !rows.Next() {
		if scanErr := rows.Err(); scanErr != nil {
			return nil, fmt.Errorf("most recent signup rows: %w", scanErr)
		}
		return nil, nil //nolint:nilnil // an empty user base has no most-recent signup
	}
	var r RecentSignup
	if scanErr := rows.Scan(&r.UserID, &r.Email, &r.CreatedAt); scanErr != nil {
		return nil, fmt.Errorf("scan most recent signup: %w", scanErr)
	}
	return &r, nil
}

// Save has the same version-checked semantics as PostgresStore.Save.
func (s *PostgresAdminStore) Save(ctx context.Context, p *UserProfile) error {
	return saveProfile(ctx, s.db, p)
}

// listCursor is the keyset pagination cursor for List. It carries the
// (created_at, user_id) pair of the last row on the previous page — the same
// compound key List orders by — so paging is stable even when many rows share
// a created_at (the migration backfill gives every pre-existing row the same
// timestamp, so user_id is the essential tiebreak).
type listCursor struct {
	CreatedAt  time.Time
	LastUserID string
}

// encodeListCursor renders the cursor as base64url("<createdAt RFC3339Nano>|<userID>")
// so it is opaque to callers. created_at is encoded first: it never contains a
// "|", so decodeListCursor can split on the first separator and keep any "|" in
// the user id (auth0|..., apple|...) intact.
func encodeListCursor(createdAt time.Time, lastUserID string) string {
	raw := createdAt.UTC().Format(time.RFC3339Nano) + "|" + lastUserID
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func decodeListCursor(token string) (listCursor, error) {
	b, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return listCursor{}, fmt.Errorf("decode list cursor: %w", err)
	}
	parts := strings.SplitN(string(b), "|", 2)
	if len(parts) != 2 {
		return listCursor{}, fmt.Errorf("decode list cursor: malformed cursor %q", string(b))
	}
	createdAt, err := time.Parse(time.RFC3339Nano, parts[0])
	if err != nil {
		return listCursor{}, fmt.Errorf("decode list cursor: parse created_at: %w", err)
	}
	return listCursor{CreatedAt: createdAt, LastUserID: parts[1]}, nil
}

// List returns one page of profiles ordered by (created_at, user_id) — oldest
// created first, so newly-created users naturally appear at the bottom of the
// list — optionally filtered by a case-insensitive email substring. An empty
// continuationToken starts from the first page; a non-empty token resumes after
// the (created_at, user_id) pair of the previous page's last row via a compound
// keyset guard.
func (s *PostgresAdminStore) List(ctx context.Context, emailSearch string, pageSize int, continuationToken string) (Page, error) {
	var cursor listCursor
	hasCursor := continuationToken != ""
	if hasCursor {
		var err error
		cursor, err = decodeListCursor(continuationToken)
		if err != nil {
			return Page{}, fmt.Errorf("list profiles: %w", err)
		}
	}

	// All four branches order by the compound (created_at, user_id) key; the two
	// cursor branches add the row-value keyset guard, shifting param numbering.
	const orderLimit = " ORDER BY created_at, user_id LIMIT "
	var (
		sql  string
		args []any
	)
	switch {
	case emailSearch != "" && hasCursor:
		sql = pgAdminSelectCols + "WHERE email ILIKE $1 AND (created_at, user_id) > ($2, $3)" + orderLimit + "$4"
		args = []any{"%" + emailSearch + "%", cursor.CreatedAt, cursor.LastUserID, pageSize}
	case emailSearch != "":
		sql = pgAdminSelectCols + "WHERE email ILIKE $1" + orderLimit + "$2"
		args = []any{"%" + emailSearch + "%", pageSize}
	case hasCursor:
		sql = pgAdminSelectCols + "WHERE (created_at, user_id) > ($1, $2)" + orderLimit + "$3"
		args = []any{cursor.CreatedAt, cursor.LastUserID, pageSize}
	default:
		sql = pgAdminSelectCols + strings.TrimPrefix(orderLimit, " ") + "$1"
		args = []any{pageSize}
	}

	rows, err := s.db.Query(ctx, sql, args...)
	if err != nil {
		return Page{}, fmt.Errorf("list profiles: %w", err)
	}
	profiles, err := collectUsers(rows)
	if err != nil {
		return Page{}, fmt.Errorf("list profiles: decode: %w", err)
	}

	nextToken := ""
	if len(profiles) == pageSize {
		last := profiles[len(profiles)-1]
		nextToken = encodeListCursor(last.CreatedAt, last.UserID)
	}

	return Page{Profiles: profiles, ContinuationToken: nextToken}, nil
}
