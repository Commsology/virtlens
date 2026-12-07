package snapshot_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// The ids are written out, not taken from constants, so a test fails on a
// misspelt plural or group as well as on a missing kind.
func TestTheSnapshotKindsAreRegisteredWithTheirGroupsVersionsAndScopes(t *testing.T) {
	for _, want := range []struct {
		id, group, version, resource string
		namespaced                   bool
	}{
		{"volumesnapshots.snapshot.storage.k8s.io", "snapshot.storage.k8s.io", "v1", "volumesnapshots", true},
		{"volumesnapshotcontents.snapshot.storage.k8s.io", "snapshot.storage.k8s.io", "v1", "volumesnapshotcontents", false},
		{"volumesnapshotclasses.snapshot.storage.k8s.io", "snapshot.storage.k8s.io", "v1", "volumesnapshotclasses", false},
		{"virtualmachinesnapshots.snapshot.kubevirt.io", "snapshot.kubevirt.io", "v1beta1", "virtualmachinesnapshots", true},
		{"virtualmachinesnapshotcontents.snapshot.kubevirt.io", "snapshot.kubevirt.io", "v1beta1", "virtualmachinesnapshotcontents", true},
	} {
		k, ok := find(want.id)
		if !ok {
			t.Errorf("%s is not registered", want.id)
			continue
		}
		if k.Group != want.group || k.Version != want.version || k.Resource != want.resource || k.Namespaced != want.namespaced {
			t.Errorf("%s registered as %+v", want.id, k)
		}
		if k.Namespace != "" || k.LabelSelector != "" {
			t.Errorf("%s is read in %q with selector %q; it is read cluster-wide", want.id, k.Namespace, k.LabelSelector)
		}
	}
}

// Another ticket registers the VM snapshot kinds too. A kind has exactly one
// registration, which holds the projection of both tickets.
func TestEachSnapshotKindIsRegisteredOnce(t *testing.T) {
	seen := map[string]int{}
	for _, k := range snapshot.Kinds() {
		seen[k.ID()]++
	}
	for id, n := range seen {
		if n != 1 {
			t.Errorf("%s is registered %d times", id, n)
		}
	}
}

func project(t *testing.T, id, raw string) snapshot.Object {
	t.Helper()
	k, ok := find(id)
	if !ok || k.Project == nil {
		t.Fatalf("%s has no projection, so whole objects are stored and captured", id)
	}
	var o snapshot.Object
	if err := json.Unmarshal([]byte(raw), &o); err != nil {
		t.Fatal(err)
	}
	return k.Project(o)
}

func asJSON(o snapshot.Object) string {
	b, _ := json.Marshal(o)
	return string(b)
}

func TestAVolumeSnapshotContentIsKeptAsWhatTheSnapshotTablesRead(t *testing.T) {
	out := project(t, "volumesnapshotcontents.snapshot.storage.k8s.io", `{"apiVersion":"snapshot.storage.k8s.io/v1","kind":"VolumeSnapshotContent",
	 "metadata":{"name":"snapcontent-1","uid":"u","resourceVersion":"9","creationTimestamp":"2026-11-18T01:00:06Z","finalizers":["x"],
	   "annotations":{"snapshot.storage.kubernetes.io/volumesnapshot-being-created":"yes"},"managedFields":[{"manager":"m"}]},
	 "spec":{"deletionPolicy":"Retain","driver":"openshift-storage.rbd.csi.ceph.com","volumeSnapshotClassName":"cls","sourceVolumeMode":"Block",
	   "source":{"volumeHandle":"0001-0011-vol"},"volumeSnapshotRef":{"kind":"VolumeSnapshot","name":"s","namespace":"n","uid":"u2","resourceVersion":"4"}},
	 "status":{"snapshotHandle":"0001-0011-snap","readyToUse":true,"restoreSize":85899345920,"creationTime":1763427607000000000,
	   "error":{"time":"2026-11-01T00:00:00Z","message":"boom"}}}`)
	for path, want := range map[string]string{
		"metadata.name": "snapcontent-1", "metadata.creationTimestamp": "2026-11-18T01:00:06Z", "spec.deletionPolicy": "Retain",
		"spec.driver": "openshift-storage.rbd.csi.ceph.com", "spec.volumeSnapshotClassName": "cls",
		"spec.volumeSnapshotRef.name": "s", "spec.volumeSnapshotRef.namespace": "n", "status.snapshotHandle": "0001-0011-snap",
		"status.error.message": "boom",
	} {
		if got := out.Str(strings.Split(path, ".")...); got != want {
			t.Errorf("%s = %q, want %q", path, got, want)
		}
	}
	if n, ok := out.Int("status", "restoreSize"); !ok || n != 85899345920 {
		t.Errorf("restoreSize %d %v", n, ok)
	}
	for _, gone := range []string{"0001-0011-vol", "volumesnapshot-being-created", "managedFields", "finalizers", "resourceVersion"} {
		if strings.Contains(asJSON(out), gone) {
			t.Errorf("%q was kept: %s", gone, asJSON(out))
		}
	}
}

func TestAPreProvisionedContentKeepsItsSourceHandle(t *testing.T) {
	out := project(t, "volumesnapshotcontents.snapshot.storage.k8s.io", `{"metadata":{"name":"c"},"spec":{"source":{"snapshotHandle":"handle-1"},"deletionPolicy":"Delete","driver":"d",
	 "volumeSnapshotRef":{"name":"s","namespace":"n"}}}`)
	if got := out.Str("spec", "source", "snapshotHandle"); got != "handle-1" {
		t.Errorf("handle %q", got)
	}
}

func TestAVolumeSnapshotIsKeptAsWhatTheSnapshotTablesRead(t *testing.T) {
	out := project(t, "volumesnapshots.snapshot.storage.k8s.io", `{"metadata":{"name":"s","namespace":"n","uid":"u","creationTimestamp":"2026-11-18T01:00:05Z",
	  "annotations":{"a":"b"},"labels":{"l":"m"},
	  "ownerReferences":[{"apiVersion":"snapshot.kubevirt.io/v1beta1","kind":"VirtualMachineSnapshotContent","name":"vmsnapshot-content-1","uid":"x","controller":true,"blockOwnerDeletion":true}]},
	 "spec":{"source":{"persistentVolumeClaimName":"pvc-1"},"volumeSnapshotClassName":"cls"},
	 "status":{"boundVolumeSnapshotContentName":"snapcontent-1","readyToUse":true,"restoreSize":"80Gi","creationTime":"2026-11-18T01:00:07Z",
	   "error":{"time":"2026-11-18T01:00:08Z","message":"boom"}}}`)
	for path, want := range map[string]string{
		"metadata.name": "s", "metadata.namespace": "n", "spec.source.persistentVolumeClaimName": "pvc-1", "spec.volumeSnapshotClassName": "cls",
		"status.boundVolumeSnapshotContentName": "snapcontent-1", "status.restoreSize": "80Gi", "status.error.message": "boom",
	} {
		if got := out.Str(strings.Split(path, ".")...); got != want {
			t.Errorf("%s = %q, want %q", path, got, want)
		}
	}
	owners := out.List("metadata", "ownerReferences")
	if len(owners) != 1 || owners[0].Str("kind") != "VirtualMachineSnapshotContent" || owners[0].Str("name") != "vmsnapshot-content-1" {
		t.Errorf("owner references %v", owners)
	}
	if ready, _ := out.Map("status")["readyToUse"].(bool); !ready {
		t.Error("readyToUse was lost")
	}
	if strings.Contains(asJSON(out), `"annotations"`) || strings.Contains(asJSON(out), `"labels"`) {
		t.Errorf("annotations or labels kept: %s", asJSON(out))
	}
}

func TestAVolumeSnapshotClassKeepsItsDriverAndPolicyButNotItsParameters(t *testing.T) {
	out := project(t, "volumesnapshotclasses.snapshot.storage.k8s.io", `{"metadata":{"name":"cls","annotations":{"snapshot.storage.kubernetes.io/is-default-class":"true"}},
	 "driver":"d","deletionPolicy":"Retain","parameters":{"csi.storage.k8s.io/snapshotter-secret-name":"secret"}}`)
	if out.Str("driver") != "d" || out.Str("deletionPolicy") != "Retain" || out.Str("metadata", "name") != "cls" {
		t.Errorf("kept %v", out)
	}
	if strings.Contains(asJSON(out), "secret") {
		t.Errorf("parameters kept: %s", asJSON(out))
	}
}

func TestAVMSnapshotKeepsEverythingBothSnapshotTicketsRead(t *testing.T) {
	out := project(t, "virtualmachinesnapshots.snapshot.kubevirt.io", `{"metadata":{"name":"vs","namespace":"n","uid":"u","creationTimestamp":"2026-11-18T01:00:00Z","annotations":{"a":"b"}},
	 "spec":{"source":{"apiGroup":"kubevirt.io","kind":"VirtualMachine","name":"vm-1"},"deletionPolicy":"delete","failureDeadline":"5m"},
	 "status":{"phase":"Failed","readyToUse":false,"creationTime":"2026-11-18T01:00:03Z","indications":["Online","NoGuestAgent"],
	   "virtualMachineSnapshotContentName":"vmsnapshot-content-1","sourceUID":"x",
	   "error":{"time":"2026-11-18T01:01:00Z","message":"boom"},"conditions":[{"type":"Ready","status":"False","reason":"Error","message":"long"}]}}`)
	for path, want := range map[string]string{
		"metadata.name": "vs", "metadata.creationTimestamp": "2026-11-18T01:00:00Z", "spec.source.apiGroup": "kubevirt.io", "spec.source.kind": "VirtualMachine",
		"spec.source.name": "vm-1", "spec.deletionPolicy": "delete", "status.phase": "Failed", "status.creationTime": "2026-11-18T01:00:03Z",
		"status.virtualMachineSnapshotContentName": "vmsnapshot-content-1", "status.error.message": "boom",
	} {
		if got := out.Str(strings.Split(path, ".")...); got != want {
			t.Errorf("%s = %q, want %q", path, got, want)
		}
	}
	if ind, _ := out.Map("status")["indications"].([]any); len(ind) != 2 {
		t.Errorf("indications %v", ind)
	}
	if ready, ok := out.Map("status")["readyToUse"].(bool); !ok || ready {
		t.Error("readyToUse false was lost or turned into true")
	}
	if strings.Contains(asJSON(out), "sourceUID") || strings.Contains(asJSON(out), `"annotations"`) {
		t.Errorf("kept more than the tables read: %s", asJSON(out))
	}
}

func TestAVMSnapshotContentKeepsItsClaimsAndSnapshotsButNotTheVMSpec(t *testing.T) {
	out := project(t, "virtualmachinesnapshotcontents.snapshot.kubevirt.io", `{"metadata":{"name":"c","namespace":"n","uid":"u","annotations":{"a":"b"}},
	 "spec":{"virtualMachineSnapshotName":"vs","source":{"virtualMachine":{"metadata":{"name":"vm-1","namespace":"n","labels":{"x":"y"}},"spec":{"template":{"spec":{"hostname":"secret-host"}}}}},
	  "volumeBackups":[{"volumeName":"rootdisk","persistentVolumeClaim":{"metadata":{"name":"pvc-1","labels":{"q":"r"}},"spec":{"storageClassName":"cls","resources":{"requests":{"storage":"80Gi"}}}},"volumeSnapshotName":"snap-1"}]},
	 "status":{"readyToUse":true,"volumeSnapshotStatus":[{"volumeSnapshotName":"snap-1","readyToUse":true,"error":{"message":"m"}}]}}`)
	if out.Str("spec", "virtualMachineSnapshotName") != "vs" || out.Str("spec", "source", "virtualMachine", "metadata", "name") != "vm-1" {
		t.Errorf("lost the snapshot or VM name: %s", asJSON(out))
	}
	b := out.List("spec", "volumeBackups")
	if len(b) != 1 || b[0].Str("volumeName") != "rootdisk" || b[0].Str("persistentVolumeClaim", "metadata", "name") != "pvc-1" || b[0].Str("volumeSnapshotName") != "snap-1" {
		t.Errorf("volume backups %v", b)
	}
	if v := out.List("status", "volumeSnapshotStatus"); len(v) != 1 || v[0].Str("volumeSnapshotName") != "snap-1" {
		t.Errorf("volume snapshot status %v", v)
	}
	for _, gone := range []string{"secret-host", "storageClassName", `"labels"`, `"annotations"`} {
		if strings.Contains(asJSON(out), gone) {
			t.Errorf("%q was kept: %s", gone, asJSON(out))
		}
	}
}

func TestTheGroupSnapshotKindsAreRegisteredInBothGroupsReadOnly(t *testing.T) {
	// The lab serves the openshift group at v1beta1 (research/2026-11-19-lab-cluster-facts.md);
	// upstream's v1beta1 has the same handle list the projection reads.
	for _, group := range []string{"groupsnapshot.storage.k8s.io", "groupsnapshot.storage.openshift.io"} {
		for _, res := range []struct {
			plural     string
			namespaced bool
		}{{"volumegroupsnapshots", true}, {"volumegroupsnapshotcontents", false}} {
			k, ok := find(res.plural + "." + group)
			if !ok {
				t.Errorf("%s.%s is not registered", res.plural, group)
				continue
			}
			if k.Version != "v1beta1" || k.Namespaced != res.namespaced || k.Project == nil {
				t.Errorf("%s registered as %+v", k.ID(), k)
			}
		}
	}
}

func TestAGroupSnapshotContentKeepsTheHandlesOfItsMembersAndNothingElse(t *testing.T) {
	for _, id := range []string{"volumegroupsnapshotcontents.groupsnapshot.storage.k8s.io", "volumegroupsnapshotcontents.groupsnapshot.storage.openshift.io"} {
		out := project(t, id, `{"metadata":{"name":"g","uid":"u","annotations":{"a":"b"},"deletionTimestamp":"2026-11-19T00:00:00Z"},
		 "spec":{"driver":"d","deletionPolicy":"Delete","volumeGroupSnapshotRef":{"name":"gs","namespace":"n"},
		   "source":{"volumeHandles":["vol-1"],"groupSnapshotHandles":{"volumeGroupSnapshotHandle":"gh","volumeSnapshotHandles":["pre-1","pre-2"]}}},
		 "status":{"volumeGroupSnapshotHandle":"gh","volumeSnapshotHandlePairList":[{"volumeHandle":"vol-1","snapshotHandle":"snap-1"}],
		   "volumeSnapshotInfoList":[{"volumeHandle":"vol-2","snapshotHandle":"snap-2","restoreSize":5}]}}`)
		if out.Str("metadata", "name") != "g" || out.Str("metadata", "deletionTimestamp") == "" {
			t.Errorf("%s: lost the name or deletion time: %s", id, asJSON(out))
		}
		if p := out.List("status", "volumeSnapshotHandlePairList"); len(p) != 1 || p[0].Str("snapshotHandle") != "snap-1" {
			t.Errorf("%s: handle pairs %v", id, p)
		}
		if p := out.List("status", "volumeSnapshotInfoList"); len(p) != 1 || p[0].Str("snapshotHandle") != "snap-2" {
			t.Errorf("%s: info list %v", id, p)
		}
		var pre []any
		pre, _ = out.Map("spec", "source", "groupSnapshotHandles")["volumeSnapshotHandles"].([]any)
		if len(pre) != 2 {
			t.Errorf("%s: pre-provisioned handles %v", id, pre)
		}
		if strings.Contains(asJSON(out), `"annotations"`) || strings.Contains(asJSON(out), `"volumeHandles"`) {
			t.Errorf("%s: kept more than needed: %s", id, asJSON(out))
		}
	}
}

func TestAGroupSnapshotKeepsItsNameAndBoundContent(t *testing.T) {
	out := project(t, "volumegroupsnapshots.groupsnapshot.storage.k8s.io", `{"metadata":{"name":"gs","namespace":"n","annotations":{"a":"b"}},
	 "spec":{"source":{"selector":{"matchLabels":{"app":"x"}}}},"status":{"boundVolumeGroupSnapshotContentName":"g","readyToUse":true}}`)
	if out.Str("metadata", "name") != "gs" || out.Str("status", "boundVolumeGroupSnapshotContentName") != "g" || strings.Contains(asJSON(out), "matchLabels") {
		t.Errorf("kept %s", asJSON(out))
	}
}
