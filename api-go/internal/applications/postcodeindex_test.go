package applications

import (
	"os"
	"strings"
	"testing"
)

func TestPostcodeFlat_MatchesIndexMigration(t *testing.T) {
	t.Parallel()
	sql, err := os.ReadFile("../platform/postgres/migrations/0064_applications_postcode_flat_index.sql")
	if err != nil {
		t.Fatalf("read migration: %v", err)
	}
	if want := "ON applications ((" + PostcodeFlat("postcode") + "))"; !strings.Contains(string(sql), want) {
		t.Errorf("migration does not contain %q", want)
	}
}
