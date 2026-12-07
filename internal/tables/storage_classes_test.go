package tables_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/tables"
)

func sc(name, provisioner, annotations, params string) string {
	return `{"metadata":{"name":"` + name + `"` + prefixComma(annotations) + `},"provisioner":"` + provisioner + `","reclaimPolicy":"Delete","volumeBindingMode":"Immediate","allowVolumeExpansion":true,"parameters":{` + params + `}}`
}

const (
	rbd  = "openshift-storage.rbd.csi.ceph.com"
	cfs  = "openshift-storage.cephfs.csi.ceph.com"
	vpcb = "vpc.block.csi.ibm.io"
)

func TestStorageClassesTableColumns(t *testing.T) {
	tbl := storTable(t, "storageClasses")
	all, defaults := storeColumnKeys(tbl)
	want := []string{"name", "provisioner", "default", "virtDefault", "reclaimPolicy", "volumeBindingMode", "allowExpansion", "pvcCount", "requested",
		"capacity", "used", "free", "pool", "sharedPoolWith", "poolNote", "accessModes", "volumeMode", "cloneStrategy", "console"}
	if !sameList(all, want) {
		t.Fatalf("columns %v, want %v", all, want)
	}
	for _, k := range []string{"name", "provisioner", "default", "virtDefault", "pvcCount", "requested", "sharedPoolWith"} {
		if !contains(defaults, k) {
			t.Errorf("%s should be visible by default", k)
		}
	}
	for _, k := range []string{"capacity", "used", "free"} {
		if contains(defaults, k) {
			t.Errorf("%s is always not known until pool usage is read (T14); it is not a default column", k)
		}
	}
	if tbl.RVSheet != "vDatastore" || tbl.Needs != resSC {
		t.Errorf("sheet %q needs %q", tbl.RVSheet, tbl.Needs)
	}
	c, _ := tbl.Column("sharedPoolWith")
	if !strings.Contains(c.Help, "100") {
		t.Errorf("the shared pool help must explain why usage can pass 100 %%: %q", c.Help)
	}
}

func TestDefaultAndVirtDefaultComeFromTheAnnotations(t *testing.T) {
	s := storeSnap{objs: map[string][]string{resSC: {
		sc("a", rbd, `"annotations":{"storageclass.kubernetes.io/is-default-class":"true"}`, ""),
		sc("b", rbd, `"annotations":{"storageclass.beta.kubernetes.io/is-default-class":"true"}`, ""),
		sc("c", rbd, `"annotations":{"storageclass.kubevirt.io/is-default-virt-class":"true","storageclass.kubernetes.io/is-default-class":"false"}`, ""),
		sc("d", rbd, "", ""),
	}}}.snap(t)
	for name, want := range map[string][2]string{"a": {"Yes", "No"}, "b": {"Yes", "No"}, "c": {"No", "Yes"}, "d": {"No", "No"}} {
		c := storeCells(t, "storageClasses", s, name)
		if c["default"] != want[0] || c["virtDefault"] != want[1] {
			t.Errorf("%s: default %v virtDefault %v, want %v", name, c["default"], c["virtDefault"], want)
		}
	}
}

func TestClassFieldsAndNoCapacityUntilPoolUsageIsRead(t *testing.T) {
	s := storeSnap{objs: map[string][]string{resSC: {sc("a", rbd, "", "")}}}.snap(t)
	c := storeCells(t, "storageClasses", s, "a")
	wantCells(t, "a", c, map[string]tables.Cell{"provisioner": rbd, "reclaimPolicy": "Delete", "volumeBindingMode": "Immediate", "allowExpansion": "Yes"})
	for _, k := range []string{"capacity", "used", "free"} {
		if c[k] != nil {
			t.Errorf("%s = %#v: nothing here reads pool usage, so it is not known, never 0", k, c[k])
		}
	}
	bare := storeSnap{objs: map[string][]string{resSC: {`{"metadata":{"name":"x"},"provisioner":"p"}`}}}.snap(t)
	b := storeCells(t, "storageClasses", bare, "x")
	if b["reclaimPolicy"] != nil || b["allowExpansion"] != nil || b["volumeBindingMode"] != nil {
		t.Errorf("fields the class does not say are not known: %v", b)
	}
}

func TestPVCCountAndRequestedAddUpTheClassesClaims(t *testing.T) {
	s := storeSnap{objs: map[string][]string{
		resSC: {sc("fast", rbd, "", ""), sc("empty", rbd, "", "")},
		resPVC: {
			jsonPVC("a", "x", "", `"storageClassName":"fast"`, ""), jsonPVC("a", "y", "", `"storageClassName":"fast"`, ""),
			jsonPVC("b", "z", "", `"storageClassName":"fast","resources":{"requests":{"storage":"5Gi"}}`, ""),
			jsonPVC("b", "other", "", `"storageClassName":"unlisted"`, ""),
		},
	}}.snap(t)
	f := storeCells(t, "storageClasses", s, "fast")
	if f["pvcCount"] != int64(3) || f["requested"] != int64(25)<<30 {
		t.Errorf("fast: count %v requested %v, want 3 and 25 GiB", f["pvcCount"], f["requested"])
	}
	e := storeCells(t, "storageClasses", s, "empty")
	if e["pvcCount"] != int64(0) || e["requested"] != int64(0) {
		t.Errorf("a class with no claims has none, and none is 0 here because the claims were read: %v %v", e["pvcCount"], e["requested"])
	}
}

func TestCountsAreNotKnownWhenTheClaimsOfEveryNamespaceWereNotRead(t *testing.T) {
	objs := map[string][]string{resSC: {sc("fast", rbd, "", "")}, resPVC: {jsonPVC("a", "x", "", `"storageClassName":"fast"`, "")}}
	for name, st := range map[string]storeSnap{
		"limited user": {objs: objs, limited: []string{"a"}},
		"refused":      {objs: objs, refused: []string{resPVC}},
	} {
		c := storeCells(t, "storageClasses", st.snap(t), "fast")
		if c["pvcCount"] != nil || c["requested"] != nil {
			t.Errorf("%s: count %v requested %v: a partial count would read as the truth", name, c["pvcCount"], c["requested"])
		}
	}
}

func TestTwoClassesOnOneCephPoolNameEachOtherSoOver100PercentIsExplained(t *testing.T) {
	const pool = `"clusterID":"openshift-storage","pool":"ocs-storagecluster-cephblockpool"`
	s := storeSnap{objs: map[string][]string{resSC: {
		sc("rbd-virt", rbd, "", pool),
		sc("rbd-plain", rbd, "", pool),
		sc("rbd-third", rbd, "", pool),
		sc("rbd-other-pool", rbd, "", `"clusterID":"openshift-storage","pool":"fast-pool"`),
		sc("rbd-other-cluster", rbd, "", `"clusterID":"second","pool":"ocs-storagecluster-cephblockpool"`),
		sc("fs-a", cfs, "", `"clusterID":"openshift-storage","fsName":"ocs-storagecluster-cephfilesystem"`),
		sc("fs-b", cfs, "", `"clusterID":"openshift-storage","fsName":"ocs-storagecluster-cephfilesystem","pool":"ocs-storagecluster-cephfilesystem-data0"`),
		sc("fs-c", cfs, "", `"clusterID":"openshift-storage","fsName":"ocs-storagecluster-cephfilesystem"`),
		sc("block", vpcb, "", `"profile":"10iops-tier"`),
		sc("no-params", rbd, "", ""),
	}}}.snap(t)
	rows := storeRows(t, "storageClasses", s)
	if got := rows["rbd-virt"]["sharedPoolWith"]; got != "rbd-plain, rbd-third" {
		t.Errorf("rbd-virt shares with %v, want rbd-plain, rbd-third", got)
	}
	if got := rows["rbd-plain"]["sharedPoolWith"]; got != "rbd-third, rbd-virt" {
		t.Errorf("rbd-plain shares with %v", got)
	}
	note, _ := rows["rbd-virt"]["poolNote"].(string)
	for _, w := range []string{"ocs-storagecluster-cephblockpool", "rbd-plain", "rbd-third", "100"} {
		if !strings.Contains(note, w) {
			t.Errorf("the note %q does not say %q", note, w)
		}
	}
	if rows["rbd-virt"]["pool"] != "openshift-storage/ocs-storagecluster-cephblockpool" {
		t.Errorf("pool = %v", rows["rbd-virt"]["pool"])
	}
	// A pool alone, another cluster's pool of the same name, and another pool are not shared.
	for _, name := range []string{"rbd-other-pool", "rbd-other-cluster"} {
		if rows[name]["sharedPoolWith"] != "none" || rows[name]["poolNote"] != nil {
			t.Errorf("%s: shares %v note %v, want none", name, rows[name]["sharedPoolWith"], rows[name]["poolNote"])
		}
	}
	// A CephFS file system is shared by classes on the same file system, whatever data pool one names.
	if got := rows["fs-a"]["sharedPoolWith"]; got != "fs-c" {
		t.Errorf("fs-a shares with %v, want fs-c: fs-b names a data pool, which is a different pool", got)
	}
	// Not Ceph, or no parameters to tell by: not known, never "none".
	for _, name := range []string{"block", "no-params"} {
		if rows[name]["sharedPoolWith"] != nil || rows[name]["pool"] != nil {
			t.Errorf("%s: sharedPoolWith %v pool %v, want not known", name, rows[name]["sharedPoolWith"], rows[name]["pool"])
		}
	}
}

func TestTheStorageProfileGivesAccessModesVolumeModeAndCloneStrategy(t *testing.T) {
	s := storeSnap{objs: map[string][]string{
		resSC: {sc("a", rbd, "", ""), sc("b", rbd, "", ""), sc("c", rbd, "", "")},
		resSP: {
			`{"metadata":{"name":"a"},"status":{"cloneStrategy":"csi-clone","claimPropertySets":[{"accessModes":["ReadWriteMany"],"volumeMode":"Block"},{"accessModes":["ReadWriteOnce"],"volumeMode":"Filesystem"}]}}`,
			`{"metadata":{"name":"b"},"spec":{"cloneStrategy":"copy"},"status":{"cloneStrategy":"snapshot"}}`,
		},
	}}.snap(t)
	a := storeCells(t, "storageClasses", s, "a")
	wantCells(t, "a", a, map[string]tables.Cell{"accessModes": "ReadWriteMany (Block), ReadWriteOnce (Filesystem)", "volumeMode": "Block, Filesystem", "cloneStrategy": "csi-clone"})
	if got := storeCells(t, "storageClasses", s, "b")["cloneStrategy"]; got != "copy" {
		t.Errorf("a clone strategy set on the profile's spec overrides the detected one: %v", got)
	}
	c := storeCells(t, "storageClasses", s, "c")
	for _, k := range []string{"accessModes", "volumeMode", "cloneStrategy"} {
		if c[k] != nil {
			t.Errorf("c %s = %v: no profile for this class", k, c[k])
		}
	}
}

func TestStorageClassesAreNotInstalledOrRefusedLikeAnyTable(t *testing.T) {
	if st := storTable(t, "storageClasses").State(storeSnap{refused: []string{resSC}}.snap(t)); st.Kind != tables.StateRefused {
		t.Errorf("%+v", st)
	}
}
