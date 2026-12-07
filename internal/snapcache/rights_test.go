package snapcache_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/client-go/rest"

	"github.com/neil1taylor/virtlens/internal/session"
	"github.com/neil1taylor/virtlens/internal/snapcache"
)

// checkable is a full-read check a test can steer.
type checkable struct {
	mu  sync.Mutex
	yes bool
	err error
	n   atomic.Int64
}

func (c *checkable) set(yes bool, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.yes, c.err = yes, err
}

func (c *checkable) check(context.Context, *rest.Config) (bool, error) {
	c.n.Add(1)
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.yes, c.err
}

func rightsEnv(t *testing.T, recheck time.Duration) (*env, *checkable) {
	t.Helper()
	ck := &checkable{yes: true}
	e := newEnv(t, nil)
	e.cache.Close()
	e.cache = snapcache.New(snapcache.Options{
		Reader: e.reader, Check: ck.check, Recheck: recheck, Interval: time.Hour, Timeout: 5 * time.Second,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		End:    func(s *session.Session) { e.store.Delete(s.ID) },
	})
	t.Cleanup(e.cache.Close)
	return e, ck
}

func TestAFailedRecheckMovesTheUserToTheirOwnSnapshotAtOnce(t *testing.T) {
	e, ck := rightsEnv(t, 20*time.Millisecond)
	s := e.signIn("https://api.a:6443", "tok-1", true)
	shared, _ := e.cache.Snapshot(context.Background(), s)
	ck.set(true, errors.New("dial tcp: connection refused"))
	time.Sleep(40 * time.Millisecond)
	own, err := e.cache.Snapshot(context.Background(), s)
	if err != nil {
		t.Fatal(err)
	}
	if s.FullRead() || own == shared || own.Scope.FullRead {
		t.Fatalf("a check that could not be made left the user full-read (flag %v)", s.FullRead())
	}
}

func TestANoFromTheRecheckMovesTheUserAndALaterYesMovesThemBack(t *testing.T) {
	e, ck := rightsEnv(t, 20*time.Millisecond)
	s := e.signIn("https://api.a:6443", "tok-1", true)
	if _, err := e.cache.Snapshot(context.Background(), s); err != nil {
		t.Fatal(err)
	}
	ck.set(false, nil)
	time.Sleep(40 * time.Millisecond)
	if own, _ := e.cache.Snapshot(context.Background(), s); own.Scope.FullRead || s.FullRead() {
		t.Fatal("a no did not move the user")
	}
	ck.set(true, nil)
	time.Sleep(40 * time.Millisecond)
	back, err := e.cache.Snapshot(context.Background(), s)
	if err != nil || !back.Scope.FullRead || !s.FullRead() || !e.cache.Status(s).Shared {
		t.Fatalf("a later yes did not move the user back: %v", err)
	}
}

func TestAUserWhoWasNeverFullReadIsPromotedWhenTheCheckSaysYes(t *testing.T) {
	e, ck := rightsEnv(t, 20*time.Millisecond)
	ck.set(false, nil)
	s := e.signIn("https://api.a:6443", "tok-1", false)
	if _, err := e.cache.Snapshot(context.Background(), s); err != nil {
		t.Fatal(err)
	}
	ck.set(true, nil)
	time.Sleep(40 * time.Millisecond)
	if _, err := e.cache.Snapshot(context.Background(), s); err != nil || !s.FullRead() {
		t.Fatalf("not promoted: %v", err)
	}
}

func TestAnUnauthorizedAnswerToTheRecheckEndsTheSession(t *testing.T) {
	e, ck := rightsEnv(t, 20*time.Millisecond)
	s := e.signIn("https://api.a:6443", "tok-1", true)
	if _, err := e.cache.Snapshot(context.Background(), s); err != nil {
		t.Fatal(err)
	}
	ck.set(false, apierrors.NewUnauthorized("token revoked"))
	time.Sleep(40 * time.Millisecond)
	if _, err := e.cache.Snapshot(context.Background(), s); !errors.Is(err, snapcache.ErrSessionEnded) {
		t.Fatalf("err %v", err)
	}
	select {
	case <-s.Done():
	default:
		t.Fatal("the session is still live after its token was rejected")
	}
	if _, ok := e.store.Get(s.ID); ok {
		t.Fatal("the store still finds the session")
	}
}

func TestRightsAreCheckedEverySixtySecondsWhileTheUserIsActive(t *testing.T) {
	now := time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	clock := func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	advance := func(d time.Duration) { mu.Lock(); defer mu.Unlock(); now = now.Add(d) }
	ck := &checkable{yes: true}
	e := newEnv(t, nil)
	e.store = session.NewStore(clock)
	e.cache.Close()
	e.cache = snapcache.New(snapcache.Options{Reader: e.reader, Check: ck.check, Interval: time.Hour, Timeout: 5 * time.Second, Now: clock,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	t.Cleanup(e.cache.Close)
	s := e.signIn("https://api.a:6443", "tok-1", true)
	ctx := context.Background()
	_, _ = e.cache.Snapshot(ctx, s)
	advance(59 * time.Second)
	_, _ = e.cache.Snapshot(ctx, s)
	if ck.n.Load() != 0 {
		t.Fatalf("checked after 59 s (%d)", ck.n.Load())
	}
	advance(2 * time.Second)
	_, _ = e.cache.Snapshot(ctx, s)
	if ck.n.Load() != 1 {
		t.Fatalf("not checked after 61 s (%d)", ck.n.Load())
	}
	_, _ = e.cache.Snapshot(ctx, s)
	if ck.n.Load() != 1 {
		t.Fatal("checked twice in one interval")
	}
}

func TestTheSharedSnapshotIsReadWithTheMemberWhoseCheckPassedMostRecently(t *testing.T) {
	now := time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	clock := func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	advance := func(d time.Duration) { mu.Lock(); defer mu.Unlock(); now = now.Add(d) }
	e := newEnv(t, nil)
	e.store = session.NewStore(clock)
	e.cache.Close()
	e.cache = snapcache.New(snapcache.Options{Reader: e.reader, Check: func(context.Context, *rest.Config) (bool, error) { return true, nil },
		Recheck: -1, Interval: time.Hour, Timeout: 5 * time.Second, Now: clock, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	t.Cleanup(e.cache.Close)
	a := e.signIn("https://api.a:6443", "tok-a", true)
	advance(time.Minute)
	b := e.signIn("https://api.a:6443", "tok-b", true)
	lastToken := func() string {
		e.reader.mu.Lock()
		defer e.reader.mu.Unlock()
		return e.reader.reads[len(e.reader.reads)-1].token
	}
	ctx := context.Background()
	for _, m := range []*session.Session{a, b} { // both are active, so both are members
		if _, err := e.cache.Snapshot(ctx, m); err != nil {
			t.Fatal(err)
		}
	}
	_ = e.cache.Refresh(ctx, a)
	if got := lastToken(); got != "tok-b" {
		t.Fatalf("the read used %s, want the member checked most recently (tok-b)", got)
	}
	advance(time.Minute)
	a.SetFullRead(true, clock())
	_ = e.cache.Refresh(ctx, b)
	if got := lastToken(); got != "tok-a" {
		t.Fatalf("after a was checked again the read used %s", got)
	}
	advance(time.Minute)
	a.SetFullRead(false, clock()) // a failed or was demoted
	_ = e.cache.Refresh(ctx, b)
	if got := lastToken(); got != "tok-b" {
		t.Fatalf("a demoted member's token was used: %s", got)
	}
}

func TestASessionDemotedWhileItWaitsIsAnsweredFromItsOwnSnapshotNeverNilAndNeverTheSharedOne(t *testing.T) {
	e := newEnv(t, func(o *snapcache.Options) { o.Interval = 10 * time.Millisecond; o.Recheck = -1 })
	gate := e.reader.hold()
	s := e.signIn("https://api.a:6443", "tok-1", true)
	type result struct {
		snap interface{ IsMissing(string) bool }
		full bool
		err  error
	}
	out := make(chan result, 1)
	go func() {
		snap, err := e.cache.Snapshot(context.Background(), s)
		r := result{err: err}
		if snap != nil {
			r.snap, r.full = snap, snap.Scope.FullRead
		}
		out <- r
	}()
	eventually(t, "the read to start", func() bool { return e.reader.count() == 1 })
	s.SetFullRead(false, time.Now())
	time.Sleep(40 * time.Millisecond) // the shared group has no member left and goes
	e.reader.release(gate)
	select {
	case r := <-out:
		if r.err != nil || r.snap == nil {
			t.Fatalf("got %v, %v: a waiter was given nothing, or nothing that says why", r.snap, r.err)
		}
		if r.full {
			t.Fatal("a session moved to limited was answered from the shared snapshot")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("never answered")
	}
}

func TestNotReadyIsAnErrorNotAnEmptyCluster(t *testing.T) {
	if snapcache.ErrNotReady == nil || errors.Is(snapcache.ErrNotReady, snapcache.ErrSessionEnded) {
		t.Fatal("ErrNotReady must be its own error")
	}
}
