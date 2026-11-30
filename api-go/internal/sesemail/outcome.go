package sesemail

import (
	"net/http"
	"net/http/httptrace"
	"sync/atomic"

	"github.com/aws/aws-sdk-go-v2/service/sesv2"
)

// outcomeTracker records whether SES may have accepted the latest SendEmail
// attempt. It wraps only the SES transport, so the STS credential exchange never
// counts, and each attempt replaces the verdict of the one before.
type outcomeTracker struct {
	next        sesv2.HTTPClient
	unconfirmed atomic.Bool
}

func (t *outcomeTracker) Do(req *http.Request) (*http.Response, error) {
	t.unconfirmed.Store(false)
	var wrote atomic.Bool
	ctx := httptrace.WithClientTrace(req.Context(), &httptrace.ClientTrace{
		WroteRequest: func(info httptrace.WroteRequestInfo) {
			if info.Err == nil {
				wrote.Store(true)
			}
		},
	})

	resp, err := t.next.Do(req.WithContext(ctx))
	if err != nil {
		t.unconfirmed.Store(wrote.Load())
		return resp, err
	}
	// Only a 3xx or 4xx proves SES refused the message.
	t.unconfirmed.Store(resp.StatusCode < http.StatusMultipleChoices || resp.StatusCode >= http.StatusInternalServerError)
	return resp, nil
}
