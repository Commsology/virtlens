package metrics_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/metrics/fakeprom"
)

func fsLabels(ns, vm, disk, mount, typ, v string) []string {
	return []string{"namespace", ns, "name", vm, "disk_name", disk, "mount_point", mount, "file_system_type", typ, v}
}

func fsSample() *metrics.Sample {
	return metrics.FromRecorded(map[string]json.RawMessage{
		"vmi-info":         fakeprom.Vector([]string{"namespace", "app", "2"}),
		"node-cpu-present": fakeprom.Vector([]string{"3"}),
		"m10-fs-capacity": fakeprom.Vector(
			fsLabels("app", "web", "vda1", "/", "xfs", "10000"),
			fsLabels("app", "web", "vdb", "/data", "ext4", "50000"),
			fsLabels("app", "other", "vda1", "/", "xfs", "7"),
			fsLabels("elsewhere", "web", "vda1", "/", "xfs", "999999")),
		"m10-fs-used": fakeprom.Vector(
			fsLabels("app", "web", "vda1", "/", "xfs", "4000")),
	}, time.Unix(1700000000, 0))
}

func TestFileSystemsOfOneVMAreJoinedOnTheirLabelsAndAMissingUsedIsNotZero(t *testing.T) {
	got := fsSample().FileSystems("app", "web")
	if len(got) != 2 {
		t.Fatalf("want 2 file systems, got %+v", got)
	}
	if got[0].MountPoint != "/" || got[1].MountPoint != "/data" {
		t.Errorf("order = %q, %q, want mount point order", got[0].MountPoint, got[1].MountPoint)
	}
	root, data := got[0], got[1]
	if len(got) != 2 {
		t.Errorf("a VM of the same name in another namespace leaked in: %+v", got)
	}
	if root.Disk != "vda1" || root.Type != "xfs" || root.Capacity == nil || *root.Capacity != 10000 || root.Used == nil || *root.Used != 4000 {
		t.Errorf("root = %+v", root)
	}
	if data.Capacity == nil || *data.Capacity != 50000 || data.Used != nil {
		t.Errorf("data has capacity %v and used %v; its used series is missing, so used must be not known", data.Capacity, data.Used)
	}
}

func TestAVMWithNoFileSystemSeriesHasNoneAndANilSampleHasNone(t *testing.T) {
	if got := fsSample().FileSystems("app", "ghost"); len(got) != 0 {
		t.Errorf("got %+v", got)
	}
	var nilSample *metrics.Sample
	if got := nilSample.FileSystems("app", "web"); len(got) != 0 {
		t.Errorf("a nil sample gave %+v", got)
	}
	if got := metrics.NewUnreachable("down").FileSystems("app", "web"); len(got) != 0 {
		t.Errorf("an unreachable sample gave %+v", got)
	}
}

func TestTheFileSystemQueriesAreFixedTemplates(t *testing.T) {
	sel, err := metrics.NewSelector("app")
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]metrics.Query{}
	for _, q := range metrics.Templates(sel) {
		found[q.ID] = q
	}
	for id, metric := range map[string]string{"m10-fs-capacity": "kubevirt_vmi_filesystem_capacity_bytes", "m10-fs-used": "kubevirt_vmi_filesystem_used_bytes"} {
		q, ok := found[id]
		if !ok {
			t.Errorf("no query %s", id)
			continue
		}
		if !strings.Contains(q.PromQL, metric+`{namespace="app"}`) || q.ClusterOnly {
			t.Errorf("%s = %q (cluster only %v)", id, q.PromQL, q.ClusterOnly)
		}
		if strings.Join(q.By, ",") != "namespace,name,disk_name,mount_point,file_system_type" {
			t.Errorf("%s is keyed by %v", id, q.By)
		}
	}
}
