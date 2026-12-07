package snapcache_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"k8s.io/client-go/rest"

	"github.com/neil1taylor/virtlens/internal/session"
	"github.com/neil1taylor/virtlens/internal/snapcache"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// budgetEnv is one cache whose snapshots share a pod-wide budget.
func budgetEnv(t *testing.T, budget *snapcache.Budget) *memEnv {
	t.Helper()
	e := &memEnv{reader: &sizedReader{all: 300, own: 100, unsizable: map[string]bool{}}, store: session.NewStore(time.Now)}
	e.cache = snapcache.New(snapcache.Options{
		Reader: e.reader, Check: func(context.Context, *rest.Config) (bool, error) { return true, nil },
		Interval: time.Hour, Timeout: 5 * time.Second, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Budget: budget,
	})
	t.Cleanup(e.cache.Close)
	return e
}

func TestAUserWhoWouldPassThePodWideLimitIsToldItIsBusyAndTheFirstUserIsNotAffected(t *testing.T) {
	probe := newMemEnv(t)
	one, _ := probe.read(t, probe.signIn("alice", false)).ApproxBytes()
	budget := snapcache.NewBudget(one + one/2) // room for one limited snapshot, not two
	e := budgetEnv(t, budget)
	first := e.signIn("alice", false)
	e.read(t, first)
	if _, err := e.cache.Snapshot(context.Background(), e.signIn("bob", false)); !errors.Is(err, snapcache.ErrBusy) {
		t.Fatalf("a second snapshot past the limit must be refused as busy, got %v", err)
	}
	if m := e.cache.Memory(); m.Snapshots != 1 {
		t.Errorf("the refused read must hold nothing: %+v", m)
	}
	if _, err := e.cache.Snapshot(context.Background(), first); err != nil {
		t.Errorf("the user already served keeps being served: %v", err)
	}
	e.store.Delete(first.ID)
	e.cache.Memory()
	if _, err := e.cache.Snapshot(context.Background(), e.signIn("bob", false)); err != nil {
		t.Errorf("when memory is let go a waiting user gets in: %v", err)
	}
}

func TestThePodWideLimitCountsEveryCacheTogether(t *testing.T) {
	probe := newMemEnv(t)
	one, _ := probe.read(t, probe.signIn("alice", false)).ApproxBytes()
	budget := snapcache.NewBudget(one) // one cache: one snapshot; two caches: two
	a := budgetEnv(t, budget)
	b := budgetEnv(t, budget)
	a.read(t, a.signIn("alice", false))
	if _, err := b.cache.Snapshot(context.Background(), b.signIn("bob", false)); err != nil {
		t.Errorf("two caches double the limit, so the second cluster's first user fits: %v", err)
	}
	if _, err := a.cache.Snapshot(context.Background(), a.signIn("carol", false)); !errors.Is(err, snapcache.ErrBusy) {
		t.Errorf("both clusters' snapshots together are at the limit: %v", err)
	}
}

func TestOneUserIsServedEvenWhenTheirSnapshotIsLargerThanTheLimit(t *testing.T) {
	e := budgetEnv(t, snapcache.NewBudget(1))
	if _, err := e.cache.Snapshot(context.Background(), e.signIn("alice", false)); err != nil {
		t.Errorf("a pod that holds nothing always has room: %v", err)
	}
}

func TestNoLimitMeansNoRefusal(t *testing.T) {
	e := budgetEnv(t, nil)
	for _, n := range []string{"a", "b", "c"} {
		e.read(t, e.signIn(n, false))
	}
}

func setOwn(e *memEnv, n int) {
	e.reader.mu.Lock()
	e.reader.own = n
	e.reader.mu.Unlock()
}

func TestARefreshThatGrowsPastThePodWideLimitIsNotKeptAndTheOldSnapshotStays(t *testing.T) {
	probe := newMemEnv(t)
	one, _ := probe.read(t, probe.signIn("alice", false)).ApproxBytes()
	e := budgetEnv(t, snapcache.NewBudget(one*5/2)) // room for two limited snapshots, not for one of them doubled
	alice, bob := e.signIn("alice", false), e.signIn("bob", false)
	before := e.read(t, alice)
	e.read(t, bob)
	setOwn(e, 200)
	if err := e.cache.Refresh(context.Background(), alice); !errors.Is(err, snapcache.ErrBusy) {
		t.Fatalf("a refresh that makes the pod pass its limit must be refused as busy, got %v", err)
	}
	after, err := e.cache.Snapshot(context.Background(), alice)
	if err != nil || after != before {
		t.Errorf("the snapshot already held must stay and be served: same=%v err=%v", after == before, err)
	}
}

func TestARefreshThatGrowsTheOnlySnapshotHeldIsKept(t *testing.T) {
	e := budgetEnv(t, snapcache.NewBudget(1))
	alice := e.signIn("alice", false)
	e.read(t, alice)
	setOwn(e, 200)
	if err := e.cache.Refresh(context.Background(), alice); err != nil {
		t.Errorf("a pod that holds one snapshot must keep serving it as it grows: %v", err)
	}
}

// gatedReader holds the read of one token until released, and counts the reads made.
type gatedReader struct {
	inner   *sizedReader
	gated   string
	entered chan struct{}
	release chan struct{}
	mu      sync.Mutex
	reads   int
}

func (r *gatedReader) Collect(ctx context.Context, cfg *rest.Config, full bool) (*snapshot.Snapshot, error) {
	r.mu.Lock()
	r.reads++
	r.mu.Unlock()
	if cfg.BearerToken == r.gated {
		r.entered <- struct{}{}
		<-r.release
	}
	return r.inner.Collect(ctx, cfg, full)
}

func TestAReadInFlightCountsAgainstThePodWideLimitSoAnotherFirstReadIsNotStarted(t *testing.T) {
	probe := newMemEnv(t)
	one, _ := probe.read(t, probe.signIn("alice", false)).ApproxBytes()
	gr := &gatedReader{inner: &sizedReader{all: 300, own: 100, unsizable: map[string]bool{}}, gated: "alice", entered: make(chan struct{}, 4), release: make(chan struct{})}
	store := session.NewStore(time.Now)
	cache := snapcache.New(snapcache.Options{
		Reader: gr, Check: func(context.Context, *rest.Config) (bool, error) { return true, nil },
		Interval: time.Hour, Timeout: 5 * time.Second, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Budget: snapcache.NewBudget(one * 3 / 2),
	})
	t.Cleanup(cache.Close)
	in := func(n string) *session.Session {
		s, _ := store.CreateAs(0, session.User{Name: n}, "a", &rest.Config{Host: host, BearerToken: n}, false)
		return s
	}
	alice := in("alice")
	close(gr.release)
	if _, err := cache.Snapshot(context.Background(), alice); err != nil {
		t.Fatal(err)
	}
	<-gr.entered // the first read's own signal
	gr.release = make(chan struct{})
	done := make(chan error, 1)
	go func() { done <- cache.Refresh(context.Background(), alice) }()
	<-gr.entered // the refresh is reading: the old snapshot and the one being built are both in memory
	gr.mu.Lock()
	before := gr.reads
	gr.mu.Unlock()
	if _, err := cache.Snapshot(context.Background(), in("bob")); !errors.Is(err, snapcache.ErrBusy) {
		t.Errorf("a first read while a refresh doubles the memory in use must be refused: %v", err)
	}
	gr.mu.Lock()
	after := gr.reads
	gr.mu.Unlock()
	if after != before {
		t.Errorf("the refused person's snapshot was read anyway (%d reads started)", after-before)
	}
	close(gr.release)
	if err := <-done; err != nil {
		t.Errorf("the refresh itself must finish: %v", err)
	}
}
