package tables

import (
	"sort"
	"strings"
	"time"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// migrationsTable is "migrations" in data-model.md: one row per
// VirtualMachineInstanceMigration, with the failures of its VM counted.
func migrationsTable() Table {
	return Table{
		ID:      "migrations",
		Title:   "Live migrations",
		About:   "One row per VirtualMachineInstanceMigration, the object KubeVirt makes to move a running VM to another node. It shows how each migration went and how often the migrations of its VM fail.",
		RVSheet: "vMigration",
		Columns: []Column{
			{Key: "vm", Label: "VM", Type: TypeLink, Default: true, Filter: FilterText, Sort: true, LinkTable: "vms", LinkColumn: "name",
				Help:    "The VM the migration moves. Opens the VM's page.",
				Source:  "spec.vmiName of the VirtualMachineInstanceMigration, which is the name of the VM's instance and of the VM.",
				Unknown: "Not known when the migration names no instance."},
			{Key: "namespace", Search: SearchText, Label: "Namespace", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "The namespace of the migration.",
				Source:  "metadata.namespace of the migration.",
				Unknown: "Never. A migration is always in a namespace."},
			{Key: "name", Search: SearchText, Label: "Migration", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "The name of the migration object.",
				Source:  "metadata.name of the migration.",
				Unknown: "Never. Every object has a name."},
			{Key: "phase", Label: "Phase", Type: TypeBadge, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "Pending, Scheduling, Scheduled, PreparingTarget, TargetReady, Running, Succeeded or Failed.",
				Source:  "status.phase of the migration.",
				Unknown: "Not known when the migration has no phase yet."},
			{Key: "sourceNode", Label: "Source node", Type: TypeLink, Default: true, Filter: FilterEnum, Sort: true, LinkTable: "nodes", LinkColumn: "name",
				Help:    "The node the VM ran on. Empty when the migration never got as far as a node.",
				Source:  "status.migrationState.sourceNode of the migration.",
				Unknown: "Not known until the migration reports a source node."},
			{Key: "targetNode", Label: "Target node", Type: TypeLink, Default: true, Filter: FilterEnum, Sort: true, LinkTable: "nodes", LinkColumn: "name",
				Help:    "The node the VM was moved to. Empty when none was chosen.",
				Source:  "status.migrationState.targetNode of the migration.",
				Unknown: "Not known until a target node is chosen."},
			{Key: "start", Label: "Start", Type: TypeTime, Default: true, Filter: FilterNone, Sort: true,
				Help:    "When the migration started on the source node; else when it first changed phase; else when the object was created.",
				Source:  "status.migrationState.startTimestamp; if it is missing, the earliest time in status.phaseTransitionTimestamps; if that is missing too, metadata.creationTimestamp.",
				Unknown: "Not known when none of the three is a valid time."},
			{Key: "end", Label: "End", Type: TypeTime, Default: true, Filter: FilterNone, Sort: true,
				Help:    "When it ended. Empty while it runs.",
				Source:  "status.migrationState.endTimestamp; if it is missing, the last phaseTransitionTimestamp whose phase is Succeeded or Failed.",
				Unknown: "Not known while the migration runs, or when neither is a valid time."},
			{Key: "duration", Label: "Duration", Type: TypeDuration, Unit: "seconds", Default: true, Filter: FilterRange, Sort: true,
				Help:    "End minus the start the source node reported. Empty while it runs, and for a migration that never began on a source node: its Start then includes queued time.",
				Source:  "Worked out by VirtLens: End minus Start, in whole seconds. Only when Start is the source node's own start time.",
				Unknown: "Not known while the migration runs, when End is before Start, and when Start was taken from a phase change or from creation, because that time includes the time spent waiting."},
			{Key: "startBasis", Label: "Start taken from", Type: TypeString, Filter: FilterEnum, Sort: true,
				Help:    "Source node: the source reported when the migration began. First phase change or creation: it never reported one, so Start includes the time it waited and Duration is not known.",
				Source:  "Says which of the three sources gave Start: the source node, the first phase change or creation.",
				Unknown: "Not known when Start is not known."},
			{Key: "mode", Label: "Mode", Type: TypeString, Filter: FilterEnum, Sort: true,
				Help:    "PreCopy or PostCopy, as the source reports it.",
				Source:  "status.migrationState.mode of the migration.",
				Unknown: "Not known until the source reports a mode."},
			{Key: "reason", Label: "Reason", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "Evacuation (a drain), Workload update (an operator upgrade) or Manual (virtctl or the console), from the annotations and generated names KubeVirt's own controllers and API use. Empty for any other migration: the cause is not known.",
				Source:  "Worked out by VirtLens from the migration's own name and annotations. The annotation kubevirt.io/evacuationMigration or the name prefix kubevirt-evacuation- gives Evacuation. The annotation kubevirt.io/workloadUpdateMigration or the prefix kubevirt-workload-update- gives Workload update. The prefix kubevirt-migrate-vm- gives Manual.",
				Unknown: "Not known for any other migration (made by hand, by MTV or by another controller), because the cause is then not recorded."},
			{Key: "failureReason", Label: "Failure reason", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "What the source said when the migration failed, with addresses replaced. Empty when it did not fail or the cluster recorded no reason.",
				Source:  "status.migrationState.failureReason of the migration, read only when the phase is Failed or migrationState.failed is true. IP and MAC addresses in it are replaced.",
				Unknown: "Not known when the migration did not fail, or when the cluster recorded no reason."},
			{Key: "failures", Label: "VM failures", Type: TypeInt, Default: true, Filter: FilterRange, Sort: true,
				Help:    "How many migrations of this VM failed, among those the cluster still holds. A VM that fails again and again shows the same number on every row.",
				Source:  "Worked out by VirtLens: the number of migrations in the same namespace with the same spec.vmiName that failed (phase Failed or migrationState.failed true), among the migrations the cluster still holds.",
				Unknown: "Not known when the migration names no instance."},
			{Key: "attempts", Label: "VM attempts", Type: TypeInt, Filter: FilterRange, Sort: true,
				Help:    "How many migrations of this VM the cluster still holds.",
				Source:  "Worked out by VirtLens: the number of migrations in the same namespace with the same spec.vmiName that the cluster still holds.",
				Unknown: "Not known when the migration names no instance."},
			{Key: "crossCluster", Label: "Cross-cluster", Type: TypeBadge, Filter: FilterEnum, Sort: true,
				Help:    "Yes when the migration sends the VM to, or receives it from, another cluster.",
				Source:  "Yes when spec.sendTo or spec.receive is set on the migration, otherwise No.",
				Unknown: "Never. A migration without those fields is shown as No."},
		},
		Needs: snapshot.ResVMIMs,
		Rows:  migrationRows,
	}
}

func migrationFailed(m snapshot.Object) bool {
	failed, _ := m.Map("status", "migrationState")["failed"].(bool)
	return m.Str("status", "phase") == "Failed" || failed
}

// migrationReason says why the migration was started, only where KubeVirt's own code
// proves it: the annotation or the generated name of the evacuation controller
// (pkg/virt-controller/watch/drain/evacuation/evacuation.go: EvacuationMigrationAnnotation,
// GenerateName "kubevirt-evacuation-"), of the workload updater
// (pkg/virt-controller/watch/workload-updater/workload-updater.go:
// WorkloadUpdateMigrationAnnotation, "kubevirt-workload-update-") and of the migrate
// subresource that virtctl and the console call (pkg/virt-api/rest/lifecycle.go,
// "kubevirt-migrate-vm-"). Any other migration, made by hand, by MTV or by another
// controller, has a reason that is not known. A name is not proof against a user who
// copies it; the annotation is not either.
func migrationReason(m snapshot.Object) Cell {
	name := m.Str("metadata", "name")
	switch {
	case m.Has("metadata", "annotations", "kubevirt.io/evacuationMigration"), strings.HasPrefix(name, "kubevirt-evacuation-"):
		return "Evacuation"
	case m.Has("metadata", "annotations", "kubevirt.io/workloadUpdateMigration"), strings.HasPrefix(name, "kubevirt-workload-update-"):
		return "Workload update"
	case strings.HasPrefix(name, "kubevirt-migrate-vm-"):
		return "Manual"
	}
	return nil
}

// Where a migration's start comes from.
const (
	startSource   = "source node"
	startPhase    = "first phase change (includes queued time)"
	startCreation = "creation (includes queued time)"
)

// migrationTimes is when it started and when it ended, from the source's own stamps, else
// from the phase changes, else (start only) from creation. basis says which start it is.
func migrationTimes(m snapshot.Object) (start, end time.Time, hasStart, hasEnd bool, basis string) {
	start, hasStart = parseTime(m.Str("status", "migrationState", "startTimestamp"))
	end, hasEnd = parseTime(m.Str("status", "migrationState", "endTimestamp"))
	basis = startSource
	if !hasStart {
		basis = startPhase
		for _, p := range m.List("status", "phaseTransitionTimestamps") {
			if at, ok := parseTime(p.Str("phaseTransitionTimestamp")); ok && (!hasStart || at.Before(start)) {
				start, hasStart = at, true
			}
		}
	}
	if !hasEnd {
		for _, p := range m.List("status", "phaseTransitionTimestamps") {
			if phase := p.Str("phase"); phase == "Succeeded" || phase == "Failed" {
				if at, ok := parseTime(p.Str("phaseTransitionTimestamp")); ok {
					end, hasEnd = at, true
				}
			}
		}
	}
	if !hasStart {
		basis = startCreation
		start, hasStart = parseTime(m.Str("metadata", "creationTimestamp"))
	}
	return start, end, hasStart, hasEnd, basis
}

func migrationRows(s *snapshot.Snapshot) []Row {
	if s == nil {
		return nil
	}
	failures, attempts := map[string]int{}, map[string]int{}
	for _, m := range s.Of(snapshot.ResVMIMs) {
		if vm := m.Str("spec", "vmiName"); vm != "" {
			key := m.Str("metadata", "namespace") + "/" + vm
			attempts[key]++
			if migrationFailed(m) {
				failures[key]++
			}
		}
	}
	type rec struct {
		row   Row
		start time.Time
		ok    bool
	}
	var recs []rec
	for _, m := range s.Of(snapshot.ResVMIMs) {
		ns, name, vm := m.Str("metadata", "namespace"), m.Str("metadata", "name"), m.Str("spec", "vmiName")
		start, end, hasStart, hasEnd, basis := migrationTimes(m)
		st := m.Map("status", "migrationState")
		c := map[string]Cell{
			"vm": nilIfEmpty(vm), "namespace": ns, "name": name, "phase": nilIfEmpty(m.Str("status", "phase")),
			"sourceNode": nilIfEmpty(st.Str("sourceNode")), "targetNode": nilIfEmpty(st.Str("targetNode")),
			"start": nil, "end": nil, "duration": nil, "mode": nilIfEmpty(st.Str("mode")),
			"reason": migrationReason(m), "startBasis": nil, "failureReason": nil, "failures": nil, "attempts": nil,
			"crossCluster": yesOrNo(m.Has("spec", "sendTo") || m.Has("spec", "receive")),
		}
		if hasStart {
			c["start"] = start.UTC().Format(time.RFC3339)
		}
		if hasEnd {
			c["end"] = end.UTC().Format(time.RFC3339)
		}
		if hasStart {
			c["startBasis"] = basis
		}
		// A start taken from a phase change or from creation includes the time the migration
		// waited, and a migration with no start of its own on a source node never ran: its
		// duration is not known, not the time it sat in the queue.
		if basis == startSource && hasStart && hasEnd && !end.Before(start) {
			c["duration"] = int64(end.Sub(start) / time.Second)
		}
		if migrationFailed(m) {
			c["failureReason"] = messageCell(st.Str("failureReason"))
		}
		if vm != "" {
			key := ns + "/" + vm
			c["failures"], c["attempts"] = int64(failures[key]), int64(attempts[key])
		}
		recs = append(recs, rec{Row{ID: ns + "/" + name, Cells: c}, start, hasStart})
	}
	sort.SliceStable(recs, func(i, j int) bool {
		a, b := recs[i], recs[j]
		switch {
		case a.ok != b.ok:
			return a.ok
		case !a.start.Equal(b.start):
			return a.start.After(b.start)
		}
		return a.row.ID < b.row.ID
	})
	rows := make([]Row, len(recs))
	for i, r := range recs {
		rows[i] = r.row
	}
	return rows
}
