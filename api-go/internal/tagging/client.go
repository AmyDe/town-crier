package tagging

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
)

const (
	tokenScope          = "https://cognitiveservices.azure.com/.default" //nolint:gosec // G101: an OAuth scope, not a credential
	requestTimeout      = 30 * time.Second
	defaultRetryWait    = 2 * time.Second
	maxRetryWait        = 10 * time.Second
	maxCompletionTokens = 4000
	maxResponseBytes    = 4 << 20
)

type tokenSource interface {
	GetToken(ctx context.Context, opts policy.TokenRequestOptions) (azcore.AccessToken, error)
}

// Config selects the model a Client calls.
type Config struct {
	// Endpoint is the OpenAI v1 base URL. It must use HTTPS unless the host is
	// local.
	Endpoint string
	// Deployment is the model deployment name.
	Deployment string
	// ReasoningEffort is sent to reasoning models. Empty leaves it out.
	ReasoningEffort string
}

// Usage counts the tokens billed for one request. ReasoningTokens are a part of
// OutputTokens.
type Usage struct {
	InputTokens     int
	OutputTokens    int
	ReasoningTokens int
}

// Response is the model's answer to a batch. Items has one entry per batch
// description, in batch order.
type Response struct {
	Items []ItemResult
	Usage Usage
}

// ErrTruncated reports a model response cut off at the completion token limit,
// which reasoning tokens count against. The error never carries any part of the
// response.
var ErrTruncated = errors.New("tagging: model response truncated")

// StatusError reports a non-200 answer from the model endpoint.
type StatusError struct {
	Code int
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("tagging: model endpoint returned status %d", e.Code)
}

// Client calls the chat completions endpoint of an Azure OpenAI deployment. It
// never logs, or puts in an error, a request or response body.
type Client struct {
	url     string
	cfg     Config
	tokens  tokenSource
	http    *http.Client
	timeout time.Duration
	sleep   func(context.Context, time.Duration) error
}

// NewClient builds a Client that authenticates with bearer tokens from tokens.
func NewClient(cfg Config, tokens tokenSource) (*Client, error) {
	u, err := url.Parse(cfg.Endpoint)
	if err != nil {
		return nil, fmt.Errorf("tagging: parse endpoint: %w", err)
	}
	local := u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1"
	if u.Host == "" || (u.Scheme != "https" && (u.Scheme != "http" || !local)) {
		return nil, fmt.Errorf("tagging: endpoint %q is not an HTTPS URL", cfg.Endpoint)
	}
	if cfg.Deployment == "" {
		return nil, errors.New("tagging: deployment is empty")
	}
	return &Client{
		url:     strings.TrimSuffix(cfg.Endpoint, "/") + "/chat/completions",
		cfg:     cfg,
		tokens:  tokens,
		http:    &http.Client{},
		timeout: requestTimeout,
		sleep:   sleepContext,
	}, nil
}

// NewManagedIdentityClient builds a Client that authenticates as the managed
// identity with the given client ID, or the ambient identity when it is empty.
func NewManagedIdentityClient(cfg Config, clientID string) (*Client, error) {
	opts := &azidentity.ManagedIdentityCredentialOptions{}
	if clientID != "" {
		opts.ID = azidentity.ClientID(clientID)
	}
	cred, err := azidentity.NewManagedIdentityCredential(opts)
	if err != nil {
		return nil, fmt.Errorf("tagging: managed identity credential: %w", err)
	}
	return NewClient(cfg, cred)
}

// NewDefaultCredentialClient builds a Client that authenticates with the Azure
// default credential chain, for local use.
func NewDefaultCredentialClient(cfg Config) (*Client, error) {
	cred, err := azidentity.NewDefaultAzureCredential(nil)
	if err != nil {
		return nil, fmt.Errorf("tagging: default credential: %w", err)
	}
	return NewClient(cfg, cred)
}

type chatRequest struct {
	Model               string         `json:"model"`
	Messages            []chatMessage  `json:"messages"`
	ResponseFormat      responseFormat `json:"response_format"`
	MaxCompletionTokens int            `json:"max_completion_tokens"`
	ReasoningEffort     string         `json:"reasoning_effort,omitempty"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type responseFormat struct {
	Type       string      `json:"type"`
	JSONSchema namedSchema `json:"json_schema"`
}

type namedSchema struct {
	Name   string     `json:"name"`
	Strict bool       `json:"strict"`
	Schema jsonSchema `json:"schema"`
}

type jsonSchema struct {
	Type                 string      `json:"type"`
	Enum                 []string    `json:"enum,omitempty"`
	Items                *jsonSchema `json:"items,omitempty"`
	Properties           any         `json:"properties,omitempty"`
	Required             []string    `json:"required,omitempty"`
	AdditionalProperties *bool       `json:"additionalProperties,omitempty"`
}

// The property types are structs, not maps, because strict mode makes the model
// write properties in schema order and a map would put dwellings before tags.
type listProperties struct {
	Items jsonSchema `json:"items"`
}

type itemProperties struct {
	N         jsonSchema `json:"n"`
	Tags      jsonSchema `json:"tags"`
	Dwellings jsonSchema `json:"dwellings"`
}

// strictObject builds an object schema as strict mode demands it: every
// property required and no others allowed.
func strictObject(properties any, required ...string) jsonSchema {
	return jsonSchema{Type: "object", Properties: properties, Required: required, AdditionalProperties: new(false)}
}

func resultSchema() jsonSchema {
	item := strictObject(itemProperties{
		N:         jsonSchema{Type: "integer"},
		Tags:      jsonSchema{Type: "array", Items: &jsonSchema{Type: "string", Enum: LLMTags()}},
		Dwellings: jsonSchema{Type: "integer"},
	}, "n", "tags", "dwellings")
	return strictObject(listProperties{Items: jsonSchema{Type: "array", Items: &item}}, "items")
}

type chatResponse struct {
	Choices []struct {
		Message      chatMessage `json:"message"`
		FinishReason string      `json:"finish_reason"`
	} `json:"choices"`
	Usage struct {
		PromptTokens            int `json:"prompt_tokens"`
		CompletionTokens        int `json:"completion_tokens"`
		CompletionTokensDetails struct {
			ReasoningTokens int `json:"reasoning_tokens"`
		} `json:"completion_tokens_details"`
	} `json:"usage"`
}

func (c *Client) requestBody(items []promptItem) ([]byte, error) {
	user, err := json.Marshal(items)
	if err != nil {
		return nil, fmt.Errorf("tagging: encode items: %w", err)
	}
	body, err := json.Marshal(chatRequest{
		Model: c.cfg.Deployment,
		Messages: []chatMessage{
			{Role: "system", Content: systemPrompt()},
			{Role: "user", Content: string(user)},
		},
		ResponseFormat:      responseFormat{Type: "json_schema", JSONSchema: namedSchema{Name: "work_tags", Strict: true, Schema: resultSchema()}},
		MaxCompletionTokens: maxCompletionTokens,
		ReasoningEffort:     c.cfg.ReasoningEffort,
	})
	if err != nil {
		return nil, fmt.Errorf("tagging: encode request: %w", err)
	}
	return body, nil
}

// Classify asks the model to tag a batch, retrying once on a 429 or 5xx answer.
// When the model answered but its content is cut off or unreadable, the error
// wraps ErrTruncated or ErrBadResponse and the returned Response still carries
// the billed Usage.
func (c *Client) Classify(ctx context.Context, batch Batch) (Response, error) {
	if batch.Len() == 0 {
		return Response{}, nil
	}
	body, err := c.requestBody(batch.items)
	if err != nil {
		return Response{}, err
	}

	status, header, payload, err := c.post(ctx, body)
	if err != nil {
		return Response{}, err
	}
	if status == http.StatusTooManyRequests || status >= http.StatusInternalServerError {
		if err := c.sleep(ctx, retryWait(header.Get("Retry-After"))); err != nil {
			return Response{}, fmt.Errorf("tagging: wait to retry: %w", err)
		}
		status, _, payload, err = c.post(ctx, body)
		if err != nil {
			return Response{}, err
		}
	}
	if status != http.StatusOK {
		return Response{}, &StatusError{Code: status}
	}
	return decodeResponse(payload, batch.Len())
}

func (c *Client) post(ctx context.Context, body []byte) (int, http.Header, []byte, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	token, err := c.tokens.GetToken(ctx, policy.TokenRequestOptions{Scopes: []string{tokenScope}})
	if err != nil {
		return 0, nil, nil, fmt.Errorf("tagging: get token: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(body))
	if err != nil {
		return 0, nil, nil, fmt.Errorf("tagging: build request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token.Token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return 0, nil, nil, fmt.Errorf("tagging: call model: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	payload, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return 0, nil, nil, fmt.Errorf("tagging: read response: %w", err)
	}
	return resp.StatusCode, resp.Header, payload, nil
}

func decodeResponse(payload []byte, size int) (Response, error) {
	var decoded chatResponse
	if err := json.Unmarshal(payload, &decoded); err != nil {
		return Response{}, ErrBadResponse
	}
	out := Response{Usage: Usage{
		InputTokens:     decoded.Usage.PromptTokens,
		OutputTokens:    decoded.Usage.CompletionTokens,
		ReasoningTokens: decoded.Usage.CompletionTokensDetails.ReasoningTokens,
	}}
	if len(decoded.Choices) == 0 {
		return out, ErrBadResponse
	}
	if decoded.Choices[0].FinishReason == "length" {
		return out, ErrTruncated
	}
	items, err := parseItems(decoded.Choices[0].Message.Content, size)
	if err != nil {
		return out, err
	}
	out.Items = items
	return out, nil
}

func retryWait(retryAfter string) time.Duration {
	seconds, err := strconv.Atoi(retryAfter)
	if err != nil || seconds < 0 {
		return defaultRetryWait
	}
	return time.Duration(min(seconds, int(maxRetryWait/time.Second))) * time.Second
}

func sleepContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
