package applications

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync/atomic"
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

// gatedLoader blocks each load until release is closed, so a test controls when a
// refresh finishes.
type gatedLoader struct {
	keys    hiddenKeys
	err     error
	release chan struct{}
	started chan struct{}
	calls   atomic.Int32
}

func newGatedLoader(keys hiddenKeys, err error) *gatedLoader {
	return &gatedLoader{keys: keys, err: err, release: make(chan struct{}), started: make(chan struct{}, 8)}
}

func (g *gatedLoader) load(context.Context) (hiddenKeys, error) {
	g.calls.Add(1)
	g.started <- struct{}{}
	<-g.release
	return g.keys, g.err
}

func waitFor(t *testing.T, ch <-chan struct{}) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting")
	}
}

// joinCounter returns a cache whose joins are signalled on the returned channel,
// so a test can wait for n callers to be queued on the in-flight load.
func joinCounter() (*hiddenKeyCache, func(t *testing.T, n int)) {
	joined := make(chan struct{}, 64)
	c := &hiddenKeyCache{onJoin: func() { joined <- struct{}{} }}
	return c, func(t *testing.T, n int) {
		t.Helper()
		for range n {
			waitFor(t, joined)
		}
	}
}

type getResult struct {
	keys hiddenKeys
	err  error
}

func goGet(c *hiddenKeyCache, ctx context.Context, now time.Time, load func(context.Context) (hiddenKeys, error)) <-chan getResult {
	out := make(chan getResult, 1)
	go func() {
		keys, err := c.get(ctx, now, load)
		out <- getResult{keys, err}
	}()
	return out
}

func TestHiddenKeyCache_ConcurrentCallersShareOneLoad(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	want := hiddenKeys{codes: []string{"1"}, names: []string{"A"}}
	g := newGatedLoader(want, nil)
	c, waitJoined := joinCounter()

	const callers = 8
	results := make([]<-chan getResult, callers)
	results[0] = goGet(c, context.Background(), now, g.load)
	waitFor(t, g.started)
	for i := 1; i < callers; i++ {
		results[i] = goGet(c, context.Background(), now, g.load)
	}
	waitJoined(t, callers-1)
	close(g.release)

	for i, r := range results {
		got := <-r
		if got.err != nil || !reflect.DeepEqual(got.keys, want) {
			t.Errorf("caller %d = %v, %v, want %v", i, got.keys, got.err, want)
		}
	}
	if n := g.calls.Load(); n != 1 {
		t.Errorf("loads = %d, want 1", n)
	}
}

func TestHiddenKeyCache_CancelledWaiterReturnsWhileLoadPopulatesCache(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	want := hiddenKeys{codes: []string{"1"}, names: []string{"A"}}
	g := newGatedLoader(want, nil)
	var c hiddenKeyCache

	ctx, cancel := context.WithCancel(context.Background())
	res := goGet(&c, ctx, now, g.load)
	waitFor(t, g.started)
	cancel()

	select {
	case got := <-res:
		if !errors.Is(got.err, context.Canceled) {
			t.Fatalf("err = %v, want context.Canceled", got.err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("cancelled waiter did not return while the load was running")
	}

	close(g.release)
	deadline := time.Now().Add(5 * time.Second)
	for {
		keys, err := c.get(context.Background(), now, func(context.Context) (hiddenKeys, error) {
			t.Error("a second load ran; the cache should have been populated")
			return hiddenKeys{}, nil
		})
		if err == nil {
			if !reflect.DeepEqual(keys, want) {
				t.Fatalf("keys = %v, want %v", keys, want)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("cache never populated: %v", err)
		}
		time.Sleep(time.Millisecond)
	}
	if n := g.calls.Load(); n != 1 {
		t.Errorf("loads = %d, want 1", n)
	}
}

func TestHiddenKeyCache_InitiatorCancellationDoesNotFailOtherWaiters(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	want := hiddenKeys{codes: []string{"1"}, names: []string{"A"}}
	loadCtxErr := make(chan error, 1)
	release := make(chan struct{})
	started := make(chan struct{}, 1)
	load := func(ctx context.Context) (hiddenKeys, error) {
		started <- struct{}{}
		<-release
		loadCtxErr <- ctx.Err()
		return want, nil
	}
	c, waitJoined := joinCounter()

	initiatorCtx, cancel := context.WithCancel(context.Background())
	first := goGet(c, initiatorCtx, now, load)
	waitFor(t, started)
	other := goGet(c, context.Background(), now, load)
	waitJoined(t, 1)
	cancel()
	if got := <-first; !errors.Is(got.err, context.Canceled) {
		t.Fatalf("initiator err = %v, want context.Canceled", got.err)
	}
	close(release)

	got := <-other
	if got.err != nil || !reflect.DeepEqual(got.keys, want) {
		t.Errorf("other waiter = %v, %v, want %v", got.keys, got.err, want)
	}
	if err := <-loadCtxErr; err != nil {
		t.Errorf("load context err = %v, want it detached from the initiator", err)
	}
}

func TestHiddenKeyCache_FailedLoadReachesAllWaitersAndIsNotCached(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	boom := errors.New("db down")
	g := newGatedLoader(hiddenKeys{}, boom)
	c, waitJoined := joinCounter()

	first := goGet(c, context.Background(), now, g.load)
	waitFor(t, g.started)
	second := goGet(c, context.Background(), now, g.load)
	third := goGet(c, context.Background(), now, g.load)
	waitJoined(t, 2)
	close(g.release)

	for i, r := range []<-chan getResult{first, second, third} {
		if got := <-r; !errors.Is(got.err, boom) {
			t.Errorf("waiter %d err = %v, want %v", i, got.err, boom)
		}
	}
	if n := g.calls.Load(); n != 1 {
		t.Errorf("loads = %d, want 1", n)
	}

	retry := &fakeKeyLoader{keys: hiddenKeys{codes: []string{"1"}, names: []string{"A"}}}
	if _, err := c.get(context.Background(), now, retry.load); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if retry.calls != 1 {
		t.Errorf("retry loads = %d, want a fresh load", retry.calls)
	}
}
