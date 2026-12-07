package snapshot_test

import (
	"fmt"
	"math"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func objects(n int) []snapshot.Object {
	out := make([]snapshot.Object, n)
	for i := range out {
		out[i] = snapshot.Object{
			"metadata": map[string]any{"name": fmt.Sprintf("vm-%d", i), "namespace": "team-a", "labels": map[string]any{"app": "db"}},
			"spec":     map[string]any{"disks": []any{map[string]any{"name": "root", "size": float64(10 << 30)}}},
		}
	}
	return out
}

func TestApproxBytesGrowsWithWhatTheSnapshotHolds(t *testing.T) {
	small := &snapshot.Snapshot{Objects: map[string][]snapshot.Object{snapshot.ResVMs: objects(1000)}}
	big := &snapshot.Snapshot{Objects: map[string][]snapshot.Object{snapshot.ResVMs: objects(2000)}}
	a, okA := small.ApproxBytes()
	b, okB := big.ApproxBytes()
	if !okA || !okB {
		t.Fatalf("a plain snapshot must be sizeable: %v %v", okA, okB)
	}
	if a <= 0 || math.Abs(float64(b)/float64(a)-2) > 0.1 {
		t.Errorf("twice the objects should be about twice the bytes: %d then %d", a, b)
	}
	if empty, ok := (&snapshot.Snapshot{}).ApproxBytes(); !ok || empty >= a/100 {
		t.Errorf("an empty snapshot holds next to nothing: %d %v", empty, ok)
	}
}

func TestApproxBytesCountsSharedDataOnce(t *testing.T) {
	shared := objects(500)
	one := &snapshot.Snapshot{Objects: map[string][]snapshot.Object{"a": shared}}
	two := &snapshot.Snapshot{Objects: map[string][]snapshot.Object{"a": shared, "b": shared}}
	a, _ := one.ApproxBytes()
	b, _ := two.ApproxBytes()
	if b > a+a/20 {
		t.Errorf("the same objects listed under two kinds are held once: %d then %d", a, b)
	}
}

func TestApproxBytesIsNotKnownForWhatItCannotSize(t *testing.T) {
	s := &snapshot.Snapshot{Objects: map[string][]snapshot.Object{"a": {{"x": func() {}}}}}
	if n, ok := s.ApproxBytes(); ok {
		t.Errorf("a value of a kind that cannot be sized must make the size not known, got %d", n)
	}
	if _, ok := (*snapshot.Snapshot)(nil).ApproxBytes(); ok {
		t.Error("no snapshot has no known size: it is nothing to measure")
	}
}

// heapHeld is what keeping the value alive costs the heap, measured as the
// difference of two collected heaps.
func heapHeld(t *testing.T, build func() any) (any, int64) {
	t.Helper()
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	v := build()
	runtime.GC()
	runtime.GC()
	runtime.ReadMemStats(&after)
	return v, int64(after.HeapAlloc) - int64(before.HeapAlloc)
}

// The documented error bound (snapshot.ApproxBytesErrorPercent) is a tested
// fact: the estimate of real snapshots stays within it of what the heap holds.
func TestApproxBytesIsWithinItsStatedBoundOfTheHeap(t *testing.T) {
	builds := map[string]func() any{
		"lab capture": func() any {
			b, err := fixtures.ReadFile(filepath.Join("..", "..", "fixtures", "lab-2026-11-21.tar.gz"))
			if err != nil {
				t.Fatal(err)
			}
			return b.Snapshot()
		},
		"demo estate": func() any { return demo.Generate(demo.DefaultSeed) },
		"2000 plain objects": func() any {
			return &snapshot.Snapshot{Objects: map[string][]snapshot.Object{snapshot.ResVMs: objects(2000)}}
		},
	}
	for name, build := range builds {
		t.Run(name, func(t *testing.T) {
			v, actual := heapHeld(t, build)
			s := v.(*snapshot.Snapshot)
			est, ok := s.ApproxBytes()
			runtime.KeepAlive(s)
			if !ok {
				t.Fatal("not known")
			}
			off := math.Abs(float64(est)-float64(actual)) / float64(actual) * 100
			t.Logf("%s: estimate %d, heap %d, off by %.1f%%", name, est, actual, off)
			if off > snapshot.ApproxBytesErrorPercent {
				t.Errorf("off by %.1f%%, the documented bound is %d%%", off, snapshot.ApproxBytesErrorPercent)
			}
		})
	}
}

func TestApproxObjectsBytesGrowsWithTheObjectsAndIsNotKnownForNothing(t *testing.T) {
	if got := snapshot.ApproxObjectsBytes(nil); got != 0 {
		t.Errorf("no objects: %d", got)
	}
	small, big := snapshot.ApproxObjectsBytes(objects(100)), snapshot.ApproxObjectsBytes(objects(200))
	if small <= 0 || math.Abs(float64(big)/float64(small)-2) > 0.2 {
		t.Errorf("twice the objects should be about twice the bytes: %d then %d", small, big)
	}
	huge := []snapshot.Object{{"metadata": map[string]any{"name": "x"}, "spec": map[string]any{"blob": string(make([]byte, 4<<20))}}}
	if got := snapshot.ApproxObjectsBytes(huge); got < 4<<20 || got > 5<<20 {
		t.Errorf("one object holding 4 MiB of text: %d", got)
	}
}
