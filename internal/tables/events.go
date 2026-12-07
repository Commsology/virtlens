package tables

import (
	"sort"
	"strings"
	"time"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// eventsTable is "events" in data-model.md: the events about VMs, instances,
// live migrations, DataVolumes, PVCs and launcher pods in the last 24 hours.
func eventsTable() Table {
	return Table{
		ID:    "events",
		Title: "Events",
		About: "One row per event the cluster holds about a VM, an instance, a live migration, a DataVolume, a PVC or a virt-launcher pod, from the last 24 hours. It shows what the cluster reported about those objects.",
		Columns: []Column{
			{Key: "time", Label: "Time", Type: TypeTime, Default: true, Filter: FilterNone, Sort: true,
				Help:    "When the event last happened. The cluster keeps an event for about an hour; VirtLens shows the last 24 hours it could read.",
				Source:  "The first valid time among series.lastObservedTime, lastTimestamp, eventTime, firstTimestamp and metadata.creationTimestamp of the event.",
				Unknown: "Not known when none of them is a valid time. The event is then listed after the others."},
			{Key: "type", Label: "Type", Type: TypeBadge, Default: true, Filter: FilterEnum, Sort: true, Help: "Normal or Warning.",
				Source:  "type of the event.",
				Unknown: "Not known when the event has no type."},
			{Key: "reason", Label: "Reason", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "A short machine word for why the event happened.",
				Source:  "reason of the event.",
				Unknown: "Not known when the event has no reason."},
			{Key: "kind", Label: "Object kind", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "VirtualMachine, VirtualMachineInstance, VirtualMachineInstanceMigration, DataVolume, PersistentVolumeClaim, or Pod (a virt-launcher pod).",
				Source:  "involvedObject.kind of the event.",
				Unknown: "Never. Only events about the kinds listed in the Help text are shown."},
			{Key: "object", Search: SearchText, Label: "Object", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The name of the object the event is about.",
				Source:  "involvedObject.name of the event.",
				Unknown: "Not known when the event names no object."},
			{Key: "namespace", Search: SearchText, Label: "Namespace", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "The namespace of the event.",
				Source:  "metadata.namespace of the event.",
				Unknown: "Not known when the event is not in a namespace."},
			{Key: "vm", Label: "VM", Type: TypeLink, Default: true, Filter: FilterText, Sort: true, LinkTable: "vms", LinkColumn: "name",
				Help:    "The VM the event is about. For a launcher pod it is read from the pod's name; for a migration, from the migration. Empty for a DataVolume or PVC.",
				Source:  "Kind VirtualMachine or VirtualMachineInstance: involvedObject.name. Kind Pod: the VM name cut from the launcher pod's name virt-launcher-<VM>-<suffix>. Kind VirtualMachineInstanceMigration: spec.vmiName of the migration of that name in the same namespace.",
				Unknown: "Always not known for a DataVolume and a PVC. Not known when a launcher pod's name cannot be cut, or when the migration is not found."},
			{Key: "message", Label: "Message", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "What the cluster said. IP and MAC addresses in it are replaced with [address].",
				Source:  "message of the event, with IP and MAC addresses replaced by [address].",
				Unknown: "Not known when the event has no message."},
			{Key: "count", Label: "Count", Type: TypeInt, Default: true, Filter: FilterRange, Sort: true,
				Help:    "How many times the event happened, when the cluster counted.",
				Source:  "count of the event; if it is missing, series.count.",
				Unknown: "Not known when the cluster did not count the event."},
			{Key: "source", Label: "Source", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The component that raised the event, and the node it ran on when the event names one.",
				Source:  "source.component of the event, followed by source.host in brackets when there is one; source.host alone when there is no component.",
				Unknown: "Not known when the event has neither."},
		},
		Needs: snapshot.ResEvents,
		Rows:  eventRows,
	}
}

// launcherVM is the VM a virt-launcher pod runs, from the pod's name:
// virt-launcher-<VM>-<five characters>.
func launcherVM(pod string) Cell {
	rest, ok := strings.CutPrefix(pod, "virt-launcher-")
	if !ok {
		return nil
	}
	i := strings.LastIndex(rest, "-")
	if i <= 0 {
		return nil
	}
	return rest[:i]
}

func eventRows(s *snapshot.Snapshot) []Row {
	if s == nil {
		return nil
	}
	vmOfMigration := map[string]string{}
	for _, m := range s.Of(snapshot.ResVMIMs) {
		vmOfMigration[m.Str("metadata", "namespace")+"/"+m.Str("metadata", "name")] = m.Str("spec", "vmiName")
	}
	type rec struct {
		row Row
		at  time.Time
		ok  bool
	}
	var recs []rec
	for _, e := range s.Of(snapshot.ResEvents) {
		if !snapshot.EventShown(e) {
			continue
		}
		at, ok := snapshot.EventTime(e)
		if ok && !s.TakenAt.IsZero() && at.Before(s.TakenAt.Add(-snapshot.EventWindow)) {
			continue
		}
		ns, name := e.Str("metadata", "namespace"), e.Str("metadata", "name")
		kind, obj := e.Str("involvedObject", "kind"), e.Str("involvedObject", "name")
		c := map[string]Cell{
			"type": nilIfEmpty(e.Str("type")), "reason": nilIfEmpty(e.Str("reason")), "kind": kind, "object": nilIfEmpty(obj),
			"namespace": nilIfEmpty(ns), "message": messageCell(e.Str("message")), "time": nil, "vm": nil, "count": nil,
		}
		if ok {
			c["time"] = at.UTC().Format(time.RFC3339)
		}
		switch kind {
		case "VirtualMachine", "VirtualMachineInstance":
			c["vm"] = nilIfEmpty(obj)
		case "Pod":
			c["vm"] = launcherVM(obj)
		case "VirtualMachineInstanceMigration":
			c["vm"] = nilIfEmpty(vmOfMigration[ns+"/"+obj])
		}
		if n, has := e.Int("count"); has {
			c["count"] = n
		} else if n, has := e.Int("series", "count"); has {
			c["count"] = n
		}
		c["source"] = eventSource(e)
		recs = append(recs, rec{Row{ID: ns + "/" + name, Cells: c}, at, ok})
	}
	sort.SliceStable(recs, func(i, j int) bool {
		a, b := recs[i], recs[j]
		switch {
		case a.ok != b.ok:
			return a.ok
		case !a.at.Equal(b.at):
			return a.at.After(b.at)
		}
		return a.row.ID < b.row.ID
	})
	rows := make([]Row, len(recs))
	for i, r := range recs {
		rows[i] = r.row
	}
	return rows
}

// eventSource is the component, with the node in brackets when the event names one.
func eventSource(e snapshot.Object) Cell {
	comp, host := e.Str("source", "component"), e.Str("source", "host")
	switch {
	case comp != "" && host != "":
		return comp + " (" + host + ")"
	case comp != "":
		return comp
	}
	return nilIfEmpty(host)
}
