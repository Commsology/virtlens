package fixtures_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// The activity of a VM reads a restore's target VM and snapshot. Both are the
// customer's names and must be replaced with the same fakes the VM and the snapshot
// get, so a captured bundle still matches the restore to its VM.
func TestARestoreNamesItsVMAndSnapshotWithTheFakesTheyGetEverywhere(t *testing.T) {
	const ns, vm, snap, restore = "acme-billing", "billing-db-01", "billing-nightly", "billing-undo-the-patch"
	b := &fixtures.Bundle{Meta: fixtures.Meta{BundleVersion: 1, FullRead: true}, Lists: []fixtures.List{
		{Group: "kubevirt.io", Version: "v1", Resource: "virtualmachines", Items: []snapshot.Object{
			{"metadata": map[string]any{"name": vm, "namespace": ns, "uid": "00000000-0000-4000-8000-000000000001"}}}},
		{Group: "snapshot.kubevirt.io", Version: "v1beta1", Resource: "virtualmachinesnapshots", Items: []snapshot.Object{
			{"metadata": map[string]any{"name": snap, "namespace": ns}, "spec": map[string]any{"source": map[string]any{"kind": "VirtualMachine", "name": vm}}}}},
		{Group: "snapshot.kubevirt.io", Version: "v1beta1", Resource: "virtualmachinerestores", Items: []snapshot.Object{
			{"metadata": map[string]any{"name": restore, "namespace": ns, "creationTimestamp": "2026-11-19T10:00:00Z"},
				"spec":   map[string]any{"virtualMachineSnapshotName": snap, "target": map[string]any{"apiGroup": "kubevirt.io", "kind": "VirtualMachine", "name": vm}},
				"status": map[string]any{"complete": true, "restoreTime": "2026-11-19T10:00:30Z"}}}},
	}}
	out, err := fixtures.Sanitise(b, fixtures.Identity{ClusterName: "c", APIHost: "api.example.com"})
	if err != nil {
		t.Fatal(err)
	}
	names, content := written(t, out)
	all := strings.ToLower(names + content)
	for _, real := range []string{ns, vm, snap, restore, "billing"} {
		if strings.Contains(all, real) {
			t.Errorf("%q survived in a bundle with a restore", real)
		}
	}
	var fakeVM, fakeSnap, restoreVM, restoreSnap string
	for _, l := range out.Lists {
		for _, o := range l.Items {
			switch l.Resource {
			case "virtualmachines":
				fakeVM = o.Str("metadata", "name")
			case "virtualmachinesnapshots":
				fakeSnap = o.Str("metadata", "name")
			case "virtualmachinerestores":
				restoreVM, restoreSnap = o.Str("spec", "target", "name"), o.Str("spec", "virtualMachineSnapshotName")
			}
		}
	}
	if fakeVM == "" || restoreVM != fakeVM || fakeSnap == "" || restoreSnap != fakeSnap {
		t.Errorf("the restore says VM %q and snapshot %q; the VM is %q and the snapshot %q", restoreVM, restoreSnap, fakeVM, fakeSnap)
	}
}
