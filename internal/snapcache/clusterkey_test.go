package snapcache_test

import (
	"context"
	"testing"
	"time"

	"k8s.io/client-go/rest"

	"github.com/neil1taylor/virtlens/internal/session"
)

// A session ID can be the same on two clusters (the in-cluster server names a
// session by a hash of the token, and one person may hold one token for two
// clusters). The snapshot a session reads must still be its own cluster's.
func TestLimitedSessionsWithTheSameIDOnTwoClustersNeverShareASnapshot(t *testing.T) {
	e := newEnv(t, nil)
	now := time.Now()
	a := session.Transient("same-id", session.User{Name: "u"}, "a", &rest.Config{Host: "https://api.a:6443", BearerToken: "tok-a"}, false, now)
	b := session.Transient("same-id", session.User{Name: "u"}, "b", &rest.Config{Host: "https://api.b:6443", BearerToken: "tok-b"}, false, now)
	sa, err := e.cache.Snapshot(context.Background(), a)
	if err != nil {
		t.Fatal(err)
	}
	sb, err := e.cache.Snapshot(context.Background(), b)
	if err != nil {
		t.Fatal(err)
	}
	if sa == sb {
		t.Fatal("two clusters' limited sessions were handed one snapshot")
	}
	if got := sb.VMs()[0].Str("metadata", "name"); got != "tok-b" {
		t.Fatalf("cluster b's session was answered from the read made with %q", got)
	}
}

func TestPeekGivesTheHeldSnapshotWithoutReadingOrWaiting(t *testing.T) {
	e := newEnv(t, nil)
	s := e.signIn("https://api.a:6443", "tok-1", true)
	if got := e.cache.Peek(s); got != nil {
		t.Fatal("Peek returned a snapshot before any read")
	}
	if e.reader.count() != 0 {
		t.Fatal("Peek read the cluster")
	}
	want, err := e.cache.Snapshot(context.Background(), s)
	if err != nil {
		t.Fatal(err)
	}
	if got := e.cache.Peek(s); got != want {
		t.Fatal("Peek did not return the held snapshot")
	}
	if e.reader.count() != 1 {
		t.Fatalf("%d reads, want 1", e.reader.count())
	}
}
