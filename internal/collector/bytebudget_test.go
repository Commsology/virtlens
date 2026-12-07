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
	"sync/atomic"
	"testing"
	"time"

	"k8s.io/client-go/rest"

	"github.com/neil1taylor/virtlens/internal/collector"
	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// hugeServer serves virtual machines of objectBytes each, perPage to a page, until it has sent stopAfter bytes,
// when the list ends. It sends each page from bytes built once, so the server itself holds one page.
func hugeServer(t *testing.T, objectBytes, perPage int, stopAfter int64) (*rest.Config, *atomic.Int64) {
	t.Helper()
	blob := strings.Repeat("x", objectBytes)
	var items []map[string]any
	for i := range perPage {
		items = append(items, map[string]any{"apiVersion": "kubevirt.io/v1", "kind": "VirtualMachine",
			"metadata": map[string]any{"name": fmt.Sprintf("huge-%d", i), "namespace": "a"}, "spec": map[string]any{"blob": blob}})
	}
	var sent atomic.Int64
	var mu sync.Mutex
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/apis/kubevirt.io/v1":
			_ = json.NewEncoder(w).Encode(map[string]any{"kind": "APIResourceList", "apiVersion": "v1", "groupVersion": "kubevirt.io/v1",
				"resources": []map[string]any{{"name": "virtualmachines", "namespaced": true, "kind": "VirtualMachine", "verbs": []string{"list"}}}})
		case "/apis/kubevirt.io/v1/virtualmachines":
			mu.Lock()
			page, _ := strconv.Atoi(r.URL.Query().Get("continue"))
			meta := map[string]any{}
			if sent.Load() < stopAfter {
				meta["continue"] = strconv.Itoa(page + 1)
			}
			body, _ := json.Marshal(map[string]any{"kind": "List", "apiVersion": "v1", "metadata": meta, "items": items})
			sent.Add(int64(len(body)))
			mu.Unlock()
			_, _ = w.Write(body)
		default:
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]any{"kind": "Status", "apiVersion": "v1", "status": "Failure", "reason": "NotFound", "code": 404})
		}
	}))
	t.Cleanup(srv.Close)
	return &rest.Config{Host: srv.URL, BearerToken: "tok", TLSClientConfig: rest.TLSClientConfig{Insecure: true}}, &sent
}

// peakHeap samples the heap until stop is called and says the most it saw above where it started.
func peakHeap() (stop func() int64) {
	runtime.GC()
	var base runtime.MemStats
	runtime.ReadMemStats(&base)
	var peak atomic.Uint64
	done := make(chan struct{})
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		for {
			var m runtime.MemStats
			runtime.ReadMemStats(&m)
			if m.HeapAlloc > peak.Load() {
				peak.Store(m.HeapAlloc)
			}
			select {
			case <-done:
				return
			case <-time.After(10 * time.Millisecond):
			}
		}
	}()
	return func() int64 {
		close(done)
		<-finished
		return int64(peak.Load()) - int64(base.HeapAlloc)
	}
}

func TestAServerOfHugeObjectsIsStoppedByTheByteBudgetBeforeMemoryFills(t *testing.T) {
	// 10 objects of 1 MiB make a page of 10 MiB; the server would send 120 MiB. The budget is 16 MiB.
	cfg, sent := hugeServer(t, 1<<20, 10, 120<<20)
	stop := peakHeap()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	snap, err := collector.New(collector.Options{PageSize: 10, MaxSnapshotBytes: 16 << 20}).Collect(ctx, cfg, true)
	grown := stop()
	if err != nil {
		t.Fatalf("a kind over the byte budget is not complete, it does not fail the read: %v", err)
	}
	t.Logf("budget 16 MiB: heap grew %d MiB, %d MiB sent", grown>>20, sent.Load()>>20)
	if grown > 100<<20 {
		t.Errorf("the heap grew by %d MiB for a budget of 16 MiB", grown>>20)
	}
	if got := sent.Load(); got > 4*(10<<20) {
		t.Errorf("the collector kept reading: %d MiB sent for a budget of 16 MiB and pages of 10 MiB", got>>20)
	}
	r, ok := capOf(snap, snapshot.ResVMs)
	if !ok || r.CappedMiB != 16 || !strings.Contains(r.Why, "not complete: more than 16 MiB, so VirtLens stopped reading it") || !strings.Contains(r.Role, "--max-snapshot-size") {
		t.Fatalf("refusal %+v", r)
	}
	if !snap.Refused(snapshot.ResVMs) || len(snap.VMs()) != 0 {
		t.Errorf("a kind over the byte budget reads as not known: refused=%v held=%d", snap.Refused(snapshot.ResVMs), len(snap.VMs()))
	}
	if why := snap.NotListedBecause(snapshot.ResVMs, "your rights do not allow listing x"); !strings.Contains(why, "more than 16 MiB, so VirtLens stopped reading it") {
		t.Errorf("a reason sentence: %q", why)
	}
}

func TestTheDefaultByteBudgetFitsATenThousandVMEstateWithRoomToSpare(t *testing.T) {
	d := collector.Defaults()
	if d.MaxSnapshotBytes != 512<<20 {
		t.Fatalf("default %d MiB", d.MaxSnapshotBytes>>20)
	}
	est, ok := demo.BundleWithVMs(1, 10000).Snapshot().ApproxBytes()
	if !ok || float64(d.MaxSnapshotBytes) < 1.5*float64(est) {
		t.Errorf("a 10 000-VM estate is %d MiB by the estimator and the budget is %d MiB: it needs 1.5 times headroom", est>>20, d.MaxSnapshotBytes>>20)
	}
}

func TestPagesUnderTheByteBudgetAreAllKept(t *testing.T) {
	cfg, _ := hugeServer(t, 1<<20, 10, 0) // one page of 10 MiB, then the list ends
	snap, err := collector.New(collector.Options{PageSize: 10, MaxSnapshotBytes: 64 << 20}).Collect(context.Background(), cfg, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, capped := capOf(snap, snapshot.ResVMs); capped || len(snap.VMs()) != 10 {
		t.Errorf("capped=%v held=%d", capped, len(snap.VMs()))
	}
}

// ---- events ----

// eventsServer serves count events through core v1: shown ones about a VM, with the given age.
func eventsServer(t *testing.T, count int, age time.Duration) *rest.Config {
	t.Helper()
	at := time.Now().Add(-age).UTC().Format(time.RFC3339)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/v1":
			_ = json.NewEncoder(w).Encode(map[string]any{"kind": "APIResourceList", "apiVersion": "v1", "groupVersion": "v1",
				"resources": []map[string]any{{"name": "events", "namespaced": true, "kind": "Event", "verbs": []string{"list"}}}})
		case "/api/v1/events":
			limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
			start, _ := strconv.Atoi(r.URL.Query().Get("continue"))
			n := min(limit, count-start)
			items := make([]map[string]any, n)
			for i := range items {
				items[i] = map[string]any{"metadata": map[string]any{"name": fmt.Sprintf("ev-%d", start+i), "namespace": "a"},
					"involvedObject": map[string]any{"kind": "VirtualMachine", "name": "vm", "namespace": "a"}, "reason": "Started", "type": "Normal", "lastTimestamp": at}
			}
			meta := map[string]any{}
			if start+n < count {
				meta["continue"] = strconv.Itoa(start + n)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"kind": "List", "apiVersion": "v1", "metadata": meta, "items": items})
		default:
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]any{"kind": "Status", "apiVersion": "v1", "status": "Failure", "reason": "NotFound", "code": 404})
		}
	}))
	t.Cleanup(srv.Close)
	return &rest.Config{Host: srv.URL, BearerToken: "tok", TLSClientConfig: rest.TLSClientConfig{Insecure: true}}
}

func TestEventsOutsideTheWindowDoNotCountTowardsTheirCap(t *testing.T) {
	cfg := eventsServer(t, 3000, 3*24*time.Hour) // a busy cluster: thousands of old events the table never shows
	snap, err := collector.New(collector.Options{PageSize: 500, MaxObjectsPerKind: 100, MaxEventObjects: 1000}).Collect(context.Background(), cfg, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, capped := capOf(snap, snapshot.ResEvents); capped || snap.Refused(snapshot.ResEvents) {
		t.Errorf("events the table drops were counted against the cap")
	}
}

func TestShownEventsHaveTheirOwnHigherCap(t *testing.T) {
	cfg := eventsServer(t, 600, time.Minute)
	snap, err := collector.New(collector.Options{PageSize: 200, MaxObjectsPerKind: 100, MaxEventObjects: 1000}).Collect(context.Background(), cfg, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, capped := capOf(snap, snapshot.ResEvents); capped || len(snap.Of(snapshot.ResEvents)) != 600 {
		t.Errorf("600 shown events under the events cap of 1000 (and the per-kind cap of 100): capped=%v held=%d", capped, len(snap.Of(snapshot.ResEvents)))
	}
	cfg = eventsServer(t, 1500, time.Minute)
	snap, err = collector.New(collector.Options{PageSize: 200, MaxEventObjects: 1000}).Collect(context.Background(), cfg, true)
	if err != nil {
		t.Fatal(err)
	}
	if r, capped := capOf(snap, snapshot.ResEvents); !capped || r.Capped != 1000 {
		t.Errorf("1500 shown events over the events cap of 1000: %+v %v", r, capped)
	}
}

func TestTheDefaultEventCapIsHigherThanTheKindCap(t *testing.T) {
	d := collector.Defaults()
	if d.MaxEventObjects != 200000 || d.MaxEventObjects <= d.MaxObjectsPerKind {
		t.Errorf("events %d, kinds %d", d.MaxEventObjects, d.MaxObjectsPerKind)
	}
}
