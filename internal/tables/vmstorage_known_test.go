package tables_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/metrics/fakeprom"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// vmWithVolumes is the page VM with its volumes replaced, so a test can say exactly which kinds of volume
// the VM has.
func vmWithVolumes(volumes string) string {
	vm := strings.Replace(pageVM, `"volumes":[{"name":"root","persistentVolumeClaim":{"claimName":"web-root"}},{"name":"data","persistentVolumeClaim":{"claimName":"web-data"}}]`, `"volumes":[`+volumes+`]`, 1)
	if vm == pageVM {
		panic("pageVM no longer has the volumes this test replaces")
	}
	return vm
}

func storageCells(t *testing.T, volumes string) map[string]tables.Cell {
	t.Helper()
	s := pageSnap(t, "", nil, map[string][]string{snapshot.ResVMs: {vmWithVolumes(volumes)}})
	return cellsOf(t, "vms", s)["prod/web"]
}

const gib = 1 << 30

const sized = `{"name":"root","emptyDisk":{"capacity":"5Gi"}}`

// Class (b) of the volume table in vmview.go: not storage. They add nothing and never make the total not known.
var notStorageKinds = []string{"cloudInitNoCloud", "cloudInitConfigDrive", "configMap", "secret", "serviceAccount", "downwardAPI", "sysprep", "downwardMetrics"}

// Class (c): storage whose size cannot be read. "somethingNew" stands for a kind this version does not know.
var unsizedKinds = []string{"containerDisk", "hostDisk", "ephemeral", "memoryDump", "containerPath", "somethingNew"}

func volumeOf(kind string) string { return `{"name":"v","` + kind + `":{}}` }

func TestAVMWithOnlyNotStorageVolumesHasZeroProvisionedStorage(t *testing.T) {
	for _, kind := range notStorageKinds {
		c := storageCells(t, volumeOf(kind))
		if c["storage"] != int64(0) || c["storageUncounted"] != nil {
			t.Errorf("%s only: storage %v, uncounted %v; a config disk is not storage, so 0 and exact", kind, c["storage"], c["storageUncounted"])
		}
	}
}

func TestAVMWithNoVolumesHasZeroProvisionedStorage(t *testing.T) {
	c := storageCells(t, "")
	if c["storage"] != int64(0) || c["storageUncounted"] != nil {
		t.Errorf("storage %v, uncounted %v: a VM with no volumes at all has 0", c["storage"], c["storageUncounted"])
	}
}

func TestSizedVolumesBesideNotStorageVolumesAreExact(t *testing.T) {
	for _, kind := range notStorageKinds {
		c := storageCells(t, sized+","+volumeOf(kind))
		if c["storage"] != int64(5*gib) || c["storageUncounted"] != nil {
			t.Errorf("sized + %s: storage %v, uncounted %v, want exactly 5 GiB", kind, c["storage"], c["storageUncounted"])
		}
	}
}

func TestAVMWithOnlyUnsizedStorageIsNotKnownNotZero(t *testing.T) {
	for _, kind := range unsizedKinds {
		c := storageCells(t, volumeOf(kind))
		if c["storage"] != nil || c["storageUncounted"] != "Yes" {
			t.Errorf("%s only: storage %v, uncounted %v; storage with no readable size is not known, never 0", kind, c["storage"], c["storageUncounted"])
		}
		c = storageCells(t, volumeOf(kind)+","+volumeOf("cloudInitNoCloud"))
		if c["storage"] != nil {
			t.Errorf("%s + cloud-init: storage %v, still not known", kind, c["storage"])
		}
	}
}

func TestSizedVolumesBesideUnsizedStorageAreALowerBound(t *testing.T) {
	for _, kind := range unsizedKinds {
		c := storageCells(t, sized+","+volumeOf(kind))
		if c["storage"] != int64(5*gib) || c["storageUncounted"] != "Yes" {
			t.Errorf("sized + %s: storage %v, uncounted %v, want 5 GiB and the lower-bound flag", kind, c["storage"], c["storageUncounted"])
		}
	}
}

func TestAVolumeWithNoSourceIsTreatedAsStorageWhoseSizeIsNotKnown(t *testing.T) {
	c := storageCells(t, sized+`,{"name":"v"}`)
	if c["storage"] != int64(5*gib) || c["storageUncounted"] != "Yes" {
		t.Errorf("storage %v, uncounted %v", c["storage"], c["storageUncounted"])
	}
}

func TestAVMWhoseVolumesAllHaveSizesLeavesNothingUncounted(t *testing.T) {
	c := storageCells(t, `{"name":"root","emptyDisk":{"capacity":"5Gi"}}`)
	if c["storage"] != int64(5*gib) || c["storageUncounted"] != nil {
		t.Errorf("storage %v, uncounted %v", c["storage"], c["storageUncounted"])
	}
}

func TestAClaimWithNoReadableSizeStaysNotKnownEvenBesideKnownVolumes(t *testing.T) {
	c := storageCells(t, sized+`,{"name":"data","persistentVolumeClaim":{"claimName":"missing"}}`)
	if c["storage"] != nil {
		t.Errorf("storage %v: a claim whose size is unknown makes the total not known", c["storage"])
	}
}

func TestProvisionedStorageSaysWhichVolumesItCountsAndMarksItselfALowerBound(t *testing.T) {
	tbl, _ := tables.Get("vms")
	col, ok := tbl.Column("storage")
	if !ok || col.LowerBoundColumn != "storageUncounted" {
		t.Fatalf("storage column %+v", col)
	}
	for _, want := range []string{"Cloud-init", "container disk", "Not known", "has 0"} {
		if !strings.Contains(col.Help, want) {
			t.Errorf("help %q does not say %q", col.Help, want)
		}
	}
	if _, ok := tbl.Column("storageUncounted"); !ok {
		t.Error("the table has no storageUncounted column")
	}
}

// The dial's note used to say the table's Provisioned storage counts a container image's disk too. It does not:
// a container image has no size VirtLens can read.
func TestTheStorageDialNoteDoesNotSayTheTableCountsAContainerImage(t *testing.T) {
	vm := vmWithVolumes(`{"name":"root","persistentVolumeClaim":{"claimName":"web-root"}},{"name":"os","containerDisk":{"image":"quay.io/x/y"}}`)
	sample := pageSample(map[string]json.RawMessage{
		"m16-pvc-used": fakeprom.Vector([]string{"namespace", "prod", "persistentvolumeclaim", "web-root", "5368709120"}),
	})
	s := pageSnap(t, pageVMI, sample, map[string][]string{snapshot.ResVMs: {vm}})
	d, _ := tables.VMDialsOf(s, "prod", "web")
	if !strings.Contains(d.Storage.Note, "leaves out") {
		t.Errorf("note %q must say the page's total leaves the container image out", d.Storage.Note)
	}
}

func TestAVMWithoutAReadableSpecHasProvisionedStorageNotKnownNotZero(t *testing.T) {
	vm := `{"metadata":{"name":"web","namespace":"prod"},"status":{"printableStatus":"Stopped"}}`
	s := pageSnap(t, "", nil, map[string][]string{snapshot.ResVMs: {vm}})
	if got := cellsOf(t, "vms", s)["prod/web"]["storage"]; got != nil {
		t.Errorf("storage %v: a VM whose volumes cannot be read has not-known storage, never 0", got)
	}
}

func TestADataVolumeIsSizedByItsTemplate(t *testing.T) {
	vm := vmWithVolumes(`{"name":"root","dataVolume":{"name":"web-root"}}`)
	vm = strings.Replace(vm, `"spec":{"runStrategy":"Always",`, `"spec":{"runStrategy":"Always","dataVolumeTemplates":[{"metadata":{"name":"web-root"},"spec":{"storage":{"resources":{"requests":{"storage":"10Gi"}}}}}],`, 1)
	s := pageSnap(t, "", nil, map[string][]string{snapshot.ResVMs: {vm}})
	c := cellsOf(t, "vms", s)["prod/web"]
	if c["storage"] != int64(10*gib) || c["storageUncounted"] != nil {
		t.Errorf("storage %v, uncounted %v, want exactly 10 GiB", c["storage"], c["storageUncounted"])
	}
}
