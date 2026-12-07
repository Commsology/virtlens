package snapshot_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func TestPVCsAndDataVolumesAreRegistered(t *testing.T) {
	for _, want := range []struct {
		id, group, version string
	}{
		{"persistentvolumeclaims", "", "v1"},
		{"datavolumes.cdi.kubevirt.io", "cdi.kubevirt.io", "v1beta1"},
	} {
		k, ok := find(want.id)
		if !ok || k.Group != want.group || k.Version != want.version || !k.Namespaced {
			t.Errorf("%s: %+v registered %v; want namespaced", want.id, k, ok)
		}
		if ok && k.Project == nil {
			t.Errorf("%s has no projection, so whole objects would be stored and captured", want.id)
		}
	}
}

func TestAPVCIsKeptOnlyAsWhatTheDisksTableReads(t *testing.T) {
	k, _ := find("persistentvolumeclaims")
	if k.Project == nil {
		t.Fatal("no projection")
	}
	in := snapshot.Object{
		"metadata": map[string]any{"name": "c", "namespace": "n", "uid": "u-1", "annotations": map[string]any{"cdi.kubevirt.io/storage.pod.restarts": "0"},
			"ownerReferences": []any{map[string]any{"name": "dv"}}},
		"spec": map[string]any{"accessModes": []any{"ReadWriteMany"}, "storageClassName": "ceph", "volumeMode": "Block", "volumeName": "pv-1",
			"resources": map[string]any{"requests": map[string]any{"storage": "30Gi"}}},
		"status": map[string]any{"phase": "Bound", "capacity": map[string]any{"storage": "32Gi"}, "accessModes": []any{"ReadWriteMany"}},
	}
	out := k.Project(in)
	for path, want := range map[string]string{
		"metadata.name": "c", "metadata.namespace": "n", "spec.storageClassName": "ceph", "spec.volumeMode": "Block",
		"spec.resources.requests.storage": "30Gi", "status.phase": "Bound", "status.capacity.storage": "32Gi",
	} {
		if got := out.Str(strings.Split(path, ".")...); got != want {
			t.Errorf("%s = %q, want %q", path, got, want)
		}
	}
	if got, _ := out.Map("spec")["accessModes"].([]any); len(got) != 1 || got[0] != "ReadWriteMany" {
		t.Errorf("accessModes lost: %v", out)
	}
	// The storage tables (T11) also read owner references and CDI annotations, so the
	// one registration keeps those; the uid and any other annotation are still dropped.
	for _, gone := range [][]string{{"metadata", "uid"}} {
		if out.Has(gone...) {
			t.Errorf("%v survived the projection", gone)
		}
	}
}

func TestADataVolumeIsKeptOnlyAsWhatTheDisksTableReads(t *testing.T) {
	k, _ := find("datavolumes.cdi.kubevirt.io")
	if k.Project == nil {
		t.Fatal("no projection")
	}
	in := snapshot.Object{
		"metadata": map[string]any{"name": "d", "namespace": "n", "uid": "u-2", "annotations": map[string]any{"a": "b"}},
		"spec": map[string]any{
			"source":  map[string]any{"registry": map[string]any{"url": "docker://quay.io/x", "secretRef": "pull-secret"}},
			"storage": map[string]any{"storageClassName": "ceph", "volumeMode": "Block", "accessModes": []any{"ReadWriteOnce"}, "resources": map[string]any{"requests": map[string]any{"storage": "20Gi"}}},
		},
		"status": map[string]any{"phase": "ImportInProgress", "progress": "40%"},
	}
	out := k.Project(in)
	if out.Str("spec", "storage", "storageClassName") != "ceph" || out.Str("spec", "storage", "resources", "requests", "storage") != "20Gi" ||
		out.Str("spec", "storage", "volumeMode") != "Block" || out.Str("status", "phase") != "ImportInProgress" {
		t.Fatalf("lost what the table reads: %v", out)
	}
	// The storage tables (T11) read which source a data volume has, never its address or secrets.
	if out.Has("spec", "source", "registry", "url") || out.Has("spec", "source", "registry", "secretRef") || out.Has("metadata", "uid") || out.Has("metadata", "annotations") {
		t.Errorf("kept more than the table reads: %v", out)
	}
}

func TestTheHyperConvergedObjectIsReadOnlyInOpenshiftCNV(t *testing.T) {
	k, ok := find("hyperconvergeds.hco.kubevirt.io")
	if !ok || k.Group != "hco.kubevirt.io" || k.Version != "v1beta1" || !k.Namespaced || k.Namespace != "openshift-cnv" {
		t.Fatalf("%+v registered %v", k, ok)
	}
	if k.Project == nil {
		t.Fatal("no projection")
	}
	in := snapshot.Object{
		"metadata": map[string]any{"name": "kubevirt-hyperconverged", "namespace": "openshift-cnv", "uid": "u"},
		"spec":     map[string]any{"higherWorkloadDensity": map[string]any{"memoryOvercommitPercentage": 150}, "tlsSecurityProfile": map[string]any{"type": "Custom"}},
	}
	out := k.Project(in)
	if n, ok := out.Int("spec", "higherWorkloadDensity", "memoryOvercommitPercentage"); !ok || n != 150 {
		t.Fatalf("lost the overcommit percentage: %v", out)
	}
	if out.Has("spec", "tlsSecurityProfile") || out.Has("metadata", "uid") {
		t.Errorf("kept more than the table reads: %v", out)
	}
}

func TestTheKubeVirtObjectIsReadOnlyInOpenshiftCNVAndKeptAsTheDefaultCPUModelOnly(t *testing.T) {
	k, ok := find("kubevirts.kubevirt.io")
	if !ok || k.Group != "kubevirt.io" || k.Version != "v1" || !k.Namespaced || k.Namespace != "openshift-cnv" || k.Project == nil {
		t.Fatalf("%+v registered %v", k, ok)
	}
	in := snapshot.Object{
		"metadata": map[string]any{"name": "kv", "namespace": "openshift-cnv", "uid": "u"},
		"spec":     map[string]any{"configuration": map[string]any{"cpuModel": "Nehalem", "developerConfiguration": map[string]any{"x": 1}}},
	}
	out := k.Project(in)
	if out.Str("spec", "configuration", "cpuModel") != "Nehalem" || out.Has("spec", "configuration", "developerConfiguration") || out.Has("metadata", "uid") {
		t.Fatalf("projection: %v", out)
	}
}
