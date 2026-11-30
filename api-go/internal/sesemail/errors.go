package sesemail

import (
	"errors"
	"fmt"
	"net"
	"net/url"

	"github.com/aws/smithy-go"
	smithyhttp "github.com/aws/smithy-go/transport/http"
)

// sanitise replaces an SDK error before it can reach a log or span: SES error
// text can quote the recipient address. An error with a server answer keeps only
// its code and status, and wraps nothing, so errors.As cannot reach the text. A
// transport error keeps its cause without the request URL or network addresses.
func sanitise(err error) error {
	var status int
	var respErr *smithyhttp.ResponseError
	if errors.As(err, &respErr) && respErr.Response != nil && respErr.Response.Response != nil {
		status = respErr.HTTPStatusCode()
	}

	var apiErr smithy.APIError
	if errors.As(err, &apiErr) {
		return fmt.Errorf("ses: %s (%d)", apiErr.ErrorCode(), status)
	}
	if status != 0 {
		return fmt.Errorf("ses: unreadable response (%d)", status)
	}

	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		err = urlErr.Err
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) {
		return fmt.Errorf("ses: %s: %w", opErr.Op, opErr.Err)
	}
	return fmt.Errorf("ses: %w", err)
}
