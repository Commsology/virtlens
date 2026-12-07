package snapshot_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// The storage tables read these kinds. None sets FullRead: every registered kind
// is part of the full-read check, so no flag says which are.
func TestTheStorageKindsAreRegisteredWithTheRightScopeAndAProjection(t *testing.T) {
	for _, want := range []struct {
		id, group, version string
		namespaced         bool
	}{
		{"persistentvolumeclaims", "", "v1", true},
		{"persistentvolumes", "", "v1", false},
		{"storageclasses.storage.k8s.io", "storage.k8s.io", "v1", false},
		{"storageprofiles.cdi.kubevirt.io", "cdi.kubevirt.io", "v1beta1", false},
		{"datavolumes.cdi.kubevirt.io", "cdi.kubevirt.io", "v1beta1", true},
		{"datasources.cdi.kubevirt.io", "cdi.kubevirt.io", "v1beta1", true},
		{"dataimportcrons.cdi.kubevirt.io", "cdi.kubevirt.io", "v1beta1", true},
		{"plans.forklift.konveyor.io", "forklift.konveyor.io", "v1beta1", true},
		{"migrations.forklift.konveyor.io", "forklift.konveyor.io", "v1beta1", true},
	} {
		k, ok := find(want.id)
		if !ok || k.Group != want.group || k.Version != want.version || k.Namespaced != want.namespaced {
			t.Errorf("%s: %+v registered %v; want namespaced %v", want.id, k, ok, want.namespaced)
		}
		if ok && k.Project == nil {
			t.Errorf("%s has no projection, so whole objects would be stored and captured", want.id)
		}
	}
}

func projectOf(t *testing.T, kind string, in snapshot.Object) snapshot.Object {
	t.Helper()
	k, ok := find(kind)
	if !ok || k.Project == nil {
		t.Fatalf("%s has no projection", kind)
	}
	return k.Project(in)
}

func TestAPVCIsKeptOnlyAsWhatTheStorageTablesRead(t *testing.T) {
	in := snapshot.Object{
		"metadata": map[string]any{"name": "c", "namespace": "n", "uid": "u-1", "creationTimestamp": "2026-11-01T00:00:00Z", "resourceVersion": "9",
			"labels":          map[string]any{"plan": "p-uid", "vmID": "vm-1", "persistent-state-for": "vm-a", "noise": "x"},
			"annotations":     map[string]any{"cdi.kubevirt.io/storage.contentType": "kubevirt", "forklift.konveyor.io/x": "y", "volume.kubernetes.io/selected-node": "10.0.0.5", "other": "secret-ish", "cdi.kubevirt.io/storage.import.endpoint": "https://files.corp.example/disk.qcow2"},
			"ownerReferences": []any{map[string]any{"apiVersion": "cdi.kubevirt.io/v1beta1", "kind": "DataVolume", "name": "dv", "uid": "u-2", "controller": true}}},
		"spec": map[string]any{"accessModes": []any{"ReadWriteMany"}, "storageClassName": "ceph", "volumeMode": "Block", "volumeName": "pv-1",
			"resources": map[string]any{"requests": map[string]any{"storage": "30Gi"}}, "dataSourceRef": map[string]any{"name": "x"}},
		"status": map[string]any{"phase": "Bound", "capacity": map[string]any{"storage": "32Gi"}, "accessModes": []any{"ReadWriteMany"}},
	}
	out := projectOf(t, "persistentvolumeclaims", in)
	for path, want := range map[string]string{
		"metadata.name": "c", "metadata.namespace": "n", "metadata.creationTimestamp": "2026-11-01T00:00:00Z",
		"metadata.labels.plan": "p-uid", "metadata.labels.vmID": "vm-1", "metadata.labels.persistent-state-for": "vm-a",
		"metadata.annotations.cdi.kubevirt.io/storage.contentType": "kubevirt",
		"spec.storageClassName": "ceph", "spec.volumeMode": "Block", "spec.volumeName": "pv-1",
		"spec.resources.requests.storage": "30Gi", "status.phase": "Bound", "status.capacity.storage": "32Gi",
	} {
		// Keys with dots are looked up whole: split the path only at the known map names.
		got := lookup(out, path)
		if got != want {
			t.Errorf("%s = %q, want %q", path, got, want)
		}
	}
	if refs := out.List("metadata", "ownerReferences"); len(refs) != 1 || refs[0].Str("kind") != "DataVolume" || refs[0].Str("name") != "dv" {
		t.Errorf("owner references lost: %v", out)
	}
	for _, gone := range [][]string{{"metadata", "uid"}, {"metadata", "resourceVersion"}, {"metadata", "labels", "noise"}} {
		if out.Has(gone...) {
			t.Errorf("%v survived the projection", gone)
		}
	}
	an := out.Map("metadata", "annotations")
	for _, gone := range []string{"other", "volume.kubernetes.io/selected-node", "cdi.kubevirt.io/storage.import.endpoint"} {
		if _, ok := an[gone]; ok {
			t.Errorf("annotation %s survived: an endpoint, a node or free text is not read by any table", gone)
		}
	}
}

// lookup reads dotted paths whose last element may itself contain dots (annotation keys).
func lookup(o snapshot.Object, path string) string {
	for _, m := range []string{"labels", "annotations"} {
		if before, after, ok := strings.Cut(path, "."+m+"."); ok {
			return o.Str(append(strings.Split(before, "."), m, after)...)
		}
	}
	return o.Str(strings.Split(path, ".")...)
}

func TestAPVIsKeptOnlyAsWhatTheStorageTablesRead(t *testing.T) {
	in := snapshot.Object{
		"metadata": map[string]any{"name": "pvc-1", "uid": "u", "annotations": map[string]any{"pv.kubernetes.io/provisioned-by": "x"}},
		"spec": map[string]any{"claimRef": map[string]any{"namespace": "n", "name": "c", "uid": "u2", "resourceVersion": "4"}, "storageClassName": "ceph",
			"capacity": map[string]any{"storage": "30Gi"}, "accessModes": []any{"ReadWriteOnce"}, "volumeMode": "Block", "persistentVolumeReclaimPolicy": "Retain",
			"nodeAffinity": map[string]any{"required": map[string]any{}},
			"csi":          map[string]any{"driver": "rbd.csi.ceph.com", "volumeHandle": "0001-0011-openshift-storage-0000000000000001-4e1a", "volumeAttributes": map[string]any{"imageName": "csi-vol-4e1a", "pool": "p"}}},
		"status": map[string]any{"phase": "Bound"},
	}
	out := projectOf(t, "persistentvolumes", in)
	for path, want := range map[string]string{
		"metadata.name": "pvc-1", "spec.claimRef.namespace": "n", "spec.claimRef.name": "c", "spec.storageClassName": "ceph",
		"spec.persistentVolumeReclaimPolicy": "Retain", "spec.csi.driver": "rbd.csi.ceph.com", "status.phase": "Bound", "spec.capacity.storage": "30Gi",
	} {
		if got := out.Str(strings.Split(path, ".")...); got != want {
			t.Errorf("%s = %q, want %q", path, got, want)
		}
	}
	for _, gone := range [][]string{{"metadata", "uid"}, {"metadata", "annotations"}, {"spec", "nodeAffinity"}, {"spec", "csi", "volumeHandle"}, {"spec", "csi", "volumeAttributes"}, {"spec", "claimRef", "uid"}} {
		if out.Has(gone...) {
			t.Errorf("%v survived the projection; no table reads it", gone)
		}
	}
}

func TestAStorageClassKeepsOnlyThePoolParametersAndNoSecretNames(t *testing.T) {
	in := snapshot.Object{
		"metadata":    map[string]any{"name": "rbd", "uid": "u", "annotations": map[string]any{"storageclass.kubernetes.io/is-default-class": "true", "storageclass.kubevirt.io/is-default-virt-class": "true", "other": "x"}},
		"provisioner": "openshift-storage.rbd.csi.ceph.com", "reclaimPolicy": "Delete", "volumeBindingMode": "Immediate", "allowVolumeExpansion": true,
		"parameters": map[string]any{"clusterID": "openshift-storage", "pool": "ocs-storagecluster-cephblockpool", "fsName": "fs", "imageFeatures": "layering",
			"csi.storage.k8s.io/provisioner-secret-name": "rook-csi-rbd-provisioner", "csi.storage.k8s.io/provisioner-secret-namespace": "openshift-storage",
			"resourceGroup": "customer-rg", "tags": "team:ops", "encryptionKey": "crn:v1:bluemix:public:kms:eu-de:a/0123456789abcdef0123456789abcdef:key"},
	}
	out := projectOf(t, "storageclasses.storage.k8s.io", in)
	p := out.Map("parameters")
	for _, want := range []string{"clusterID", "pool", "fsName"} {
		if _, ok := p[want]; !ok {
			t.Errorf("parameter %s lost; the shared pool check needs it", want)
		}
	}
	for _, gone := range []string{"csi.storage.k8s.io/provisioner-secret-name", "resourceGroup", "tags", "encryptionKey", "imageFeatures"} {
		if _, ok := p[gone]; ok {
			t.Errorf("parameter %s survived the projection", gone)
		}
	}
	if out.Str("provisioner") != "openshift-storage.rbd.csi.ceph.com" || out.Str("reclaimPolicy") != "Delete" || out.Str("volumeBindingMode") != "Immediate" {
		t.Errorf("lost class fields: %v", out)
	}
	if got := out.Str("metadata", "annotations", "storageclass.kubevirt.io/is-default-virt-class"); got != "true" {
		t.Errorf("virt default lost: %v", out)
	}
	if out.Has("metadata", "annotations", "other") || out.Has("metadata", "uid") {
		t.Errorf("unread metadata survived: %v", out)
	}
}

func TestADataVolumeKeepsItsSourceTypeButNotItsAddressOrSecretNames(t *testing.T) {
	in := snapshot.Object{
		"metadata": map[string]any{"name": "d", "namespace": "n", "uid": "u", "creationTimestamp": "2026-11-01T00:00:00Z",
			"ownerReferences": []any{map[string]any{"kind": "VirtualMachine", "name": "vm-a", "uid": "u3"}}, "labels": map[string]any{"plan": "p"}},
		"spec": map[string]any{
			"source":  map[string]any{"http": map[string]any{"url": "https://files.corp.example/d.qcow2", "secretRef": "my-secret", "certConfigMap": "my-ca"}},
			"storage": map[string]any{"storageClassName": "ceph", "volumeMode": "Block", "accessModes": []any{"ReadWriteMany"}, "resources": map[string]any{"requests": map[string]any{"storage": "30Gi"}}}},
		"status": map[string]any{"phase": "ImportInProgress", "progress": "42.0%", "restartCount": float64(2), "claimName": "d",
			"conditions": []any{map[string]any{"type": "Running", "status": "True", "reason": "Pod", "message": "importing from files.corp.example", "lastHeartbeatTime": "x"}}},
	}
	out := projectOf(t, "datavolumes.cdi.kubevirt.io", in)
	if !out.Has("spec", "source", "http") {
		t.Fatalf("the source type is gone: %v", out)
	}
	for _, gone := range [][]string{{"spec", "source", "http", "url"}, {"spec", "source", "http", "secretRef"}, {"spec", "source", "http", "certConfigMap"}, {"metadata", "uid"}} {
		if out.Has(gone...) {
			t.Errorf("%v survived the projection", gone)
		}
	}
	if n, _ := out.Int("status", "restartCount"); n != 2 || out.Str("status", "progress") != "42.0%" || out.Str("spec", "storage", "storageClassName") != "ceph" {
		t.Errorf("lost what the table reads: %v", out)
	}
	if c := out.List("status", "conditions"); len(c) != 1 || c[0].Str("type") != "Running" || c[0].Str("reason") != "Pod" {
		t.Errorf("conditions: %v", c)
	}
	if out.List("metadata", "ownerReferences")[0].Str("name") != "vm-a" {
		t.Errorf("owner lost: %v", out)
	}
}

func TestADataVolumeKeepsAPVCOrSnapshotSourceByName(t *testing.T) {
	in := snapshot.Object{"metadata": map[string]any{"name": "d", "namespace": "n"},
		"spec": map[string]any{"source": map[string]any{"pvc": map[string]any{"namespace": "src", "name": "golden"}}}}
	out := projectOf(t, "datavolumes.cdi.kubevirt.io", in)
	if out.Str("spec", "source", "pvc", "name") != "golden" || out.Str("spec", "source", "pvc", "namespace") != "src" {
		t.Fatalf("a clone's source is how clones are traced: %v", out)
	}
}

func TestAnImageCronKeepsItsScheduleAndRegistryButNotItsSecrets(t *testing.T) {
	in := snapshot.Object{
		"metadata": map[string]any{"name": "rhel9-image-cron", "namespace": "openshift-virtualization-os-images", "uid": "u"},
		"spec": map[string]any{"schedule": "0 */12 * * *", "importsToKeep": float64(3), "managedDataSource": "rhel9", "garbageCollect": "Outdated",
			"template": map[string]any{"spec": map[string]any{"source": map[string]any{"registry": map[string]any{
				"url": "docker://registry.redhat.io/rhel9/rhel-guest-image:latest", "pullMethod": "node", "secretRef": "pull-secret", "certConfigMap": "ca"}},
				"storage": map[string]any{"resources": map[string]any{"requests": map[string]any{"storage": "30Gi"}}}}}},
		"status": map[string]any{"lastImportTimestamp": "2026-11-18T12:00:00Z", "lastExecutionTimestamp": "2026-11-18T12:00:00Z",
			"lastImportedPVC": map[string]any{"name": "rhel9-aaa", "namespace": "openshift-virtualization-os-images"},
			"currentImports":  []any{map[string]any{"DataVolumeName": "rhel9-aaa", "Digest": "sha256:abc"}},
			"conditions":      []any{map[string]any{"type": "UpToDate", "status": "True"}}},
	}
	out := projectOf(t, "dataimportcrons.cdi.kubevirt.io", in)
	if out.Str("spec", "schedule") != "0 */12 * * *" || out.Str("spec", "managedDataSource") != "rhel9" ||
		out.Str("spec", "template", "spec", "source", "registry", "url") != "docker://registry.redhat.io/rhel9/rhel-guest-image:latest" ||
		out.Str("status", "lastImportTimestamp") != "2026-11-18T12:00:00Z" || out.Str("status", "lastImportedPVC", "name") != "rhel9-aaa" {
		t.Fatalf("lost what the table reads: %v", out)
	}
	if n, _ := out.Int("spec", "importsToKeep"); n != 3 {
		t.Errorf("importsToKeep lost: %v", out)
	}
	for _, gone := range [][]string{{"spec", "template", "spec", "source", "registry", "secretRef"}, {"spec", "template", "spec", "source", "registry", "certConfigMap"}, {"metadata", "uid"}} {
		if out.Has(gone...) {
			t.Errorf("%v survived", gone)
		}
	}
}

func TestADataSourceKeepsItsSourceAndReadyCondition(t *testing.T) {
	in := snapshot.Object{"metadata": map[string]any{"name": "rhel9", "namespace": "openshift-virtualization-os-images", "uid": "u", "labels": map[string]any{"cdi.kubevirt.io/dataImportCron": "rhel9-image-cron"}},
		"spec":   map[string]any{"source": map[string]any{"pvc": map[string]any{"name": "rhel9-aaa", "namespace": "openshift-virtualization-os-images"}}},
		"status": map[string]any{"source": map[string]any{"pvc": map[string]any{"name": "rhel9-aaa"}}, "conditions": []any{map[string]any{"type": "Ready", "status": "True", "message": "free text"}}}}
	out := projectOf(t, "datasources.cdi.kubevirt.io", in)
	if out.Str("spec", "source", "pvc", "name") != "rhel9-aaa" || out.Str("metadata", "labels", "cdi.kubevirt.io/dataImportCron") != "rhel9-image-cron" {
		t.Fatalf("%v", out)
	}
	if c := out.List("status", "conditions"); len(c) != 1 || c[0].Str("type") != "Ready" || c[0].Str("status") != "True" {
		t.Errorf("conditions: %v", out)
	}
}

func TestAMigrationPlanKeepsItsUIDWhetherItIsArchivedAndStillRunningAndWhatTheMTVTableReadsButNoVMName(t *testing.T) {
	plan := snapshot.Object{"metadata": map[string]any{"name": "plan-a", "namespace": "openshift-mtv", "uid": "plan-uid", "annotations": map[string]any{"x": "y"}},
		"spec":   map[string]any{"archived": true, "provider": map[string]any{"source": map[string]any{"name": "vcenter-prod"}}, "vms": []any{map[string]any{"name": "customer-vm"}}},
		"status": map[string]any{"conditions": []any{map[string]any{"type": "Executing", "status": "True", "message": "free text"}}, "migration": map[string]any{"vms": []any{}}}}
	out := projectOf(t, "plans.forklift.konveyor.io", plan)
	if out.Str("metadata", "uid") != "plan-uid" || out.Str("metadata", "name") != "plan-a" {
		t.Fatalf("the UID is how a PVC's plan label is matched: %v", out)
	}
	if b, _ := out.Map("spec")["archived"].(bool); !b {
		t.Errorf("archived lost: %v", out)
	}
	if c := out.List("status", "conditions"); len(c) != 1 || c[0].Str("type") != "Executing" || c[0].Str("status") != "True" {
		t.Errorf("conditions: %v", out)
	}
	// T13: the MTV table reads the plan's source provider, how many VMs it names (not which)
	// and each VM's outcome; the same registration keeps them.
	if out.Str("spec", "provider", "source", "name") != "vcenter-prod" || len(out.List("spec", "vms")) != 1 || len(out.List("spec", "vms")[0]) != 0 {
		t.Errorf("the provider or the VM count was dropped, or a VM's name kept: %v", out)
	}
	if strings.Contains(fmt.Sprint(out), "customer-vm") {
		t.Errorf("a source VM's name survived: %v", out)
	}
	if out.Has("metadata", "annotations") {
		t.Errorf("annotations survived: %v", out)
	}
	mig := snapshot.Object{"metadata": map[string]any{"name": "m", "namespace": "openshift-mtv", "uid": "mig-uid"},
		"spec":   map[string]any{"plan": map[string]any{"name": "plan-a", "namespace": "openshift-mtv", "uid": "plan-uid"}},
		"status": map[string]any{"conditions": []any{map[string]any{"type": "Running", "status": "True"}}, "vms": []any{map[string]any{"id": "1"}}}}
	mo := projectOf(t, "migrations.forklift.konveyor.io", mig)
	if mo.Str("metadata", "uid") != "mig-uid" || mo.Str("spec", "plan", "name") != "plan-a" || len(mo.List("status", "vms")) != 1 || mo.List("status", "vms")[0].Has("id") {
		t.Errorf("%v", mo)
	}
}
