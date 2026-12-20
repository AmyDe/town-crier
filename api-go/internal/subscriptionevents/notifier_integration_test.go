//go:build integration

package subscriptionevents

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/AmyDe/town-crier/api-go/internal/platform/postgres/pgtest"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
)

func TestNotifier_TotalsOmitAccountsExcludedFromStats(t *testing.T) {
	pool := pgtest.New(t)
	pgtest.Truncate(t, pool, "users", "stats_excluded_domains")
	ctx := context.Background()
	store := profiles.NewPostgresStore(pool)
	admin := profiles.NewPostgresAdminStore(pool)

	expiry := totalsNow.AddDate(1, 0, 0)
	for id, email := range map[string]string{
		"u-counted": "a@counted.example.com",
		"u-domain":  "b@excluded.example.com",
		"u-flagged": "c@counted.example.com",
	} {
		p, err := profiles.NewProfile(id, email, totalsNow)
		if err != nil {
			t.Fatalf("NewProfile %s: %v", id, err)
		}
		p.Tier = profiles.TierPro
		p.SubscriptionExpiry = &expiry
		if err := store.Save(ctx, p); err != nil {
			t.Fatalf("Save %s: %v", id, err)
		}
	}
	if err := admin.AddExcludedDomain(ctx, "excluded.example.com"); err != nil {
		t.Fatalf("AddExcludedDomain: %v", err)
	}
	if _, err := admin.SetExcludeFromStats(ctx, "u-flagged", true); err != nil {
		t.Fatalf("SetExcludeFromStats: %v", err)
	}

	srv, requests := captureServer(t, 200, 0)
	n := newTestNotifier(admin, []Webhook{{URL: srv.URL}}, srv.Client(), &syncBuffer{})
	n.Changed(ctx, snapFree, snapPro, SourceAdmin)
	n.Wait()

	reqs := requests()
	if len(reqs) != 1 {
		t.Fatalf("requests = %d, want 1", len(reqs))
	}
	var p Payload
	if err := json.Unmarshal(reqs[0].body, &p); err != nil {
		t.Fatal(err)
	}
	if p.Totals.Users != 1 || p.Totals.ByTier.Pro != 1 || p.Totals.Comped != 1 {
		t.Errorf("totals = %+v, want only the counted account", p.Totals)
	}
}
