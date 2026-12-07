package fixtures_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// Real-looking values a customer's storage objects carry. Each string in
// realStorageStrings must be gone from the sanitised bundle.
const (
	stNS         = "acme-payroll"
	stVM         = "payroll-db-01"
	stPVC        = "payroll-db-data"
	stSecret     = "vcenter-creds-acme"
	stCM         = "acme-ca-bundle"
	stCephHandle = "0001-0011-openshift-storage-0000000000000001-4e1a5b6c-1111-4222-8333-444455556666"
	stVPCVolume  = "r010-3f2a1b0c-9999-4888-8777-666655554444"
	stAccount    = "0123456789abcdef0123456789abcdef"
	stRG         = "fedcba9876543210fedcba9876543210"
	stClusterID  = "d4c9v2jw0e5q8h1k3a6g"
	stPlan       = "acme-vcenter-to-cnv"
	stThumb      = "AA:BB:CC:DD:EE:FF:00:11:22:33:44:55:66:77:88:99:AA:BB:CC:DD"
)

var realStorageStrings = []string{
	stNS, stVM, stPVC, stSecret, stCM, "4e1a5b6c", stVPCVolume, "r010-3f2a1b0c", stAccount, stRG, stClusterID, stPlan, stThumb,
	"10.243.64.5", "acme-prod-rg", "payroll-finance", "vcenter01.acme.local", "acme-ds01", "files.acme-internal.example", "images.acme-internal.corp",
	"registry.acme-payroll.example", "jsmith", "acme-vcenter", "7b2e1d3f-aaaa-4bbb-8ccc-0b0b0b0b0b0b", "6a1f0c2e-aaaa-4bbb-8ccc-0a0a0a0a0a0a", "acmepayroll", "acme-csi-secret",
}

func raw(s string) snapshot.Object {
	var o snapshot.Object
	if err := json.Unmarshal([]byte(s), &o); err != nil {
		panic(err)
	}
	return o
}

func storageKindsBundle() *fixtures.Bundle {
	pvc := raw(`{"apiVersion":"v1","kind":"PersistentVolumeClaim","metadata":{"name":"` + stPVC + `","namespace":"` + stNS + `","uid":"11111111-aaaa-4bbb-8ccc-222222222222","creationTimestamp":"2026-10-01T10:00:00Z",
	  "labels":{"app":"` + stVM + `","plan":"6a1f0c2e-aaaa-4bbb-8ccc-0a0a0a0a0a0a","migration":"7b2e1d3f-aaaa-4bbb-8ccc-0b0b0b0b0b0b","vmID":"vm-4242","plan-name":"` + stPlan + `","plan-namespace":"openshift-mtv","forklift.app":"populator"},
	  "annotations":{"volume.kubernetes.io/selected-node":"10.243.64.5","volume.kubernetes.io/storage-provisioner":"openshift-storage.rbd.csi.ceph.com",
	    "cdi.kubevirt.io/storage.contentType":"kubevirt","cdi.kubevirt.io/storage.import.endpoint":"https://images.acme-internal.corp/win2022.qcow2",
	    "cdi.kubevirt.io/storage.import.importPodName":"importer-` + stPVC + `","cdi.kubevirt.io/storage.condition.running.message":"importing from files.acme-internal.example"},
	  "ownerReferences":[{"apiVersion":"cdi.kubevirt.io/v1beta1","kind":"DataVolume","name":"` + stPVC + `","uid":"33333333-aaaa-4bbb-8ccc-444444444444","controller":true}]},
	  "spec":{"accessModes":["ReadWriteMany"],"storageClassName":"ocs-storagecluster-ceph-rbd-virtualization","volumeMode":"Block","volumeName":"pvc-11111111-aaaa-4bbb-8ccc-222222222222",
	    "resources":{"requests":{"storage":"100Gi"}}},"status":{"phase":"Bound","capacity":{"storage":"100Gi"}}}`)
	inflight := raw(`{"metadata":{"name":"` + stPVC + `-disk-1","namespace":"` + stNS + `","labels":{"plan":"6a1f0c2e-aaaa-4bbb-8ccc-0a0a0a0a0a0a","migration":"7b2e1d3f-aaaa-4bbb-8ccc-0b0b0b0b0b0b","vmID":"vm-4243","plan-name":"` + stPlan + `"},
	  "annotations":{"cdi.kubevirt.io/storage.contentType":"kubevirt"}},"spec":{"storageClassName":"ocs-storagecluster-ceph-rbd-virtualization","resources":{"requests":{"storage":"20Gi"}}},"status":{"phase":"Pending"}}`)
	vpcPVC := raw(`{"metadata":{"name":"` + stPVC + `-block","namespace":"` + stNS + `"},"spec":{"storageClassName":"ibmc-vpc-block-10iops-tier","volumeName":"pvc-55555555-aaaa-4bbb-8ccc-666666666666","resources":{"requests":{"storage":"50Gi"}}},"status":{"phase":"Bound","capacity":{"storage":"50Gi"}}}`)
	pvCeph := raw(`{"apiVersion":"v1","kind":"PersistentVolume","metadata":{"name":"pvc-11111111-aaaa-4bbb-8ccc-222222222222","uid":"77777777-aaaa-4bbb-8ccc-888888888888"},
	  "spec":{"capacity":{"storage":"100Gi"},"accessModes":["ReadWriteMany"],"volumeMode":"Block","persistentVolumeReclaimPolicy":"Delete","storageClassName":"ocs-storagecluster-ceph-rbd-virtualization",
	    "claimRef":{"kind":"PersistentVolumeClaim","namespace":"` + stNS + `","name":"` + stPVC + `","uid":"11111111-aaaa-4bbb-8ccc-222222222222"},
	    "csi":{"driver":"openshift-storage.rbd.csi.ceph.com","volumeHandle":"` + stCephHandle + `","volumeAttributes":{"clusterID":"openshift-storage","imageName":"csi-vol-4e1a5b6c-1111-4222-8333-444455556666",
	      "journalPool":"ocs-storagecluster-cephblockpool","pool":"ocs-storagecluster-cephblockpool","storage.kubernetes.io/csiProvisionerIdentity":"1763500000000-8081-openshift-storage.rbd.csi.ceph.com"}},
	    "nodeAffinity":{"required":{"nodeSelectorTerms":[{"matchExpressions":[{"key":"topology.kubernetes.io/zone","operator":"In","values":["eu-de-2"]}]}]}}},"status":{"phase":"Bound"}}`)
	pvVPC := raw(`{"metadata":{"name":"pvc-55555555-aaaa-4bbb-8ccc-666666666666"},
	  "spec":{"capacity":{"storage":"50Gi"},"persistentVolumeReclaimPolicy":"Retain","storageClassName":"ibmc-vpc-block-10iops-tier","claimRef":{"namespace":"` + stNS + `","name":"` + stPVC + `-block"},
	    "csi":{"driver":"vpc.block.csi.ibm.io","volumeHandle":"` + stVPCVolume + `:0757-aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee","volumeAttributes":{"volumeId":"` + stVPCVolume + `",
	      "volumeCRN":"crn:v1:bluemix:public:is:eu-de-2:a/` + stAccount + `::volume:` + stVPCVolume + `","iops":"3000","zone":"eu-de-2","region":"eu-de","resourceGroupID":"` + stRG + `","clusterID":"` + stClusterID + `",
	      "tags":"clusterid:` + stClusterID + `,owner:jsmith"}}},"status":{"phase":"Bound"}}`)
	scCeph := raw(`{"metadata":{"name":"ocs-storagecluster-ceph-rbd-virtualization","uid":"99999999-aaaa-4bbb-8ccc-000000000000","annotations":{"storageclass.kubevirt.io/is-default-virt-class":"true"}},
	  "provisioner":"openshift-storage.rbd.csi.ceph.com","reclaimPolicy":"Delete","volumeBindingMode":"Immediate","allowVolumeExpansion":true,
	  "parameters":{"clusterID":"openshift-storage","pool":"ocs-storagecluster-cephblockpool","imageFeatures":"layering,deep-flatten","csi.storage.k8s.io/fstype":"ext4",
	    "csi.storage.k8s.io/provisioner-secret-name":"rook-csi-rbd-provisioner","csi.storage.k8s.io/provisioner-secret-namespace":"openshift-storage"}}`)
	scVPC := raw(`{"metadata":{"name":"ibmc-vpc-block-10iops-tier"},"provisioner":"vpc.block.csi.ibm.io","reclaimPolicy":"Delete","volumeBindingMode":"WaitForFirstConsumer",
	  "parameters":{"profile":"10iops-tier","region":"eu-de","zone":"eu-de-2","resourceGroup":"acme-prod-rg","tags":"env:prod,team:payroll-finance","billingType":"hourly",
	    "encryptionKey":"crn:v1:bluemix:public:kms:eu-de:a/` + stAccount + `:aaaaaaaa-1111-4222-8333-bbbbbbbbbbbb:key:cccccccc-1111-4222-8333-dddddddddddd",
	    "csi.storage.k8s.io/provisioner-secret-name":"acme-csi-secret","csi.storage.k8s.io/provisioner-secret-namespace":"` + stNS + `"}}`)
	profile := raw(`{"metadata":{"name":"ocs-storagecluster-ceph-rbd-virtualization"},"status":{"provisioner":"openshift-storage.rbd.csi.ceph.com","storageClass":"ocs-storagecluster-ceph-rbd-virtualization","cloneStrategy":"csi-clone","claimPropertySets":[{"accessModes":["ReadWriteMany"],"volumeMode":"Block"}]}}`)
	dvs := []snapshot.Object{
		raw(`{"metadata":{"name":"` + stPVC + `","namespace":"` + stNS + `","uid":"33333333-aaaa-4bbb-8ccc-444444444444","ownerReferences":[{"kind":"VirtualMachine","name":"` + stVM + `","uid":"44444444-aaaa-4bbb-8ccc-555555555555"}]},
		  "spec":{"source":{"http":{"url":"https://images.acme-internal.corp/win2022.qcow2","secretRef":"` + stSecret + `","certConfigMap":"` + stCM + `"}},"storage":{"storageClassName":"ocs-storagecluster-ceph-rbd-virtualization","resources":{"requests":{"storage":"100Gi"}}}},
		  "status":{"phase":"Succeeded","progress":"100.0%","claimName":"` + stPVC + `"}}`),
		raw(`{"metadata":{"name":"registry-import","namespace":"` + stNS + `"},"spec":{"source":{"registry":{"url":"docker://registry.acme-payroll.example/platform/golden/rhel9:1.4","secretRef":"` + stSecret + `","certConfigMap":"` + stCM + `"}}}}`),
		raw(`{"metadata":{"name":"vddk-import","namespace":"` + stNS + `"},"spec":{"source":{"vddk":{"url":"https://vcenter01.acme.local/sdk","uuid":"5232a8b1-aaaa-4bbb-8ccc-0123456789ab","backingFile":"[acme-ds01] payroll-db-01/payroll-db-01.vmdk","thumbprint":"` + stThumb + `","secretRef":"` + stSecret + `","initImageURL":"registry.acme-payroll.example/platform/vddk:9"}}}}`),
		raw(`{"metadata":{"name":"imageio-import","namespace":"` + stNS + `"},"spec":{"source":{"imageio":{"url":"https://ovirt01.acme.local/ovirt-engine/api","diskId":"6f7e1d2c-aaaa-4bbb-8ccc-0123456789ab","secretRef":"` + stSecret + `","certConfigMap":"` + stCM + `"}}}}`),
		raw(`{"metadata":{"name":"payroll-clone","namespace":"` + stNS + `"},"spec":{"source":{"pvc":{"namespace":"` + stNS + `","name":"` + stPVC + `"}}}}`),
		raw(`{"metadata":{"name":"payroll-restore","namespace":"` + stNS + `"},"spec":{"source":{"snapshot":{"namespace":"` + stNS + `","name":"payroll-snap-2026"}}}}`),
	}
	ds := raw(`{"metadata":{"name":"acme-golden","namespace":"` + stNS + `"},"spec":{"source":{"pvc":{"name":"acme-golden-aaa","namespace":"` + stNS + `"}}},"status":{"conditions":[{"type":"Ready","status":"True"}]}}`)
	dic := raw(`{"metadata":{"name":"acme-golden-cron","namespace":"` + stNS + `"},"spec":{"schedule":"0 */12 * * *","importsToKeep":3,"managedDataSource":"acme-golden",
	  "template":{"spec":{"source":{"registry":{"url":"docker://registry.acme-payroll.example/platform/golden/rhel9:latest","pullMethod":"node","secretRef":"` + stSecret + `","certConfigMap":"` + stCM + `"}}}}},
	  "status":{"lastImportedPVC":{"name":"acme-golden-aaa","namespace":"` + stNS + `"},"currentImports":[{"DataVolumeName":"acme-golden-aaa","Digest":"sha256:b94d27b9934d3e08a52e52d7da7dabfac484efe37a5380ee9088f7ace2efcde9"}],"lastImportTimestamp":"2026-11-18T12:00:00Z"}}`)
	goldPVC := raw(`{"metadata":{"name":"acme-golden-aaa","namespace":"` + stNS + `","labels":{"cdi.kubevirt.io/dataImportCron":"acme-golden-cron"}},"spec":{"resources":{"requests":{"storage":"30Gi"}}},"status":{"phase":"Bound","capacity":{"storage":"30Gi"}}}`)
	plan := raw(`{"metadata":{"name":"` + stPlan + `","namespace":"openshift-mtv","uid":"6a1f0c2e-aaaa-4bbb-8ccc-0a0a0a0a0a0a"},"spec":{"archived":false,"provider":{"source":{"name":"vcenter-acme"}},"vms":[{"name":"` + stVM + `","id":"vm-4242"}]},"status":{"conditions":[{"type":"Executing","status":"True"}]}}`)
	mig := raw(`{"metadata":{"name":"` + stPlan + `-xyz","namespace":"openshift-mtv","uid":"7b2e1d3f-aaaa-4bbb-8ccc-0b0b0b0b0b0b"},"spec":{"plan":{"name":"` + stPlan + `","namespace":"openshift-mtv","uid":"6a1f0c2e-aaaa-4bbb-8ccc-0a0a0a0a0a0a"}},"status":{"conditions":[{"type":"Running","status":"True"}]}}`)
	vm := raw(`{"metadata":{"name":"` + stVM + `","namespace":"` + stNS + `"},"spec":{"template":{"spec":{"volumes":[{"name":"d","persistentVolumeClaim":{"claimName":"` + stPVC + `-block"}}]}}}}`)
	return &fixtures.Bundle{
		Meta: fixtures.Meta{BundleVersion: fixtures.BundleVersion, ClusterName: "acme-prod-cluster", CapturedAt: time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC), FullRead: true},
		Lists: []fixtures.List{
			{Version: "v1", Resource: "persistentvolumeclaims", Items: []snapshot.Object{pvc, inflight, vpcPVC, goldPVC}},
			{Version: "v1", Resource: "persistentvolumes", Items: []snapshot.Object{pvCeph, pvVPC}},
			{Group: "storage.k8s.io", Version: "v1", Resource: "storageclasses", Items: []snapshot.Object{scCeph, scVPC}},
			{Group: "cdi.kubevirt.io", Version: "v1beta1", Resource: "storageprofiles", Items: []snapshot.Object{profile}},
			{Group: "cdi.kubevirt.io", Version: "v1beta1", Resource: "datavolumes", Items: dvs},
			{Group: "cdi.kubevirt.io", Version: "v1beta1", Resource: "datasources", Items: []snapshot.Object{ds}},
			{Group: "cdi.kubevirt.io", Version: "v1beta1", Resource: "dataimportcrons", Items: []snapshot.Object{dic}},
			{Group: "forklift.konveyor.io", Version: "v1beta1", Resource: "plans", Items: []snapshot.Object{plan}},
			{Group: "forklift.konveyor.io", Version: "v1beta1", Resource: "migrations", Items: []snapshot.Object{mig}},
			{Group: "kubevirt.io", Version: "v1", Resource: "virtualmachines", Items: []snapshot.Object{vm}},
		},
	}
}

func sanitisedStorage(t *testing.T) (*fixtures.Bundle, string) {
	t.Helper()
	out, err := fixtures.Sanitise(storageKindsBundle(), fixtures.Identity{ClusterName: "acme-prod-cluster", APIHost: "api.acme-prod-cluster.example.com:6443", Users: []string{"jsmith"}})
	if err != nil {
		t.Fatal(err)
	}
	names, content := written(t, out)
	return out, strings.ToLower(names + content)
}

func TestNoRealStringOfTheStorageObjectsSurvives(t *testing.T) {
	_, all := sanitisedStorage(t)
	for _, s := range realStorageStrings {
		if i := strings.Index(all, strings.ToLower(s)); i >= 0 {
			t.Errorf("%q survived: ...%s...", s, all[max(0, i-60):min(len(all), i+80)])
		}
	}
}

func TestStorageFactsThatAreNotIdentifyingAreKept(t *testing.T) {
	out, all := sanitisedStorage(t)
	for _, s := range []string{
		"openshift-storage", "ocs-storagecluster-cephblockpool", "ocs-storagecluster-ceph-rbd-virtualization", "ibmc-vpc-block-10iops-tier",
		"openshift-storage.rbd.csi.ceph.com", "vpc.block.csi.ibm.io", "persistentvolumereclaimpolicy", "0 */12 * * *",
		"sha256:b94d27b9934d3e08", "openshift-mtv", "rook-csi-rbd-provisioner", "cloneStrategy", "csi-clone",
	} {
		if !strings.Contains(all, strings.ToLower(s)) {
			t.Errorf("%q was removed; it names no one, and a table reads it", s)
		}
	}
	// A registry path keeps its tag and its shape.
	for _, l := range out.Lists {
		if l.Resource != "dataimportcrons" {
			continue
		}
		u := l.Items[0].Str("spec", "template", "spec", "source", "registry", "url")
		if !strings.HasPrefix(u, "docker://") || !strings.HasSuffix(u, ":latest") || strings.Count(u, "/") < 3 {
			t.Errorf("registry URL %q lost its scheme, path shape or tag", u)
		}
	}
}

func TestAClaimsVolumeAndSourceReferencesStillResolveAfterSanitising(t *testing.T) {
	out, _ := sanitisedStorage(t)
	s := out.Snapshot()
	pvcs := map[string]bool{}
	for _, p := range s.Of("persistentvolumeclaims") {
		pvcs[p.Str("metadata", "namespace")+"/"+p.Str("metadata", "name")] = true
	}
	for _, pv := range s.Of("persistentvolumes") {
		c := pv.Str("spec", "claimRef", "namespace") + "/" + pv.Str("spec", "claimRef", "name")
		if !pvcs[c] {
			t.Errorf("volume %s names claim %s, which is not in the bundle", pv.Str("metadata", "name"), c)
		}
	}
	for _, p := range s.Of("persistentvolumeclaims") {
		var found bool
		for _, pv := range s.Of("persistentvolumes") {
			found = found || pv.Str("metadata", "name") == p.Str("spec", "volumeName")
		}
		if p.Str("spec", "volumeName") != "" && !found {
			t.Errorf("claim %s names volume %s, which is not in the bundle", p.Str("metadata", "name"), p.Str("spec", "volumeName"))
		}
	}
	for _, d := range s.Of("datavolumes.cdi.kubevirt.io") {
		if src := d.Str("spec", "source", "pvc", "name"); src != "" && !pvcs[d.Str("spec", "source", "pvc", "namespace")+"/"+src] {
			t.Errorf("clone source %s is not a claim", src)
		}
	}
	for _, c := range s.Of("dataimportcrons.cdi.kubevirt.io") {
		if !pvcs[c.Str("status", "lastImportedPVC", "namespace")+"/"+c.Str("status", "lastImportedPVC", "name")] {
			t.Error("the cron's last imported claim is not in the bundle")
		}
	}
}

func TestTheStorageTablesReadTheSameFactsFromASanitisedBundle(t *testing.T) {
	out, _ := sanitisedStorage(t)
	before, after := storageKindsBundle().Snapshot(), out.Snapshot()
	for _, id := range []string{"storageClasses", "pvcs", "dataVolumes", "images"} {
		tbl, _ := tables.Get(id)
		a, b := tbl.Rows(before), tbl.Rows(after)
		if len(a) != len(b) {
			t.Fatalf("%s: %d rows before, %d after", id, len(a), len(b))
		}
		for _, col := range []string{"category", "orphan", "capacity", "requested", "status", "phase", "sourceKind", "size", "schedule", "usedBy", "sharedPoolWith", "reclaimPolicy", "freesSpaceOnDelete", "cloneStrategy", "restarts", "ready"} {
			for i := range a {
				if a[i].Cells[col] != b[i].Cells[col] {
					t.Errorf("%s row %d %s: %v before, %v after sanitising", id, i, col, a[i].Cells[col], b[i].Cells[col])
				}
			}
		}
	}
}

// The orphan rule matches a claim's plan label to a plan's UID, so a sanitised
// bundle must keep the two equal or every migration disk would read as an orphan.
func TestAClaimsPlanLabelStillEqualsItsPlansUIDAndTheClaimStaysForReview(t *testing.T) {
	out, _ := sanitisedStorage(t)
	s := out.Snapshot()
	var planUID string
	for _, p := range s.Of("plans.forklift.konveyor.io") {
		planUID = p.Str("metadata", "uid")
	}
	if planUID == "" || planUID == "6a1f0c2e-aaaa-4bbb-8ccc-0a0a0a0a0a0a" {
		t.Fatalf("plan uid %q", planUID)
	}
	for _, p := range s.Of("persistentvolumeclaims") {
		if l := p.Str("metadata", "labels", "plan"); l != "" && l != planUID {
			t.Errorf("%s: plan label %q, plan uid %q", p.Str("metadata", "name"), l, planUID)
		}
	}
	tbl, _ := tables.Get("pvcs")
	reviewed := 0
	for _, r := range tbl.Rows(s) {
		if r.Cells["orphan"] == "Review" {
			reviewed++
		}
	}
	if reviewed != 1 {
		t.Errorf("%d claims for review after sanitising, want the one in flight", reviewed)
	}
}

func TestAClaimsPlanAndNodeLabelsAreRenamedTheSameWayEverywhere(t *testing.T) {
	out, _ := sanitisedStorage(t)
	plan := ""
	for _, l := range out.Lists {
		for _, c := range l.Items {
			if l.Resource == "persistentvolumeclaims" && c.Str("metadata", "labels", "plan-name") != "" {
				plan = c.Str("metadata", "labels", "plan-name")
			}
		}
	}
	if plan == "" || plan == stPlan {
		t.Fatalf("plan-name %q", plan)
	}
	for _, l := range out.Lists {
		if l.Resource == "plans" && l.Items[0].Str("metadata", "name") != plan {
			t.Errorf("the plan is called %q, the claim's label says %q", l.Items[0].Str("metadata", "name"), plan)
		}
	}
}

func TestARegistryPathKeepsPublicRegistriesAndTagsAndHidesAnyOtherHostAndRepository(t *testing.T) {
	cron := func(url string) snapshot.Object {
		return raw(`{"metadata":{"name":"c","namespace":"acme-payroll"},"spec":{"template":{"spec":{"source":{"registry":{"url":"` + url + `"}}}}}}`)
	}
	b := &fixtures.Bundle{Meta: fixtures.Meta{BundleVersion: fixtures.BundleVersion, ClusterName: "x", FullRead: true}, Lists: []fixtures.List{{Group: "cdi.kubevirt.io", Version: "v1beta1", Resource: "dataimportcrons", Items: []snapshot.Object{
		cron("docker://quay.io/containerdisks/centos-stream:9"), cron("docker://registry.redhat.io/rhel9/rhel-guest-image:latest"),
		cron("docker://de.icr.io/acmepayroll/golden:7"), cron("docker://registry.corp-internal.invalid:5000/team-finance/app/base:2.0"),
		cron("docker://registry.corp-internal.invalid/team-finance/app/base@sha256:b94d27b9934d3e08a52e52d7da7dabfac484efe37a5380ee9088f7ace2efcde9"),
	}}}}
	// Each cron needs its own name; the sanitiser renames them in name order, so they are read back by position.
	for i, o := range b.Lists[0].Items {
		o["metadata"].(map[string]any)["name"] = "c" + string(rune('a'+i))
	}
	out, err := fixtures.Sanitise(b, fixtures.Identity{ClusterName: "x"})
	if err != nil {
		t.Fatal(err)
	}
	urls := map[string]string{}
	for i, o := range out.Lists[0].Items {
		urls["c"+string(rune('a'+i))] = o.Str("spec", "template", "spec", "source", "registry", "url")
	}
	if urls["ca"] != "docker://quay.io/containerdisks/centos-stream:9" || urls["cb"] != "docker://registry.redhat.io/rhel9/rhel-guest-image:latest" {
		t.Errorf("a public registry's path changed: %v", urls)
	}
	for _, name := range []string{"cc", "cd", "ce"} {
		for _, leak := range []string{"acmepayroll", "corp-internal", "team-finance", "golden", "app/base"} {
			if strings.Contains(urls[name], leak) {
				t.Errorf("%s: %q survived in %s", name, leak, urls[name])
			}
		}
	}
	if !strings.HasPrefix(urls["cc"], "docker://de.icr.io/") || !strings.HasSuffix(urls["cc"], ":7") {
		t.Errorf("a shared registry's host and tag are kept: %s", urls["cc"])
	}
	if !strings.HasSuffix(urls["cd"], ":2.0") || !strings.HasSuffix(urls["ce"], "@sha256:b94d27b9934d3e08a52e52d7da7dabfac484efe37a5380ee9088f7ace2efcde9") {
		t.Errorf("tag or digest lost: %s, %s", urls["cd"], urls["ce"])
	}
	if strings.Split(urls["cd"], "/")[2] != strings.Split(urls["ce"], "/")[2] {
		t.Errorf("one registry host became two fakes: %s, %s", urls["cd"], urls["ce"])
	}
}

// A customer chooses the names of storage classes and Ceph pools; those must not
// pass through, and one pool must stay one pool so the shared-pool note still
// matches the classes that share it. ODF's own names are public and are kept.
func customStorageBundle() *fixtures.Bundle {
	sc := func(name, prov, params string) snapshot.Object {
		return raw(`{"metadata":{"name":"` + name + `"},"provisioner":"` + prov + `","parameters":{` + params + `}}`)
	}
	const rbd = "openshift-storage.rbd.csi.ceph.com"
	pool := `"clusterID":"acme-ceph-prod","pool":"acme-fast-pool","radosNamespace":"acme-tenant","journalPool":"acme-journal"`
	return &fixtures.Bundle{
		Meta: fixtures.Meta{BundleVersion: fixtures.BundleVersion, ClusterName: "acme-prod-cluster", FullRead: true},
		Lists: []fixtures.List{
			{Group: "storage.k8s.io", Version: "v1", Resource: "storageclasses", Items: []snapshot.Object{
				sc("acme-fast", rbd, pool), sc("acme-bulk", rbd, pool),
				sc("acme-files", "openshift-storage.cephfs.csi.ceph.com", `"clusterID":"acme-ceph-prod","fsName":"acme-fs","dataPool":"acme-fs-data","subvolumeGroup":"acme-svg"`),
				sc("ocs-storagecluster-ceph-rbd", rbd, `"clusterID":"openshift-storage","pool":"ocs-storagecluster-cephblockpool"`),
			}},
			{Group: "cdi.kubevirt.io", Version: "v1beta1", Resource: "storageprofiles", Items: []snapshot.Object{raw(`{"metadata":{"name":"acme-fast"},"status":{"storageClass":"acme-fast","cloneStrategy":"csi-clone"}}`)}},
			{Version: "v1", Resource: "persistentvolumeclaims", Items: []snapshot.Object{
				raw(`{"metadata":{"name":"data-1","namespace":"shop"},"spec":{"storageClassName":"acme-fast","resources":{"requests":{"storage":"1Gi"}}}}`)}},
			{Group: "cdi.kubevirt.io", Version: "v1beta1", Resource: "dataimportcrons", Items: []snapshot.Object{
				raw(`{"metadata":{"name":"c","namespace":"openshift-virtualization-os-images"},"spec":{"managedDataSource":"x","template":{"spec":{"source":{"registry":{"imageStream":"acme-images","pullMethod":"node"}}}}}}`)}},
		},
	}
}

func TestCustomerChosenStorageNamesAreReplacedAndODFsDefaultsAreKept(t *testing.T) {
	out, err := fixtures.Sanitise(customStorageBundle(), fixtures.Identity{ClusterName: "acme-prod-cluster"})
	if err != nil {
		t.Fatal(err)
	}
	names, content := written(t, out)
	all := strings.ToLower(names + content)
	for _, s := range []string{"acme-fast", "acme-bulk", "acme-files", "acme-ceph-prod", "acme-fast-pool", "acme-tenant", "acme-journal", "acme-fs", "acme-fs-data", "acme-svg", "acme-images"} {
		if strings.Contains(all, s) {
			t.Errorf("%q survived", s)
		}
	}
	for _, s := range []string{"ocs-storagecluster-ceph-rbd", "ocs-storagecluster-cephblockpool", "openshift-storage", "csi-clone"} {
		if !strings.Contains(all, s) {
			t.Errorf("%q was replaced: it is ODF's own name", s)
		}
	}
}

func TestTwoClassesOnOneCustomPoolStillNameEachOtherAfterSanitising(t *testing.T) {
	out, err := fixtures.Sanitise(customStorageBundle(), fixtures.Identity{ClusterName: "acme-prod-cluster"})
	if err != nil {
		t.Fatal(err)
	}
	before, after := map[string]map[string]any{}, map[string]map[string]any{}
	tbl, _ := tables.Get("storageClasses")
	for _, r := range tbl.Rows(customStorageBundle().Snapshot()) {
		before[r.ID] = r.Cells
	}
	for _, r := range tbl.Rows(out.Snapshot()) {
		after[r.ID] = r.Cells
	}
	if len(after) != 4 {
		t.Fatalf("%d classes", len(after))
	}
	var shared []string
	for id, c := range after {
		if v, _ := c["sharedPoolWith"].(string); v != "" && v != "none" {
			if _, ok := after[v]; !ok {
				t.Errorf("%s shares a pool with %q, which is not a class in the bundle", id, v)
			}
			shared = append(shared, id)
		}
	}
	if len(shared) != 2 || after[shared[0]]["pool"] != after[shared[1]]["pool"] || after[shared[0]]["pool"] == nil {
		t.Errorf("classes sharing a pool after sanitising %v: %v", shared, after)
	}
	if before["ocs-storagecluster-ceph-rbd"]["sharedPoolWith"] != after["ocs-storagecluster-ceph-rbd"]["sharedPoolWith"] || after["ocs-storagecluster-ceph-rbd"]["sharedPoolWith"] != "none" {
		t.Errorf("the ODF class changed: %v", after["ocs-storagecluster-ceph-rbd"])
	}
	// A claim and a profile still name the class by its new name.
	s := out.Snapshot()
	class := s.Of("persistentvolumeclaims")[0].Str("spec", "storageClassName")
	if _, ok := after[class]; !ok || s.Of("storageprofiles.cdi.kubevirt.io")[0].Str("metadata", "name") != class {
		t.Errorf("claim class %q is not a class, or the profile is named differently", class)
	}
}
