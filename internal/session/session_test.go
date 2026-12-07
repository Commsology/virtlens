package session_test

import (
	"strings"
	"testing"
	"time"

	"k8s.io/client-go/rest"

	"github.com/neil1taylor/virtlens/internal/session"
)

type clock struct{ now time.Time }

func (c *clock) Now() time.Time          { return c.now }
func (c *clock) Advance(d time.Duration) { c.now = c.now.Add(d) }

func newStore() (*session.Store, *clock) {
	c := &clock{now: time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC)}
	return session.NewStore(c.Now), c
}

func user() session.User {
	return session.User{Name: "alice@example.com", Groups: []string{"system:authenticated"}}
}

func TestACreatedSessionCanBeFoundByItsID(t *testing.T) {
	s, _ := newStore()
	created := s.Create(user(), "prod", &rest.Config{BearerToken: "tok"})
	got, ok := s.Get(created.ID)
	if !ok || got.User.Name != "alice@example.com" || got.Cluster != "prod" {
		t.Fatalf("got %+v ok=%v", got, ok)
	}
}

func TestSessionIDsAreLongAndDifferent(t *testing.T) {
	s, _ := newStore()
	seen := map[string]bool{}
	for range 50 {
		id := s.Create(user(), "c", &rest.Config{}).ID
		if len(id) < 43 { // 32 random bytes in base64url
			t.Fatalf("id %q is too short", id)
		}
		if seen[id] {
			t.Fatalf("id %q repeated", id)
		}
		seen[id] = true
	}
}

func TestEachSessionHasItsOwnCSRFToken(t *testing.T) {
	s, _ := newStore()
	a := s.Create(user(), "c", &rest.Config{})
	b := s.Create(user(), "c", &rest.Config{})
	if len(a.CSRFToken) < 43 || a.CSRFToken == b.CSRFToken || a.CSRFToken == a.ID {
		t.Fatalf("csrf tokens %q %q", a.CSRFToken, b.CSRFToken)
	}
}

func TestASessionEndsAfterAnHourWithoutUse(t *testing.T) {
	s, c := newStore()
	id := s.Create(user(), "c", &rest.Config{}).ID
	c.Advance(session.IdleTimeout - time.Second)
	if _, ok := s.Get(id); !ok {
		t.Fatal("ended before an hour of silence")
	}
	c.Advance(session.IdleTimeout + time.Second)
	if _, ok := s.Get(id); ok {
		t.Fatal("still alive after an hour of silence")
	}
}

func TestUseKeepsASessionAliveButNotPastEightHours(t *testing.T) {
	s, c := newStore()
	id := s.Create(user(), "c", &rest.Config{}).ID
	for range 7 { // every 59 minutes for 6 h 53 min
		c.Advance(59 * time.Minute)
		if _, ok := s.Get(id); !ok {
			t.Fatalf("ended early at %s", c.Now())
		}
	}
	c.Advance(59 * time.Minute) // 7 h 52 min
	if _, ok := s.Get(id); !ok {
		t.Fatal("ended before 8 hours")
	}
	c.Advance(10 * time.Minute) // 8 h 02 min, used 10 minutes ago
	if _, ok := s.Get(id); ok {
		t.Fatal("still alive after 8 hours")
	}
}

func TestLogoutDropsTheTokenFromMemory(t *testing.T) {
	s, _ := newStore()
	cfg := &rest.Config{BearerToken: "secret-token", TLSClientConfig: rest.TLSClientConfig{KeyData: []byte("key")}}
	created := s.Create(user(), "c", cfg)
	s.Delete(created.ID)
	if _, ok := s.Get(created.ID); ok {
		t.Fatal("session still found after logout")
	}
	if cfg.BearerToken != "" || len(cfg.KeyData) != 0 {
		t.Fatalf("credentials still held: %+v", cfg)
	}
}

func TestAnExpiredSessionIsWipedEvenIfNobodyAsksForIt(t *testing.T) {
	s, c := newStore()
	cfg := &rest.Config{BearerToken: "secret-token"}
	s.Create(user(), "c", cfg)
	c.Advance(session.IdleTimeout + time.Minute)
	s.Sweep()
	if cfg.BearerToken != "" {
		t.Fatal("expired session still holds its token")
	}
	if s.Len() != 0 {
		t.Fatalf("%d sessions left", s.Len())
	}
}

func TestUnknownIDsAreNotFound(t *testing.T) {
	s, _ := newStore()
	for _, id := range []string{"", "nope", strings.Repeat("a", 43)} {
		if _, ok := s.Get(id); ok {
			t.Errorf("found %q", id)
		}
	}
}

func TestAPermanentSessionIsNeverSweptOrWiped(t *testing.T) {
	s, c := newStore()
	cfg := &rest.Config{BearerToken: "own-token"}
	perm := session.Permanent(user(), "c", cfg)
	c.Advance(100 * time.Hour)
	s.Sweep()
	if cfg.BearerToken != "own-token" || perm.User.Name != "alice@example.com" || s.Len() != 0 {
		t.Fatalf("%+v", cfg)
	}
}

func TestTheStoreRefusesANewSessionAtItsCapAfterSweepingTheExpiredOnes(t *testing.T) {
	s, c := newStore()
	if _, ok := s.CreateIfRoom(2, user(), "c", &rest.Config{}); !ok {
		t.Fatal("refused with room")
	}
	if _, ok := s.CreateIfRoom(2, user(), "c", &rest.Config{}); !ok {
		t.Fatal("refused with room")
	}
	if _, ok := s.CreateIfRoom(2, user(), "c", &rest.Config{}); ok {
		t.Fatal("accepted past the cap")
	}
	c.Advance(session.IdleTimeout + time.Minute)
	if _, ok := s.CreateIfRoom(2, user(), "c", &rest.Config{}); !ok {
		t.Fatal("expired sessions still count")
	}
}
