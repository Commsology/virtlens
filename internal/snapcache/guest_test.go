package snapcache_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"k8s.io/client-go/rest"

	"github.com/neil1taylor/virtlens/internal/guest"
	"github.com/neil1taylor/virtlens/internal/snapcache"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// agentReader returns a snapshot of three instances: two with a connected agent, one without.
type agentReader struct{ fakeReader }

func vmiObj(name string, agent bool) snapshot.Object {
	status := "False"
	if agent {
		status = "True"
	}
	return snapshot.Object{"metadata": map[string]any{"name": name, "namespace": "team"},
		"status": map[string]any{"conditions": []any{map[string]any{"type": "AgentConnected", "status": status}}}}
}

func (r *agentReader) Collect(ctx context.Context, cfg *rest.Config, fullRead bool) (*snapshot.Snapshot, error) {
	s, err := r.fakeReader.Collect(ctx, cfg, fullRead)
	if err != nil {
		return nil, err
	}
	s.Objects[snapshot.ResVMIs] = []snapshot.Object{vmiObj("a", true), vmiObj("b", true), vmiObj("c", false)}
	return s, nil
}

// fakeGuest answers a read by token: a token in refused gets a refusal.
type fakeGuest struct {
	mu        sync.Mutex
	calls     []string // "token ns/name parts"
	refused   map[string]bool
	gate      chan struct{}
	fleetGate chan struct{} // holds only the reads of file systems alone, which are the fleet's
	n         atomic.Int64
	err       error
}

func (f *fakeGuest) Read(ctx context.Context, cfg *rest.Config, ns, name string, parts guest.Part) (*guest.VM, error) {
	f.n.Add(1)
	f.mu.Lock()
	f.calls = append(f.calls, cfg.BearerToken+" "+ns+"/"+name+" "+string(rune('0'+parts)))
	gate, refused, err := f.gate, f.refused[cfg.BearerToken], f.err
	if parts == guest.FileSystems && f.fleetGate != nil {
		gate = f.fleetGate
	}
	f.mu.Unlock()
	if gate != nil {
		select {
		case <-gate:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if err != nil {
		return nil, err
	}
	vm := &guest.VM{}
	fs := guest.FileSystem{Disk: "vda1", MountPoint: "/", Type: "xfs"}
	if parts&guest.FileSystems != 0 {
		if refused {
			vm.FileSystems = &guest.Read[[]guest.FileSystem]{State: guest.Refused, Reason: "your rights do not allow it"}
		} else {
			vm.FileSystems = &guest.Read[[]guest.FileSystem]{State: guest.OK, Value: []guest.FileSystem{fs}}
		}
	}
	if parts&guest.Users != 0 {
		vm.Users = &guest.Read[[]guest.User]{State: guest.OK, Value: []guest.User{{Name: "root"}}}
	}
	if parts&guest.OSInfo != 0 {
		vm.Info = &guest.Read[guest.Info]{State: guest.OK, Value: guest.Info{Hostname: name}}
	}
	return vm, nil
}

func (f *fakeGuest) seen() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

func guestEnv(t *testing.T, fg *fakeGuest, tune ...func(*snapcache.Options)) *env {
	t.Helper()
	return newEnv(t, func(o *snapcache.Options) {
		o.Reader = &agentReader{}
		o.Guest = fg
		for _, f := range tune {
			f(o)
		}
	})
}

func TestAnOrdinarySnapshotNeverStartsAGuestRead(t *testing.T) {
	fg := &fakeGuest{}
	e := guestEnv(t, fg)
	a := e.signIn("https://api.a:6443", "tok-1", false)
	snap, err := e.cache.Snapshot(context.Background(), a)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	if fg.n.Load() != 0 || snap.Guest != nil {
		t.Fatalf("%d guest reads, guest %+v", fg.n.Load(), snap.Guest)
	}
}

func TestAGuestRequestNeverWaitsAndReadsOnlyFileSystemsOfConnectedAgentsWithTheUsersToken(t *testing.T) {
	fg := &fakeGuest{gate: make(chan struct{})}
	e := guestEnv(t, fg)
	a := e.signIn("https://api.a:6443", "tok-1", false)
	start := time.Now()
	snap, err := e.cache.SnapshotWithGuest(context.Background(), a)
	if err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > time.Second {
		t.Fatal("the request waited for the guest reads")
	}
	if snap.Guest == nil || !snap.Guest.Loading {
		t.Fatalf("with the reads running the snapshot should say the guest is loading: %+v", snap.Guest)
	}
	close(fg.gate)
	eventually(t, "the guest set", func() bool {
		s, _ := e.cache.SnapshotWithGuest(context.Background(), a)
		return s.Guest != nil && !s.Guest.Loading && s.Guest.Of("team", "a") != nil && s.Guest.Of("team", "b") != nil
	})
	s, _ := e.cache.SnapshotWithGuest(context.Background(), a)
	if vm := s.Guest.Of("team", "a"); vm.FileSystems == nil || vm.FileSystems.State != guest.OK || vm.Users != nil || vm.Info != nil {
		t.Errorf("a = %+v: only the file systems are read for the table", vm)
	}
	if s.Guest.Of("team", "c") != nil {
		t.Error("an instance with no connected agent must not be read")
	}
	for _, call := range fg.seen() {
		if call != "tok-1 team/a "+string(rune('0'+guest.FileSystems)) && call != "tok-1 team/b "+string(rune('0'+guest.FileSystems)) {
			t.Errorf("unexpected read %q", call)
		}
	}
}

func TestTheGuestSetIsReadOnceWhileFreshAndAgainAfterItsTimeToLive(t *testing.T) {
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	clock := func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	fg := &fakeGuest{}
	e := guestEnv(t, fg, func(o *snapcache.Options) { o.GuestTTL = time.Hour; o.Now = clock })
	a := e.signIn("https://api.a:6443", "tok-1", false)
	_, _ = e.cache.SnapshotWithGuest(context.Background(), a)
	eventually(t, "the first read of both VMs", func() bool { return fg.n.Load() == 2 })
	for range 5 {
		_, _ = e.cache.SnapshotWithGuest(context.Background(), a)
	}
	time.Sleep(50 * time.Millisecond)
	if fg.n.Load() != 2 {
		t.Fatalf("%d reads while the set was fresh", fg.n.Load())
	}
	mu.Lock()
	now = now.Add(61 * time.Minute)
	mu.Unlock()
	snap, _ := e.cache.SnapshotWithGuest(context.Background(), a)
	if snap.Guest == nil || snap.Guest.Loading {
		t.Error("an old set stays on show while a new one is read, not replaced by 'loading'")
	}
	eventually(t, "the second read", func() bool { return fg.n.Load() == 4 })
}

func TestEachUsersGuestReadIsTheirOwnEvenOnASharedSnapshot(t *testing.T) {
	fg := &fakeGuest{refused: map[string]bool{"tok-2": true}}
	e := guestEnv(t, fg)
	a := e.signIn("https://api.a:6443", "tok-1", true)
	b := e.signIn("https://api.a:6443", "tok-2", true)
	_, _ = e.cache.SnapshotWithGuest(context.Background(), a)
	_, _ = e.cache.SnapshotWithGuest(context.Background(), b)
	eventually(t, "both users' sets", func() bool {
		sa, _ := e.cache.SnapshotWithGuest(context.Background(), a)
		sb, _ := e.cache.SnapshotWithGuest(context.Background(), b)
		return sa.Guest.Of("team", "a") != nil && sb.Guest.Of("team", "a") != nil
	})
	sa, _ := e.cache.SnapshotWithGuest(context.Background(), a)
	sb, _ := e.cache.SnapshotWithGuest(context.Background(), b)
	if sa.Guest.Of("team", "a").FileSystems.State != guest.OK {
		t.Error("the first user was refused")
	}
	if sb.Guest.Of("team", "a").FileSystems.State != guest.Refused {
		t.Error("the second user was shown the first user's answer, or their own refusal was lost")
	}
}

func TestAGuestReadThatHangsEndsAtItsDeadlineAndSaysEachVMWasNotRead(t *testing.T) {
	fg := &fakeGuest{gate: make(chan struct{})}
	e := guestEnv(t, fg, func(o *snapcache.Options) { o.GuestReadTimeout = 100 * time.Millisecond })
	a := e.signIn("https://api.a:6443", "tok-1", false)
	_, _ = e.cache.SnapshotWithGuest(context.Background(), a)
	eventually(t, "the deadline", func() bool {
		s, _ := e.cache.SnapshotWithGuest(context.Background(), a)
		vm := s.Guest.Of("team", "a")
		return s.Guest != nil && !s.Guest.Loading && vm != nil && vm.FileSystems.State == guest.Failed && vm.FileSystems.Reason != ""
	})
}

func TestACacheWithNoGuestReaderAttachesNothingAndSaysSo(t *testing.T) {
	e := newEnv(t, func(o *snapcache.Options) { o.Reader = &agentReader{} })
	a := e.signIn("https://api.a:6443", "tok-1", false)
	snap, err := e.cache.SnapshotWithGuest(context.Background(), a)
	if err != nil {
		t.Fatal(err)
	}
	if snap.Guest != nil {
		t.Errorf("guest = %+v, want nil: nothing was read", snap.Guest)
	}
	if _, supported, _ := e.cache.VMGuest(context.Background(), a, "team", "a"); supported {
		t.Error("VMGuest claims support with no reader")
	}
}

func TestAVMPageReadsAllThreePartsWithTheUsersTokenAndWaitsForThem(t *testing.T) {
	fg := &fakeGuest{}
	e := guestEnv(t, fg)
	a := e.signIn("https://api.a:6443", "tok-1", false)
	vm, supported, err := e.cache.VMGuest(context.Background(), a, "team", "a")
	if err != nil || !supported {
		t.Fatalf("supported %v, err %v", supported, err)
	}
	if vm.FileSystems == nil || vm.Users == nil || vm.Info == nil {
		t.Errorf("vm = %+v, want all three parts", vm)
	}
	want := "tok-1 team/a " + string(rune('0'+(guest.FileSystems|guest.Users|guest.OSInfo)))
	if got := fg.seen(); len(got) != 1 || got[0] != want {
		t.Errorf("reads = %v, want [%q]", got, want)
	}
}

func TestAVMPageReadThatCannotBeMadeIsAnError(t *testing.T) {
	fg := &fakeGuest{err: errors.New("bad name")}
	e := guestEnv(t, fg)
	a := e.signIn("https://api.a:6443", "tok-1", false)
	if _, _, err := e.cache.VMGuest(context.Background(), a, "team", "a"); err == nil {
		t.Error("want the reader's error")
	}
}

func TestAFleetReadThatHoldsEverySlotDoesNotStarveAVMPage(t *testing.T) {
	fg := &fakeGuest{fleetGate: make(chan struct{})}
	e := guestEnv(t, fg, func(o *snapcache.Options) { o.GuestConcurrency = 1; o.MetricsTimeout = 300 * time.Millisecond })
	a := e.signIn("https://api.a:6443", "tok-1", false)
	_, _ = e.cache.SnapshotWithGuest(context.Background(), a)
	eventually(t, "the fleet read to hold its slot", func() bool { return fg.n.Load() >= 1 })
	vm, supported, err := e.cache.VMGuest(context.Background(), a, "team", "a")
	if err != nil || !supported || vm == nil || vm.Info == nil {
		t.Fatalf("the VM page was blocked by the fleet read: vm %+v supported %v err %v", vm, supported, err)
	}
	close(fg.fleetGate)
}

// oddReader has instances whose agent condition is not True: Unknown, absent beside another True condition.
type oddReader struct{ fakeReader }

func (r *oddReader) Collect(ctx context.Context, cfg *rest.Config, fullRead bool) (*snapshot.Snapshot, error) {
	s, err := r.fakeReader.Collect(ctx, cfg, fullRead)
	if err != nil {
		return nil, err
	}
	cond := func(typ, status string) []any { return []any{map[string]any{"type": typ, "status": status}} }
	mk := func(name string, c []any) snapshot.Object {
		return snapshot.Object{"metadata": map[string]any{"name": name, "namespace": "team"}, "status": map[string]any{"conditions": c}}
	}
	s.Objects[snapshot.ResVMIs] = []snapshot.Object{
		mk("unknown", cond("AgentConnected", "Unknown")), mk("ready-only", cond("Ready", "True")), mk("connected", cond("AgentConnected", "True")),
	}
	return s, nil
}

func TestOnlyAnAgentConnectedConditionThatIsTrueMakesAnInstanceReadable(t *testing.T) {
	fg := &fakeGuest{}
	e := newEnv(t, func(o *snapcache.Options) { o.Reader = &oddReader{}; o.Guest = fg })
	a := e.signIn("https://api.a:6443", "tok-1", false)
	_, _ = e.cache.SnapshotWithGuest(context.Background(), a)
	eventually(t, "the read", func() bool {
		s, _ := e.cache.SnapshotWithGuest(context.Background(), a)
		return s.Guest.Of("team", "connected") != nil
	})
	s, _ := e.cache.SnapshotWithGuest(context.Background(), a)
	if s.Guest.Of("team", "unknown") != nil || s.Guest.Of("team", "ready-only") != nil {
		t.Errorf("an instance whose AgentConnected is not True was read: %v", s.Guest.VMs)
	}
	if len(fg.seen()) != 1 {
		t.Errorf("reads %v, want only the connected one", fg.seen())
	}
}

func TestAFailedGuestReadIsMadeAgainAfterAMinuteNotAfterTheLongTimeToLive(t *testing.T) {
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	clock := func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	fg := &fakeGuest{err: errors.New("agent timed out")}
	e := guestEnv(t, fg, func(o *snapcache.Options) { o.GuestTTL = time.Hour; o.Now = clock })
	a := e.signIn("https://api.a:6443", "tok-1", false)
	_, _ = e.cache.SnapshotWithGuest(context.Background(), a)
	eventually(t, "the first read of both VMs", func() bool { return fg.n.Load() == 2 })
	time.Sleep(50 * time.Millisecond)
	mu.Lock()
	now = now.Add(30 * time.Second)
	mu.Unlock()
	_, _ = e.cache.SnapshotWithGuest(context.Background(), a)
	time.Sleep(50 * time.Millisecond)
	if fg.n.Load() != 2 {
		t.Fatalf("%d reads 30 s after a failure, want no new one yet", fg.n.Load())
	}
	mu.Lock()
	now = now.Add(31 * time.Second)
	mu.Unlock()
	_, _ = e.cache.SnapshotWithGuest(context.Background(), a)
	eventually(t, "the retry", func() bool { return fg.n.Load() == 4 })
}
