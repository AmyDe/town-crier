package tc

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
)

const (
	testPreviewJSON = `{"authorityCode":"999","matches":[` +
		`{"planitName":"Example/26/00001/FUL","address":"12 Example Road","appState":"Undecided","startDate":"2026-03-04","decidedDate":null,` +
		`"shareUrl":"https://share.example.test/a/example-borough/Example/26/00001/FUL"},` +
		`{"planitName":"Example/25/00002/HSE","address":"12 Example Road","appState":null,"startDate":null,"decidedDate":"2025-11-20",` +
		`"shareUrl":"https://share.example.test/a/example-borough/Example/25/00002/HSE"}]}`

	testNoMatchesJSON = `{"authorityCode":"999","matches":[]}`

	testHideJSON = `{"id":7,"authorityCode":"999","address":"12 Example Road","note":"privacy request","createdAt":"2026-12-05T10:15:00Z","matchCount":2}`

	testHideListJSON = `[{"id":8,"authorityCode":"998","address":"3 Sample Lane","note":"","createdAt":"2026-12-06T08:00:00Z","matchCount":0},` +
		testHideJSON + `]`

	testAddedJSON = `{"hide":` + testHideJSON + `,"matches":[` +
		`{"planitName":"Example/26/00001/FUL","address":"12 Example Road","appState":"Undecided","startDate":"2026-03-04","decidedDate":null,` +
		`"shareUrl":"https://share.example.test/a/example-borough/Example/26/00001/FUL"}]}`

	zeroMatchMessage = "No applications match that address. Copy the address exactly as the public page shows it."
)

type stubReply struct {
	status int
	body   string
}

type recordedRequest struct {
	method string
	path   string
	query  url.Values
	body   string
}

type recorder struct {
	mu       sync.Mutex
	requests []recordedRequest
}

func (r *recorder) all() []recordedRequest {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.requests)
}

func (r *recorder) methods() []string {
	requests := r.all()
	methods := make([]string, 0, len(requests))
	for _, req := range requests {
		methods = append(methods, req.method)
	}
	return methods
}

// recordingServer answers each request by its method and records it.
func recordingServer(t *testing.T, replies map[string]stubReply) (*httptest.Server, *recorder) {
	t.Helper()
	rec := &recorder{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		rec.mu.Lock()
		rec.requests = append(rec.requests, recordedRequest{method: r.Method, path: r.URL.Path, query: r.URL.Query(), body: string(body)})
		rec.mu.Unlock()
		reply, ok := replies[r.Method]
		if !ok {
			reply = stubReply{status: http.StatusTeapot, body: "unexpected request"}
		}
		w.WriteHeader(reply.status)
		_, _ = io.WriteString(w, reply.body)
	}))
	t.Cleanup(server.Close)
	return server, rec
}

type commandRun func(context.Context, *Client, Env, *ParsedArgs) int

func runAgainst(t *testing.T, server *httptest.Server, run commandRun, args ...string) (int, string, string) {
	t.Helper()
	env, out, errBuf := captureEnv()
	code := run(context.Background(), clientFor(server), env, ParseArgs(args))
	t.Logf("tc %s\n%s%s", strings.Join(args, " "), errBuf.String(), out.String())
	return code, out.String(), errBuf.String()
}

func assertContains(t *testing.T, got string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(got, want) {
			t.Fatalf("output = %q, want %q", got, want)
		}
	}
}

func hideArgs(extra ...string) []string {
	return append([]string{"hide-address", "--authority", "example-borough", "--address", "12 Example Road"}, extra...)
}

func TestRunHideAddress_WithoutYesPreviewsAndWritesNothing(t *testing.T) {
	t.Parallel()
	server, rec := recordingServer(t, map[string]stubReply{http.MethodGet: {http.StatusOK, testPreviewJSON}})

	code, out, _ := runAgainst(t, server, runHideAddress, hideArgs()...)

	if code != exitOK {
		t.Fatalf("exit code = %d, want 0", code)
	}
	if got := rec.methods(); !slices.Equal(got, []string{http.MethodGet}) {
		t.Fatalf("requests = %v, want one GET", got)
	}
	assertContains(t, out,
		"REFERENCE", "STATE", "START", "DECIDED", "ADDRESS", "SHARE URL",
		"Example/26/00001/FUL", "Undecided", "2026-03-04", "2025-11-20", "12 Example Road",
		"https://share.example.test/a/example-borough/Example/25/00002/HSE",
		"Run again with --yes to hide these applications from the public pages.")
}

func TestRunHideAddress_EncodesPreviewQuery(t *testing.T) {
	t.Parallel()
	server, rec := recordingServer(t, map[string]stubReply{http.MethodGet: {http.StatusOK, testPreviewJSON}})
	address := "Flat 2 & 3, 12 Example Road #4 + yard?"

	runAgainst(t, server, runHideAddress, "hide-address", "--authority", "example-borough", "--address", address)

	reqs := rec.all()
	if len(reqs) != 1 || reqs[0].path != "/v1/admin/address-hides/preview" {
		t.Fatalf("requests = %+v, want one preview", reqs)
	}
	if got := reqs[0].query.Get("address"); got != address {
		t.Fatalf("address = %q, want %q", got, address)
	}
	if got := reqs[0].query.Get("authority"); got != "example-borough" {
		t.Fatalf("authority = %q", got)
	}
}

func TestRunHideAddress_ZeroMatchesExitsOneWithoutPost(t *testing.T) {
	t.Parallel()
	for name, args := range map[string][]string{"preview only": hideArgs(), "with yes": hideArgs("--yes")} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			server, rec := recordingServer(t, map[string]stubReply{http.MethodGet: {http.StatusOK, testNoMatchesJSON}})

			code, _, errOut := runAgainst(t, server, runHideAddress, args...)

			if code != exitUsage {
				t.Fatalf("exit code = %d, want 1", code)
			}
			if got := rec.methods(); !slices.Equal(got, []string{http.MethodGet}) {
				t.Fatalf("requests = %v, want one GET", got)
			}
			assertContains(t, errOut, zeroMatchMessage)
		})
	}
}

func TestRunHideAddress_WithYesPostsOnce(t *testing.T) {
	t.Parallel()
	server, rec := recordingServer(t, map[string]stubReply{
		http.MethodGet:  {http.StatusOK, testPreviewJSON},
		http.MethodPost: {http.StatusCreated, testAddedJSON},
	})

	code, out, _ := runAgainst(t, server, runHideAddress, hideArgs("--note", "privacy request", "--yes")...)

	if code != exitOK {
		t.Fatalf("exit code = %d, want 0", code)
	}
	if got := rec.methods(); !slices.Equal(got, []string{http.MethodGet, http.MethodPost}) {
		t.Fatalf("requests = %v, want GET then POST", got)
	}
	post := rec.all()[1]
	if post.path != "/v1/admin/address-hides" {
		t.Fatalf("path = %q", post.path)
	}
	if want := `{"authority":"example-borough","address":"12 Example Road","note":"privacy request"}`; post.body != want {
		t.Fatalf("body = %s, want %s", post.body, want)
	}
	assertContains(t, out, "Stored hide rule 7.", "Example/26/00001/FUL", "https://share.example.test/a/example-borough/Example/26/00001/FUL")
	if strings.Contains(out, "Run again with --yes") {
		t.Fatalf("output = %q, must not ask for --yes again", out)
	}
}

func TestRunHideAddress_ExistingRuleSaysAlreadyHidden(t *testing.T) {
	t.Parallel()
	server, _ := recordingServer(t, map[string]stubReply{
		http.MethodGet:  {http.StatusOK, testPreviewJSON},
		http.MethodPost: {http.StatusOK, testAddedJSON},
	})

	code, out, _ := runAgainst(t, server, runHideAddress, hideArgs("--yes")...)

	if code != exitOK {
		t.Fatalf("exit code = %d, want 0", code)
	}
	assertContains(t, out, "Already hidden (rule 7).", "Example/26/00001/FUL")
}

func TestRunHideAddress_APIFailures(t *testing.T) {
	t.Parallel()
	preview := stubReply{http.StatusOK, testPreviewJSON}
	tests := map[string]struct {
		replies  map[string]stubReply
		wantCode int
		wantErr  string
	}{
		"preview rejected": {
			replies:  map[string]stubReply{http.MethodGet: {http.StatusBadRequest, `{"error":"unknown authority"}`}},
			wantCode: exitRuntime,
			wantErr:  `API error (400): {"error":"unknown authority"}`,
		},
		"post matches nothing": {
			replies: map[string]stubReply{
				http.MethodGet:  preview,
				http.MethodPost: {http.StatusUnprocessableEntity, `{"error":"No applications match that address, so nothing was hidden.","message":null}`},
			},
			wantCode: exitUsage,
			wantErr:  zeroMatchMessage,
		},
		"post fails": {
			replies:  map[string]stubReply{http.MethodGet: preview, http.MethodPost: {http.StatusInternalServerError, "boom"}},
			wantCode: exitRuntime,
			wantErr:  "API error (500): boom",
		},
		"post response unreadable": {
			replies:  map[string]stubReply{http.MethodGet: preview, http.MethodPost: {http.StatusCreated, "not json"}},
			wantCode: exitRuntime,
			wantErr:  "The address is hidden, but the response could not be read",
		},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			server, _ := recordingServer(t, tc.replies)

			code, _, errOut := runAgainst(t, server, runHideAddress, hideArgs("--yes")...)

			if code != tc.wantCode {
				t.Fatalf("exit code = %d, want %d", code, tc.wantCode)
			}
			assertContains(t, errOut, tc.wantErr)
		})
	}
}

func TestRunHideAddress_UsageErrorsSendNothing(t *testing.T) {
	t.Parallel()
	for name, args := range map[string][]string{
		"no authority":    {"hide-address", "--address", "12 Example Road", "--yes"},
		"no address":      {"hide-address", "--authority", "example-borough", "--yes"},
		"blank authority": {"hide-address", "--authority", " ", "--address", "12 Example Road"},
		"blank address":   {"hide-address", "--authority", "example-borough", "--address", " "},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			server, rec := recordingServer(t, nil)

			code, _, errOut := runAgainst(t, server, runHideAddress, args...)

			if code != exitUsage || len(rec.all()) != 0 {
				t.Fatalf("exit code = %d requests = %v, want 1 and none", code, rec.methods())
			}
			assertContains(t, errOut, "Usage: tc hide-address")
		})
	}
}

func TestRunListHiddenAddresses_PrintsTable(t *testing.T) {
	t.Parallel()
	server, rec := recordingServer(t, map[string]stubReply{http.MethodGet: {http.StatusOK, testHideListJSON}})

	code, out, _ := runAgainst(t, server, runListHiddenAddresses, "list-hidden-addresses")

	if code != exitOK {
		t.Fatalf("exit code = %d, want 0", code)
	}
	if reqs := rec.all(); len(reqs) != 1 || reqs[0].path != "/v1/admin/address-hides" {
		t.Fatalf("requests = %+v, want one list", reqs)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 3 {
		t.Fatalf("output = %q, want a header and two rows", out)
	}
	for i, want := range [][]string{
		{"ID", "AUTHORITY", "ADDRESS", "NOTE", "CREATED", "MATCHES"},
		{"8", "998", "3 Sample Lane", "-", "2026-12-06", "0"},
		{"7", "999", "12 Example Road", "privacy request", "2026-12-05", "2"},
	} {
		assertContains(t, lines[i], want...)
	}
}

func TestRunListHiddenAddresses_APIFailure(t *testing.T) {
	t.Parallel()
	server, _ := recordingServer(t, map[string]stubReply{http.MethodGet: {http.StatusUnauthorized, "no"}})

	code, _, errOut := runAgainst(t, server, runListHiddenAddresses, "list-hidden-addresses")

	if code != exitRuntime {
		t.Fatalf("exit code = %d, want 2", code)
	}
	assertContains(t, errOut, "API error (401): no")
}

func TestRunUnhideAddress_WithoutYesShowsRuleAndDeletesNothing(t *testing.T) {
	t.Parallel()
	server, rec := recordingServer(t, map[string]stubReply{http.MethodGet: {http.StatusOK, testHideListJSON}})

	code, out, _ := runAgainst(t, server, runUnhideAddress, "unhide-address", "--id", "7")

	if code != exitOK {
		t.Fatalf("exit code = %d, want 0", code)
	}
	if got := rec.methods(); !slices.Equal(got, []string{http.MethodGet}) {
		t.Fatalf("requests = %v, want one GET", got)
	}
	assertContains(t, out, "12 Example Road", "privacy request", "Run again with --yes to remove this rule.")
	if strings.Contains(out, "3 Sample Lane") {
		t.Fatalf("output = %q, want only rule 7", out)
	}
}

func TestRunUnhideAddress_WithoutYesUnknownRuleExitsOne(t *testing.T) {
	t.Parallel()
	server, rec := recordingServer(t, map[string]stubReply{http.MethodGet: {http.StatusOK, testHideListJSON}})

	code, _, errOut := runAgainst(t, server, runUnhideAddress, "unhide-address", "--id", "99")

	if code != exitUsage {
		t.Fatalf("exit code = %d, want 1", code)
	}
	if got := rec.methods(); !slices.Equal(got, []string{http.MethodGet}) {
		t.Fatalf("requests = %v, want one GET", got)
	}
	assertContains(t, errOut, "No hide rule with id 99.")
}

func TestRunUnhideAddress_WithYesDeletesOnce(t *testing.T) {
	t.Parallel()
	server, rec := recordingServer(t, map[string]stubReply{http.MethodDelete: {http.StatusNoContent, ""}})

	code, out, _ := runAgainst(t, server, runUnhideAddress, "unhide-address", "--id", "7", "--yes")

	if code != exitOK {
		t.Fatalf("exit code = %d, want 0", code)
	}
	reqs := rec.all()
	if len(reqs) != 1 || reqs[0].method != http.MethodDelete || reqs[0].path != "/v1/admin/address-hides/7" {
		t.Fatalf("requests = %+v, want one DELETE of rule 7", reqs)
	}
	assertContains(t, out, "Removed hide rule 7.")
}

func TestRunUnhideAddress_DeleteFailures(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		reply    stubReply
		wantCode int
		wantErr  string
	}{
		"no such rule": {stubReply{http.StatusNotFound, ""}, exitUsage, "No hide rule with id 7."},
		"server error": {stubReply{http.StatusInternalServerError, "boom"}, exitRuntime, "API error (500): boom"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			server, _ := recordingServer(t, map[string]stubReply{http.MethodDelete: tc.reply})

			code, _, errOut := runAgainst(t, server, runUnhideAddress, "unhide-address", "--id", "7", "--yes")

			if code != tc.wantCode {
				t.Fatalf("exit code = %d, want %d", code, tc.wantCode)
			}
			assertContains(t, errOut, tc.wantErr)
		})
	}
}

func TestRunUnhideAddress_UsageErrorsSendNothing(t *testing.T) {
	t.Parallel()
	for name, args := range map[string][]string{
		"no id":         {"unhide-address", "--yes"},
		"not a number":  {"unhide-address", "--id", "seven", "--yes"},
		"decimal":       {"unhide-address", "--id", "7.5", "--yes"},
		"path in value": {"unhide-address", "--id", "7/8", "--yes"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			server, rec := recordingServer(t, nil)

			code, _, errOut := runAgainst(t, server, runUnhideAddress, args...)

			if code != exitUsage || len(rec.all()) != 0 {
				t.Fatalf("exit code = %d requests = %v, want 1 and none", code, rec.methods())
			}
			assertContains(t, errOut, "Usage: tc unhide-address")
		})
	}
}

func TestRun_DispatchesAddressHideCommands(t *testing.T) {
	t.Parallel()
	server, rec := recordingServer(t, map[string]stubReply{
		http.MethodGet:    {http.StatusOK, testHideListJSON},
		http.MethodDelete: {http.StatusNoContent, ""},
	})
	for _, args := range [][]string{
		{"list-hidden-addresses"},
		{"unhide-address", "--id", "7", "--yes"},
		{"hide-address"},
	} {
		env, _, errBuf := captureEnv()
		Run(context.Background(), env, append(args, "--url", server.URL, "--api-key", "sk-test"))
		if strings.Contains(errBuf.String(), "Unknown command") {
			t.Fatalf("%v was not dispatched: %s", args, errBuf.String())
		}
	}
	if got := rec.methods(); !slices.Equal(got, []string{http.MethodGet, http.MethodDelete}) {
		t.Fatalf("requests = %v, want GET then DELETE", got)
	}
}

func TestRun_HelpListsAddressHideCommands(t *testing.T) {
	t.Parallel()
	env, out, _ := captureEnv()

	Run(context.Background(), env, []string{"help"})

	assertContains(t, out.String(), "hide-address", "list-hidden-addresses", "unhide-address", "--authority", "--address", "--note", "--id")
}

const (
	testPostcodePreviewJSON = `{"authorityCode":null,"postcode":"AB1 2CD","number":"22","matches":[` +
		`{"planitName":"Example/26/00001/FUL","address":"22 Example Road","appState":"Undecided","startDate":"2026-03-04","decidedDate":null,` +
		`"shareUrl":"https://share.example.test/a/example-borough/Example/26/00001/FUL"}]}`

	testPostcodeNoMatchesJSON = `{"authorityCode":null,"postcode":"AB1 2CD","number":"22","matches":[]}`

	testPostcodeHideJSON = `{"id":9,"authorityCode":null,"address":null,"postcode":"AB1 2CD","number":"22","note":"","createdAt":"2026-12-06T08:00:00Z","matchCount":0}`
)

func postcodeArgs(extra ...string) []string {
	return append([]string{"hide-address", "--postcode", "ab12cd", "--number", "22"}, extra...)
}

func TestRunHideAddress_PostcodeRulePreviewsWithoutWriting(t *testing.T) {
	t.Parallel()
	server, rec := recordingServer(t, map[string]stubReply{http.MethodGet: {http.StatusOK, testPostcodePreviewJSON}})

	code, out, _ := runAgainst(t, server, runHideAddress, postcodeArgs()...)

	if code != exitOK {
		t.Fatalf("exit code = %d, want 0", code)
	}
	reqs := rec.all()
	if len(reqs) != 1 || reqs[0].method != http.MethodGet || reqs[0].path != "/v1/admin/address-hides/preview" {
		t.Fatalf("requests = %+v, want one preview GET", reqs)
	}
	if reqs[0].query.Get("postcode") != "ab12cd" || reqs[0].query.Get("number") != "22" || reqs[0].query.Has("authority") {
		t.Fatalf("query = %v", reqs[0].query)
	}
	assertContains(t, out, "Example/26/00001/FUL", "Run again with --yes to hide these applications from the public pages.")
}

func TestRunHideAddress_PostcodeRuleWithNoMatchesStillStores(t *testing.T) {
	t.Parallel()
	t.Run("preview explains the rule covers future applications", func(t *testing.T) {
		t.Parallel()
		server, rec := recordingServer(t, map[string]stubReply{http.MethodGet: {http.StatusOK, testPostcodeNoMatchesJSON}})

		code, out, _ := runAgainst(t, server, runHideAddress, postcodeArgs()...)

		if code != exitOK || len(rec.all()) != 1 {
			t.Fatalf("exit code = %d requests = %v, want 0 and one GET", code, rec.methods())
		}
		assertContains(t, out, "future applications at that postcode and number", "Run again with --yes")
	})
	t.Run("yes posts the rule", func(t *testing.T) {
		t.Parallel()
		server, rec := recordingServer(t, map[string]stubReply{
			http.MethodGet:  {http.StatusOK, testPostcodeNoMatchesJSON},
			http.MethodPost: {http.StatusCreated, `{"hide":` + testPostcodeHideJSON + `,"matches":[]}`},
		})

		code, out, _ := runAgainst(t, server, runHideAddress, postcodeArgs("--note", "privacy request", "--yes")...)

		if code != exitOK {
			t.Fatalf("exit code = %d, want 0", code)
		}
		post := rec.all()[1]
		if want := `{"postcode":"ab12cd","number":"22","note":"privacy request"}`; post.body != want {
			t.Fatalf("body = %s, want %s", post.body, want)
		}
		assertContains(t, out, "Stored hide rule 9.")
	})
}

func TestRunHideAddress_RejectsMixedOrBadRuleFlags(t *testing.T) {
	t.Parallel()
	for name, args := range map[string][]string{
		"both sets":         {"hide-address", "--authority", "example-borough", "--address", "12 Example Road", "--postcode", "AB1 2CD", "--number", "22"},
		"authority+number":  {"hide-address", "--authority", "example-borough", "--number", "22"},
		"postcode only":     {"hide-address", "--postcode", "AB1 2CD"},
		"number only":       {"hide-address", "--number", "22"},
		"bad postcode":      {"hide-address", "--postcode", "nope", "--number", "22"},
		"bad number":        {"hide-address", "--postcode", "AB1 2CD", "--number", "22-24"},
		"flat as number":    {"hide-address", "--postcode", "AB1 2CD", "--number", "Flat 2"},
		"too long a number": {"hide-address", "--postcode", "AB1 2CD", "--number", "12345"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			server, rec := recordingServer(t, nil)

			code, _, errOut := runAgainst(t, server, runHideAddress, append(args, "--yes")...)

			if code != exitUsage || len(rec.all()) != 0 {
				t.Fatalf("exit code = %d requests = %v, want 1 and none", code, rec.methods())
			}
			assertContains(t, errOut, "Usage: tc hide-address")
		})
	}
}

func TestRunListHiddenAddresses_ShowsPostcodeRules(t *testing.T) {
	t.Parallel()
	server, _ := recordingServer(t, map[string]stubReply{http.MethodGet: {http.StatusOK, `[` + testPostcodeHideJSON + `,` + testHideJSON + `]`}})

	code, out, _ := runAgainst(t, server, runListHiddenAddresses, "list-hidden-addresses")

	if code != exitOK {
		t.Fatalf("exit code = %d, want 0", code)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 3 {
		t.Fatalf("output = %q, want a header and two rows", out)
	}
	assertContains(t, lines[1], "9", "-", "22, AB1 2CD", "2026-12-06")
	assertContains(t, lines[2], "7", "999", "12 Example Road")
}
