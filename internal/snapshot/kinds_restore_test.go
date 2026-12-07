package snapshot_test

import (
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// The activity of a VM reads a restore: when it was made, which VM it restored,
// from which snapshot, and whether it finished.
func TestARestoreKeepsWhatTheActivityOfItsVMReads(t *testing.T) {
	out := projectOf(t, "virtualmachinerestores.snapshot.kubevirt.io", snapshot.Object{
		"metadata": map[string]any{"name": "r", "namespace": "n", "creationTimestamp": "2026-11-19T10:00:00Z", "uid": "u", "managedFields": []any{"x"}},
		"spec": map[string]any{"virtualMachineSnapshotName": "snap-1", "target": map[string]any{"apiGroup": "kubevirt.io", "kind": "VirtualMachine", "name": "web-01"},
			"patches": []any{"secret"}},
		"status": map[string]any{"complete": true, "restoreTime": "2026-11-19T10:01:00Z",
			"conditions": []any{map[string]any{"type": "Ready", "status": "True", "reason": "Operation complete", "message": "free text", "lastTransitionTime": "2026-11-19T10:01:00Z"}}}})
	for path, want := range map[string]string{
		"metadata.name":                   "r",
		"metadata.namespace":              "n",
		"metadata.creationTimestamp":      "2026-11-19T10:00:00Z",
		"spec.virtualMachineSnapshotName": "snap-1",
		"spec.target.kind":                "VirtualMachine",
		"spec.target.name":                "web-01",
		"status.restoreTime":              "2026-11-19T10:01:00Z",
	} {
		var keys []string
		cur := ""
		for _, c := range path + "." {
			if c == '.' {
				keys = append(keys, cur)
				cur = ""
			} else {
				cur += string(c)
			}
		}
		if got := out.Str(keys...); got != want {
			t.Errorf("%s = %q, want %q: %v", path, got, want, out)
		}
	}
	if c, ok := out.Map("status")["complete"].(bool); !ok || !c {
		t.Errorf("complete lost: %v", out)
	}
	conds := out.List("status", "conditions")
	if len(conds) != 1 || conds[0].Str("type") != "Ready" || conds[0].Str("reason") != "Operation complete" {
		t.Fatalf("conditions: %v", conds)
	}
	if conds[0].Has("message") || out.Has("spec", "patches") || out.Has("metadata", "managedFields") {
		t.Errorf("free text or an unread field survived: %v", out)
	}
}
