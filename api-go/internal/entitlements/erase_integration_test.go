//go:build integration

package entitlements

import (
	"context"
	"testing"
)

func TestEraser_DeletesBothTablesForThatUserOnly(t *testing.T) {
	f := newServiceFixture(t)
	f.seedPaidUser(t, "u1")
	f.seedPaidUser(t, "u2")
	ctx := context.Background()
	for userID, otid := range map[string]string{"u1": "otid-1", "u2": "otid-2"} {
		if _, err := f.svc.Apply(ctx, userID, appleChange(otid, "n-"+userID, intNow, nil)); err != nil {
			t.Fatal(err)
		}
	}

	eraser := NewEraser(f.pool)
	for range 2 {
		if err := eraser.DeleteAllByUserID(ctx, "u1"); err != nil {
			t.Fatal(err)
		}
	}

	grants, err := f.store.ListByUser(ctx, f.pool, "u1")
	if err != nil || len(grants) != 0 {
		t.Fatalf("u1 grants = %v, %v", grants, err)
	}
	if f.grant(t, SourceApple, "otid-2").UserID != "u2" {
		t.Fatal("u2's grant is gone")
	}
	if events := f.events(t); len(events) != 1 || events[0].UserID != "u2" {
		t.Fatalf("events = %+v", events)
	}
}
