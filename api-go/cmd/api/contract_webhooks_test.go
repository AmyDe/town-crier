package main

import (
	"context"
	"net/http"
	"regexp"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/profiles"
	"github.com/AmyDe/town-crier/api-go/internal/webhooks"
)

const (
	contractWebhookURL    = "https://hooks.example.org/town-crier"
	contractWebhookSecret = "tcwh_contract-fake-secret-not-a-real-value00"
	contractWebhookStamp  = "2026-05-01T09:00:00Z"
)

var (
	contractSecretPattern  = regexp.MustCompile(`tcwh_[A-Za-z0-9_-]{43}`)
	contractCreatedPattern = regexp.MustCompile(`"createdAt":"[^"]*"`)
)

// contractWebhookStore holds one endpoint, so that a case can read back what
// the handler kept.
type contractWebhookStore struct {
	fakeWebhookStore
	endpoint *webhooks.Endpoint
}

func (s *contractWebhookStore) ByUserID(context.Context, string) (webhooks.Endpoint, error) {
	if s.endpoint == nil {
		return webhooks.Endpoint{}, webhooks.ErrNotFound
	}
	return *s.endpoint, nil
}

func (s *contractWebhookStore) Create(_ context.Context, e webhooks.Endpoint) error {
	s.endpoint = &e
	return nil
}

func (s *contractWebhookStore) Replace(_ context.Context, _, rawURL string, format webhooks.Format, _ time.Time) (webhooks.Endpoint, error) {
	if s.endpoint == nil {
		return webhooks.Endpoint{}, webhooks.ErrNotFound
	}
	s.endpoint.URL, s.endpoint.Format = rawURL, format
	s.endpoint.Status, s.endpoint.DisabledReason = webhooks.StatusActive, nil
	return *s.endpoint, nil
}

func (s *contractWebhookStore) RotateSecret(_ context.Context, _, secret string, _ time.Time) error {
	s.endpoint.Secret = secret
	return nil
}

func (s *contractWebhookStore) DeleteAllByUserID(context.Context, string) error {
	s.endpoint = nil
	return nil
}

type contractWebhookSender struct{}

func (contractWebhookSender) Send(context.Context, webhooks.Message) webhooks.Result {
	return webhooks.Result{Failure: webhooks.FailureHTTPStatus, Status: http.StatusInternalServerError}
}

// redactWebhook replaces the values the handler makes afresh on each run.
func redactWebhook(body []byte) []byte {
	body = contractSecretPattern.ReplaceAll(body, []byte(contractWebhookSecret))
	return contractCreatedPattern.ReplaceAll(body, []byte(`"createdAt":"`+contractWebhookStamp+`"`))
}

func contractEndpoint() *webhooks.Endpoint {
	at := func(day int) *time.Time { return new(time.Date(2026, 5, day, 10, 15, 30, 0, time.UTC)) }
	return &webhooks.Endpoint{
		ID: "00000000-0000-4000-8000-0000000000c1", UserID: contractUser,
		URL: contractWebhookURL, Format: webhooks.FormatSlack, Secret: contractWebhookSecret,
		Status: webhooks.StatusDisabled, DisabledReason: new(webhooks.DisabledFailures),
		LastSuccessAt: at(2), LastFailureAt: at(3),
		LastFailureReason: new(webhooks.FailureHTTPStatus), LastFailureStatus: new(http.StatusBadGateway),
		CreatedAt: time.Date(2026, 5, 1, 9, 0, 0, 0, time.UTC),
	}
}

func webhookWorld(endpoint func() *webhooks.Endpoint) func() *contractWorld {
	return func() *contractWorld {
		w := newContractWorld(profiles.TierPro)
		store := &contractWebhookStore{}
		if endpoint != nil {
			store.endpoint = endpoint()
		}
		w.hooks = webhookDeps{store: store, sender: contractWebhookSender{}}
		return w
	}
}

func storedWebhook(w *contractWorld) map[string]any {
	store, ok := w.hooks.store.(*contractWebhookStore)
	if !ok || store.endpoint == nil {
		return nil
	}
	return map[string]any{"url": store.endpoint.URL, "format": store.endpoint.Format}
}

func webhookContractCases() []contractCase {
	const path = "/v1/me/webhook"
	existing := webhookWorld(contractEndpoint)

	save := func(name string, status int, setup func() *contractWorld) contractCase {
		return contractCase{
			name: name, route: "PUT " + path, path: path, status: status, setup: setup,
			request: true, response: true, stored: storedWebhook, redact: redactWebhook,
		}
	}
	post := func(name, suffix string) contractCase {
		return contractCase{
			name: name, route: "POST " + path + suffix, path: path + suffix, status: http.StatusOK, setup: existing,
			request: true, response: true, redact: redactWebhook,
		}
	}

	return []contractCase{
		getCase("webhook-get", "GET "+path, path, existing),
		save("webhook-create", http.StatusCreated, webhookWorld(nil)),
		save("webhook-replace", http.StatusOK, existing),
		{
			name: "webhook-delete", route: "DELETE " + path, path: path, status: http.StatusNoContent, setup: existing,
			request: true,
		},
		post("webhook-secret", "/secret"),
		post("webhook-test", "/test"),
	}
}
