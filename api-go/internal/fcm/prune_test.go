package fcm

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

const (
	unregisteredDetail = `{"@type":"type.googleapis.com/google.firebase.fcm.v1.FcmError","errorCode":"UNREGISTERED"}`
	invalidArgDetail   = `{"@type":"type.googleapis.com/google.firebase.fcm.v1.FcmError","errorCode":"INVALID_ARGUMENT"}`
)

func fcmError(status, message string, details ...string) string {
	return `{"error":{"status":"` + status + `","message":"` + message + `","details":[` + strings.Join(details, ",") + `]}}`
}

func badRequestDetail(field string) string {
	return `{"@type":"type.googleapis.com/google.rpc.BadRequest","fieldViolations":[{"field":"` + field + `","description":"invalid"}]}`
}

func TestClient_Send_PrunesOnlyDeadTokens(t *testing.T) {
	t.Parallel()

	const token = "device-token-0123456789"
	tests := []struct {
		name      string
		status    int
		body      string
		truncated bool
		wantPrune bool
	}{
		{name: "unregistered", status: 404, body: fcmError("NOT_FOUND", "Requested entity was not found.", unregisteredDetail), wantPrune: true},
		{name: "unregistered after another detail", status: 404, body: fcmError("NOT_FOUND", "gone", `{"@type":"type.googleapis.com/google.rpc.DebugInfo"}`, unregisteredDetail), wantPrune: true},
		{name: "invalid argument naming the token in the message", status: 400, body: fcmError("INVALID_ARGUMENT", "The registration token is not a valid FCM registration token", invalidArgDetail), wantPrune: true},
		{name: "invalid argument with a message.token violation", status: 400, body: fcmError("INVALID_ARGUMENT", "Request contains an invalid argument.", invalidArgDetail, badRequestDetail("message.token")), wantPrune: true},
		{name: "message.token violation without FcmError detail", status: 400, body: fcmError("INVALID_ARGUMENT", "Request contains an invalid argument.", badRequestDetail("message.token")), wantPrune: true},
		{name: "bad payload", status: 400, body: fcmError("INVALID_ARGUMENT", "Invalid value at 'message.data[0].value'", invalidArgDetail, badRequestDetail("message.data[0].value"))},
		{name: "invalid argument naming nothing", status: 400, body: fcmError("INVALID_ARGUMENT", "Request contains an invalid argument.", invalidArgDetail)},
		{name: "token violation under another status", status: 403, body: fcmError("PERMISSION_DENIED", "denied", badRequestDetail("message.token"))},
		{name: "bare 404", status: 404, body: fcmError("NOT_FOUND", "Requested entity was not found.")},
		{name: "html 404", status: 404, body: "<html><body>Not Found</body></html>"},
		{name: "empty 404", status: 404},
		{name: "empty 400", status: 400},
		{name: "unreadable body", status: 404, body: fcmError("NOT_FOUND", "gone", unregisteredDetail), truncated: true},
		{name: "unauthenticated", status: 401, body: fcmError("UNAUTHENTICATED", "bad credentials")},
		{name: "sender id mismatch", status: 403, body: fcmError("PERMISSION_DENIED", "SenderId mismatch", `{"@type":"type.googleapis.com/google.firebase.fcm.v1.FcmError","errorCode":"SENDER_ID_MISMATCH"}`)},
		{name: "quota", status: 429, body: fcmError("RESOURCE_EXHAUSTED", "quota", `{"@type":"type.googleapis.com/google.firebase.fcm.v1.FcmError","errorCode":"QUOTA_EXCEEDED"}`)},
		{name: "internal", status: 500, body: fcmError("INTERNAL", "boom")},
		{name: "unavailable", status: 503, body: fcmError("UNAVAILABLE", "later")},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			fcmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if tc.truncated {
					w.Header().Set("Content-Length", "4096")
				}
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer fcmSrv.Close()
			tokenSrv, _ := tokenServer(t)

			var logs bytes.Buffer
			client := newTestClient(t, fcmSrv, tokenSrv)
			client.logger = slog.New(slog.NewTextHandler(&logs, nil))
			metricsRec := &fakePushMetrics{}
			client.WithMetrics(metricsRec)

			invalid, err := client.Send(context.Background(), []string{token}, json.RawMessage(`{"data":{}}`))
			if err != nil {
				t.Fatalf("Send: %v", err)
			}

			var wantInvalid, wantFailures []string
			if tc.wantPrune {
				wantInvalid = []string{token}
			} else {
				wantFailures = []string{"fcm"}
				if !strings.Contains(logs.String(), "fcm send failed") {
					t.Errorf("logs = %q, want an fcm send failed line", logs.String())
				}
			}
			if !slices.Equal(invalid, wantInvalid) {
				t.Errorf("invalid = %v, want %v", invalid, wantInvalid)
			}
			if !slices.Equal(metricsRec.platforms, wantFailures) {
				t.Errorf("delivery failures = %v, want %v", metricsRec.platforms, wantFailures)
			}
			if strings.Contains(logs.String(), token) {
				t.Errorf("logs contain the full device token: %q", logs.String())
			}
		})
	}
}

func TestClient_Send_MixedBatchPrunesOnlyTheDeadToken(t *testing.T) {
	t.Parallel()

	fcmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		switch {
		case bytes.Contains(body, []byte("dead")):
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(fcmError("NOT_FOUND", "gone", unregisteredDetail)))
		case bytes.Contains(body, []byte("flaky")):
			w.WriteHeader(http.StatusServiceUnavailable)
		case bytes.Contains(body, []byte("lost")):
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer fcmSrv.Close()
	tokenSrv, _ := tokenServer(t)

	client := newTestClient(t, fcmSrv, tokenSrv)
	invalid, err := client.Send(context.Background(), []string{"ok", "flaky", "dead", "lost"}, json.RawMessage(`{"data":{}}`))
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if !slices.Equal(invalid, []string{"dead"}) {
		t.Errorf("invalid = %v, want [dead]", invalid)
	}
}
