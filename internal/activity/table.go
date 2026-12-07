package activity

import (
	"strings"

	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

func init() { tables.Register(tables.In("Inventory", activityTable())) }

// sources are what the rows are read from besides the VMs, with how each is named in a sentence.
var sources = []struct{ id, label string }{
	{snapshot.ResVMIs, "VM instances"}, {snapshot.ResEvents, "events"}, {snapshot.ResVMIMs, "live migrations"},
	{snapshot.ResVMSnapshots, "VM snapshots"}, {snapshot.ResVolumeSnapshots, "volume snapshots"}, {snapshot.ResVMRestores, "VM restores"}, {snapshot.ResMTVPlans, "MTV plans"},
}

// note says what the activity leaves out for this user and how far back it goes.
func note(s *snapshot.Snapshot) string {
	var parts []string
	var missing, refused, cappedWhy []string
	for _, src := range sources {
		switch {
		case s.IsMissing(src.id):
			missing = append(missing, src.label)
		case s.Refused(src.id):
			if _, capped := s.CappedAt(src.id); capped {
				cappedWhy = append(cappedWhy, s.NotListedBecause(src.id, "")+" ("+src.label+")")
				continue
			}
			refused = append(refused, src.label)
		}
	}
	if len(missing) > 0 {
		parts = append(parts, join(missing)+" are not installed on this cluster, so none are listed.")
	}
	if len(refused) > 0 {
		parts = append(parts, "Your rights do not allow listing "+join(refused)+", so none are shown. The notice at the top of the page says which role would allow it.")
	}
	if len(cappedWhy) > 0 {
		parts = append(parts, upperFirstWord(strings.Join(cappedWhy, "; and "))+", so none are shown. The notice at the top of the page says how the person who runs VirtLens can raise the limit.")
	}
	parts = append(parts, "Who did it is not known in this table: names come from the cluster's audit log, which VirtLens reads for one VM at a time, on the VM's page.",
		"The cluster keeps an event for about an hour, so earlier starts, stops and refusals show only where an object records them: "+
			"migrations while the cluster keeps the object (the last five of each VM), snapshots and restores while they exist, and the VM's current run.")
	return strings.Join(parts, " ")
}

func upperFirstWord(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func join(w []string) string {
	if len(w) < 2 {
		return strings.Join(w, "")
	}
	return strings.Join(w[:len(w)-1], ", ") + " and " + w[len(w)-1]
}

// activityTable is "activity": what happened to each VM, newest first.
func activityTable() tables.Table {
	return tables.Table{
		ID:        "activity",
		Title:     "Activity",
		NoConsole: "A row is one thing that happened to a VM, taken from the VM, its instance, its migrations, snapshots and restores, and the cluster's events, so it is a record and has no page of its own in the OpenShift web console. The VM column links to the VM.",
		About:     "One row per thing that happened to a VM: its creation, a start, a stop or crash, a live migration, a snapshot, a restore, or a cluster event. It is newest first, and it answers what happened to a VM and, where the cluster shows it, what caused it.",
		Columns: []tables.Column{
			{Key: "time", Label: "Time", Type: tables.TypeTime, Default: true, Filter: tables.FilterNone, Sort: true,
				Help:    "When it happened, in your browser's time zone. Empty when the object records no time.",
				Source:  "The time of the thing. Created: metadata.creationTimestamp of the VM. Stopped from the VM: lastTransitionTime of its Ready condition when that is False. Started and Stopped or Crashed from the instance: the time of the Running, Succeeded or Failed entry in status.phaseTransitionTimestamps of the VMI; for a start that did not reach Running, the earliest of those entries, or the VMI's metadata.creationTimestamp. Migration: the start time of the row in the migrations table. Snapshot: the created time of the row in the snapshots table. Restore: status.restoreTime of the VM restore when it is complete, else its metadata.creationTimestamp. Event: the time of the row in the events table.",
				Unknown: "Not known when the object records no valid time, for example a VM that is Stopped with no Ready condition that is False, or an event with no time. The row is then listed after the rows that have a time."},
			{Key: "task", Label: "Task", Type: tables.TypeBadge, Default: true, Filter: tables.FilterEnum, Sort: true,
				Help:    "Created, Started, Restarted, Stopped, Crashed, Migration, Snapshot, Restore, or Event for a cluster event with no more specific name.",
				Source:  "Worked out from the source row. VM: Created, or Stopped. VM instance: Started, Stopped or Crashed. Live migration: Migration. VM snapshot or volume snapshot: Snapshot. VM restore: Restore. Event: the task the reason means for the kind of object (for example SuccessfulCreate on a VM is Started), or Event when the table has no word for the reason. A start that follows a crash within ten minutes is Restarted when the VM's run strategy is Always or RerunOnFailure.",
				Unknown: "Never. Every row is given a task when it is made, and Event is the fallback."},
			{Key: "outcome", Label: "Outcome", Type: tables.TypeBadge, Default: true, Filter: tables.FilterEnum, Sort: true,
				Help:    "Succeeded, Failed, In progress, Not complete, Refused (the cluster said it would not) or Warning. Empty when the record does not say.",
				Source:  "VM instance start: Succeeded when the VMI reached Running, Failed when its phase is Failed or Succeeded without reaching Running, else In progress. Live migration: from the migration phase (Succeeded, Failed, or In progress); a migration with a failure reason is Failed. Snapshot: Failed when it has an error or its phase is Failed, Succeeded when it is Ready, else In progress. Restore: Succeeded when status.complete is true, Failed when its Ready condition is False with a reason that holds \"fail\", else Not complete. Event: Warning for a Warning event, or the outcome the reason means (for example FailedCreate on a VM is Failed, UnauthorizedDataVolumeCreate is Refused).",
				Unknown: "Not known for a VM's creation, a stop read from the VM or the instance, a migration with no phase that did not fail, and an event whose reason has no outcome and is not a Warning. It means the record does not say."},
			{Key: "vm", Label: "VM", Type: tables.TypeLink, Filter: tables.FilterText, Sort: true, LinkTable: "vms", LinkColumn: "name",
				Help:    "The VM it happened to. Opens the VM's page.",
				Source:  "The name of the VM (metadata.name) the row is about. Every row is built for one VM; events, migrations and snapshots are matched to the VM by the vm cell of their own table.",
				Unknown: "Never. A row is only built for a VM that is in the snapshot, and it takes that VM's name."},
			{Key: "namespace", Label: "Namespace", Type: tables.TypeString, Filter: tables.FilterEnum, Sort: true,
				Help:    "The namespace of the VM.",
				Source:  "The namespace (metadata.namespace) of the VM the row is about.",
				Unknown: "Never. A row is only built for a VM that is in the snapshot, and every VM has a namespace."},
			{Key: "initiator", Label: "Who", Type: tables.TypeString, Default: true, Filter: tables.FilterEnum, Sort: true,
				Help:    "The cluster, when KubeVirt's own code shows it did this on its own (a drain, an automated update, a restart after a crash). A person's name comes from the cluster's audit log, which VirtLens reads on the VM's page and not for this table; a request made on behalf of a user is credited to the user. Empty when it is not known. The Basis column says how each is known, or why not.",
				Source:  "Set only where the cluster proves who did it. The cluster: a live migration whose reason is Evacuation or Workload update, an event that KubeVirt's workload updater raised (SuccessfulEvict, FailedEvict), or a start renamed Restarted after a crash. MTV plan <name> or MTV: a VM that carries the plan and vmID labels. A person's name or a service account would come from the audit log, which this table does not read, so it is empty in this table.",
				Unknown: "Not known when nothing on the objects or events shows who did it. This is most rows. The table does not read the audit log, so a person is never named here. The Basis column says why."},
			{Key: "detail", Label: "Detail", Type: tables.TypeString, Default: true, Filter: tables.FilterText, Sort: true,
				Help:    "What happened. For a failed migration, how far it got; for an event, what the cluster said, with addresses replaced.",
				Source:  "Created: where the VM came from (the source of the row in the vms table), or Created; or Imported by MTV plan <name>. Stopped, Started and Crashed from the VM or the instance: a fixed sentence about what the object records. Migration: the source node and target node, or how far a failed migration got and what the source said. Snapshot and Restore: the name of the snapshot, with the error or whether it is ready. Event: the message of the event, or its reason and message.",
				Unknown: "Not known for a migration that has no phase and did not fail, for a start or a stop read from an instance that reached Running or ended normally with no detail to give, and for an event with neither a reason nor a message."},
			{Key: "took", Label: "Took", Type: tables.TypeDuration, Unit: "seconds", Default: true, Filter: tables.FilterRange, Sort: true,
				Help:    "For the current run's start, the time from the instance being created to its running. For a migration, the time from when the source node began to when it ended. Empty for anything else, and for a start of an earlier run.",
				Source:  "For a Started row from a VM instance that reached Running: the seconds from the earliest entry of status.phaseTransitionTimestamps of the VMI to its Running entry. For a Migration row: the duration of the row in the migrations table.",
				Unknown: "Not known for every other row, for a start that did not reach Running, and for a migration with no duration. A start of an earlier run is not known, because only the current instance exists."},
			{Key: "basis", Label: "Basis", Type: tables.TypeString, Filter: tables.FilterText, Sort: true,
				Help:    "How the Who column is known, or why it is not.",
				Source:  "A sentence made when the row is built. It says how the Who column is known, or why it is not: the rule that proved the cluster did it, the MTV labels, or the reason no name is known. Where no name is known, the reason says that the table does not read the audit log.",
				Unknown: "Never. Every row is given a basis, and a row with no known name carries the reason."},
			{Key: "client", Label: "Client", Type: tables.TypeString, Filter: tables.FilterEnum, Sort: true,
				Help:    "What made the request, from the audit log: Browser, Command line (oc, kubectl or virtctl), Other program or Not recorded. Empty when no audit log entry was found.",
				Source:  "Taken from the audit log entry that names the request: Browser, Command line, Other program or Not recorded. This table does not read the audit log, so it takes nothing from it.",
				Unknown: "Not known for every row of this table, because the table does not read the audit log. The VM page reads it, and shows the client there."},
			{Key: "auditId", Label: "Audit ID", Type: tables.TypeString, Filter: tables.FilterText, Sort: true,
				Help:    "The audit ID of the request, which finds the record in the log store even after the object is gone. Empty when no audit log entry was found.",
				Source:  "The audit ID of the audit log entry that names the request. This table does not read the audit log, so it takes nothing from it.",
				Unknown: "Not known for every row of this table, because the table does not read the audit log. The VM page reads it, and shows the ID there."},
			{Key: "source", Label: "Read from", Type: tables.TypeString, Filter: tables.FilterEnum, Sort: true,
				Help:    "VM, Instance, Migration, Snapshot, Restore, Event or Audit log; a row two of them record reads \"X and Event\". Pod event is a Normal event about the VM's launcher pod (a volume mount, an image pull, a container start), which the VM page hides unless asked.",
				Source:  "Set when the row is made, from the kind it was read from: VM, Instance, Migration, Snapshot or Restore. An event is Event, or Pod event when it is a Normal event about a launcher pod. An event that records the same thing as an object row is folded into it, and the row then reads \"X and Event\". On the VM page an audit log entry that is folded in adds Audit log.",
				Unknown: "Never. Every row is made from a named kind."},
		},
		Needs: snapshot.ResVMs,
		Rows:  all,
		Note:  note,
	}
}
