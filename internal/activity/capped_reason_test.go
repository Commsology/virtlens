package activity_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

func TestTheActivityNoteNamesACapNotRightsWhenASourceWasStoppedForSize(t *testing.T) {
	tbl, ok := tables.Get("activity")
	if !ok {
		t.Fatal("no activity table")
	}
	s := &snapshot.Snapshot{Scope: snapshot.Scope{FullRead: true, Refusals: []snapshot.Refusal{{Resource: snapshot.ResVMSnapshots, Verb: "list", Capped: 50000}}}}
	msg := tbl.State(s).Message
	if !strings.Contains(msg, "more than 50000 objects, so VirtLens stopped reading it") || strings.Contains(msg, "rights do not allow") {
		t.Errorf("%q", msg)
	}
}
