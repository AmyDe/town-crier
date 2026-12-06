// Package addresshides keeps the addresses whose planning applications are left
// off the public web pages. The app surfaces keep showing them.
package addresshides

import "time"

// Hide is one rule. An address rule (AuthorityCode and Address set) hides every
// application at Address in the authority, comparing addresses by the SQL
// function address_key. A postcode rule (PostcodeKey and NumberKey set) hides
// every application whose postcode and house number match, in any authority.
// The fields of the other kind are empty. MatchCount is the number of
// applications the rule covers now; only PostgresStore.List fills it.
type Hide struct {
	ID            int64
	AuthorityCode string
	Address       string
	PostcodeKey   string
	NumberKey     string
	Note          string
	CreatedAt     time.Time
	MatchCount    int
}

// Match is an application that a rule covers.
type Match struct {
	AuthorityCode string
	PlanitName    string
	Address       string
	AppState      *string
	StartDate     *time.Time
	DecidedDate   *time.Time
}
