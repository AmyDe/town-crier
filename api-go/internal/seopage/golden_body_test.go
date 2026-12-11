package seopage

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite testdata/golden/go full-body goldens")

func TestRender_FullBodyGoldens(t *testing.T) {
	t.Parallel()
	mux := newTestMux(t, loadFixture(t))

	tests := []struct {
		golden, route string
		contains      []string
		absent        []string
	}{
		{"authority-cornwall.html", "/planning/cornwall", []string{"Work by trade"}, nil},
		{"town-cornwall-truro.html", "/planning/cornwall/truro", []string{"Work by trade in and around Truro"}, nil},
		{"authority-wrexham.html", "/planning/wrexham", nil, []string{"Work by trade"}},
		{"trade-scaffolders.html", "/planning/leads/scaffolders", nil, nil},
		{"leads.html", "/planning/leads", nil, nil},
		{"hub.html", "/planning", []string{"See planning leads by trade →"}, nil},
		{"sitemap.xml", "/sitemap.xml", []string{"/planning/leads/scaffolders"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.golden, func(t *testing.T) {
			t.Parallel()
			resp := get(t, mux, tt.route, true)
			if resp.Code != 200 {
				t.Fatalf("GET %s = %d", tt.route, resp.Code)
			}
			for _, s := range tt.contains {
				if !strings.Contains(resp.Body, s) {
					t.Errorf("GET %s body missing %q", tt.route, s)
				}
			}
			for _, s := range tt.absent {
				if strings.Contains(resp.Body, s) {
					t.Errorf("GET %s body must not contain %q", tt.route, s)
				}
			}
			path := filepath.Join("testdata", "golden", "go", tt.golden)
			if *update {
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatalf("mkdir: %v", err)
				}
				if err := os.WriteFile(path, []byte(resp.Body), 0o644); err != nil {
					t.Fatalf("write golden: %v", err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("read golden (run with -update): %v", err)
			}
			if !bytes.Equal([]byte(resp.Body), want) {
				t.Errorf("GET %s differs from %s; run go test -update if intended", tt.route, path)
			}
		})
	}
}
