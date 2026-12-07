package session_test

import (
	"testing"
	"time"

	"k8s.io/client-go/rest"

	"github.com/neil1taylor/virtlens/internal/session"
)

func TestCredentialsAreACopyThatSurvivesTheSessionEnding(t *testing.T) {
	s, _ := newStore()
	cfg := &rest.Config{Host: "https://api.a:6443", BearerToken: "tok-a", TLSClientConfig: rest.TLSClientConfig{KeyData: []byte("key"), CAData: []byte("ca")}}
	sess := s.Create(user(), "a", cfg)
	held, ok := sess.Credentials()
	if !ok {
		t.Fatal("a live session gave no credentials")
	}
	s.Delete(sess.ID)
	if held.BearerToken != "tok-a" || string(held.KeyData) != "key" || string(held.CAData) != "ca" {
		t.Fatalf("ending the session changed credentials a request already holds: %+v", held)
	}
	if cfg.BearerToken != "" || len(cfg.KeyData) != 0 {
		t.Fatal("the session's own credentials were not wiped")
	}
}

func TestAnEndedSessionGivesNoCredentials(t *testing.T) {
	s, _ := newStore()
	sess := s.Create(user(), "a", &rest.Config{BearerToken: "tok"})
	s.Delete(sess.ID)
	if cfg, ok := sess.Credentials(); ok || cfg != nil {
		t.Fatalf("got credentials from an ended session: %+v", cfg)
	}
}

func TestDoneClosesWhenTheSessionIsDeletedOrExpires(t *testing.T) {
	s, c := newStore()
	deleted := s.Create(user(), "a", &rest.Config{})
	expired := s.Create(user(), "a", &rest.Config{})
	select {
	case <-deleted.Done():
		t.Fatal("Done closed while the session was live")
	default:
	}
	s.Delete(deleted.ID)
	c.Advance(session.IdleTimeout + time.Minute)
	s.Sweep()
	for name, sess := range map[string]*session.Session{"deleted": deleted, "expired": expired} {
		select {
		case <-sess.Done():
		default:
			t.Errorf("%s: Done is still open", name)
		}
	}
}

func TestAPermanentSessionNeverEnds(t *testing.T) {
	perm := session.Permanent(user(), "c", &rest.Config{BearerToken: "own"})
	select {
	case <-perm.Done():
		t.Fatal("a permanent session ended")
	default:
	}
	if cfg, ok := perm.Credentials(); !ok || cfg.BearerToken != "own" {
		t.Fatal("a permanent session gave no credentials")
	}
	if perm.CSRFToken == "" {
		t.Fatal("a permanent session has no CSRF token for the routes that change state")
	}
}

func TestTheFullReadFlagAndWhenItWasCheckedAreKept(t *testing.T) {
	s, c := newStore()
	sess, _ := s.CreateAs(0, user(), "a", &rest.Config{}, true)
	if !sess.FullRead() || !sess.FullReadCheckedAt().Equal(c.Now()) {
		t.Fatalf("full-read %v checked %v", sess.FullRead(), sess.FullReadCheckedAt())
	}
	c.Advance(time.Minute)
	sess.SetFullRead(false, c.Now())
	if sess.FullRead() || !sess.FullReadCheckedAt().Equal(c.Now()) {
		t.Fatalf("after demotion: %v %v", sess.FullRead(), sess.FullReadCheckedAt())
	}
	if s.Create(user(), "a", &rest.Config{}).FullRead() {
		t.Fatal("a session made without a check is full-read")
	}
}

func TestSessionsOfTheSameClusterShareAKeyAndOthersDoNot(t *testing.T) {
	s, _ := newStore()
	mk := func(host string, ca string) string {
		return s.Create(user(), "x", &rest.Config{Host: host, TLSClientConfig: rest.TLSClientConfig{CAData: []byte(ca)}}).ClusterKey()
	}
	first, again := mk("https://api.a:6443", "ca1"), mk("https://api.a:6443", "ca1")
	if first != again {
		t.Error("same address and CA gave different keys")
	}
	if mk("https://api.a:6443", "ca1") == mk("https://api.b:6443", "ca1") {
		t.Error("different addresses share a key")
	}
	if mk("https://api.a:6443", "ca1") == mk("https://api.a:6443", "ca2") {
		t.Error("the same address with a different trust root shares a key")
	}
}
