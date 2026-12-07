// Package activity builds the list of things that happened to one VM from the
// cluster's objects and events: the VM and its instance, live migrations, VM
// snapshots and restores, events, and the labels and plans of the Migration
// Toolkit (sources 1 to 5 of docs/architecture.md, Activity) and, when it was read, the
// cluster's audit log (source 6), which names who did it.
//
// It is the activity table of the registry; the rows of one VM are what the VM
// page shows. Nothing here is a guess: a row names the cluster as the one who did
// something only where KubeVirt's own code proves it (decision ledger, T19), and a
// name that is not known says why.
package activity

import (
	"fmt"
	"sort"
	"strconv"
	"time"

	"github.com/neil1taylor/virtlens/internal/auditlog"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// Row is one thing that happened to a VM.
type row struct {
	namespace, vm string
	at            time.Time
	hasAt         bool
	// from and to are the span the thing took, for matching an event to it.
	from, to time.Time
	family   string
	task     string
	outcome  string
	// initiator is "" when not known; basis says how we know, or why we do not.
	initiator, basis, detail, source string
	took                             *int64
	// client and auditID are from the audit log, when it names who did this.
	client, auditID string
	// crash marks a row that is a crash, for the restart that may follow it.
	crash bool
}

// whyHolder is replaced, in every basis, by what is true of the audit log for this read: see explain.
const whyHolder = "{why}"

const noAudit = "Who did it is not known: " + whyHolder + "."

const cluster = "The cluster"

// The families an event can be merged into an object's row by.
const (
	famCreate    = "create"
	famStart     = "start"
	famStop      = "stop"
	famMigration = "migration"
	famSnapshot  = "snapshot"
)

// slack is how far from an object's own times an event may be and still be the same thing.
const slack = 2 * time.Minute

// restartWithin is how long after a crash a start still counts as the restart of it.
const restartWithin = 10 * time.Minute

// Coverage says how far back the events go. Migrations are kept while the
// cluster keeps the object, snapshots and restores while they exist.
type Coverage struct {
	// Events is how many events about VMs, instances, migrations and launcher pods were read.
	Events int
	// EventsSince is the time of the oldest of them, nil when there are none.
	EventsSince *time.Time
}

// CoverageOf says how many events the snapshot holds and the time of the oldest.
// The cluster keeps an event for about an hour, so this is how far back any
// event-only row can go.
func CoverageOf(s *snapshot.Snapshot) Coverage {
	var c Coverage
	ev, ok := tables.Get("events")
	if !ok {
		return c
	}
	for _, r := range ev.Rows(s) {
		c.Events++
		if at, ok := cellTime(r.Cells["time"]); ok && (c.EventsSince == nil || at.Before(*c.EventsSince)) {
			t := at
			c.EventsSince = &t
		}
	}
	return c
}

func cellTime(c tables.Cell) (time.Time, bool) {
	s, _ := c.(string)
	t, err := time.Parse(time.RFC3339Nano, s)
	return t, err == nil
}

func cellStr(c tables.Cell) string { s, _ := c.(string); return s }

func key(ns, name string) string { return ns + "/" + name }

// data is what the rows of every VM are built from, read once.
type data struct {
	s        *snapshot.Snapshot
	vmis     map[string]snapshot.Object
	events   map[string][]tables.Row
	migs     map[string][]tables.Row
	migObj   map[string]snapshot.Object
	snaps    map[string][]tables.Row
	restores map[string][]snapshot.Object
	plans    map[string]string
}

func load(s *snapshot.Snapshot) *data {
	d := &data{s: s, vmis: map[string]snapshot.Object{}, events: map[string][]tables.Row{}, migs: map[string][]tables.Row{},
		migObj: map[string]snapshot.Object{}, snaps: map[string][]tables.Row{}, restores: map[string][]snapshot.Object{}, plans: map[string]string{}}
	for _, v := range s.VMIs() {
		d.vmis[key(v.Str("metadata", "namespace"), v.Str("metadata", "name"))] = v
	}
	group := func(into map[string][]tables.Row, table string) {
		t, ok := tables.Get(table)
		if !ok {
			return
		}
		for _, r := range t.Rows(s) {
			if vm := cellStr(r.Cells["vm"]); vm != "" {
				k := key(cellStr(r.Cells["namespace"]), vm)
				into[k] = append(into[k], r)
			}
		}
	}
	group(d.events, "events")
	group(d.migs, "migrations")
	group(d.snaps, "snapshots")
	for _, m := range s.Of(snapshot.ResVMIMs) {
		d.migObj[key(m.Str("metadata", "namespace"), m.Str("metadata", "name"))] = m
	}
	for _, r := range s.Of(snapshot.ResVMRestores) {
		if r.Str("spec", "target", "name") != "" {
			k := key(r.Str("metadata", "namespace"), r.Str("spec", "target", "name"))
			d.restores[k] = append(d.restores[k], r)
		}
	}
	for _, p := range s.Of(snapshot.ResMTVPlans) {
		if uid := p.Str("metadata", "uid"); uid != "" {
			d.plans[uid] = p.Str("metadata", "name")
		}
	}
	return d
}

// Of returns the activity of one VM, newest first, with no audit log read; nil when the
// snapshot has no such VM.
func Of(s *snapshot.Snapshot, namespace, vm string) []tables.Row {
	return OfAudited(s, namespace, vm, nil)
}

// OfAudited is Of with what the audit log said about this VM (see AuditScope for what to
// ask it): nil when it was not read.
func OfAudited(s *snapshot.Snapshot, namespace, vm string, audit *auditlog.Result) []tables.Row {
	if s == nil {
		return nil
	}
	d := load(s)
	for _, v := range s.VMs() {
		if v.Str("metadata", "namespace") == namespace && v.Str("metadata", "name") == vm {
			source := ""
			if det, ok := tables.VMDetailOf(s, namespace, vm); ok {
				source = cellStr(det.Cells["source"])
			}
			return d.rowsOf(v, source, audit)
		}
	}
	return nil
}

// all returns the activity of every VM.
func all(s *snapshot.Snapshot) []tables.Row {
	if s == nil {
		return nil
	}
	d := load(s)
	sources := map[string]string{}
	if vms, ok := tables.Get("vms"); ok {
		for _, r := range vms.Rows(s) {
			sources[key(cellStr(r.Cells["namespace"]), cellStr(r.Cells["name"]))] = cellStr(r.Cells["source"])
		}
	}
	var out []tables.Row
	for _, v := range s.VMs() {
		out = append(out, d.rowsOf(v, sources[key(v.Str("metadata", "namespace"), v.Str("metadata", "name"))], nil)...)
	}
	return out
}

func isAutomatic(vm snapshot.Object) (string, bool) {
	rs := vm.Str("spec", "runStrategy")
	if rs == "" {
		if running, ok := vm.Map("spec")["running"].(bool); ok {
			if running {
				rs = "Always"
			} else {
				rs = "Halted"
			}
		}
	}
	return rs, rs == "Always" || rs == "RerunOnFailure"
}

func (d *data) rowsOf(vm snapshot.Object, source string, audit *auditlog.Result) []tables.Row {
	ns, name := vm.Str("metadata", "namespace"), vm.Str("metadata", "name")
	k := key(ns, name)
	var rs []*row
	add := func(r ...*row) {
		for _, x := range r {
			x.namespace, x.vm = ns, name
			rs = append(rs, x)
		}
	}
	add(d.created(vm, source))
	add(d.fromVM(vm)...)
	add(d.fromInstance(d.vmis[k])...)
	for _, m := range d.migs[k] {
		add(d.migration(m))
	}
	for _, sn := range d.snaps[k] {
		if r := snapshotRow(sn); r != nil {
			add(r)
		}
	}
	for _, rr := range d.restores[k] {
		add(restoreRow(rr))
	}
	for _, e := range d.events[k] {
		ev := eventRow(e)
		ev.namespace, ev.vm = ns, name
		if target := mergeTarget(rs, ev); target != nil {
			merge(target, ev)
			continue
		}
		rs = append(rs, ev)
	}
	rs = withAudit(rs, audit, ns, name)
	restarts(rs, vm)
	explain(rs, audit)
	return finish(rs)
}

func finish(rs []*row) []tables.Row {
	sort.SliceStable(rs, func(i, j int) bool {
		a, b := rs[i], rs[j]
		switch {
		case a.hasAt != b.hasAt:
			return a.hasAt
		case !a.at.Equal(b.at):
			return a.at.After(b.at)
		case a.source != b.source:
			return a.source < b.source
		}
		return a.task < b.task
	})
	seen := map[string]int{}
	out := make([]tables.Row, len(rs))
	for i, r := range rs {
		at := "none"
		cells := map[string]tables.Cell{"time": nil, "took": nil, "initiator": nil}
		if r.hasAt {
			at = strconv.FormatInt(r.at.Unix(), 10)
			cells["time"] = r.at.UTC().Format(time.RFC3339)
		}
		id := fmt.Sprintf("%s/%s/%s/%s/%s", r.namespace, r.vm, r.source, at, r.task)
		seen[id]++
		if seen[id] > 1 {
			id += "#" + strconv.Itoa(seen[id])
		}
		cells["task"], cells["vm"], cells["namespace"] = r.task, r.vm, r.namespace
		cells["outcome"], cells["detail"], cells["basis"], cells["source"] = nilIf(r.outcome), nilIf(r.detail), nilIf(r.basis), r.source
		cells["client"], cells["auditId"] = nilIf(r.client), nilIf(r.auditID)
		if r.initiator != "" {
			cells["initiator"] = r.initiator
		}
		if r.took != nil {
			cells["took"] = *r.took
		}
		out[i] = tables.Row{ID: id, Cells: cells}
	}
	return out
}

func nilIf(s string) tables.Cell {
	if s == "" {
		return nil
	}
	return s
}

func parse(s string) (time.Time, bool) {
	t, err := time.Parse(time.RFC3339Nano, s)
	return t, err == nil
}

func point(r *row, at time.Time, ok bool) *row {
	r.at, r.hasAt = at, ok
	r.from, r.to = at, at
	return r
}

// created is the VM's creation, with where the VM came from.
func (d *data) created(vm snapshot.Object, source string) *row {
	at, ok := parse(vm.Str("metadata", "creationTimestamp"))
	r := point(&row{family: famCreate, task: "Created", source: "VM", detail: source, basis: noAudit}, at, ok)
	if r.detail == "" {
		r.detail = "Created"
	}
	labels := vm.Map("metadata", "labels")
	plan, hasPlan := labels["plan"].(string)
	if _, hasID := labels["vmID"]; hasPlan && hasID {
		const how = "The VM carries the labels the Migration Toolkit puts on the VMs it creates (plan and vmID)."
		if n := d.plans[plan]; n != "" {
			r.initiator, r.detail = "MTV plan "+n, "Imported by MTV plan "+n
			r.basis = how + " The plan is the one whose UID the label holds. The person who ran it is not known: " + whyHolder + "."
		} else {
			r.initiator, r.detail = "MTV", "Imported by an MTV plan that cannot be read now"
			r.basis = how + " The plan is not readable (it may be deleted, or your rights do not allow listing plans), so it is not named."
		}
	}
	return r
}

// fromVM is the stop of a VM with no instance: a VM that is Stopped last became not Ready then.
func (d *data) fromVM(vm snapshot.Object) []*row {
	if vm.Str("status", "printableStatus") != "Stopped" {
		return nil
	}
	r := &row{family: famStop, task: "Stopped", source: "VM", basis: noAudit}
	for _, c := range vm.List("status", "conditions") {
		if c.Str("type") == "Ready" && c.Str("status") == "False" {
			if at, ok := parse(c.Str("lastTransitionTime")); ok {
				point(r, at, true)
			}
		}
	}
	if !r.hasAt {
		r.detail = "The VM records no stop time."
	}
	return []*row{r}
}

func stamps(vmi snapshot.Object) map[string]time.Time {
	out := map[string]time.Time{}
	for _, p := range vmi.List("status", "phaseTransitionTimestamps") {
		if at, ok := parse(p.Str("phaseTransitionTimestamp")); ok {
			out[p.Str("phase")] = at
		}
	}
	return out
}

// fromInstance is the current run of the VM: when it started and how long that took,
// and, if the instance has ended but is still there, how it ended. An instance exists
// only for the current run, so a time to running is only ever the current run's.
func (d *data) fromInstance(vmi snapshot.Object) []*row {
	if vmi == nil {
		return nil
	}
	st := stamps(vmi)
	phase := vmi.Str("status", "phase")
	first, hasFirst := time.Time{}, false
	for _, t := range st {
		if !hasFirst || t.Before(first) {
			first, hasFirst = t, true
		}
	}
	if !hasFirst {
		first, hasFirst = parse(vmi.Str("metadata", "creationTimestamp"))
	}
	run, ran := st["Running"]
	start := &row{family: famStart, task: "Started", source: "Instance", basis: noAudit}
	var out []*row
	switch {
	case ran:
		point(start, run, true)
		start.from = first
		start.outcome = "Succeeded"
		// first is the earliest phase entry, Running's among them, so this is never negative.
		n := int64(run.Sub(first) / time.Second)
		start.took = &n
		out = append(out, start)
	case phase == "Failed" || phase == "Succeeded":
		point(start, first, hasFirst)
		start.outcome, start.detail = "Failed", "The instance never reached Running."
		out = append(out, start)
	default:
		point(start, first, hasFirst)
		start.outcome, start.detail = "In progress", "Still in "+phase+"; it has not reached Running."
		if phase == "" {
			start.detail = "It has not reached Running."
		}
		out = append(out, start)
	}
	switch phase {
	case "Succeeded":
		if at, ok := st["Succeeded"]; ok {
			out = append(out, point(&row{family: famStop, task: "Stopped", source: "Instance", basis: noAudit, detail: "The instance ended after the guest shut down."}, at, true))
		}
	case "Failed":
		if at, ok := st["Failed"]; ok {
			out = append(out, point(&row{family: famStop, task: "Crashed", source: "Instance", basis: noAudit, detail: "The instance ended as failed.", crash: true}, at, true))
		}
	}
	return out
}

// How far a migration got, by the phase it last reached before it ended.
var phaseRank = map[string]int{"Pending": 1, "Scheduling": 2, "Scheduled": 3, "PreparingTarget": 4, "TargetReady": 5, "Running": 6}

var phaseMeaning = map[string]string{
	"Pending":         "waiting to be scheduled",
	"Scheduling":      "the target pod was not yet placed on a node",
	"Scheduled":       "the target pod was placed but not yet prepared",
	"PreparingTarget": "the target node was preparing",
	"TargetReady":     "the target was ready but the transfer had not started",
	"Running":         "the transfer had started",
}

// reached is the furthest phase the migration got to. The source node stamping the start
// of the transfer is proof it reached Running, whatever phase changes were kept.
func reached(m snapshot.Object) string {
	best := ""
	for _, p := range m.List("status", "phaseTransitionTimestamps") {
		if phaseRank[p.Str("phase")] > phaseRank[best] {
			best = p.Str("phase")
		}
	}
	if m.Str("status", "migrationState", "startTimestamp") != "" {
		best = "Running"
	}
	return best
}

func orNotKnown(s string) string {
	if s == "" {
		return "not known"
	}
	return s
}

func (d *data) migration(mr tables.Row) *row {
	c := mr.Cells
	at, ok := cellTime(c["start"])
	r := point(&row{family: famMigration, task: "Migration", source: "Migration"}, at, ok)
	if end, hasEnd := cellTime(c["end"]); hasEnd {
		r.to = end
	} else if ok {
		r.to = time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC) // still running: nothing after the start is before its end
	}
	if n, ok := c["duration"].(int64); ok {
		r.took = &n
	}
	phase, nodes := cellStr(c["phase"]), orNotKnown(cellStr(c["sourceNode"]))+" → "+orNotKnown(cellStr(c["targetNode"]))
	switch phase {
	case "Succeeded":
		r.outcome, r.detail = "Succeeded", nodes
	case "Failed":
		r.outcome = "Failed"
	case "":
	default:
		r.outcome, r.detail = "In progress", nodes+", now at "+phase
	}
	if r.outcome == "Failed" || (phase != "Succeeded" && c["failureReason"] != nil) {
		r.outcome = "Failed"
		obj := d.migObj[mr.ID]
		if p := reached(obj); p != "" {
			r.detail = fmt.Sprintf("Failed after reaching %s: %s.", p, phaseMeaning[p])
		} else {
			r.detail = "Failed; how far it got is not known: the cluster recorded no phase changes."
		}
		if why := cellStr(c["failureReason"]); why != "" {
			r.detail += " The source said: " + why + "."
		}
	}
	const unknown = " Who started it is not known: " + whyHolder + "."
	switch cellStr(c["reason"]) {
	case "Evacuation":
		r.initiator = cluster
		r.basis = "A node drain or taint: KubeVirt's evacuation controller made this migration (its annotation or generated name). Who drained the node is not on the object."
	case "Workload update":
		r.initiator = cluster
		r.basis = "An automated workload update after an operator upgrade: KubeVirt's workload updater made this migration (its annotation or generated name)."
	case "Manual":
		r.basis = "Started with virtctl or the console: the generated name is the one KubeVirt's migrate call gives, which proves the tool, not the person." + unknown
	default:
		r.basis = "The migration object does not say what started it." + unknown
	}
	return r
}

func snapshotRow(sn tables.Row) *row {
	c := sn.Cells
	kind := cellStr(c["kind"])
	if kind == "VolumeSnapshot" && c["vmSnapshot"] != nil {
		return nil // a volume snapshot a VM snapshot made is part of that snapshot
	}
	at, ok := cellTime(c["created"])
	r := point(&row{family: famSnapshot, task: "Snapshot", source: "Snapshot", basis: noAudit}, at, ok)
	name := cellStr(c["name"])
	label := "Snapshot " + name
	if kind == "VolumeSnapshot" {
		label = "Volume snapshot " + name
	}
	switch {
	case c["error"] != nil || cellStr(c["phase"]) == "Failed":
		r.outcome, r.detail = "Failed", label
		if e := cellStr(c["error"]); e != "" {
			r.detail += ": " + e
		}
	case cellStr(c["ready"]) == "Ready":
		r.outcome, r.detail = "Succeeded", label
	default:
		r.outcome, r.detail = "In progress", label+" is not ready yet"
	}
	return r
}

func restoreRow(rr snapshot.Object) *row {
	at, ok := parse(rr.Str("metadata", "creationTimestamp"))
	complete, _ := rr.Map("status")["complete"].(bool)
	r := &row{task: "Restore", source: "Restore", basis: noAudit}
	from := "Restore from snapshot " + rr.Str("spec", "virtualMachineSnapshotName")
	switch {
	case complete:
		if t, has := parse(rr.Str("status", "restoreTime")); has {
			at, ok = t, true
		}
		r.outcome, r.detail = "Succeeded", from
	case restoreFailed(rr):
		r.outcome, r.detail = "Failed", from
	default:
		r.outcome, r.detail = "Not complete", from+" is not complete"
	}
	return point(r, at, ok)
}

func restoreFailed(rr snapshot.Object) bool {
	for _, c := range rr.List("status", "conditions") {
		if c.Str("type") == "Ready" && c.Str("status") == "False" && containsFold(c.Str("reason"), "fail") {
			return true
		}
	}
	return false
}
