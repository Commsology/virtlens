package snapcache_test

import (
	"context"
	"encoding/pem"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"k8s.io/client-go/rest"

	"github.com/neil1taylor/virtlens/internal/access"
	"github.com/neil1taylor/virtlens/internal/collector"
	"github.com/neil1taylor/virtlens/internal/session"
	"github.com/neil1taylor/virtlens/internal/snapcache"
	"github.com/neil1taylor/virtlens/internal/testcluster"
)

func realEnv(t *testing.T, delay time.Duration) (*snapcache.Cache, *testcluster.Cluster, *session.Store, func(token string, fullRead bool) *session.Session) {
	t.Helper()
	c := testcluster.New(t)
	c.AddUser("tok-a", testcluster.User{Name: "a", All: true})
	c.AddUser("tok-b", testcluster.User{Name: "b", All: true})
	c.AddUser("tok-l", testcluster.User{Name: "l", Namespaces: []string{"ns1"}, ListNamespaces: true})
	c.AddVM("ns1", "one", "node-1")
	c.AddVM("ns2", "two", "node-2")
	c.SetDelay(delay)
	cache := snapcache.New(snapcache.Options{
		Reader: collector.New(collector.Options{}), Interval: time.Hour, Timeout: 10 * time.Second,
		Check:  func(context.Context, *rest.Config) (bool, error) { return true, nil },
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	t.Cleanup(cache.Close)
	store := session.NewStore(time.Now)
	ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: c.Certificate().Raw})
	signIn := func(token string, fullRead bool) *session.Session {
		cfg, name, err := access.TokenConfig(c.URL, token, ca)
		if err != nil {
			t.Fatal(err)
		}
		s, _ := store.CreateAs(0, session.User{Name: token}, name, cfg, fullRead)
		return s
	}
	return cache, c, store, signIn
}

// A logout or expiry wipes the session's credentials. A read that is running
// with them must not send half a token, must stop, and must not take another
// user's refresh down with it.
func TestLoggingOutTheSessionThatIsReadingNeitherBreaksTheOtherFullReadUserNorKeepsUsingItsToken(t *testing.T) {
	cache, c, store, signIn := realEnv(t, 300*time.Millisecond)
	a := signIn("tok-a", true)
	b := signIn("tok-b", true)

	firstLoad := make(chan error, 1)
	go func() { _, err := cache.Snapshot(context.Background(), a); firstLoad <- err }()
	eventually(t, "the read with a's token to be in flight", func() bool { return c.Lists("virtualmachines") >= 1 })

	joined := make(chan error, 1)
	go func() { joined <- cache.Refresh(context.Background(), b) }()
	time.Sleep(20 * time.Millisecond)
	loggedOut := time.Now()
	store.Delete(a.ID)

	select {
	case err := <-joined:
		if err != nil {
			t.Fatalf("b's refresh failed because a signed out: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("b's refresh never returned")
	}
	t.Logf("the session that signed out saw: %v", <-firstLoad)
	snap, err := cache.Snapshot(context.Background(), b)
	if err != nil || len(snap.VMs()) != 2 || len(snap.VMIs()) != 2 {
		t.Fatalf("b was not given the whole cluster: %v", err)
	}
	var usedB bool
	for _, call := range c.Calls() {
		if call.Token == "" {
			t.Errorf("a request went out with no token (a half-wiped config): %s", call.Path)
		}
		if call.Token == "tok-a" && call.At.After(loggedOut.Add(25*time.Millisecond)) {
			t.Errorf("a's token was used %v after a signed out: %s", call.At.Sub(loggedOut), call.Path)
		}
		usedB = usedB || call.Token == "tok-b"
	}
	if !usedB {
		t.Fatal("the read was never redone with b's own credentials")
	}
}

func TestALimitedUsersReadNeverUsesTheirTokenAfterTheyLogOutAndStoresNothing(t *testing.T) {
	cache, c, store, signIn := realEnv(t, 300*time.Millisecond)
	l := signIn("tok-l", false)
	errc := make(chan error, 1)
	go func() { _, err := cache.Snapshot(context.Background(), l); errc <- err }()
	eventually(t, "the read to be in flight", func() bool { return c.Lists("virtualmachines") >= 1 })
	loggedOut := time.Now()
	store.Delete(l.ID)
	select {
	case err := <-errc:
		if err == nil {
			t.Fatal("a read for a session that ended returned data")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the read outlived its session")
	}
	time.Sleep(100 * time.Millisecond)
	for _, call := range c.Calls() {
		if call.Token == "" || (call.At.After(loggedOut.Add(25*time.Millisecond)) && strings.Contains(call.Path, "/virtualmachine")) {
			t.Errorf("late or tokenless call: %+v", call)
		}
	}
	if cache.Footprint().Snapshots != 0 {
		t.Fatal("a snapshot was kept for a session that ended")
	}
}

// Two full-read sessions mean one set of list calls, and a refresh pressed by
// both at once is still one set.
func TestTwoFullReadSessionsCauseOneSetOfListCallsPerRefresh(t *testing.T) {
	cache, c, _, signIn := realEnv(t, 100*time.Millisecond)
	a := signIn("tok-a", true)
	b := signIn("tok-b", true)
	for _, s := range []*session.Session{a, b} {
		if _, err := cache.Snapshot(context.Background(), s); err != nil {
			t.Fatal(err)
		}
	}
	if c.Lists("virtualmachines") != 1 || c.Lists("virtualmachineinstances") != 1 {
		t.Fatalf("first load: vms %d, vmis %d lists", c.Lists("virtualmachines"), c.Lists("virtualmachineinstances"))
	}
	errs := make(chan error, 2)
	for _, s := range []*session.Session{a, b} {
		go func() { errs <- cache.Refresh(context.Background(), s) }()
	}
	for range 2 {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	if c.Lists("virtualmachines") != 2 || c.Lists("virtualmachineinstances") != 2 {
		t.Fatalf("after one refresh by two users: vms %d, vmis %d lists, want 2 and 2", c.Lists("virtualmachines"), c.Lists("virtualmachineinstances"))
	}
}
