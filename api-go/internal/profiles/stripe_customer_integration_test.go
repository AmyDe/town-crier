//go:build integration

package profiles

import (
	"context"
	"errors"
	"testing"

	"github.com/AmyDe/town-crier/api-go/internal/platform/postgres/pgtest"
)

func TestPostgresStore_StripeCustomerID(t *testing.T) {
	pool := pgtest.New(t)
	pgtest.Truncate(t, pool, "users")
	store := NewPostgresStore(pool)
	ctx := context.Background()
	p := pgProfile(t, "auth0|stripe", "stripe@example.com")
	if err := store.Save(ctx, p); err != nil {
		t.Fatal(err)
	}

	got, err := store.SetStripeCustomerID(ctx, p.UserID, nil, "cus_first")
	if err != nil || got != "cus_first" {
		t.Fatalf("first = %q, %v", got, err)
	}
	if got, err = store.SetStripeCustomerID(ctx, p.UserID, nil, "cus_second"); err != nil || got != "cus_first" {
		t.Fatalf("the first writer must win: %q, %v", got, err)
	}
	if err := store.Save(ctx, p); err != nil {
		t.Fatal(err)
	}
	owner, err := store.UserIDByStripeCustomerID(ctx, "cus_first")
	if err != nil || owner != p.UserID {
		t.Fatalf("owner = %q, %v", owner, err)
	}
	stale := "cus_first"
	if got, err = store.SetStripeCustomerID(ctx, p.UserID, &stale, "cus_new"); err != nil || got != "cus_new" {
		t.Fatalf("replace = %q, %v", got, err)
	}
	if _, err := store.UserIDByStripeCustomerID(ctx, "cus_first"); !errors.Is(err, ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
	if _, err := store.SetStripeCustomerID(ctx, "auth0|none", nil, "cus_x"); !errors.Is(err, ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}
