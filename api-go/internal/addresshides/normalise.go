package addresshides

import (
	"errors"
	"regexp"
	"strings"
)

// ErrInvalidPostcode means the text is not a UK postcode.
var ErrInvalidPostcode = errors.New("not a UK postcode")

// ErrInvalidNumber means the text is not a house number of one to four digits
// with an optional trailing letter.
var ErrInvalidNumber = errors.New("not a house number such as 22 or 22A")

var (
	postcodePattern = regexp.MustCompile(`^[a-z]{1,2}[0-9][a-z0-9]?[0-9][a-z]{2}$`)
	numberPattern   = regexp.MustCompile(`^[0-9]{1,4}[a-z]?$`)
)

// NormalisePostcode returns the canonical rule key for a postcode: lower case,
// one space before the last three characters, for example "ab1 2cd". Any case
// and spacing is accepted.
func NormalisePostcode(s string) (string, error) {
	compact := strings.ToLower(strings.Join(strings.Fields(s), ""))
	if !postcodePattern.MatchString(compact) {
		return "", ErrInvalidPostcode
	}
	cut := len(compact) - 3
	return compact[:cut] + " " + compact[cut:], nil
}

// NormaliseNumber returns the lower-case rule key for a house number. The key
// is safe to embed in a regular expression.
func NormaliseNumber(s string) (string, error) {
	n := strings.ToLower(strings.TrimSpace(s))
	if !numberPattern.MatchString(n) {
		return "", ErrInvalidNumber
	}
	return n, nil
}
