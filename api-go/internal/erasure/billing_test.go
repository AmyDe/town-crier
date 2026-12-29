package erasure

import (
	"context"
	"errors"
	"slices"
	"testing"
)

func TestBillingErasers_RunsEachAndStopsAtAFailure(t *testing.T) {
	t.Parallel()
	var log []string
	ok := recordingBilling{log: &log}
	if err := BillingErasers(ok, ok).EraseBilling(context.Background(), "u1"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(log, []string{"billing:u1", "billing:u1"}) {
		t.Errorf("log = %v", log)
	}

	log = nil
	down := errors.New("store down")
	err := BillingErasers(recordingBilling{log: &log, err: down}, ok).EraseBilling(context.Background(), "u1")
	if !errors.Is(err, down) || len(log) != 1 {
		t.Errorf("err = %v, log = %v", err, log)
	}
}
