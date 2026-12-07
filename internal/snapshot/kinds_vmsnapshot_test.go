package snapshot_test

import (
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func TestTheSnapshotRestoreAndExportKindsAreRegisteredWithProjections(t *testing.T) {
	for _, want := range []struct{ id, group, version string }{
		{"virtualmachinesnapshots.snapshot.kubevirt.io", "snapshot.kubevirt.io", "v1beta1"},
		{"virtualmachinesnapshotcontents.snapshot.kubevirt.io", "snapshot.kubevirt.io", "v1beta1"},
		{"virtualmachinerestores.snapshot.kubevirt.io", "snapshot.kubevirt.io", "v1beta1"},
		{"virtualmachineexports.export.kubevirt.io", "export.kubevirt.io", "v1beta1"},
	} {
		k, ok := find(want.id)
		if !ok || k.Group != want.group || k.Version != want.version || !k.Namespaced || k.Project == nil {
			t.Errorf("%s: %+v registered %v; want namespaced with a projection", want.id, k, ok)
		}
	}
}

func TestSnapshotRestoreAndExportObjectsKeepOnlyTheClaimsTheyName(t *testing.T) {
	content := projectOf(t, "virtualmachinesnapshotcontents.snapshot.kubevirt.io", snapshot.Object{
		"metadata": map[string]any{"name": "c", "namespace": "n", "uid": "u"},
		"spec": map[string]any{"source": map[string]any{"virtualMachine": map[string]any{"spec": map[string]any{"big": "x"}}},
			"volumeBackups": []any{map[string]any{"volumeName": "root", "volumeSnapshotName": "s1", "persistentVolumeClaim": map[string]any{
				"metadata": map[string]any{"name": "claim", "labels": map[string]any{"x": "y"}}, "spec": map[string]any{"storageClassName": "ceph"}}}}}})
	if got := content.List("spec", "volumeBackups")[0].Str("persistentVolumeClaim", "metadata", "name"); got != "claim" {
		t.Errorf("backup claim %q: %v", got, content)
	}
	if content.Has("spec", "source") || content.Has("spec", "volumeBackups") && content.List("spec", "volumeBackups")[0].Has("persistentVolumeClaim", "spec") {
		t.Errorf("a VM spec or claim spec survived: %v", content)
	}
	restore := projectOf(t, "virtualmachinerestores.snapshot.kubevirt.io", snapshot.Object{
		"metadata": map[string]any{"name": "r", "namespace": "n"},
		"status":   map[string]any{"restores": []any{map[string]any{"volumeName": "root", "persistentVolumeClaim": "claim", "volumeSnapshotName": "s", "dataVolumeName": "dv"}}, "conditions": []any{map[string]any{"message": "free"}}}})
	if r := restore.List("status", "restores"); len(r) != 1 || r[0].Str("persistentVolumeClaim") != "claim" || r[0].Str("dataVolumeName") != "dv" {
		t.Errorf("restore: %v", restore)
	}
	export := projectOf(t, "virtualmachineexports.export.kubevirt.io", snapshot.Object{
		"metadata": map[string]any{"name": "e", "namespace": "n"},
		"spec":     map[string]any{"source": map[string]any{"apiGroup": "", "kind": "PersistentVolumeClaim", "name": "claim"}, "tokenSecretRef": "secret-name"}})
	if export.Str("spec", "source", "kind") != "PersistentVolumeClaim" || export.Str("spec", "source", "name") != "claim" || export.Has("spec", "tokenSecretRef") {
		t.Errorf("export: %v", export)
	}
}

func TestAClaimKeepsItsRestoreLabelsAndAnnotations(t *testing.T) {
	out := projectOf(t, "persistentvolumeclaims", snapshot.Object{"metadata": map[string]any{"name": "c", "namespace": "n",
		"labels":      map[string]any{"restore.kubevirt.io/owned-by-vm": "a", "other": "x"},
		"annotations": map[string]any{"restore.kubevirt.io/name": "r1", "unrelated": "y"}}})
	if out.Str("metadata", "labels", "restore.kubevirt.io/owned-by-vm") != "a" || out.Str("metadata", "annotations", "restore.kubevirt.io/name") != "r1" {
		t.Errorf("restore marks lost: %v", out)
	}
	if out.Has("metadata", "labels", "other") || out.Has("metadata", "annotations", "unrelated") {
		t.Errorf("unread keys survived: %v", out)
	}
}

func TestAClaimKeepsItsDataSourceRefSoAPopulatorCanBeTold(t *testing.T) {
	out := projectOf(t, "persistentvolumeclaims", snapshot.Object{"metadata": map[string]any{"name": "c", "namespace": "n"},
		"spec": map[string]any{"dataSourceRef": map[string]any{"apiGroup": "cdi.kubevirt.io", "kind": "VolumeImportSource", "name": "imp", "namespace": "n"}}})
	if out.Str("spec", "dataSourceRef", "kind") != "VolumeImportSource" || out.Str("spec", "dataSourceRef", "apiGroup") != "cdi.kubevirt.io" || out.Str("spec", "dataSourceRef", "name") != "imp" {
		t.Errorf("%v", out)
	}
}
