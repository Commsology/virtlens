package fixtures_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func drBundle(lists ...fixtures.List) *fixtures.Bundle {
	return &fixtures.Bundle{
		Meta:  fixtures.Meta{BundleVersion: fixtures.BundleVersion, ClusterName: "example-cluster", CapturedAt: time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC), FullRead: true},
		Lists: lists,
	}
}

func sanitiseDR(t *testing.T, b *fixtures.Bundle) (*fixtures.Bundle, string) {
	t.Helper()
	out, err := fixtures.Sanitise(b, fixtures.Identity{ClusterName: "example-cluster", APIHost: "api.example-cluster.example.com:6443"})
	if err != nil {
		t.Fatal(err)
	}
	names, content := written(t, out)
	return out, strings.ToLower(names + content)
}

func firstOf(out *fixtures.Bundle, resource string) snapshot.Object {
	for _, l := range out.Lists {
		if l.Resource == resource && len(l.Items) > 0 {
			return l.Items[0]
		}
	}
	return nil
}

// The group's name (the DRPlacementControl's name), the claims it lists, the classes a volume
// replication names and the namespaces are the customer's. The claim a group lists, the claim a
// replication is for and the claim itself must stay one fake, or a captured bundle would show every
// VM as unprotected. The group lives in a system namespace when it protects a discovered application.
func TestRegionalDRObjectsAreSanitisedAndStillNameTheSameClaimsAndClasses(t *testing.T) {
	const ns, vrg, pvc, class, group = "acme-payroll", "acme-payroll-drpc", "payroll-db-disk", "acme-rbd-5m", "acme-vgr-class"
	out, all := sanitiseDR(t, drBundle(
		fixtures.List{Version: "v1", Resource: "persistentvolumeclaims", Items: []snapshot.Object{{"apiVersion": "v1", "kind": "PersistentVolumeClaim", "metadata": map[string]any{"name": pvc, "namespace": ns}}}},
		fixtures.List{Group: "ramendr.openshift.io", Version: "v1alpha1", Resource: "volumereplicationgroups", Items: []snapshot.Object{{
			"apiVersion": "ramendr.openshift.io/v1alpha1", "kind": "VolumeReplicationGroup",
			"metadata": map[string]any{"name": vrg, "namespace": "openshift-dr-ops"},
			"spec":     map[string]any{"replicationState": "primary", "protectedNamespaces": []any{ns}, "async": map[string]any{"schedulingInterval": "5m"}},
			"status": map[string]any{"state": "Primary", "protectedPVCs": []any{map[string]any{"namespace": ns, "name": pvc, "storageClassName": "ocs-storagecluster-ceph-rbd"}},
				"conditions": []any{map[string]any{"type": "DataProtected", "status": "True", "reason": "Replicated"}}},
		}}},
		fixtures.List{Group: "replication.storage.openshift.io", Version: "v1alpha1", Resource: "volumereplications", Items: []snapshot.Object{{
			"apiVersion": "replication.storage.openshift.io/v1alpha1", "kind": "VolumeReplication",
			"metadata": map[string]any{"name": pvc, "namespace": ns},
			"spec":     map[string]any{"volumeReplicationClass": class, "replicationState": "primary", "dataSource": map[string]any{"kind": "PersistentVolumeClaim", "name": pvc}},
		}}},
		fixtures.List{Group: "replication.storage.openshift.io", Version: "v1alpha1", Resource: "volumereplicationclasses", Items: []snapshot.Object{{
			"apiVersion": "replication.storage.openshift.io/v1alpha1", "kind": "VolumeReplicationClass",
			"metadata": map[string]any{"name": class}, "spec": map[string]any{"provisioner": "openshift-storage.rbd.csi.ceph.com", "parameters": map[string]any{"flattenMode": "force"}},
		}}},
		fixtures.List{Group: "replication.storage.openshift.io", Version: "v1alpha1", Resource: "volumegroupreplications", Items: []snapshot.Object{{
			"apiVersion": "replication.storage.openshift.io/v1alpha1", "kind": "VolumeGroupReplication",
			"metadata": map[string]any{"name": "acme-vgr", "namespace": ns},
			"spec":     map[string]any{"volumeGroupReplicationClassName": group, "volumeReplicationClassName": class},
			"status":   map[string]any{"persistentVolumeClaimsRefList": []any{map[string]any{"name": pvc}}},
		}}},
		fixtures.List{Group: "replication.storage.openshift.io", Version: "v1alpha1", Resource: "volumegroupreplicationclasses", Items: []snapshot.Object{{
			"apiVersion": "replication.storage.openshift.io/v1alpha1", "kind": "VolumeGroupReplicationClass", "metadata": map[string]any{"name": group}, "spec": map[string]any{"provisioner": "openshift-storage.rbd.csi.ceph.com"},
		}}},
	))
	for _, s := range []string{"acme", "payroll", "drpc"} {
		if strings.Contains(all, s) {
			t.Errorf("%q survived", s)
		}
	}
	fakePVC := firstOf(out, "persistentvolumeclaims").Str("metadata", "name")
	vrgObj, vr, vrc, vgr, vgrc := firstOf(out, "volumereplicationgroups"), firstOf(out, "volumereplications"), firstOf(out, "volumereplicationclasses"),
		firstOf(out, "volumegroupreplications"), firstOf(out, "volumegroupreplicationclasses")
	if p := vrgObj.List("status", "protectedPVCs"); len(p) != 1 || p[0].Str("name") != fakePVC || p[0].Str("namespace") != firstOf(out, "persistentvolumeclaims").Str("metadata", "namespace") {
		t.Errorf("the group lists %v, not the claim %q", p, fakePVC)
	}
	if vr.Str("spec", "dataSource", "name") != fakePVC {
		t.Errorf("the replication is for %q, not the claim %q", vr.Str("spec", "dataSource", "name"), fakePVC)
	}
	if got := vr.Str("spec", "volumeReplicationClass"); got == "" || got != vrc.Str("metadata", "name") {
		t.Errorf("the replication names class %q, the class is %q", got, vrc.Str("metadata", "name"))
	}
	if got := vgr.Str("spec", "volumeGroupReplicationClassName"); got == "" || got != vgrc.Str("metadata", "name") {
		t.Errorf("the group replication names class %q, the class is %q", got, vgrc.Str("metadata", "name"))
	}
	if got := vgr.Str("spec", "volumeReplicationClassName"); got != vrc.Str("metadata", "name") {
		t.Errorf("the group replication names volume class %q, the class is %q", got, vrc.Str("metadata", "name"))
	}
	if refs := vgr.List("status", "persistentVolumeClaimsRefList"); len(refs) != 1 || refs[0].Str("name") != fakePVC {
		t.Errorf("the group replication names %v, not the claim %q", refs, fakePVC)
	}
	if ns := vrgObj.Map("spec")["protectedNamespaces"].([]any); ns[0] != firstOf(out, "persistentvolumeclaims").Str("metadata", "namespace") {
		t.Errorf("the group protects %v, but the claim is in %q", ns, firstOf(out, "persistentvolumeclaims").Str("metadata", "namespace"))
	}
	if vrgObj.Str("spec", "async", "schedulingInterval") != "5m" || vrc.Map("spec", "parameters")["flattenMode"] != "force" ||
		vrgObj.Str("status", "state") != "Primary" || vrgObj.Str("apiVersion") != "ramendr.openshift.io/v1alpha1" {
		t.Errorf("a fact the checks read was changed: %v %v", vrgObj, vrc)
	}
}

// Kasten's policy names the customer's namespaces, VMs and profile; a restore point is labelled with the VM or
// namespace it holds. The label keys and the selector keys are Kasten's vocabulary and stay.
func TestKastenObjectsAreSanitisedAndStillSelectTheSameNamespaceAndVM(t *testing.T) {
	const ns, vm, profile = "acme-payroll", "payroll-db-01", "acme-cos-profile"
	out, all := sanitiseDR(t, drBundle(
		fixtures.List{Group: "kubevirt.io", Version: "v1", Resource: "virtualmachines", Items: []snapshot.Object{{
			"apiVersion": "kubevirt.io/v1", "kind": "VirtualMachine", "metadata": map[string]any{"name": vm, "namespace": ns}}}},
		fixtures.List{Group: "config.kio.kasten.io", Version: "v1alpha1", Resource: "policies", Items: []snapshot.Object{
			{"apiVersion": "config.kio.kasten.io/v1alpha1", "kind": "Policy", "metadata": map[string]any{"name": "acme-daily-ns", "namespace": "kasten-io"},
				"spec": map[string]any{"frequency": "@daily",
					"selector": map[string]any{"matchLabels": map[string]any{"k10.kasten.io/appNamespace": ns},
						"matchExpressions": []any{map[string]any{"key": "k10.kasten.io/appNamespace", "operator": "NotIn", "values": []any{"acme-tmp-*"}}}},
					"actions": []any{map[string]any{"action": "backup"}, map[string]any{"action": "export", "exportParameters": map[string]any{"profile": map[string]any{"name": profile, "namespace": "kasten-io"}}}}}},
			{"apiVersion": "config.kio.kasten.io/v1alpha1", "kind": "Policy", "metadata": map[string]any{"name": "acme-vm", "namespace": "kasten-io"},
				"spec": map[string]any{"selector": map[string]any{"matchExpressions": []any{map[string]any{"key": "k10.kasten.io/virtualMachineRef", "operator": "In", "values": []any{ns + "/" + vm}}}}}},
		}},
		fixtures.List{Group: "apps.kio.kasten.io", Version: "v1alpha1", Resource: "restorepoints", Items: []snapshot.Object{{
			"apiVersion": "apps.kio.kasten.io/v1alpha1", "kind": "RestorePoint",
			"metadata": map[string]any{"name": "payroll-rp", "namespace": ns, "labels": map[string]any{
				"k10.kasten.io/appName": vm, "k10.kasten.io/appNamespace": ns, "k10.kasten.io/appType": "virtualMachine"}},
			"status": map[string]any{"state": "Bound"},
		}}},
	))
	for _, s := range []string{"acme", "payroll"} {
		if strings.Contains(all, s) {
			t.Errorf("%q survived", s)
		}
	}
	fakeNS := firstOf(out, "virtualmachines").Str("metadata", "namespace")
	fakeVM := firstOf(out, "virtualmachines").Str("metadata", "name")
	if !strings.HasPrefix(fakeVM, "vm-") || !strings.HasPrefix(fakeNS, "ns-") {
		t.Fatalf("the fakes are %q and %q: a VM's label must not turn it into a namespace", fakeVM, fakeNS)
	}
	var nsPolicy, vmPolicy snapshot.Object
	for _, l := range out.Lists {
		if l.Resource == "policies" {
			for _, p := range l.Items {
				if p.Map("spec", "selector")["matchLabels"] != nil {
					nsPolicy = p
				} else {
					vmPolicy = p
				}
			}
		}
	}
	if nsPolicy == nil || vmPolicy == nil {
		t.Fatal("a policy was lost")
	}
	if got := nsPolicy.Str("spec", "selector", "matchLabels", "k10.kasten.io/appNamespace"); got != fakeNS {
		t.Errorf("the policy selects namespace %q but the VM is in %q", got, fakeNS)
	}
	ex := nsPolicy.List("spec", "selector", "matchExpressions")
	if len(ex) != 1 || ex[0].Str("key") != "k10.kasten.io/appNamespace" || ex[0].Str("operator") != "NotIn" {
		t.Fatalf("the expression was changed: %v", ex)
	}
	if v, _ := ex[0]["values"].([]any); len(v) != 1 || v[0] == "acme-tmp-*" {
		t.Errorf("the excluded pattern was kept: %v", v)
	}
	ref := vmPolicy.List("spec", "selector", "matchExpressions")
	if len(ref) != 1 || ref[0].Str("key") != "k10.kasten.io/virtualMachineRef" {
		t.Fatalf("the VM expression was changed: %v", ref)
	}
	if v, _ := ref[0]["values"].([]any); len(v) != 1 || v[0] != fmt.Sprintf("%s/%s", fakeNS, fakeVM) {
		t.Errorf("the policy selects %v, want %s/%s", v, fakeNS, fakeVM)
	}
	acts := nsPolicy.List("spec", "actions")
	if len(acts) != 2 || acts[1].Str("exportParameters", "profile", "name") == profile || acts[1].Str("exportParameters", "profile", "name") == "" {
		t.Errorf("the export profile name was kept or lost: %v", acts)
	}
	rp := firstOf(out, "restorepoints")
	l := rp.Map("metadata", "labels")
	if l["k10.kasten.io/appName"] != fakeVM || l["k10.kasten.io/appNamespace"] != fakeNS || l["k10.kasten.io/appType"] != "virtualMachine" {
		t.Errorf("the restore point is labelled %v, want the VM %q in %q", l, fakeVM, fakeNS)
	}
}

func TestAKastenRestorePointOfANamespaceIsLabelledWithTheNamespaceFake(t *testing.T) {
	const ns = "acme-payroll"
	out, all := sanitiseDR(t, drBundle(
		fixtures.List{Group: "apps.kio.kasten.io", Version: "v1alpha1", Resource: "restorepoints", Items: []snapshot.Object{{
			"apiVersion": "apps.kio.kasten.io/v1alpha1", "kind": "RestorePoint",
			"metadata": map[string]any{"name": "rp", "namespace": ns, "labels": map[string]any{
				"k10.kasten.io/appName": ns, "k10.kasten.io/appNamespace": ns, "k10.kasten.io/appType": "namespace"}},
		}}},
	))
	if strings.Contains(all, "acme") || strings.Contains(all, "payroll") {
		t.Errorf("the namespace survived")
	}
	rp := firstOf(out, "restorepoints")
	l := rp.Map("metadata", "labels")
	if l["k10.kasten.io/appName"] != rp.Str("metadata", "namespace") || l["k10.kasten.io/appNamespace"] != rp.Str("metadata", "namespace") {
		t.Errorf("labels %v do not name the namespace %q", l, rp.Str("metadata", "namespace"))
	}
}

// A name only another object mentions is still the customer's: a class no list held, a namespace only a group
// protects, a VM and a namespace only a policy or a restore point names (the VM may be deleted).
func TestNamesOnlyDRAndKastenObjectsMentionAreHiddenToo(t *testing.T) {
	_, all := sanitiseDR(t, drBundle(
		fixtures.List{Group: "replication.storage.openshift.io", Version: "v1alpha1", Resource: "volumereplications", Items: []snapshot.Object{{
			"apiVersion": "replication.storage.openshift.io/v1alpha1", "kind": "VolumeReplication",
			"metadata": map[string]any{"name": "x", "namespace": "openshift-dr-ops"},
			"spec":     map[string]any{"volumeReplicationClass": "zebra-class", "dataSource": map[string]any{"kind": "PersistentVolumeClaim", "name": "kiwi-claim"}},
		}}},
		fixtures.List{Group: "replication.storage.openshift.io", Version: "v1alpha1", Resource: "volumegroupreplications", Items: []snapshot.Object{{
			"apiVersion": "replication.storage.openshift.io/v1alpha1", "kind": "VolumeGroupReplication",
			"metadata": map[string]any{"name": "y", "namespace": "openshift-dr-ops"},
			"spec":     map[string]any{"volumeGroupReplicationClassName": "otter-class", "volumeReplicationClassName": "heron-class"},
			"status":   map[string]any{"persistentVolumeClaimsRefList": []any{map[string]any{"name": "lemur-claim"}}},
		}}},
		fixtures.List{Group: "ramendr.openshift.io", Version: "v1alpha1", Resource: "volumereplicationgroups", Items: []snapshot.Object{{
			"apiVersion": "ramendr.openshift.io/v1alpha1", "kind": "VolumeReplicationGroup",
			"metadata": map[string]any{"name": "g", "namespace": "openshift-dr-ops"},
			"spec":     map[string]any{"protectedNamespaces": []any{"walrus-payroll"}},
			"status":   map[string]any{"protectedPVCs": []any{map[string]any{"namespace": "seal-ns", "name": "newt-claim"}}},
		}}},
		fixtures.List{Group: "config.kio.kasten.io", Version: "v1alpha1", Resource: "policies", Items: []snapshot.Object{{
			"apiVersion": "config.kio.kasten.io/v1alpha1", "kind": "Policy", "metadata": map[string]any{"name": "p", "namespace": "kasten-io"},
			"spec": map[string]any{"selector": map[string]any{"matchExpressions": []any{
				map[string]any{"key": "k10.kasten.io/virtualMachineRef", "operator": "In", "values": []any{"badger-ns/ferret-vm"}},
				map[string]any{"key": "k10.kasten.io/virtualMachineNamespace", "operator": "In", "values": []any{"stoat-ns"}}}}},
		}}},
		fixtures.List{Group: "apps.kio.kasten.io", Version: "v1alpha1", Resource: "restorepoints", Items: []snapshot.Object{{
			"apiVersion": "apps.kio.kasten.io/v1alpha1", "kind": "RestorePoint",
			"metadata": map[string]any{"name": "rp", "namespace": "weasel-ns", "labels": map[string]any{
				"k10.kasten.io/appName": "marten-vm", "k10.kasten.io/appNamespace": "weasel-ns", "k10.kasten.io/appType": "virtualMachine"}},
		}}},
	))
	for _, s := range []string{"zebra", "kiwi", "otter", "heron", "lemur", "walrus", "seal", "newt", "badger", "ferret", "stoat", "weasel", "marten"} {
		if strings.Contains(all, s) {
			t.Errorf("%q survived", s)
		}
	}
	for _, kept := range []string{"kasten-io", "openshift-dr-ops", "k10.kasten.io/virtualmachineref"} {
		if !strings.Contains(all, kept) {
			t.Errorf("%q was rewritten", kept)
		}
	}
}

// The agent's namespace is brs-backup-agent-<guid>: the guid is the customer's registration, the prefix is how the report
// finds the agent. The connector's namespace is the one IBM's install command names.
func TestTheBackupAgentsNamespaceKeepsItsPrefixAndLosesItsGuid(t *testing.T) {
	out, all := sanitiseDR(t, drBundle(
		fixtures.List{Version: "v1", Resource: "pods", Items: []snapshot.Object{
			{"apiVersion": "v1", "kind": "Pod", "metadata": map[string]any{"name": "velero-abc", "namespace": "brs-backup-agent-4f8e2a9c-1b7d-4c3e-9a60-0d5e7f1a2b3c"}},
			{"apiVersion": "v1", "kind": "Pod", "metadata": map[string]any{"name": "dsc-0", "namespace": "ibm-brs-data-source-connector"}},
		}},
	))
	if strings.Contains(all, "4f8e2a9c") {
		t.Errorf("the guid survived")
	}
	var spaces []string
	for _, l := range out.Lists {
		for _, o := range l.Items {
			spaces = append(spaces, o.Str("metadata", "namespace"))
		}
	}
	if len(spaces) != 2 || !strings.HasPrefix(spaces[0], "brs-backup-agent-") || spaces[0] == "brs-backup-agent-" || spaces[1] != "ibm-brs-data-source-connector" {
		t.Errorf("namespaces %v", spaces)
	}
}
