package snapcache_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"time"

	"k8s.io/client-go/rest"

	"github.com/neil1taylor/virtlens/internal/session"
	"github.com/neil1taylor/virtlens/internal/snapcache"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// fakeReader stands in for the collector. It records who it read for, can be
// held at a gate, and names the token it was given in the snapshot it returns.
type fakeReader struct {
	mu       sync.Mutex
	reads    []read
	gate     chan struct{} // when set, Collect waits for it to close
	err      error
	inflight int
	maxIn    int
	apiCalls int
	served   []string // kind ids the cluster serves besides VMs; set to model a kind that appears later
	delay    time.Duration
}

func (f *fakeReader) setDelay(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.delay = d
}

type read struct {
	token    string
	fullRead bool
}

func (f *fakeReader) Collect(ctx context.Context, cfg *rest.Config, fullRead bool) (*snapshot.Snapshot, error) {
	f.mu.Lock()
	f.reads = append(f.reads, read{cfg.BearerToken, fullRead})
	f.inflight++
	f.maxIn = max(f.maxIn, f.inflight)
	gate, err, served, delay := f.gate, f.err, slices.Clone(f.served), f.delay
	f.mu.Unlock()
	time.Sleep(delay)
	defer func() {
		f.mu.Lock()
		f.inflight--
		f.mu.Unlock()
	}()
	if gate != nil {
		select {
		case <-gate:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if err != nil {
		return nil, err
	}
	objects := map[string][]snapshot.Object{snapshot.ResVMs: {{"metadata": map[string]any{"name": cfg.BearerToken}}}}
	for _, id := range served {
		objects[id] = nil
	}
	return &snapshot.Snapshot{
		TakenAt:  time.Now(),
		Scope:    snapshot.Scope{FullRead: fullRead},
		Objects:  objects,
		APICalls: f.apiCalls,
	}, nil
}

func (f *fakeReader) serve(id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.served = append(f.served, id)
}

func (f *fakeReader) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.reads)
}

func (f *fakeReader) hold() chan struct{} {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gate = make(chan struct{})
	return f.gate
}

func (f *fakeReader) release(gate chan struct{}) {
	f.mu.Lock()
	f.gate = nil
	f.mu.Unlock()
	close(gate)
}

type env struct {
	cache  *snapcache.Cache
	reader *fakeReader
	store  *session.Store
}

func newEnv(t *testing.T, tune func(*snapcache.Options)) *env {
	t.Helper()
	e := &env{reader: &fakeReader{}, store: session.NewStore(time.Now)}
	opts := snapcache.Options{
		Reader:   e.reader,
		Check:    func(context.Context, *rest.Config) (bool, error) { return true, nil },
		Interval: time.Hour, Timeout: 5 * time.Second,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	if tune != nil {
		tune(&opts)
	}
	e.cache = snapcache.New(opts)
	t.Cleanup(e.cache.Close)
	return e
}

func (e *env) signIn(host, token string, fullRead bool) *session.Session {
	cfg := &rest.Config{Host: host, BearerToken: token}
	s, _ := e.store.CreateAs(0, session.User{Name: token}, host, cfg, fullRead)
	return s
}

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestTwoFullReadSessionsOfOneClusterShareOneSnapshotAndOneSetOfReads(t *testing.T) {
	e := newEnv(t, nil)
	a := e.signIn("https://api.a:6443", "tok-1", true)
	b := e.signIn("https://api.a:6443", "tok-2", true)
	sa, err := e.cache.Snapshot(context.Background(), a)
	if err != nil {
		t.Fatal(err)
	}
	sb, err := e.cache.Snapshot(context.Background(), b)
	if err != nil {
		t.Fatal(err)
	}
	if sa != sb || e.reader.count() != 1 {
		t.Fatalf("same snapshot %v, %d reads, want 1", sa == sb, e.reader.count())
	}
	if !e.cache.Status(a).Shared {
		t.Fatal("a full-read snapshot is not reported as shared")
	}
}

func TestFullReadSessionsOfDifferentClustersNeverShare(t *testing.T) {
	e := newEnv(t, nil)
	a := e.signIn("https://api.a:6443", "tok-1", true)
	b := e.signIn("https://api.b:6443", "tok-2", true)
	sa, _ := e.cache.Snapshot(context.Background(), a)
	sb, _ := e.cache.Snapshot(context.Background(), b)
	if sa == sb || e.reader.count() != 2 {
		t.Fatalf("shared across clusters: same %v, %d reads", sa == sb, e.reader.count())
	}
	if sa.VMs()[0].Str("metadata", "name") != "tok-1" || sb.VMs()[0].Str("metadata", "name") != "tok-2" {
		t.Fatal("a snapshot was read with someone else's credentials")
	}
}

func TestALimitedUsersSnapshotIsBuiltOnlyFromTheirOwnReadsAndNeverShared(t *testing.T) {
	e := newEnv(t, nil)
	admin := e.signIn("https://api.a:6443", "tok-admin", true)
	if _, err := e.cache.Snapshot(context.Background(), admin); err != nil {
		t.Fatal(err)
	}
	alice := e.signIn("https://api.a:6443", "tok-alice", false)
	bob := e.signIn("https://api.a:6443", "tok-bob", false)
	sa, err := e.cache.Snapshot(context.Background(), alice)
	if err != nil {
		t.Fatal(err)
	}
	sb, _ := e.cache.Snapshot(context.Background(), bob)
	adminSnap, _ := e.cache.Snapshot(context.Background(), admin)
	if sa == adminSnap || sb == adminSnap || sa == sb {
		t.Fatal("a limited user was handed a snapshot someone else holds")
	}
	if sa.Scope.FullRead || sa.VMs()[0].Str("metadata", "name") != "tok-alice" {
		t.Fatalf("alice's snapshot was not built from her own read: %+v", sa.Scope)
	}
	for _, r := range e.reader.reads {
		if r.token != "tok-admin" && r.fullRead {
			t.Errorf("a limited user was read as full-read: %+v", r)
		}
	}
	if e.cache.Status(alice).Shared {
		t.Fatal("a limited user's snapshot is reported as shared")
	}
}

func TestStaleWhileRevalidateServesTheOldSnapshotDuringARefresh(t *testing.T) {
	e := newEnv(t, nil)
	s := e.signIn("https://api.a:6443", "tok-1", true)
	first, _ := e.cache.Snapshot(context.Background(), s)
	gate := e.reader.hold()
	done := make(chan error, 1)
	go func() { done <- e.cache.Refresh(context.Background(), s) }()
	eventually(t, "the refresh to start", func() bool { return e.cache.Status(s).State == "refreshing" })
	during, err := e.cache.Snapshot(context.Background(), s)
	if err != nil || during != first {
		t.Fatalf("during a refresh Snapshot gave %v, %v; want the old one at once", during == first, err)
	}
	e.reader.release(gate)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	after, _ := e.cache.Snapshot(context.Background(), s)
	if after == first || e.cache.Status(s).State != "idle" {
		t.Fatalf("new data not served: same %v, state %s", after == first, e.cache.Status(s).State)
	}
}

func TestARefreshJoinsOneAlreadyRunningAndReturnsWhenTheNewDataIsReady(t *testing.T) {
	e := newEnv(t, nil)
	a := e.signIn("https://api.a:6443", "tok-1", true)
	b := e.signIn("https://api.a:6443", "tok-2", true)
	first, _ := e.cache.Snapshot(context.Background(), a)
	gate := e.reader.hold()
	results := make(chan error, 2)
	go func() { results <- e.cache.Refresh(context.Background(), a) }()
	eventually(t, "the refresh to start", func() bool { return e.reader.count() == 2 })
	go func() { results <- e.cache.Refresh(context.Background(), b) }()
	time.Sleep(50 * time.Millisecond)
	select {
	case err := <-results:
		t.Fatalf("a refresh returned before the new data was ready: %v", err)
	default:
	}
	e.reader.release(gate)
	for range 2 {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	if e.reader.count() != 2 {
		t.Fatalf("%d reads: the second refresh started its own instead of joining", e.reader.count())
	}
	if now, _ := e.cache.Snapshot(context.Background(), b); now == first {
		t.Fatal("the old snapshot is still served after the refresh returned")
	}
}

func TestTheSnapshotIsRefreshedEveryIntervalWhileASessionUsesItAndStopsWhenNoneDo(t *testing.T) {
	e := newEnv(t, func(o *snapcache.Options) { o.Interval = 30 * time.Millisecond })
	s := e.signIn("https://api.a:6443", "tok-1", true)
	if _, err := e.cache.Snapshot(context.Background(), s); err != nil {
		t.Fatal(err)
	}
	eventually(t, "three background refreshes", func() bool { return e.reader.count() >= 4 })
	e.store.Delete(s.ID)
	eventually(t, "the snapshot to be dropped", func() bool { return e.cache.Footprint().Snapshots == 0 })
	n := e.reader.count()
	time.Sleep(150 * time.Millisecond)
	if e.reader.count() != n {
		t.Fatalf("still refreshing with no session using the snapshot (%d -> %d)", n, e.reader.count())
	}
}

func TestAFailedRefreshKeepsTheLastSnapshotAndSaysSo(t *testing.T) {
	e := newEnv(t, nil)
	s := e.signIn("https://api.a:6443", "tok-1", true)
	first, _ := e.cache.Snapshot(context.Background(), s)
	e.reader.mu.Lock()
	e.reader.err = errors.New("dial tcp 10.0.0.1:6443: connection refused")
	e.reader.mu.Unlock()
	if err := e.cache.Refresh(context.Background(), s); err == nil {
		t.Fatal("a failed refresh returned no error")
	}
	kept, err := e.cache.Snapshot(context.Background(), s)
	if err != nil || kept != first {
		t.Fatalf("the last good snapshot was not kept: %v", err)
	}
	st := e.cache.Status(s)
	if !st.Stale || st.State != "idle" || st.Error == "" {
		t.Fatalf("status %+v", st)
	}
	if want := "10.0.0.1"; contains(st.Error, want) {
		t.Fatalf("the status carries raw error text: %s", st.Error)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestAFirstLoadThatFailsIsAnErrorAndLeavesNoSnapshot(t *testing.T) {
	e := newEnv(t, nil)
	e.reader.err = errors.New("boom")
	s := e.signIn("https://api.a:6443", "tok-1", false)
	if snap, err := e.cache.Snapshot(context.Background(), s); err == nil || snap != nil {
		t.Fatalf("got %v, %v", snap, err)
	}
	if st := e.cache.Status(s); st.State != "failed" {
		t.Fatalf("state %s", st.State)
	}
}

func TestARefreshIsGivenUpAfterTheTimeout(t *testing.T) {
	e := newEnv(t, func(o *snapcache.Options) { o.Timeout = 60 * time.Millisecond })
	e.reader.hold()
	s := e.signIn("https://api.a:6443", "tok-1", true)
	start := time.Now()
	if _, err := e.cache.Snapshot(context.Background(), s); err == nil || time.Since(start) > 2*time.Second {
		t.Fatalf("err %v after %v", err, time.Since(start))
	}
}

func TestFullReadIsCheckedAgainAndAUserWhoLostTheRightLeavesTheSharedSnapshot(t *testing.T) {
	var mu sync.Mutex
	allowed := true
	e := newEnv(t, func(o *snapcache.Options) {
		o.Recheck = 20 * time.Millisecond
		o.Check = func(context.Context, *rest.Config) (bool, error) {
			mu.Lock()
			defer mu.Unlock()
			return allowed, nil
		}
	})
	s := e.signIn("https://api.a:6443", "tok-1", true)
	shared, _ := e.cache.Snapshot(context.Background(), s)
	mu.Lock()
	allowed = false
	mu.Unlock()
	time.Sleep(40 * time.Millisecond)
	own, err := e.cache.Snapshot(context.Background(), s)
	if err != nil {
		t.Fatal(err)
	}
	if s.FullRead() || own == shared || own.Scope.FullRead {
		t.Fatalf("a user who lost the right still reads the shared snapshot (full-read %v)", s.FullRead())
	}
}

func TestACheckThatFailsLeavesTheUserLimited(t *testing.T) {
	e := newEnv(t, func(o *snapcache.Options) {
		o.Check = func(context.Context, *rest.Config) (bool, error) { return true, errors.New("unreachable") }
	})
	if e.cache.Admit(context.Background(), &rest.Config{Host: "https://x"}) {
		t.Fatal("an error from the check counted as full-read")
	}
}

func TestTheFootprintCountsHitsMissesCallsAndMemory(t *testing.T) {
	e := newEnv(t, nil)
	e.reader.apiCalls = 7
	s := e.signIn("https://api.a:6443", "tok-1", true)
	for range 3 {
		if _, err := e.cache.Snapshot(context.Background(), s); err != nil {
			t.Fatal(err)
		}
	}
	fp := e.cache.Footprint()
	if fp.CacheMisses != 1 || fp.CacheHits != 2 || fp.APICallsPerMinute != 7 || fp.MemoryBytes == 0 || fp.Snapshots != 1 {
		t.Fatalf("%+v", fp)
	}
}

func TestOnlyTheConfiguredNumberOfRefreshesRunAtOnce(t *testing.T) {
	e := newEnv(t, func(o *snapcache.Options) { o.MaxRefreshes = 1 })
	gate := e.reader.hold()
	var wg sync.WaitGroup
	for _, tok := range []string{"tok-1", "tok-2", "tok-3"} {
		s := e.signIn("https://api.a:6443", tok, false)
		wg.Go(func() { _, _ = e.cache.Snapshot(context.Background(), s) })
	}
	eventually(t, "one read to start", func() bool { return e.reader.count() >= 1 })
	time.Sleep(60 * time.Millisecond)
	e.reader.release(gate)
	wg.Wait()
	if e.reader.maxIn != 1 {
		t.Fatalf("%d reads ran at once, want 1", e.reader.maxIn)
	}
	if e.reader.count() != 3 {
		t.Fatalf("%d reads, want 3", e.reader.count())
	}
}

func TestALimitedUsersSessionEndingDuringTheirReadDropsTheReadAndStoresNothing(t *testing.T) {
	e := newEnv(t, nil)
	gate := e.reader.hold()
	defer close(gate)
	s := e.signIn("https://api.a:6443", "tok-1", false)
	errc := make(chan error, 1)
	go func() { _, err := e.cache.Snapshot(context.Background(), s); errc <- err }()
	eventually(t, "the read to start", func() bool { return e.reader.count() == 1 })
	e.store.Delete(s.ID)
	select {
	case err := <-errc:
		if !errors.Is(err, snapcache.ErrSessionEnded) {
			t.Fatalf("err %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the read kept running after its session ended")
	}
	eventually(t, "the snapshot group to go", func() bool { return e.cache.Footprint().Snapshots == 0 })
}
