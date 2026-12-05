// Package addresshides keeps the addresses whose planning applications are left
// off the public web pages. The app surfaces keep showing them.
package addresshides

import "time"

// Hide is one rule: every application at Address in the authority is hidden.
// Addresses are compared by the SQL function address_key. MatchCount is the
// number of applications the rule covers now; only PostgresStore.List fills it.
type Hide struct {
	ID            int64
	AuthorityCode string
	Address       string
	Note          string
	CreatedAt     time.Time
	MatchCount    int
}

// Match is an application that a rule for its address covers.
type Match struct {
	PlanitName  string
	Address     string
	AppState    *string
	StartDate   *time.Time
	DecidedDate *time.Time
}
