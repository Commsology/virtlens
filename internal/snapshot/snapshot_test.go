package snapshot_test

import (
	"encoding/json"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func obj(t *testing.T, s string) snapshot.Object {
	t.Helper()
	var o snapshot.Object
	if err := json.Unmarshal([]byte(s), &o); err != nil {
		t.Fatal(err)
	}
	return o
}

func TestObjectReadsNestedFieldsAndReportsAbsence(t *testing.T) {
	o := obj(t, `{"metadata":{"name":"a","namespace":"ns"},"status":{"cpu":{"cores":4},"list":[{"x":"1"},{"x":"2"}],"n":"text"}}`)
	if got := o.Str("metadata", "name"); got != "a" {
		t.Errorf("Str = %q", got)
	}
	if got := o.Str("metadata", "missing"); got != "" {
		t.Errorf("absent Str = %q", got)
	}
	if got := o.Str("status", "n", "deeper"); got != "" {
		t.Errorf("Str through a non-object = %q", got)
	}
	if v, ok := o.Int("status", "cpu", "cores"); !ok || v != 4 {
		t.Errorf("Int = %d, %v (JSON numbers decode as float64)", v, ok)
	}
	if _, ok := o.Int("status", "cpu", "sockets"); ok {
		t.Error("absent Int reported present: a missing number must not read as 0")
	}
	if _, ok := o.Int("status", "n"); ok {
		t.Error("string reported as Int")
	}
	if got := o.List("status", "list"); len(got) != 2 || got[1].Str("x") != "2" {
		t.Errorf("List = %v", got)
	}
	if got := o.Map("status", "cpu"); got == nil || !o.Has("status", "cpu") || o.Has("status", "gpu") {
		t.Errorf("Map/Has wrong: %v", got)
	}
}

func TestSnapshotFindsTheVMIOfAVMByNamespaceAndName(t *testing.T) {
	s := &snapshot.Snapshot{Objects: map[string][]snapshot.Object{snapshot.ResVMIs: {
		obj(t, `{"metadata":{"name":"a","namespace":"one"}}`),
		obj(t, `{"metadata":{"name":"a","namespace":"two"}}`),
	}}}
	if got := s.VMI("two", "a"); got == nil || got.Str("metadata", "namespace") != "two" {
		t.Fatalf("VMI = %v", got)
	}
	if got := s.VMI("two", "b"); got != nil {
		t.Fatalf("VMI of a stopped VM = %v, want nil", got)
	}
	var nilSnap *snapshot.Snapshot
	if nilSnap.VMI("one", "a") != nil {
		t.Fatal("nil snapshot returned a VMI")
	}
}

func TestIntRefusesAFractionInsteadOfTruncatingIt(t *testing.T) {
	o := obj(t, `{"a":1.5,"b":2.0,"c":3}`)
	if _, ok := o.Int("a"); ok {
		t.Error("1.5 reported as a whole number")
	}
	if v, ok := o.Int("b"); !ok || v != 2 {
		t.Errorf("2.0 = %d, %v", v, ok)
	}
	if v, ok := o.Int("c"); !ok || v != 3 {
		t.Errorf("3 = %d, %v", v, ok)
	}
}
