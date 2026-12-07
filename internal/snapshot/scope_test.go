package snapshot_test

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func vmi(ns, name string) snapshot.Object {
	return snapshot.Object{"metadata": map[string]any{"namespace": ns, "name": name}}
}

func TestVMILookupIsIndexedNotAScanPerVM(t *testing.T) {
	const n = 20000
	var vmis []snapshot.Object
	for i := range n {
		vmis = append(vmis, vmi("ns", fmt.Sprintf("vm-%d", i)))
	}
	s := &snapshot.Snapshot{Objects: map[string][]snapshot.Object{snapshot.ResVMIs: vmis}}
	start := time.Now()
	for i := range n {
		if s.VMI("ns", fmt.Sprintf("vm-%d", i)) == nil {
			t.Fatalf("vm-%d not found", i)
		}
	}
	// A linear scan per lookup is n*n/2 comparisons (seconds); an index is milliseconds.
	if d := time.Since(start); d > time.Second {
		t.Fatalf("%d lookups took %v: each one scans the list", n, d)
	}
	if s.VMI("ns", "absent") != nil || s.VMI("other", "vm-1") != nil {
		t.Fatal("found an instance that is not there")
	}
}

func TestVMILookupIsSafeForConcurrentReaders(t *testing.T) {
	s := &snapshot.Snapshot{Objects: map[string][]snapshot.Object{snapshot.ResVMIs: {vmi("a", "x"), vmi("b", "y")}}}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			if s.VMI("a", "x") == nil || s.VMI("b", "y") == nil {
				t.Error("lookup failed")
			}
		})
	}
	wg.Wait()
}

func TestAKindTheClusterDoesNotServeIsMissing(t *testing.T) {
	s := &snapshot.Snapshot{Missing: []string{snapshot.ResVMs}}
	if !s.IsMissing(snapshot.ResVMs) || s.IsMissing(snapshot.ResVMIs) {
		t.Fatalf("missing: %v", s.Missing)
	}
	var none *snapshot.Snapshot
	if none.IsMissing(snapshot.ResVMs) || none.Refused(snapshot.ResVMs) {
		t.Fatal("a nil snapshot reports a kind as missing or refused")
	}
}

func TestAKindIsRefusedWhenTheWholeListWasRefused(t *testing.T) {
	cluster := &snapshot.Snapshot{Scope: snapshot.Scope{FullRead: false, Refusals: []snapshot.Refusal{{Resource: snapshot.ResVMs, Verb: "list"}}}}
	if !cluster.Refused(snapshot.ResVMs) || cluster.Refused(snapshot.ResVMIs) {
		t.Fatal("a refused cluster-wide list is not reported")
	}
	someNamespaces := &snapshot.Snapshot{Scope: snapshot.Scope{
		Namespaces: []string{"a", "b"},
		Refusals:   []snapshot.Refusal{{Resource: snapshot.ResVMs, Namespace: "a", Verb: "list"}},
	}}
	if someNamespaces.Refused(snapshot.ResVMs) {
		t.Fatal("one refused namespace of two makes the whole table refused")
	}
	allNamespaces := &snapshot.Snapshot{Scope: snapshot.Scope{
		Namespaces: []string{"a", "b"},
		Refusals: []snapshot.Refusal{
			{Resource: snapshot.ResVMs, Namespace: "a", Verb: "list"}, {Resource: snapshot.ResVMs, Namespace: "b", Verb: "list"},
		},
	}}
	if !allNamespaces.Refused(snapshot.ResVMs) {
		t.Fatal("every namespace refused is not reported as refused")
	}
}
