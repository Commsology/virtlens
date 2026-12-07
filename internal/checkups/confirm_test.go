package checkups_test

import (
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/checkups"
)

func TestAConfirmationBelongsToOneUserOneClusterAndOneRequestAndWorksOnce(t *testing.T) {
	clock := &fakeClock{now: now}
	s := checkups.NewConfirmations(clock.Now)
	req := fullLatency()
	tok := s.Issue("alice", "cluster-1", req)
	if tok == "" {
		t.Fatal("no token")
	}
	other := fullLatency()
	other.Namespace = "team-b"
	for name, tc := range map[string]struct {
		user, cluster string
		req           checkups.Request
		token         string
	}{
		"another user":      {"bob", "cluster-1", req, tok},
		"another cluster":   {"alice", "cluster-2", req, tok},
		"another namespace": {"alice", "cluster-1", other, tok},
		"a changed request": {"alice", "cluster-1", func() checkups.Request { r := req; r.SampleDurationSeconds++; return r }(), tok},
		"a made-up token":   {"alice", "cluster-1", req, "AAAA"},
		"an empty token":    {"alice", "cluster-1", req, ""},
		"a cut token":       {"alice", "cluster-1", req, tok[:len(tok)-2]},
	} {
		if err := s.Redeem(tc.token, tc.user, tc.cluster, tc.req); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if err := s.Redeem(tok, "alice", "cluster-1", req); err != nil {
		t.Fatalf("the right redemption: %v", err)
	}
	if err := s.Redeem(tok, "alice", "cluster-1", req); err == nil {
		t.Error("a confirmation worked twice")
	}
}

func TestAConfirmationExpiresAfterFiveMinutesAndAnotherServerDoesNotKnowIt(t *testing.T) {
	clock := &fakeClock{now: now}
	s := checkups.NewConfirmations(clock.Now)
	req := fullLatency()
	tok := s.Issue("alice", "c", req)
	clock.now = now.Add(5*time.Minute + time.Second)
	if err := s.Redeem(tok, "alice", "c", req); err == nil {
		t.Error("an expired confirmation was accepted")
	}
	fresh := s.Issue("alice", "c", req)
	clock.now = now.Add(5*time.Minute + 3*time.Second + 4*time.Minute)
	if err := s.Redeem(fresh, "alice", "c", req); err != nil {
		t.Errorf("within five minutes: %v", err)
	}
	if err := checkups.NewConfirmations(clock.Now).Redeem(s.Issue("alice", "c", req), "alice", "c", req); err == nil {
		t.Error("a token of another server's secret was accepted")
	}
}

type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }
