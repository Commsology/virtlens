package tables_test

import (
	"testing"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/health"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// The health checks that judge by a table (ND004, ST001, ST003, ST004, ST005,
// ST008, PL001) read the registry's own rows, so a finding and the table it
// came from agree.
func TestTheHealthChecksReadTheRowsOfTheRegistryTables(t *testing.T) {
	if health.TableSource == nil {
		t.Fatal("the tables package does not give the health checks a table source")
	}
	s := demo.Snapshot()
	for _, id := range []string{"nodes", "pvcs", "snapshotContents", "snapshots", "storageClasses", "operators"} {
		tb, ok := tables.Get(id)
		if !ok {
			t.Fatalf("no table %s", id)
		}
		got := health.TableSource(s, id)
		if got.State != health.TableOK && got.State != health.TablePartial {
			t.Errorf("%s: state %q on the demo cluster", id, got.State)
		}
		if want := len(tb.Rows(s)); len(got.Rows) != want {
			t.Errorf("%s: %d rows, the table has %d", id, len(got.Rows), want)
		}
	}
}

func TestATableTheUserMayNotReadIsRefusedToTheHealthChecks(t *testing.T) {
	s := demo.Snapshot()
	s.Scope.Refusals = append(s.Scope.Refusals, snapshot.Refusal{Resource: snapshot.ResPVCs, Verb: "list", Role: "a role"})
	got := health.TableSource(s, "pvcs")
	if got.State != health.TableRefused || got.Message == "" {
		t.Errorf("state %q message %q: want refused with a sentence", got.State, got.Message)
	}
}

func TestATableOfAnUnknownIDHasNoState(t *testing.T) {
	if got := health.TableSource(demo.Snapshot(), "nope"); got.State != "" || len(got.Rows) != 0 {
		t.Errorf("%+v", got)
	}
}
