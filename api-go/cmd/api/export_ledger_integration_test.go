//go:build integration

package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/auth"
	"github.com/AmyDe/town-crier/api-go/internal/billing"
	"github.com/AmyDe/town-crier/api-go/internal/devicetokens"
	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/notifications"
	"github.com/AmyDe/town-crier/api-go/internal/notificationstate"
	"github.com/AmyDe/town-crier/api-go/internal/offercodes"
	"github.com/AmyDe/town-crier/api-go/internal/platform/postgres/pgtest"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
	"github.com/AmyDe/town-crier/api-go/internal/savedapplications"
	"github.com/AmyDe/town-crier/api-go/internal/watchzones"
	"github.com/AmyDe/town-crier/api-go/internal/webhooks"
)

func TestExportData_ReturnsOnlyTheCallersLedgerRows(t *testing.T) {
	ctx := context.Background()
	pool := pgtest.New(t)
	pgtest.Truncate(t, pool, "users", "subscription_grants", "subscription_events")
	logger := slog.New(slog.DiscardHandler)

	const caller, other = "auth0|export-caller", "auth0|export-other"
	at := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
	users := profiles.NewPostgresStore(pool)
	ledger := entitlements.NewPostgresStore()
	for _, userID := range []string{caller, other} {
		profile, err := profiles.NewProfile(userID, "", at)
		if err != nil {
			t.Fatal(err)
		}
		if err := users.Save(ctx, profile); err != nil {
			t.Fatal(err)
		}
	}
	grant := func(userID, externalID string) {
		t.Helper()
		if _, err := ledger.Upsert(ctx, pool, entitlements.Grant{
			UserID: userID, Source: entitlements.SourceAdmin, ExternalID: externalID,
			Tier: entitlements.TierPro, Status: entitlements.StatusActive, LastEventAt: at,
		}); err != nil {
			t.Fatal(err)
		}
	}
	event := func(userID, eventID string, occurredAt time.Time, detail string) {
		t.Helper()
		outcome := entitlements.OutcomeApplied
		if userID == "" {
			outcome = entitlements.OutcomeNoUser
		}
		if err := ledger.AppendEvent(ctx, pool, entitlements.Event{
			UserID: userID, Source: entitlements.EventSourceAdmin, ExternalEventID: eventID,
			EventType: "grant", Outcome: outcome, Detail: []byte(detail), OccurredAt: occurredAt,
		}); err != nil {
			t.Fatal(err)
		}
	}
	grant(caller, "mine-grant-1")
	grant(other, "theirs-grant")
	grant(caller, "mine-grant-2")
	// Inserted out of time order, with a tie, to pin the (occurred_at, id) order.
	event(caller, "mine-late", at.Add(time.Hour), "")
	event(caller, "mine-early-a", at, `{"grantChange":"none"}`)
	event(other, "theirs-event", at, `{"marker":"theirs-detail"}`)
	event("", "nobody-event", at, `{"marker":"nobody-detail"}`)
	event(caller, "mine-early-b", at, "")

	webhookStore := webhooks.NewPostgresStore(pool)
	cascade, readers := gdprWiring(
		notifications.NewPostgresStore(pool),
		watchzones.NewPostgresStore(pool),
		savedapplications.NewPostgresStore(pool),
		devicetokens.NewPostgresStore(pool),
		notificationstate.NewPostgresStore(pool),
		offercodes.NewPostgresStore(pool, logger),
		webhookStore,
		entitlements.NewEraser(pool),
		pool,
		billing.NewEraser(nil, users),
	)
	mux := http.NewServeMux()
	profiles.Routes(mux, users, profiles.NoOpAuth0Client{}, cascade, readers, time.Now, logger)

	export := func() string {
		t.Helper()
		req := httptest.NewRequestWithContext(auth.WithSubject(ctx, caller), http.MethodGet, "/v1/me/data", nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /v1/me/data = %d %s", rec.Code, rec.Body)
		}
		return rec.Body.String()
	}
	body := export()

	var got struct {
		Grants []struct {
			ExternalID string `json:"externalId"`
		} `json:"subscriptionGrants"`
		Events []struct {
			ExternalEventID string          `json:"externalEventId"`
			Detail          json.RawMessage `json:"detail"`
		} `json:"subscriptionEvents"`
	}
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatal(err)
	}
	grantIDs := make([]string, 0, len(got.Grants))
	eventIDs := make([]string, 0, len(got.Events))
	for _, g := range got.Grants {
		grantIDs = append(grantIDs, g.ExternalID)
	}
	for _, e := range got.Events {
		eventIDs = append(eventIDs, e.ExternalEventID)
	}
	if want := "mine-grant-1,mine-grant-2"; strings.Join(grantIDs, ",") != want {
		t.Errorf("grants = %v, want %s", grantIDs, want)
	}
	if want := "mine-early-a,mine-early-b,mine-late"; strings.Join(eventIDs, ",") != want {
		t.Fatalf("events = %v, want %s", eventIDs, want)
	}
	if string(got.Events[0].Detail) != `{"grantChange":"none"}` || string(got.Events[1].Detail) != `null` {
		t.Errorf("details = %s, %s", got.Events[0].Detail, got.Events[1].Detail)
	}
	for _, leaked := range []string{other, "theirs", "nobody"} {
		if strings.Contains(body, leaked) {
			t.Errorf("export contains %q: %s", leaked, body)
		}
	}
	if again := export(); again != body {
		t.Errorf("repeat export differs:\n%s\n%s", body, again)
	}
}
