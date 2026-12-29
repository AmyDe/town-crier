package playbilling

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

const secretToken = "secret/token+value.AO-J1Oz"

func serviceAccountJSON(t *testing.T, tokenURI string) []byte {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(map[string]string{
		"client_email": "play@example.iam.gserviceaccount.com",
		"token_uri":    tokenURI,
		"private_key":  string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})),
	})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

type recordedRequest struct{ method, path, auth, body string }

type googleServer struct {
	*httptest.Server
	mu       sync.Mutex
	requests []recordedRequest
	tokens   int
	status   int
	reply    string
}

func newGoogleServer(t *testing.T) *googleServer {
	t.Helper()
	g := &googleServer{status: http.StatusOK, reply: "{}"}
	g.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		g.mu.Lock()
		defer g.mu.Unlock()
		if r.URL.Path == "/token" {
			g.tokens++
			fmt.Fprintf(w, `{"access_token":"at%d","expires_in":3600}`, g.tokens)
			return
		}
		body, _ := io.ReadAll(r.Body)
		g.requests = append(g.requests, recordedRequest{r.Method, r.URL.EscapedPath(), r.Header.Get("Authorization"), string(body)})
		w.WriteHeader(g.status)
		_, _ = io.WriteString(w, g.reply)
	}))
	t.Cleanup(g.Close)
	return g
}

func (g *googleServer) client(t *testing.T, httpClient *http.Client, now func() time.Time) *Client {
	t.Helper()
	c, err := NewClient("uk.towncrierapp.mobile", serviceAccountJSON(t, g.URL+"/token"), httpClient, g.URL, now)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestClient_PathsAndBodies(t *testing.T) {
	t.Parallel()
	g := newGoogleServer(t)
	c := g.client(t, NewHTTPClient(), time.Now)
	ctx := context.Background()
	const base = "/androidpublisher/v3/applications/uk.towncrierapp.mobile/purchases/"
	const escaped = "secret%2Ftoken+value.AO-J1Oz"

	for _, tc := range []struct {
		name         string
		call         func() error
		method, path string
		body         string
	}{
		{"subscription", func() error { _, err := c.Subscription(ctx, secretToken); return err },
			http.MethodGet, base + "subscriptionsv2/tokens/" + escaped, ""},
		{"product", func() error { _, err := c.Product(ctx, secretToken); return err },
			http.MethodGet, base + "productsv2/tokens/" + escaped, ""},
		{"acknowledge subscription", func() error { return c.AcknowledgeSubscription(ctx, ProductPro, secretToken) },
			http.MethodPost, base + "subscriptions/uk.towncrierapp.pro/tokens/" + escaped + ":acknowledge", "{}"},
		{"acknowledge product", func() error { return c.AcknowledgeProduct(ctx, ProductLifetime, secretToken) },
			http.MethodPost, base + "products/uk.towncrierapp.pro.lifetime/tokens/" + escaped + ":acknowledge", "{}"},
		{"cancel", func() error { return c.CancelSubscription(ctx, secretToken, CancelStopRenewals) },
			http.MethodPost, base + "subscriptionsv2/tokens/" + escaped + ":cancel",
			`{"cancellationContext":{"cancellationType":"USER_REQUESTED_STOP_RENEWALS"}}`},
	} {
		if err := tc.call(); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		got := g.requests[len(g.requests)-1]
		want := recordedRequest{tc.method, tc.path, "Bearer at1", tc.body}
		if got != want {
			t.Errorf("%s:\n got %+v\nwant %+v", tc.name, got, want)
		}
	}
	if g.tokens != 1 {
		t.Errorf("token requests = %d, want 1", g.tokens)
	}
}

func TestClient_RefreshesAnExpiredToken(t *testing.T) {
	t.Parallel()
	g := newGoogleServer(t)
	clock := time.Now()
	c := g.client(t, NewHTTPClient(), func() time.Time { return clock })

	for range 2 {
		if _, err := c.Subscription(context.Background(), "t"); err != nil {
			t.Fatal(err)
		}
		clock = clock.Add(time.Hour)
	}

	if g.tokens != 2 || g.requests[1].auth != "Bearer at2" {
		t.Errorf("tokens = %d, second auth = %q", g.tokens, g.requests[1].auth)
	}
}

func TestClient_DecodesPurchases(t *testing.T) {
	t.Parallel()
	g := newGoogleServer(t)
	c := g.client(t, NewHTTPClient(), time.Now)

	g.reply = `{"subscriptionState":"SUBSCRIPTION_STATE_ACTIVE","acknowledgementState":"ACKNOWLEDGEMENT_STATE_PENDING",
		"testPurchase":{},"linkedPurchaseToken":"old","startTime":"2026-12-01T10:00:00.123Z",
		"externalAccountIdentifiers":{"obfuscatedExternalAccountId":"acc"},
		"outOfAppPurchaseContext":{"expiredPurchaseToken":"gone","expiredExternalAccountIdentifiers":{"obfuscatedExternalAccountId":"was"}},
		"lineItems":[{"productId":"uk.towncrierapp.pro","expiryTime":"2027-01-01T10:00:00Z","unknownField":1,
			"offerDetails":{"basePlanId":"annual"},"autoRenewingPlan":{"autoRenewEnabled":true},
			"offerPhase":{"freeTrial":{}},"deferredItemReplacement":{"productId":"uk.towncrierapp.personal"}}]}`
	sub, err := c.Subscription(context.Background(), "t")
	if err != nil {
		t.Fatal(err)
	}
	item := sub.Items[0]
	if sub.State != stateActive || !sub.AckPending || !sub.Test || sub.LinkedToken != "old" || sub.AccountID != "acc" ||
		sub.ExpiredToken != "gone" || sub.ExpiredAccountID != "was" || sub.StartTime.IsZero() {
		t.Errorf("subscription = %+v", sub)
	}
	if item.ProductID != ProductPro || item.BasePlanID != "annual" || item.ExpiryTime.Year() != 2027 || !item.AutoRenew ||
		!item.DeferredReplacement || !item.FreeTrial {
		t.Errorf("item = %+v", item)
	}

	g.reply = `{"purchaseStateContext":{"purchaseState":"PURCHASED"},"acknowledgementState":"ACKNOWLEDGEMENT_STATE_ACKNOWLEDGED",
		"testPurchaseContext":{"fopType":"TEST"},"obfuscatedExternalAccountId":"acc","purchaseCompletionTime":"2026-12-02T10:00:00Z",
		"productLineItem":[{"productId":"uk.towncrierapp.pro.lifetime"}]}`
	p, err := c.Product(context.Background(), "t")
	if err != nil {
		t.Fatal(err)
	}
	if p.State != purchasePurchased || p.AckPending || !p.Test || p.AccountID != "acc" || p.CompletedAt.IsZero() ||
		len(p.ProductIDs) != 1 || p.ProductIDs[0] != ProductLifetime {
		t.Errorf("product = %+v", p)
	}
}

func TestClient_MapsFailures(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		status int
		reply  string
		want   error
	}{
		{404, "", ErrMissing},
		{410, "", ErrMissing},
		{400, "", ErrRejected},
		{409, "", ErrRejected},
		{401, "", ErrUnavailable},
		{403, "", ErrUnavailable},
		{429, "", ErrUnavailable},
		{500, "", ErrUnavailable},
		{503, "", ErrUnavailable},
		{302, "", ErrUnavailable},
		{200, "not json " + secretToken, ErrUnavailable},
		{200, `{"startTime":"` + secretToken + `"}`, ErrUnavailable},
		{200, `{"kind":"` + strings.Repeat("a", maxResponseBytes) + `"}`, ErrUnavailable},
	} {
		g := newGoogleServer(t)
		g.status, g.reply = tc.status, tc.reply
		c := g.client(t, NewHTTPClient(), time.Now)

		_, err := c.Subscription(context.Background(), secretToken)

		if !errors.Is(err, tc.want) {
			t.Errorf("status %d: err = %v, want %v", tc.status, err, tc.want)
		}
		assertNoToken(t, fmt.Sprint(err))
	}
}

func assertNoToken(t *testing.T, s string) {
	t.Helper()
	for _, fragment := range []string{"secret", "AO-J1Oz"} {
		if strings.Contains(s, fragment) {
			t.Errorf("token in %q", s)
		}
	}
}

type failingTransport struct{ tokenURL string }

func (f failingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Path == "/token" {
		return http.DefaultTransport.RoundTrip(r)
	}
	return nil, fmt.Errorf("dial %s failed", r.URL)
}

func TestClient_TransportErrorsCarryNoURL(t *testing.T) {
	t.Parallel()
	g := newGoogleServer(t)
	spans := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans))
	ok := g.client(t, newHTTPClient(http.DefaultTransport, otelhttp.WithTracerProvider(provider)), time.Now)
	if _, err := ok.Subscription(context.Background(), secretToken); err != nil {
		t.Fatal(err)
	}
	broken := g.client(t, &http.Client{Transport: failingTransport{}}, time.Now)

	_, err := broken.Subscription(context.Background(), secretToken)

	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("err = %v", err)
	}
	assertNoToken(t, err.Error())
	for _, span := range spans.Ended() {
		assertNoToken(t, span.Name()+span.Status().Description)
		for _, a := range span.Attributes() {
			assertNoToken(t, a.Value.String())
		}
		for _, e := range span.Events() {
			for _, a := range e.Attributes {
				assertNoToken(t, a.Value.String())
			}
		}
	}
}

func TestClient_SpanKeepsNothingAfterThePackageName(t *testing.T) {
	t.Parallel()
	g := newGoogleServer(t)
	spans := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans))
	c := g.client(t, newHTTPClient(http.DefaultTransport, otelhttp.WithTracerProvider(provider)), time.Now)

	if err := c.CancelSubscription(context.Background(), secretToken, CancelStopRenewals); err != nil {
		t.Fatal(err)
	}

	want := g.URL + "/androidpublisher/v3/applications/uk.towncrierapp.mobile"
	var found bool
	for _, span := range spans.Ended() {
		for _, a := range span.Attributes() {
			assertNoToken(t, a.Value.String())
			found = found || string(a.Key) == "url.full" && a.Value.AsString() == want
		}
	}
	if !found {
		t.Errorf("no span has url.full = %s", want)
	}
}

func TestClient_TimeoutAndCancellation(t *testing.T) {
	t.Parallel()
	g := newGoogleServer(t)
	c := g.client(t, NewHTTPClient(), time.Now)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := c.Subscription(ctx, secretToken)

	if !errors.Is(err, ErrUnavailable) || !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v", err)
	}
	assertNoToken(t, err.Error())
}

func TestClient_AccessTokenFailureKeepsItsCause(t *testing.T) {
	t.Parallel()
	refusing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = io.WriteString(w, `{"error":"invalid_grant"}`)
	}))
	t.Cleanup(refusing.Close)
	c, err := NewClient("uk.example.app", serviceAccountJSON(t, refusing.URL+"/token"), NewHTTPClient(), refusing.URL, time.Now)
	if err != nil {
		t.Fatal(err)
	}

	_, err = c.Subscription(context.Background(), secretToken)

	if !errors.Is(err, ErrUnavailable) || errors.Is(err, ErrRejected) || !strings.Contains(err.Error(), "invalid_grant") {
		t.Errorf("err = %v", err)
	}
	assertNoToken(t, err.Error())

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.Subscription(ctx, secretToken); !errors.Is(err, ErrUnavailable) || !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled: err = %v", err)
	}
}
