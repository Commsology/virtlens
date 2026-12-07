package tables_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// fieldPath is one path the disks, CPU and memory tables read from a kind of
// object, and whether the lab bundle holds it on any object. The lab bundle
// is the only real cluster data the tests have, so a path it lacks is proven
// only by the hand-written edge bundles and the unit tests; the PR lists them.
type fieldPath struct {
	kind, path string
	lab        bool
}

var (
	vmPaths = []fieldPath{
		{snapshot.ResVMs, "spec.template.spec.volumes[].name", true},
		{snapshot.ResVMs, "spec.template.spec.volumes[].dataVolume.name", true},
		{snapshot.ResVMs, "spec.template.spec.volumes[].dataVolume.hotpluggable", false},
		{snapshot.ResVMs, "spec.template.spec.volumes[].persistentVolumeClaim.claimName", true},
		{snapshot.ResVMs, "spec.template.spec.volumes[].persistentVolumeClaim.hotpluggable", false},
		{snapshot.ResVMs, "spec.template.spec.volumes[].emptyDisk.capacity", false},
		{snapshot.ResVMs, "spec.template.spec.volumes[].cloudInitNoCloud", true},
		{snapshot.ResVMs, "spec.template.spec.domain.devices.disks[].name", true},
		{snapshot.ResVMs, "spec.template.spec.domain.devices.disks[].disk.bus", true},
		{snapshot.ResVMs, "spec.template.spec.domain.devices.disks[].cdrom.bus", false},
		{snapshot.ResVMs, "spec.template.spec.domain.devices.disks[].lun.bus", false},
		{snapshot.ResVMs, "spec.template.spec.domain.devices.disks[].bootOrder", false},
		{snapshot.ResVMs, "spec.template.spec.domain.devices.disks[].cache", false},
		{snapshot.ResVMs, "spec.template.spec.domain.devices.disks[].io", false},
		{snapshot.ResVMs, "spec.template.spec.domain.devices.disks[].dedicatedIOThread", false},
		{snapshot.ResVMs, "spec.dataVolumeTemplates[].metadata.name", true},
		{snapshot.ResVMs, "spec.dataVolumeTemplates[].spec.storage.storageClassName", true},
		{snapshot.ResVMs, "spec.dataVolumeTemplates[].spec.storage.volumeMode", true},
		{snapshot.ResVMs, "spec.dataVolumeTemplates[].spec.storage.accessModes", true},
		{snapshot.ResVMs, "spec.dataVolumeTemplates[].spec.storage.resources.requests.storage", true},
		{snapshot.ResVMs, "spec.dataVolumeTemplates[].spec.pvc.storageClassName", false},
		{snapshot.ResVMs, "spec.dataVolumeTemplates[].spec.pvc.volumeMode", false},
		{snapshot.ResVMs, "spec.dataVolumeTemplates[].spec.pvc.accessModes", false},
		{snapshot.ResVMs, "spec.dataVolumeTemplates[].spec.pvc.resources.requests.storage", false},
		{snapshot.ResVMs, "spec.template.spec.domain.cpu.sockets", false},
		{snapshot.ResVMs, "spec.template.spec.domain.cpu.cores", true},
		{snapshot.ResVMs, "spec.template.spec.domain.cpu.threads", false},
		{snapshot.ResVMs, "spec.template.spec.domain.cpu.maxSockets", false},
		{snapshot.ResVMs, "spec.template.spec.domain.cpu.model", false},
		{snapshot.ResVMs, "spec.template.spec.domain.cpu.dedicatedCpuPlacement", false},
		{snapshot.ResVMs, "spec.template.spec.domain.cpu.isolateEmulatorThread", false},
		{snapshot.ResVMs, "spec.template.spec.domain.cpu.numa.guestMappingPassthrough", false},
		{snapshot.ResVMs, "spec.template.spec.domain.resources.requests.cpu", false},
		{snapshot.ResVMs, "spec.template.spec.domain.resources.requests.memory", true},
		{snapshot.ResVMs, "spec.template.spec.domain.resources.limits.cpu", false},
		{snapshot.ResVMs, "spec.template.spec.domain.resources.limits.memory", false},
		{snapshot.ResVMs, "spec.template.spec.domain.memory.guest", false},
		{snapshot.ResVMs, "spec.template.spec.domain.memory.maxGuest", false},
		{snapshot.ResVMs, "spec.template.spec.domain.memory.hugepages.pageSize", false},
		{snapshot.ResVMs, "spec.instancetype.name", true},
	}
	vmiPaths = []fieldPath{
		{snapshot.ResVMIs, "spec.volumes[].name", true},
		{snapshot.ResVMIs, "spec.volumes[].dataVolume.name", true},
		{snapshot.ResVMIs, "spec.volumes[].dataVolume.hotpluggable", false},
		{snapshot.ResVMIs, "spec.volumes[].persistentVolumeClaim.claimName", true},
		{snapshot.ResVMIs, "spec.volumes[].persistentVolumeClaim.hotpluggable", false},
		{snapshot.ResVMIs, "spec.volumes[].emptyDisk.capacity", false},
		{snapshot.ResVMIs, "spec.domain.devices.disks[].name", true},
		{snapshot.ResVMIs, "spec.domain.devices.disks[].disk.bus", true},
		{snapshot.ResVMIs, "spec.domain.devices.disks[].cdrom.bus", false},
		{snapshot.ResVMIs, "spec.domain.devices.disks[].lun.bus", false},
		{snapshot.ResVMIs, "spec.domain.devices.disks[].bootOrder", false},
		{snapshot.ResVMIs, "spec.domain.devices.disks[].cache", false},
		{snapshot.ResVMIs, "spec.domain.devices.disks[].io", false},
		{snapshot.ResVMIs, "spec.domain.devices.disks[].dedicatedIOThread", false},
		{snapshot.ResVMIs, "spec.domain.cpu.sockets", true},
		{snapshot.ResVMIs, "spec.domain.cpu.cores", true},
		{snapshot.ResVMIs, "spec.domain.cpu.threads", true},
		{snapshot.ResVMIs, "spec.domain.cpu.maxSockets", true},
		{snapshot.ResVMIs, "spec.domain.cpu.model", true},
		{snapshot.ResVMIs, "spec.domain.cpu.dedicatedCpuPlacement", false},
		{snapshot.ResVMIs, "spec.domain.cpu.isolateEmulatorThread", false},
		{snapshot.ResVMIs, "spec.domain.cpu.numa.guestMappingPassthrough", false},
		{snapshot.ResVMIs, "spec.domain.resources.requests.cpu", false},
		{snapshot.ResVMIs, "spec.domain.resources.requests.memory", true},
		{snapshot.ResVMIs, "spec.domain.resources.limits.cpu", false},
		{snapshot.ResVMIs, "spec.domain.resources.limits.memory", false},
		{snapshot.ResVMIs, "spec.domain.memory.guest", true},
		{snapshot.ResVMIs, "spec.domain.memory.maxGuest", true},
		{snapshot.ResVMIs, "spec.domain.memory.hugepages.pageSize", false},
		{snapshot.ResVMIs, "status.nodeName", true},
		{snapshot.ResVMIs, "status.currentCPUTopology.sockets", true},
		{snapshot.ResVMIs, "status.currentCPUTopology.cores", true},
		{snapshot.ResVMIs, "status.currentCPUTopology.threads", true},
		{snapshot.ResVMIs, "status.memory.guestCurrent", true},
		{snapshot.ResVMIs, "status.memory.guestRequested", true},
		{snapshot.ResVMIs, "status.volumeStatus[].name", true},
		{snapshot.ResVMIs, "status.volumeStatus[].size", true},
		{snapshot.ResVMIs, "status.volumeStatus[].hotplugVolume", false},
		{snapshot.ResVMIs, "status.volumeStatus[].persistentVolumeClaimInfo.claimName", true},
		{snapshot.ResVMIs, "status.volumeStatus[].persistentVolumeClaimInfo.capacity.storage", true},
		{snapshot.ResVMIs, "status.volumeStatus[].persistentVolumeClaimInfo.requests.storage", true},
		{snapshot.ResVMIs, "status.volumeStatus[].persistentVolumeClaimInfo.accessModes", true},
		{snapshot.ResVMIs, "status.volumeStatus[].persistentVolumeClaimInfo.volumeMode", true},
	}
	otherPaths = []fieldPath{
		{"persistentvolumeclaims", "spec.storageClassName", true},
		{"persistentvolumeclaims", "spec.accessModes", true},
		{"persistentvolumeclaims", "spec.volumeMode", true},
		{"persistentvolumeclaims", "spec.resources.requests.storage", true},
		{"persistentvolumeclaims", "status.capacity.storage", true},
		{"datavolumes.cdi.kubevirt.io", "spec.storage.storageClassName", true},
		{"datavolumes.cdi.kubevirt.io", "spec.storage.volumeMode", true},
		{"datavolumes.cdi.kubevirt.io", "spec.storage.accessModes", true},
		{"datavolumes.cdi.kubevirt.io", "spec.storage.resources.requests.storage", true},
		{"datavolumes.cdi.kubevirt.io", "spec.pvc.storageClassName", false},
		{"datavolumes.cdi.kubevirt.io", "spec.pvc.resources.requests.storage", false},
		{snapshot.ResClusterInstancetypes, "spec.cpu.guest", true},
		{snapshot.ResClusterInstancetypes, "spec.cpu.dedicatedCPUPlacement", true},
		{snapshot.ResClusterInstancetypes, "spec.cpu.isolateEmulatorThread", true},
		{snapshot.ResClusterInstancetypes, "spec.cpu.numa.guestMappingPassthrough", true},
		{snapshot.ResClusterInstancetypes, "spec.memory.guest", true},
		{snapshot.ResClusterInstancetypes, "spec.memory.hugepages.pageSize", true},
		{"kubevirts.kubevirt.io", "spec.configuration.cpuModel", false},
		{"hyperconvergeds.hco.kubevirt.io", "spec.higherWorkloadDensity.memoryOvercommitPercentage", true},
	}
)

// has reports whether any object has the path, "[]" standing for any element of a list.
func has(objs []snapshot.Object, path string) bool {
	for _, o := range objs {
		if walk(map[string]any(o), strings.Split(path, ".")) {
			return true
		}
	}
	return false
}

func walk(cur any, path []string) bool {
	if len(path) == 0 {
		return true
	}
	key, list := strings.CutSuffix(path[0], "[]")
	m, ok := cur.(map[string]any)
	if !ok {
		return false
	}
	next, ok := m[key]
	if !ok || next == nil {
		return false
	}
	if !list {
		return walk(next, path[1:])
	}
	items, _ := next.([]any)
	for _, it := range items {
		if walk(it, path[1:]) {
			return true
		}
	}
	return false
}

// Every path the three tables read is stated with whether the lab has it, and
// the statement is checked, so the list in the PR cannot drift from the bundle.
func TestTheStatedFieldPathsAreTheOnesTheLabBundleHoldsAndTheOnesItLacksAreNamed(t *testing.T) {
	s := loadSnap(t, labBundle)
	lacking := 0
	for _, group := range [][]fieldPath{vmPaths, vmiPaths, otherPaths} {
		for _, p := range group {
			if got := has(s.Of(p.kind), p.path); got != p.lab {
				t.Errorf("%s %s: the lab bundle holds it is %v, the test says %v", p.kind, p.path, got, p.lab)
			}
			if !p.lab {
				lacking++
			}
		}
	}
	t.Logf("%d paths the lab bundle does not contain", lacking)
}

// A path the lab has is exercised by its golden test: the table's rows come from every object.
// The paths the lab lacks must each be exercised by an edge bundle or the demo, so that
// a typo in a path is caught by something.
func TestEveryStatedFieldPathIsHeldBySomeBundleTheGoldenTestsRead(t *testing.T) {
	all := map[string][]snapshot.Object{}
	for _, path := range bundlePaths(t) {
		s := loadSnap(t, path)
		for id, objs := range s.Objects {
			all[id] = append(all[id], objs...)
		}
	}
	for _, group := range [][]fieldPath{vmPaths, vmiPaths, otherPaths} {
		for _, p := range group {
			if !has(all[p.kind], p.path) {
				t.Errorf("%s %s is in no bundle the golden tests read, so nothing proves the table reads it right", p.kind, p.path)
			}
		}
	}
}
