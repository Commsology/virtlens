package tables_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/guest"
	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/metrics/fakeprom"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

func i64(v int64) *int64 { return &v }

func pVM(name string) string {
	return `{"metadata":{"name":"` + name + `","namespace":"team"},"spec":{"template":{"spec":{"domain":{}}}}}`
}

func pVMI(name string, agent bool) string {
	cond := ""
	if agent {
		cond = `{"type":"AgentConnected","status":"True"}`
	}
	return `{"metadata":{"name":"` + name + `","namespace":"team"},"status":{"phase":"Running","nodeName":"n1","conditions":[` + cond + `]}}`
}

func okFS(items ...guest.FileSystem) *guest.VM {
	return &guest.VM{FileSystems: &guest.Read[[]guest.FileSystem]{State: guest.OK, Value: items}}
}

func partitionSnapshot(t *testing.T, g *guest.Set, m *metrics.Sample) *snapshot.Snapshot {
	t.Helper()
	s := &snapshot.Snapshot{Scope: snapshot.Scope{FullRead: true}, Metrics: m, Guest: g, Objects: map[string][]snapshot.Object{
		idVMs:  objs(t, pVM("web"), pVM("old"), pVM("off"), pVM("locked"), pVM("nodata"), pVM("pending"), pVM("odd"), pVM("reserved")),
		idVMIs: objs(t, pVMI("web", true), pVMI("old", false), pVMI("locked", true), pVMI("nodata", true), pVMI("pending", true), pVMI("odd", true), pVMI("reserved", true)),
	}}
	return s
}

func fsMetrics() *metrics.Sample {
	l := func(vm, disk, mount, typ, v string) []string {
		return []string{"namespace", "team", "name", vm, "disk_name", disk, "mount_point", mount, "file_system_type", typ, v}
	}
	return metrics.FromRecorded(map[string]json.RawMessage{
		"m10-fs-capacity": fakeprom.Vector(l("locked", "vda1", "/", "xfs", "8000"), l("pending", "vda1", "/", "ext4", "2000"),
			l("reserved", "vol1", "System Reserved", "NTFS", "0"), l("reserved", "vol2", "C:\\", "NTFS", "5000")),
		"m10-fs-used": fakeprom.Vector(l("locked", "vda1", "/", "xfs", "2000"),
			l("reserved", "vol1", "System Reserved", "NTFS", "0"), l("reserved", "vol2", "C:\\", "NTFS", "1000")),
	}, time.Unix(1700000000, 0))
}

func partitionRows(t *testing.T, g *guest.Set, m *metrics.Sample) map[string]map[string]tables.Cell {
	t.Helper()
	return cellsOfTable(t, "partitions", partitionSnapshot(t, g, m))
}

func basicSet() *guest.Set {
	return &guest.Set{VMs: map[string]*guest.VM{
		"team/web": okFS(
			guest.FileSystem{Disk: "vda1", MountPoint: "/", Type: "xfs", Total: i64(10000), Used: i64(4000)},
			guest.FileSystem{Disk: "vdb", MountPoint: "/data", Type: "ext4", Total: i64(50000), Used: i64(5000)},
			guest.FileSystem{Disk: "sr0", MountPoint: "/media", Type: "iso9660"}),
		"team/locked": {FileSystems: &guest.Read[[]guest.FileSystem]{State: guest.Refused, Reason: "your rights do not allow reading virtualmachineinstances/filesystemlist (subresources.kubevirt.io, verb get)"}},
		"team/nodata": {FileSystems: &guest.Read[[]guest.FileSystem]{State: guest.Refused, Reason: "your rights do not allow reading virtualmachineinstances/filesystemlist (subresources.kubevirt.io, verb get)"}},
		"team/odd":    okFS(guest.FileSystem{Disk: "vda1", MountPoint: "/", Type: "xfs", Total: i64(100), Used: i64(150)}),
	}}
}

func TestAFileSystemFromTheGuestAgentIsARowWithItsSizesAndFreeSpace(t *testing.T) {
	rows := partitionRows(t, basicSet(), fsMetrics())
	want(t, "root", rows["team/web//"], map[string]tables.Cell{"vm": "web", "namespace": "team", "mountPoint": "/", "fsType": "xfs", "diskName": "vda1",
		"capacity": int64(10000), "used": int64(4000), "free": int64(6000), "freePct": int64(6000), "source": "Guest agent", "note": nil})
	want(t, "data", rows["team/web//data"], map[string]tables.Cell{"capacity": int64(50000), "used": int64(5000), "free": int64(45000), "freePct": int64(9000)})
}

func TestASizeTheAgentDidNotGiveIsNotKnownNotZero(t *testing.T) {
	row := partitionRows(t, basicSet(), fsMetrics())["team/web//media"]
	for _, k := range []string{"capacity", "used", "free", "freePct"} {
		if row[k] != nil {
			t.Errorf("%s = %#v, want not known", k, row[k])
		}
	}
	if row["fsType"] != "iso9660" {
		t.Errorf("fsType = %#v", row["fsType"])
	}
}

func TestUsedAboveCapacityLeavesFreeSpaceNotKnown(t *testing.T) {
	row := partitionRows(t, basicSet(), fsMetrics())["team/odd//"]
	if row["used"] != int64(150) || row["free"] != nil || row["freePct"] != nil {
		t.Errorf("row = %v; free must not be negative or zero when used exceeds the capacity", row)
	}
}

func noteOf(row map[string]tables.Cell) string { s, _ := row["note"].(string); return s }

func TestAnAgentThatIsNotConnectedIsOneRowWithANoteNotAnEmptyTable(t *testing.T) {
	rows := partitionRows(t, basicSet(), fsMetrics())
	row, ok := rows["team/old"]
	if !ok {
		t.Fatal("no row for a VM whose agent is not connected")
	}
	if !strings.Contains(noteOf(row), "Guest agent not connected") {
		t.Errorf("note = %q", noteOf(row))
	}
	for _, k := range []string{"mountPoint", "fsType", "diskName", "capacity", "used", "free", "freePct", "source"} {
		if row[k] != nil {
			t.Errorf("%s = %#v on a note row, want not known", k, row[k])
		}
	}
	if row["vm"] != "old" || row["namespace"] != "team" {
		t.Errorf("a note row names its VM: %v", row)
	}
}

func TestAStoppedVMIsOneRowThatSaysItIsNotRunning(t *testing.T) {
	row := partitionRows(t, basicSet(), fsMetrics())["team/off"]
	if !strings.Contains(noteOf(row), "VM not running") {
		t.Errorf("note = %q", noteOf(row))
	}
}

func TestARefusedSubresourceFallsBackToMetricsAndSaysSo(t *testing.T) {
	rows := partitionRows(t, basicSet(), fsMetrics())
	row, ok := rows["team/locked//"]
	if !ok {
		t.Fatalf("no metric row for locked: %v", keysOf(rows))
	}
	want(t, "locked", row, map[string]tables.Cell{"source": "Metrics", "capacity": int64(8000), "used": int64(2000), "free": int64(6000), "freePct": int64(7500), "fsType": "xfs", "diskName": "vda1"})
	for _, w := range []string{"your rights do not allow reading virtualmachineinstances/filesystemlist", "from metrics"} {
		if !strings.Contains(noteOf(row), w) {
			t.Errorf("note %q lacks %q", noteOf(row), w)
		}
	}
}

func TestARefusedSubresourceWithNoMetricsIsOneNoteRowThatSaysBothAreMissing(t *testing.T) {
	row := partitionRows(t, basicSet(), fsMetrics())["team/nodata"]
	n := noteOf(row)
	if !strings.Contains(n, "your rights do not allow") || !strings.Contains(n, "no file system figures in the metrics") {
		t.Errorf("note = %q", n)
	}
	if row["capacity"] != nil || row["mountPoint"] != nil {
		t.Errorf("row = %v", row)
	}
}

func TestAMetricFallbackWithNoUsedSeriesLeavesUsedNotKnown(t *testing.T) {
	rows := partitionRows(t, nil, fsMetrics())
	row := rows["team/pending//"]
	if row["capacity"] != int64(2000) || row["used"] != nil || row["free"] != nil || row["freePct"] != nil || row["source"] != "Metrics" {
		t.Errorf("row = %v", row)
	}
	if !strings.Contains(noteOf(row), "not read") {
		t.Errorf("a view with no guest read says so; note = %q", noteOf(row))
	}
}

func TestWithNeitherAGuestReadNorMetricsAConnectedVMIsOneNoteRow(t *testing.T) {
	row := partitionRows(t, nil, nil)["team/web"]
	if !strings.Contains(noteOf(row), "not read") {
		t.Errorf("note = %q", noteOf(row))
	}
}

func TestWhileTheGuestIsBeingReadTheNoteSaysLoading(t *testing.T) {
	row := partitionRows(t, &guest.Set{Loading: true}, nil)["team/web"]
	if !strings.Contains(noteOf(row), "being read") {
		t.Errorf("note = %q", noteOf(row))
	}
}

func TestAnAgentThatAnswersNotConnectedGivesTheClustersReasonAndTheMetricFallback(t *testing.T) {
	g := &guest.Set{VMs: map[string]*guest.VM{"team/pending": {FileSystems: &guest.Read[[]guest.FileSystem]{State: guest.NotConnected, Reason: "VMI does not have guest agent connected"}}}}
	row := partitionRows(t, g, fsMetrics())["team/pending//"]
	if row["source"] != "Metrics" || !strings.Contains(noteOf(row), "VMI does not have guest agent connected") {
		t.Errorf("row = %v", row)
	}
}

func TestEveryColumnOfTheTableIsInTheRegistry(t *testing.T) {
	tbl := tableOf(t, "partitions")
	for _, k := range []string{"vm", "namespace", "mountPoint", "fsType", "diskName", "capacity", "used", "free", "freePct", "source", "note"} {
		if _, ok := tbl.Column(k); !ok {
			t.Errorf("no column %s", k)
		}
	}
	if c, _ := tbl.Column("vm"); c.LinkTable != "vms" {
		t.Errorf("vm links to %q", c.LinkTable)
	}
	if tbl.RVSheet != "vPartition" {
		t.Errorf("RVSheet = %q", tbl.RVSheet)
	}
}

func TestAGuestThatListsOneMountPointTwiceGetsTwoRowsWithDistinctIDs(t *testing.T) {
	g := &guest.Set{VMs: map[string]*guest.VM{"team/web": okFS(
		guest.FileSystem{Disk: "vda1", MountPoint: "/data", Type: "xfs", Total: i64(10), Used: i64(1)},
		guest.FileSystem{Disk: "vdb1", MountPoint: "/data", Type: "xfs", Total: i64(20), Used: i64(2)})}}
	rows := partitionRows(t, g, fsMetrics())
	if rows["team/web//data"]["diskName"] != "vda1" || rows["team/web//data/vdb1"]["diskName"] != "vdb1" {
		t.Errorf("rows %v", keysOf(rows))
	}
}

func TestAGuestAgentThatListsNoFileSystemsIsOneNoteRowNotNothing(t *testing.T) {
	g := &guest.Set{VMs: map[string]*guest.VM{"team/web": okFS()}}
	row := partitionRows(t, g, fsMetrics())["team/web"]
	if !strings.Contains(noteOf(row), "listed no file systems") {
		t.Errorf("row %v", row)
	}
}

func TestAnUnreachablePrometheusIsSaidNotHiddenAsNoFigures(t *testing.T) {
	for name, tc := range map[string]struct {
		m    *metrics.Sample
		want string
	}{
		"unreachable": {metrics.NewUnreachable("connection refused"), "Prometheus could not be read: connection refused"},
		"no data":     {metrics.NewNoData("no kubevirt_vmi_info"), "Prometheus has no data to show: no kubevirt_vmi_info"},
		"loading":     {metrics.NewLoading(), "Metrics are loading"},
		"none":        {nil, "Metrics are not read for this view"},
	} {
		row := partitionRows(t, basicSet(), tc.m)["team/nodata"]
		n := noteOf(row)
		if !strings.Contains(n, tc.want) || strings.Contains(n, "no file system figures") {
			t.Errorf("%s: note %q, want it to say %q and not that the metrics hold no figures", name, n, tc.want)
		}
	}
}

func TestMetricRowsSayTheyLeaveOutUsersAndTheOperatingSystem(t *testing.T) {
	row := partitionRows(t, basicSet(), fsMetrics())["team/locked//"]
	if !strings.Contains(noteOf(row), "Logged-in users and the operating system are not in the metrics") {
		t.Errorf("note %q", noteOf(row))
	}
}

func TestTheTableNoteSaysPrometheusCouldNotBeReadWhenItIsTheFallback(t *testing.T) {
	st := tableOf(t, "partitions").State(partitionSnapshot(t, basicSet(), metrics.NewUnreachable("down")))
	if !strings.Contains(st.Message, "Prometheus could not be read") {
		t.Errorf("state message %q", st.Message)
	}
}

func TestAZeroSizeFromTheMetricsIsNotKnownAndTheNoteSaysWhy(t *testing.T) {
	rows := partitionRows(t, nil, fsMetrics())
	row := rows["team/reserved/System Reserved"]
	for _, k := range []string{"capacity", "used", "free", "freePct"} {
		if row[k] != nil {
			t.Errorf("%s = %#v, want not known: the agent reports 0 when it cannot read a size", k, row[k])
		}
	}
	if !strings.Contains(noteOf(row), tables.NoSizeNote) {
		t.Errorf("note = %q, want it to say why the size is not known", noteOf(row))
	}
	c := rows["team/reserved/C:\\"]
	if c["capacity"] != int64(5000) || c["used"] != int64(1000) || strings.Contains(noteOf(c), tables.NoSizeNote) {
		t.Errorf("a file system with a size must keep it and carry no such note; row = %v", c)
	}
}

func TestAnAgentFileSystemWithNoSizeSaysWhyInItsNote(t *testing.T) {
	row := partitionRows(t, basicSet(), fsMetrics())["team/web//media"]
	if noteOf(row) != tables.NoSizeNote {
		t.Errorf("note = %q", noteOf(row))
	}
	if n := noteOf(partitionRows(t, basicSet(), fsMetrics())["team/web//"]); n != "" {
		t.Errorf("a file system with a size needs no note; note = %q", n)
	}
}
