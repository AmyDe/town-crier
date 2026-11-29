package profiles

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/platform"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// fakeExecQuerier is a hand-written test double for the querier interface that
// supports only Exec — the three Exec-based methods (Save, Delete,
// UpdateZoneCountWithCAS) are the ones whose error paths and CAS logic can be
// exercised without a real database. Query and QueryRow panic when called, so
// any unintended use is caught immediately rather than silently no-oping.
type fakeExecQuerier struct {
	tag pgconn.CommandTag
	err error
}

func (f *fakeExecQuerier) Exec(_ context.Context, _ string, _ ...any) (pgconn.CommandTag, error) {
	return f.tag, f.err
}

func (f *fakeExecQuerier) Query(_ context.Context, _ string, _ ...any) (pgx.Rows, error) {
	panic("fakeExecQuerier.Query not expected in this test")
}

func (f *fakeExecQuerier) QueryRow(_ context.Context, _ string, _ ...any) pgx.Row {
	panic("fakeExecQuerier.QueryRow not expected in this test")
}

// newFakePGStore builds a PostgresStore backed by fakeExecQuerier.
func newFakePGStore(tag pgconn.CommandTag, err error) *PostgresStore {
	return NewPostgresStore(&fakeExecQuerier{tag: tag, err: err})
}

// fakeScanRow is a hand-written rowScanner that copies a fixed slice of column
// values into the scan destinations, mirroring the real pgx scan. It supports
// only the destination types scanUserRow uses, so an unexpected column change
// surfaces as a panic rather than a silent zero value.
type fakeScanRow struct {
	cols []any
}

func (r *fakeScanRow) Scan(dest ...any) error {
	if len(dest) != len(r.cols) {
		return errors.New("scan: column count mismatch")
	}
	for i, d := range dest {
		switch p := d.(type) {
		case *string:
			*p = r.cols[i].(string)
		case **string:
			if r.cols[i] == nil {
				*p = nil
			} else {
				s := r.cols[i].(string)
				*p = &s
			}
		case *bool:
			*p = r.cols[i].(bool)
		case **bool:
			if r.cols[i] == nil {
				*p = nil
			} else {
				b := r.cols[i].(bool)
				*p = &b
			}
		case *int:
			*p = r.cols[i].(int)
		case **int:
			if r.cols[i] == nil {
				*p = nil
			} else {
				n := r.cols[i].(int)
				*p = &n
			}
		case *int64:
			*p = r.cols[i].(int64)
		case *time.Time:
			*p = r.cols[i].(time.Time)
		case **time.Time:
			if r.cols[i] == nil {
				*p = nil
			} else {
				tt := r.cols[i].(time.Time)
				*p = &tt
			}
		default:
			return errors.New("scan: unsupported destination type")
		}
	}
	return nil
}

// TestScanUserRow_CreatedAt verifies created_at is scanned into
// UserProfile.CreatedAt in the same column order as userSelectCols. The column
// values below must stay in lockstep with the userSelectCols projection.
func TestScanUserRow_CreatedAt(t *testing.T) {
	t.Parallel()
	lastActive := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	row := &fakeScanRow{cols: []any{
		// user_id, email, push_enabled, digest_day,
		"auth0|u1", "u@example.com", true, 1,
		// email_digest_enabled, saved_decision_push, saved_decision_email,
		true, true, true,
		// zone_preferences::text,
		"{}",
		// tier, subscription_expiry, original_transaction_id, grace_period_expiry,
		"Free", nil, nil, nil,
		// lifetime_tier, lifetime_original_transaction_id, lifetime_purchased_at, subscription_product_id,
		// subscription_in_trial, subscription_auto_renew,
		"Free", nil, nil, nil, false,
		// subscription_auto_renew,
		nil,
		// last_active_at, last_active_at_epoch, created_at, watch_zone_count, version
		lastActive, lastActive.UnixMilli(), created, nil, 0,
	}}

	p, _, err := scanUserRow(row)
	if err != nil {
		t.Fatalf("scanUserRow: %v", err)
	}
	if !p.CreatedAt.Equal(created) {
		t.Errorf("CreatedAt: got %v, want %v", p.CreatedAt, created)
	}
	if !p.LastActiveAt.Equal(lastActive) {
		t.Errorf("LastActiveAt: got %v, want %v", p.LastActiveAt, lastActive)
	}
}

func TestScanUserRow_LifetimeColumns(t *testing.T) {
	t.Parallel()
	lastActive := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
	purchased := time.Date(2026, 5, 1, 8, 0, 0, 0, time.UTC)
	row := &fakeScanRow{cols: []any{
		"auth0|u1", "u@example.com", true, 1,
		true, true, true,
		"{}",
		"Pro", nil, nil, nil,
		"Pro", "life-1", purchased, "uk.towncrierapp.pro.annual", true,
		false,
		lastActive, lastActive.UnixMilli(), lastActive, nil, 0,
	}}

	p, _, err := scanUserRow(row)
	if err != nil {
		t.Fatalf("scanUserRow: %v", err)
	}
	if p.LifetimeTier != TierPro {
		t.Errorf("LifetimeTier = %v, want Pro", p.LifetimeTier)
	}
	if p.LifetimeOriginalTransactionID == nil || *p.LifetimeOriginalTransactionID != "life-1" {
		t.Errorf("LifetimeOriginalTransactionID = %v, want life-1", p.LifetimeOriginalTransactionID)
	}
	if p.LifetimePurchasedAt == nil || !p.LifetimePurchasedAt.Equal(purchased) {
		t.Errorf("LifetimePurchasedAt = %v, want %v", p.LifetimePurchasedAt, purchased)
	}
	if p.SubscriptionProductID == nil || *p.SubscriptionProductID != "uk.towncrierapp.pro.annual" {
		t.Errorf("SubscriptionProductID = %v, want uk.towncrierapp.pro.annual", p.SubscriptionProductID)
	}
	if !p.SubscriptionInTrial {
		t.Error("SubscriptionInTrial = false, want true")
	}
}

func TestScanUserRow_AutoRenew(t *testing.T) {
	t.Parallel()
	lastActive := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
	row := &fakeScanRow{cols: []any{
		"auth0|u1", "u@example.com", true, 1,
		true, true, true,
		"{}",
		"Pro", nil, nil, nil,
		"Free", nil, nil, nil, false,
		false,
		lastActive, lastActive.UnixMilli(), lastActive, nil, 0,
	}}

	p, _, err := scanUserRow(row)
	if err != nil {
		t.Fatalf("scanUserRow: %v", err)
	}
	if p.SubscriptionAutoRenew == nil || *p.SubscriptionAutoRenew {
		t.Errorf("SubscriptionAutoRenew = %v, want false", p.SubscriptionAutoRenew)
	}
}

func TestScanUserRow_RejectsUnknownLifetimeTier(t *testing.T) {
	t.Parallel()
	lastActive := time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC)
	row := &fakeScanRow{cols: []any{
		"auth0|u1", nil, true, 1,
		true, true, true,
		"{}",
		"Free", nil, nil, nil,
		"Platinum", nil, nil, nil, false,
		nil,
		lastActive, lastActive.UnixMilli(), lastActive, nil, 0,
	}}

	if _, _, err := scanUserRow(row); !errors.Is(err, ErrUnknownTier) {
		t.Fatalf("scanUserRow err = %v, want ErrUnknownTier", err)
	}
}

// testProfile builds a minimal valid UserProfile for use in store tests.
// The userID parameter is intentionally parameterised for readability even
// though unit tests call it with the same argument — it is also used by the
// integration test suite in the same package.
//
//nolint:unparam
func testProfile(userID string) *UserProfile {
	p, _ := NewProfile(userID, "test@example.com", time.Date(2026, 6, 26, 12, 0, 0, 0, time.UTC))
	return p
}

// TestPostgresStore_Save_WrapsDatabaseError verifies that a database error from
// Exec is wrapped and returned — never swallowed.
func TestPostgresStore_Save_WrapsDatabaseError(t *testing.T) {
	t.Parallel()
	sentinel := errors.New("db exploded")
	store := newFakePGStore(pgconn.CommandTag{}, sentinel)

	err := store.Save(context.Background(), testProfile("auth0|u1"))
	if !errors.Is(err, sentinel) {
		t.Fatalf("Save: got %v, want wrapped %v", err, sentinel)
	}
}

// TestPostgresStore_Delete_MissReturnsErrNotFound verifies that zero rows
// affected on the DELETE statement surfaces as ErrNotFound (not a wrapped
// database error).
func TestPostgresStore_Delete_MissReturnsErrNotFound(t *testing.T) {
	t.Parallel()
	// CommandTag "DELETE 0" → RowsAffected() == 0
	store := newFakePGStore(pgconn.NewCommandTag("DELETE 0"), nil)

	err := store.Delete(context.Background(), "auth0|missing")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("Delete miss: got %v, want ErrNotFound", err)
	}
}

// TestPostgresStore_Delete_SuccessReturnsNil verifies that exactly one affected
// row from the DELETE yields nil.
func TestPostgresStore_Delete_SuccessReturnsNil(t *testing.T) {
	t.Parallel()
	store := newFakePGStore(pgconn.NewCommandTag("DELETE 1"), nil)

	if err := store.Delete(context.Background(), "auth0|u1"); err != nil {
		t.Fatalf("Delete success: got %v, want nil", err)
	}
}

// TestPostgresStore_Delete_WrapsDatabaseError verifies that a database error is
// returned even when the rows-affected count is irrelevant.
func TestPostgresStore_Delete_WrapsDatabaseError(t *testing.T) {
	t.Parallel()
	sentinel := errors.New("connection refused")
	store := newFakePGStore(pgconn.CommandTag{}, sentinel)

	err := store.Delete(context.Background(), "auth0|u1")
	if !errors.Is(err, sentinel) {
		t.Fatalf("Delete error: got %v, want wrapped %v", err, sentinel)
	}
}

// TestPostgresStore_UpdateZoneCountWithCAS_InvalidEtag verifies that a
// non-numeric etag is rejected with a
// descriptive error before any SQL is issued.
func TestPostgresStore_UpdateZoneCountWithCAS_InvalidEtag(t *testing.T) {
	t.Parallel()
	// Any tag/err — should not be reached since etag parsing fails first.
	store := newFakePGStore(pgconn.NewCommandTag("UPDATE 1"), nil)

	err := store.UpdateZoneCountWithCAS(context.Background(), "auth0|u1", testProfile("auth0|u1"), "not-a-number")
	if err == nil {
		t.Fatal("expected error for invalid etag, got nil")
	}
}

// TestPostgresStore_UpdateZoneCountWithCAS_ConflictReturnsCASError verifies
// that zero rows affected from the conditional UPDATE returns the exact
// platform.ErrCASPreconditionFailed sentinel (wrapped), matching the contract
// the watchzones quota CAS handler branches on.
func TestPostgresStore_UpdateZoneCountWithCAS_ConflictReturnsCASError(t *testing.T) {
	t.Parallel()
	// CommandTag "UPDATE 0" → RowsAffected() == 0 → precondition failed
	store := newFakePGStore(pgconn.NewCommandTag("UPDATE 0"), nil)

	err := store.UpdateZoneCountWithCAS(context.Background(), "auth0|u1", testProfile("auth0|u1"), "3")
	if err == nil {
		t.Fatal("expected CAS error, got nil")
	}
	// Must be detectable via errors.Is so the handler can branch.
	if !errors.Is(err, platform.ErrCASPreconditionFailed) {
		t.Fatalf("UpdateZoneCountWithCAS conflict: got %v, want to wrap platform.ErrCASPreconditionFailed", err)
	}
}

// TestPostgresStore_UpdateZoneCountWithCAS_SuccessReturnsNil verifies that one
// row affected from the conditional UPDATE yields nil.
func TestPostgresStore_UpdateZoneCountWithCAS_SuccessReturnsNil(t *testing.T) {
	t.Parallel()
	store := newFakePGStore(pgconn.NewCommandTag("UPDATE 1"), nil)

	if err := store.UpdateZoneCountWithCAS(context.Background(), "auth0|u1", testProfile("auth0|u1"), "2"); err != nil {
		t.Fatalf("UpdateZoneCountWithCAS success: got %v, want nil", err)
	}
}

// TestPostgresStore_UpdateZoneCountWithCAS_WrapsDatabaseError verifies that a
// database error from Exec is wrapped and returned.
func TestPostgresStore_UpdateZoneCountWithCAS_WrapsDatabaseError(t *testing.T) {
	t.Parallel()
	sentinel := errors.New("db timeout")
	store := newFakePGStore(pgconn.CommandTag{}, sentinel)

	err := store.UpdateZoneCountWithCAS(context.Background(), "auth0|u1", testProfile("auth0|u1"), "0")
	if !errors.Is(err, sentinel) {
		t.Fatalf("UpdateZoneCountWithCAS db error: got %v, want wrapped %v", err, sentinel)
	}
}

func TestPostgresStore_Save_ExistingProfileWithNoRowMatchedIsCASFailure(t *testing.T) {
	t.Parallel()
	store := newFakePGStore(pgconn.NewCommandTag("UPDATE 0"), nil)
	p := testProfile("auth0|u1")
	p.IsNew = false
	p.Version = 4

	err := store.Save(context.Background(), p)
	if !errors.Is(err, platform.ErrCASPreconditionFailed) {
		t.Fatalf("Save: got %v, want ErrCASPreconditionFailed", err)
	}
}

func TestPostgresStore_Save_NewProfileCollidingWithExistingRowIsCASFailure(t *testing.T) {
	t.Parallel()
	dup := &pgconn.PgError{Code: "23505"}
	store := newFakePGStore(pgconn.CommandTag{}, dup)

	err := store.Save(context.Background(), testProfile("auth0|u1"))
	if !errors.Is(err, platform.ErrCASPreconditionFailed) {
		t.Fatalf("Save: got %v, want ErrCASPreconditionFailed", err)
	}
}

func TestPostgresStore_Save_AdvancesLoadedVersion(t *testing.T) {
	t.Parallel()
	store := newFakePGStore(pgconn.NewCommandTag("UPDATE 1"), nil)
	p := testProfile("auth0|u1")
	p.IsNew = false
	p.Version = 4

	if err := store.Save(context.Background(), p); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if p.Version != 5 || p.IsNew {
		t.Errorf("after save: Version=%d IsNew=%v, want 5/false", p.Version, p.IsNew)
	}
}

func TestPostgresStore_RecordActivity_WrapsDatabaseError(t *testing.T) {
	t.Parallel()
	sentinel := errors.New("db exploded")
	store := newFakePGStore(pgconn.CommandTag{}, sentinel)

	err := store.RecordActivity(context.Background(), "auth0|u1", time.Now())
	if !errors.Is(err, sentinel) {
		t.Fatalf("RecordActivity: got %v, want wrapped %v", err, sentinel)
	}
}
