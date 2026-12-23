package billing

import (
	"fmt"
	"net/http"
	"sync"
	"time"
)

// NewPacedHTTPClient is NewHTTPClient starting at most one request per
// interval, retries included.
func NewPacedHTTPClient(interval time.Duration) *http.Client {
	return newHTTPClient(&pacedTransport{next: http.DefaultTransport, interval: interval})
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
		return nil, fmt.Errorf("wait for stripe request slot: %w", r.Context().Err())
	case <-timer.C:
	}
	return t.next.RoundTrip(r)
}
