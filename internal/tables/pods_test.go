package tables_test

import (
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

func mounts(ns, name, phase string, claims ...string) string {
	vols := ""
	for i, c := range claims {
		if i > 0 {
			vols += ","
		}
		vols += `{"persistentVolumeClaim":{"claimName":"` + c + `"}}`
	}
	return `{"metadata":{"name":"` + name + `","namespace":"` + ns + `"},"spec":{"volumes":[` + vols + `]},"status":{"phase":"` + phase + `"}}`
}

// virt-handler is told from the other pods by its namespace and label.
func TestVirtHandlerIsFoundAmongAllPodsByNamespaceAndLabel(t *testing.T) {
	handler := `{"metadata":{"name":"virt-handler-a","namespace":"openshift-cnv","labels":{"kubevirt.io":"virt-handler"}},"spec":{"nodeName":"n1"},"status":{"phase":"Running","conditions":[{"type":"Ready","status":"True"}]}}`
	other := `{"metadata":{"name":"app","namespace":"shop"},"spec":{"nodeName":"n2"},"status":{"phase":"Running","conditions":[{"type":"Ready","status":"True"}]}}`
	impostor := `{"metadata":{"name":"virt-handler-x","namespace":"shop","labels":{"kubevirt.io":"virt-handler"}},"spec":{"nodeName":"n2"},"status":{"phase":"Running","conditions":[{"type":"Ready","status":"True"}]}}`
	c := nodeSnap{scope: fullRead, nodes: []string{`{"metadata":{"name":"n1"}}`, `{"metadata":{"name":"n2"}}`}, pods: []string{handler, other, impostor}}.rows(t)
	got := map[string]tables.Cell{}
	for _, r := range c {
		got[r.ID] = r.Cells["virtHandler"]
	}
	if got["n1"] != "Ready" || got["n2"] != "Missing" {
		t.Errorf("virtHandler %v: another pod on a node, or a look-alike outside openshift-cnv, is not virt-handler", got)
	}
}

func TestVirtHandlerIsNotKnownToAUserWhoDidNotReadEveryNamespace(t *testing.T) {
	c := nodeSnap{scope: snapshot.Scope{Namespaces: []string{"a"}}, nodes: []string{`{"metadata":{"name":"n1"}}`}, pods: []string{mounts("a", "p", "Running")}}.cells(t)
	if c["virtHandler"] != nil {
		t.Errorf("%v: openshift-cnv was not read, so virt-handler cannot be called Missing", c["virtHandler"])
	}
}

func TestAClaimAPodMountsIsUsedAndNamesThePod(t *testing.T) {
	s := storeSnap{objs: map[string][]string{
		resPVC:         {jsonPVC("n", "db-data", "", "", ""), jsonPVC("n", "done", "", "", ""), jsonPVC("n", "elsewhere", "", "", "")},
		snapshotResVMs: {}, snapshot.ResPods: {mounts("n", "db-0", "Running", "db-data"), mounts("n", "job-1", "Succeeded", "done"), mounts("other", "x", "Running", "elsewhere")},
	}}.snap(t)
	c := storeCells(t, "pvcs", s, "n/db-data")
	if c["orphan"] != "No" || c["orphanReason"] != "Used by pod db-0." {
		t.Errorf("db-data: %v %v", c["orphan"], c["orphanReason"])
	}
	// A finished pod no longer mounts anything; a pod of another namespace never mounts this one.
	for _, row := range []string{"n/done", "n/elsewhere"} {
		if got := storeCells(t, "pvcs", s, row)["orphan"]; got == "No" {
			t.Errorf("%s: orphan No, but no running pod of its namespace mounts it", row)
		}
	}
}

func TestAnApplicationClaimNoPodMountsIsForReviewAndADiskClaimIsAnOrphan(t *testing.T) {
	s := storeSnap{objs: map[string][]string{
		resPVC:         {jsonPVC("n", "app", "", "", ""), jsonPVC("n", "leftover", cdiMeta, "", "")},
		snapshotResVMs: {}, snapshot.ResPods: {mounts("n", "unrelated", "Running")},
	}}.snap(t)
	if c := storeCells(t, "pvcs", s, "n/app"); c["orphan"] != "Review" || c["category"] != "App data" {
		t.Errorf("app: %v (%v): a scaled-down workload may mount it later, so it is for review, not an orphan", c["orphan"], c["orphanReason"])
	}
	if got := storeCells(t, "pvcs", s, "n/leftover")["orphan"]; got != "Yes" {
		t.Errorf("leftover: %v", got)
	}
}

func TestWithoutPodsReadAnUnreferencedClaimIsNotKnown(t *testing.T) {
	for name, st := range map[string]storeSnap{
		"refused": {objs: map[string][]string{resPVC: {jsonPVC("n", "leftover", cdiMeta, "", "")}}, refused: []string{snapshot.ResPods}},
	} {
		s := st.snap(t)
		s.Objects[snapshotResVMs] = nil
		c := storeCells(t, "pvcs", s, "n/leftover")
		if c["orphan"] != nil {
			t.Errorf("%s: orphan %v: a pod may mount it and pods were not read", name, c["orphan"])
		}
	}
}
