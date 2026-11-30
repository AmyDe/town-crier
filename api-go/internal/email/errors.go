package email

import "errors"

// ErrRateLimited reports that the provider throttled the send request; the
// email was not accepted.
var ErrRateLimited = errors.New("email: rate limited")

// ErrAcceptedStatusUnknown reports that the provider accepted the send request
// (or reported the original request still in progress) but the final status
// could not be read. The email is probably delivered, so callers must not
// resend it.
var ErrAcceptedStatusUnknown = errors.New("email: accepted, status unknown")
