package snapshot_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// The ids are written out, so a misspelt plural or group fails. Field names are cited from
// Ramen, csi-addons and Kasten (research/2026-11-20-t49-dr-and-backup-sources.md), not seen on a cluster.
func TestTheDRAndKastenKindsAreRegisteredWithTheScopeTheirAPITypesSay(t *testing.T) {
	for _, want := range []struct {
		id, group, version, resource string
		namespaced                   bool
	}{
		{"volumereplicationgroups.ramendr.openshift.io", "ramendr.openshift.io", "v1alpha1", "volumereplicationgroups", true},
		{"volumereplications.replication.storage.openshift.io", "replication.storage.openshift.io", "v1alpha1", "volumereplications", true},
		{"volumereplicationclasses.replication.storage.openshift.io", "replication.storage.openshift.io", "v1alpha1", "volumereplicationclasses", false},
		{"volumegroupreplications.replication.storage.openshift.io", "replication.storage.openshift.io", "v1alpha1", "volumegroupreplications", true},
		{"volumegroupreplicationclasses.replication.storage.openshift.io", "replication.storage.openshift.io", "v1alpha1", "volumegroupreplicationclasses", false},
		{"policies.config.kio.kasten.io", "config.kio.kasten.io", "v1alpha1", "policies", true},
		{"restorepoints.apps.kio.kasten.io", "apps.kio.kasten.io", "v1alpha1", "restorepoints", true},
	} {
		k, ok := find(want.id)
		if !ok {
			t.Errorf("%s is not registered", want.id)
			continue
		}
		if k.Group != want.group || k.Version != want.version || k.Resource != want.resource || k.Namespaced != want.namespaced || k.Namespace != "" || k.Project == nil {
			t.Errorf("%s registered as %+v", want.id, k)
		}
	}
}

func TestAVolumeReplicationGroupIsKeptAsItsRoleScheduleSyncTimesAndEachClaimsConditions(t *testing.T) {
	out := catProject(t, "volumereplicationgroups.ramendr.openshift.io", snapshot.Object{
		"metadata": map[string]any{"name": "acme-app", "namespace": "acme", "uid": "u", "creationTimestamp": "2026-11-01T00:00:00Z",
			"labels": map[string]any{"cluster": "peer-a"}, "annotations": map[string]any{"a": "b"}},
		"spec": map[string]any{
			"replicationState": "primary", "s3Profiles": []any{"s3-profile-of-acme-peer"}, "pvcSelector": map[string]any{"matchLabels": map[string]any{"app": "x"}},
			"protectedNamespaces": []any{"acme"},
			"async": map[string]any{"schedulingInterval": "5m", "peerClasses": []any{map[string]any{"storageID": []any{"storage-id-of-peer"}, "replicationID": "peer-a-peer-b-5m"}},
				"replicationClassSelector": map[string]any{"matchLabels": map[string]any{"ramendr.openshift.io/replicationid": "peer-a-peer-b-5m"}}},
		},
		"status": map[string]any{
			"state": "Primary", "lastGroupSyncTime": "2026-11-20T11:55:00Z", "lastGroupSyncBytes": int64(5),
			"conditions": []any{map[string]any{"type": "DataProtected", "status": "True", "reason": "Replicated", "message": "secret-message", "lastTransitionTime": "x"}},
			"protectedPVCs": []any{map[string]any{"namespace": "acme", "name": "web-disk", "storageClassName": "ceph-rbd", "lastSyncTime": "2026-11-20T11:55:00Z",
				"labels": map[string]any{"app": "x"}, "storageID": map[string]any{"id": "storage-id-of-peer"}, "annotations": map[string]any{"k": "v"},
				"conditions": []any{map[string]any{"type": "DataProtected", "status": "False", "reason": "Progressing", "message": "secret-message"}}}},
			"kubeObjectProtection": map[string]any{"captureToRecoverFrom": map[string]any{"number": int64(3)}},
		},
	})
	if out.Str("metadata", "name") != "acme-app" || out.Str("metadata", "namespace") != "acme" {
		t.Fatalf("lost the name or namespace: %v", out)
	}
	if out.Str("spec", "replicationState") != "primary" || out.Str("spec", "async", "schedulingInterval") != "5m" {
		t.Errorf("lost the desired state or the schedule: %v", out.Map("spec"))
	}
	if out.Str("status", "state") != "Primary" || out.Str("status", "lastGroupSyncTime") != "2026-11-20T11:55:00Z" {
		t.Errorf("lost the role or the group's sync time: %v", out.Map("status"))
	}
	pvcs := out.List("status", "protectedPVCs")
	if len(pvcs) != 1 || pvcs[0].Str("name") != "web-disk" || pvcs[0].Str("namespace") != "acme" || pvcs[0].Str("lastSyncTime") == "" {
		t.Fatalf("lost the protected claim: %v", pvcs)
	}
	if c := pvcs[0].List("conditions"); len(c) != 1 || c[0].Str("type") != "DataProtected" || c[0].Str("status") != "False" || c[0].Str("reason") != "Progressing" {
		t.Errorf("lost the claim's condition: %v", pvcs[0])
	}
	if got := out.List("status", "conditions"); len(got) != 1 || got[0].Str("reason") != "Replicated" {
		t.Errorf("lost the group's condition: %v", out.Map("status"))
	}
	if got, _ := out.Map("spec")["protectedNamespaces"].([]any); len(got) != 1 || got[0] != "acme" {
		t.Errorf("lost the namespaces the group protects: %v", out.Map("spec"))
	}
	text := strings.ToLower(jsonString(out))
	for _, bad := range []string{"secret-message", "s3-profile", "storage-id-of-peer", "peer-a", "annotations", "uid", "kubeobjectprotection", "pvcselector", "labels"} {
		if strings.Contains(text, bad) {
			t.Errorf("%q survived the projection: %s", bad, text)
		}
	}
}

func TestAVolumeReplicationIsKeptAsItsClaimItsClassItsStateAndItsLastSync(t *testing.T) {
	out := catProject(t, "volumereplications.replication.storage.openshift.io", snapshot.Object{
		"metadata": map[string]any{"name": "web-disk", "namespace": "acme", "uid": "u", "labels": map[string]any{"x": "y"}, "annotations": map[string]any{"a": "b"}, "creationTimestamp": "2026-11-01T00:00:00Z"},
		"spec": map[string]any{"volumeReplicationClass": "rbd-class", "replicationState": "primary", "autoResync": true, "replicationHandle": "handle-secret",
			"dataSource": map[string]any{"apiGroup": "", "kind": "PersistentVolumeClaim", "name": "web-disk"}},
		"status": map[string]any{"state": "Primary", "message": "is promoted to primary and replicating to secondary", "lastSyncTime": "2026-11-20T11:50:00Z", "destinationVolumeID": "dest-volume-secret",
			"lastSyncBytes": int64(9), "conditions": []any{map[string]any{"type": "Replicating", "status": "True", "reason": "Replicating", "message": "m-secret"}}},
	})
	if out.Str("spec", "volumeReplicationClass") != "rbd-class" || out.Str("spec", "replicationState") != "primary" ||
		out.Str("spec", "dataSource", "kind") != "PersistentVolumeClaim" || out.Str("spec", "dataSource", "name") != "web-disk" {
		t.Errorf("lost the class, desired state or the claim: %v", out.Map("spec"))
	}
	if out.Str("status", "state") != "Primary" || out.Str("status", "lastSyncTime") != "2026-11-20T11:50:00Z" {
		t.Errorf("lost the state or the last sync: %v", out.Map("status"))
	}
	if c := out.List("status", "conditions"); len(c) != 1 || c[0].Str("type") != "Replicating" || c[0].Str("status") != "True" {
		t.Errorf("lost the condition: %v", out.Map("status"))
	}
	text := strings.ToLower(jsonString(out))
	for _, bad := range []string{"handle-secret", "dest-volume-secret", "m-secret", "annotations", "labels", "uid"} {
		if strings.Contains(text, bad) {
			t.Errorf("%q survived the projection: %s", bad, text)
		}
	}
}

// flattenMode is a key of the class's parameters (ceph-csi, internal/csi-addons/rbd/replication.go). The other
// parameters name a secret, a namespace and a Ceph cluster, and are not kept.
func TestAReplicationClassKeepsItsProvisionerAndOnlyTheParametersThatSayHowItReplicates(t *testing.T) {
	for _, id := range []string{"volumereplicationclasses.replication.storage.openshift.io", "volumegroupreplicationclasses.replication.storage.openshift.io"} {
		out := catProject(t, id, snapshot.Object{
			"metadata": map[string]any{"name": "rbd-class", "labels": map[string]any{"ramendr.openshift.io/replicationid": "peer-a-peer-b-5m"}, "annotations": map[string]any{"a": "b"}},
			"spec": map[string]any{"provisioner": "openshift-storage.rbd.csi.ceph.com", "parameters": map[string]any{
				"flattenMode": "force", "mirroringMode": "snapshot", "schedulingInterval": "5m",
				"replication.storage.openshift.io/replication-secret-name":      "rook-csi-rbd-provisioner",
				"replication.storage.openshift.io/replication-secret-namespace": "openshift-storage", "clusterID": "cluster-id-secret"}},
		})
		if out.Str("spec", "provisioner") != "openshift-storage.rbd.csi.ceph.com" {
			t.Errorf("%s: lost the provisioner: %v", id, out)
		}
		p := out.Map("spec", "parameters")
		if p["flattenMode"] != "force" || p["mirroringMode"] != "snapshot" || p["schedulingInterval"] != "5m" || len(p) != 3 {
			t.Errorf("%s: parameters kept are %v, want exactly flattenMode, mirroringMode and schedulingInterval", id, p)
		}
		text := strings.ToLower(jsonString(out))
		for _, bad := range []string{"peer-a", "secret", "annotations", "labels"} {
			if strings.Contains(text, bad) {
				t.Errorf("%s: %q survived the projection: %s", id, bad, text)
			}
		}
	}
}

func TestAVolumeGroupReplicationIsKeptAsItsClassesItsStateAndTheClaimsItNames(t *testing.T) {
	out := catProject(t, "volumegroupreplications.replication.storage.openshift.io", snapshot.Object{
		"metadata": map[string]any{"name": "grp", "namespace": "acme", "uid": "u", "annotations": map[string]any{"a": "b"}},
		"spec": map[string]any{"volumeGroupReplicationClassName": "vgr-class", "volumeReplicationClassName": "vr-class", "replicationState": "primary",
			"source": map[string]any{"selector": map[string]any{"matchLabels": map[string]any{"group": "g-secret"}}}},
		"status": map[string]any{"state": "Primary", "lastSyncTime": "2026-11-20T11:50:00Z",
			"persistentVolumeClaimsRefList": []any{map[string]any{"name": "web-disk"}, map[string]any{"name": "db-disk"}},
			"conditions":                    []any{map[string]any{"type": "Replicating", "status": "False", "reason": "NotReplicating", "message": "m-secret"}}},
	})
	if out.Str("spec", "volumeGroupReplicationClassName") != "vgr-class" || out.Str("spec", "volumeReplicationClassName") != "vr-class" {
		t.Errorf("lost the classes: %v", out.Map("spec"))
	}
	refs := out.List("status", "persistentVolumeClaimsRefList")
	if len(refs) != 2 || refs[0].Str("name") != "web-disk" || refs[1].Str("name") != "db-disk" {
		t.Errorf("lost the claims: %v", refs)
	}
	if out.Str("status", "state") != "Primary" || out.Str("status", "lastSyncTime") == "" {
		t.Errorf("lost the state or last sync: %v", out.Map("status"))
	}
	text := strings.ToLower(jsonString(out))
	for _, bad := range []string{"g-secret", "m-secret", "annotations", "uid"} {
		if strings.Contains(text, bad) {
			t.Errorf("%q survived the projection: %s", bad, text)
		}
	}
}

func TestAKastenPolicyIsKeptAsWhatItSelectsItsActionsItsProfileNameAndItsValidation(t *testing.T) {
	out := catProject(t, "policies.config.kio.kasten.io", snapshot.Object{
		"metadata": map[string]any{"name": "daily-vm-backup", "namespace": "kasten-io", "uid": "u", "creationTimestamp": "2026-11-01T00:00:00Z", "annotations": map[string]any{"a": "b"}},
		"spec": map[string]any{
			"frequency": "@daily", "paused": true, "comment": "contact bob@example.com", "createdBy": "alice", "modifiedBy": "bob", "lastModifyHash": "h",
			"retention": map[string]any{"daily": int64(7)},
			"selector": map[string]any{
				"matchLabels":      map[string]any{"k10.kasten.io/appNamespace": "prod"},
				"matchExpressions": []any{map[string]any{"key": "k10.kasten.io/appNamespace", "operator": "NotIn", "values": []any{"prod-test"}}}},
			"actions": []any{
				map[string]any{"action": "backup", "backupParameters": map[string]any{"filters": map[string]any{"includeResources": []any{map[string]any{"name": "x"}}}}},
				map[string]any{"action": "export", "exportParameters": map[string]any{"frequency": "@daily", "exportData": map[string]any{"enabled": true},
					"profile": map[string]any{"name": "cos-export-profile", "namespace": "kasten-io"}}}},
		},
		"status": map[string]any{"validation": "Success", "hash": int64(3369880242), "error": nil},
	})
	if out.Str("metadata", "name") != "daily-vm-backup" || out.Str("metadata", "namespace") != "kasten-io" {
		t.Fatalf("lost the name or namespace: %v", out)
	}
	if out.Str("spec", "frequency") != "@daily" || out.Map("spec")["paused"] != true || out.Str("status", "validation") != "Success" {
		t.Errorf("lost the frequency, paused flag or validation: %v", out)
	}
	if out.Str("spec", "selector", "matchLabels", "k10.kasten.io/appNamespace") != "prod" {
		t.Errorf("lost the selector's labels: %v", out.Map("spec", "selector"))
	}
	if ex := out.List("spec", "selector", "matchExpressions"); len(ex) != 1 || ex[0].Str("operator") != "NotIn" || ex[0].Str("key") != "k10.kasten.io/appNamespace" {
		t.Errorf("lost the selector's expressions: %v", out.Map("spec", "selector"))
	}
	acts := out.List("spec", "actions")
	if len(acts) != 2 || acts[0].Str("action") != "backup" || acts[1].Str("action") != "export" || acts[1].Str("exportParameters", "profile", "name") != "cos-export-profile" {
		t.Errorf("lost the actions or the profile name: %v", acts)
	}
	text := strings.ToLower(jsonString(out))
	for _, bad := range []string{"bob@example.com", "alice", "annotations", "uid", "retention", "includeresources", "exportdata", "hash"} {
		if strings.Contains(text, bad) {
			t.Errorf("%q survived the projection: %s", bad, text)
		}
	}
}

func TestAKastenRestorePointIsKeptAsItsApplicationItsStateAndItsTimes(t *testing.T) {
	out := catProject(t, "restorepoints.apps.kio.kasten.io", snapshot.Object{
		"metadata": map[string]any{"name": "rp-1", "namespace": "prod", "uid": "u", "creationTimestamp": "2026-11-20T02:00:00Z",
			"labels": map[string]any{"k10.kasten.io/appName": "web-01", "k10.kasten.io/appNamespace": "prod", "k10.kasten.io/appType": "virtualMachine", "other": "x"}},
		"spec": map[string]any{"restorePointContentRef": map[string]any{"name": "content-secret"}},
		"status": map[string]any{"state": "Bound", "actionTime": "2026-11-20T02:00:09Z", "scheduledTime": "2026-11-20T02:00:00Z", "logicalSizeBytes": int64(5),
			"vmInfo": map[string]any{"status": "Running", "snapshotConsistency": "x"}},
	})
	l := out.Map("metadata", "labels")
	if l["k10.kasten.io/appName"] != "web-01" || l["k10.kasten.io/appNamespace"] != "prod" || l["k10.kasten.io/appType"] != "virtualMachine" || len(l) != 3 {
		t.Errorf("labels kept are %v, want exactly the three k10.kasten.io app labels", l)
	}
	if out.Str("status", "state") != "Bound" || out.Str("status", "actionTime") != "2026-11-20T02:00:09Z" || out.Str("status", "scheduledTime") == "" {
		t.Errorf("lost the state or times: %v", out.Map("status"))
	}
	text := strings.ToLower(jsonString(out))
	for _, bad := range []string{"content-secret", "uid", "vminfo", "logicalsizebytes"} {
		if strings.Contains(text, bad) {
			t.Errorf("%q survived the projection: %s", bad, text)
		}
	}
}
