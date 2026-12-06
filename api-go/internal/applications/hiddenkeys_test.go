package applications

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
)

type fakeKeyLoader struct {
	keys  hiddenKeys
	err   error
	calls int
}

func (f *fakeKeyLoader) load(context.Context) (hiddenKeys, error) {
	f.calls++
	return f.keys, f.err
}

func TestHiddenKeyCache_ServesFromCacheUntilTTL(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	loader := &fakeKeyLoader{keys: hiddenKeys{codes: []string{"1"}, names: []string{"A"}}}
	var c hiddenKeyCache

	for _, tc := range []struct {
		name      string
		at        time.Duration
		wantCalls int
	}{
		{"first read loads", 0, 1},
		{"within the ttl is cached", hiddenKeysTTL - time.Second, 1},
		{"after the ttl reloads", hiddenKeysTTL + time.Second, 2},
	} {
		got, err := c.get(context.Background(), start.Add(tc.at), loader.load)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if loader.calls != tc.wantCalls {
			t.Errorf("%s: loads = %d, want %d", tc.name, loader.calls, tc.wantCalls)
		}
		if !reflect.DeepEqual(got, loader.keys) {
			t.Errorf("%s: keys = %v, want %v", tc.name, got, loader.keys)
		}
	}
}

func TestHiddenKeyCache_ErrorIsNotServedStale(t *testing.T) {
	t.Parallel()
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	loader := &fakeKeyLoader{keys: hiddenKeys{codes: []string{"1"}, names: []string{"A"}}}
	var c hiddenKeyCache
	if _, err := c.get(context.Background(), start, loader.load); err != nil {
		t.Fatalf("first load: %v", err)
	}

	boom := errors.New("db down")
	loader.err = boom
	if _, err := c.get(context.Background(), start.Add(2*hiddenKeysTTL), loader.load); !errors.Is(err, boom) {
		t.Fatalf("expired read err = %v, want %v", err, boom)
	}
	if _, err := c.get(context.Background(), start.Add(2*hiddenKeysTTL+time.Second), loader.load); !errors.Is(err, boom) {
		t.Fatalf("read after a failed load err = %v, want %v", err, boom)
	}

	loader.err = nil
	if _, err := c.get(context.Background(), start.Add(3*hiddenKeysTTL), loader.load); err != nil {
		t.Fatalf("recovered read: %v", err)
	}
}

func TestHiddenKeysQuery_UnionsRuleKindsInsteadOfOring(t *testing.T) {
	t.Parallel()
	if got := strings.Count(hiddenKeysQuery, "UNION ALL"); got != 1 {
		t.Errorf("UNION ALL count = %d, want 1", got)
	}
	if strings.Contains(hiddenKeysQuery, ") OR (h.postcode_key IS NOT NULL") {
		t.Error("query ORs the rule kinds")
	}
}

func TestHideKeysFilter(t *testing.T) {
	t.Parallel()
	want := "(authority_code, planit_name) NOT IN (SELECT * FROM unnest($5::text[], $6::text[]))"
	if got := hideKeysFilter("$5", "$6"); got != want {
		t.Errorf("filter = %q, want %q", got, want)
	}
}
