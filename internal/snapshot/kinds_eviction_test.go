package snapshot_test

import (
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// The health checks need the cluster's default eviction strategy, so the KubeVirt
// object is kept with it. An object that sets none is kept without one: the
// checks then do not know the default and stay silent.
func TestTheKubeVirtObjectKeepsTheDefaultEvictionStrategy(t *testing.T) {
	k, ok := find("kubevirts.kubevirt.io")
	if !ok || k.Project == nil {
		t.Fatal("kubevirts not registered with a projection")
	}
	set := k.Project(snapshot.Object{"metadata": map[string]any{"name": "kv", "namespace": "openshift-cnv"},
		"spec": map[string]any{"configuration": map[string]any{"evictionStrategy": "LiveMigrate", "developerConfiguration": map[string]any{"x": 1}}}})
	if set.Str("spec", "configuration", "evictionStrategy") != "LiveMigrate" || set.Has("spec", "configuration", "developerConfiguration") {
		t.Errorf("projection: %v", set)
	}
	unset := k.Project(snapshot.Object{"metadata": map[string]any{"name": "kv", "namespace": "openshift-cnv"},
		"spec": map[string]any{"configuration": map[string]any{"cpuModel": "Nehalem"}}})
	if unset.Has("spec", "configuration", "evictionStrategy") || unset.Str("spec", "configuration", "cpuModel") != "Nehalem" {
		t.Errorf("projection of an object with no strategy: %v", unset)
	}
}
