package applications

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

// hiddenKeysTTL bounds how long a change to address_hides takes to reach the
// public queries on a running instance.
const hiddenKeysTTL = 60 * time.Second

// hiddenKeys are the (authority_code, planit_name) keys of every application an
// address_hides rule covers, as parallel slices ready to bind as two text[].
type hiddenKeys struct {
	codes []string
	names []string
}

// hiddenKeysQuery finds the covered applications one rule kind at a time, each
// with a prefilter an index serves; ORing the kinds defeats the indexes. The
// LIKE on the exact kind is a safe superset of the key match, because address_key
// keys hold only [a-z0-9 ] and keep token order.
var hiddenKeysQuery = `SELECT a.authority_code, a.planit_name
FROM address_hides h
JOIN LATERAL (
  SELECT a.authority_code, a.planit_name FROM applications a
  WHERE h.postcode_key IS NULL AND a.authority_code = h.authority_code
    AND lower(a.address) LIKE '%' || replace(h.address_key, ' ', '%') || '%'
    AND address_key(a.address) = h.address_key
  UNION ALL
  SELECT a.authority_code, a.planit_name FROM applications a
  WHERE h.postcode_key IS NOT NULL
    AND ` + PostcodeCandidates("h.postcode_key", "a.address", "a.postcode") + `
    AND ` + PostcodeRuleCovers("h.postcode_key", "h.number_key", "a.address", "a.postcode") + `
) a ON true`

// hideKeysFilter excludes the hidden keys bound as the text[] parameters codes
// and names (for example "$5" and "$6"). Both may be empty.
func hideKeysFilter(codes, names string) string {
	return "(authority_code, planit_name) NOT IN (SELECT * FROM unnest(" + codes + "::text[], " + names + "::text[]))"
}

// hiddenKeyCache holds the last successful lookup for hiddenKeysTTL. A failed
// lookup is returned as an error and never answered from the stale copy.
type hiddenKeyCache struct {
	mu     sync.Mutex
	keys   hiddenKeys
	loaded time.Time
	ok     bool
}

func (c *hiddenKeyCache) get(ctx context.Context, now time.Time, load func(context.Context) (hiddenKeys, error)) (hiddenKeys, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ok && now.Sub(c.loaded) < hiddenKeysTTL {
		return c.keys, nil
	}
	keys, err := load(ctx)
	if err != nil {
		c.ok = false
		return hiddenKeys{}, err
	}
	c.keys, c.loaded, c.ok = keys, now, true
	return keys, nil
}

func (s *PostgresStore) loadHiddenKeys(ctx context.Context) (hiddenKeys, error) {
	rows, err := s.db.Query(ctx, hiddenKeysQuery)
	if err != nil {
		return hiddenKeys{}, fmt.Errorf("look up hidden application keys: %w", err)
	}
	keys := hiddenKeys{codes: []string{}, names: []string{}}
	var code, name string
	if _, err := pgx.ForEachRow(rows, []any{&code, &name}, func() error {
		keys.codes = append(keys.codes, code)
		keys.names = append(keys.names, name)
		return nil
	}); err != nil {
		return hiddenKeys{}, fmt.Errorf("look up hidden application keys: %w", err)
	}
	return keys, nil
}

// hidden returns the cached hidden keys, refreshing them when older than
// hiddenKeysTTL. An error means the caller must not serve the request.
func (s *PostgresStore) hidden(ctx context.Context) (hiddenKeys, error) {
	return s.hideCache.get(ctx, s.now(), s.loadHiddenKeys)
}
