package snapcache_test

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"k8s.io/client-go/rest"

	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/snapcache"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// fakeMetrics stands in for the Prometheus reader. It answers from a script,
// records whose token every read used, can be held at a gate, and says who may
// read cluster-wide metrics.
type fakeMetrics struct {
	mu       sync.Mutex
	script   []*metrics.Sample
	tokens   []string
	snaps    []*snapshot.Snapshot
	denied   map[string]bool
	gate     chan struct{} // when set, Sample waits for it to close or for its context to end
	canCalls atomic.Int64
}

func (f *fakeMetrics) Sample(ctx context.Context, cfg *rest.Config, snap *snapshot.Snapshot) *metrics.Sample {
	f.mu.Lock()
	f.tokens = append(f.tokens, cfg.BearerToken)
	f.snaps = append(f.snaps, snap)
	gate := f.gate
	denied := f.denied[cfg.BearerToken]
	s := f.script[0]
	if len(f.script) > 1 {
		f.script = f.script[1:]
	}
	f.mu.Unlock()
	if gate != nil {
		select {
		case <-gate:
		case <-ctx.Done():
			return metrics.NewUnreachable("cancelled")
		}
	}
	cp := *s
	cp.ClusterWide = !denied // a read for a user without the right is their own, never cluster-wide
	return &cp
}

func (f *fakeMetrics) CanReadCluster(_ context.Context, cfg *rest.Config) bool {
	f.canCalls.Add(1)
	f.mu.Lock()
	defer f.mu.Unlock()
	return !f.denied[cfg.BearerToken]
}

func (f *fakeMetrics) reads() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.tokens)
}

func (f *fakeMetrics) readsBy(token string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, t := range f.tokens {
		if t == token {
			n++
		}
	}
	return n
}

func (f *fakeMetrics) hold() chan struct{} {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gate = make(chan struct{})
	return f.gate
}

func (f *fakeMetrics) release(g chan struct{}) {
	f.mu.Lock()
	f.gate = nil
	f.mu.Unlock()
	close(g)
}

func noData() *metrics.Sample { return metrics.NewNoData("no VMI info") }
func ok() *metrics.Sample     { return metrics.NewConnected() }

// settled waits until n metric reads have been published.
func settled(t *testing.T, e *env, n int64) {
	t.Helper()
	eventually(t, fmt.Sprintf("metric reads to be published (want %d, have %d)", n, e.cache.Footprint().MetricsReads), func() bool { return e.cache.Footprint().MetricsReads >= n })
}

func metricsEnv(t *testing.T, fm *fakeMetrics, tune ...func(*snapcache.Options)) *env {
	return newEnv(t, func(o *snapcache.Options) {
		o.Metrics = fm
		for _, f := range tune {
			f(o)
		}
	})
}

func TestTheSnapshotIsPublishedBeforeItsMetricsAndShowsLoadingUntilTheyArrive(t *testing.T) {
	fm := &fakeMetrics{script: []*metrics.Sample{ok()}}
	g := fm.hold()
	e := metricsEnv(t, fm)
	a := e.signIn("https://api.a:6443", "tok-1", false)
	snap, err := e.cache.Snapshot(context.Background(), a)
	if err != nil {
		t.Fatal(err)
	}
	if snap.Metrics == nil || !snap.Metrics.Loading || snap.Metrics.Problem() == "" {
		t.Fatalf("with the metrics read still running the snapshot should say they are loading: %+v", snap.Metrics)
	}
	fm.release(g)
	settled(t, e, 1)
	snap, _ = e.cache.Snapshot(context.Background(), a)
	if snap.Metrics.Loading || snap.Metrics.State != metrics.Connected {
		t.Fatalf("%+v", snap.Metrics)
	}
	if fm.readsBy("tok-1") != 1 || fm.snaps[0].TakenAt != snap.TakenAt {
		t.Fatal("the sample was read with another token or for another snapshot")
	}
}

func TestRequestsNeverReadMetricsAndConcurrentOnesShareOneReadPerMemberPerSnapshot(t *testing.T) {
	fm := &fakeMetrics{script: []*metrics.Sample{ok()}, denied: map[string]bool{"tok-2": true}}
	g := fm.hold()
	e := metricsEnv(t, fm)
	holder := e.signIn("https://api.a:6443", "tok-1", true)
	other := e.signIn("https://api.a:6443", "tok-2", true)
	if _, err := e.cache.Snapshot(context.Background(), holder); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 30 {
		wg.Add(2)
		go func() { defer wg.Done(); _, _ = e.cache.Snapshot(context.Background(), other) }()
		go func() { defer wg.Done(); _, _ = e.cache.Snapshot(context.Background(), holder) }()
	}
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("requests waited for a metrics read that was still running")
	}
	fm.release(g)
	eventually(t, "the member's own read", func() bool { return fm.readsBy("tok-2") >= 1 })
	time.Sleep(100 * time.Millisecond)
	if n := fm.readsBy("tok-2"); n != 1 {
		t.Errorf("the member without the right had %d reads for one snapshot, want 1", n)
	}
	if n := fm.readsBy("tok-1"); n != 1 {
		t.Errorf("the right-holder had %d reads for one snapshot, want 1", n)
	}
}

func TestAMetricsReadThatHangsEndsAtItsOwnDeadlineAndNeverDelaysTheSnapshot(t *testing.T) {
	fm := &fakeMetrics{script: []*metrics.Sample{ok()}}
	fm.hold() // never released
	e := metricsEnv(t, fm, func(o *snapcache.Options) { o.MetricsTimeout = 100 * time.Millisecond })
	a := e.signIn("https://api.a:6443", "tok-1", false)
	start := time.Now()
	if _, err := e.cache.Snapshot(context.Background(), a); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > time.Second {
		t.Fatal("the snapshot waited for Prometheus")
	}
	settled(t, e, 1)
	st := e.cache.Status(a).Metrics
	if st == nil || st.State != metrics.Unreachable || st.Reason == "" {
		t.Fatalf("a read that hung should end as unreachable with a reason: %+v", st)
	}
}

func TestAFullReadUsersMetricsReadThatRunsOutEndsAsUnreachableAndNeverStaysLoading(t *testing.T) {
	fm := &fakeMetrics{script: []*metrics.Sample{ok()}}
	fm.hold() // never released
	e := metricsEnv(t, fm, func(o *snapcache.Options) { o.MetricsTimeout = 100 * time.Millisecond })
	a := e.signIn("https://api.a:6443", "tok-1", true)
	if _, err := e.cache.Snapshot(context.Background(), a); err != nil {
		t.Fatal(err)
	}
	settled(t, e, 1)
	snap, _ := e.cache.Snapshot(context.Background(), a)
	if snap.Metrics == nil || snap.Metrics.Loading || snap.Metrics.State != metrics.Unreachable || snap.Metrics.Reason == "" {
		t.Fatalf("the read ended at its deadline, so the table should say it could not be read, not that it is loading: %+v", snap.Metrics)
	}
}

func TestASlowCollectionDoesNotUseUpTheMetricsDeadline(t *testing.T) {
	fm := &fakeMetrics{script: []*metrics.Sample{ok()}}
	e := metricsEnv(t, fm, func(o *snapcache.Options) { o.Timeout = 300 * time.Millisecond })
	e.reader.setDelay(250 * time.Millisecond)
	a := e.signIn("https://api.a:6443", "tok-1", false)
	if _, err := e.cache.Snapshot(context.Background(), a); err != nil {
		t.Fatal(err)
	}
	settled(t, e, 1)
	if st := e.cache.Status(a).Metrics; st == nil || st.State != metrics.Connected {
		t.Fatalf("the metrics read started with a deadline already used by the collection: %+v", st)
	}
}

func TestAClusterWideSampleIsSharedOnlyWithMembersWhoHoldTheRightAndOthersGetTheirOwn(t *testing.T) {
	fm := &fakeMetrics{script: []*metrics.Sample{ok()}, denied: map[string]bool{"tok-2": true}}
	e := metricsEnv(t, fm)
	holder := e.signIn("https://api.a:6443", "tok-1", true)
	other := e.signIn("https://api.a:6443", "tok-2", true)
	_, _ = e.cache.Snapshot(context.Background(), holder)
	_, _ = e.cache.Snapshot(context.Background(), other)
	eventually(t, "both samples", func() bool {
		sh, _ := e.cache.Snapshot(context.Background(), holder)
		so, _ := e.cache.Snapshot(context.Background(), other)
		return sh.Metrics != nil && !sh.Metrics.Loading && so.Metrics != nil && !so.Metrics.Loading
	})
	sh, _ := e.cache.Snapshot(context.Background(), holder)
	so, _ := e.cache.Snapshot(context.Background(), other)
	if sh.Metrics == so.Metrics || so.Metrics.ClusterWide || !sh.Metrics.ClusterWide {
		t.Fatalf("holder %+v other %+v", sh.Metrics, so.Metrics)
	}
	if len(sh.VMs()) != len(so.VMs()) {
		t.Fatal("the objects must still be the shared ones")
	}
	if fm.readsBy("tok-2") != 1 {
		t.Errorf("the member without the right had %d reads", fm.readsBy("tok-2"))
	}
}

func TestALimitedUsersSampleIsNeverSharedWithAnotherUser(t *testing.T) {
	fm := &fakeMetrics{script: []*metrics.Sample{ok(), ok()}}
	e := metricsEnv(t, fm)
	a := e.signIn("https://api.a:6443", "tok-1", false)
	b := e.signIn("https://api.a:6443", "tok-2", false)
	_, _ = e.cache.Snapshot(context.Background(), a)
	_, _ = e.cache.Snapshot(context.Background(), b)
	settled(t, e, 2)
	sa, _ := e.cache.Snapshot(context.Background(), a)
	sb, _ := e.cache.Snapshot(context.Background(), b)
	if sa == sb || sa.Metrics == sb.Metrics || fm.reads() != 2 {
		t.Fatalf("shared: snapshots %v samples %v, %d reads", sa == sb, sa.Metrics == sb.Metrics, fm.reads())
	}
}

func TestWithNoMetricsReaderTheSnapshotHasNoSampleAndStatusSaysNothingOfPrometheus(t *testing.T) {
	e := newEnv(t, nil)
	a := e.signIn("https://api.a:6443", "tok-1", true)
	snap, _ := e.cache.Snapshot(context.Background(), a)
	if snap.Metrics != nil || e.cache.Status(a).Metrics != nil {
		t.Fatal("a sample or a status appeared with no reader")
	}
}

func TestANoDataWarningShowsOnlyWhenItIsStillTrueAtTheNextCheck(t *testing.T) {
	fm := &fakeMetrics{script: []*metrics.Sample{ok(), noData(), noData(), ok()}}
	e := metricsEnv(t, fm)
	a := e.signIn("https://api.a:6443", "tok-1", true)
	if _, err := e.cache.Snapshot(context.Background(), a); err != nil {
		t.Fatal(err)
	}
	settled(t, e, 1)
	shown := func() metrics.State { return e.cache.Status(a).Metrics.State }
	if shown() != metrics.Connected {
		t.Fatalf("after a good check: %q", shown())
	}
	for i, want := range []metrics.State{metrics.Connected, metrics.NoData, metrics.Connected} {
		if err := e.cache.Refresh(context.Background(), a); err != nil {
			t.Fatal(err)
		}
		settled(t, e, int64(i+2))
		if shown() != want {
			t.Fatalf("check %d showed %q, want %q", i+2, shown(), want)
		}
	}
}

func TestUnreachableShowsAtOnceAndAFirstNoDataIsNotHiddenWhenNothingCameBefore(t *testing.T) {
	fm := &fakeMetrics{script: []*metrics.Sample{noData(), ok(), metrics.NewUnreachable("down")}}
	e := metricsEnv(t, fm)
	a := e.signIn("https://api.a:6443", "tok-1", true)
	if _, err := e.cache.Snapshot(context.Background(), a); err != nil {
		t.Fatal(err)
	}
	settled(t, e, 1)
	if got := e.cache.Status(a).Metrics.State; got != metrics.NoData {
		t.Fatalf("the first check of all said %q, want no data (nothing known is not connected)", got)
	}
	_ = e.cache.Refresh(context.Background(), a)
	settled(t, e, 2)
	_ = e.cache.Refresh(context.Background(), a)
	settled(t, e, 3)
	if st := e.cache.Status(a).Metrics; st.State != metrics.Unreachable || st.Reason != "down" {
		t.Fatalf("%+v", st)
	}
}

func TestTheClusterMetricsRightIsAskedAgainOnEveryRefreshWhateverRecheckIs(t *testing.T) {
	fm := &fakeMetrics{script: []*metrics.Sample{ok()}, denied: map[string]bool{"tok-2": true}}
	e := metricsEnv(t, fm, func(o *snapcache.Options) { o.Recheck = -1 })
	holder := e.signIn("https://api.a:6443", "tok-1", true)
	other := e.signIn("https://api.a:6443", "tok-2", true)
	_, _ = e.cache.Snapshot(context.Background(), holder)
	_, _ = e.cache.Snapshot(context.Background(), other)
	settled(t, e, 2)
	before := fm.canCalls.Load()
	_ = e.cache.Refresh(context.Background(), other)
	settled(t, e, 4)
	if fm.canCalls.Load() <= before {
		t.Fatal("a stale answer to the right check was reused after a refresh")
	}
}

func TestAMembersSampleIsFreedWhenTheirSessionEnds(t *testing.T) {
	fm := &fakeMetrics{script: []*metrics.Sample{ok()}, denied: map[string]bool{"tok-2": true}}
	e := metricsEnv(t, fm)
	_ = e.signIn("https://api.a:6443", "tok-1", true)
	other := e.signIn("https://api.a:6443", "tok-2", true)
	_, _ = e.cache.Snapshot(context.Background(), other)
	eventually(t, "the member's sample", func() bool { return e.cache.Footprint().MemberSamples == 1 })
	other.End()
	_ = e.cache.Refresh(context.Background(), e.signIn("https://api.a:6443", "tok-3", true))
	eventually(t, "the entry to be freed", func() bool { return e.cache.Footprint().MemberSamples == 0 })
}

func TestAStatusReadWhileAMembersRightIsBeingCheckedIsSafe(t *testing.T) {
	fm := &fakeMetrics{script: []*metrics.Sample{ok()}, denied: map[string]bool{"tok-2": true}}
	e := metricsEnv(t, fm)
	holder := e.signIn("https://api.a:6443", "tok-1", true)
	other := e.signIn("https://api.a:6443", "tok-2", true)
	if _, err := e.cache.Snapshot(context.Background(), holder); err != nil {
		t.Fatal(err)
	}
	stop := make(chan struct{})
	var readers sync.WaitGroup
	readers.Add(1)
	go func() {
		defer readers.Done()
		for {
			select {
			case <-stop:
				return
			default:
				_ = e.cache.Status(other)
			}
		}
	}()
	for range 20 {
		if _, err := e.cache.Snapshot(context.Background(), other); err != nil {
			t.Fatal(err)
		}
		if err := e.cache.Refresh(context.Background(), holder); err != nil {
			t.Fatal(err)
		}
	}
	close(stop)
	readers.Wait()
}
