package snapshot_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// decoded reads the same JSON again, as a second user's read of the cluster would: equal content, no shared memory.
func decoded(t *testing.T, docs ...string) []snapshot.Object {
	t.Helper()
	var out []snapshot.Object
	for _, d := range docs {
		var o map[string]any
		if err := json.Unmarshal([]byte(d), &o); err != nil {
			t.Fatal(err)
		}
		out = append(out, snapshot.Object(o))
	}
	return out
}

const vmA = `{"metadata":{"name":"a","namespace":"ns","uid":"1","resourceVersion":"7","labels":{"app":"db"}},"spec":{"template":{"spec":{"domain":{"cpu":{"cores":2}},"networks":[{"name":"default"}]}}}}`
const vmB = `{"metadata":{"name":"b","namespace":"ns","uid":"2","resourceVersion":"9","labels":{"app":"db"}},"spec":{"template":{"spec":{"domain":{"cpu":{"cores":2}},"networks":[{"name":"default"}]}}}}`

func snap(objs []snapshot.Object) *snapshot.Snapshot {
	return &snapshot.Snapshot{ClusterName: "lab", Seq: 3, Objects: map[string][]snapshot.Object{snapshot.ResVMs: objs}}
}

func TestShareWithKeepsEveryObjectEqualToWhatWasRead(t *testing.T) {
	in := decoded(t, vmA, vmB)
	want := decoded(t, vmA, vmB)
	got := snap(in).ShareWith(snap(decoded(t, vmA)))
	if !reflect.DeepEqual(got.Objects[snapshot.ResVMs], want) {
		t.Fatalf("shared objects differ from what was read:\n%v\n%v", got.Objects[snapshot.ResVMs], want)
	}
	if got.ClusterName != "lab" || got.Seq != 3 {
		t.Errorf("fields of the snapshot were lost: %+v", got)
	}
}

func TestShareWithDoesNotChangeItsInputOrItsDonors(t *testing.T) {
	in, donorObjs := decoded(t, vmA, vmB), decoded(t, vmA)
	s, d := snap(in), snap(donorObjs)
	s.ShareWith(d)
	if !reflect.DeepEqual(in, decoded(t, vmA, vmB)) || !reflect.DeepEqual(donorObjs, decoded(t, vmA)) {
		t.Fatal("an input was modified")
	}
	if reflect.ValueOf(s.Objects[snapshot.ResVMs][0]).Pointer() != reflect.ValueOf(in[0]).Pointer() {
		t.Fatal("the input snapshot now holds other objects")
	}
}

func TestShareWithHoldsEqualObjectsOnceAcrossSnapshots(t *testing.T) {
	a := snap(decoded(t, vmA, vmB)).ShareWith()
	b := snap(decoded(t, vmA, vmB)).ShareWith(a)
	for i := range a.Objects[snapshot.ResVMs] {
		x, y := a.Objects[snapshot.ResVMs][i], b.Objects[snapshot.ResVMs][i]
		if reflect.ValueOf(x).Pointer() != reflect.ValueOf(y).Pointer() {
			t.Errorf("object %d is held twice", i)
		}
	}
	many := func() []string {
		var docs []string
		for i := range 200 {
			docs = append(docs, fmt.Sprintf(`{"metadata":{"name":"vm-%d","namespace":"ns","uid":"u-%d","resourceVersion":"1"},"spec":{"template":{"spec":{"domain":{"cpu":{"cores":2}}}}}}`, i, i))
		}
		return docs
	}
	c := snap(decoded(t, many()...)).ShareWith()
	d := snap(decoded(t, many()...)).ShareWith(c)
	one, _ := c.ApproxBytes()
	both, ok := snapshot.ApproxBytesAll(c, d)
	if !ok || both > one+one/10 {
		t.Errorf("two snapshots of the same objects should cost about one: %d against %d", both, one)
	}
	apart, _ := snapshot.ApproxBytesAll(c, snap(decoded(t, many()...)).ShareWith())
	if apart < one*3/2 {
		t.Errorf("two separate reads share nothing, so they cost about two: %d against %d", apart, one)
	}
}

func TestShareWithHoldsTheSpecOfTwoDifferentVMsOnce(t *testing.T) {
	got := snap(decoded(t, vmA, vmB)).ShareWith()
	a, b := got.Objects[snapshot.ResVMs][0], got.Objects[snapshot.ResVMs][1]
	if reflect.ValueOf(a.Map("spec")).Pointer() != reflect.ValueOf(b.Map("spec")).Pointer() {
		t.Error("two VMs with an equal spec hold it twice")
	}
	if reflect.ValueOf(a).Pointer() == reflect.ValueOf(b).Pointer() {
		t.Error("two different VMs became one")
	}
}

// Another user's object of the same name is not this user's when anything in it differs: no field, however small,
// crosses from one snapshot to another.
func TestShareWithNeverTakesAnObjectThatIsNotEqual(t *testing.T) {
	changed := `{"metadata":{"name":"a","namespace":"ns","uid":"1","resourceVersion":"8","labels":{"app":"db"}},"spec":{"template":{"spec":{"domain":{"cpu":{"cores":4}},"networks":[{"name":"default"}]}}}}`
	secret := `{"metadata":{"name":"hidden","namespace":"other","uid":"9","resourceVersion":"1"}}`
	donor := snap(decoded(t, changed, secret))
	got := snap(decoded(t, vmA)).ShareWith(donor)
	if !reflect.DeepEqual(got.Objects[snapshot.ResVMs], decoded(t, vmA)) {
		t.Fatalf("got %v", got.Objects[snapshot.ResVMs])
	}
	if n := len(got.Objects[snapshot.ResVMs]); n != 1 {
		t.Fatalf("%d objects: the donor's other objects must not appear", n)
	}
	if got.Objects[snapshot.ResVMs][0].Map("spec", "template", "spec", "domain", "cpu")["cores"] != float64(2) {
		t.Error("the donor's value replaced the user's own")
	}
}

func TestShareWithLeavesWhatCannotBeComparedAlone(t *testing.T) {
	in := []snapshot.Object{{"x": func() {}, "y": map[string]any{"z": "q"}}, {"n": snapshot.Object{"k": "v"}}}
	got := snap(in).ShareWith(snap(in))
	if len(got.Objects[snapshot.ResVMs]) != 2 || got.Objects[snapshot.ResVMs][0]["x"] == nil {
		t.Fatalf("%v", got.Objects[snapshot.ResVMs])
	}
	if _, ok := got.Objects[snapshot.ResVMs][1]["n"].(snapshot.Object); !ok {
		t.Error("a value of another type was changed")
	}
}

func TestShareWithOfNothingIsNothing(t *testing.T) {
	if (*snapshot.Snapshot)(nil).ShareWith() != nil {
		t.Error("nil")
	}
	e := &snapshot.Snapshot{}
	if e.ShareWith(e) != e {
		t.Error("an empty snapshot is returned as it is")
	}
}
