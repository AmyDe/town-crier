package fcm

import (
	"bytes"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestNewClient_InvalidServiceAccountErrors(t *testing.T) {
	t.Parallel()

	ecKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate ecdsa key: %v", err)
	}
	ecDER, err := x509.MarshalPKCS8PrivateKey(ecKey)
	if err != nil {
		t.Fatalf("marshal ecdsa key: %v", err)
	}
	account := func(email, tokenURI, key string) string {
		raw, err := json.Marshal(map[string]string{"client_email": email, "token_uri": tokenURI, "private_key": key})
		if err != nil {
			t.Fatalf("marshal service account: %v", err)
		}
		return string(raw)
	}
	pemOf := func(der []byte) string {
		return string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	}

	const prefix = "fcm: fcm: invalid service account: "
	tests := []struct {
		name string
		json string
		want string
	}{
		{name: "malformed json", json: "{not json", want: prefix + "parse json: invalid character 'n' looking for beginning of object key string"},
		{name: "no client email", json: account("", "https://example.test", "k"), want: prefix + "client_email is empty"},
		{name: "no token uri", json: account("a@b", "", "k"), want: prefix + "token_uri is empty"},
		{name: "not pem", json: account("a@b", "https://example.test", "not a pem"), want: prefix + "private_key is not PEM"},
		{name: "not pkcs8", json: account("a@b", "https://example.test", pemOf([]byte("junk"))), want: prefix + "parse pkcs8 private key: "},
		{name: "not rsa", json: account("a@b", "https://example.test", pemOf(ecDER)), want: prefix + "private_key is not an RSA key"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := NewClient(Options{Enabled: true, ProjectID: "p", ServiceAccountJSON: tc.json}, testLogger(), time.Now)
			if !errors.Is(err, ErrInvalidServiceAccount) {
				t.Fatalf("err = %v, want ErrInvalidServiceAccount", err)
			}
			got := err.Error()
			if strings.HasSuffix(tc.want, ": ") {
				if !strings.HasPrefix(got, tc.want) {
					t.Errorf("err = %q, want prefix %q", got, tc.want)
				}
				return
			}
			if got != tc.want {
				t.Errorf("err = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestClient_Send_LogsTokenExchangeFailure(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		status int
		body   string
		want   string
	}{
		{name: "rejected", status: 400, body: `{"error":"invalid_grant"}`, want: `fcm: obtain access token: fcm: token endpoint status 400: {"error":"invalid_grant"}`},
		{name: "not json", status: 200, body: `x`, want: `fcm: obtain access token: fcm: parse token response: invalid character 'x' looking for beginning of value`},
		{name: "no access token", status: 200, body: `{}`, want: `fcm: obtain access token: fcm: token response carried no access_token`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tokenSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer tokenSrv.Close()
			fcmSrv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
				t.Error("FCM must not be called without an access token")
			}))
			defer fcmSrv.Close()

			client := newTestClient(t, fcmSrv, tokenSrv)
			var logs bytes.Buffer
			client.logger = slog.New(slog.NewJSONHandler(&logs, nil))

			if _, err := client.Send(context.Background(), []string{"tok"}, json.RawMessage(`{"data":{}}`)); err != nil {
				t.Fatalf("Send: %v", err)
			}

			var line struct {
				Error string `json:"error"`
			}
			if err := json.Unmarshal(logs.Bytes(), &line); err != nil {
				t.Fatalf("decode log %q: %v", logs.String(), err)
			}
			if line.Error != tc.want {
				t.Errorf("logged error = %q, want %q", line.Error, tc.want)
			}
		})
	}
}

func TestClient_RequestsMessagingScope(t *testing.T) {
	t.Parallel()
	pemBytes, pub := newTestKeyPEM(t)

	var assertion string
	tokenSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertion = r.PostFormValue("assertion")
		_, _ = w.Write([]byte(`{"access_token":"ya29.test","expires_in":3599}`))
	}))
	defer tokenSrv.Close()
	fcmSrv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer fcmSrv.Close()

	opts := Options{Enabled: true, ProjectID: "p", ServiceAccountJSON: newTestServiceAccountJSON(t, tokenSrv.URL, pemBytes)}
	client, err := newClientWithBaseURL(opts, fcmSrv.URL, &http.Client{}, testLogger(), fixedClock())
	if err != nil {
		t.Fatalf("newClientWithBaseURL: %v", err)
	}
	if _, err := client.Send(context.Background(), []string{"tok"}, json.RawMessage(`{"data":{}}`)); err != nil {
		t.Fatalf("Send: %v", err)
	}

	parts := strings.Split(assertion, ".")
	if len(parts) != 3 {
		t.Fatalf("assertion = %q, want a 3-part JWT", assertion)
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatalf("decode claims: %v", err)
	}
	var claims struct {
		Scope string `json:"scope"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		t.Fatalf("unmarshal claims: %v", err)
	}
	if want := "https://www.googleapis.com/auth/firebase.messaging"; claims.Scope != want {
		t.Errorf("scope = %q, want %q", claims.Scope, want)
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		t.Fatalf("decode signature: %v", err)
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(pub, crypto.SHA256, digest[:], signature); err != nil {
		t.Errorf("signature failed to verify: %v", err)
	}
}
