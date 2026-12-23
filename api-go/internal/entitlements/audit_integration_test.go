//go:build integration

package entitlements

import (
	"context"
	"errors"
	"testing"
)

func TestService_NoteSeenAndReads(t *testing.T) {
	f := newServiceFixture(t)
	f.seedFreeUser(t, "u1")
	ctx := context.Background()
	e := Event{Source: EventSourceStripe, EventType: "customer.subscription.updated", ExternalEventID: "evt_1", Outcome: OutcomeApplied}

	seen, err := f.svc.Seen(ctx, EventSourceStripe, "evt_1")
	if err != nil || seen {
		t.Fatalf("seen = %v, %v", seen, err)
	}
	if got, err := f.svc.Note(ctx, "u1", e); err != nil || got != OutcomeApplied {
		t.Fatalf("note = %q, %v", got, err)
	}
	if got, err := f.svc.Note(ctx, "u1", e); err != nil || got != OutcomeDuplicate {
		t.Fatalf("second note = %q, %v", got, err)
	}
	if seen, err = f.svc.Seen(ctx, EventSourceStripe, "evt_1"); err != nil || !seen {
		t.Fatalf("seen = %v, %v", seen, err)
	}
	events, err := f.svc.Events(ctx, "u1")
	if err != nil || len(events) != 1 || events[0].OccurredAt.IsZero() {
		t.Fatalf("events = %+v, %v", events, err)
	}
	if _, err := f.svc.Write(ctx, "u1", builds(proChange("o1", ""))); err != nil {
		t.Fatal(err)
	}
	grants, err := f.svc.Grants(ctx, "u1")
	if err != nil || len(grants) != 1 {
		t.Fatalf("grants = %+v, %v", grants, err)
	}
}

func TestService_NoteWritesNothingForAMissingUser(t *testing.T) {
	f := newServiceFixture(t)
	_, err := f.svc.Note(context.Background(), "gone", Event{Source: EventSourceCheckout, EventType: "x", Outcome: OutcomeApplied})
	if !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("err = %v", err)
	}
	if f.count(t, "subscription_events") != 0 {
		t.Error("an event was recorded")
	}
}
