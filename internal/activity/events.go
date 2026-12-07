package activity

import (
	"fmt"
	"strings"
	"time"

	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

func containsFold(s, sub string) bool { return strings.Contains(strings.ToLower(s), sub) }

// meaning is what an event reason is, for the events KubeVirt's own controllers raise.
// Every entry is read from KubeVirt's source (virt-controller's VM, migration and
// workload-updater controllers and virt-handler's instance controller, the main branch
// on 20 November 2026), not seen on a cluster: the lab holds no events. A reason not
// listed is shown as the cluster said it.
type meaning struct {
	task, outcome, family string
	// cluster says the event proves the cluster did this, and why.
	cluster string
}

const evictBasis = "An automated workload update: KubeVirt's workload updater evicts an instance (event SuccessfulEvict or FailedEvict) when the update method is Evict. Who started the update is not on the event."

func classify(kind, typ, reason string) (meaning, bool) {
	warn := typ == "Warning"
	switch kind {
	case "VirtualMachine":
		switch reason {
		case "SuccessfulCreate":
			return meaning{"Started", "", famStart, ""}, true
		case "SuccessfulDelete":
			return meaning{"Stopped", "", famStop, ""}, true
		case "FailedCreate":
			return meaning{"Started", "Failed", "", ""}, true
		case "FailedDelete":
			return meaning{"Stopped", "Failed", "", ""}, true
		case "UnauthorizedDataVolumeCreate":
			return meaning{"Event", "Refused", "", ""}, true
		}
	case "VirtualMachineInstance":
		switch reason {
		case "Started":
			return meaning{"Started", "", famStart, ""}, true
		case "Stopped":
			if warn {
				return meaning{"Crashed", "", famStop, ""}, true
			}
			return meaning{"Stopped", "", famStop, ""}, true
		case "SuccessfulEvict":
			return meaning{"Stopped", "", famStop, evictBasis}, true
		case "FailedEvict":
			return meaning{"Stopped", "Failed", "", evictBasis}, true
		case "Migrated":
			if warn {
				return meaning{"Migration", "Refused", "", ""}, true
			}
			return meaning{"Migration", "Succeeded", famMigration, ""}, true
		case "Migrating", "PreparingTarget":
			return meaning{"Migration", "In progress", famMigration, ""}, true
		case "FailedMigration":
			return meaning{"Migration", "Failed", famMigration, ""}, true
		}
	case "VirtualMachineInstanceMigration":
		switch reason {
		case "SuccessfulMigration":
			return meaning{"Migration", "Succeeded", famMigration, ""}, true
		case "FailedMigration":
			return meaning{"Migration", "Failed", famMigration, ""}, true
		}
		return meaning{"Migration", "", famMigration, ""}, true
	}
	return meaning{}, false
}

// eventRow is an event about the VM as a row. An event the table has no word for is a
// row of its own, as the cluster said it.
func eventRow(e tables.Row) *row {
	c := e.Cells
	at, ok := cellTime(c["time"])
	typ, reason, msg := cellStr(c["type"]), cellStr(c["reason"]), cellStr(c["message"])
	r := point(&row{task: "Event", source: "Event", basis: noAudit}, at, ok)
	if cellStr(c["kind"]) == "Pod" && typ != "Warning" {
		r.source = PodEventSource
	}
	if typ == "Warning" {
		r.outcome = "Warning"
	}
	m, mapped := classify(cellStr(c["kind"]), typ, reason)
	switch {
	case mapped:
		r.task, r.family = m.task, m.family
		if m.outcome != "" {
			r.outcome = m.outcome
		}
		if m.cluster != "" {
			r.initiator, r.basis = cluster, m.cluster
		}
		r.crash = m.task == "Crashed"
		r.detail = msg
		if m.task == "Event" || r.detail == "" {
			r.detail = joinReason(reason, msg)
		}
	default:
		r.detail = joinReason(reason, msg)
	}
	return r
}

// PodEventSource is the "Read from" of an event about the VM's launcher pod: a volume mount,
// an image pull, a container start. They say what the pod did, not what the VM did, so the
// VM page hides them until asked (decision ledger, issue 107). The table keeps them. A
// Warning pod event (a failed probe or mount, a back-off) is never one: a failure is not hidden.
const PodEventSource = "Pod event"

// WithoutPodEvents drops the launcher pod events from rows and says how many it dropped, so a
// caller can say what it hid. Nothing else is touched.
func WithoutPodEvents(rows []tables.Row) ([]tables.Row, int) {
	shown := make([]tables.Row, 0, len(rows))
	for _, r := range rows {
		if r.Cells["source"] != PodEventSource {
			shown = append(shown, r)
		}
	}
	return shown, len(rows) - len(shown)
}

func joinReason(reason, msg string) string {
	switch {
	case reason != "" && msg != "":
		return reason + ": " + msg
	case reason != "":
		return reason
	}
	return msg
}

// mergeTarget is the row of the object that records the same thing as the event: the
// same family, and the event inside the thing's span give or take two minutes.
func mergeTarget(rs []*row, ev *row) *row {
	if ev.family == "" || !ev.hasAt {
		return nil
	}
	for _, r := range rs {
		if r.family == ev.family && r.hasAt && r.source != "Event" && !ev.at.Before(r.from.Add(-slack)) && !ev.at.After(r.to.Add(slack)) {
			return r
		}
	}
	return nil
}

// merge folds an event into the row of the object that records the same thing. The
// row keeps its own facts; it takes the event's naming of the cluster when it has no
// name of its own, because that is something only the event can say.
func merge(into, ev *row) {
	if into.initiator == "" && ev.initiator != "" {
		into.initiator, into.basis = ev.initiator, ev.basis
	}
	if !strings.HasSuffix(into.source, " and Event") {
		into.source += " and Event"
	}
}

// restarts renames the start that follows a crash, within ten minutes, when the VM's
// run strategy is one that starts a VM again by itself: KubeVirt's VM controller does
// that for Always and RerunOnFailure. The run strategy is the current one.
func restarts(rs []*row, vm snapshot.Object) {
	strategy, automatic := isAutomatic(vm)
	if !automatic {
		return
	}
	for _, crash := range rs {
		if !crash.crash || !crash.hasAt {
			continue
		}
		var next *row
		for _, s := range rs {
			if s.family == famStart && s.task == "Started" && s.initiator == "" && s.hasAt && !s.at.Before(crash.at) && s.at.Sub(crash.at) <= restartWithin && (next == nil || s.at.Before(next.at)) {
				next = s
			}
		}
		if next == nil {
			continue
		}
		next.task, next.initiator = "Restarted", cluster
		next.basis = fmt.Sprintf("The VM's run strategy is %s: KubeVirt's VM controller starts a VM again when its instance fails. The run strategy shown is the VM's current one.", strategy)
		next.detail = fmt.Sprintf("Started again %s after a crash.", after(next.at.Sub(crash.at)))
	}
}

func after(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%d s", int(d/time.Second))
	}
	return fmt.Sprintf("%d min %d s", int(d/time.Minute), int(d%time.Minute/time.Second))
}
