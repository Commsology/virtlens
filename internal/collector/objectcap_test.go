package collector_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"k8s.io/client-go/rest"

	"github.com/neil1taylor/virtlens/internal/collector"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// listing is a fake API server that serves virtual machines and, for each kind in more, a list of a given length.
// A length of -1 never ends: every page carries a continue token.
type listing struct {
	*httptest.Server
	mu     sync.Mutex
	served map[string]int // objects handed out, by resource
	pages  int
	// spec, when set, is put on every object as its spec: a fleet of VMs made from one template.
	spec map[string]any
}

func newListing(t *testing.T, lengths map[string]int) *listing {
	t.Helper()
	l := &listing{served: map[string]int{}}
	l.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		switch {
		case len(parts) == 3 && parts[0] == "apis" && parts[1] == "kubevirt.io":
			var res []map[string]any
			for name := range lengths {
				res = append(res, map[string]any{"name": name, "namespaced": true, "kind": "X", "verbs": []string{"list"}})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"kind": "APIResourceList", "apiVersion": "v1", "groupVersion": "kubevirt.io/v1", "resources": res})
		case len(parts) == 4 && parts[1] == "kubevirt.io" && lengths[parts[3]] != 0:
			resource := parts[3]
			limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
			start, _ := strconv.Atoi(r.URL.Query().Get("continue"))
			n := limit
			more := true
			if total := lengths[resource]; total > 0 && start+n >= total {
				n, more = total-start, false
			}
			items := make([]map[string]any, n)
			for i := range items {
				items[i] = map[string]any{"apiVersion": "kubevirt.io/v1", "kind": "X", "metadata": map[string]any{"name": fmt.Sprintf("%s-%d", resource, start+i), "namespace": "a"}}
				if l.spec != nil {
					items[i]["spec"] = l.spec
				}
			}
			l.mu.Lock()
			l.served[resource] += n
			l.pages++
			l.mu.Unlock()
			meta := map[string]any{}
			if more {
				meta["continue"] = strconv.Itoa(start + n)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"kind": "List", "apiVersion": "v1", "metadata": meta, "items": items})
		default:
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]any{"kind": "Status", "apiVersion": "v1", "status": "Failure", "reason": "NotFound", "code": 404})
		}
	}))
	t.Cleanup(l.Close)
	return l
}

func (l *listing) cfg() *rest.Config {
	return &rest.Config{Host: l.URL, BearerToken: "tok", TLSClientConfig: rest.TLSClientConfig{Insecure: true}}
}

func capOf(snap *snapshot.Snapshot, resource string) (snapshot.Refusal, bool) {
	for _, r := range snap.Scope.Refusals {
		if r.Resource == resource && (r.Capped > 0 || r.CappedMiB > 0) {
			return r, true
		}
	}
	return snapshot.Refusal{}, false
}

func TestAServerThatNeverEndsAListIsStoppedAtTheCapAndTheKindIsNotKnown(t *testing.T) {
	l := newListing(t, map[string]int{"virtualmachines": -1})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	c := collector.New(collector.Options{PageSize: 500, MaxObjectsPerKind: 1200, MaxObjects: 100000})
	snap, err := c.Collect(ctx, l.cfg(), true)
	if err != nil {
		t.Fatalf("a kind over the cap is not complete, it does not fail the read: %v", err)
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	if got := l.served["virtualmachines"]; got > 1200+500 {
		t.Errorf("the collector kept paging: %d objects served, the cap is 1200 and a page is 500", got)
	}
	if grown := int64(after.HeapAlloc) - int64(before.HeapAlloc); grown > 32<<20 {
		t.Errorf("the heap grew by %d MiB for a capped list", grown>>20)
	}
	r, ok := capOf(snap, snapshot.ResVMs)
	if !ok || r.Capped != 1200 || r.Namespace != "" || r.Verb != "list" || !strings.Contains(r.Why, "not complete: more than 1200 objects") || !strings.Contains(r.Role, "--max-objects-per-kind") {
		t.Fatalf("refusal %+v", r)
	}
	if !snap.Refused(snapshot.ResVMs) || len(snap.VMs()) != 0 {
		t.Errorf("a capped kind must read as not known, not as the objects up to the cap: refused=%v held=%d", snap.Refused(snapshot.ResVMs), len(snap.VMs()))
	}
}

func TestAListExactlyAtTheCapIsComplete(t *testing.T) {
	l := newListing(t, map[string]int{"virtualmachines": 1000})
	snap, err := collector.New(collector.Options{PageSize: 500, MaxObjectsPerKind: 1000}).Collect(context.Background(), l.cfg(), true)
	if err != nil {
		t.Fatal(err)
	}
	if _, capped := capOf(snap, snapshot.ResVMs); capped || len(snap.VMs()) != 1000 || snap.Refused(snapshot.ResVMs) {
		t.Errorf("1000 objects under a cap of 1000 are all there: capped=%v held=%d", capped, len(snap.VMs()))
	}
}

func TestOneObjectOverTheCapMakesTheKindNotComplete(t *testing.T) {
	l := newListing(t, map[string]int{"virtualmachines": 1001})
	snap, err := collector.New(collector.Options{PageSize: 500, MaxObjectsPerKind: 1000}).Collect(context.Background(), l.cfg(), true)
	if err != nil {
		t.Fatal(err)
	}
	if _, capped := capOf(snap, snapshot.ResVMs); !capped || len(snap.VMs()) != 0 {
		t.Errorf("capped=%v held=%d", capped, len(snap.VMs()))
	}
}

func TestAllKindsTogetherAreHeldToTheTotalCap(t *testing.T) {
	l := newListing(t, map[string]int{"virtualmachines": 300, "virtualmachineinstances": 300})
	snap, err := collector.New(collector.Options{PageSize: 100, MaxObjectsPerKind: 1000, MaxObjects: 400}).Collect(context.Background(), l.cfg(), true)
	if err != nil {
		t.Fatal(err)
	}
	held, capped := len(snap.VMs())+len(snap.VMIs()), 0
	for _, id := range []string{snapshot.ResVMs, snapshot.ResVMIs} {
		if r, ok := capOf(snap, id); ok {
			capped++
			if r.Capped != 400 || !strings.Contains(r.Role, "with --max-objects (the chart") {
				t.Errorf("%s: refusal %+v", id, r)
			}
			if !snap.Refused(id) || len(snap.Of(id)) != 0 {
				t.Errorf("%s is capped but its objects are shown", id)
			}
		}
	}
	if capped == 0 || held > 400 {
		t.Errorf("600 objects under a total cap of 400: %d kinds capped, %d held", capped, held)
	}
}

func TestALimitedUsersNamespacesCountTowardsOneKindsCap(t *testing.T) {
	c := newCluster(t)
	c.AddVMs("a", "vm", 300)
	c.AddVMs("b", "vm", 300)
	snap, err := collector.New(collector.Options{MaxObjectsPerKind: 400}).Collect(context.Background(), cfgFor(t, c, "tok-alice"), false)
	if err != nil {
		t.Fatal(err)
	}
	if _, capped := capOf(snap, snapshot.ResVMs); !capped || len(snap.VMs()) != 0 {
		t.Errorf("two namespaces of 300 under a per-kind cap of 400: capped=%v held=%d", capped, len(snap.VMs()))
	}
}

func TestTheDefaultCapsFitATenThousandVMEstateAndBoundTheRest(t *testing.T) {
	d := collector.Defaults()
	if d.MaxObjectsPerKind != 50000 || d.MaxObjects != 150000 {
		t.Errorf("defaults %d per kind, %d in all", d.MaxObjectsPerKind, d.MaxObjects)
	}
}

func TestAKindThatWentOverGivesItsObjectsBackSoOthersStillFitTheTotal(t *testing.T) {
	l := newListing(t, map[string]int{"virtualmachines": -1, "virtualmachineinstances": 100})
	// One list at a time, VMs first: they hold 300 and are dropped at 400; 300 left counted would leave no room for 100 of the others.
	snap, err := collector.New(collector.Options{Concurrency: 1, PageSize: 100, MaxObjectsPerKind: 300, MaxObjects: 350}).Collect(context.Background(), l.cfg(), true)
	if err != nil {
		t.Fatal(err)
	}
	if _, capped := capOf(snap, snapshot.ResVMIs); capped || len(snap.VMIs()) != 100 {
		t.Errorf("the instances were left out because of objects that were already dropped: capped=%v held=%d", capped, len(snap.VMIs()))
	}
	if r, ok := capOf(snap, snapshot.ResVMs); !ok || r.Capped != 300 {
		t.Errorf("the VMs went over the per-kind cap of 300: %+v %v", r, ok)
	}
}

// A list of a kind stops asking as soon as another list of that kind has put it over the cap: a second namespace is
// not read at all.
func TestOnceAKindIsOverTheCapItsOtherNamespacesAreNotRead(t *testing.T) {
	c := newCluster(t)
	c.AddVMs("a", "vm", 300)
	c.AddVMs("b", "vm", 300)
	if _, err := collector.New(collector.Options{Concurrency: 1, PageSize: 50, MaxObjectsPerKind: 100}).Collect(context.Background(), cfgFor(t, c, "tok-alice"), false); err != nil {
		t.Fatal(err)
	}
	read := map[string]int{}
	for _, call := range c.Calls() {
		if strings.HasSuffix(call.Path, "/virtualmachines") {
			read[call.Path]++
		}
	}
	if len(read) != 1 {
		t.Errorf("one namespace put the kind over its cap, yet lists were made in %d: %v", len(read), read)
	}
}

// A list started again after a 410 does not count what it read before, so a kind within its cap is not dropped.
func TestAListRestartedAfterAnExpiredTokenIsNotCountedTwice(t *testing.T) {
	c := newCluster(t)
	c.AddVMs("a", "vm", 1200)
	c.ExpireContinue(1)
	snap, err := collector.New(collector.Options{MaxObjectsPerKind: 1300}).Collect(context.Background(), cfgFor(t, c, "tok-admin"), true)
	if err != nil {
		t.Fatal(err)
	}
	// The expiry hits whichever kind pages first, the VMs or their instances: neither may be dropped.
	if len(snap.Scope.Refusals) != 0 || len(snap.VMs()) != 1200 {
		t.Errorf("1200 of each kind under a cap of 1300 were dropped after a restarted list: refusals=%+v held=%d", snap.Scope.Refusals, len(snap.VMs()))
	}
}
