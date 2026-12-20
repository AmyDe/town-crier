package tc

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

type capturedRequest struct {
	mu                 sync.Mutex
	method, path, body string
}

func exclusionServer(t *testing.T, status int, response string) (*httptest.Server, *capturedRequest) {
	t.Helper()
	rec := &capturedRequest{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		rec.mu.Lock()
		rec.method, rec.path, rec.body = r.Method, r.URL.Path, string(b)
		rec.mu.Unlock()
		w.WriteHeader(status)
		_, _ = io.WriteString(w, response)
	}))
	t.Cleanup(srv.Close)
	return srv, rec
}

func runCmd(t *testing.T, srv *httptest.Server, args ...string) (code int, out, errOut string) {
	t.Helper()
	var o, e strings.Builder
	code = Run(context.Background(), Env{Out: &o, Err: &e, In: strings.NewReader("")},
		append(args, "--url", srv.URL, "--api-key", "k"))
	return code, o.String(), e.String()
}

func TestExcludeFromStats_ByEmailAndUserID(t *testing.T) {
	t.Parallel()
	srv, rec := exclusionServer(t, 200, `{"userId":"auth0|u1","email":"t@example.com","excluded":true}`)

	code, out, _ := runCmd(t, srv, "exclude-from-stats", "--email", "t@example.com")
	if code != exitOK || rec.method != "PUT" || rec.path != statsExclusionPath || rec.body != `{"email":"t@example.com","excluded":true}` {
		t.Fatalf("code=%d req=%+v", code, rec)
	}
	if !strings.Contains(out, "auth0|u1 (t@example.com) is now excluded from stats") {
		t.Errorf("out = %q", out)
	}

	code, _, _ = runCmd(t, srv, "include-in-stats", "--user-id", "apple|123")
	if code != exitOK || rec.body != `{"userId":"apple|123","excluded":false}` {
		t.Errorf("code=%d body=%s", code, rec.body)
	}
}

func TestExcludeFromStats_UsageAndUnknownUser(t *testing.T) {
	t.Parallel()
	srv, rec := exclusionServer(t, 404, "")

	for _, args := range [][]string{
		{"exclude-from-stats"},
		{"exclude-from-stats", "--email", "a@example.com", "--user-id", "x"},
	} {
		if code, _, errOut := runCmd(t, srv, args...); code != exitUsage || !strings.Contains(errOut, "exactly one") {
			t.Errorf("%v: code=%d err=%q", args, code, errOut)
		}
	}
	if rec.method != "" {
		t.Errorf("request sent despite usage error: %+v", rec)
	}
	code, _, errOut := runCmd(t, srv, "exclude-from-stats", "--email", "ghost@example.com")
	if code != exitRuntime || !strings.Contains(errOut, "User not found: ghost@example.com") {
		t.Errorf("code=%d err=%q", code, errOut)
	}
}

func TestExcludedDomainCommands(t *testing.T) {
	t.Parallel()
	srv, rec := exclusionServer(t, 200, `{"domain":"example.com"}`)

	if code, out, _ := runCmd(t, srv, "add-excluded-domain", "--domain", "Example.com"); code != exitOK ||
		rec.method != "PUT" || rec.path != excludedDomainsPath || rec.body != `{"domain":"Example.com"}` ||
		!strings.Contains(out, "example.com is now excluded from stats") {
		t.Errorf("add: code=%d req=%+v out=%q", code, rec, out)
	}
	if code, _, _ := runCmd(t, srv, "remove-excluded-domain", "--domain", "example.com"); code != exitOK ||
		rec.method != "DELETE" || rec.path != excludedDomainsPath+"/example.com" {
		t.Errorf("remove: code=%d req=%+v", code, rec)
	}
	if code, _, errOut := runCmd(t, srv, "add-excluded-domain"); code != exitUsage || !strings.Contains(errOut, "--domain") {
		t.Errorf("missing domain: code=%d err=%q", code, errOut)
	}
}

func TestExcludedDomainCommands_ErrorStatuses(t *testing.T) {
	t.Parallel()
	bad, _ := exclusionServer(t, 400, "")
	if code, _, errOut := runCmd(t, bad, "add-excluded-domain", "--domain", "nope"); code != exitUsage || !strings.Contains(errOut, "Invalid domain") {
		t.Errorf("400: code=%d err=%q", code, errOut)
	}
	missing, _ := exclusionServer(t, 404, "")
	if code, _, errOut := runCmd(t, missing, "remove-excluded-domain", "--domain", "example.com"); code != exitRuntime || !strings.Contains(errOut, "not in the excluded list") {
		t.Errorf("404: code=%d err=%q", code, errOut)
	}
}

func TestListExcludedDomains(t *testing.T) {
	t.Parallel()
	srv, _ := exclusionServer(t, 200, `{"domains":[{"domain":"example.com","createdAt":"2026-07-01T00:00:00Z"}]}`)
	code, out, _ := runCmd(t, srv, "list-excluded-domains")
	if code != exitOK || !strings.Contains(out, "example.com") || !strings.Contains(out, "2026-07-01") {
		t.Errorf("code=%d out=%q", code, out)
	}
	empty, _ := exclusionServer(t, 200, `{"domains":[]}`)
	if _, out, _ := runCmd(t, empty, "list-excluded-domains"); !strings.Contains(out, "No excluded domains") {
		t.Errorf("empty out = %q", out)
	}
}

func TestStats_CommissionFlagValidation(t *testing.T) {
	t.Parallel()
	srv, rec := exclusionServer(t, 200, `{}`)
	for _, v := range []string{"abc", "100", "-1", "1.5"} {
		if code, _, errOut := runCmd(t, srv, "stats", "--commission", v); code != exitUsage || !strings.Contains(errOut, "Invalid --commission") {
			t.Errorf("%s: code=%d err=%q", v, code, errOut)
		}
	}
	if rec.method != "" {
		t.Errorf("request sent despite invalid flag")
	}
}
