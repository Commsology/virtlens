package snapshot_test

import (
	"slices"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func find(id string) (snapshot.Kind, bool) {
	for _, k := range snapshot.Kinds() {
		if k.ID() == id {
			return k, true
		}
	}
	return snapshot.Kind{}, false
}

func TestAKindIsNamedByPluralAndGroup(t *testing.T) {
	if got := (snapshot.Kind{Group: "kubevirt.io", Resource: "virtualmachines"}).ID(); got != snapshot.ResVMs {
		t.Fatalf("%q", got)
	}
	if got := (snapshot.Kind{Resource: "namespaces"}).ID(); got != "namespaces" {
		t.Fatalf("a core kind is named by its plural alone, got %q", got)
	}
}

func TestVMsAndVMIsAreRegisteredAndNeededForTheFullReadCheck(t *testing.T) {
	for _, id := range []string{snapshot.ResVMs, snapshot.ResVMIs} {
		k, ok := find(id)
		if !ok || k.Group != "kubevirt.io" || k.Version != "v1" || !k.Namespaced {
			t.Errorf("%s: %+v registered %v", id, k, ok)
		}
	}
}

func TestRegisteringAKindMakesItVisibleAndTheReturnedFuncRemovesIt(t *testing.T) {
	k := snapshot.Kind{Group: "example.com", Version: "v1", Resource: "widgets", Namespaced: true}
	remove := snapshot.Register(k)
	if _, ok := find("widgets.example.com"); !ok {
		t.Fatal("not registered")
	}
	remove()
	if _, ok := find("widgets.example.com"); ok {
		t.Fatal("still registered")
	}
}

func TestRegisteringTheSameKindTwiceIsAProgrammingError(t *testing.T) {
	k := snapshot.Kind{Group: "example.com", Version: "v1", Resource: "twice", Namespaced: true}
	defer snapshot.Register(k)()
	defer func() {
		if recover() == nil {
			t.Fatal("two registrations of one kind did not panic")
		}
	}()
	snapshot.Register(k)
}

func TestObjectsAreStoredByKindAndReadThroughTypedAccessors(t *testing.T) {
	s := &snapshot.Snapshot{Objects: map[string][]snapshot.Object{
		snapshot.ResVMs:       {vmi("a", "x")},
		snapshot.ResVMIs:      {vmi("a", "y"), vmi("b", "z")},
		"widgets.example.com": {vmi("a", "w")},
	}}
	if len(s.VMs()) != 1 || len(s.VMIs()) != 2 || len(s.Of("widgets.example.com")) != 1 || s.Of("nothing") != nil {
		t.Fatalf("%v", s.Objects)
	}
	var none *snapshot.Snapshot
	if none.VMs() != nil || none.Of("x") != nil {
		t.Fatal("a nil snapshot has objects")
	}
	if !slices.Contains(keys(s.Objects), snapshot.ResVMs) {
		t.Fatal("not stored by kind id")
	}
}

func keys(m map[string][]snapshot.Object) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}
