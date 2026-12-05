package applications

import (
	"context"
	"fmt"
	"time"
)

// AppKey identifies an application by the pair a poll event carries: the raw
// PlanIt uid and the authority code. A uid alone is not unique across
// authorities.
type AppKey struct {
	UID           string
	AuthorityCode string
}

// TagCandidate is the part of an untagged application the tagger needs.
type TagCandidate struct {
	Key         AppKey
	Description string
	AppType     string
}

// TagResult is the tagging outcome saved for one application.
type TagResult struct {
	Key       AppKey
	Tags      []string
	Dwellings int
	Version   int
}

// The filter keeps an application at three failed attempts out of the tagger's reach.
const untaggedFilter = "(a.work_tags IS NULL OR a.tag_version < $1) AND a.tag_attempts < 3"

const untaggedByKeysQuery = `
SELECT DISTINCT ON (a.authority_code, a.uid) a.uid, a.authority_code, a.description, COALESCE(a.app_type, '')
FROM applications a
JOIN unnest($2::text[], $3::text[]) AS k(uid, authority_code)
  ON a.uid = k.uid AND a.authority_code = k.authority_code
WHERE ` + untaggedFilter

// UntaggedByKeys returns the applications among keys that have no tags, or
// tags older than version, and fewer than three failed attempts.
func (s *PostgresStore) UntaggedByKeys(ctx context.Context, keys []AppKey, version int) ([]TagCandidate, error) {
	if len(keys) == 0 {
		return nil, nil
	}
	uids, codes := splitKeys(keys)
	return s.queryCandidates(ctx, untaggedByKeysQuery, version, uids, codes)
}

const untaggedRecentQuery = `
SELECT a.uid, a.authority_code, a.description, COALESCE(a.app_type, '')
FROM applications a
WHERE ` + untaggedFilter + ` AND a.start_date >= $2::date
ORDER BY a.start_date DESC, a.planit_name
LIMIT $3`

// UntaggedRecent returns up to limit untagged applications that started on or
// after since, newest first. Untagged has the same meaning as for UntaggedByKeys.
func (s *PostgresStore) UntaggedRecent(ctx context.Context, since time.Time, limit, version int) ([]TagCandidate, error) {
	if limit <= 0 {
		return nil, nil
	}
	return s.queryCandidates(ctx, untaggedRecentQuery, version, since.Format(time.DateOnly), limit)
}

func (s *PostgresStore) queryCandidates(ctx context.Context, query string, version int, args ...any) ([]TagCandidate, error) {
	rows, err := s.db.Query(ctx, query, append([]any{version}, args...)...)
	if err != nil {
		return nil, fmt.Errorf("query untagged applications: %w", err)
	}
	defer rows.Close()
	var out []TagCandidate
	for rows.Next() {
		var c TagCandidate
		if err := rows.Scan(&c.Key.UID, &c.Key.AuthorityCode, &c.Description, &c.AppType); err != nil {
			return nil, fmt.Errorf("scan untagged application: %w", err)
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read untagged applications: %w", err)
	}
	return out, nil
}

const saveTagsQuery = `
UPDATE applications
SET work_tags = $3, dwelling_count = $4, tag_version = $5, tagged_at = now()
WHERE uid = $1 AND authority_code = $2`

// SaveTags stores the tags, dwelling count and vocabulary version for each
// result and stamps tagged_at.
func (s *PostgresStore) SaveTags(ctx context.Context, results []TagResult) error {
	for _, r := range results {
		if _, err := s.db.Exec(ctx, saveTagsQuery, r.Key.UID, r.Key.AuthorityCode, r.Tags, r.Dwellings, r.Version); err != nil {
			return fmt.Errorf("save tags for application %q in %q: %w", r.Key.UID, r.Key.AuthorityCode, err)
		}
	}
	return nil
}

const recordTagFailureQuery = `
UPDATE applications a
SET tag_attempts = a.tag_attempts + 1
FROM unnest($1::text[], $2::text[]) AS k(uid, authority_code)
WHERE a.uid = k.uid AND a.authority_code = k.authority_code`

// RecordTagFailure counts one failed tagging attempt for each key.
func (s *PostgresStore) RecordTagFailure(ctx context.Context, keys []AppKey) error {
	if len(keys) == 0 {
		return nil
	}
	uids, codes := splitKeys(keys)
	if _, err := s.db.Exec(ctx, recordTagFailureQuery, uids, codes); err != nil {
		return fmt.Errorf("record tag failure: %w", err)
	}
	return nil
}

func splitKeys(keys []AppKey) (uids, codes []string) {
	uids = make([]string, len(keys))
	codes = make([]string, len(keys))
	for i, k := range keys {
		uids[i], codes[i] = k.UID, k.AuthorityCode
	}
	return uids, codes
}
