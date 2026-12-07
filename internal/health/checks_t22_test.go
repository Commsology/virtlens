package health

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/metrics/fakeprom"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// The node, storage, platform and backup checks. Each has, as the VM checks do,
// a case where it fires, one where it must not, and one where an input is
// missing and it must say so. Checks that read a table of the registry
// (ND004, ST001, ST003, ST004, ST005, ST008, PL001) read the rows set here by
// withTable; the tables package tests them against real tables.

var fakeTables map[string]Table

func withTable(id string, state string, rows ...map[string]any) func(w *world) {
	return func(w *world) { fakeTables[id] = Table{Rows: rows, State: state} }
}

func refusedTable(id string) func(w *world) {
	return func(w *world) {
		fakeTables[id] = Table{State: TableRefused, Message: "Not readable: your rights do not allow listing something."}
	}
}

// node sets the conditions of node-1: every healthy one, with the changes. A
// value of "" removes the condition.
func node(change map[string]string) func(w *world) {
	return func(w *world) {
		vals := map[string]string{"Ready": "True", "MemoryPressure": "False", "DiskPressure": "False", "PIDPressure": "False"}
		for k, v := range change {
			vals[k] = v
		}
		var l L
		for _, k := range []string{"Ready", "MemoryPressure", "DiskPressure", "PIDPressure", "NetworkUnavailable"} {
			if v := vals[k]; v != "" {
				l = append(l, M{"type": k, "status": v})
			}
		}
		set(w.nodes[0], l, "status", "conditions")
	}
}

func related(n int) func(t *testing.T, f []Finding) {
	return func(t *testing.T, f []Finding) {
		t.Helper()
		if len(f[0].Related) != n {
			t.Errorf("%d related objects, want %d: %+v", len(f[0].Related), n, f[0].Related)
		}
	}
}

func objectIs(kind, name string) func(t *testing.T, f []Finding) {
	return func(t *testing.T, f []Finding) {
		t.Helper()
		if f[0].Object.Kind != kind || f[0].Object.Name != name {
			t.Errorf("object %+v, want %s %s", f[0].Object, kind, name)
		}
	}
}

// variantSev checks the severity of the finding that has the variant.
func variantSev(variant string, want Severity) func(t *testing.T, f []Finding) {
	return func(t *testing.T, f []Finding) {
		t.Helper()
		for _, x := range f {
			if x.Variant == variant {
				if x.Severity != want {
					t.Errorf("finding %q has severity %s, want %s", variant, x.Severity, want)
				}
				return
			}
		}
		t.Errorf("no finding with variant %q", variant)
	}
}

func all(fs ...func(t *testing.T, f []Finding)) func(t *testing.T, f []Finding) {
	return func(t *testing.T, f []Finding) {
		t.Helper()
		for _, x := range fs {
			x(t, f)
		}
	}
}

func extra(id string, objs ...snapshot.Object) func(w *world) {
	return func(w *world) { w.extra[id] = append(w.extra[id], objs...) }
}

func workers(n int) func(w *world) {
	return func(w *world) {
		for i := 2; i <= n; i++ {
			w.nodes = append(w.nodes, snapshot.Object{"metadata": M{"name": "node-" + string(rune('0'+i)), "labels": M{"node-role.kubernetes.io/worker": ""}}})
		}
	}
}

func nnce(node, policy, typ, status string) snapshot.Object {
	return snapshot.Object{"metadata": M{"name": node + "." + policy, "labels": M{"nmstate.io/node": node, "nmstate.io/policy": policy}},
		"status": M{"conditions": L{M{"type": typ, "status": status, "reason": "FailedToConfigure"}}}}
}

func twoBusyVMs(a, b string) func(w *world) {
	return both(func(w *world) { w.addVM(w.clone("prod", "web2", nil)) },
		prom("m2-cpu-ready", []string{"namespace", "prod", "name", "web", a}, []string{"namespace", "prod", "name", "web2", b}))
}

func class(name, mode string, ann M) snapshot.Object {
	meta := M{"name": name}
	if ann != nil {
		meta["annotations"] = ann
	}
	return snapshot.Object{"metadata": meta, "volumeBindingMode": mode}
}

func cephClass(name, pool string) snapshot.Object {
	return snapshot.Object{"metadata": M{"name": name}, "provisioner": "openshift-storage.rbd.csi.ceph.com", "parameters": M{"clusterID": "x", "pool": pool}}
}

func pvcRow(status, class string, age time.Duration, vm string) map[string]any {
	r := M{"namespace": "prod", "name": "disk-1", "status": status, "storageClass": class, "created": ago(age), "vm": nil}
	if vm != "" {
		r["vm"] = vm
	}
	return r
}

func dataVolume(phase string, restarts int) snapshot.Object {
	return snapshot.Object{"metadata": M{"namespace": "prod", "name": "import-1"}, "status": M{"phase": phase, "restartCount": restarts}}
}

func event(reason string, age time.Duration, pod string) snapshot.Object {
	return snapshot.Object{"metadata": M{"namespace": "prod", "name": "e-" + reason + pod}, "type": "Warning", "reason": reason,
		"involvedObject": M{"kind": "Pod", "name": pod}, "lastTimestamp": ago(age), "count": 3}
}

const GiB = int64(1) << 30

var t22Cases = []tcase{
	// ND001
	{name: "Ready False", id: "ND001", edit: node(map[string]string{"Ready": "False"}), findings: 1, in: all(sev(SevError), objectIs("Node", "node-1"), related(1), said("Ready condition is False"), notSaid("stopped reporting"))},
	{name: "Ready Unknown: the kubelet stopped reporting", id: "ND001", edit: node(map[string]string{"Ready": "Unknown"}), findings: 1, in: all(sev(SevError), said("stopped reporting"), notSaid("Ready condition is False"))},
	{name: "Ready True", id: "ND001", edit: func(w *world) {}, findings: 0},
	{name: "cannot tell: the node reports no Ready condition", id: "ND001", edit: node(map[string]string{"Ready": ""}), findings: 0, notice: true},
	{name: "cannot tell: nodes not readable", id: "ND001", edit: refuse(snapshot.ResNodes), findings: 0, notice: true},

	// ND002
	{name: "memory pressure", id: "ND002", edit: node(map[string]string{"MemoryPressure": "True"}), findings: 1, in: all(sev(SevWarning), said("MemoryPressure"))},
	{name: "network unavailable", id: "ND002", edit: node(map[string]string{"NetworkUnavailable": "True"}), findings: 1, in: said("NetworkUnavailable")},
	{name: "no pressure", id: "ND002", edit: func(w *world) {}, findings: 0},
	{name: "network available", id: "ND002", edit: node(map[string]string{"NetworkUnavailable": "False"}), findings: 0},
	{name: "cannot tell: no pressure condition reported", id: "ND002", edit: node(map[string]string{"MemoryPressure": "", "DiskPressure": "", "PIDPressure": ""}), findings: 0, notice: true},
	{name: "cannot tell: nodes not readable", id: "ND002", edit: refuse(snapshot.ResNodes), findings: 0, notice: true},

	// ND003
	{name: "cordoned", id: "ND003", edit: func(w *world) { set(w.nodes[0], true, "spec", "unschedulable") }, findings: 1, in: all(sev(SevInfo), said("no new VMs"))},
	{name: "schedulable", id: "ND003", edit: func(w *world) { set(w.nodes[0], false, "spec", "unschedulable") }, findings: 0},
	{name: "cannot tell: nodes not readable", id: "ND003", edit: refuse(snapshot.ResNodes), findings: 0, notice: true},

	// ND004
	{name: "virt-handler missing", id: "ND004", edit: withTable("nodes", TableOK, M{"name": "node-1", "virtHandler": "Missing"}), findings: 1, in: all(sev(SevError), said("virt-handler", "missing"), objectIs("Node", "node-1"))},
	{name: "virt-handler not ready", id: "ND004", edit: withTable("nodes", TableOK, M{"name": "node-1", "virtHandler": "Not ready"}), findings: 1, in: said("not ready")},
	{name: "virt-handler ready", id: "ND004", edit: withTable("nodes", TableOK, M{"name": "node-1", "virtHandler": "Ready"}), findings: 0},
	{name: "cannot tell: the pods were not read, so the cell is not known", id: "ND004", edit: withTable("nodes", TableOK, M{"name": "node-1", "virtHandler": nil}), findings: 0, notice: true},
	{name: "cannot tell: nodes table not readable", id: "ND004", edit: refusedTable("nodes"), findings: 0, notice: true},

	// ND005
	{name: "enactment failing", id: "ND005", edit: extra(snapshot.ResNNCEs, nnce("node-1", "br-policy", "Failing", "True")), findings: 1, in: all(sev(SevWarning), said("br-policy"), objectIs("Node", "node-1"))},
	{name: "enactment available", id: "ND005", edit: extra(snapshot.ResNNCEs, nnce("node-1", "br-policy", "Available", "True")), findings: 0},
	{name: "NMState not installed", id: "ND005", edit: func(w *world) { w.missing = []string{snapshot.ResNNCEs} }, findings: 0},
	{name: "cannot tell: enactments not readable", id: "ND005", edit: refuse(snapshot.ResNNCEs), findings: 0, notice: true},

	// ND006
	{name: "two VMs wait 6 percent", id: "ND006", edit: twoBusyVMs("6", "7"), findings: 1, in: all(sev(SevWarning), said("2 VMs"), related(2), objectIs("Node", "node-1"))},
	{name: "one VM waits 6 percent: that is VM008's", id: "ND006", edit: twoBusyVMs("6", "1"), findings: 0},
	{name: "two VMs wait 5 percent", id: "ND006", edit: twoBusyVMs("5", "5"), findings: 0},
	{name: "cannot tell: no metrics", id: "ND006", edit: func(w *world) { w.nosamp = true }, findings: 0, notice: true},
	{name: "cannot tell: a VM has no figure", id: "ND006", edit: both(func(w *world) { w.addVM(w.clone("prod", "web2", nil)) },
		prom("m2-cpu-ready", []string{"namespace", "prod", "name", "web", "6"})), findings: 0, notice: true},

	// ST001
	{name: "Pending 20 minutes, immediate binding", id: "ST001", edit: both(extra(snapshot.ResStorageClasses, class("fast", "Immediate", nil)),
		withTable("pvcs", TableOK, pvcRow("Pending", "fast", 20*time.Minute, ""))), findings: 1, in: all(sev(SevError), said("Pending"))},
	{name: "Lost", id: "ST001", edit: withTable("pvcs", TableOK, pvcRow("Lost", "fast", time.Hour, "")), findings: 1, in: said("Lost")},
	{name: "Pending 20 minutes, waits for a consumer, a VM that runs uses it", id: "ST001", edit: both(extra(snapshot.ResStorageClasses, class("fast", "WaitForFirstConsumer", nil)),
		withTable("pvcs", TableOK, pvcRow("Pending", "fast", 20*time.Minute, "web"))), findings: 1, in: said("running VM")},
	{name: "Pending 20 minutes, waits for a consumer, nothing uses it", id: "ST001", edit: both(extra(snapshot.ResStorageClasses, class("fast", "WaitForFirstConsumer", nil)),
		withTable("pvcs", TableOK, pvcRow("Pending", "fast", 20*time.Minute, ""))), findings: 0},
	{name: "Pending 5 minutes", id: "ST001", edit: both(extra(snapshot.ResStorageClasses, class("fast", "Immediate", nil)),
		withTable("pvcs", TableOK, pvcRow("Pending", "fast", 5*time.Minute, ""))), findings: 0},
	{name: "Pending 20 minutes, the claim names no class and the default waits for a consumer", id: "ST001", edit: both(extra(snapshot.ResStorageClasses, class("dflt", "WaitForFirstConsumer", M{"storageclass.kubernetes.io/is-default-class": "true"})),
		extra(snapshot.ResPVCs, snapshot.Object{"metadata": M{"namespace": "prod", "name": "disk-1"}, "spec": M{}}),
		withTable("pvcs", TableOK, pvcRow("Pending", "", 20*time.Minute, ""))), findings: 0},
	{name: "Pending 20 minutes, an explicit empty class is no class, not the default", id: "ST001", edit: both(extra(snapshot.ResStorageClasses, class("dflt", "WaitForFirstConsumer", M{"storageclass.kubernetes.io/is-default-class": "true"})),
		extra(snapshot.ResPVCs, snapshot.Object{"metadata": M{"namespace": "prod", "name": "disk-1"}, "spec": M{"storageClassName": ""}}),
		withTable("pvcs", TableOK, pvcRow("Pending", "", 20*time.Minute, ""))), findings: 1, in: said("no storage class")},
	{name: "Bound", id: "ST001", edit: withTable("pvcs", TableOK, pvcRow("Bound", "fast", time.Hour, "web")), findings: 0},
	{name: "cannot tell: Pending, and its class cannot be read", id: "ST001", edit: withTable("pvcs", TableOK, pvcRow("Pending", "gone", 20*time.Minute, "")), findings: 0, notice: true},
	{name: "cannot tell: claims not readable", id: "ST001", edit: refusedTable("pvcs"), findings: 0, notice: true},

	// ST002
	{name: "data volume failed", id: "ST002", edit: extra(snapshot.ResDataVolumes, dataVolume("Failed", 0)), findings: 1, in: all(sev(SevError), said("failed"))},
	{name: "import restarted 4 times", id: "ST002", edit: extra(snapshot.ResDataVolumes, dataVolume("ImportInProgress", 4)), findings: 1, in: said("4 times")},
	{name: "import restarted 3 times", id: "ST002", edit: extra(snapshot.ResDataVolumes, dataVolume("ImportInProgress", 3)), findings: 0},
	{name: "data volume succeeded", id: "ST002", edit: extra(snapshot.ResDataVolumes, dataVolume("Succeeded", 0)), findings: 0},
	{name: "cannot tell: data volumes not readable", id: "ST002", edit: refuse(snapshot.ResDataVolumes), findings: 0, notice: true},

	// ST003
	{name: "an orphan of 2 GiB", id: "ST003", edit: withTable("pvcs", TableOK, M{"namespace": "prod", "name": "old", "orphan": "Yes", "orphanReason": "Nothing uses it.", "capacity": 2 * GiB}),
		findings: 1, in: all(sev(SevWarning), said("2 GiB", "Nothing uses it"), objectIs("PersistentVolumeClaim", "old"))},
	{name: "for review while a migration may be running", id: "ST003", edit: withTable("pvcs", TableOK, M{"namespace": "prod", "name": "mig", "orphan": "Review", "orphanReason": "Left by migration plan x.", "capacity": GiB}),
		findings: 1, in: all(sev(SevInfo), said("review"))},
	{name: "three claims for review are one line", id: "ST003", edit: withTable("pvcs", TableOK,
		M{"namespace": "prod", "name": "a", "orphan": "Review", "orphanReason": "x", "capacity": GiB}, M{"namespace": "prod", "name": "b", "orphan": "Review", "orphanReason": "x", "capacity": GiB},
		M{"namespace": "prod", "name": "c", "orphan": "Review", "orphanReason": "x", "capacity": GiB}), findings: 1, in: all(sev(SevInfo), related(3), said("3 claims", "3 GiB in all"))},
	{name: "in use", id: "ST003", edit: withTable("pvcs", TableOK, M{"namespace": "prod", "name": "web-root", "orphan": "No", "orphanReason": "Used by VM web.", "capacity": GiB}), findings: 0},
	{name: "cannot tell: the verdict is not known", id: "ST003", edit: withTable("pvcs", TableOK, M{"namespace": "prod", "name": "x", "orphan": nil, "orphanReason": "Not known: pods not read.", "capacity": GiB}), findings: 0, notice: true},
	{name: "cannot tell: claims not readable", id: "ST003", edit: refusedTable("pvcs"), findings: 0, notice: true},

	// ST004
	{name: "orphan content that frees 1 GiB", id: "ST004", edit: withTable("snapshotContents", TableOK, M{"name": "c1", "status": "Orphan", "freesSpace": "Yes", "size": GiB, "reason": "The VolumeSnapshot does not exist."}),
		findings: 1, in: all(sev(SevWarning), said("frees space", "1 GiB"))},
	{name: "orphan content that frees nothing", id: "ST004", edit: withTable("snapshotContents", TableOK, M{"name": "c1", "status": "Orphan", "freesSpace": "No", "size": GiB, "reason": "x"}),
		findings: 1, in: said("does not free space")},
	{name: "content waiting to be bound", id: "ST004", edit: withTable("snapshotContents", TableOK, M{"name": "c1", "status": "Waiting to be bound", "freesSpace": nil, "size": nil, "reason": "x"}), findings: 0},
	{name: "cannot tell: a user of contents could not be read", id: "ST004", edit: withTable("snapshotContents", TableOK, M{"name": "c1", "status": "Not known", "freesSpace": nil, "size": nil, "reason": "x"}), findings: 0, notice: true},
	{name: "cannot tell: contents not readable", id: "ST004", edit: refusedTable("snapshotContents"), findings: 0, notice: true},

	// ST005
	{name: "VM snapshot 31 days old", id: "ST005", edit: withTable("snapshots", TableOK, M{"name": "s1", "namespace": "prod", "kind": "VMSnapshot", "vm": "web", "age": int64(31 * 86400), "vmSnapshot": nil}),
		findings: 1, in: all(sev(SevWarning), said("31 days"))},
	{name: "VM snapshot 29 days old", id: "ST005", edit: withTable("snapshots", TableOK, M{"name": "s1", "namespace": "prod", "kind": "VMSnapshot", "vm": "web", "age": int64(29 * 86400), "vmSnapshot": nil}), findings: 0},
	{name: "a volume snapshot a VM snapshot manages is counted with it", id: "ST005", edit: withTable("snapshots", TableOK, M{"name": "v1", "namespace": "prod", "kind": "VolumeSnapshot", "vm": "web", "age": int64(40 * 86400), "vmSnapshot": "s1"}), findings: 0},
	{name: "a boot-source snapshot of the os-images namespace is kept by the cluster", id: "ST005", edit: withTable("snapshots", TableOK, M{"name": "fedora-1217", "namespace": "openshift-virtualization-os-images", "kind": "VolumeSnapshot", "vm": nil, "age": int64(56 * 86400), "vmSnapshot": nil}), findings: 0},
	{name: "cannot tell: the snapshot has no age", id: "ST005", edit: withTable("snapshots", TableOK, M{"name": "s1", "namespace": "prod", "kind": "VMSnapshot", "vm": "web", "age": nil, "vmSnapshot": nil}), findings: 0, notice: true},
	{name: "cannot tell: snapshots not readable", id: "ST005", edit: refusedTable("snapshots"), findings: 0, notice: true},

	// ST006
	{name: "two mount failures of a launcher pod", id: "ST006", edit: extra(snapshot.ResEvents, event("FailedMount", time.Hour, "virt-launcher-web-x7k2p"), event("FailedAttachVolume", 2*time.Hour, "virt-launcher-web-x7k2p")),
		findings: 1, in: all(sev(SevWarning), objectIs("VirtualMachine", "web"), said("2 events"))},
	{name: "an event of another reason", id: "ST006", edit: extra(snapshot.ResEvents, event("BackOff", time.Hour, "virt-launcher-web-x7k2p")), findings: 0},
	{name: "a mount failure 30 hours ago", id: "ST006", edit: extra(snapshot.ResEvents, event("FailedMount", 30*time.Hour, "virt-launcher-web-x7k2p")), findings: 0},
	{name: "cannot tell: events not readable", id: "ST006", edit: refuse(snapshot.ResEvents), findings: 0, notice: true},

	// ST007
	{name: "Ceph HEALTH_WARN with one raised check", id: "ST007", edit: both(extra(snapshot.ResStorageClasses, cephClass("ocs-rbd", "rbd")),
		prom("m15-ceph-health", []string{"1"}), prom("m15-ceph-health-detail", []string{"name", "OSD_DOWN", "severity", "HEALTH_WARN", "1"})),
		findings: 2, in: all(sev(SevWarning), said("HEALTH_WARN"), variantSev("health", SevWarning), variantSev("OSD_DOWN", SevWarning))},
	{name: "Ceph HEALTH_ERR with one raised check", id: "ST007", edit: both(extra(snapshot.ResStorageClasses, cephClass("ocs-rbd", "rbd")),
		prom("m15-ceph-health", []string{"2"}), prom("m15-ceph-health-detail", []string{"name", "OSD_FULL", "severity", "HEALTH_ERR", "1"})),
		findings: 2, in: all(sev(SevError), variantSev("health", SevError), variantSev("OSD_FULL", SevError))},
	{name: "Ceph series and no Ceph class", id: "ST007", edit: prom("m15-ceph-health", []string{"1"}), findings: 1, in: sev(SevWarning)},
	{name: "Ceph HEALTH_OK", id: "ST007", edit: both(extra(snapshot.ResStorageClasses, cephClass("ocs-rbd", "rbd")), prom("m15-ceph-health", []string{"0"})), findings: 0},
	{name: "no Ceph: no rows and no error", id: "ST007", edit: func(w *world) {}, findings: 0},
	{name: "cannot tell: a Ceph class and the health figure was not asked", id: "ST007", edit: extra(snapshot.ResStorageClasses, cephClass("ocs-rbd", "rbd")), findings: 0, notice: true},
	{name: "cannot tell: a Ceph class and Prometheus holds no Ceph health", id: "ST007", edit: both(extra(snapshot.ResStorageClasses, cephClass("ocs-rbd", "rbd")), prom("m15-ceph-health")), findings: 0, notice: true},
	{name: "cannot tell: a Ceph class and no metrics", id: "ST007", edit: both(extra(snapshot.ResStorageClasses, cephClass("ocs-rbd", "rbd")), func(w *world) { w.nosamp = true }), findings: 0, notice: true},

	// ST008
	{name: "pool 85 percent full", id: "ST008", edit: withTable("storageClasses", TableOK, M{"name": "ocs-rbd", "pool": "x/rbd", "capacity": 100 * GiB, "used": 85 * GiB, "free": 15 * GiB}),
		findings: 1, in: all(sev(SevWarning), said("85 %"), objectIs("StorageClass", "ocs-rbd"))},
	{name: "pool 95 percent full", id: "ST008", edit: withTable("storageClasses", TableOK, M{"name": "ocs-rbd", "pool": "x/rbd", "capacity": 100 * GiB, "used": 95 * GiB, "free": 5 * GiB}), findings: 1, in: sev(SevError)},
	{name: "pool exactly 80 percent full", id: "ST008", edit: withTable("storageClasses", TableOK, M{"name": "ocs-rbd", "pool": "x/rbd", "capacity": 100 * GiB, "used": 80 * GiB, "free": 20 * GiB}), findings: 0},
	{name: "two classes on one full pool give one finding", id: "ST008", edit: withTable("storageClasses", TableOK,
		M{"name": "a", "pool": "x/rbd", "capacity": 100 * GiB, "used": 90*GiB + 1, "free": 10 * GiB}, M{"name": "b", "pool": "x/rbd", "capacity": 100 * GiB, "used": 90*GiB + 1, "free": 10 * GiB}),
		findings: 1, in: all(related(2), said("a", "b"))},
	{name: "a class that is not Ceph", id: "ST008", edit: withTable("storageClasses", TableOK, M{"name": "other", "pool": nil, "capacity": nil, "used": nil, "free": nil}), findings: 0},
	{name: "cannot tell: a Ceph class with no pool figures", id: "ST008", edit: withTable("storageClasses", TableOK, M{"name": "ocs-rbd", "pool": "x/rbd", "capacity": nil, "used": nil, "free": nil}), findings: 0, notice: true},

	{name: "cannot tell: a Ceph class that names no pool", id: "ST008", edit: withTable("storageClasses", TableOK, M{"name": "ocs-rbd", "provisioner": "openshift-storage.rbd.csi.ceph.com", "pool": nil, "capacity": nil, "used": nil, "free": nil}), findings: 0, notice: true},
	{name: "the thresholds are said to be common defaults", id: "ST008", edit: withTable("storageClasses", TableOK, M{"name": "ocs-rbd", "pool": "x/rbd", "capacity": 100 * GiB, "used": 85 * GiB, "free": 15 * GiB}),
		findings: 1, in: said("common defaults, not read from the cluster")},

	// ST009
	{name: "no default virt class", id: "ST009", edit: extra(snapshot.ResStorageClasses, class("a", "Immediate", nil), class("b", "Immediate", M{"storageclass.kubernetes.io/is-default-class": "true"})),
		findings: 1, in: all(sev(SevInfo), said("b"))},
	{name: "a default virt class", id: "ST009", edit: extra(snapshot.ResStorageClasses, class("a", "Immediate", M{"storageclass.kubevirt.io/is-default-virt-class": "true"})), findings: 0},
	{name: "no classes at all", id: "ST009", edit: func(w *world) {}, findings: 0},
	{name: "cannot tell: classes not readable", id: "ST009", edit: refuse(snapshot.ResStorageClasses), findings: 0, notice: true},

	// PL001
	{name: "HyperConverged degraded", id: "PL001", edit: withTable("operators", TableOK, M{"kind": "HyperConverged", "name": "kubevirt-hyperconverged", "namespace": "openshift-cnv", "installed": "Installed", "status": "Degraded", "message": "a part is not ready"}),
		findings: 1, in: all(sev(SevError), said("HyperConverged", "a part is not ready"))},
	{name: "CDI unavailable", id: "PL001", edit: withTable("operators", TableOK, M{"kind": "CDI", "name": "cdi", "namespace": "", "installed": "Installed", "status": "Unavailable", "message": nil}), findings: 1, in: said("not available")},
	{name: "KubeVirt available", id: "PL001", edit: withTable("operators", TableOK, M{"kind": "KubeVirt", "name": "kv", "installed": "Installed", "status": "Available", "message": nil}), findings: 0},
	{name: "SSP progressing during an update", id: "PL001", edit: withTable("operators", TableOK, M{"kind": "SSP", "name": "ssp", "installed": "Installed", "status": "Progressing", "message": nil}), findings: 0},
	{name: "not installed", id: "PL001", edit: withTable("operators", TableOK, M{"kind": "HyperConverged", "installed": "Not installed", "status": nil}), findings: 0},
	{name: "cannot tell: an installed operator reports no status", id: "PL001", edit: withTable("operators", TableOK, M{"kind": "CDI", "name": "cdi", "installed": "Installed", "status": nil}), findings: 0, notice: true},
	{name: "cannot tell: a kind the user may not list", id: "PL001", edit: withTable("operators", TableOK, M{"kind": "SSP", "installed": nil, "status": nil}), findings: 0, notice: true},

	// PL002
	{name: "HCO health warning", id: "PL002", edit: prom("m18-hco-health", []string{"1"}), findings: 1, in: sev(SevWarning)},
	{name: "HCO health critical", id: "PL002", edit: prom("m18-hco-health", []string{"2"}), findings: 1, in: all(sev(SevError), said("critical"))},
	{name: "HCO health 0", id: "PL002", edit: func(w *world) {}, findings: 0},
	{name: "HCO not installed", id: "PL002", edit: both(func(w *world) { w.missing = []string{snapshot.ResHyperConverged} }, prom("m18-hco-health")), findings: 0},
	{name: "cannot tell: no metrics", id: "PL002", edit: func(w *world) { w.nosamp = true }, findings: 0, notice: true},
	{name: "cannot tell: the figure was not asked", id: "PL002", edit: func(w *world) { delete(w.prom, "m18-hco-health") }, findings: 0, notice: true},
	{name: "cannot tell: HCO is installed and Prometheus holds no figure", id: "PL002", edit: prom("m18-hco-health"), findings: 0, notice: true},

	// PL003
	{name: "a warning alert", id: "PL003", edit: alerts(firing("VirtHandlerDown", "warning", "warning", "kubevirt"), firing("VirtHandlerDown", "warning", "warning", "kubevirt")),
		findings: 1, in: all(sev(SevWarning), said("VirtHandlerDown", "2"))},
	{name: "a critical alert", id: "PL003", edit: alerts(firing("HAControlPlaneDown", "critical", "critical", "")), findings: 1, in: sev(SevError)},
	{name: "an alert whose operator health impact alone is critical", id: "PL003", edit: alerts(firing("X", "warning", "critical", "")), findings: 1, in: sev(SevError)},
	{name: "an alert with impact none", id: "PL003", edit: alerts(firing("Slow", "info", "none", "")), findings: 1, in: sev(SevInfo)},
	{name: "no alert firing", id: "PL003", edit: func(w *world) {}, findings: 0},
	{name: "a silenced alert is not firing", id: "PL003", edit: alerts(suppressed("VirtHandlerDown", "warning", "warning", "kubevirt")), findings: 0},
	{name: "an alert held back by an inhibition is not firing", id: "PL003", edit: alerts(suppressed("CDIDataImportCronOutdated", "info", "none", "kubevirt")), findings: 0},
	{name: "one instance silenced, one firing", id: "PL003", edit: alerts(firing("VirtHandlerDown", "warning", "warning", "kubevirt"), suppressed("VirtHandlerDown", "warning", "warning", "kubevirt")),
		findings: 1, in: all(said("1 instance", "1 more silenced"))},
	{name: "cannot tell: no metrics", id: "PL003", edit: func(w *world) { w.nosamp = true }, findings: 0, notice: true},
	{name: "cannot tell: Alertmanager was not read, so nothing is shown as firing", id: "PL003", edit: func(w *world) { delete(w.prom, metrics.AlertsID) }, findings: 0, notice: true},

	// PL004
	{name: "3 workers and no descheduler", id: "PL004", edit: workers(3), findings: 1, in: sev(SevInfo)},
	{name: "3 workers and a descheduler", id: "PL004", edit: both(workers(3), extra(snapshot.ResDescheduler, snapshot.Object{"metadata": M{"namespace": "openshift-kube-descheduler-operator", "name": "cluster"}})), findings: 0},
	{name: "2 workers and no descheduler", id: "PL004", edit: workers(2), findings: 0},
	{name: "the descheduler kind is not served", id: "PL004", edit: both(workers(3), func(w *world) { w.missing = []string{snapshot.ResDescheduler} }), findings: 1},
	{name: "cannot tell: descheduler not readable", id: "PL004", edit: both(workers(3), refuse(snapshot.ResDescheduler)), findings: 0, notice: true},
	{name: "cannot tell: nodes not readable", id: "PL004", edit: refuse(snapshot.ResNodes), findings: 0, notice: true},

	// BK001
	{name: "no snapshot at all", id: "BK001", edit: func(w *world) { delete(w.extra, snapshot.ResVMSnapshots) }, findings: 1,
		in: all(sev(SevInfo), said("48 hours", "1 running VM", "prod/web", "does not read may protect it"), objectIs("VirtualMachines", ""), related(1))},
	{name: "newest snapshot 50 hours old", id: "BK001", edit: func(w *world) {
		w.extra[snapshot.ResVMSnapshots] = []snapshot.Object{{"metadata": M{"namespace": "prod", "name": "old"}, "spec": M{"source": M{"kind": "VirtualMachine", "name": "web"}},
			"status": M{"readyToUse": true, "creationTime": ago(50 * time.Hour)}}}
	}, findings: 1, in: said("prod/web")},
	{name: "two VMs with none are one finding", id: "BK001", edit: both(func(w *world) { delete(w.extra, snapshot.ResVMSnapshots) }, func(w *world) { w.addVM(w.clone("prod", "web2", nil)) }),
		findings: 1, in: all(related(2), said("2 running VMs"))},
	{name: "the newest snapshot is not ready", id: "BK001", edit: func(w *world) {
		w.extra[snapshot.ResVMSnapshots] = []snapshot.Object{{"metadata": M{"namespace": "prod", "name": "bad"}, "spec": M{"source": M{"kind": "VirtualMachine", "name": "web"}},
			"status": M{"readyToUse": false, "creationTime": ago(time.Hour)}}}
	}, findings: 1},
	{name: "a snapshot an hour old", id: "BK001", edit: func(w *world) {}, findings: 0},
	{name: "a VM that is not running", id: "BK001", edit: both(stoppedVM, func(w *world) { delete(w.extra, snapshot.ResVMSnapshots) }), findings: 0},
	{name: "cannot tell: OADP is installed and the cluster does not serve its backups", id: "BK001", edit: both(func(w *world) { delete(w.extra, snapshot.ResVMSnapshots) },
		extra(snapshot.ResDPA, snapshot.Object{"metadata": M{"namespace": "openshift-adp", "name": "dpa"}}), func(w *world) { w.missing = []string{"backups.velero.io"} }), findings: 0, notice: true},
	{name: "cannot tell: snapshots not readable", id: "BK001", edit: refuse(snapshot.ResVMSnapshots), findings: 0, notice: true},
}

var t22IDs = []string{"ND001", "ND002", "ND003", "ND004", "ND005", "ND006", "ST001", "ST002", "ST003", "ST004", "ST005", "ST006", "ST007", "ST008", "ST009", "PL001", "PL002", "PL003", "PL004", "BK001"}

func TestEveryT22CheckHasAPositiveANegativeAndACannotTellCase(t *testing.T) {
	type kinds struct{ pos, neg, unknown int }
	got := map[string]*kinds{}
	for _, c := range t22Cases {
		k := got[c.id]
		if k == nil {
			k = &kinds{}
			got[c.id] = k
		}
		switch {
		case c.notice:
			k.unknown++
		case c.findings > 0:
			k.pos++
		default:
			k.neg++
		}
	}
	for _, id := range t22IDs {
		if k := got[id]; k == nil || k.pos == 0 || k.neg == 0 || k.unknown == 0 {
			t.Errorf("%s needs a positive, a negative and a cannot-tell case, has %+v", id, k)
		}
	}
}

func TestEveryT22CheckIsRegisteredWithItsFields(t *testing.T) {
	have := map[string]Check{}
	for _, c := range Checks() {
		have[c.ID] = c
	}
	for _, id := range t22IDs {
		want := KindStorage
		switch {
		case strings.HasPrefix(id, "ND"):
			want = KindNode
		case strings.HasPrefix(id, "PL"):
			want = KindPlatform
		case id == "ST004" || id == "ST005" || id == "BK001":
			want = KindSnapshot
		}
		c, ok := have[id]
		switch {
		case !ok:
			t.Errorf("%s is not registered", id)
		case c.Title == "" || c.Kind != want || c.Run == nil:
			t.Errorf("%s: title %q kind %q (want %q) run %v", id, c.Title, c.Kind, want, c.Run != nil)
		case docURL(id) == "":
			t.Errorf("%s has no documentation link", id)
		}
	}
	ids := []string{}
	for _, c := range Checks() {
		ids = append(ids, c.ID)
	}
	for i := 1; i < len(ids); i++ {
		if ids[i-1] > ids[i] {
			t.Errorf("Checks() is not in ID order: %s before %s", ids[i-1], ids[i])
		}
	}
}

func TestTheT22Checks(t *testing.T) { runT22(t, t22Cases) }

// runT22 is runCases with the table source the cases fill.
func runT22(t *testing.T, list []tcase) {
	for _, c := range list {
		t.Run(c.id+" "+c.name, func(t *testing.T) {
			fakeTables = map[string]Table{}
			old := TableSource
			TableSource = func(_ *snapshot.Snapshot, id string) Table { return fakeTables[id] }
			defer func() { TableSource = old }()
			w := healthy()
			c.edit(w)
			findings, notices := w.run(t, c.id)
			if len(findings) != c.findings {
				t.Fatalf("%d findings, want %d: %+v", len(findings), c.findings, findings)
			}
			if c.notice && len(notices) == 0 {
				t.Errorf("no notice names %s: it said nothing about not being able to tell", c.id)
			}
			if !c.notice && len(notices) > 0 {
				t.Errorf("unexpected notice about %s: %v", c.id, notices)
			}
			if c.in != nil && len(findings) > 0 {
				c.in(t, findings)
			}
			for _, f := range findings {
				if f.Message == "" || f.Impact == "" || f.Fix == "" || f.DocURL == "" || f.Kind == "" {
					t.Errorf("finding of %s lacks a field: %+v", c.id, f)
				}
			}
		})
	}
}

func TestEveryT22FindingLinksAPageOfTheRegistry(t *testing.T) {
	known := map[string]bool{}
	for _, d := range docs {
		known[d.url] = true
	}
	for _, c := range t22Cases {
		fakeTables = map[string]Table{}
		old := TableSource
		TableSource = func(_ *snapshot.Snapshot, id string) Table { return fakeTables[id] }
		w := healthy()
		c.edit(w)
		for _, f := range Run(w.snap()).Findings {
			if !known[f.DocURL] {
				t.Errorf("%s links %q, which is not in the registry", f.CheckID, f.DocURL)
			}
		}
		TableSource = old
	}
}

// With no table source (no registry linked) a check that reads a table says
// nothing: it has no table to judge, which is not a cluster fact.
func TestWithoutATableSourceTheTableChecksAreSilent(t *testing.T) {
	old := TableSource
	TableSource = nil
	defer func() { TableSource = old }()
	res := Run(healthy().snap())
	if len(res.Findings) != 0 || len(res.Notices) != 1 || res.Notices[0] != StandingCT001Notice { // the notice of what CT001 never reads
		t.Fatalf("findings %+v notices %v", res.Findings, res.Notices)
	}
}

func TestACephClusterWithNoCephHealthSeriesNeverReadsAsHealthy(t *testing.T) {
	w := healthy()
	extra(snapshot.ResStorageClasses, cephClass("ocs-rbd", "rbd"))(w)
	w.prom["m15-ceph-health"] = fakeprom.Vector()
	res := Run(w.snap())
	for _, f := range res.Findings {
		if f.CheckID == "ST007" {
			t.Errorf("a finding without a figure: %+v", f)
		}
	}
	seen := false
	for _, n := range res.Notices {
		seen = seen || strings.Contains(n, "ST007")
	}
	if !seen {
		t.Error("no notice about ST007")
	}
}

// firing and suppressed are one alert instance as the recorded answer of Alertmanager holds it.
func firing(name, severity, impact, part string) string {
	return instance(name, severity, impact, part, "active")
}

func suppressed(name, severity, impact, part string) string {
	return instance(name, severity, impact, part, "suppressed")
}

func instance(name, severity, impact, part, state string) string {
	labels := map[string]string{"alertname": name, "severity": severity}
	if impact != "" {
		labels["operator_health_impact"] = impact
	}
	if part != "" {
		labels["kubernetes_operator_part_of"] = part
	}
	b, _ := json.Marshal(map[string]any{"metric": labels, "state": state})
	return string(b)
}

// alerts sets the answer Alertmanager gave: these instances, and no other.
func alerts(instances ...string) func(w *world) {
	return func(w *world) { w.prom[metrics.AlertsID] = json.RawMessage("[" + strings.Join(instances, ",") + "]") }
}

func TestPL003SaysWhyAlertmanagerWasNotReadAndListsNoAlert(t *testing.T) {
	am := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusForbidden) }))
	defer am.Close()
	web := fakeprom.New(map[string]json.RawMessage{}, fakeprom.Options{})
	defer web.Close()
	s := metrics.NewFetcher(metrics.Options{WebURL: web.URL, AlertmanagerURL: am.URL, Timeout: 5 * time.Second}).
		Fetch(context.Background(), metrics.Request{Token: "t", ClusterMetrics: true, AlertsAllowed: true})
	out := checkPL003(Input{Sample: s})
	if len(out.Findings) != 0 || len(out.Notices) != 1 || !strings.Contains(out.Notices[0], "Alertmanager refused your token") {
		t.Errorf("findings %d, notices %q", len(out.Findings), out.Notices)
	}
}
