package tables_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// Kind ids the storage tables read.
const (
	resPVC   = "persistentvolumeclaims"
	resPV    = "persistentvolumes"
	resSC    = "storageclasses.storage.k8s.io"
	resSP    = "storageprofiles.cdi.kubevirt.io"
	resDV    = "datavolumes.cdi.kubevirt.io"
	resDS    = "datasources.cdi.kubevirt.io"
	resDIC   = "dataimportcrons.cdi.kubevirt.io"
	resPlans = "plans.forklift.konveyor.io"
	resMigs  = "migrations.forklift.konveyor.io"

	snapshotResVMs = snapshot.ResVMs
)

// storeSnap builds a snapshot of the storage kinds from JSON objects, by kind
// id. A kind named in objs is read (even with no objects); a kind in missing is
// not served by the cluster; scope is a full-read user's unless set.
type storeSnap struct {
	objs    map[string][]string
	missing []string
	refused []string
	limited []string // when set, a limited user's namespaces
}

func (s storeSnap) snap(t *testing.T) *snapshot.Snapshot {
	t.Helper()
	out := &snapshot.Snapshot{Missing: s.missing, Scope: snapshot.Scope{FullRead: s.limited == nil, Namespaces: s.limited}, Objects: map[string][]snapshot.Object{}}
	for id, items := range s.objs {
		out.Objects[id] = objs(t, items...)
	}
	for _, r := range s.refused {
		out.Scope.Refusals = append(out.Scope.Refusals, snapshot.Refusal{Resource: r, Verb: "list"})
	}
	return out
}

func storTable(t *testing.T, id string) tables.Table {
	t.Helper()
	tbl, ok := tables.Get(id)
	if !ok {
		t.Fatalf("table %s is not registered", id)
	}
	return tbl
}

// storeRows returns the table's rows by row id.
func storeRows(t *testing.T, id string, s *snapshot.Snapshot) map[string]map[string]tables.Cell {
	t.Helper()
	out := map[string]map[string]tables.Cell{}
	for _, r := range storTable(t, id).Rows(s) {
		out[r.ID] = r.Cells
	}
	return out
}

func storeCells(t *testing.T, id string, s *snapshot.Snapshot, row string) map[string]tables.Cell {
	t.Helper()
	rows := storeRows(t, id, s)
	c, ok := rows[row]
	if !ok {
		t.Fatalf("no row %q in %s: %v", row, id, keysOf(rows))
	}
	return c
}

func keysOf[V any](m map[string]V) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

func storeColumnKeys(tbl tables.Table) (all, defaults []string) {
	for _, c := range tbl.Columns {
		all = append(all, c.Key)
		if c.Default {
			defaults = append(defaults, c.Key)
		}
	}
	return
}

func sameList(got, want []string) bool { return strings.Join(got, ",") == strings.Join(want, ",") }

func wantCells(t *testing.T, what string, got map[string]tables.Cell, want map[string]tables.Cell) {
	t.Helper()
	for k, w := range want {
		if got[k] != w {
			t.Errorf("%s: %s = %#v, want %#v", what, k, got[k], w)
		}
	}
}

// ---- object builders --------------------------------------------------------

func jsonPVC(ns, name, meta, spec, status string) string {
	join := func(parts ...string) string {
		var keep []string
		for _, p := range parts {
			if p != "" {
				keep = append(keep, p)
			}
		}
		return strings.Join(keep, ",")
	}
	return fmt.Sprintf(`{"metadata":{"name":%q,"namespace":%q%s},"spec":{%s},"status":{%s}}`, name, ns, prefixComma(meta), join(defaultRequest(spec), spec), status)
}

func defaultRequest(spec string) string {
	if strings.Contains(spec, `"resources"`) {
		return ""
	}
	return `"resources":{"requests":{"storage":"10Gi"}}`
}

func prefixComma(s string) string {
	if s == "" {
		return ""
	}
	return "," + s
}

// A claim the cluster made for a data volume: CDI's annotation and an owner.
const cdiMeta = `"annotations":{"cdi.kubevirt.io/storage.contentType":"kubevirt"}`

func storeVM(ns, name, volumes string) string {
	return fmt.Sprintf(`{"metadata":{"name":%q,"namespace":%q},"spec":{"template":{"spec":{"volumes":[%s]}}}}`, name, ns, volumes)
}
