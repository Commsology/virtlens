package collector_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/collector"
	"github.com/neil1taylor/virtlens/internal/testcluster"
)

func storageCluster(t *testing.T, cdi bool) *testcluster.Cluster {
	c := newCluster(t)
	c.Define("", "v1", "persistentvolumeclaims", "PersistentVolumeClaim", true)
	c.Define("", "v1", "persistentvolumes", "PersistentVolume", false)
	c.Define("storage.k8s.io", "v1", "storageclasses", "StorageClass", false)
	for _, ns := range []string{"a", "b", "c"} {
		c.Add("persistentvolumeclaims", ns, "claim-"+ns, map[string]any{
			"metadata": map[string]any{"annotations": map[string]any{"free-text": "do not keep", "cdi.kubevirt.io/storage.contentType": "kubevirt"}},
			"spec":     map[string]any{"storageClassName": "ceph", "resources": map[string]any{"requests": map[string]any{"storage": "1Gi"}}}})
	}
	c.Add("persistentvolumes", "", "pv-1", map[string]any{"spec": map[string]any{"csi": map[string]any{"driver": "rbd.csi.ceph.com", "volumeHandle": "secret-handle"}}})
	c.Add("storageclasses", "", "ceph", map[string]any{"provisioner": "rbd.csi.ceph.com", "parameters": map[string]any{"pool": "p", "resourceGroup": "customer-rg"}})
	if cdi {
		c.Define("cdi.kubevirt.io", "v1beta1", "datavolumes", "DataVolume", true)
		c.Define("cdi.kubevirt.io", "v1beta1", "datasources", "DataSource", true)
		c.Define("cdi.kubevirt.io", "v1beta1", "dataimportcrons", "DataImportCron", true)
		c.Define("cdi.kubevirt.io", "v1beta1", "storageprofiles", "StorageProfile", false)
		c.Add("datavolumes", "a", "dv", map[string]any{"spec": map[string]any{"source": map[string]any{"http": map[string]any{"url": "https://files.corp.example/x", "secretRef": "s"}}}})
		c.Add("storageprofiles", "", "ceph", map[string]any{"status": map[string]any{"cloneStrategy": "csi-clone"}})
	}
	return c
}

func TestAFullReadUserReadsTheStorageKindsAndEachIsReducedToWhatTheTablesRead(t *testing.T) {
	c := storageCluster(t, true)
	snap, err := collector.New(collector.Options{}).Collect(context.Background(), cfgFor(t, c, "tok-admin"), true)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(names(snap.Of("persistentvolumeclaims")), ","); got != "a/claim-a,b/claim-b,c/claim-c" {
		t.Fatalf("claims %s", got)
	}
	an := snap.Of("persistentvolumeclaims")[0].Map("metadata", "annotations")
	if _, kept := an["free-text"]; kept || an["cdi.kubevirt.io/storage.contentType"] != "kubevirt" {
		t.Errorf("claim annotations %v: only the keys the tables read are kept", an)
	}
	if pv := snap.Of("persistentvolumes")[0]; pv.Has("spec", "csi", "volumeHandle") || pv.Str("spec", "csi", "driver") != "rbd.csi.ceph.com" {
		t.Errorf("a volume handle was stored: %v", pv)
	}
	if p := snap.Of("storageclasses.storage.k8s.io")[0].Map("parameters"); p["pool"] != "p" || p["resourceGroup"] != nil {
		t.Errorf("class parameters %v", p)
	}
	if dv := snap.Of("datavolumes.cdi.kubevirt.io")[0]; dv.Has("spec", "source", "http", "url") || !dv.Has("spec", "source", "http") {
		t.Errorf("data volume %v", dv)
	}
}

func TestAClusterWithoutCDIOrMTVRecordsThoseKindsAsMissingAndStillReads(t *testing.T) {
	c := storageCluster(t, false)
	snap, err := collector.New(collector.Options{}).Collect(context.Background(), cfgFor(t, c, "tok-admin"), true)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"datavolumes.cdi.kubevirt.io", "datasources.cdi.kubevirt.io", "dataimportcrons.cdi.kubevirt.io", "storageprofiles.cdi.kubevirt.io", "plans.forklift.konveyor.io", "migrations.forklift.konveyor.io"} {
		if !slices.Contains(snap.Missing, id) || !snap.IsMissing(id) {
			t.Errorf("%s is not recorded as missing: %v", id, snap.Missing)
		}
	}
	if len(snap.Of("persistentvolumeclaims")) != 3 {
		t.Error("the storage that is served was not read")
	}
}

func TestALimitedUserReadsClaimsInTheirNamespacesAndIsRefusedTheClusterScopedStorageKinds(t *testing.T) {
	c := storageCluster(t, true)
	snap, err := collector.New(collector.Options{}).Collect(context.Background(), cfgFor(t, c, "tok-alice"), false)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(names(snap.Of("persistentvolumeclaims")), ","); got != "a/claim-a,b/claim-b" {
		t.Fatalf("claims %s: alice may read a and b only", got)
	}
	for _, id := range []string{"storageclasses.storage.k8s.io", "persistentvolumes"} {
		if !snap.Refused(id) {
			t.Errorf("%s: a cluster-scoped read the user may not do must be a refusal, not an empty list", id)
		}
	}
	var role string
	for _, r := range snap.Scope.Refusals {
		if r.Resource == "storageclasses.storage.k8s.io" {
			role = r.Role
		}
	}
	if !strings.Contains(role, "list storageclasses.storage.k8s.io") {
		t.Errorf("the refusal does not name the one permission: %q", role)
	}
}
