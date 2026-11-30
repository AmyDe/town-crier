package tc

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func serverHost(t *testing.T, server *httptest.Server) string {
	t.Helper()
	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("parse server url: %v", err)
	}
	return u.Host
}

// targetOrderServer records what stderr held when each request arrived.
func targetOrderServer(t *testing.T, errBuf *bytes.Buffer, status int) (*httptest.Server, *[]string) {
	t.Helper()
	var seen []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		seen = append(seen, errBuf.String())
		w.WriteHeader(status)
	}))
	t.Cleanup(server.Close)
	return server, &seen
}

func TestMutatingCommands_PrintTargetBeforeRequest(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		run  func(context.Context, *Client, Env, *ParsedArgs) int
		args []string
		in   string
	}{
		{"grant-subscription", runGrantSubscription, []string{"grant-subscription", "--email", "a@b.com", "--tier", "Pro"}, ""},
		{"generate-offer-codes", runGenerateOfferCodes, []string{"generate-offer-codes", "--count", "1", "--tier", "Pro", "--duration-days", "30", "--label", "l"}, ""},
		{"delete-user", runDeleteUser, []string{"delete-user", "--email", "a@b.com", "--yes"}, "a@b.com\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var errBuf bytes.Buffer
			server, seen := targetOrderServer(t, &errBuf, http.StatusOK)
			env := Env{In: strings.NewReader(tt.in), Out: &bytes.Buffer{}, Err: &errBuf}

			tt.run(context.Background(), clientFor(server), env, ParseArgs(tt.args))

			want := "Target: " + serverHost(t, server) + "\n"
			if len(*seen) != 1 {
				t.Fatalf("requests = %d, want 1", len(*seen))
			}
			if !strings.Contains((*seen)[0], want) {
				t.Fatalf("stderr at request time = %q, want %q", (*seen)[0], want)
			}
			if strings.Contains(errBuf.String(), "sk-test") || strings.Contains(errBuf.String(), "/v1/") {
				t.Fatalf("stderr = %q, must carry host only", errBuf.String())
			}
		})
	}
}

func TestRunDeleteUser_WithoutYesSendsNothingAndExits1(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		args []string
		want string
	}{
		{"email", []string{"delete-user", "--email", "jo@example.com"}, "jo@example.com"},
		{"user id", []string{"delete-user", "--user-id", "auth0|jo"}, "auth0|jo"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			server, got := eraseServer(t, http.StatusOK, `{"userIds":["x"]}`)
			env, _, errBuf := deleteUserEnv(tt.want + "\n")

			code := runDeleteUser(context.Background(), clientFor(server), env, ParseArgs(tt.args))

			if code != exitUsage {
				t.Fatalf("exit code = %d, want 1", code)
			}
			if got.calls != 0 {
				t.Fatalf("requests = %d, want 0", got.calls)
			}
			for _, want := range []string{"Target: " + serverHost(t, server), tt.want, "--yes"} {
				if !strings.Contains(errBuf.String(), want) {
					t.Fatalf("stderr = %q, want %q", errBuf.String(), want)
				}
			}
		})
	}
}

func TestParseArgs_YesIsAValuelessFlag(t *testing.T) {
	t.Parallel()
	got := ParseArgs([]string{"delete-user", "--yes", "--email", "a@b.com"})
	if _, ok := got.GetOptional("yes"); !ok {
		t.Fatal("--yes not parsed")
	}
	if v, _ := got.GetOptional("email"); v != "a@b.com" {
		t.Fatalf("email = %q, want a@b.com", v)
	}
	trailing := ParseArgs([]string{"delete-user", "--email", "a@b.com", "--yes"})
	if _, ok := trailing.GetOptional("yes"); !ok {
		t.Fatal("trailing --yes not parsed")
	}
}
