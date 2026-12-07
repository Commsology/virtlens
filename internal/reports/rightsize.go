package reports

import (
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/notknown"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// Suggestion and lifecycle words, as the table's cells hold them.
const (
	fewerVCPUs   = "Fewer vCPUs"
	lessMemory   = "Less memory"
	within       = "Within threshold"
	stoppedLong  = "Stopped past the threshold"
	stoppedShort = "Stopped"
	stoppedSince = "Stopped, since not known"
	neverStarted = "Never started"
	notStopped   = "Not stopped"
	noSuggestion = "None"
)

// ageSlack is how far under the needed days a VM's data may fall and still count:
// the usage query looks at five-minute steps, so a VM that has been there the whole
// window can show up to one step less.
const ageSlack = 10 * time.Minute

// minCoveragePercent is the least share of the window's five-minute steps that
// must hold a sample before a CPU or memory suggestion is made.
const minCoveragePercent = 80

// queryFailed is the reason given when a usage query got no answer.
const queryFailed = "usage query failed or timed out"

// neverStartedWithin is how soon after a VM was made its Ready condition may last
// have changed for the VM to count as never started: a VM that has run changes it
// again when it starts and when it stops.
const neverStartedWithin = time.Minute

func rightsizeTable() tables.Table {
	const help = " Empty when the figures needed are not known; the Basis column says why."
	return tables.Table{
		ID:    Rightsize,
		Title: "Right-sizing",
		About: "One row is one VM. The table compares what each VM has with what it used over the window, and lists VMs that could have fewer vCPUs or less memory, or that have been stopped for a long time.",
		Columns: []tables.Column{
			{Key: "vm", Label: "VM", Type: tables.TypeLink, Default: true, Filter: tables.FilterText, Sort: true,
				LinkTable: "vms", LinkColumn: "name", Help: "Opens the VM in the VMs table.",
				Source: "The name column of the VMs table (metadata.name of the VirtualMachine).", Unknown: "Never. Every VM has a name."},
			{Key: "namespace", Label: "Namespace", Type: tables.TypeString, Default: true, Filter: tables.FilterEnum, Sort: true, Help: "The namespace the VM is in.",
				Source: "The namespace column of the VMs table (metadata.namespace of the VirtualMachine).", Unknown: "Never. Every VM has a namespace."},
			{Key: "status", Label: "Status", Type: tables.TypeBadge, Default: true, Filter: tables.FilterEnum, Sort: true, Help: "The VM's printable status as OpenShift reports it.",
				Source: "The status column of the VMs table: status.printableStatus of the VirtualMachine.", Unknown: "A dash when the VirtualMachine has no printable status."},
			{Key: "vcpus", Label: "vCPUs", Type: tables.TypeInt, Default: true, Filter: tables.FilterRange, Sort: true, Help: "The vCPUs the VM has now when it runs, or its configured vCPUs.",
				Source: "The vCPUs column of the VMs table: the running instance's status.currentCPUTopology when there is one, else the VM's configured vCPUs.", Unknown: "A dash when the VM has no running instance and its configured vCPUs cannot be worked out."},
			{Key: "cpuP95", Label: "CPU 95th percentile", Type: tables.TypeCores, Unit: "cores", Filter: tables.FilterRange, Sort: true,
				Help:   "The CPU the VM used, in cores, that it stayed under for 95 % of the window, read in five-minute steps." + help,
				Source: "The 95th percentile of the VM's CPU use in cores, from Prometheus over the report's window, read in five-minute steps. Only for a VM that is Running or Migrating.", Unknown: "Empty (shown as a dash) for a VM that is not running, when usage could not be read, when Prometheus has no series or too little data for the VM, or when the CPU query failed. The Basis column says why."},
			{Key: "cpuP95Percent", Label: "CPU 95th percentile %", Type: tables.TypeRatio, Default: true, Filter: tables.FilterRange, Sort: true,
				Help:   "The 95th percentile as a percent of the VM's vCPUs." + help,
				Source: "The CPU 95th percentile divided by the VM's vCPUs from the VMs table, as a percent.", Unknown: "A dash when the CPU 95th percentile is not known or the VM's vCPUs are not known."},
			{Key: "memory", Label: "Memory", Type: tables.TypeBytes, Unit: "bytes", Default: true, Filter: tables.FilterRange, Sort: true,
				Help:   "The guest's memory.",
				Source: "The memory column of the VMs table: the running guest's status.memory.guestCurrent when there is one, else the VM's configured memory.", Unknown: "A dash when the VM has no running instance and its configured memory cannot be worked out."},
			{Key: "memUsed", Label: "Memory used (average)", Type: tables.TypeBytes, Unit: "bytes", Filter: tables.FilterRange, Sort: true,
				Help:   "The memory in use inside the guest, averaged over the window: the guest's total minus its MemAvailable, from its own counters. Never the size of the VM's process on the host." + help,
				Source: "The guest's own counters from Prometheus: its total memory minus its MemAvailable, averaged over the report's window. Only for a VM that is Running or Migrating.", Unknown: "Empty (shown as a dash) for a VM that is not running, when usage could not be read, when Prometheus has too little data for the VM, or when the guest reports no memory counters. The Basis column says why."},
			{Key: "memUsedPercent", Label: "Memory used %", Type: tables.TypeRatio, Default: true, Filter: tables.FilterRange, Sort: true,
				Help:   "The average memory used as a percent of the guest's memory." + help,
				Source: "The average memory used divided by the VM's memory from the VMs table, as a percent.", Unknown: "A dash when the average memory used is not known or the VM's memory is not known."},
			{Key: "vcpuSuggestion", Label: "vCPU suggestion", Type: tables.TypeBadge, Filter: tables.FilterEnum, Sort: true,
				Help:   "Fewer vCPUs when the 95th percentile is less than the CPU line, which is VirtLens's own threshold." + help,
				Source: "Rule: Fewer vCPUs when the CPU 95th percentile is less than the CPU line (a share of the VM's vCPUs) and the VM has more than one vCPU; otherwise Within threshold.", Unknown: "A dash when the VM is not running, or when its CPU 95th percentile or its vCPUs are not known."},
			{Key: "memorySuggestion", Label: "Memory suggestion", Type: tables.TypeBadge, Filter: tables.FilterEnum, Sort: true,
				Help:   "Less memory when the average memory used is less than the memory line, which is VirtLens's own threshold." + help,
				Source: "Rule: Less memory when the average memory used is less than the memory line (a share of the VM's memory); otherwise Within threshold.", Unknown: "A dash when the VM is not running, or when its average memory used or its memory are not known."},
			{Key: "lifecycle", Label: "Stopped state", Type: tables.TypeBadge, Filter: tables.FilterEnum, Sort: true,
				Help:   "Whether a stopped VM has been stopped for longer than the threshold, worked out from when its Ready condition last changed, or never started: its Ready condition has not changed since it was made. Stopped, since not known when the cluster gives no such time.",
				Source: "Worked out for a VM whose status is Stopped from the time the VirtualMachine's Ready condition (status.conditions) last changed to False, and from the VM's creation time. Any other VM is Not stopped.", Unknown: "Never. The column always holds a word; Stopped, since not known is the word for a stopped VM with no usable time."},
			{Key: "stoppedFor", Label: "Stopped for", Type: tables.TypeDuration, Unit: "seconds", Filter: tables.FilterRange, Sort: true,
				Help:   "Time since a stopped VM's Ready condition last changed. Empty for a VM that is not stopped, one never started, and one with no such time.",
				Source: "The time the cluster snapshot was taken minus the lastTransitionTime of the VirtualMachine's Ready condition, for a stopped VM.", Unknown: "Empty (shown as a dash) for a VM that is not stopped, one never started, and a stopped VM with no usable Ready condition time."},
			{Key: "suggestions", Label: "Suggestions", Type: tables.TypeString, Default: true, Filter: tables.FilterText, Sort: true,
				Help:   "Every suggestion for the VM, or None. Empty when a figure needed to judge a running VM is not known.",
				Source: "Every suggestion for the VM joined: Stopped past the threshold, Never started, Fewer vCPUs, Less memory. None when there is none.", Unknown: "A dash when the VM is running and a figure needed to judge it is not known and no suggestion was found."},
			{Key: "basis", Label: "Basis", Type: tables.TypeString, Default: true, Filter: tables.FilterText, Sort: true,
				Help:   "How much data the suggestions rest on, or why they cannot be made.",
				Source: "A sentence the report writes: how much usage data the suggestions rest on, or why they cannot be made.", Unknown: "Never. Every row has a sentence."},
		},
		Needs: snapshot.ResVMs,
		Rows:  rightsizeRows,
		Note:  rightsizeNote,
	}
}

// usageState is what the usage sample as a whole allows.
type usageState struct {
	u *metrics.Sample
	// block says why no VM can be assessed, "" when some can.
	block string
	// short says the block is Prometheus keeping less history than the report needs.
	short bool
}

func usageStateOf(s *snapshot.Snapshot, cfg Settings) usageState {
	var u *metrics.Sample
	if s != nil {
		u = s.Usage
	}
	st := usageState{u: u}
	days := plural(cfg.WindowDays, "day", "days")
	switch {
	case u == nil:
		st.block = "Usage over the last " + days + " was not read."
	case u.Loading:
		st.block = "Usage over the last " + days + " is being read in the background; reload in a minute."
	case u.State == metrics.Unreachable:
		st.block = "Prometheus could not be read for usage: " + u.Reason
	case u.State == metrics.NoData:
		st.block = "Prometheus has no usage to show: " + u.Reason
	default:
		need := neededAge(cfg)
		if keep, ok := u.Retention(); ok && keep < need {
			st.short = true
			st.block = metrics.ShortHistory(keep, metrics.Need{Days: cfg.MinDataDays, For: "right-sizing"})
		}
	}
	return st
}

func neededAge(cfg Settings) time.Duration {
	return time.Duration(cfg.MinDataDays)*24*time.Hour - ageSlack
}

func rightsizeNote(s *snapshot.Snapshot) string {
	var parts []string
	if n := scopeOf(s); n != "" {
		parts = append(parts, n)
	}
	if s != nil && s.Usage != nil && s.Usage.State == metrics.Connected && s.Usage.Reason != "" {
		parts = append(parts, s.Usage.Reason)
	}
	if st := usageStateOf(s, Current()); st.block != "" {
		parts = append(parts, st.block+" The CPU and memory columns show –.")
		if st.short {
			parts = append(parts, s.HistoryAdvice())
		}
	}
	return strings.Join(parts, " ")
}

func rightsizeRows(s *snapshot.Snapshot) []tables.Row {
	if s == nil {
		return nil
	}
	cfg := Current()
	st := usageStateOf(s, cfg)
	var rows []tables.Row
	for _, r := range vmRows(s) {
		rows = append(rows, rightsizeRow(s, cfg, st, r))
	}
	return rows
}

func rightsizeRow(s *snapshot.Snapshot, cfg Settings, st usageState, r tables.Row) tables.Row {
	ns, name, status := str(r.Cells["namespace"]), str(r.Cells["name"]), str(r.Cells["status"])
	vcpus, hasVCPUs := num(r.Cells["vcpus"])
	mem, hasMem := num(r.Cells["memory"])
	c := map[string]tables.Cell{
		"vm": name, "namespace": ns, "status": r.Cells["status"], "vcpus": r.Cells["vcpus"], "memory": r.Cells["memory"],
		"cpuP95": nil, "cpuP95Percent": nil, "memUsed": nil, "memUsedPercent": nil, "vcpuSuggestion": nil, "memorySuggestion": nil,
	}
	life, since := lifecycleOf(s, cfg, ns, name, status)
	c["lifecycle"] = life
	c["stoppedFor"] = nil
	if since != nil {
		c["stoppedFor"] = int64(since.Seconds())
	}
	var found []string
	switch life {
	case stoppedLong, neverStarted:
		found = append(found, life)
	}
	var basis string
	assessable := status == "Running" || status == "Migrating"
	unknown := false
	switch {
	case !assessable:
		basis = "Not running now, so no CPU or memory suggestion."
	case st.block != "":
		basis, unknown = st.block, true
	default:
		basis, unknown = assess(c, st.u, cfg, ns, name, vcpus, hasVCPUs, mem, hasMem)
		if c["vcpuSuggestion"] == fewerVCPUs {
			found = append(found, fewerVCPUs)
		}
		if c["memorySuggestion"] == lessMemory {
			found = append(found, lessMemory)
		}
	}
	switch {
	case len(found) > 0:
		c["suggestions"] = strings.Join(found, "; ")
	case unknown:
		c["suggestions"] = nil
	default:
		c["suggestions"] = noSuggestion
	}
	c["basis"] = basis
	return tables.Row{ID: r.ID, Cells: c}
}

// assess fills the CPU and memory cells of a VM that is running, from the usage
// sample. It returns the basis sentence and whether any figure the VM needs is
// not known.
func assess(c map[string]tables.Cell, u *metrics.Sample, cfg Settings, ns, name string, vcpus int64, hasVCPUs bool, mem int64, hasMem bool) (string, bool) {
	age, ok := u.DataAge(ns, name)
	if !ok && u.QueryFailed("u3-data-age", ns) {
		return "A " + queryFailed + ", so the days of data are not known.", true
	}
	if !ok {
		return "Prometheus has no usage series for this VM over the window.", true
	}
	if age < neededAge(cfg) {
		return metrics.FormatDays(age) + " days of data, fewer than the " + strconv.Itoa(cfg.MinDataDays) + " needed.", true
	}
	cov, ok := u.Coverage(ns, name)
	if !ok && u.QueryFailed("u5-coverage", ns) {
		return "A " + queryFailed + ", so how much of the window holds samples is not known.", true
	}
	if !ok {
		return "Prometheus gives no coverage figure for this VM, so how much of the window holds samples is not known.", true
	}
	// Rounded down, so a figure just under the line never reads as the line.
	percent := int(cov*100 + 1e-9)
	if percent < minCoveragePercent {
		return "not enough data (" + strconv.Itoa(percent) + " % of the window), fewer than the " + strconv.Itoa(minCoveragePercent) + " % needed.", true
	}
	basis := "Samples cover " + strconv.Itoa(percent) + " % of the " + strconv.Itoa(cfg.WindowDays) + "-day window"
	unknown := false
	if p95, ok := u.CPUP95(ns, name); !ok {
		unknown = true
		if u.QueryFailed("u1-cpu-p95", ns) {
			basis += "; the CPU " + queryFailed
		} else {
			basis += "; no CPU figure"
		}
	} else {
		mc := int64(math.Round(p95 * 1000))
		c["cpuP95"] = mc
		if hasVCPUs && vcpus > 0 {
			c["cpuP95Percent"] = int64(math.Round(float64(mc) * 10 / float64(vcpus)))
			c["vcpuSuggestion"] = within
			// Whole millicores against whole percent of the vCPUs, so the line is exact.
			// A VM with one vCPU has none to give back.
			if vcpus > 1 && mc*100 < int64(cfg.CPUPercent)*vcpus*1000 {
				c["vcpuSuggestion"] = fewerVCPUs
			}
		} else {
			unknown = true
			basis += "; the VM's vCPUs are not known"
		}
	}
	if used, ok := u.MemoryAverage(ns, name); !ok {
		unknown = true
		if u.QueryFailed("u2-mem-avg", ns) {
			basis += "; the memory " + queryFailed + ", so memory is not judged"
		} else {
			basis += "; the guest reports no memory counters, so memory is not judged"
		}
	} else {
		b := int64(math.Round(used))
		c["memUsed"] = b
		if hasMem && mem > 0 {
			c["memUsedPercent"] = int64(math.Round(float64(b) * 10000 / float64(mem)))
			c["memorySuggestion"] = within
			if b*100 < int64(cfg.MemoryPercent)*mem {
				c["memorySuggestion"] = lessMemory
			}
		} else {
			unknown = true
			basis += "; the guest's memory is not known"
		}
	}
	return basis, unknown
}

// lifecycleOf says whether the VM is stopped and for how long. The time comes
// from the VM's Ready condition: the moment it last went from True to False is
// when the instance went away. A VM that has never run keeps the time of its
// creation, so a change within a minute of creation is "never started". A stopped
// VM with no such condition is "Stopped, since not known", never guessed from its
// creation date.
func lifecycleOf(s *snapshot.Snapshot, cfg Settings, ns, name, status string) (string, *time.Duration) {
	if status != "Stopped" {
		return notStopped, nil
	}
	vm := s.VM(ns, name)
	var changed time.Time
	for _, cond := range vm.List("status", "conditions") {
		if cond.Str("type") == "Ready" && cond.Str("status") == "False" {
			changed, _ = time.Parse(time.RFC3339, cond.Str("lastTransitionTime"))
		}
	}
	if changed.IsZero() {
		return stoppedSince, nil
	}
	if made, err := time.Parse(time.RFC3339, vm.Str("metadata", "creationTimestamp")); err == nil {
		if gap := changed.Sub(made); gap >= 0 && gap < neverStartedWithin {
			return neverStarted, nil
		}
	}
	if s.TakenAt.IsZero() || s.TakenAt.Before(changed) {
		return stoppedSince, nil
	}
	d := s.TakenAt.Sub(changed)
	if d > time.Duration(cfg.StoppedDays)*24*time.Hour {
		return stoppedLong, &d
	}
	return stoppedShort, &d
}

func buildRightsize(s *snapshot.Snapshot) Report {
	cfg := Current()
	r := Report{Thresholds: []Threshold{
		{"cpu-percent", "Suggest fewer vCPUs when the 95th-percentile CPU use is less than", strconv.Itoa(cfg.CPUPercent), "% of the VM's vCPUs", "--rightsize-cpu-percent"},
		{"memory-percent", "Suggest less memory when the average guest memory in use is less than", strconv.Itoa(cfg.MemoryPercent), "% of the guest's memory", "--rightsize-memory-percent"},
		{"stopped-days", "Flag a VM stopped for more than", strconv.Itoa(cfg.StoppedDays), "days", "--rightsize-stopped-days"},
		{"window-days", "Read usage over the last", strconv.Itoa(cfg.WindowDays), "days", "--rightsize-window-days"},
		{"min-days", "Make a usage suggestion only for a VM with at least", strconv.Itoa(cfg.MinDataDays), "days of data", "--rightsize-min-days"},
	}, ThresholdsNote: "These are VirtLens's own thresholds, not a standard. Each is set by the flag beside it."}
	st := usageStateOf(s, cfg)
	var fewer, less, long, never, notAssessed, noTime, running, stoppedVMs, memNotAssessed int
	var notAssessedWhy, memNotAssessedWhy []string
	for _, row := range rightsizeRows(s) {
		c := row.Cells
		switch c["lifecycle"] {
		case stoppedLong:
			long++
		case neverStarted:
			never++
		case stoppedSince:
			noTime++
		}
		if c["vcpuSuggestion"] == fewerVCPUs {
			fewer++
		}
		if c["memorySuggestion"] == lessMemory {
			less++
		}
		if c["status"] == "Running" || c["status"] == "Migrating" {
			running++
			if c["vcpuSuggestion"] == nil {
				notAssessed++
				notAssessedWhy = append(notAssessedWhy, str(c["basis"]))
			}
			if c["memorySuggestion"] == nil {
				memNotAssessed++
				memNotAssessedWhy = append(memNotAssessedWhy, str(c["basis"]))
			}
		}
		if c["lifecycle"] != "Not stopped" {
			stoppedVMs++
		}
	}
	vmsWhy := vmsUnreadable(s)
	usage := func(id, label string, n int) Card {
		if vmsWhy != "" {
			return unknownCard(id, label, vmsWhy)
		}
		if st.block != "" {
			return unknownCard(id, label, st.block)
		}
		return Card{ID: id, Label: label, Value: known(n)}
	}
	stopped := func(id, label string, n int) Card {
		if vmsWhy != "" {
			return unknownCard(id, label, vmsWhy)
		}
		if id == "stopped-long" {
			return foundCard(id, label, n, stoppedVMs, noTime, vmNoun, "Each has no time for when it stopped, so how long it has been stopped is not known.")
		}
		return Card{ID: id, Label: label, Value: known(n)}
	}
	// found is a usage card that counts running VMs: the ones with no figure to judge by are left out and said so.
	found := func(id, label string, n, unknown int, why []string) Card {
		c := usage(id, label, n)
		if c.Value == nil {
			return c
		}
		return foundCard(id, label, n, running, unknown, vmNoun, notknown.Reasons(why...))
	}
	r.Summary = Summary{Cards: []Card{
		found("fewer-vcpus", "VMs that could have fewer vCPUs", fewer, notAssessed, notAssessedWhy),
		found("less-memory", "VMs that could have less memory", less, memNotAssessed, memNotAssessedWhy),
		stopped("stopped-long", "VMs stopped past the threshold", long),
		stopped("never-started", "VMs never started", never),
		usage("not-assessed", "Running VMs with no CPU figure", notAssessed),
	}, Lists: []List{}}
	return r
}
