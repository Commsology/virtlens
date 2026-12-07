package snapcache_test

import (
	"context"
	"fmt"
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

// sizedReader reads a cluster whose size depends on who asks: a full-read user
// sees `all` VMs, a limited user `own`, in a namespace of their own (so that what
// two people read is not equal, and the cache has nothing to share between them).
// A token in unsizeable gets a snapshot that holds a value no size can be taken of.
type sizedReader struct {
	mu        sync.Mutex
	all, own  int
	unsizable map[string]bool
}

func (r *sizedReader) Collect(_ context.Context, cfg *rest.Config, fullRead bool) (*snapshot.Snapshot, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := r.own
	if fullRead {
		n = r.all
	}
	ns := "team"
	if !fullRead {
		ns = "team-of-" + cfg.BearerToken
	}
	list := make([]snapshot.Object, n)
	for i := range list {
		list[i] = snapshot.Object{"metadata": map[string]any{"name": fmt.Sprintf("%s-vm-%d", ns, i), "namespace": ns}}
	}
	if r.unsizable[cfg.BearerToken] {
		list = append(list, snapshot.Object{"bad": func() {}})
	}
	return &snapshot.Snapshot{TakenAt: time.Now(), Scope: snapshot.Scope{FullRead: fullRead}, Objects: map[string][]snapshot.Object{snapshot.ResVMs: list}}, nil
}

type memEnv struct {
	cache  *snapcache.Cache
	reader *sizedReader
	store  *session.Store
}

func newMemEnv(t *testing.T) *memEnv {
	t.Helper()
	e := &memEnv{reader: &sizedReader{all: 300, own: 100, unsizable: map[string]bool{}}, store: session.NewStore(time.Now)}
	e.cache = snapcache.New(snapcache.Options{
		Reader: e.reader, Check: func(context.Context, *rest.Config) (bool, error) { return true, nil },
		Interval: time.Hour, Timeout: 5 * time.Second, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	t.Cleanup(e.cache.Close)
	return e
}

const host = "https://api.a:6443"

func (e *memEnv) signIn(token string, fullRead bool) *session.Session {
	s, _ := e.store.CreateAs(0, session.User{Name: token}, "a", &rest.Config{Host: host, BearerToken: token}, fullRead)
	return s
}

func (e *memEnv) read(t *testing.T, s *session.Session) *snapshot.Snapshot {
	t.Helper()
	snap, err := e.cache.Snapshot(context.Background(), s)
	if err != nil {
		t.Fatal(err)
	}
	return snap
}

func TestMemoryOfNothingHeldIsAMeasuredZero(t *testing.T) {
	m := newMemEnv(t).cache.Memory()
	if !m.Known || m.Bytes != 0 || m.Snapshots != 0 {
		t.Errorf("an empty cache holds nothing and says so: %+v", m)
	}
}

func TestMemoryIsTheSizeOfTheSnapshotsHeldAndASharedOneCountsOnce(t *testing.T) {
	e := newMemEnv(t)
	a, b, own := e.signIn("admin-1", true), e.signIn("admin-2", true), e.signIn("alice", false)
	shared := e.read(t, a)
	e.read(t, b)
	limited := e.read(t, own)
	want1, _ := shared.ApproxBytes()
	want2, _ := limited.ApproxBytes()
	m := e.cache.Memory()
	// The text both snapshots hold the same way (the names of the fields) is counted once, so the total is a little under the sum.
	if !m.Known || m.Snapshots != 2 || m.Bytes > want1+want2 || m.Bytes < (want1+want2)*95/100 {
		t.Errorf("two full-read sessions share one snapshot, the limited user holds another: %+v, want %d bytes in 2", m, want1+want2)
	}
}

func TestMemoryIsReleasedTheMomentTheLastSessionOfASnapshotEnds(t *testing.T) {
	e := newMemEnv(t)
	baseline := e.cache.Memory()
	for range 20 {
		a, b, own := e.signIn("admin-1", true), e.signIn("admin-2", true), e.signIn("alice", false)
		e.read(t, a)
		e.read(t, b)
		e.read(t, own)
		if m := e.cache.Memory(); m.Bytes == 0 {
			t.Fatal("nothing counted while three people are signed in")
		}
		e.store.Delete(own.ID)
		if m := e.cache.Memory(); m.Snapshots != 1 {
			t.Fatalf("the limited user's snapshot must be released when their session ends: %+v", m)
		}
		e.store.Delete(a.ID)
		if m := e.cache.Memory(); m.Snapshots != 1 {
			t.Fatalf("the shared snapshot stays while one member remains: %+v", m)
		}
		e.store.Delete(b.ID)
		if m := e.cache.Memory(); m != baseline {
			t.Fatalf("after everyone signs out the bytes must be back to baseline %+v, got %+v", baseline, m)
		}
	}
}

func TestMemoryIsNotKnownWhenASnapshotCannotBeSizedNeverZero(t *testing.T) {
	e := newMemEnv(t)
	e.reader.unsizable["odd"] = true
	e.read(t, e.signIn("odd", false))
	e.read(t, e.signIn("alice", false))
	m := e.cache.Memory()
	if m.Known {
		t.Errorf("a snapshot that cannot be sized makes the total not known: %+v", m)
	}
}

func TestRoomProjectsANewSnapshotAsTheLargestHeldAndSharesAreFree(t *testing.T) {
	e := newMemEnv(t)
	cfg := &rest.Config{Host: host, BearerToken: "new"}
	admin := e.signIn("admin", true)
	big, _ := e.read(t, admin).ApproxBytes() // 300 VMs
	if got := e.cache.Room(big*10, cfg, nil, false); got != snapcache.Fits {
		t.Errorf("plenty of room: %v", got)
	}
	if got := e.cache.Room(big, cfg, nil, false); got != snapcache.Over {
		t.Errorf("a limited user's new snapshot would take the cluster past a limit equal to what is held: %v", got)
	}
	if got := e.cache.Room(big, cfg, nil, true); got != snapcache.Fits {
		t.Errorf("a full-read user joins the snapshot already held and adds nothing: %v", got)
	}
	// Signing in again replaces the user's own snapshot, so it frees what it held.
	own := e.signIn("alice", false)
	e.read(t, own)
	// Held: big + small. A new snapshot is projected at big.
	if got := e.cache.Room(2*big, cfg, own, false); got != snapcache.Fits {
		t.Errorf("a replacement frees the snapshot it replaces (big + big fits 2*big): %v", got)
	}
	if got := e.cache.Room(2*big, cfg, nil, false); got != snapcache.Over {
		t.Errorf("a new person frees nothing (big + small + big passes 2*big): %v", got)
	}
}

func TestRoomOnAnEmptyClusterAlwaysFitsSoTheFirstPersonCanSignIn(t *testing.T) {
	e := newMemEnv(t)
	if got := e.cache.Room(1, &rest.Config{Host: host}, nil, false); got != snapcache.Fits {
		t.Errorf("nothing is held, so nothing is past the limit: %v", got)
	}
}

func TestRoomIsNotKnownWhenAnythingHeldCannotBeSized(t *testing.T) {
	e := newMemEnv(t)
	e.reader.unsizable["odd"] = true
	e.read(t, e.signIn("odd", false))
	if got := e.cache.Room(1, &rest.Config{Host: host}, nil, false); got != snapcache.NotKnown {
		t.Errorf("an unmeasurable cluster is not known, not zero and not full: %v", got)
	}
}
