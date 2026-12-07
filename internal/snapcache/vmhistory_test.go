package snapcache_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"k8s.io/client-go/rest"

	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/snapcache"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// fakeHistory is a metrics reader that can also read one VM's history.
type fakeHistory struct {
	fakeMetrics
	mu2     sync.Mutex
	calls   []histCall
	running atomic.Int64
	peak    atomic.Int64
	gate    chan struct{}
	result  func() *metrics.VMHistory
}

type histCall struct {
	token, ns, name string
	r               metrics.Range
	created         time.Time
}

func (f *fakeHistory) History(ctx context.Context, cfg *rest.Config, _ *snapshot.Snapshot, ns, name string, r metrics.Range, created time.Time) *metrics.VMHistory {
	f.mu2.Lock()
	f.calls = append(f.calls, histCall{cfg.BearerToken, ns, name, r, created})
	gate, result := f.gate, f.result
	f.mu2.Unlock()
	n := f.running.Add(1)
	defer f.running.Add(-1)
	for {
		p := f.peak.Load()
		if n <= p || f.peak.CompareAndSwap(p, n) {
			break
		}
	}
	if gate != nil {
		select {
		case <-gate:
		case <-ctx.Done():
			return &metrics.VMHistory{Range: r, State: metrics.Unreachable, Reason: "cancelled"}
		}
	}
	if result != nil {
		return result()
	}
	return &metrics.VMHistory{Range: r, State: metrics.Connected, Series: map[string][]metrics.Point{"cpu": {{T: 1, V: 2}}}}
}

func (f *fakeHistory) count() int {
	f.mu2.Lock()
	defer f.mu2.Unlock()
	return len(f.calls)
}

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) add(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

func histEnv(t *testing.T, fh *fakeHistory, c *clock, tune ...func(*snapcache.Options)) *env {
	fh.script = []*metrics.Sample{ok()}
	return newEnv(t, func(o *snapcache.Options) {
		o.Metrics = fh
		if c != nil {
			o.Now = c.now
		}
		for _, f := range tune {
			f(o)
		}
	})
}

var created = time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)

func TestTheFirstAskStartsABackgroundReadAndAnswersLoadingThenTheSeries(t *testing.T) {
	fh := &fakeHistory{}
	e := histEnv(t, fh, nil)
	a := e.signIn("https://api.a:6443", "tok-1", true)
	snap, _ := e.cache.Snapshot(context.Background(), a)
	h, loading, supported := e.cache.VMHistory(a, snap, "prod", "web", metrics.Range1h, created)
	if !supported || !loading || h != nil {
		t.Fatalf("first ask: %v %v %v", h, loading, supported)
	}
	eventually(t, "the history", func() bool {
		h, loading, _ = e.cache.VMHistory(a, snap, "prod", "web", metrics.Range1h, created)
		return !loading
	})
	if h == nil || h.State != metrics.Connected || len(h.Series["cpu"]) != 1 {
		t.Fatalf("%+v", h)
	}
	c := fh.calls[0]
	if fh.count() != 1 || c.token != "tok-1" || c.ns != "prod" || c.name != "web" || c.r != metrics.Range1h || !c.created.Equal(created) {
		t.Errorf("%+v", fh.calls)
	}
}

func TestAReadIsKeptFiveMinutesPerVMAndRangeThenReadAgain(t *testing.T) {
	fh := &fakeHistory{}
	clk := &clock{t: time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC)}
	e := histEnv(t, fh, clk)
	a := e.signIn("https://api.a:6443", "tok-1", true)
	snap, _ := e.cache.Snapshot(context.Background(), a)
	ask := func(name string, r metrics.Range) (*metrics.VMHistory, bool) {
		h, loading, _ := e.cache.VMHistory(a, snap, "prod", name, r, created)
		return h, loading
	}
	waitFor := func(name string, r metrics.Range) {
		eventually(t, "a read", func() bool { _, l := ask(name, r); return !l })
	}
	waitFor("web", metrics.Range1h)
	for range 5 {
		ask("web", metrics.Range1h)
	}
	if fh.count() != 1 {
		t.Fatalf("%d reads inside five minutes", fh.count())
	}
	waitFor("web", metrics.Range24h)
	waitFor("db", metrics.Range1h)
	if fh.count() != 3 {
		t.Fatalf("another range and another VM each need a read: %d", fh.count())
	}
	clk.add(5*time.Minute + time.Second)
	// Stale while revalidating: the old read is served while the new one runs, so
	// a page's charts and availability do not vanish every five minutes.
	h, loading := ask("web", metrics.Range1h)
	if h == nil || !loading {
		t.Errorf("after five minutes the old read was not served while a new one runs: %v %v", h, loading)
	}
	eventually(t, "the refreshed read", func() bool { return fh.count() == 4 })
	eventually(t, "the refreshed read to be kept", func() bool { h, l := ask("web", metrics.Range1h); return h != nil && !l })
	if fh.count() != 4 {
		t.Errorf("%d reads", fh.count())
	}
}

func TestOneUsersReadIsNeverServedToAnotherUser(t *testing.T) {
	fh := &fakeHistory{}
	e := histEnv(t, fh, nil)
	a := e.signIn("https://api.a:6443", "tok-1", true)
	b := e.signIn("https://api.a:6443", "tok-2", true)
	snap, _ := e.cache.Snapshot(context.Background(), a)
	eventually(t, "a's read", func() bool { _, l, _ := e.cache.VMHistory(a, snap, "prod", "web", metrics.Range1h, created); return !l })
	if _, loading, _ := e.cache.VMHistory(b, snap, "prod", "web", metrics.Range1h, created); !loading {
		t.Fatal("another user was handed the first user's read")
	}
	eventually(t, "b's read", func() bool { _, l, _ := e.cache.VMHistory(b, snap, "prod", "web", metrics.Range1h, created); return !l })
	if fh.count() != 2 || fh.calls[0].token == fh.calls[1].token {
		t.Errorf("%+v", fh.calls)
	}
}

func TestAskersWhileAReadRunsShareIt(t *testing.T) {
	fh := &fakeHistory{gate: make(chan struct{})}
	e := histEnv(t, fh, nil)
	a := e.signIn("https://api.a:6443", "tok-1", true)
	snap, _ := e.cache.Snapshot(context.Background(), a)
	start := time.Now()
	for range 20 {
		if _, loading, _ := e.cache.VMHistory(a, snap, "prod", "web", metrics.Range1h, created); !loading {
			t.Fatal("answered before the read finished")
		}
	}
	if time.Since(start) > time.Second {
		t.Fatal("a request waited for the read")
	}
	close(fh.gate)
	eventually(t, "the read", func() bool { _, l, _ := e.cache.VMHistory(a, snap, "prod", "web", metrics.Range1h, created); return !l })
	if fh.count() != 1 {
		t.Errorf("%d reads", fh.count())
	}
}

func TestAReadThatHangsEndsAtTheMetricsDeadlineAsUnreachableAndIsKeptBriefly(t *testing.T) {
	fh := &fakeHistory{gate: make(chan struct{})}
	clk := &clock{t: time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC)}
	e := histEnv(t, fh, clk, func(o *snapcache.Options) { o.MetricsTimeout = 100 * time.Millisecond })
	a := e.signIn("https://api.a:6443", "tok-1", true)
	snap, _ := e.cache.Snapshot(context.Background(), a)
	var h *metrics.VMHistory
	eventually(t, "the deadline", func() bool {
		var l bool
		h, l, _ = e.cache.VMHistory(a, snap, "prod", "web", metrics.Range1h, created)
		return !l
	})
	if h.State != metrics.Unreachable || h.Reason == "" {
		t.Fatalf("%+v", h)
	}
	n := fh.count()
	e.cache.VMHistory(a, snap, "prod", "web", metrics.Range1h, created)
	if fh.count() != n {
		t.Error("a failed read was tried again at once")
	}
	clk.add(31 * time.Second)
	if _, loading, _ := e.cache.VMHistory(a, snap, "prod", "web", metrics.Range1h, created); !loading {
		t.Error("a failed read was kept past half a minute")
	}
}

func TestReadsOfVMHistoryAreBoundedByTheMetricsLimit(t *testing.T) {
	fh := &fakeHistory{gate: make(chan struct{})}
	e := histEnv(t, fh, nil, func(o *snapcache.Options) { o.MaxRefreshes = 2 })
	a := e.signIn("https://api.a:6443", "tok-1", true)
	snap, _ := e.cache.Snapshot(context.Background(), a)
	for _, n := range []string{"a", "b", "c", "d", "e"} {
		e.cache.VMHistory(a, snap, "prod", n, metrics.Range1h, created)
	}
	time.Sleep(100 * time.Millisecond)
	if p := fh.peak.Load(); p > 2 {
		t.Errorf("%d reads ran at once", p)
	}
	close(fh.gate)
	eventually(t, "all five", func() bool { return fh.count() == 5 })
}

func TestAReaderThatCannotReadHistoryIsSaidNotToSupportIt(t *testing.T) {
	fm := &fakeMetrics{script: []*metrics.Sample{ok()}}
	e := metricsEnv(t, fm)
	a := e.signIn("https://api.a:6443", "tok-1", true)
	snap, _ := e.cache.Snapshot(context.Background(), a)
	if _, loading, supported := e.cache.VMHistory(a, snap, "prod", "web", metrics.Range1h, created); supported || loading {
		t.Errorf("%v %v", supported, loading)
	}
	e2 := newEnv(t, nil)
	b := e2.signIn("https://api.a:6443", "tok-1", true)
	snap2, _ := e2.cache.Snapshot(context.Background(), b)
	if _, _, supported := e2.cache.VMHistory(b, snap2, "prod", "web", metrics.Range1h, created); supported {
		t.Error("a cache with no metrics reader supports history")
	}
}

func TestAFailedReadIsNeverServedStaleOnlyReadAgain(t *testing.T) {
	fh := &fakeHistory{result: func() *metrics.VMHistory {
		return &metrics.VMHistory{State: metrics.Unreachable, Reason: "Prometheus did not answer in time."}
	}}
	clk := &clock{t: time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC)}
	e := histEnv(t, fh, clk)
	a := e.signIn("https://api.a:6443", "tok-1", true)
	snap, _ := e.cache.Snapshot(context.Background(), a)
	eventually(t, "the failed read", func() bool {
		h, l, _ := e.cache.VMHistory(a, snap, "prod", "web", metrics.Range1h, created)
		return !l && h != nil
	})
	clk.add(31 * time.Second)
	if h, loading, _ := e.cache.VMHistory(a, snap, "prod", "web", metrics.Range1h, created); h != nil || !loading {
		t.Errorf("a failed read was served after its time: %v %v", h, loading)
	}
}

func TestTheHeldReadsAreCappedAndTheLeastRecentlyUsedGoesFirst(t *testing.T) {
	fh := &fakeHistory{}
	e := histEnv(t, fh, nil, func(o *snapcache.Options) { o.HistoryMaxEntries = 3 })
	a := e.signIn("https://api.a:6443", "tok-1", true)
	snap, _ := e.cache.Snapshot(context.Background(), a)
	ready := func(name string) {
		eventually(t, name, func() bool { _, l, _ := e.cache.VMHistory(a, snap, "prod", name, metrics.Range1h, created); return !l })
	}
	for _, n := range []string{"a", "b", "c"} {
		ready(n)
	}
	ready("a") // a is used again: b is now the least recently used
	ready("d")
	if got := e.cache.Footprint().HistoryEntries; got != 3 {
		t.Fatalf("%d entries held, cap is 3", got)
	}
	before := fh.count()
	for _, n := range []string{"a", "c", "d"} {
		if _, loading, _ := e.cache.VMHistory(a, snap, "prod", n, metrics.Range1h, created); loading {
			t.Errorf("%s was evicted", n)
		}
	}
	if _, loading, _ := e.cache.VMHistory(a, snap, "prod", "b", metrics.Range1h, created); !loading {
		t.Error("b, the least recently used, was kept")
	}
	eventually(t, "the read for b", func() bool { return fh.count() == before+1 })
}

func TestExpiredReadsAreSweptByTheirOwnTimeNotTheFiveMinuteOne(t *testing.T) {
	fh := &fakeHistory{}
	n := 0
	fh.result = func() *metrics.VMHistory {
		n++
		if n == 1 {
			return &metrics.VMHistory{State: metrics.Unreachable, Reason: "down"}
		}
		return &metrics.VMHistory{State: metrics.Connected}
	}
	clk := &clock{t: time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC)}
	e := histEnv(t, fh, clk)
	a := e.signIn("https://api.a:6443", "tok-1", true)
	snap, _ := e.cache.Snapshot(context.Background(), a)
	eventually(t, "the failed read", func() bool { _, l, _ := e.cache.VMHistory(a, snap, "prod", "bad", metrics.Range1h, created); return !l })
	clk.add(31 * time.Second)
	eventually(t, "another", func() bool {
		_, l, _ := e.cache.VMHistory(a, snap, "prod", "good", metrics.Range1h, created)
		return !l
	})
	if got := e.cache.Footprint().HistoryEntries; got != 1 {
		t.Errorf("%d entries held; the failed read lives 30 seconds and should be gone", got)
	}
}

func TestARunningReadIsNeverEvictedByTheCap(t *testing.T) {
	gate := make(chan struct{})
	fh := &fakeHistory{gate: gate}
	e := histEnv(t, fh, nil, func(o *snapcache.Options) { o.HistoryMaxEntries = 1 })
	a := e.signIn("https://api.a:6443", "tok-1", true)
	snap, _ := e.cache.Snapshot(context.Background(), a)
	for _, n := range []string{"a", "b", "c"} {
		e.cache.VMHistory(a, snap, "prod", n, metrics.Range1h, created)
	}
	if got := e.cache.Footprint().HistoryEntries; got != 3 {
		t.Fatalf("%d entries held while 3 reads run, the cap of 1 must not evict a running read", got)
	}
	close(gate)
	for _, n := range []string{"a", "b", "c"} {
		eventually(t, n, func() bool { return fh.count() == 3 })
	}
	eventually(t, "the reads to finish", func() bool { return fh.running.Load() == 0 })
}
