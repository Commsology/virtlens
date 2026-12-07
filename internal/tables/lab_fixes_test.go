package tables_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func labSnapshot(t *testing.T) *snapshot.Snapshot {
	t.Helper()
	b, err := fixtures.ReadFile("../../fixtures/lab-2026-11-21.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	return b.Snapshot()
}

// Raw objects (21 November 2026 recapture): the data volumes ns-02/obj-2114 and
// ns-30/obj-2113 set no storage class (spec.storage has only a size), and the claims of the same names carry
// ocs-storagecluster-ceph-rbd-virtualization, which CDI chose.
func TestADataVolumeWithoutAClassShowsTheClassOfItsBoundClaim(t *testing.T) {
	s := labSnapshot(t)
	for _, id := range []string{"ns-02/obj-2114", "ns-30/obj-2113"} {
		c := storeCells(t, "dataVolumes", s, id)
		if c["storageClass"] != "ocs-storagecluster-ceph-rbd-virtualization" {
			t.Errorf("%s: storage class %v, want the claim's class", id, c["storageClass"])
		}
	}
	col, _ := storTable(t, "dataVolumes").Column("storageClass")
	if !strings.Contains(col.Help, "claim") {
		t.Errorf("the cell help must say the class can come from the bound claim: %q", col.Help)
	}
}

func TestADataVolumeThatSetsAClassKeepsItAndOneWithNoClaimStaysNotKnown(t *testing.T) {
	s := storeSnap{objs: map[string][]string{
		resPVC: {jsonPVC("n", "a", cdiMeta, `"storageClassName":"from-claim"`, "")},
		resDV: {
			`{"metadata":{"name":"a","namespace":"n"},"spec":{"storage":{"storageClassName":"from-spec"}}}`,
			`{"metadata":{"name":"b","namespace":"n"},"spec":{"storage":{}}}`,
		},
	}}.snap(t)
	if got := storeCells(t, "dataVolumes", s, "n/a")["storageClass"]; got != "from-spec" {
		t.Errorf("a: %v, the data volume's own class wins", got)
	}
	if got := storeCells(t, "dataVolumes", s, "n/b")["storageClass"]; got != nil {
		t.Errorf("b: %v, no class anywhere is not known", got)
	}
}

// The OVN-Kubernetes default network attachment definition has config type
// ovn-k8s-cni-overlay and no role or topology: it is the cluster default network.
func TestTheDefaultOVNNetworkIsThePrimaryClusterDefaultNotSecondary(t *testing.T) {
	c := cellsOf(t, "networks", labSnapshot(t))["NAD/openshift-ovn-kubernetes/default"]
	if c["role"] != "primary (cluster default)" {
		t.Errorf("role %v", c["role"])
	}
}

func TestAnOVNNADThatNamesNoRoleButIsNotTheDefaultStaysSecondary(t *testing.T) {
	nad := `{"metadata":{"name":"extra","namespace":"team"},"spec":{"config":"{\"type\":\"ovn-k8s-cni-overlay\",\"topology\":\"localnet\",\"netAttachDefName\":\"team/extra\"}"}}`
	rows := netSnap{nads: []string{nad}}.rows(t, "networks")
	if got := rows["NAD/team/extra"]["role"]; got != "secondary" {
		t.Errorf("role %v", got)
	}
}

// Raw objects: ns-24/obj-800 is a registry import; 33 data volumes in ns-24 copy
// from it with spec.source.pvc. It has no VM of its own.
func TestAClaimDataVolumesCloneFromIsACloneSourceAndIsNotAnOrphan(t *testing.T) {
	c := storeCells(t, "pvcs", labSnapshot(t), "ns-24/obj-800")
	if c["category"] != "Clone source (33 disks cloned from it)" || c["orphan"] != "No" {
		t.Errorf("category %v orphan %v (%v)", c["category"], c["orphan"], c["orphanReason"])
	}
}

func TestAClaimAVMTemplateOrADataSourceCloneReachesIsACloneSource(t *testing.T) {
	vm := `{"metadata":{"name":"vm","namespace":"n"},"spec":{"dataVolumeTemplates":[{"metadata":{"name":"vm-root"},"spec":{"source":{"pvc":{"namespace":"n","name":"base"}}}}]}}`
	s := storeSnap{objs: map[string][]string{
		snapshotResVMs: {vm},
		resPVC:         {jsonPVC("n", "base", cdiMeta, "", ""), jsonPVC("n", "viads", cdiMeta, "", "")},
		resDS:          {`{"metadata":{"name":"gold","namespace":"n"},"spec":{"source":{"pvc":{"name":"viads"}}}}`},
		resDV: {
			`{"metadata":{"name":"x1","namespace":"n"},"spec":{"sourceRef":{"kind":"DataSource","name":"gold"}}}`,
			`{"metadata":{"name":"x2","namespace":"n"},"spec":{"sourceRef":{"kind":"DataSource","name":"gold"}}}`,
		},
	}}.snap(t)
	base := storeCells(t, "pvcs", s, "n/base")
	if base["category"] != "Clone source (1 disk cloned from it)" || base["orphan"] != "No" {
		t.Errorf("base: %v %v %v", base["category"], base["orphan"], base["orphanReason"])
	}
}

func TestACloneSourceUsedByAVMStaysAVMDisk(t *testing.T) {
	vm := `{"metadata":{"name":"vm","namespace":"n"},"spec":{"template":{"spec":{"volumes":[{"name":"root","persistentVolumeClaim":{"claimName":"base"}}]}}}}`
	s := storeSnap{objs: map[string][]string{
		snapshotResVMs: {vm},
		resPVC:         {jsonPVC("n", "base", cdiMeta, "", "")},
		resDV:          {`{"metadata":{"name":"copy","namespace":"n"},"spec":{"source":{"pvc":{"namespace":"n","name":"base"}}}}`},
	}}.snap(t)
	if got := storeCells(t, "pvcs", s, "n/base")["category"]; got != "VM disk" {
		t.Errorf("category %v", got)
	}
}

// Raw objects: vm-044's second guest interface is "Loopback Pseudo-Interface 1"
// and carries 198.18.0.4 and 2001:db8::14 (sanitised loopback addresses); its
// first, "Ethernet", carries 198.18.0.34.
func TestAGuestLoopbackInterfaceAddsNoAddressToTheVM(t *testing.T) {
	c := storeCells(t, "vms", labSnapshot(t), "ns-23/vm-044")
	if c["ips"] != "198.18.0.34" || c["ip"] != "198.18.0.34" {
		t.Errorf("ips %v ip %v", c["ips"], c["ip"])
	}
}

func TestLoopbackAddressesAndLoopbackNamedInterfacesAreLeftOutOfEveryIPColumn(t *testing.T) {
	vm := vmWith("v", `{"name":"a","bridge":{}}`, `{"name":"a","pod":{}}`)
	vmi := vmiWith("v", `{"name":"a","ipAddress":"127.0.0.1","ipAddresses":["127.0.0.1","::1","10.1.1.1","2001:db8::7"]},
	  {"interfaceName":"lo","ipAddress":"10.9.9.9"},{"interfaceName":"Loopback Pseudo-Interface 1","ipAddress":"10.8.8.8","ipAddresses":["10.8.8.8"]}`)
	n := netSnap{vms: []string{vm}, vmis: []string{vmi}}
	nic := n.rows(t, "nics")["team/v/a"]
	if nic["ipv4"] != "10.1.1.1" || nic["ipv6"] != "2001:db8::7" {
		t.Errorf("nics: ipv4 %v ipv6 %v", nic["ipv4"], nic["ipv6"])
	}
	v := n.rows(t, "vms")["team/v"]
	if v["ips"] != "10.1.1.1, 2001:db8::7" || v["ip"] != "10.1.1.1" {
		t.Errorf("vms: ips %v ip %v", v["ips"], v["ip"])
	}
}

// Raw objects: vm-044 (ns-23) has no dataVolumeTemplates; its root volume is the
// data volume ns-23/obj-1971, whose spec.source.pvc is ns-02/obj-2114.
func TestAVMWhoseRootDataVolumeWasClonedIsClonedEvenWithoutATemplate(t *testing.T) {
	c := storeCells(t, "vms", labSnapshot(t), "ns-23/vm-044")
	if c["source"] != "Cloned from ns-02/obj-2114" {
		t.Errorf("source %v", c["source"])
	}
}

func TestACloneIsFoundFromTheClaimsCDIAnnotationWhenNoDataVolumeIsRead(t *testing.T) {
	vm := `{"metadata":{"name":"v","namespace":"n"},"spec":{"template":{"spec":{"domain":{"devices":{"disks":[{"name":"root","bootOrder":1}]}},"volumes":[{"name":"root","persistentVolumeClaim":{"claimName":"v-root"}}]}}}}`
	pvc := jsonPVC("n", "v-root", `"annotations":{"k8s.io/CloneRequest":"other/golden"}`, "", "")
	s := storeSnap{objs: map[string][]string{snapshotResVMs: {vm}, resPVC: {pvc}}}.snap(t)
	if got := storeCells(t, "vms", s, "n/v")["source"]; got != "Cloned from other/golden" {
		t.Errorf("source %v", got)
	}
}

func TestAnUnclonedRootDiskIsStillCreated(t *testing.T) {
	vm := `{"metadata":{"name":"v","namespace":"n"},"spec":{"template":{"spec":{"volumes":[{"name":"root","persistentVolumeClaim":{"claimName":"v-root"}}]}}}}`
	s := storeSnap{objs: map[string][]string{snapshotResVMs: {vm}, resPVC: {jsonPVC("n", "v-root", cdiMeta, "", "")}}}.snap(t)
	if got := storeCells(t, "vms", s, "n/v")["source"]; got != "Created" {
		t.Errorf("source %v", got)
	}
}

func TestTheReviewReasonSaysPodBecauseAPendingPodCountsAsAUser(t *testing.T) {
	for id, c := range storeRows(t, "pvcs", labSnapshot(t)) {
		if r, _ := c["orphanReason"].(string); strings.Contains(r, "running pod") {
			t.Errorf("%s: %q", id, r)
		}
	}
	rows := storeRows(t, "pvcs", labSnapshot(t))
	n := 0
	for _, c := range rows {
		if c["orphan"] == "Review" {
			n++
		}
	}
	if n != 35 {
		t.Errorf("%d Review claims, want the 35 kube-system file shares", n)
	}
}
