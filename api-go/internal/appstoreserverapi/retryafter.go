package appstoreserverapi

import (
	"net/http"
	"strconv"
	"strings"
	"time"
)

// parseRetryAfter accepts the delta-seconds and HTTP-date forms. Malformed,
// negative or absent values report ok=false so the caller falls back to a
// default wait; a past HTTP-date clamps to zero.
func parseRetryAfter(header string, now time.Time) (time.Duration, bool) {
	header = strings.TrimSpace(header)
	if header == "" {
		return 0, false
	}

	if seconds, err := strconv.Atoi(header); err == nil {
		if seconds < 0 {
			return 0, false
		}
		return time.Duration(seconds) * time.Second, true
	}

	if target, err := http.ParseTime(header); err == nil {
		delta := target.Sub(now)
		if delta < 0 {
			delta = 0
		}
		return delta, true
	}

	return 0, false
}
