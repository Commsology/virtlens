package fixtures_test

import (
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// Real-looking values of the snapshot objects of a ROVS cluster on Ceph. None of
// realSnapshotStrings may survive; the driver names, deletion policies and sizes
// are not identifying and must.
const (
	snapNS        = "acme-payroll"
	snapGoneNS    = "acme-retired"
	snapVMSnap    = "payroll-db-nightly"
	snapVolSnap   = "payroll-db-nightly-volume-rootdisk"
	snapGoneSnap  = "payroll-old-before-upgrade"
	snapPVC       = "payroll-db-rootdisk"
	snapGonePVC   = "payroll-old-rootdisk"
	snapContent   = "snapcontent-1c2d3e4f-5a6b-4c7d-8e9f-0a1b2c3d4e5f"
	snapHandleRBD = "0001-0011-openshift-storage-0000000000000001-9d8c7b6a-5f4e-4d3c-b2a1-0f1e2d3c4b5a"
	snapHandleVPC = "r010-acmepayroll-0a1b2c3d4e5f"
	snapHandleOld = "0001-0011-openshift-storage-0000000000000001-aabbccdd-1122-4334-8556-778899aabbcc"
	snapVMName    = "payroll-db-01"
)

var realSnapshotStrings = []string{
	snapNS, snapGoneNS, snapVMSnap, snapVolSnap, snapGoneSnap, snapPVC, snapGonePVC, snapHandleRBD, snapHandleVPC, snapHandleOld,
	"1c2d3e4f-5a6b", "9d8c7b6a", "aabbccdd", "acmepayroll", "acme", snapVMName,
}

func snapshotBundle() *fixtures.Bundle {
	vmSnap := snapshot.Object{
		"apiVersion": "snapshot.kubevirt.io/v1beta1", "kind": "VirtualMachineSnapshot",
		"metadata": map[string]any{"name": snapVMSnap, "namespace": snapNS, "uid": "11111111-2222-4333-8444-555555555555", "creationTimestamp": "2026-11-18T01:00:00Z",
			"annotations": map[string]any{"description": "nightly before the patch window of acme"}},
		"spec": map[string]any{"source": map[string]any{"apiGroup": "kubevirt.io", "kind": "VirtualMachine", "name": snapVMName}},
		"status": map[string]any{"phase": "Succeeded", "readyToUse": true, "indications": []any{"Online", "NoGuestAgent"},
			"virtualMachineSnapshotContentName": "vmsnapshot-content-11111111-2222-4333-8444-555555555555"},
	}
	vmContent := snapshot.Object{
		"apiVersion": "snapshot.kubevirt.io/v1beta1", "kind": "VirtualMachineSnapshotContent",
		"metadata": map[string]any{"name": "vmsnapshot-content-11111111-2222-4333-8444-555555555555", "namespace": snapNS,
			"ownerReferences": []any{map[string]any{"apiVersion": "snapshot.kubevirt.io/v1beta1", "kind": "VirtualMachineSnapshot", "name": snapVMSnap, "uid": "11111111-2222-4333-8444-555555555555"}}},
		"spec": map[string]any{"virtualMachineSnapshotName": snapVMSnap, "source": map[string]any{"virtualMachine": map[string]any{"metadata": map[string]any{"name": snapVMName, "namespace": snapNS}}},
			"volumeBackups": []any{map[string]any{"volumeName": "rootdisk", "persistentVolumeClaim": map[string]any{"metadata": map[string]any{"name": snapPVC}},
				"volumeSnapshotName": snapVolSnap}}},
		"status": map[string]any{"volumeSnapshotStatus": []any{map[string]any{"volumeSnapshotName": snapVolSnap, "readyToUse": true}}},
	}
	volSnap := snapshot.Object{
		"apiVersion": "snapshot.storage.k8s.io/v1", "kind": "VolumeSnapshot",
		"metadata": map[string]any{"name": snapVolSnap, "namespace": snapNS, "uid": "1c2d3e4f-5a6b-4c7d-8e9f-0a1b2c3d4e5f", "creationTimestamp": "2026-11-18T01:00:05Z",
			"ownerReferences": []any{map[string]any{"apiVersion": "snapshot.kubevirt.io/v1beta1", "kind": "VirtualMachineSnapshotContent", "name": "vmsnapshot-content-11111111-2222-4333-8444-555555555555", "uid": "x", "controller": true}}},
		"spec":   map[string]any{"source": map[string]any{"persistentVolumeClaimName": snapPVC}, "volumeSnapshotClassName": "ocs-storagecluster-rbdplugin-snapclass"},
		"status": map[string]any{"boundVolumeSnapshotContentName": snapContent, "readyToUse": true, "restoreSize": "80Gi", "creationTime": "2026-11-18T01:00:07Z"},
	}
	content := snapshot.Object{
		"apiVersion": "snapshot.storage.k8s.io/v1", "kind": "VolumeSnapshotContent",
		"metadata": map[string]any{"name": snapContent, "uid": "6a6b6c6d-1111-4222-8333-444455556666", "creationTimestamp": "2026-11-18T01:00:06Z",
			"annotations": map[string]any{"snapshot.storage.kubernetes.io/volumesnapshot-being-created": "yes"}},
		"spec": map[string]any{"deletionPolicy": "Delete", "driver": "openshift-storage.rbd.csi.ceph.com", "volumeSnapshotClassName": "ocs-storagecluster-rbdplugin-snapclass",
			"source":            map[string]any{"volumeHandle": "0001-0011-openshift-storage-0000000000000001-00000000-0000-4000-8000-000000000001"},
			"volumeSnapshotRef": map[string]any{"kind": "VolumeSnapshot", "name": snapVolSnap, "namespace": snapNS, "uid": "1c2d3e4f-5a6b-4c7d-8e9f-0a1b2c3d4e5f"}},
		"status": map[string]any{"snapshotHandle": snapHandleRBD, "readyToUse": true, "restoreSize": float64(85899345920), "creationTime": float64(1763427607000000000)},
	}
	// Retain, its VolumeSnapshot deleted, in a namespace nothing else in the bundle names, on another driver.
	orphan := snapshot.Object{
		"apiVersion": "snapshot.storage.k8s.io/v1", "kind": "VolumeSnapshotContent",
		"metadata": map[string]any{"name": "snapcontent-aabbccdd-1122-4334-8556-778899aabbcc", "uid": "7a7b7c7d-1111-4222-8333-444455556666", "creationTimestamp": "2026-10-01T01:00:06Z"},
		"spec": map[string]any{"deletionPolicy": "Retain", "driver": "vpc.block.csi.ibm.io", "volumeSnapshotClassName": "ibmc-vpc-block-snapclass",
			"source":            map[string]any{"snapshotHandle": snapHandleVPC},
			"volumeSnapshotRef": map[string]any{"kind": "VolumeSnapshot", "name": snapGoneSnap, "namespace": snapGoneNS, "uid": "aabbccdd-1122-4334-8556-778899aabbcc"}},
		"status": map[string]any{"snapshotHandle": snapHandleVPC, "readyToUse": true, "restoreSize": float64(107374182400),
			"error": map[string]any{"time": "2026-11-01T00:00:00Z", "message": "snapshot " + snapHandleVPC + " of " + snapGonePVC + " not found"}},
	}
	oldSnap := snapshot.Object{
		"apiVersion": "snapshot.storage.k8s.io/v1", "kind": "VolumeSnapshot",
		"metadata": map[string]any{"name": snapGoneSnap + "-2", "namespace": snapNS},
		"spec":     map[string]any{"source": map[string]any{"volumeSnapshotContentName": "snapcontent-aabbccdd-1122-4334-8556-778899aabbcc", "persistentVolumeClaimName": snapGonePVC}},
		"status":   map[string]any{"error": map[string]any{"message": "content " + snapHandleOld + " does not exist"}},
	}
	class := snapshot.Object{
		"apiVersion": "snapshot.storage.k8s.io/v1", "kind": "VolumeSnapshotClass",
		"metadata": map[string]any{"name": "ocs-storagecluster-rbdplugin-snapclass", "annotations": map[string]any{"snapshot.storage.kubernetes.io/is-default-class": "true"}},
		"driver":   "openshift-storage.rbd.csi.ceph.com", "deletionPolicy": "Delete",
		"parameters": map[string]any{"clusterID": "openshift-storage", "csi.storage.k8s.io/snapshotter-secret-name": "acme-snapshotter-secret", "csi.storage.k8s.io/snapshotter-secret-namespace": snapNS},
	}
	return &fixtures.Bundle{
		Meta: fixtures.Meta{BundleVersion: fixtures.BundleVersion, ClusterName: "example-cluster", CapturedAt: time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC), FullRead: true,
			Namespaces: []string{snapNS}},
		Lists: []fixtures.List{
			{Version: "v1", Resource: "persistentvolumes", Items: []snapshot.Object{pvWithHandle()}},
			{Group: "snapshot.kubevirt.io", Version: "v1beta1", Resource: "virtualmachinesnapshots", Items: []snapshot.Object{vmSnap}},
			{Group: "snapshot.kubevirt.io", Version: "v1beta1", Resource: "virtualmachinesnapshotcontents", Items: []snapshot.Object{vmContent}},
			{Group: "snapshot.storage.k8s.io", Version: "v1", Resource: "volumesnapshots", Items: []snapshot.Object{volSnap, oldSnap}},
			{Group: "snapshot.storage.k8s.io", Version: "v1", Resource: "volumesnapshotcontents", Items: []snapshot.Object{content, orphan}},
			{Group: "snapshot.storage.k8s.io", Version: "v1", Resource: "volumesnapshotclasses", Items: []snapshot.Object{class}},
		},
	}
}

const snapVolumeHandle = "0001-0011-openshift-storage-0000000000000001-00000000-0000-4000-8000-000000000001"

func pvWithHandle() snapshot.Object {
	return snapshot.Object{"apiVersion": "v1", "kind": "PersistentVolume", "metadata": map[string]any{"name": "pvc-00000000-0000-4000-8000-000000000009"},
		"spec": map[string]any{"csi": map[string]any{"driver": "openshift-storage.rbd.csi.ceph.com", "volumeHandle": snapVolumeHandle}}}
}

func sanitisedSnapshots(t *testing.T) (*fixtures.Bundle, string) {
	t.Helper()
	out, err := fixtures.Sanitise(snapshotBundle(), fixtures.Identity{ClusterName: "example-cluster", APIHost: "api.example-cluster.example.com:6443"})
	if err != nil {
		t.Fatal(err)
	}
	names, content := written(t, out)
	return out, strings.ToLower(names + content)
}

func TestNoRealStringOfTheSnapshotObjectsSurvives(t *testing.T) {
	_, all := sanitisedSnapshots(t)
	for _, s := range realSnapshotStrings {
		if i := strings.Index(all, strings.ToLower(s)); i >= 0 {
			t.Errorf("%q survived: ...%s...", s, all[max(0, i-60):min(len(all), i+80)])
		}
	}
}

// A CSI snapshot handle names one real volume snapshot on the storage; one
// handle gets one fake wherever it appears, in the spec, the status and an error.
func TestASnapshotHandleBecomesOneFakeEverywhereItAppears(t *testing.T) {
	out, _ := sanitisedSnapshots(t)
	var vsc []snapshot.Object
	for _, l := range out.Lists {
		if l.Resource == "volumesnapshotcontents" {
			vsc = l.Items
		}
	}
	if len(vsc) != 2 {
		t.Fatalf("%d contents", len(vsc))
	}
	var orphan snapshot.Object
	for _, o := range vsc {
		if o.Str("spec", "deletionPolicy") == "Retain" {
			orphan = o
		}
	}
	spec, status := orphan.Str("spec", "source", "snapshotHandle"), orphan.Str("status", "snapshotHandle")
	if spec == "" || spec != status {
		t.Errorf("the spec's handle %q and the status's %q must be the same fake", spec, status)
	}
	if !strings.Contains(orphan.Str("status", "error", "message"), spec) {
		t.Errorf("the handle in the error message is not the same fake as %q: %s", spec, orphan.Str("status", "error", "message"))
	}
	other := ""
	for _, o := range vsc {
		if o.Str("spec", "deletionPolicy") == "Delete" {
			other = o.Str("status", "snapshotHandle")
		}
	}
	if other == "" || other == spec {
		t.Errorf("two handles became %q and %q", spec, other)
	}
}

func TestDriversPoliciesSizesAndTheLinksBetweenSnapshotObjectsSurvive(t *testing.T) {
	out, all := sanitisedSnapshots(t)
	for _, s := range []string{"openshift-storage.rbd.csi.ceph.com", "vpc.block.csi.ibm.io", `"retain"`, `"delete"`, "85899345920", "80gi"} {
		if !strings.Contains(all, s) {
			t.Errorf("%q was lost", s)
		}
	}
	s := out.Snapshot()
	vs := map[string]snapshot.Object{}
	for _, o := range s.Of("volumesnapshots.snapshot.storage.k8s.io") {
		vs[o.Str("metadata", "namespace")+"/"+o.Str("metadata", "name")] = o
	}
	contents := map[string]snapshot.Object{}
	for _, o := range s.Of("volumesnapshotcontents.snapshot.storage.k8s.io") {
		contents[o.Str("metadata", "name")] = o
	}
	for _, o := range s.Of("volumesnapshots.snapshot.storage.k8s.io") {
		if bound := o.Str("status", "boundVolumeSnapshotContentName"); bound != "" {
			c := contents[bound]
			if c == nil {
				t.Fatalf("the VolumeSnapshot's bound content %q is no content's name", bound)
			}
			ref := c.Str("spec", "volumeSnapshotRef", "namespace") + "/" + c.Str("spec", "volumeSnapshotRef", "name")
			if vs[ref] == nil {
				t.Errorf("the content's reference %q is no VolumeSnapshot's namespace and name", ref)
			}
		}
	}
	vms := s.Of("virtualmachinesnapshots.snapshot.kubevirt.io")[0]
	content := s.Of("virtualmachinesnapshotcontents.snapshot.kubevirt.io")[0]
	if vms.Str("status", "virtualMachineSnapshotContentName") != content.Str("metadata", "name") {
		t.Errorf("the VM snapshot names content %q, the content is %q", vms.Str("status", "virtualMachineSnapshotContentName"), content.Str("metadata", "name"))
	}
	if got := content.List("spec", "volumeBackups")[0].Str("volumeSnapshotName"); vs[vms.Str("metadata", "namespace")+"/"+got] == nil {
		t.Errorf("the content's volume snapshot %q is no VolumeSnapshot", got)
	}
}

// A class's parameters name the secret the driver reads, in a namespace of the
// customer's here; no table reads them. (A secret in a platform namespace is public
// and kept, by the storage rules.)
func TestAClassKeepsItsDriverAndPolicyButNotTheSecretItNames(t *testing.T) {
	_, all := sanitisedSnapshots(t)
	if strings.Contains(all, "acme-snapshotter-secret") {
		t.Error("the snapshotter secret's name survived")
	}
}

// A volume handle names a volume, not a snapshot: it must not be called one, and a
// volume's handle on its PV and on a content's source is one fake.
func TestAVolumeHandleBecomesAVolumeHandleFakeNotASnapshotHandleFake(t *testing.T) {
	out, all := sanitisedSnapshots(t)
	if strings.Contains(all, strings.ToLower(snapVolumeHandle)) {
		t.Fatal("the volume handle survived")
	}
	var pv, source string
	for _, l := range out.Lists {
		for _, o := range l.Items {
			switch l.Resource {
			case "persistentvolumes":
				pv = o.Str("spec", "csi", "volumeHandle")
			case "volumesnapshotcontents":
				if h := o.Str("spec", "source", "volumeHandle"); h != "" {
					source = h
				}
			}
		}
	}
	if !strings.HasPrefix(pv, "volume-handle-") || pv != source {
		t.Errorf("the PV's handle %q and the content's source volume handle %q must be one volume-handle-NNN fake", pv, source)
	}
	if strings.Contains(pv, "snapshot-handle") {
		t.Errorf("a volume handle was called %q", pv)
	}
}
