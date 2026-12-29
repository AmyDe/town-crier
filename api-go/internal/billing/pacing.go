package billing

import (
	"net/http"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/platform"
)

// NewPacedHTTPClient is NewHTTPClient starting at most one request per
// interval, retries included.
func NewPacedHTTPClient(interval time.Duration) *http.Client {
	return newHTTPClient(platform.NewPacedTransport(http.DefaultTransport, interval))
}
