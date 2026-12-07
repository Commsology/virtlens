package fixtures_test

import (
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// storageSeeds are real-looking strings put into the objects the Disks, CPU and
// Memory tables read, in the fields a real cluster fills: provisioner and CSI
// attributes, volume handles, import URLs and registry paths, secret and
// config map names, storage class names a customer chose, and the cluster
// settings a customer edits. None may survive sanitising.
var storageSeeds = []string{
	"payroll-db-01-data", "payroll-prod", "acme-payroll-fast-ssd", "acme-wkr-7", "acmecorp",
	"images.acmecorp.com", "registry.acmecorp.com", "payroll/golden", "payroll-pull-secret", "payroll-ca",
	"payroll-rbd-pool", "payroll-migration-nad", "payroll-ksm", "acme-payroll-ceph", "csi-vol-8f6c1d52",
	"0a1b2c3d-1111-2222-3333-444455556666", "8f6c1d52-3b0a-4c3e-9d7e-5a1b2c3d4e5f", "jsmith", "10.240.64.7",
}

func storageBundle() *fixtures.Bundle {
	const pvUID = "0a1b2c3d-1111-2222-3333-444455556666"
	list := func(group, version, resource string, items ...snapshot.Object) fixtures.List {
		return fixtures.List{Group: group, Version: version, Resource: resource, Items: items}
	}
	pvc := snapshot.Object{
		"apiVersion": "v1", "kind": "PersistentVolumeClaim",
		"metadata": map[string]any{
			"name": "payroll-db-01-data", "namespace": "payroll-prod", "uid": "8f6c1d52-3b0a-4c3e-9d7e-5a1b2c3d4e5f",
			"annotations": map[string]any{
				"pv.kubernetes.io/bind-completed":                     "yes",
				"volume.kubernetes.io/storage-provisioner":            "rook-ceph.rbd.csi.ceph.com",
				"volume.kubernetes.io/selected-node":                  "acme-wkr-7",
				"cdi.kubevirt.io/storage.import.endpoint":             "https://images.acmecorp.com/golden/payroll/rhel9.qcow2",
				"cdi.kubevirt.io/storage.import.source":               "registry",
				"cdi.kubevirt.io/storage.import.registryImportMethod": "node",
				"cdi.kubevirt.io/storage.import.importPodName":        "importer-payroll-db-01-data",
				"csi.volume.kubernetes.io/nodeid":                     `{"rook-ceph.rbd.csi.ceph.com":"acme-wkr-7"}`,
				"requested-by":                                        "jsmith",
			},
			"labels":          map[string]any{"app": "containerized-data-importer", "owner-contact": "jsmith@acmecorp.com"},
			"ownerReferences": []any{map[string]any{"apiVersion": "cdi.kubevirt.io/v1beta1", "kind": "DataVolume", "name": "payroll-db-01-data", "uid": pvUID}},
		},
		"spec": map[string]any{
			"accessModes": []any{"ReadWriteMany"}, "storageClassName": "acme-payroll-fast-ssd", "volumeMode": "Block",
			"volumeName": "pvc-" + pvUID, "resources": map[string]any{"requests": map[string]any{"storage": "500Gi"}},
		},
		"status": map[string]any{"phase": "Bound", "capacity": map[string]any{"storage": "500Gi"}},
	}
	pv := snapshot.Object{
		"apiVersion": "v1", "kind": "PersistentVolume",
		"metadata": map[string]any{"name": "pvc-" + pvUID, "annotations": map[string]any{"pv.kubernetes.io/provisioned-by": "rook-ceph.rbd.csi.ceph.com"}},
		"spec": map[string]any{
			"claimRef":         map[string]any{"name": "payroll-db-01-data", "namespace": "payroll-prod", "uid": "8f6c1d52-3b0a-4c3e-9d7e-5a1b2c3d4e5f"},
			"storageClassName": "acme-payroll-fast-ssd",
			"csi": map[string]any{
				"driver":       "rook-ceph.rbd.csi.ceph.com",
				"volumeHandle": "0001-0009-rook-ceph-0000000000000001-" + pvUID,
				"volumeAttributes": map[string]any{
					"clusterID": "acme-payroll-ceph", "pool": "payroll-rbd-pool", "imageName": "csi-vol-8f6c1d52-3b0a-4c3e-9d7e-5a1b2c3d4e5f",
					"journalPool": "payroll-rbd-pool", "storage.kubernetes.io/csiProvisionerIdentity": "1731900000000-8081-rook-ceph.rbd.csi.ceph.com",
				},
			},
			"nodeAffinity": map[string]any{"required": map[string]any{"nodeSelectorTerms": []any{map[string]any{"matchExpressions": []any{
				map[string]any{"key": "topology.kubernetes.io/zone", "operator": "In", "values": []any{"acme-wkr-7"}}}}}}},
		},
	}
	dv := snapshot.Object{
		"apiVersion": "cdi.kubevirt.io/v1beta1", "kind": "DataVolume",
		"metadata": map[string]any{"name": "payroll-db-01-data", "namespace": "payroll-prod", "uid": pvUID,
			"annotations": map[string]any{"cdi.kubevirt.io/storage.deleteAfterCompletion": "true", "contact": "jane.smith@acmecorp.com"}},
		"spec": map[string]any{
			"source": map[string]any{"registry": map[string]any{
				"url": "docker://registry.acmecorp.com/payroll/golden:9", "secretRef": "payroll-pull-secret", "certConfigMap": "payroll-ca"}},
			"storage": map[string]any{"storageClassName": "acme-payroll-fast-ssd", "resources": map[string]any{"requests": map[string]any{"storage": "500Gi"}}},
		},
		"status": map[string]any{"phase": "Succeeded", "progress": "100.0%"},
	}
	kubevirt := snapshot.Object{
		"apiVersion": "kubevirt.io/v1", "kind": "KubeVirt",
		"metadata": map[string]any{"name": "kubevirt-kubevirt-hyperconverged", "namespace": "openshift-cnv", "uid": "8f6c1d52-3b0a-4c3e-9d7e-5a1b2c3d4e5f"},
		"spec": map[string]any{"configuration": map[string]any{
			"cpuModel": "Nehalem", "migrations": map[string]any{"network": "payroll-migration-nad"},
			"ksmConfiguration":     map[string]any{"nodeLabelSelector": map[string]any{"matchLabels": map[string]any{"payroll-ksm": "true"}}},
			"permittedHostDevices": map[string]any{"pciHostDevices": []any{map[string]any{"pciDeviceSelector": "10DE:1EB8", "resourceName": "nvidia.com/T4"}}},
		}, "imagePullSecrets": []any{map[string]any{"name": "payroll-pull-secret"}}},
		"status": map[string]any{"observedKubeVirtRegistry": "registry.redhat.io/container-native-virtualization"},
	}
	hco := snapshot.Object{
		"apiVersion": "hco.kubevirt.io/v1beta1", "kind": "HyperConverged",
		"metadata": map[string]any{"name": "kubevirt-hyperconverged", "namespace": "openshift-cnv"},
		"spec": map[string]any{
			"higherWorkloadDensity": map[string]any{"memoryOvercommitPercentage": float64(150)},
			"storageImport":         map[string]any{"insecureRegistries": []any{"registry.acmecorp.com:5000"}},
			"liveMigrationConfig":   map[string]any{"network": "payroll-migration-nad"},
			"workloads":             map[string]any{"nodePlacement": map[string]any{"nodeSelector": map[string]any{"payroll-ksm": "true", "kubernetes.io/hostname": "acme-wkr-7"}}},
		},
	}
	vm := snapshot.Object{
		"apiVersion": "kubevirt.io/v1", "kind": "VirtualMachine",
		"metadata": map[string]any{"name": "payroll-db-01", "namespace": "payroll-prod", "uid": "8f6c1d52-3b0a-4c3e-9d7e-5a1b2c3d4e5f"},
		"spec": map[string]any{"template": map[string]any{"spec": map[string]any{"volumes": []any{
			map[string]any{"name": "data", "persistentVolumeClaim": map[string]any{"claimName": "payroll-db-01-data"}}}}}},
	}
	return &fixtures.Bundle{
		Meta: fixtures.Meta{BundleVersion: fixtures.BundleVersion, ClusterName: "acme-prod-cluster", ClusterVersion: "v1.34.2",
			CapturedAt: time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC), VirtLensVersion: "dev", FullRead: true},
		Lists: []fixtures.List{
			list("", "v1", "persistentvolumeclaims", pvc), list("", "v1", "persistentvolumes", pv),
			list("cdi.kubevirt.io", "v1beta1", "datavolumes", dv), list("kubevirt.io", "v1", "kubevirts", kubevirt),
			list("hco.kubevirt.io", "v1beta1", "hyperconvergeds", hco), list("kubevirt.io", "v1", "virtualmachines", vm),
		},
	}
}

func TestNoRealStringSurvivesInClaimsDataVolumesVolumeHandlesOrTheClusterSettingsObjects(t *testing.T) {
	out, err := fixtures.Sanitise(storageBundle(), identity())
	if err != nil {
		t.Fatal(err)
	}
	names, content := written(t, out)
	all := strings.ToLower(names + content)
	for _, s := range storageSeeds {
		if i := strings.Index(all, strings.ToLower(s)); i >= 0 {
			t.Errorf("%q survived: ...%s...", s, all[max(0, i-60):min(len(all), i+80)])
		}
	}
}

func TestWhatTheTablesReadFromClaimsDataVolumesAndTheSettingsObjectsStillReadsAfterSanitising(t *testing.T) {
	out, err := fixtures.Sanitise(storageBundle(), identity())
	if err != nil {
		t.Fatal(err)
	}
	s := out.Snapshot()
	pvc := s.Of("persistentvolumeclaims")[0]
	if n, _ := pvc.Int("spec", "resources", "requests", "storage"); n != 0 || pvc.Str("spec", "resources", "requests", "storage") != "500Gi" ||
		pvc.Str("status", "capacity", "storage") != "500Gi" || pvc.Str("spec", "volumeMode") != "Block" || pvc.Str("status", "phase") != "Bound" {
		t.Errorf("sizes and mode were damaged: %v", pvc)
	}
	// The claim, the data volume and the VM must still name each other.
	vmClaim := s.VMs()[0].List("spec", "template", "spec", "volumes")[0].Str("persistentVolumeClaim", "claimName")
	if vmClaim == "" || vmClaim != pvc.Str("metadata", "name") || vmClaim != s.Of("datavolumes.cdi.kubevirt.io")[0].Str("metadata", "name") {
		t.Errorf("the VM names claim %q, the claim is %q", vmClaim, pvc.Str("metadata", "name"))
	}
	if pvc.Str("spec", "storageClassName") != s.Of("datavolumes.cdi.kubevirt.io")[0].Str("spec", "storage", "storageClassName") {
		t.Error("the claim and the data volume no longer share a storage class")
	}
	if n, ok := s.Of("hyperconvergeds.hco.kubevirt.io")[0].Int("spec", "higherWorkloadDensity", "memoryOvercommitPercentage"); !ok || n != 150 {
		t.Errorf("overcommit %d %v", n, ok)
	}
	if s.Of("kubevirts.kubevirt.io")[0].Str("spec", "configuration", "cpuModel") != "Nehalem" {
		t.Error("the default CPU model was damaged")
	}
}
