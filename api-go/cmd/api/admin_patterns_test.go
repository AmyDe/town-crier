package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var adminRoutePattern = regexp.MustCompile(`HandleFunc\("([A-Z]+ /v1/admin/[^"]*)",\s*requireAdminKey\(`)

// The Auth0 fallback-deny policy runs before the X-Admin-Key gate, so an admin
// route missing from anonymousPatterns answers 401 to every caller.
func TestAnonymousPatterns_IncludesEveryAdminKeyRoute(t *testing.T) {
	t.Parallel()

	files, err := filepath.Glob(filepath.Join("..", "..", "internal", "admin", "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	var routes []string
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range adminRoutePattern.FindAllStringSubmatch(string(src), -1) {
			routes = append(routes, m[1])
		}
	}
	if len(routes) < 18 {
		t.Fatalf("found %d admin routes, want at least 18: the source scan no longer matches how routes are registered", len(routes))
	}
	for _, r := range routes {
		if _, ok := anonymousPatterns[r]; !ok {
			t.Errorf("anonymousPatterns must include %q", r)
		}
	}
}
