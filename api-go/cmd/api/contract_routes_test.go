package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"go/ast"
	"go/constant"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric/noop"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/AmyDe/town-crier/api-go/internal/devicetokens"
	"github.com/AmyDe/town-crier/api-go/internal/metrics"
	"github.com/AmyDe/town-crier/api-go/internal/notificationstate"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
	"github.com/AmyDe/town-crier/api-go/internal/shareevents"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptions"
)

const contractDir = "../../testdata/contract"

type contractRoute struct {
	Method    string   `json:"method"`
	Path      string   `json:"path"`
	Clients   []string `json:"clients"`
	Reason    string   `json:"reason"`
	Contracts []struct {
		Name    string   `json:"name"`
		Clients []string `json:"clients"`
	} `json:"contracts"`
}

func (r contractRoute) pattern() string { return r.Method + " " + r.Path }

func readContractRoutes(t *testing.T) []contractRoute {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(contractDir, "routes.json"))
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var routes []contractRoute
	if err := dec.Decode(&routes); err != nil {
		t.Fatalf("decode routes.json: %v", err)
	}
	return routes
}

// unmountedPatterns are registered by code that the router does not call.
var unmountedPatterns = []string{"GET /v1/applications/search"}

func contractScoped(pattern string) bool {
	_, path, found := strings.Cut(pattern, " ")
	if !found {
		path = pattern
	}
	return strings.HasPrefix(path, "/v1/") &&
		!strings.HasPrefix(path, "/v1/admin/") &&
		!strings.HasPrefix(path, "/v1/webhooks/")
}

// registeredPatterns type-checks every package of this module and returns the
// pattern of each net/http mux registration. http.ServeMux cannot list its
// patterns, so the source is the only complete record of them.
func registeredPatterns(t *testing.T) []string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "list", "-export", "-deps", "-json=ImportPath,Dir,Export,GoFiles,Module", "./...")
	cmd.Dir = "../.."
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v: %s", err, stderr.String())
	}

	type listed struct {
		ImportPath, Dir, Export string
		GoFiles                 []string
		Module                  *struct{ Main bool }
	}
	exports := map[string]string{}
	var own []listed
	for dec := json.NewDecoder(bytes.NewReader(out)); ; {
		var p listed
		if err := dec.Decode(&p); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatalf("decode go list: %v", err)
		}
		exports[p.ImportPath] = p.Export
		if p.Module != nil && p.Module.Main {
			own = append(own, p)
		}
	}

	fset := token.NewFileSet()
	imp := importer.ForCompiler(fset, "gc", func(path string) (io.ReadCloser, error) {
		return os.Open(exports[path])
	})
	registrars := []string{
		"(*net/http.ServeMux).Handle", "(*net/http.ServeMux).HandleFunc",
		"net/http.Handle", "net/http.HandleFunc",
	}

	var patterns []string
	for _, p := range own {
		var files []*ast.File
		for _, name := range p.GoFiles {
			f, err := parser.ParseFile(fset, filepath.Join(p.Dir, name), nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			files = append(files, f)
		}
		info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Uses: map[*ast.Ident]types.Object{}}
		conf := types.Config{Importer: imp}
		if _, err := conf.Check(p.ImportPath, fset, files, info); err != nil {
			t.Fatalf("type-check %s: %v", p.ImportPath, err)
		}

		isRegistrar := func(id *ast.Ident) bool {
			fn, ok := info.Uses[id].(*types.Func)
			return ok && slices.Contains(registrars, fn.FullName())
		}
		called := map[*ast.Ident]bool{}
		for _, f := range files {
			ast.Inspect(f, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || !isRegistrar(sel.Sel) {
					return true
				}
				called[sel.Sel] = true
				value := info.Types[call.Args[0]].Value
				if value == nil {
					t.Errorf("%s: route pattern must be a constant so the contract check can read it", fset.Position(call.Pos()))
					return true
				}
				patterns = append(patterns, constant.StringVal(value))
				return true
			})
		}
		for id := range info.Uses {
			if isRegistrar(id) && !called[id] {
				t.Errorf("%s: register routes by calling Handle or HandleFunc directly", fset.Position(id.Pos()))
			}
		}
	}
	return patterns
}

func TestContractRoutes_DeclareEveryRegisteredRoute(t *testing.T) {
	t.Parallel()

	declared := map[string]bool{}
	for _, r := range readContractRoutes(t) {
		if declared[r.pattern()] {
			t.Errorf("routes.json lists %q twice", r.pattern())
		}
		declared[r.pattern()] = true
	}
	registered := map[string]bool{}
	for _, p := range registeredPatterns(t) {
		if contractScoped(p) && !slices.Contains(unmountedPatterns, p) {
			registered[p] = true
			if !declared[p] {
				t.Errorf("route %q is not in testdata/contract/routes.json: add it and name the clients that call it", p)
			}
		}
	}
	for p := range declared {
		if !registered[p] {
			t.Errorf("routes.json lists %q, which is not a registered /v1/ route in contract scope", p)
		}
	}
}

// Not parallel: recordSpansFor swaps the global tracer provider.
func TestContractRoutes_AreMountedOnTheRouter(t *testing.T) {
	// Every dependency is non-nil so that no conditional route stays unmounted.
	// The deny-all validator stops authenticated requests before any handler.
	h := newRouter(denyAllValidator{}, nil, newFakeProfileStore(), profiles.NoOpAuth0Client{}, profiles.CascadeDeleters{}, profiles.ExportReaders{},
		struct {
			devicetokens.Store
			fakeDeviceCounts
		}{},
		struct{ notificationstate.Store }{}, struct{ notifStoreReader }{}, &fakeWatchZoneStore{}, fakeAppStore{}, fakeSavedStore{},
		testGeocodeClient(t), testDesignationClient(t), fakeOfferStore{}, fakeAdminStore{}, "s3cret", "",
		&subscriptions.JWSVerifier{}, fakeSubNotifStore{}, "", nil, metrics.New(noop.NewMeterProvider().Meter("contract")), nil, 1000, 1000, pollingAdminDeps{}, nil, nil, nil,
		struct{ shareevents.Store }{}, webhookDeps{store: fakeWebhookStore{}, sender: fakeWebhookSender{}}, fakeHideStore{}, slog.New(slog.DiscardHandler))

	for _, r := range readContractRoutes(t) {
		if got := matchedPattern(t, h, r.pattern()); got != r.pattern() {
			t.Errorf("%q: the router matched %q", r.pattern(), got)
		}
	}
	for _, p := range unmountedPatterns {
		if got := matchedPattern(t, h, p); got == p {
			t.Errorf("%q is mounted now: declare it in routes.json and drop it from unmountedPatterns", p)
		}
	}
}

// matchedPattern requests a path that fits pattern and returns the route that
// RouteSpan records. The outer span catches the paths otelhttp does not trace.
func matchedPattern(t *testing.T, h http.Handler, pattern string) string {
	t.Helper()
	prev := otel.GetTracerProvider()
	rec := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(rec))
	otel.SetTracerProvider(tp)
	defer func() {
		_ = tp.Shutdown(context.Background())
		otel.SetTracerProvider(prev)
	}()

	method, path, _ := strings.Cut(pattern, " ")
	segments := strings.Split(strings.ReplaceAll(path, "{$}", ""), "/")
	for i, s := range segments {
		if strings.HasPrefix(s, "{") {
			segments[i] = "x"
		}
	}
	ctx, outer := tp.Tracer("contract").Start(context.Background(), "outer")
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(ctx, method, strings.Join(segments, "/"), nil))
	outer.End()

	for _, s := range rec.Ended() {
		if route := attrStr(s, "http.route"); route != "" {
			return route
		}
	}
	return ""
}

type fakeDeviceCounts struct{}

func (fakeDeviceCounts) CountsByUsers(context.Context, []string) (map[string]int, error) {
	return map[string]int{}, nil
}
func (fakeDeviceCounts) Count(context.Context, []string) (int, error) { return 0, nil }

func TestContractRoutes_ClientListsAreComplete(t *testing.T) {
	t.Parallel()

	known := []string{"ios", "android", "web"}
	for _, r := range readContractRoutes(t) {
		if r.Method == "" || !strings.HasPrefix(r.Path, "/v1/") || r.Clients == nil {
			t.Errorf("%q: method, a /v1/ path and a clients list are required", r.pattern())
		}
		if (len(r.Clients) == 0) != (r.Reason != "") {
			t.Errorf("%q: give a reason if, and only if, no client calls the route", r.pattern())
		}
		for _, c := range r.Clients {
			if !slices.Contains(known, c) {
				t.Errorf("%q: unknown client %q", r.pattern(), c)
			}
		}
		if len(r.Contracts) == 0 {
			continue
		}
		var covered []string
		for _, contract := range r.Contracts {
			for _, c := range contract.Clients {
				if c == "web" || !slices.Contains(r.Clients, c) {
					t.Errorf("%q: contract %q lists %q, which must be a mobile client of the route", r.pattern(), contract.Name, c)
				}
				covered = append(covered, c)
			}
		}
		for _, c := range r.Clients {
			if c != "web" && !slices.Contains(covered, c) {
				t.Errorf("%q: no contract covers %q", r.pattern(), c)
			}
		}
	}
}
