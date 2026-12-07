package snapcache_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math"
	"runtime"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"k8s.io/client-go/rest"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/session"
	"github.com/neil1taylor/virtlens/internal/snapcache"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// estateReader reads a cluster the way the collector does: every call decodes the objects again from JSON, so no two
// users' snapshots share any memory unless the cache makes them. A user whose token is in own is shown only the
// namespaces listed for it.
type estateReader struct {
	raw map[string][]rawObject
	own map[string][]string
	mu  sync.Mutex
}

type rawObject struct {
	ns   string
	json []byte
}

func newEstateReader(t testing.TB, vms int) *estateReader {
	t.Helper()
	r := &estateReader{raw: map[string][]rawObject{}, own: map[string][]string{}}
	for _, l := range demo.BundleWithVMs(1, vms).Lists {
		for _, o := range l.Items {
			b, err := json.Marshal(o)
			if err != nil {
				t.Fatal(err)
			}
			r.raw[l.ID()] = append(r.raw[l.ID()], rawObject{ns: o.Str("metadata", "namespace"), json: b})
		}
	}
	return r
}

func (r *estateReader) Collect(_ context.Context, cfg *rest.Config, fullRead bool) (*snapshot.Snapshot, error) {
	r.mu.Lock()
	only := r.own[cfg.BearerToken]
	r.mu.Unlock()
	allowed := func(ns string) bool {
		if len(only) == 0 {
			return true
		}
		for _, o := range only {
			if o == ns {
				return true
			}
		}
		return false
	}
	// Pages of 500 objects, each shared with what the read holds already, as the collector does.
	const page = 500
	share := snapshot.NewSharer()
	s := &snapshot.Snapshot{TakenAt: time.Now(), Scope: snapshot.Scope{FullRead: fullRead}, Objects: map[string][]snapshot.Object{}}
	for id, list := range r.raw {
		var batch []snapshot.Object
		flush := func() {
			share.Share(batch)
			s.Objects[id] = append(s.Objects[id], batch...)
			batch = nil
		}
		for _, ro := range list {
			if !allowed(ro.ns) {
				continue
			}
			var o map[string]any
			if err := json.Unmarshal(ro.json, &o); err != nil {
				return nil, err
			}
			if batch = append(batch, snapshot.Object(o)); len(batch) == page {
				flush()
			}
		}
		flush()
	}
	return s, nil
}

func heapNow() int64 {
	runtime.GC()
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return int64(m.HeapAlloc)
}

const (
	// podSnapshotLimit is the chart's default maxSnapshotMemoryMiB for one cluster.
	podSnapshotLimit = 256 << 20
	// perUserBudget is the most heap one more user of the same 10 000-VM estate may add to the pod. It is the measured
	// cost with room above it, so that a change that makes users stop sharing what they read fails here.
	perUserBudget = 2 << 20
)

// A 10 000-VM estate is served to five people at once inside the default snapshot limit: the objects they read are
// equal, so the pod holds them once, and what one more person costs stays under a fixed budget.
func TestFivePeopleAreServedAnEstateOfTenThousandVMsInsideTheDefaultLimit(t *testing.T) {
	reader := newEstateReader(t, 10000)
	store := session.NewStore(time.Now)
	cache := snapcache.New(snapcache.Options{
		Reader: reader, Check: func(context.Context, *rest.Config) (bool, error) { return false, nil },
		Interval: time.Hour, Timeout: time.Minute, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Budget: snapcache.NewBudget(podSnapshotLimit),
	})
	t.Cleanup(cache.Close)

	base := heapNow()
	var heaps []int64
	var snaps []*snapshot.Snapshot
	for _, name := range []string{"alice", "bob", "carol", "dave", "erin"} {
		s, _ := store.CreateAs(0, session.User{Name: name}, "a", &rest.Config{Host: host, BearerToken: name}, false)
		began := time.Now()
		snap, err := cache.Snapshot(context.Background(), s)
		t.Logf("%s: read and share took %s", name, time.Since(began).Round(time.Millisecond))
		if errors.Is(err, snapcache.ErrBusy) {
			t.Fatalf("%s was told the pod is busy; the estate must be served to five people at once", name)
		}
		if err != nil {
			t.Fatal(err)
		}
		snaps = append(snaps, snap)
		heaps = append(heaps, heapNow()-base)
	}
	if n := len(snaps[4].Objects[snapshot.ResVMs]); n != 10000 {
		t.Fatalf("the fifth person sees %d VMs, not all 10000", n)
	}
	for i, h := range heaps {
		t.Logf("%d people: heap %d MiB", i+1, h>>20)
	}
	if m := cache.Memory(); !m.Known || m.Bytes > podSnapshotLimit || m.Snapshots != 5 {
		t.Errorf("the estimate for five people must be inside the limit of %d MiB: %+v", podSnapshotLimit>>20, m)
	} else {
		t.Logf("estimate for five people: %d MiB", m.Bytes>>20)
	}
	if m := cache.Memory(); m.Known {
		off := math.Abs(float64(m.Bytes)-float64(heaps[4])) / float64(heaps[4]) * 100
		if off > snapshot.ApproxBytesErrorPercent {
			t.Errorf("the estimate %d MiB is %.0f%% from the heap of %d MiB, past the documented bound of %d%%", m.Bytes>>20, off, heaps[4]>>20, snapshot.ApproxBytesErrorPercent)
		}
	}
	if heaps[4] > podSnapshotLimit {
		t.Errorf("five people hold %d MiB of heap, over the limit of %d MiB", heaps[4]>>20, podSnapshotLimit>>20)
	}
	for i := 1; i < len(heaps); i++ {
		if add := heaps[i] - heaps[i-1]; add > perUserBudget {
			t.Errorf("person %d added %d MiB of heap, over the budget of %d MiB", i+1, add>>20, perUserBudget>>20)
		}
	}
}

// People who may read different namespaces each hold what they read and nothing of anyone else's, whatever the cache
// shares between them.
func TestSharingNeverGivesAPersonAnObjectTheirOwnReadDidNotReturn(t *testing.T) {
	reader := newEstateReader(t, 400)
	reader.own["alice"] = []string{"ns-00", "ns-01"}
	reader.own["bob"] = []string{"ns-01", "ns-02"}
	store := session.NewStore(time.Now)
	cache := snapcache.New(snapcache.Options{
		Reader: reader, Check: func(context.Context, *rest.Config) (bool, error) { return false, nil },
		Interval: time.Hour, Timeout: time.Minute, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	t.Cleanup(cache.Close)
	read := func(name string) *snapshot.Snapshot {
		s, _ := store.CreateAs(0, session.User{Name: name}, "a", &rest.Config{Host: host, BearerToken: name}, false)
		snap, err := cache.Snapshot(context.Background(), s)
		if err != nil {
			t.Fatal(err)
		}
		return snap
	}
	alice, bob := read("alice"), read("bob")
	for who, snap := range map[string]*snapshot.Snapshot{"alice": alice, "bob": bob} {
		for id, list := range snap.Objects {
			for _, o := range list {
				ns := o.Str("metadata", "namespace")
				ok := ns == "ns-01" || (who == "alice" && ns == "ns-00") || (who == "bob" && ns == "ns-02") || ns == ""
				if !ok {
					t.Errorf("%s holds %s in namespace %q, which they did not read", who, id, ns)
				}
			}
		}
	}
	if len(alice.Objects[snapshot.ResVMs]) == 0 || len(bob.Objects[snapshot.ResVMs]) == 0 {
		t.Fatal("both people should hold VMs")
	}
}

// Room projects a new person's snapshot as the largest held, less what the people held already hold in common, so
// that sign-in is not refused for memory that the new person would share.
func TestRoomCountsWhatPeopleHoldInCommonOnce(t *testing.T) {
	reader := newEstateReader(t, 400)
	store := session.NewStore(time.Now)
	cache := snapcache.New(snapcache.Options{
		Reader: reader, Check: func(context.Context, *rest.Config) (bool, error) { return false, nil },
		Interval: time.Hour, Timeout: time.Minute, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	t.Cleanup(cache.Close)
	for _, name := range []string{"alice", "bob"} {
		s, _ := store.CreateAs(0, session.User{Name: name}, "a", &rest.Config{Host: host, BearerToken: name}, false)
		if _, err := cache.Snapshot(context.Background(), s); err != nil {
			t.Fatal(err)
		}
	}
	held := cache.Memory()
	if held.Snapshots != 2 {
		t.Fatalf("%+v", held)
	}
	cfg := &rest.Config{Host: host, BearerToken: "carol"}
	if got := cache.Room(held.Bytes*18/10, cfg, nil, false); got != snapcache.Fits {
		t.Errorf("two people who hold the same objects cost one snapshot, so a third fits in 1.8 of them: %v", got)
	}
	if got := cache.Room(held.Bytes, cfg, nil, false); got != snapcache.Over {
		t.Errorf("a limit equal to what is held leaves no room for a third: %v", got)
	}
}

// The people of a pod that has just started all sign in together. At most four reads run at once, each holding what it
// has read until it is shared, so the highest heap during those reads is what sizes the pod. The collector's own soft
// limit (the chart's goMemLimit) is set, as it is in the pod.
func TestFivePeopleSigningInTogetherAreAllServedAndTheHeapStaysUnderTheSoftLimit(t *testing.T) {
	const softLimit = 1100 << 20 // chart: goMemLimit, 1100MiB
	reader := newEstateReader(t, 10000)
	store := session.NewStore(time.Now)
	cache := snapcache.New(snapcache.Options{
		Reader: reader, Check: func(context.Context, *rest.Config) (bool, error) { return false, nil },
		Interval: time.Hour, Timeout: time.Minute, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Budget: snapcache.NewBudget(podSnapshotLimit), MaxRefreshes: 4,
	})
	t.Cleanup(cache.Close)
	base := heapNow()
	var peak atomic.Int64
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-stop:
				return
			case <-time.After(5 * time.Millisecond):
			}
			var m runtime.MemStats
			runtime.ReadMemStats(&m)
			if h := int64(m.HeapAlloc); h > peak.Load() {
				peak.Store(h)
			}
		}
	}()
	// The collector runs often enough that the heap in use is close to what is live, so the peak is a measure of the
	// live data of the reads and not of garbage waiting to be collected.
	defer debug.SetGCPercent(debug.SetGCPercent(10))
	var wg sync.WaitGroup
	errs := make([]error, 5)
	for i, name := range []string{"alice", "bob", "carol", "dave", "erin"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s, _ := store.CreateAs(0, session.User{Name: name}, "a", &rest.Config{Host: host, BearerToken: name}, false)
			_, errs[i] = cache.Snapshot(context.Background(), s)
		}()
	}
	wg.Wait()
	close(stop)
	<-done
	for i, err := range errs {
		if err != nil {
			t.Errorf("person %d: %v", i+1, err)
		}
	}
	t.Logf("highest heap during the reads: %d MiB above the start; held after: %d MiB", (peak.Load()-base)>>20, (heapNow()-base)>>20)
	if peak.Load()-base > softLimit {
		t.Errorf("the heap reached %d MiB during the reads, past the soft limit of %d MiB", (peak.Load()-base)>>20, softLimit>>20)
	}
}
