package sesemail

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/sesv2"
)

func newHTTPTestClient(srv *httptest.Server) *Client {
	api := sesv2.New(sesv2.Options{
		Region:           "eu-west-2",
		BaseEndpoint:     aws.String(srv.URL),
		Credentials:      credentials.NewStaticCredentialsProvider("AKID", "secret", ""),
		HTTPClient:       srv.Client(),
		RetryMaxAttempts: 1,
	})
	return newClient(api, "town-crier-transactional")
}

func TestClient_SendPostsSendEmailRequest(t *testing.T) {
	t.Parallel()

	var path string
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"MessageId":"abc"}`))
	}))
	t.Cleanup(srv.Close)

	if err := newHTTPTestClient(srv).Send(context.Background(), testMessage()); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if path != "/v2/email/outbound-emails" {
		t.Errorf("path = %q", path)
	}
	if body["FromEmailAddress"] != "hello@towncrierapp.uk" || body["ConfigurationSetName"] != "town-crier-transactional" {
		t.Errorf("body = %v", body)
	}
}

func TestClient_SendMapsRejectionToError(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Amzn-Errortype", "MessageRejected")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"message":"rejected"}`))
	}))
	t.Cleanup(srv.Close)

	err := newHTTPTestClient(srv).Send(context.Background(), testMessage())
	if !errors.Is(err, ErrSendFailed) {
		t.Fatalf("err = %v, want ErrSendFailed", err)
	}
}
