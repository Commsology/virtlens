package session_test

import (
	"testing"

	"k8s.io/client-go/rest"

	"github.com/neil1taylor/virtlens/internal/session"
)

func TestTheClusterKeyOfAConfigIsTheKeyOfASessionMadeWithIt(t *testing.T) {
	s, _ := newStore()
	cfg := &rest.Config{Host: "https://api.a:6443", BearerToken: "tok"}
	cfg.CAData = []byte("ca-a")
	sess := s.Create(user(), "a", cfg)
	if session.ClusterKeyOf(cfg) != sess.ClusterKey() {
		t.Fatalf("keys differ: %q and %q", session.ClusterKeyOf(cfg), sess.ClusterKey())
	}
	other := &rest.Config{Host: "https://api.a:6443"}
	other.CAData = []byte("ca-b")
	if session.ClusterKeyOf(other) == sess.ClusterKey() {
		t.Fatal("the same address under another CA must be another cluster")
	}
}

func TestTheStoreCountsLiveSessionsOfOneCluster(t *testing.T) {
	s, c := newStore()
	s.Create(user(), "a", &rest.Config{})
	s.Create(user(), "a", &rest.Config{})
	b := s.Create(user(), "b", &rest.Config{})
	if s.LenFor("a") != 2 || s.LenFor("b") != 1 || s.LenFor("c") != 0 {
		t.Fatalf("counts a=%d b=%d c=%d", s.LenFor("a"), s.LenFor("b"), s.LenFor("c"))
	}
	s.Delete(b.ID)
	if s.LenFor("b") != 0 {
		t.Fatal("a deleted session is still counted")
	}
	c.Advance(session.AbsoluteTimeout)
	if s.LenFor("a") != 0 {
		t.Fatal("an expired session is still counted")
	}
}

func TestReplacingASessionIsOneStepThatNeverLeavesTheUserWithNone(t *testing.T) {
	s, _ := newStore()
	prev := s.Create(user(), "a", &rest.Config{})
	s.Create(user(), "a", &rest.Config{})
	// At the cluster's cap the replacement is allowed, because it takes the old one's place.
	next, ok := s.Replace(prev, 0, 2, user(), "a", &rest.Config{}, false)
	if !ok || next == nil {
		t.Fatal("replacing at the cap was refused")
	}
	if _, found := s.Get(prev.ID); found {
		t.Error("the old session is still live")
	}
	if s.LenFor("a") != 2 {
		t.Errorf("%d sessions of a, want 2", s.LenFor("a"))
	}
	// When the replacement is refused, the old session is left alone.
	third := s.Create(user(), "b", &rest.Config{})
	if _, ok := s.Replace(third, 3, 0, user(), "b", &rest.Config{}, false); !ok {
		t.Fatal("a replacement that keeps the count was refused")
	}
	gone := s.Create(user(), "c", &rest.Config{})
	s.Delete(gone.ID)
	if _, ok := s.Replace(gone, 3, 0, user(), "c", &rest.Config{}, false); ok {
		t.Error("a replacement for a session that is already gone must count as a new one, and the store is full")
	}
}
