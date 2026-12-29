package playbilling

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func voidedServer(t *testing.T, requests *[]string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			fmt.Fprint(w, `{"access_token":"at","expires_in":3600}`)
			return
		}
		*requests = append(*requests, r.Method+" "+r.URL.RequestURI())
		if r.URL.Query().Get("token") == "" {
			fmt.Fprint(w, `{"voidedPurchases":[{"purchaseToken":"a","voidedReason":7},{"purchaseToken":"b"}],"tokenPagination":{"nextPageToken":"p 2"}}`)
			return
		}
		fmt.Fprint(w, `{"voidedPurchases":[{"purchaseToken":"c","voidedReason":8}]}`)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestClient_VoidedPurchasesPages(t *testing.T) {
	t.Parallel()
	var requests []string
	srv := voidedServer(t, &requests)
	c, err := NewClient("uk.towncrierapp.mobile", serviceAccountJSON(t, srv.URL+"/token"), NewHTTPClient(), srv.URL, time.Now)
	if err != nil {
		t.Fatal(err)
	}

	first, err := c.VoidedPurchases(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	second, err := c.VoidedPurchases(context.Background(), first.NextPageToken)
	if err != nil {
		t.Fatal(err)
	}

	if want := []VoidedPurchase{{Token: "a", Reason: 7}, {Token: "b"}}; !slices.Equal(first.Purchases, want) {
		t.Errorf("first page = %v", first.Purchases)
	}
	if want := []VoidedPurchase{{Token: "c", Reason: 8}}; !slices.Equal(second.Purchases, want) || second.NextPageToken != "" {
		t.Errorf("second page = %+v", second)
	}
	const path = "GET /androidpublisher/v3/applications/uk.towncrierapp.mobile/purchases/voidedpurchases"
	if want := []string{path + "?type=1", path + "?token=p+2&type=1"}; !slices.Equal(requests, want) {
		t.Errorf("requests = %v", requests)
	}
}

func TestClient_VoidedPurchasesFailure(t *testing.T) {
	t.Parallel()
	g := newGoogleServer(t)
	g.status = http.StatusTooManyRequests
	_, err := g.client(t, NewHTTPClient(), time.Now).VoidedPurchases(context.Background(), "")
	if !errors.Is(err, ErrUnavailable) {
		t.Errorf("err = %v", err)
	}
}

func TestPacedClient_SpacesRequestsAndStillRedacts(t *testing.T) {
	t.Parallel()
	g := newGoogleServer(t)
	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	c := g.client(t, newPacedHTTPClient(50*time.Millisecond, otelhttp.WithTracerProvider(provider)), time.Now)

	start := time.Now()
	for range 2 {
		if _, err := c.Subscription(context.Background(), secretToken); err != nil {
			t.Fatal(err)
		}
	}

	// The access token fetch takes the first slot.
	if got := time.Since(start); got < 100*time.Millisecond {
		t.Errorf("3 requests took %v, want at least 100ms", got)
	}
	for _, span := range recorder.Ended() {
		for _, a := range span.Attributes() {
			assertNoToken(t, a.Value.String())
		}
	}
	if NewPacedHTTPClient(time.Millisecond).Timeout == 0 {
		t.Error("paced client has no timeout")
	}
}
