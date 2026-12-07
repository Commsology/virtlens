package collector

import (
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func perKind(limit int) func(string) (int, string) {
	return func(string) (int, string) { return limit, "--max-objects-per-kind" }
}

func TestAKindThatWasDroppedIsNotStoredAfterwards(t *testing.T) {
	b := newBudget(perKind(10), 100, 1<<30)
	stored := 0
	if !b.keep("vms", func() { stored++ }) || stored != 1 {
		t.Fatal("a kind within its caps is stored")
	}
	if b.add("vms", 11, 0) {
		t.Fatal("11 objects of a kind with a cap of 10 were taken")
	}
	if b.keep("vms", func() { stored++ }) || stored != 1 {
		t.Errorf("objects of a dropped kind were stored: %d", stored)
	}
}

func TestWhatAListCountedIsGivenBackWhenItStartsAgain(t *testing.T) {
	b := newBudget(perKind(100), 1000, 1<<30)
	if !b.add("vms", 60, 600) {
		t.Fatal("60 of 100")
	}
	b.give("vms", 60, 600) // the list started again from the beginning
	if !b.add("vms", 60, 600) {
		t.Error("the second read of the same 60 objects was counted on top of the first, and went over a cap of 100")
	}
	b2 := newBudget(perKind(1000), 100, 1<<30)
	b2.add("a", 60, 0)
	b2.give("a", 60, 0)
	if !b2.add("b", 90, 0) {
		t.Error("objects given back still count in the total")
	}
	b3 := newBudget(perKind(1000), 1000, 1000)
	b3.add("a", 1, 800)
	b3.give("a", 1, 800)
	if !b3.add("b", 1, 900) {
		t.Error("bytes given back still count in the byte budget")
	}
	b4 := newBudget(perKind(1000), 1000, 1000)
	b4.add("a", 1, 500)
	b4.give("a", 1, 500)
	b4.add("a", 1, 300)
	if b4.add("a", 1, 900) { // goes over the byte budget: the kind is dropped and all it held is returned
		t.Fatal("over the byte budget")
	}
	if b4.usedBytes != 0 || b4.usedObjs != 0 {
		t.Errorf("a dropped kind left %d bytes and %d objects counted: what it gave back was not taken off its own total", b4.usedBytes, b4.usedObjs)
	}
}

func TestObjectsOfAKindDroppedWhileAListWasFinishingAreNotStored(t *testing.T) {
	r := &run{budget: newBudget(perKind(10), 100, 1<<30), found: map[string][]snapshot.Object{}}
	k := snapshot.Kind{Version: "v1", Resource: "things"}
	r.storeLocked(k, []snapshot.Object{{"a": 1}})
	if len(r.found["things"]) != 1 {
		t.Fatal("a kind within its caps is stored")
	}
	r.budget.add("things", 11, 0) // another list of the kind goes over the cap
	delete(r.found, "things")     // and the collector drops what it had
	r.storeLocked(k, []snapshot.Object{{"b": 2}})
	if len(r.found["things"]) != 0 {
		t.Errorf("a list that was finishing stored %d objects of a dropped kind", len(r.found["things"]))
	}
}
