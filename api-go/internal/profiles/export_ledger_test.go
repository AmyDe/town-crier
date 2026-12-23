package profiles

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"github.com/AmyDe/town-crier/api-go/internal/platform"
)

type fakeLedgerReader struct {
	grants    []ExportedSubscriptionGrant
	events    []ExportedSubscriptionEvent
	grantsErr error
	eventsErr error
}

func (f fakeLedgerReader) SubscriptionGrantsByUser(context.Context, string) ([]ExportedSubscriptionGrant, error) {
	return f.grants, f.grantsErr
}

func (f fakeLedgerReader) SubscriptionEventsByUser(context.Context, string) ([]ExportedSubscriptionEvent, error) {
	return f.events, f.eventsErr
}

func TestHandler_ExportData_SubscriptionLedger(t *testing.T) {
	t.Parallel()

	str := func(s string) *string { return &s }
	at := func(s string) *platform.DotNetTime { v := dnt(t, s); return &v }
	populated := fakeLedgerReader{
		grants: []ExportedSubscriptionGrant{
			{
				Source: "apple", ExternalID: "otid-2", Tier: "Pro", ProductID: str("pro_monthly"), BillingInterval: str("month"),
				Status: "revoked", PeriodEnd: at("2026-12-01T00:00:00Z"), GraceUntil: at("2026-12-17T00:00:00Z"),
				AutoRenew: true, InTrial: true, HadTrial: true, PurchasedAt: at("2026-11-01T00:00:00Z"),
				RevokeReason: str("refund"), LastEventAt: dnt(t, "2026-11-02T00:00:00Z"),
				CreatedAt: dnt(t, "2026-11-01T00:00:01Z"), UpdatedAt: dnt(t, "2026-11-02T00:00:01Z"),
			},
			{
				Source: "admin", ExternalID: "admin-1", Tier: "Personal", Status: "active",
				LastEventAt: dnt(t, "2026-10-01T00:00:00Z"),
				CreatedAt:   dnt(t, "2026-10-01T00:00:00Z"), UpdatedAt: dnt(t, "2026-10-01T00:00:00Z"),
			},
		},
		events: []ExportedSubscriptionEvent{
			{
				Source: "apple", ExternalEventID: str("n-1"), EventType: "DID_RENEW", GrantExternalID: str("otid-2"),
				Outcome: "applied", Detail: json.RawMessage(`{"new": {"tier": "Pro"}}`), OccurredAt: dnt(t, "2026-11-02T00:00:00Z"),
			},
			{Source: "admin", EventType: "grant", Outcome: "rejected", OccurredAt: dnt(t, "2026-10-01T00:00:00Z")},
		},
	}
	wantGrants := `[{"source":"apple","externalId":"otid-2","tier":"Pro","productId":"pro_monthly","billingInterval":"month",` +
		`"status":"revoked","periodEnd":"2026-12-01T00:00:00+00:00","graceUntil":"2026-12-17T00:00:00+00:00",` +
		`"autoRenew":true,"inTrial":true,"hadTrial":true,"purchasedAt":"2026-11-01T00:00:00+00:00","revokeReason":"refund",` +
		`"lastEventAt":"2026-11-02T00:00:00+00:00","createdAt":"2026-11-01T00:00:01+00:00","updatedAt":"2026-11-02T00:00:01+00:00"},` +
		`{"source":"admin","externalId":"admin-1","tier":"Personal","productId":null,"billingInterval":null,` +
		`"status":"active","periodEnd":null,"graceUntil":null,"autoRenew":false,"inTrial":false,"hadTrial":false,` +
		`"purchasedAt":null,"revokeReason":null,"lastEventAt":"2026-10-01T00:00:00+00:00",` +
		`"createdAt":"2026-10-01T00:00:00+00:00","updatedAt":"2026-10-01T00:00:00+00:00"}]`
	wantEvents := `[{"source":"apple","externalEventId":"n-1","eventType":"DID_RENEW","grantExternalId":"otid-2",` +
		`"outcome":"applied","detail":{"new":{"tier":"Pro"}},"occurredAt":"2026-11-02T00:00:00+00:00"},` +
		`{"source":"admin","externalEventId":null,"eventType":"grant","grantExternalId":null,` +
		`"outcome":"rejected","detail":null,"occurredAt":"2026-10-01T00:00:00+00:00"}]`

	tests := []struct {
		name                   string
		readers                ExportReaders
		wantGrants, wantEvents string
	}{
		{"rows keep the reader's order", ExportReaders{SubscriptionLedger: populated}, wantGrants, wantEvents},
		{"no rows", ExportReaders{SubscriptionLedger: fakeLedgerReader{}}, `[]`, `[]`},
		{"no reader wired", ExportReaders{}, `[]`, `[]`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			code, body := exportBody(t, tc.readers)

			if code != http.StatusOK {
				t.Fatalf("status = %d, want 200", code)
			}
			if got := string(body["subscriptionGrants"]); got != tc.wantGrants {
				t.Errorf("subscriptionGrants = %s\nwant %s", got, tc.wantGrants)
			}
			if got := string(body["subscriptionEvents"]); got != tc.wantEvents {
				t.Errorf("subscriptionEvents = %s\nwant %s", got, tc.wantEvents)
			}
		})
	}
}

func TestHandler_ExportData_SubscriptionLedgerReadFailureIs500(t *testing.T) {
	t.Parallel()

	down := errors.New("db down")
	for name, reader := range map[string]fakeLedgerReader{
		"grants": {grantsErr: down},
		"events": {eventsErr: down},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			code, _ := exportBody(t, ExportReaders{SubscriptionLedger: reader})

			if code != http.StatusInternalServerError {
				t.Fatalf("status = %d, want 500", code)
			}
		})
	}
}
