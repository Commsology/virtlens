package tables_test

import (
	"sort"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// Kind ids written out, so a test does not depend on the constants it tests.
const (
	cTemplates   = "templates.template.openshift.io"
	cITs         = "virtualmachineinstancetypes.instancetype.kubevirt.io"
	cClusterITs  = "virtualmachineclusterinstancetypes.instancetype.kubevirt.io"
	cPrefs       = "virtualmachinepreferences.instancetype.kubevirt.io"
	cClusterPref = "virtualmachineclusterpreferences.instancetype.kubevirt.io"
	cQuotas      = "resourcequotas"
	cLimits      = "limitranges"
	cEvents      = "events"
	cVMIMs       = "virtualmachineinstancemigrations.kubevirt.io"
	cPlans       = "plans.forklift.konveyor.io"
	cRuns        = "migrations.forklift.konveyor.io"
	cProviders   = "providers.forklift.konveyor.io"
	cCSVs        = "clusterserviceversions.operators.coreos.com"
)

// catSnap is a snapshot written as JSON strings by kind id.
type catSnap struct {
	of      map[string][]string
	scope   snapshot.Scope
	missing []string
	takenAt time.Time
}

func (c catSnap) snapshot(t *testing.T) *snapshot.Snapshot {
	t.Helper()
	sc := c.scope
	if sc.Namespaces == nil && !sc.FullRead && len(sc.Refusals) == 0 {
		sc.FullRead = true
	}
	s := &snapshot.Snapshot{Scope: sc, Missing: c.missing, TakenAt: c.takenAt, Objects: map[string][]snapshot.Object{}}
	for id, items := range c.of {
		s.Objects[id] = objs(t, items...)
	}
	return s
}

func catTable(t *testing.T, id string) tables.Table {
	t.Helper()
	tbl, ok := tables.Get(id)
	if !ok {
		t.Fatalf("no %s table is registered", id)
	}
	return tbl
}

// rows is the table's rows by id.
func (c catSnap) rows(t *testing.T, table string) map[string]map[string]tables.Cell {
	t.Helper()
	out := map[string]map[string]tables.Cell{}
	for _, r := range catTable(t, table).Rows(c.snapshot(t)) {
		if _, dup := out[r.ID]; dup {
			t.Errorf("%s: two rows with id %s", table, r.ID)
		}
		out[r.ID] = r.Cells
	}
	return out
}

func (c catSnap) order(t *testing.T, table string) []string {
	t.Helper()
	var out []string
	for _, r := range catTable(t, table).Rows(c.snapshot(t)) {
		out = append(out, r.ID)
	}
	return out
}

func (c catSnap) state(t *testing.T, table string) tables.State {
	t.Helper()
	return catTable(t, table).State(c.snapshot(t))
}

// catWant checks the named cells of the named rows.
func catWant(t *testing.T, table string, rows map[string]map[string]tables.Cell, want map[string]map[string]tables.Cell) {
	t.Helper()
	for id, cells := range want {
		got, ok := rows[id]
		if !ok {
			ids := make([]string, 0, len(rows))
			for k := range rows {
				ids = append(ids, k)
			}
			sort.Strings(ids)
			t.Errorf("%s: no row %s in %v", table, id, ids)
			continue
		}
		for k, w := range cells {
			if got[k] != w {
				t.Errorf("%s %s %s = %#v, want %#v", table, id, k, got[k], w)
			}
		}
	}
}

func catColumns(t *testing.T, id string) []string {
	t.Helper()
	var out []string
	for _, c := range catTable(t, id).Columns {
		out = append(out, c.Key)
	}
	return out
}

func gi(n int64) int64 { return n << 30 }
