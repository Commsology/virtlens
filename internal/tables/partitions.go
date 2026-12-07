package tables

import (
	"strings"

	"github.com/neil1taylor/virtlens/internal/guest"
	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

const (
	sourceAgent   = "Guest agent"
	sourceMetrics = "Metrics"
)

// NoSizeNote is the note on a file system whose size is not known.
const NoSizeNote = "No size from the guest agent: it reports 0 when it cannot read one, which is not a size of 0."

// partitionsTable is "partitions" in data-model.md: one row per file system the
// guest agent lists for a running VM, from the agent's own list (the user's
// reading of virtualmachineinstances/filesystemlist, kept on the snapshot's Guest)
// and, where that was refused or failed, from the metrics. A VM with no file
// systems to show is one row with a note that says why, never nothing.
func partitionsTable() Table {
	return Table{
		ID:      "partitions",
		Title:   "Guest file systems",
		About:   "One row per file system that the guest agent lists for a running VM. A VM with no file system to show gets one row whose note says why.",
		RVSheet: "vPartition",
		Columns: []Column{
			{Key: "vm", Label: "VM", RVToolsName: "VM", Type: TypeLink, Default: true, Filter: FilterText, Sort: true, LinkTable: "vms", LinkColumn: "name",
				Help:    "The VM the file system is in. Opens the VM's page.",
				Source:  "VirtualMachine metadata.name.",
				Unknown: "Never. Every VM has a name."},
			{Key: "namespace", Label: "Namespace", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "The namespace the VM is in.",
				Source:  "VirtualMachine metadata.namespace.",
				Unknown: "Never. Every VM is in a namespace."},
			{Key: "mountPoint", Label: "Mount point", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "Where the guest mounts the file system: a path on Linux, a drive letter on Windows.",
				Source:  "The guest agent's file system list for the VM (the user's own read of the instance's filesystemlist), mount point field. When that list was refused, failed, is still loading or was not asked for, the `mount_point` label of the Prometheus series behind templates `m10-fs-capacity` and `m10-fs-used`. The metrics are not used when the VM is not running or its guest agent is not connected: the table then has one note row and no figures.",
				Unknown: "On a note row, which has no file system, or when the source gives no mount point."},
			{Key: "fsType", Label: "Type", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "The file system type the guest reports, such as xfs, ext4 or NTFS.",
				Source:  "The file system type in the guest agent's list; when that list was refused, failed, is still loading or was not asked for, the `file_system_type` label of Prometheus templates m10-fs-capacity and m10-fs-used.",
				Unknown: "On a note row, or when the source gives no type."},
			{Key: "diskName", Label: "Disk", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The guest's name for the disk the file system is on (vda1, sda2, C:). It is the guest's own name, not the VM's disk name.",
				Source:  "The guest's disk name in the guest agent's list; when that list was refused, failed, is still loading or was not asked for, the `disk_name` label of Prometheus templates m10-fs-capacity and m10-fs-used.",
				Unknown: "On a note row, or when the source gives no disk name."},
			{Key: "capacity", Label: "Capacity", Type: TypeBytes, Unit: "bytes", Default: true, Filter: FilterRange, Sort: true,
				Help:    "The file system's size as the guest agent reports it. Not known when the agent gave none, which is not a size of 0.",
				Source:  "The total size in the guest agent's list; when that list was refused, failed, is still loading or was not asked for, Prometheus template `m10-fs-capacity` (`kubevirt_vmi_filesystem_capacity_bytes`).",
				Unknown: "On a note row, or when the agent or the metrics gave no size. It is never shown as 0."},
			{Key: "used", Label: "Used", Type: TypeBytes, Unit: "bytes", Default: true, Filter: FilterRange, Sort: true,
				Help:    "Bytes in use inside the guest. Not known when the agent or the metrics gave none.",
				Source:  "The used size in the guest agent's list; when that list was refused, failed, is still loading or was not asked for, Prometheus template `m10-fs-used` (`kubevirt_vmi_filesystem_used_bytes`).",
				Unknown: "On a note row, or when the agent or the metrics gave no figure."},
			{Key: "free", Label: "Free", Type: TypeBytes, Unit: "bytes", Filter: FilterRange, Sort: true,
				Help:    "Capacity minus used. Not known when either is not known, or when used is greater than the capacity.",
				Source:  "Worked out: Capacity minus Used.",
				Unknown: "When Capacity or Used is not known, when Capacity is 0, or when Used is greater than Capacity."},
			{Key: "freePct", Label: "Free %", Type: TypeRatio, Unit: "%", Default: true, Filter: FilterRange, Sort: true,
				Help:    "Free space as a share of the capacity.",
				Source:  "Worked out: Free divided by Capacity, as a percent rounded to a hundredth.",
				Unknown: "When Free is not known."},
			{Key: "source", Label: "Source", Type: TypeBadge, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "Guest agent: the file system list the agent gave the cluster, read with your own rights. Metrics: the figures virt-handler publishes to Prometheus, used when your rights do not allow the list or it could not be read; they are as old as the last scrape.",
				Source:  "Set by VirtLens: Guest agent when the figures come from the agent's list, Metrics when they come from Prometheus.",
				Unknown: "On a note row, which has no file system."},
			{Key: "note", Label: "Note", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "Why a figure is missing or comes from the metrics: the VM is not running, its guest agent is not connected, your rights do not allow the read, or the read failed.",
				Source:  "A sentence that VirtLens writes; it is not read from the cluster. It says why a figure is missing or why the figures come from the metrics.",
				Unknown: "When the figures come from the guest agent's list. No note is needed then."},
		},
		Needs: snapshot.ResVMs,
		Rows:  partitionRows,
	}
}

// uniqueIDs keeps a row's id stable and unique: the mount point names a file
// system, and where a guest lists one twice the second takes its disk's name too.
func uniqueIDs(rows []Row) []Row {
	seen := map[string]bool{}
	for i, r := range rows {
		if seen[r.ID] {
			rows[i].ID = r.ID + "/" + str(r.Cells["diskName"])
		}
		seen[r.ID] = true
	}
	return rows
}

func partitionRows(s *snapshot.Snapshot) []Row {
	if s == nil {
		return nil
	}
	var rows []Row
	for _, vm := range sortedVMs(s) {
		ns, name := vm.Str("metadata", "namespace"), vm.Str("metadata", "name")
		rows = append(rows, VMPartitions(s, ns, name)...)
	}
	return rows
}

// Guest states of a VM whose guest agent cannot be asked.
const (
	GuestNotRunning   = "not_running"
	GuestNotConnected = "not_connected"
)

// GuestUnreadable says why a VM's guest agent cannot be asked: its state
// (GuestNotRunning or GuestNotConnected) and a sentence. Both are "" when it can.
func GuestUnreadable(s *snapshot.Snapshot, ns, name string) (state, reason string) {
	vmi := s.VMI(ns, name)
	switch {
	case vmi == nil:
		return GuestNotRunning, "VM not running: the guest agent reports only while the VM runs."
	case vmAgent(vmi) != "Connected":
		return GuestNotConnected, "Guest agent not connected: it lists file systems only once it is connected."
	}
	return "", ""
}

// VMPartitions are the rows of the partitions table for one VM, built as the
// table builds them.
func VMPartitions(s *snapshot.Snapshot, ns, name string) []Row {
	return uniqueIDs(vmPartitions(s, ns, name))
}

func vmPartitions(s *snapshot.Snapshot, ns, name string) []Row {
	if _, reason := GuestUnreadable(s, ns, name); reason != "" {
		return []Row{partitionNote(ns, name, reason)}
	}
	var read *guest.Read[[]guest.FileSystem]
	if g := s.Guest.Of(ns, name); g != nil {
		read = g.FileSystems
	}
	var why string
	switch {
	case read != nil && read.State == guest.OK:
		if len(read.Value) == 0 {
			return []Row{partitionNote(ns, name, "The guest agent listed no file systems.")}
		}
		var rows []Row
		for _, f := range read.Value {
			rows = append(rows, partitionRow(ns, name, f.MountPoint, f.Disk, f.Type, f.Total, f.Used, sourceAgent, ""))
		}
		return rows
	case read != nil:
		why = "Guest agent not read: " + read.Reason + "."
	case s.Guest != nil && s.Guest.Loading:
		why = "The guest agents are being read; try again in a moment."
	default:
		why = "The guest agent was not read for this view."
	}
	fss := s.Metrics.FileSystems(ns, name)
	if len(fss) == 0 {
		return []Row{partitionNote(ns, name, why+" "+noMetricFigures(s.Metrics))}
	}
	var rows []Row
	for _, f := range fss {
		rows = append(rows, partitionRow(ns, name, f.MountPoint, f.Disk, f.Type, f.Capacity, f.Used, sourceMetrics, why+" Figures are from metrics. Logged-in users and the operating system are not in the metrics."))
	}
	return rows
}

// noMetricFigures says why the metrics gave no file systems for a VM: the reason
// Prometheus could not be read when that is it, and only otherwise that it holds none.
func noMetricFigures(m *metrics.Sample) string {
	switch {
	case m == nil:
		return "Metrics are not read for this view."
	case m.Loading:
		return "Metrics are loading."
	case m.State == metrics.Unreachable:
		return "Prometheus could not be read: " + m.Reason
	case m.State == metrics.NoData:
		return "Prometheus has no data to show: " + m.Reason
	}
	return "There are no file system figures in the metrics for this VM."
}

func partitionNote(ns, name, note string) Row {
	return Row{ID: ns + "/" + name, Cells: map[string]Cell{
		"vm": name, "namespace": ns, "mountPoint": nil, "fsType": nil, "diskName": nil,
		"capacity": nil, "used": nil, "free": nil, "freePct": nil, "source": nil, "note": note,
	}}
}

func partitionRow(ns, name, mount, disk, typ string, total, used *int64, source, note string) Row {
	// The guest agent, and the metrics built from it, report 0 for a size it could
	// not read; a size of 0 is not told apart from that, so it is not known.
	if total != nil && *total == 0 {
		total, used = nil, nil
	}
	if total == nil {
		note = strings.TrimSpace(note + " " + NoSizeNote)
	}
	cells := map[string]Cell{
		"vm": name, "namespace": ns, "mountPoint": nilIfEmpty(mount), "fsType": nilIfEmpty(typ), "diskName": nilIfEmpty(disk),
		"capacity": nil, "used": nil, "free": nil, "freePct": nil, "source": source, "note": nilIfEmpty(note),
	}
	if total != nil {
		cells["capacity"] = *total
	}
	if used != nil {
		cells["used"] = *used
	}
	if total != nil && used != nil && *total > 0 && *used <= *total {
		free := *total - *used
		cells["free"] = free
		cells["freePct"] = (free*10000 + *total/2) / *total
	}
	return Row{ID: ns + "/" + name + "/" + mount, Cells: cells}
}
