package subscriptions

import (
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
)

func TestDecode_SignedDate(t *testing.T) {
	t.Parallel()
	want := time.UnixMilli(1_760_000_000_123).UTC()
	const txn = `{"transactionId":"t","originalTransactionId":"o","productId":"p","bundleId":"b","environment":"e"`
	const note = `{"notificationType":"DID_RENEW","notificationUUID":"u","data":{"signedTransactionInfo":"x"}`

	for name, tc := range map[string]struct {
		suffix string
		want   time.Time
	}{
		"present": {`,"signedDate":1760000000123}`, want},
		"missing": {`}`, time.Time{}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			gotTxn, err := DecodeTransaction(txn + tc.suffix)
			if err != nil {
				t.Fatal(err)
			}
			gotNote, err := DecodeNotification(note + tc.suffix)
			if err != nil {
				t.Fatal(err)
			}
			if !gotTxn.SignedDate.Equal(tc.want) || !gotNote.SignedDate.Equal(tc.want) {
				t.Errorf("signed dates = %v, %v; want %v", gotTxn.SignedDate, gotNote.SignedDate, tc.want)
			}
		})
	}
}

func TestIntervalForProduct(t *testing.T) {
	t.Parallel()
	for product, want := range map[string]entitlements.Interval{
		ProductPersonalMonthly: entitlements.IntervalMonth,
		ProductProMonthly:      entitlements.IntervalMonth,
		ProductProAnnual:       entitlements.IntervalYear,
		ProductProLifetime:     entitlements.IntervalLifetime,
		"unknown":              "",
	} {
		if got := IntervalForProduct(product); got != want {
			t.Errorf("IntervalForProduct(%q) = %q, want %q", product, got, want)
		}
	}
}
