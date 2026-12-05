package tagging

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"

	"github.com/AmyDe/town-crier/api-go/internal/applications"
)

type fakeTokens struct {
	err    error
	mu     sync.Mutex
	scopes []string
}

func (f *fakeTokens) GetToken(_ context.Context, opts policy.TokenRequestOptions) (azcore.AccessToken, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.scopes = opts.Scopes
	return azcore.AccessToken{Token: "test-token"}, f.err
}

type reply struct {
	status     int
	retryAfter string
	body       string
}

type fakeModel struct {
	replies []reply

	mu       sync.Mutex
	requests []*http.Request
	bodies   [][]byte
}

func (f *fakeModel) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, r)
	f.bodies = append(f.bodies, body)
	next := f.replies[min(len(f.requests), len(f.replies))-1]
	if next.retryAfter != "" {
		w.Header().Set("Retry-After", next.retryAfter)
	}
	w.WriteHeader(next.status)
	_, _ = io.WriteString(w, next.body)
}

func completion(t *testing.T, content string) reply {
	t.Helper()
	return finishedCompletion(t, content, "stop")
}

func finishedCompletion(t *testing.T, content, finishReason string) reply {
	t.Helper()
	body, err := json.Marshal(map[string]any{
		"choices": []any{map[string]any{"message": map[string]any{"content": content}, "finish_reason": finishReason}},
		"usage": map[string]any{
			"prompt_tokens":             120,
			"completion_tokens":         45,
			"completion_tokens_details": map[string]any{"reasoning_tokens": 30},
		},
	})
	if err != nil {
		t.Fatalf("marshal completion: %v", err)
	}
	return reply{status: http.StatusOK, body: string(body)}
}

const oneItem = `{"items":[{"n":1,"tags":["solar_pv"],"dwellings":0}]}`

type testClient struct {
	*Client
	model  *fakeModel
	tokens *fakeTokens
	slept  []time.Duration
}

func newTestClient(t *testing.T, effort string, replies ...reply) *testClient {
	t.Helper()
	model := &fakeModel{replies: replies}
	server := httptest.NewServer(model)
	t.Cleanup(server.Close)
	tokens := &fakeTokens{}
	client, err := NewClient(Config{
		Endpoint:        server.URL + "/openai/v1",
		Deployment:      "test-deployment",
		ReasoningEffort: effort,
	}, tokens)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	tc := &testClient{Client: client, model: model, tokens: tokens}
	client.sleep = func(_ context.Context, d time.Duration) error {
		tc.slept = append(tc.slept, d)
		return nil
	}
	return tc
}

func (tc *testClient) sentBody(t *testing.T) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(tc.model.bodies[0], &body); err != nil {
		t.Fatalf("request body: %v", err)
	}
	return body
}

func TestClient_SendsBearerTokenToChatCompletions(t *testing.T) {
	t.Parallel()
	tc := newTestClient(t, "", completion(t, oneItem))

	if _, err := tc.Classify(t.Context(), NewBatch([]string{"Solar panels"})); err != nil {
		t.Fatalf("Classify: %v", err)
	}

	req := tc.model.requests[0]
	if got := req.Header.Get("Authorization"); got != "Bearer test-token" {
		t.Errorf("Authorization = %q", got)
	}
	if req.Method != http.MethodPost || req.URL.Path != "/openai/v1/chat/completions" {
		t.Errorf("request = %s %s", req.Method, req.URL.Path)
	}
	if got := req.Header.Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q", got)
	}
	if want := []string{"https://cognitiveservices.azure.com/.default"}; !slices.Equal(tc.tokens.scopes, want) {
		t.Errorf("scopes = %v", tc.tokens.scopes)
	}
}

func TestClient_ReturnsResultsAndUsage(t *testing.T) {
	t.Parallel()
	tc := newTestClient(t, "", completion(t, oneItem))

	got, err := tc.Classify(t.Context(), NewBatch([]string{"Solar panels"}))
	if err != nil {
		t.Fatalf("Classify: %v", err)
	}

	want := Response{
		Items: []ItemResult{{OK: true, Tags: []string{"solar_pv"}}},
		Usage: Usage{InputTokens: 120, OutputTokens: 45, ReasoningTokens: 30},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Classify = %+v, want %+v", got, want)
	}
}

func TestClient_RequestBody_Shape(t *testing.T) {
	t.Parallel()
	tc := newTestClient(t, "minimal", completion(t, oneItem))

	if _, err := tc.Classify(t.Context(), NewBatch([]string{"Solar panels"})); err != nil {
		t.Fatalf("Classify: %v", err)
	}

	body := tc.sentBody(t)
	if body["model"] != "test-deployment" || body["max_completion_tokens"] != float64(4000) || body["reasoning_effort"] != "minimal" {
		t.Errorf("body = %v", body)
	}
	messages := body["messages"].([]any)
	system := messages[0].(map[string]any)
	if len(messages) != 2 || system["role"] != "system" || system["content"] != systemPrompt() {
		t.Errorf("messages = %v", messages)
	}

	tags, err := json.Marshal(wantLLMTags)
	if err != nil {
		t.Fatalf("marshal tags: %v", err)
	}
	wantFormat := `{"type":"json_schema","json_schema":{"name":"work_tags","strict":true,"schema":{` +
		`"type":"object","additionalProperties":false,"required":["items"],"properties":{"items":{"type":"array","items":{` +
		`"type":"object","additionalProperties":false,"required":["n","tags","dwellings"],"properties":{` +
		`"n":{"type":"integer"},"tags":{"type":"array","items":{"type":"string","enum":` + string(tags) + `}},` +
		`"dwellings":{"type":"integer"}}}}}}}}`
	var want any
	if err := json.Unmarshal([]byte(wantFormat), &want); err != nil {
		t.Fatalf("expected format: %v", err)
	}
	if !strings.Contains(string(tc.model.bodies[0]), `"properties":{"n":{"type":"integer"},"tags":`) {
		t.Error("item properties are not in the order n, tags, dwellings")
	}
	if !reflect.DeepEqual(body["response_format"], want) {
		got, _ := json.Marshal(body["response_format"])
		t.Errorf("response_format = %s", got)
	}
}

func TestClient_ReasoningEffortOmittedWhenEmpty(t *testing.T) {
	t.Parallel()
	tc := newTestClient(t, "", completion(t, oneItem))

	if _, err := tc.Classify(t.Context(), NewBatch([]string{"Solar panels"})); err != nil {
		t.Fatalf("Classify: %v", err)
	}

	if _, present := tc.sentBody(t)["reasoning_effort"]; present {
		t.Error("reasoning_effort is present, want it omitted")
	}
}

func TestClient_RequestBody_ContainsOnlyPromptItems(t *testing.T) {
	t.Parallel()
	postcode, reference := "ZZ9 9ZZ", "REF/2026/04417"
	app := applications.PlanningApplication{
		UID:         "UID-5530912",
		Name:        "26/04417/FUL",
		AreaName:    "Borsetshire",
		Address:     "12 Ambridge Lane, Borchester",
		Postcode:    &postcode,
		Reference:   &reference,
		Description: "Rear extension at 12 Ambridge Lane ZZ9 9ZZ",
	}
	tc := newTestClient(t, "", completion(t, oneItem))

	if _, err := tc.Classify(t.Context(), NewBatch([]string{app.Description})); err != nil {
		t.Fatalf("Classify: %v", err)
	}

	messages := tc.sentBody(t)["messages"].([]any)
	user := messages[1].(map[string]any)
	if user["role"] != "user" {
		t.Fatalf("second message role = %v", user["role"])
	}
	var items []map[string]any
	if err := json.Unmarshal([]byte(user["content"].(string)), &items); err != nil {
		t.Fatalf("user message: %v", err)
	}
	if len(items) != 1 || len(items[0]) != 2 || items[0]["n"] != float64(1) || items[0]["text"] != "Rear extension at [address] [address]" {
		t.Errorf("items = %v, want only n and text", items)
	}
	raw := string(tc.model.bodies[0])
	for _, secret := range []string{app.UID, app.Name, app.AreaName, app.Address, "Ambridge", "Borchester", postcode, reference} {
		if strings.Contains(raw, secret) {
			t.Errorf("request body contains %q", secret)
		}
	}
}

func TestClient_EmptyBatchSendsNothing(t *testing.T) {
	t.Parallel()
	tc := newTestClient(t, "", completion(t, oneItem))

	got, err := tc.Classify(t.Context(), NewBatch(nil))

	if err != nil || len(got.Items) != 0 || len(tc.model.requests) != 0 {
		t.Errorf("Classify = %+v, %v after %d requests", got, err, len(tc.model.requests))
	}
}

func TestClient_RetriesOnceAfterRetryAfter(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		status     int
		retryAfter string
		wantWait   time.Duration
	}{
		{"429 with seconds", http.StatusTooManyRequests, "3", 3 * time.Second},
		{"429 with zero", http.StatusTooManyRequests, "0", 0},
		{"429 above the cap", http.StatusTooManyRequests, "60", 10 * time.Second},
		{"429 with a huge value", http.StatusTooManyRequests, "99999999999999999999", 2 * time.Second},
		{"429 without header", http.StatusTooManyRequests, "", 2 * time.Second},
		{"503 with a date", http.StatusServiceUnavailable, "Wed, 21 Oct 2026 07:28:00 GMT", 2 * time.Second},
		{"500 with a negative value", http.StatusInternalServerError, "-5", 2 * time.Second},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			tc := newTestClient(t, "", reply{status: tt.status, retryAfter: tt.retryAfter}, completion(t, oneItem))

			got, err := tc.Classify(t.Context(), NewBatch([]string{"Solar panels"}))
			if err != nil {
				t.Fatalf("Classify: %v", err)
			}

			if len(tc.model.requests) != 2 || !slices.Equal(tc.slept, []time.Duration{tt.wantWait}) || !got.Items[0].OK {
				t.Errorf("requests = %d, slept = %v, items = %+v", len(tc.model.requests), tc.slept, got.Items)
			}
			if !slices.Equal(tc.model.bodies[0], tc.model.bodies[1]) {
				t.Error("the retry sent a different body")
			}
		})
	}
}

func TestClient_StatusErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		status       int
		wantRequests int
	}{
		{"500 twice", http.StatusInternalServerError, 2},
		{"429 twice", http.StatusTooManyRequests, 2},
		{"400 is not retried", http.StatusBadRequest, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			tc := newTestClient(t, "", reply{status: tt.status, body: "SECRET echo of the request"})

			_, err := tc.Classify(t.Context(), NewBatch([]string{"Solar panels"}))

			var status *StatusError
			if !errors.As(err, &status) || status.Code != tt.status {
				t.Fatalf("error = %v, want StatusError %d", err, tt.status)
			}
			if strings.Contains(err.Error(), "SECRET") {
				t.Errorf("error carries the response body: %v", err)
			}
			if len(tc.model.requests) != tt.wantRequests {
				t.Errorf("requests = %d, want %d", len(tc.model.requests), tt.wantRequests)
			}
		})
	}
}

func TestClient_UnreadableResponses(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		reply     reply
		wantUsage Usage
	}{
		{"body is not JSON", reply{status: http.StatusOK, body: "SECRET"}, Usage{}},
		{"no choices", reply{status: http.StatusOK, body: `{"usage":{"prompt_tokens":9}}`}, Usage{InputTokens: 9}},
		{"truncated content", completion(t, `{"items":[`), Usage{InputTokens: 120, OutputTokens: 45, ReasoningTokens: 30}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			tc := newTestClient(t, "", tt.reply)

			got, err := tc.Classify(t.Context(), NewBatch([]string{"Solar panels"}))

			if !errors.Is(err, ErrBadResponse) || strings.Contains(err.Error(), "SECRET") {
				t.Fatalf("error = %v, want a bare ErrBadResponse", err)
			}
			if got.Usage != tt.wantUsage {
				t.Errorf("usage = %+v, want %+v", got.Usage, tt.wantUsage)
			}
		})
	}
}

func TestClient_TruncatedResponse(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"no content":       "",
		"partial content":  `{"items":[{"n":1,"tags":["SECRET`,
		"readable content": oneItem,
	}
	for name, content := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tc := newTestClient(t, "", finishedCompletion(t, content, "length"))

			got, err := tc.Classify(t.Context(), NewBatch([]string{"Solar panels"}))

			if !errors.Is(err, ErrTruncated) || errors.Is(err, ErrBadResponse) || strings.Contains(err.Error(), "SECRET") {
				t.Fatalf("error = %v, want a bare ErrTruncated", err)
			}
			want := Usage{InputTokens: 120, OutputTokens: 45, ReasoningTokens: 30}
			if got.Usage != want || len(got.Items) != 0 || len(tc.model.requests) != 1 {
				t.Errorf("response = %+v after %d requests", got, len(tc.model.requests))
			}
		})
	}
}

func TestClient_TokenFailureSendsNothing(t *testing.T) {
	t.Parallel()
	tc := newTestClient(t, "", completion(t, oneItem))
	tc.tokens.err = errors.New("no identity")

	_, err := tc.Classify(t.Context(), NewBatch([]string{"Solar panels"}))

	if !errors.Is(err, tc.tokens.err) || len(tc.model.requests) != 0 {
		t.Errorf("error = %v after %d requests", err, len(tc.model.requests))
	}
}

func TestClient_StopsWhenCancelledBeforeRetry(t *testing.T) {
	t.Parallel()
	tc := newTestClient(t, "", reply{status: http.StatusTooManyRequests})
	ctx, cancel := context.WithCancel(t.Context())
	tc.sleep = func(ctx context.Context, d time.Duration) error {
		cancel()
		return sleepContext(ctx, d)
	}

	_, err := tc.Classify(ctx, NewBatch([]string{"Solar panels"}))

	if !errors.Is(err, context.Canceled) || len(tc.model.requests) != 1 {
		t.Errorf("error = %v after %d requests", err, len(tc.model.requests))
	}
}

func TestClient_TimesOutEachRequest(t *testing.T) {
	t.Parallel()
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	t.Cleanup(server.Close)
	t.Cleanup(func() { close(release) })
	client, err := NewClient(Config{Endpoint: server.URL, Deployment: "d"}, &fakeTokens{})
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if client.timeout != 30*time.Second {
		t.Errorf("default timeout = %v, want 30s", client.timeout)
	}
	client.timeout = 20 * time.Millisecond

	_, err = client.Classify(t.Context(), NewBatch([]string{"Solar panels"}))

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("error = %v, want a deadline error", err)
	}
}

func TestNewClient_Endpoint(t *testing.T) {
	t.Parallel()

	tests := []struct {
		endpoint string
		wantURL  string
	}{
		{"https://x.openai.azure.com/openai/v1/", "https://x.openai.azure.com/openai/v1/chat/completions"},
		{"https://x.openai.azure.com/openai/v1", "https://x.openai.azure.com/openai/v1/chat/completions"},
		{"http://localhost:8080/", "http://localhost:8080/chat/completions"},
		{"", ""},
		{"x.openai.azure.com", ""},
		{"http://x.openai.azure.com/openai/v1/", ""},
	}
	for _, tt := range tests {
		t.Run(tt.endpoint, func(t *testing.T) {
			t.Parallel()

			client, err := NewClient(Config{Endpoint: tt.endpoint, Deployment: "d"}, &fakeTokens{})

			if tt.wantURL == "" {
				if err == nil {
					t.Errorf("NewClient(%q) succeeded, want an error", tt.endpoint)
				}
				return
			}
			if err != nil || client.url != tt.wantURL {
				t.Fatalf("NewClient(%q) = %v, %v", tt.endpoint, client, err)
			}
		})
	}
}

func TestNewClient_RequiresDeployment(t *testing.T) {
	t.Parallel()

	if _, err := NewClient(Config{Endpoint: "https://x.example/"}, &fakeTokens{}); err == nil {
		t.Error("NewClient without a deployment succeeded")
	}
}

func TestCredentialConstructors(t *testing.T) {
	t.Parallel()
	cfg := Config{Endpoint: "https://x.example/", Deployment: "d"}

	for name, build := range map[string]func() (*Client, error){
		"user-assigned identity": func() (*Client, error) { return NewManagedIdentityClient(cfg, "client-id") },
		"ambient identity":       func() (*Client, error) { return NewManagedIdentityClient(cfg, "") },
		"default credential":     func() (*Client, error) { return NewDefaultCredentialClient(cfg) },
	} {
		if client, err := build(); err != nil || client == nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}
