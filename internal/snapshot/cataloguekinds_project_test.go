package snapshot_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func catProject(t *testing.T, id string, in snapshot.Object) snapshot.Object {
	t.Helper()
	k, ok := find(id)
	if !ok || k.Project == nil {
		t.Fatalf("%s has no projection", id)
	}
	return k.Project(in)
}

func TestAPlanIsKeptAsItsProvidersItsVMCountItsConditionsAndEachVMsOutcome(t *testing.T) {
	out := catProject(t, "plans.forklift.konveyor.io", snapshot.Object{
		"metadata": map[string]any{"name": "acme-wave-1", "namespace": "openshift-mtv", "uid": "u", "creationTimestamp": "2026-11-01T10:00:00Z", "annotations": map[string]any{"x": "y"}},
		"spec": map[string]any{
			"warm": true, "targetNamespace": "acme-payroll", "description": "free text",
			"provider": map[string]any{"source": map[string]any{"name": "vcenter-acme", "namespace": "openshift-mtv", "uid": "p1"}, "destination": map[string]any{"name": "host", "namespace": "openshift-mtv"}},
			"map":      map[string]any{"network": map[string]any{"name": "nm"}},
			"vms":      []any{map[string]any{"id": "vm-101", "name": "acme-db-01", "hooks": []any{}}, map[string]any{"id": "vm-102", "name": "acme-db-02"}},
		},
		"status": map[string]any{
			"conditions": []any{map[string]any{"type": "Ready", "status": "True", "category": "Required", "reason": "r", "message": "The migration plan is ready.", "lastTransitionTime": "2026-11-01T10:01:00Z", "items": []any{"x"}}},
			"migration": map[string]any{
				"started": "2026-11-02T10:00:00Z", "completed": "2026-11-02T11:00:00Z", "history": []any{map[string]any{"big": "x"}},
				"vms": []any{
					map[string]any{"id": "vm-101", "name": "acme-db-01", "phase": "Completed", "started": "2026-11-02T10:00:00Z", "completed": "2026-11-02T10:50:00Z",
						"pipeline": []any{map[string]any{"name": "Initialize"}}, "conditions": []any{map[string]any{"type": "Succeeded", "status": "True", "category": "Advisory", "lastTransitionTime": "2026-11-02T10:50:00Z"}}},
					map[string]any{"id": "vm-102", "name": "acme-db-02", "phase": "Initialize", "error": map[string]any{"phase": "Initialize", "reasons": []any{"disk of vm acme-sap-prod on datastore ds-secret-01 at esx-secret-07 refused 10.1.2.3"}},
						"conditions": []any{map[string]any{"type": "Failed", "status": "True", "category": "Advisory"}}},
				},
			},
		},
	})
	if out.Str("metadata", "name") != "acme-wave-1" || out.Str("spec", "provider", "source", "name") != "vcenter-acme" || out.Str("spec", "provider", "destination", "name") != "host" {
		t.Fatalf("lost the plan or its providers: %v", out)
	}
	if w := out["spec"].(map[string]any)["warm"]; w != true {
		t.Errorf("warm: %v", out["spec"])
	}
	if vms := out.List("spec", "vms"); len(vms) != 2 || len(vms[0]) != 0 {
		t.Errorf("the VM names of the source were kept, or the count lost: %v", vms)
	}
	if c := out.List("status", "conditions"); len(c) != 1 || c[0].Str("type") != "Ready" || c[0].Str("category") != "Required" || c[0].Str("reason") != "r" || c[0].Has("message") || c[0].Has("items") {
		t.Errorf("conditions: %v", c)
	}
	vms := out.List("status", "migration", "vms")
	if len(vms) != 2 || vms[0].Str("phase") != "Completed" || vms[0].Has("name") || vms[0].Has("pipeline") || vms[0].Has("id") {
		t.Fatalf("each VM's outcome is kept, nothing that names it: %v", vms)
	}
	if len(vms[1].List("conditions")) != 1 || vms[1].Str("error", "phase") != "Initialize" || vms[1].Map("error")["reasonCount"] != 1 || vms[1].Map("error")["reasons"] != nil {
		t.Errorf("a failed VM: %v", vms[1])
	}
	if out.Str("status", "migration", "started") != "2026-11-02T10:00:00Z" || out.Str("status", "migration", "completed") != "2026-11-02T11:00:00Z" {
		t.Errorf("times: %v", out["status"])
	}
	// The uid is kept: a PVC's plan label names the plan by it (the storage tables).
	if out.Str("metadata", "uid") != "u" {
		t.Errorf("the uid was dropped: %v", out["metadata"])
	}
	// No source name, datastore, host or address a reason or message quotes is stored.
	for _, secret := range []string{"acme-sap-prod", "ds-secret-01", "esx-secret-07", "10.1.2.3", "The migration plan is ready."} {
		if strings.Contains(fmt.Sprint(out), secret) {
			t.Errorf("%q reached the stored plan: %v", secret, out)
		}
	}
	for _, gone := range [][]string{{"metadata", "annotations"}, {"spec", "description"}, {"spec", "map"}, {"spec", "targetNamespace"}, {"status", "migration", "history"}, {"spec", "provider", "source", "uid"}} {
		if out.Has(gone...) {
			t.Errorf("%v survived the projection", gone)
		}
	}
}

func TestAMigrationOfAPlanIsKeptAsItsPlanItsTimesAndEachVMsOutcome(t *testing.T) {
	out := catProject(t, "migrations.forklift.konveyor.io", snapshot.Object{
		"metadata": map[string]any{"name": "acme-wave-1-x", "namespace": "openshift-mtv", "uid": "u"},
		"spec":     map[string]any{"plan": map[string]any{"name": "acme-wave-1", "namespace": "openshift-mtv", "uid": "pu"}, "cutover": "2026-11-02T10:30:00Z"},
		"status": map[string]any{"started": "2026-11-02T10:00:00Z", "completed": "2026-11-02T11:00:00Z",
			"conditions": []any{map[string]any{"type": "Succeeded", "status": "True", "category": "Advisory"}},
			"vms":        []any{map[string]any{"id": "vm-1", "name": "acme-db-01", "phase": "Completed", "conditions": []any{map[string]any{"type": "Succeeded", "status": "True"}}}}},
	})
	if out.Str("spec", "plan", "name") != "acme-wave-1" || out.Str("spec", "plan", "uid") != "pu" || out.Str("metadata", "uid") != "u" || out.Has("spec", "cutover") {
		t.Errorf("spec: %v", out["spec"])
	}
	if vms := out.List("status", "vms"); len(vms) != 1 || vms[0].Str("phase") != "Completed" || vms[0].Has("name") {
		t.Errorf("vms: %v", vms)
	}
	if out.Str("status", "started") == "" || len(out.List("status", "conditions")) != 1 {
		t.Errorf("status: %v", out["status"])
	}
}

func TestAProviderIsKeptAsItsTypeAndPhaseNotItsAddressSecretOrSettings(t *testing.T) {
	out := catProject(t, "providers.forklift.konveyor.io", snapshot.Object{
		"metadata": map[string]any{"name": "vcenter-acme", "namespace": "openshift-mtv", "uid": "u", "creationTimestamp": "2026-10-01T10:00:00Z"},
		"spec": map[string]any{"type": "vsphere", "url": "https://vcenter.acme.corp/sdk", "secret": map[string]any{"name": "vcenter-acme-credentials", "namespace": "openshift-mtv"},
			"settings": map[string]any{"vddkInitImage": "quay.io/acme/vddk:9"}},
		"status": map[string]any{"phase": "Ready", "fingerprint": "AA:BB", "conditions": []any{map[string]any{"type": "ConnectionTestSucceeded", "status": "True", "category": "Required", "message": "Connection test to vcenter.acme.corp, succeeded."}}},
	})
	if out.Str("spec", "type") != "vsphere" || out.Str("status", "phase") != "Ready" || len(out.List("status", "conditions")) != 1 {
		t.Fatalf("lost what the table reads: %v", out)
	}
	if strings.Contains(fmt.Sprint(out), "vcenter.acme.corp") || out.List("status", "conditions")[0].Has("message") {
		t.Errorf("a condition message survived: %v", out)
	}
	for _, gone := range [][]string{{"spec", "url"}, {"spec", "secret"}, {"spec", "settings"}, {"status", "fingerprint"}, {"metadata", "uid"}} {
		if out.Has(gone...) {
			t.Errorf("%v survived the projection", gone)
		}
	}
}

func TestAMigrationOfAVMIsKeptAsItsVMItsNodesItsTimesItsPhasesAndItsFailure(t *testing.T) {
	out := catProject(t, "virtualmachineinstancemigrations.kubevirt.io", snapshot.Object{
		"metadata": map[string]any{"name": "kubevirt-evacuation-abcde", "namespace": "prod", "uid": "u", "creationTimestamp": "2026-11-19T08:00:00Z",
			"annotations": map[string]any{"kubevirt.io/evacuationMigration": "node-1", "other": "x"}, "labels": map[string]any{"a": "b"}},
		"spec": map[string]any{"vmiName": "db-01", "priority": "system-maintenance", "sendTo": map[string]any{"migrationID": "m", "connectURL": "https://10.1.1.1:9185"}},
		"status": map[string]any{"phase": "Failed",
			"phaseTransitionTimestamps": []any{map[string]any{"phase": "Pending", "phaseTransitionTimestamp": "2026-11-19T08:00:00Z"}, map[string]any{"phase": "Failed", "phaseTransitionTimestamp": "2026-11-19T08:05:00Z"}},
			"conditions":                []any{map[string]any{"type": "migrationRejectedByResourceQuota", "status": "True", "reason": "r", "message": "quota"}},
			"migrationState": map[string]any{"sourceNode": "node-1", "targetNode": "node-2", "startTimestamp": "2026-11-19T08:01:00Z", "endTimestamp": "2026-11-19T08:05:00Z", "failed": true,
				"failureReason": "timed out", "mode": "PreCopy", "migrationUid": "mu", "targetNodeAddress": "10.0.0.2:49152", "targetDirectMigrationNodePorts": map[string]any{"1": float64(2)}}},
	})
	if out.Str("spec", "vmiName") != "db-01" || out.Str("status", "phase") != "Failed" || out.Str("status", "migrationState", "failureReason") != "timed out" ||
		out.Str("status", "migrationState", "sourceNode") != "node-1" || out.Str("status", "migrationState", "targetNode") != "node-2" || out.Str("status", "migrationState", "mode") != "PreCopy" {
		t.Fatalf("lost what the table reads: %v", out)
	}
	if f := out["status"].(map[string]any)["migrationState"].(map[string]any)["failed"]; f != true {
		t.Errorf("failed flag: %v", out["status"])
	}
	if out.Str("metadata", "annotations", "kubevirt.io/evacuationMigration") == "" || out.Has("metadata", "annotations", "other") || out.Has("metadata", "labels") {
		t.Errorf("annotations: %v", out["metadata"])
	}
	if ts := out.List("status", "phaseTransitionTimestamps"); len(ts) != 2 || ts[1].Str("phase") != "Failed" {
		t.Errorf("phase times: %v", ts)
	}
	if !out.Has("spec", "sendTo") || out.Has("spec", "sendTo", "connectURL") {
		t.Errorf("cross-cluster marker must be kept without its address: %v", out["spec"])
	}
	for _, gone := range [][]string{{"metadata", "uid"}, {"status", "migrationState", "targetNodeAddress"}, {"status", "migrationState", "targetDirectMigrationNodePorts"}, {"status", "migrationState", "migrationUid"}, {"spec", "priority"}} {
		if out.Has(gone...) {
			t.Errorf("%v survived the projection", gone)
		}
	}
}

func TestAnOperatorObjectIsKeptAsItsVersionsPhaseAndConditions(t *testing.T) {
	in := snapshot.Object{
		"metadata": map[string]any{"name": "kubevirt-hyperconverged", "namespace": "openshift-cnv", "uid": "u", "creationTimestamp": "2026-09-01T10:00:00Z", "managedFields": []any{}},
		"spec":     map[string]any{"featureGates": map[string]any{"x": true}, "tlsSecurityProfile": map[string]any{"type": "Custom"}},
		"status": map[string]any{
			"phase": "Deployed", "observedVersion": "4.21.17", "observedKubeVirtVersion": "v1.7.0",
			"versions":                []any{map[string]any{"name": "operator", "version": "4.21.17"}},
			"conditions":              []any{map[string]any{"type": "Available", "status": "True", "reason": "ReconcileCompleted", "message": "Reconcile completed successfully", "lastTransitionTime": "2026-11-19T08:00:00Z", "observedGeneration": float64(3)}},
			"dataImportCronTemplates": []any{map[string]any{"big": "x"}}, "relatedObjects": []any{map[string]any{"big": "x"}},
		},
	}
	for _, id := range []string{"hyperconvergeds.hco.kubevirt.io", "kubevirts.kubevirt.io", "cdis.cdi.kubevirt.io", "ssps.ssp.kubevirt.io",
		"networkaddonsconfigs.networkaddonsoperator.network.kubevirt.io", "hostpathprovisioners.hostpathprovisioner.kubevirt.io", "forkliftcontrollers.forklift.konveyor.io",
		"dataprotectionapplications.oadp.openshift.io", "nmstates.nmstate.io", "kubedeschedulers.operator.openshift.io"} {
		out := catProject(t, id, in)
		if out.Str("metadata", "name") != "kubevirt-hyperconverged" || out.Str("status", "phase") != "Deployed" || out.Str("status", "observedVersion") != "4.21.17" ||
			out.Str("status", "observedKubeVirtVersion") != "v1.7.0" || len(out.List("status", "versions")) != 1 {
			t.Errorf("%s lost what the table reads: %v", id, out)
		}
		if c := out.List("status", "conditions"); len(c) != 1 || c[0].Str("type") != "Available" || c[0].Str("message") != "Reconcile completed successfully" || c[0].Has("observedGeneration") {
			t.Errorf("%s conditions: %v", id, c)
		}
		for _, gone := range [][]string{{"spec"}, {"metadata", "uid"}, {"status", "dataImportCronTemplates"}, {"status", "relatedObjects"}} {
			if out.Has(gone...) {
				t.Errorf("%s: %v survived the projection", id, gone)
			}
		}
	}
}

func TestAClusterServiceVersionIsKeptAsItsNameVersionPhaseAndHistory(t *testing.T) {
	out := catProject(t, "clusterserviceversions.operators.coreos.com", snapshot.Object{
		"metadata": map[string]any{"name": "kubevirt-hyperconverged-operator.v4.21.17", "namespace": "openshift-cnv", "uid": "u", "creationTimestamp": "2026-09-01T10:00:00Z",
			"annotations": map[string]any{"description": "big", "alm-examples": "[]"}},
		"spec": map[string]any{"displayName": "OpenShift Virtualization", "version": "4.21.17", "replaces": "kubevirt-hyperconverged-operator.v4.21.16",
			"maintainers": []any{map[string]any{"email": "x@example.com"}}, "install": map[string]any{"spec": map[string]any{"deployments": []any{}}}, "description": "text", "customresourcedefinitions": map[string]any{}},
		"status": map[string]any{"phase": "Succeeded", "reason": "InstallSucceeded", "message": "install strategy completed with no errors", "lastUpdateTime": "2026-11-19T08:00:00Z",
			"conditions":        []any{map[string]any{"phase": "Installing", "reason": "InstallWaiting", "message": "waiting", "lastTransitionTime": "2026-11-19T07:00:00Z", "lastUpdateTime": "x"}, map[string]any{"phase": "Succeeded", "reason": "InstallSucceeded", "message": "install strategy completed with no errors", "lastTransitionTime": "2026-11-19T08:00:00Z"}},
			"requirementStatus": []any{map[string]any{"big": "x"}}},
	})
	if out.Str("metadata", "name") != "kubevirt-hyperconverged-operator.v4.21.17" || out.Str("spec", "version") != "4.21.17" || out.Str("spec", "displayName") != "OpenShift Virtualization" ||
		out.Str("status", "phase") != "Succeeded" || out.Str("status", "reason") != "InstallSucceeded" || out.Str("status", "message") == "" {
		t.Fatalf("lost what the table reads: %v", out)
	}
	if c := out.List("status", "conditions"); len(c) != 2 || c[1].Str("phase") != "Succeeded" || c[1].Str("reason") != "InstallSucceeded" || c[1].Str("lastTransitionTime") == "" {
		t.Errorf("history: %v", c)
	}
	for _, gone := range [][]string{{"spec", "maintainers"}, {"spec", "install"}, {"spec", "description"}, {"metadata", "annotations"}, {"status", "requirementStatus"}, {"metadata", "uid"}} {
		if out.Has(gone...) {
			t.Errorf("%v survived the projection", gone)
		}
	}
}
