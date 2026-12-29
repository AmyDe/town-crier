package platform

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestPacedTransport_SpacesStartsAndHonoursTheContext(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(srv.Close)
	do := func(ctx context.Context, c *http.Client) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL, nil)
		if err != nil {
			return err
		}
		resp, err := c.Do(req)
		if err != nil {
			return err
		}
		return resp.Body.Close()
	}

	client := &http.Client{Transport: NewPacedTransport(http.DefaultTransport, 50*time.Millisecond)}
	start := time.Now()
	for range 3 {
		if err := do(context.Background(), client); err != nil {
			t.Fatal(err)
		}
	}
	if got := time.Since(start); got < 100*time.Millisecond {
		t.Errorf("3 requests took %v, want at least 100ms", got)
	}

	slow := &http.Client{Transport: NewPacedTransport(http.DefaultTransport, time.Minute)}
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	t.Cleanup(cancel)
	if err := do(ctx, slow); err != nil {
		t.Fatal(err)
	}
	if err := do(ctx, slow); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("waiting request = %v, want the context's error", err)
	}
}
