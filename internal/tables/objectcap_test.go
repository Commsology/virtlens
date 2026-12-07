package tables_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// A kind the collector stopped reading because it held too many objects is not known, and the table says that, not
// that the person's rights are lacking.
func TestACappedKindIsSaidToBeNotCompleteAndNeverARightsProblem(t *testing.T) {
	tbl, ok := tables.Get("vms")
	if !ok {
		t.Fatal("no vms table")
	}
	s := &snapshot.Snapshot{Scope: snapshot.Scope{FullRead: true, Refusals: []snapshot.Refusal{
		{Resource: snapshot.ResVMs, Verb: "list", Capped: 50000, Why: "not complete: more than 50000 objects", Role: "raise --max-objects-per-kind"},
	}}}
	st := tbl.State(s)
	if st.Kind != tables.StateRefused || !strings.Contains(st.Message, "not complete") || !strings.Contains(st.Message, "more than 50000 objects") || !strings.Contains(st.Message, "not known") {
		t.Fatalf("%+v", st)
	}
	if strings.Contains(st.Message, "rights") {
		t.Errorf("a cap is not about the person's rights: %s", st.Message)
	}
}
