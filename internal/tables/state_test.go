package tables_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

func vmsTable(t *testing.T) tables.Table {
	t.Helper()
	tbl, ok := tables.Get("vms")
	if !ok {
		t.Fatal("no vms table")
	}
	return tbl
}

func TestATableSaysWhichKindItNeeds(t *testing.T) {
	if got := vmsTable(t).Needs; got != snapshot.ResVMs {
		t.Fatalf("needs %q", got)
	}
}

func TestAKindTheClusterDoesNotServeMakesTheTableNotInstalledNotAnError(t *testing.T) {
	st := vmsTable(t).State(&snapshot.Snapshot{Missing: []string{snapshot.ResVMs, snapshot.ResVMIs}})
	if st.Kind != tables.StateNotInstalled {
		t.Fatalf("state %+v", st)
	}
	if !strings.Contains(st.Message, "not installed") || !strings.Contains(st.Message, snapshot.ResVMs) {
		t.Fatalf("message %q", st.Message)
	}
}

func TestARefusedKindMakesTheTableRefusedAndSaysWhereToLook(t *testing.T) {
	st := vmsTable(t).State(&snapshot.Snapshot{Scope: snapshot.Scope{Refusals: []snapshot.Refusal{{Resource: snapshot.ResVMs, Verb: "list"}}}})
	if st.Kind != tables.StateRefused || !strings.Contains(st.Message, snapshot.ResVMs) || !strings.Contains(st.Message, "notice") {
		t.Fatalf("state %+v", st)
	}
}

func TestAnInstalledReadableKindIsOKAndSoIsNoSnapshot(t *testing.T) {
	tbl := vmsTable(t)
	for name, s := range map[string]*snapshot.Snapshot{
		"nil":                      nil,
		"empty":                    {},
		"missing a different kind": {Missing: []string{snapshot.ResVMIs}},
		"refused a different kind": {Scope: snapshot.Scope{Refusals: []snapshot.Refusal{{Resource: snapshot.ResVMIs}}}},
	} {
		if st := tbl.State(s); st.Kind != tables.StateOK || st.Message != "" {
			t.Errorf("%s: %+v", name, st)
		}
	}
}
