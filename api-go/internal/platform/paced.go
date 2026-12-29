package platform

import (
	"fmt"
	"net/http"
	"sync"
	"time"
)

// NewPacedTransport returns a RoundTripper that starts at most one request per
// interval on next, retries included. A request waiting for its turn stops
// with its context.
func NewPacedTransport(next http.RoundTripper, interval time.Duration) http.RoundTripper {
	return &pacedTransport{next: next, interval: interval}
}

type pacedTransport struct {
	next     http.RoundTripper
	interval time.Duration

	mu   sync.Mutex
	free time.Time
}

func (t *pacedTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	t.mu.Lock()
	start := time.Now()
	if t.free.After(start) {
		start = t.free
	}
	t.free = start.Add(t.interval)
	t.mu.Unlock()

	timer := time.NewTimer(time.Until(start))
	defer timer.Stop()
	select {
	case <-r.Context().Done():
		return nil, fmt.Errorf("wait for request slot: %w", r.Context().Err())
	case <-timer.C:
	}
	return t.next.RoundTrip(r)
}
