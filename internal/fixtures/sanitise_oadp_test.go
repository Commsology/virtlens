package fixtures_test

import (
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// The lab bundle kept the name of its DataProtectionApplication, and the names of three repository
// maintenance pods that OADP's Velero made from it (<volume namespace>-<storage location>-kopia-...,
// where the storage location is <DPA>-1). The cluster's name was the first word of the DPA's name.
// Every name in a group OADP or Velero owns is the customer's unless the platform sets it.
func oadpBundle() *fixtures.Bundle {
	const dpa, bsl = "zorblat-dpa", "zorblat-dpa-1"
	pod := func(name string, owner bool, labels map[string]any) snapshot.Object {
		meta := map[string]any{"name": name, "namespace": "openshift-adp", "labels": labels}
		if owner {
			job, _, _ := strings.Cut(name, "-maintain-job-")
			meta["ownerReferences"] = []any{map[string]any{"kind": "Job", "name": job + "-maintain-job-1794198323406", "uid": "0a1b2c3d-1111-2222-3333-444455556666"}}
		}
		return snapshot.Object{"apiVersion": "v1", "kind": "Pod", "metadata": meta, "spec": map[string]any{"nodeName": "ibm-worker-001"}}
	}
	return &fixtures.Bundle{
		Meta: fixtures.Meta{BundleVersion: fixtures.BundleVersion, ClusterName: "zorblat-prod-eude", CapturedAt: time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC), FullRead: true},
		Lists: []fixtures.List{
			{Group: "oadp.openshift.io", Version: "v1alpha1", Resource: "dataprotectionapplications", Items: []snapshot.Object{{
				"apiVersion": "oadp.openshift.io/v1alpha1", "kind": "DataProtectionApplication",
				"metadata": map[string]any{"name": dpa, "namespace": "openshift-adp"},
				"spec": map[string]any{"backupLocations": []any{map[string]any{"name": "zorblat-bsl-eu", "velero": map[string]any{
					"provider": "aws", "default": true,
					"credential":    map[string]any{"name": "zorblat-cloud-credentials", "key": "cloud"},
					"config":        map[string]any{"region": "eu-de", "s3Url": "https://s3.zorblat-store.example.com"},
					"objectStorage": map[string]any{"bucket": "zorblat-backups-bucket", "prefix": "zorblat-prefix"},
				}}}},
				"status": map[string]any{"conditions": []any{map[string]any{"type": "Reconciled", "status": "False", "reason": "Error", "message": "cannot reach s3.zorblat-store.example.com"}}},
			}}},
			{Group: "velero.io", Version: "v1", Resource: "backupstoragelocations", Items: []snapshot.Object{
				{"apiVersion": "velero.io/v1", "kind": "BackupStorageLocation",
					"metadata": map[string]any{"name": bsl, "namespace": "openshift-adp", "labels": map[string]any{"app.kubernetes.io/instance": dpa, "openshift.io/oadp": "True"}},
					"spec":     map[string]any{"provider": "aws", "objectStorage": map[string]any{"bucket": "zorblat-backups-bucket", "prefix": "zorblat-prefix"}}},
				{"apiVersion": "velero.io/v1", "kind": "BackupStorageLocation", "metadata": map[string]any{"name": "default", "namespace": "openshift-adp"}},
			}},
			{Group: "velero.io", Version: "v1", Resource: "backuprepositories", Items: []snapshot.Object{{
				"apiVersion": "velero.io/v1", "kind": "BackupRepository",
				"metadata": map[string]any{"name": "legacyshop-" + bsl + "-kopia-ab12c", "namespace": "openshift-adp"},
				"spec":     map[string]any{"volumeNamespace": "legacyshop", "backupStorageLocation": bsl, "repositoryType": "kopia"},
			}}},
			{Group: "velero.io", Version: "v1", Resource: "podvolumebackups", Items: []snapshot.Object{{
				"apiVersion": "velero.io/v1", "kind": "PodVolumeBackup",
				"metadata": map[string]any{"name": "zorblat-nightly-xk2p9", "namespace": "openshift-adp", "labels": map[string]any{"velero.io/backup-name": "zorblat-nightly", "velero.io/pvc-name": "zorblat-data"}},
			}}},
			{Group: "", Version: "v1", Resource: "pods", Items: []snapshot.Object{
				pod("legacyshop-"+bsl+"-kopia-maintain-job-1794198323406-gn7vv", true, map[string]any{}),
				pod("legacyshop-"+bsl+"-kopia-maintain-job-1794202223414-lx8ns", false, map[string]any{}),
				pod("velero-5f7d9c8b6-abcde", false, map[string]any{"velero.io/storage-location": bsl, "velero.io/backup-name": "zorblat-nightly", "velero.io/exclude-from-backup": "true"}),
			}},
		},
	}
}

func TestNoNameFromAnOADPOrVeleroObjectOrAPodMadeFromThemSurvives(t *testing.T) {
	b := oadpBundle()
	out, err := fixtures.Sanitise(b, fixtures.Identity{ClusterName: "zorblat-prod-eude"})
	if err != nil {
		t.Fatal(err)
	}
	names, content := written(t, out)
	all := strings.ToLower(names + content)
	for _, s := range []string{"zorblat", "legacyshop", "backups-bucket", "store.example.com"} {
		if strings.Contains(all, s) {
			i := strings.Index(all, s)
			t.Errorf("%q survived: ...%s...", s, all[max(0, i-60):min(len(all), i+80)])
		}
	}
}

func TestOADPAndVeleroPlatformNamesAreKept(t *testing.T) {
	out, err := fixtures.Sanitise(oadpBundle(), fixtures.Identity{ClusterName: "zorblat-prod-eude"})
	if err != nil {
		t.Fatal(err)
	}
	_, content := written(t, out)
	for _, s := range []string{`"name": "default"`, `"velero.io/exclude-from-backup": "true"`, `"name": "velero-5f7d9c8b6-abcde"`, `"repositoryType": "kopia"`, `"provider": "aws"`, `"region": "eu-de"`} {
		if !strings.Contains(content, s) {
			t.Errorf("%s was changed", s)
		}
	}
}

// A reference must still match: a real name is one fake wherever it is used. The DPA's name is
// the same in its own name and in the label of the storage location OADP made from it; the
// storage location's name is the same in the repository that names it and in the pod named after it.
func TestADataProtectionApplicationNameIsTheSameFakeWhereverItIsUsed(t *testing.T) {
	out, err := fixtures.Sanitise(oadpBundle(), fixtures.Identity{ClusterName: "zorblat-prod-eude"})
	if err != nil {
		t.Fatal(err)
	}
	var dpa, instance, ownerJob, podA, podB, location, repoBSL string
	for _, l := range out.Lists {
		for _, o := range l.Items {
			name := o.Str("metadata", "name")
			switch l.Resource {
			case "dataprotectionapplications":
				dpa = name
			case "backupstoragelocations":
				if name != "default" {
					location = name
					instance, _ = o.Map("metadata", "labels")["app.kubernetes.io/instance"].(string)
				}
			case "backuprepositories":
				repoBSL = o.Str("spec", "backupStorageLocation")
			case "pods":
				switch {
				case strings.HasPrefix(name, "ns-") && strings.HasSuffix(name, "-gn7vv"):
					podA = name
					refs, _ := o.Map("metadata")["ownerReferences"].([]any)
					ownerJob, _ = refs[0].(map[string]any)["name"].(string)
				case strings.HasSuffix(name, "-lx8ns"):
					podB = name
				}
			}
		}
	}
	if dpa == "" || !strings.HasPrefix(dpa, "obj-") {
		t.Fatalf("the DPA is named %q", dpa)
	}
	if instance != dpa {
		t.Errorf("the storage location's instance label is %q, the DPA is %q", instance, dpa)
	}
	if location == dpa || repoBSL != location {
		t.Errorf("the storage location is %q (DPA %q) and the repository names %q", location, dpa, repoBSL)
	}
	if !strings.HasPrefix(podB, "ns-") || !strings.Contains(podB, "-"+location+"-kopia-maintain-job-") {
		t.Errorf("the pod without an owner is %q, which should carry the storage location %q", podB, location)
	}
	if podA == "" || !strings.HasPrefix(podA, ownerJob) {
		t.Errorf("the pod %q does not start with its owner %q", podA, ownerJob)
	}
}
