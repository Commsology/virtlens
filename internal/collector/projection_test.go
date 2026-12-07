package collector_test

import (
	"context"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/neil1taylor/virtlens/internal/collector"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func fatWidget(i int) map[string]any {
	env := make([]any, 0, 30)
	for j := 0; j < 30; j++ {
		env = append(env, map[string]any{"name": fmt.Sprintf("VARIABLE_NUMBER_%d", j), "value": strings.Repeat("v", 40)})
	}
	return map[string]any{"spec": map[string]any{"containers": []any{map[string]any{"name": "c", "image": "quay.io/example/image:1", "env": env}}}}
}

// Each page is reduced as it arrives, so a list of many large objects is never
// held whole and unreduced.
func TestEachPageIsProjectedBeforeTheNextPageIsFetched(t *testing.T) {
	c := newCluster(t)
	c.Define("example.com", "v1", "widgets", "Widget", true)
	for i := 0; i < 1200; i++ {
		c.Add("widgets", "a", fmt.Sprintf("w-%04d", i), fatWidget(i))
	}
	widgetLists := func() int {
		n := 0
		for _, call := range c.Calls() {
			if strings.HasSuffix(call.Path, "/widgets") {
				n++
			}
		}
		return n
	}
	var mu sync.Mutex
	var listsAtProjection []int
	defer snapshot.Register(snapshot.Kind{Group: "example.com", Version: "v1", Resource: "widgets", Namespaced: true,
		Project: func(o snapshot.Object) snapshot.Object {
			mu.Lock()
			defer mu.Unlock()
			listsAtProjection = append(listsAtProjection, widgetLists())
			return snapshot.Object{"metadata": map[string]any{"name": o.Str("metadata", "name"), "namespace": o.Str("metadata", "namespace")}}
		}})()
	snap, err := collector.New(collector.Options{}).Collect(context.Background(), cfgFor(t, c, "tok-admin"), true)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(snap.Of("widgets.example.com")); got != 1200 || len(listsAtProjection) != 1200 {
		t.Fatalf("read %d, projected %d", got, len(listsAtProjection))
	}
	if listsAtProjection[0] != 1 || listsAtProjection[499] != 1 || listsAtProjection[500] != 2 || listsAtProjection[1199] != 3 {
		t.Errorf("lists made when objects 0, 499, 500 and 1199 were projected: %d %d %d %d, want 1 1 2 3: a page must be reduced before the next is asked for",
			listsAtProjection[0], listsAtProjection[499], listsAtProjection[500], listsAtProjection[1199])
	}
}

func liveHeap() uint64 {
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.HeapAlloc
}

// Measured, not estimated: 10 000 large objects are read while the heap in use is
// sampled each 1 000 objects. The figures are logged for the decision ledger.
func TestAListOfTenThousandLargeObjectsIsNeverHeldWholeAndUnreduced(t *testing.T) {
	const n = 10000
	c := newCluster(t)
	c.Define("example.com", "v1", "widgets", "Widget", true)
	for i := 0; i < n; i++ {
		c.Add("widgets", "a", fmt.Sprintf("w-%05d", i), fatWidget(i))
	}
	base := liveHeap()
	var peak uint64
	var seen int
	defer snapshot.Register(snapshot.Kind{Group: "example.com", Version: "v1", Resource: "widgets", Namespaced: true,
		Project: func(o snapshot.Object) snapshot.Object {
			if seen++; seen%1000 == 0 {
				peak = max(peak, liveHeap())
			}
			return snapshot.Object{"metadata": map[string]any{"name": o.Str("metadata", "name"), "namespace": o.Str("metadata", "namespace")}}
		}})()
	snap, err := collector.New(collector.Options{}).Collect(context.Background(), cfgFor(t, c, "tok-admin"), true)
	if err != nil {
		t.Fatal(err)
	}
	held := liveHeap()
	runtime.KeepAlive(snap)
	t.Logf("MEASURED %d objects of about 3 KB each: held after the read %.1f MB over the baseline; highest heap in use during the read %.1f MB over the baseline",
		n, float64(held-base)/1e6, float64(peak-base)/1e6)
	// Held whole and unreduced the list would be 30 MB or more by itself.
	if peak-base > 20e6 {
		t.Errorf("heap in use rose %.1f MB during the read: the list was held unreduced", float64(peak-base)/1e6)
	}
}

func TestTheRetainedSizeOfTenThousandProjectedPods(t *testing.T) {
	const n = 10000
	c := newCluster(t)
	c.Define("", "v1", "pods", "Pod", true)
	for i := 0; i < n; i++ {
		p := fatWidget(i)
		p["spec"].(map[string]any)["nodeName"] = "10.243.0.5"
		p["spec"].(map[string]any)["volumes"] = []any{map[string]any{"name": "d", "persistentVolumeClaim": map[string]any{"claimName": fmt.Sprintf("claim-%d", i)}}}
		p["status"] = map[string]any{"phase": "Running", "podIP": "10.128.0.9", "conditions": []any{map[string]any{"type": "Ready", "status": "True"}}}
		c.Add("pods", "a", fmt.Sprintf("pod-%05d", i), p)
	}
	base := liveHeap()
	snap, err := collector.New(collector.Options{}).Collect(context.Background(), cfgFor(t, c, "tok-admin"), true)
	if err != nil {
		t.Fatal(err)
	}
	held := liveHeap()
	runtime.KeepAlive(snap)
	perPod := float64(held-base) / n
	t.Logf("MEASURED %d projected pods: %.0f bytes each, %.1f MB in all", len(snap.Pods()), perPod, float64(held-base)/1e6)
	if len(snap.Pods()) != n || perPod > 4000 {
		t.Errorf("%d pods, %.0f bytes each", len(snap.Pods()), perPod)
	}
}
