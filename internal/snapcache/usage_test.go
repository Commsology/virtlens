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

// fakeUsage is a metrics reader that can also read usage over days.
type fakeUsage struct {
	fakeMetrics
	mu2    sync.Mutex
	tokens []string
	gate   chan struct{}
	result *metrics.Sample
	calls  atomic.Int64
}

func (f *fakeUsage) Usage(ctx context.Context, cfg *rest.Config, _ *snapshot.Snapshot) *metrics.Sample {
	f.calls.Add(1)
	f.mu2.Lock()
	f.tokens = append(f.tokens, cfg.BearerToken)
	gate, res := f.gate, f.result
	f.mu2.Unlock()
	if gate != nil {
		select {
		case <-gate:
		case <-ctx.Done():
			return metrics.NewUnreachable("cancelled")
		}
	}
	cp := *res
	return &cp
}

func (f *fakeUsage) usedTokens() []string {
	f.mu2.Lock()
	defer f.mu2.Unlock()
	return append([]string(nil), f.tokens...)
}

func usageEnv(t *testing.T, fu *fakeUsage, tune ...func(*snapcache.Options)) *env {
	fu.script = []*metrics.Sample{ok()}
	return metricsEnv(t, &fu.fakeMetrics, append([]func(*snapcache.Options){func(o *snapcache.Options) { o.Metrics = fu }}, tune...)...)
}

func connectedUsage() *metrics.Sample {
	return &metrics.Sample{State: metrics.Connected, WindowDays: 7}
}

func TestAnOrdinarySnapshotNeverStartsAUsageRead(t *testing.T) {
	fu := &fakeUsage{result: connectedUsage()}
	e := usageEnv(t, fu)
	a := e.signIn("https://api.a:6443", "tok-1", false)
	snap, err := e.cache.Snapshot(context.Background(), a)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	if fu.calls.Load() != 0 || snap.Usage != nil {
		t.Fatalf("%d usage reads, usage %+v", fu.calls.Load(), snap.Usage)
	}
}

func TestAReportRequestNeverWaitsForUsageAndTheReadRunsInTheBackgroundWithTheUsersToken(t *testing.T) {
	fu := &fakeUsage{result: connectedUsage(), gate: make(chan struct{})}
	e := usageEnv(t, fu)
	a := e.signIn("https://api.a:6443", "tok-1", false)
	start := time.Now()
	snap, err := e.cache.SnapshotWithUsage(context.Background(), a)
	if err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > time.Second {
		t.Fatal("the request waited for the usage read")
	}
	if snap.Usage == nil || !snap.Usage.Loading {
		t.Fatalf("with the read running the snapshot should say usage is loading: %+v", snap.Usage)
	}
	close(fu.gate)
	eventually(t, "the usage sample", func() bool {
		s, _ := e.cache.SnapshotWithUsage(context.Background(), a)
		return s.Usage != nil && !s.Usage.Loading && s.Usage.State == metrics.Connected
	})
	if got := fu.usedTokens(); len(got) != 1 || got[0] != "tok-1" {
		t.Errorf("usage was read with %v", got)
	}
}

func TestUsageIsReadOnceWhileFreshAndAgainAfterItsTimeToLive(t *testing.T) {
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	clock := func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	fu := &fakeUsage{result: connectedUsage()}
	e := usageEnv(t, fu, func(o *snapcache.Options) { o.UsageTTL = time.Hour; o.Now = clock })
	a := e.signIn("https://api.a:6443", "tok-1", false)
	_, _ = e.cache.SnapshotWithUsage(context.Background(), a)
	eventually(t, "the first read", func() bool { return fu.calls.Load() == 1 })
	for range 5 {
		_, _ = e.cache.SnapshotWithUsage(context.Background(), a)
	}
	time.Sleep(50 * time.Millisecond)
	if fu.calls.Load() != 1 {
		t.Fatalf("%d reads while the sample was fresh", fu.calls.Load())
	}
	mu.Lock()
	now = now.Add(61 * time.Minute)
	mu.Unlock()
	snap, _ := e.cache.SnapshotWithUsage(context.Background(), a)
	if snap.Usage == nil || snap.Usage.Loading {
		t.Error("an old sample is shown while a newer one is read, not replaced by 'loading'")
	}
	eventually(t, "the second read", func() bool { return fu.calls.Load() == 2 })
}

func TestAUsageReadThatHangsEndsAtItsOwnDeadlineAsUnreachable(t *testing.T) {
	fu := &fakeUsage{result: connectedUsage(), gate: make(chan struct{})}
	e := usageEnv(t, fu, func(o *snapcache.Options) { o.UsageReadTimeout = 100 * time.Millisecond })
	a := e.signIn("https://api.a:6443", "tok-1", false)
	_, _ = e.cache.SnapshotWithUsage(context.Background(), a)
	eventually(t, "the deadline", func() bool {
		s, _ := e.cache.SnapshotWithUsage(context.Background(), a)
		return s.Usage != nil && s.Usage.State == metrics.Unreachable && s.Usage.Reason != ""
	})
}

func TestEachUsersUsageIsTheirOwnAndNeverSharedEvenOnAShareddSnapshot(t *testing.T) {
	fu := &fakeUsage{result: connectedUsage()}
	e := usageEnv(t, fu)
	a := e.signIn("https://api.a:6443", "tok-1", true)
	b := e.signIn("https://api.a:6443", "tok-2", true)
	_, _ = e.cache.SnapshotWithUsage(context.Background(), a)
	_, _ = e.cache.SnapshotWithUsage(context.Background(), b)
	eventually(t, "both reads", func() bool { return len(fu.usedTokens()) == 2 })
	got := map[string]bool{}
	for _, tok := range fu.usedTokens() {
		got[tok] = true
	}
	if !got["tok-1"] || !got["tok-2"] {
		t.Errorf("usage was read with %v", fu.usedTokens())
	}
}

func TestAReaderWithoutUsageGivesAnUnreachableSampleThatSaysSo(t *testing.T) {
	fm := &fakeMetrics{script: []*metrics.Sample{ok()}}
	e := metricsEnv(t, fm)
	a := e.signIn("https://api.a:6443", "tok-1", false)
	snap, err := e.cache.SnapshotWithUsage(context.Background(), a)
	if err != nil {
		t.Fatal(err)
	}
	if snap.Usage == nil || snap.Usage.State != metrics.Unreachable || snap.Usage.Reason == "" {
		t.Fatalf("%+v", snap.Usage)
	}
}
