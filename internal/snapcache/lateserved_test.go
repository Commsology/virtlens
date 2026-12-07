package snapcache_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"

	"k8s.io/client-go/rest"

	"github.com/neil1taylor/virtlens/internal/snapcache"
)

// A kind the cluster starts serving after a member's last check was not part of
// that check (a kind the cluster does not serve is skipped). When a refresh
// finds such a kind, every member is checked again before the snapshot is
// published to them.
func TestAKindServedAfterAMembersLastCheckMakesTheCacheCheckTheMemberBeforePublishing(t *testing.T) {
	var mu sync.Mutex
	denied := map[string]bool{}
	var checks atomic.Int64
	e := newEnv(t, func(o *snapcache.Options) {
		o.Recheck = -1 // the periodic re-check must not be what catches it
		o.Check = func(_ context.Context, cfg *rest.Config) (bool, error) {
			checks.Add(1)
			mu.Lock()
			defer mu.Unlock()
			return !denied[cfg.BearerToken], nil
		}
	})
	s1 := e.signIn("https://api.a:6443", "tok-1", true)
	s2 := e.signIn("https://api.a:6443", "tok-2", true)
	ctx := context.Background()
	if _, err := e.cache.Snapshot(ctx, s1); err != nil {
		t.Fatal(err)
	}
	if _, err := e.cache.Snapshot(ctx, s2); err != nil { // s2 joins the shared snapshot
		t.Fatal(err)
	}
	if err := e.cache.Refresh(ctx, s1); err != nil {
		t.Fatal(err)
	}
	if n := checks.Load(); n != 0 {
		t.Fatalf("a refresh that found no new kind made %d checks", n)
	}
	// The cluster now serves a kind that tok-2 may not list.
	mu.Lock()
	denied["tok-2"] = true
	mu.Unlock()
	e.reader.serve("widgets.example.com")
	if err := e.cache.Refresh(ctx, s1); err != nil {
		t.Fatal(err)
	}
	if s2.FullRead() {
		t.Fatal("a member who may not list the newly served kind was left on the shared snapshot")
	}
	if !s1.FullRead() {
		t.Fatal("a member who may list everything was moved off the shared snapshot")
	}
	own, err := e.cache.Snapshot(ctx, s2)
	if err != nil {
		t.Fatal(err)
	}
	if own.Scope.FullRead {
		t.Fatal("the refused member was given the shared snapshot")
	}
	shared, _ := e.cache.Snapshot(ctx, s1)
	if !shared.Scope.FullRead {
		t.Fatal("the full-read member lost the shared snapshot")
	}
	before := checks.Load()
	if err := e.cache.Refresh(ctx, s1); err != nil {
		t.Fatal(err)
	}
	if checks.Load() != before {
		t.Fatal("a kind already covered was checked for again")
	}
}
