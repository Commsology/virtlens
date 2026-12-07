package export

import (
	"fmt"
	"sort"
	"strings"

	"github.com/xuri/excelize/v2"

	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

type line struct {
	item  string
	value any
	note  string
}

func writeSummary(f *excelize.File, st styles, snap *snapshot.Snapshot, c tables.ClusterInfo, info Info, issues int) error {
	var ls []line
	text := func(item, v string) { ls = append(ls, line{item: item, value: textCell(st, v)}) }
	infraNote, cvNote := notKnown(snap, snapshot.ResInfrastructures), notKnown(snap, snapshot.ResClusterVersions)
	withNote := func(item, v, note string) {
		l := line{item: item, value: textCell(st, v)}
		if v == "" || note != "" {
			l.note = note
		}
		ls = append(ls, l)
	}
	nameNote := ""
	if infraNote != "" {
		nameNote = "Taken from the console address or the sign-in name. " + infraNote
	}
	withNote("Cluster", c.Name, nameNote)
	withNote("Cluster UID", c.UID, cvNote)
	withNote("API URL", c.APIURL, infraNote)
	withNote("Platform", c.Platform, infraNote)
	withNote("OpenShift version", c.OpenShiftVersion, cvNote)
	text("Virtualization version", c.VirtualizationVersion)
	ls = append(ls, nodeCount(st, snap))
	ls = append(ls, vmLines(st, snap)...)
	ls = append(ls, ratioLines(st, snap)...)
	ls = append(ls, line{item: "Exported at (UTC)", value: excelize.Cell{StyleID: st.date, Value: info.At.UTC()}})
	text("VirtLens version", info.Version)
	text("Exported by", info.User)
	scope, namespaces, refused := scopeOf(snap)
	text("Scope", scope)
	text("Namespaces", namespaces)
	text("Refused kinds", refused)
	ls = append(ls, line{item: "Issues", value: excelize.Cell{StyleID: st.integer, Value: int64(issues)}, note: issuesNote(issues)})

	rows := [][]any{{cellOf(st.header, "Item"), cellOf(st.header, "Value"), cellOf(st.header, "Note")}}
	for _, l := range ls {
		rows = append(rows, []any{cellOf(st.text, l.item), l.value, textCell(st, l.note)})
	}
	return writeRows(f, summarySheet, rows, []float64{40, 36, 80})
}

func issuesNote(n int) string {
	if n == 0 {
		return ""
	}
	return "Something could not be read, so this export is not complete. See the Issues sheet."
}

func textCell(st styles, v string) any {
	if v == "" {
		return nil
	}
	return excelize.Cell{StyleID: st.text, Value: tables.Neutralise(v)}
}

func scopeOf(snap *snapshot.Snapshot) (scope, namespaces, refused string) {
	if snap == nil || snap.Scope.FullRead {
		return "Full", "", ""
	}
	scope = "Limited"
	namespaces = strings.Join(snap.Scope.Namespaces, ", ")
	seen := map[string]bool{}
	var kinds []string
	for _, r := range snap.Scope.Refusals {
		if !seen[r.Resource] {
			seen[r.Resource] = true
			kinds = append(kinds, r.Resource)
		}
	}
	sort.Strings(kinds)
	return scope, namespaces, strings.Join(kinds, ", ")
}

// notKnown says why a kind's object is not in the snapshot, as a Note, or "" when it is.
func notKnown(snap *snapshot.Snapshot, id string) string {
	if len(snap.Of(id)) > 0 {
		return ""
	}
	return "Not known: " + absence(snap, id) + "."
}

func absence(snap *snapshot.Snapshot, id string) string {
	switch {
	case snap.IsMissing(id):
		return "the cluster does not serve " + id
	case snap.Refused(id):
		return snap.NotListedBecause(id, "your rights do not allow listing "+id)
	}
	return "the cluster returned no such object (" + id + ")"
}

// summaryIssues are the Summary rows that cannot be filled in, one issue each, so
// the count on the Summary and the Issues sheet agree.
func summaryIssues(snap *snapshot.Snapshot) []issue {
	var out []issue
	for _, id := range []string{snapshot.ResInfrastructures, snapshot.ResClusterVersions} {
		if len(snap.Of(id)) == 0 {
			out = append(out, issue{"Summary: " + id, "Not known", absence(snap, id) + ", so the Summary rows that come from it are empty."})
		}
	}
	t, _ := tables.Get("nodes")
	if s := t.State(snap); s.Kind == tables.StateRefused || s.Kind == tables.StateNotInstalled {
		out = append(out, issue{"Summary: nodes and overcommit ratios", "Not known", "The nodes could not be read, so the node count and the CPU and memory overcommit are empty. " + s.Message})
	}
	return out
}

// nodeCount is the number of nodes, or not known when the nodes could not be read.
func nodeCount(st styles, snap *snapshot.Snapshot) line {
	t, _ := tables.Get("nodes")
	if s := t.State(snap); s.Kind == tables.StateRefused || s.Kind == tables.StateNotInstalled {
		return line{item: "Nodes", note: "Not known. " + s.Message}
	}
	return line{item: "Nodes", value: excelize.Cell{StyleID: st.integer, Value: int64(len(t.Select(snap, tables.Query{})))}}
}

// vmLines are the VM total, the total by status and the sums of vCPUs, memory and
// provisioned storage. A VM whose value is not known is left out of that sum and
// counted in the note, so a sum never reads as complete when it is not.
func vmLines(st styles, snap *snapshot.Snapshot) []line {
	t, _ := tables.Get("vms")
	if s := t.State(snap); s.Kind == tables.StateRefused || s.Kind == tables.StateNotInstalled {
		note := "Not known. " + s.Message
		return []line{{item: "VMs", note: note}, {item: "vCPUs (all VMs)", note: note},
			{item: "Memory (all VMs, bytes)", note: note}, {item: "Provisioned storage (all VMs, bytes)", note: note}}
	}
	rows := t.Select(snap, tables.Query{})
	byStatus := map[string]int64{}
	for _, r := range rows {
		if s, ok := r.Cells["status"].(string); ok {
			byStatus[s]++
		}
	}
	out := []line{{item: "VMs", value: excelize.Cell{StyleID: st.integer, Value: int64(len(rows))}}}
	var statuses []string
	for s := range byStatus {
		statuses = append(statuses, s)
	}
	sort.Strings(statuses)
	for _, s := range statuses {
		out = append(out, line{item: "VMs: " + s, value: excelize.Cell{StyleID: st.integer, Value: byStatus[s]}})
	}
	for _, sum := range []struct{ item, key string }{
		{"vCPUs (all VMs)", "vcpus"}, {"Memory (all VMs, bytes)", "memory"}, {"Provisioned storage (all VMs, bytes)", "storage"},
	} {
		var total int64
		unknown, known, leftOut := 0, 0, 0
		for _, r := range rows {
			if v, ok := r.Cells[sum.key].(int64); ok {
				total += v
				known++
				if sum.key == "storage" && r.Cells["storageUncounted"] == "Yes" {
					leftOut++
				}
			} else {
				unknown++
			}
		}
		l := line{item: sum.item}
		if known > 0 {
			l.value = excelize.Cell{StyleID: st.integer, Value: total}
		}
		var notes []string
		if unknown > 0 {
			notes = append(notes, fmt.Sprintf("%d of %d VMs have no known value and are not counted.", unknown, len(rows)))
		}
		if leftOut > 0 {
			notes = append(notes, fmt.Sprintf("%d VMs also have disks of a kind with no readable size (container disk, host disk), which are not in this sum.", leftOut))
		}
		l.note = strings.Join(notes, " ")
		out = append(out, l)
	}
	return out
}

// ratioLines are the cluster's overcommit: vCPUs given to VMs over the nodes' CPU
// capacity, and memory given over memory capacity, from the nodes where both are known.
func ratioLines(st styles, snap *snapshot.Snapshot) []line {
	t, _ := tables.Get("nodes")
	rows := t.Select(snap, tables.Query{})
	ratio := func(item, used, capacity string, capScale float64) line {
		var u, c float64
		skipped := 0
		for _, r := range rows {
			uv, ok1 := r.Cells[used].(int64)
			cv, ok2 := r.Cells[capacity].(int64)
			if !ok1 || !ok2 {
				skipped++
				continue
			}
			u += float64(uv)
			c += float64(cv) / capScale
		}
		l := line{item: item}
		if st := t.State(snap); st.Kind == tables.StateRefused || st.Kind == tables.StateNotInstalled {
			l.note = "Not known. " + st.Message
			return l
		}
		if c > 0 {
			l.value = excelize.Cell{StyleID: st.ratio, Value: u / c}
		}
		if skipped > 0 {
			l.note = fmt.Sprintf("%d of %d nodes have no known value and are not counted.", skipped, len(rows))
		}
		return l
	}
	return []line{
		ratio("CPU overcommit (ratio)", "vcpuAllocated", "cpuCapacity", 1000),
		ratio("Memory overcommit (ratio)", "memAllocated", "memCapacity", 1),
	}
}
