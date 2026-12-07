// Package dashboard computes the estate-at-a-glance cards and chart series from
// a snapshot, through the table registry, so that every number on the dashboard
// is a count of rows in a table the page can open with a filter.
package dashboard

import (
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/reports"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// Card is one headline number. Value is nil when it is not known; Reason then
// says why. Href opens the table the number counts.
type Card struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Value  *int64 `json:"value"`
	Total  *int64 `json:"total,omitempty"`
	Reason string `json:"reason,omitempty"`
	Note   string `json:"note,omitempty"`
	Href   string `json:"href,omitempty"`
}

// Point is one bar. Href is empty when no table filter can select its rows.
type Point struct {
	Label string  `json:"label"`
	Group string  `json:"group,omitempty"`
	Value float64 `json:"value"`
	Href  string  `json:"href,omitempty"`
	// Opens says what the link opens when that is not just the rows the bar counts.
	Opens string `json:"opens,omitempty"`
}

// Chart is one series. State is "ok" or "unknown"; an unknown chart has no points.
type Chart struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Unit   string `json:"unit,omitempty"`
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"`
	Note   string `json:"note,omitempty"`
	// Loading marks an unknown chart whose figures wait only for the first metrics reading, so the page can show a
	// dash and keep Reason out of the way instead of printing it.
	Loading bool    `json:"loading,omitempty"`
	Points  []Point `json:"points"`
}

// Dashboard is the whole answer.
type Dashboard struct {
	Cards  []Card  `json:"cards"`
	Charts []Chart `json:"charts"`
	// Notices are sentences about what the whole page leaves out, such as
	// Prometheus keeping less history than availability and right-sizing need.
	Notices []string `json:"notices"`
	// MetricsLoading is true while the first metrics reading is still running. The page says so once; the cards
	// and charts do not repeat it.
	MetricsLoading bool `json:"metricsLoading,omitempty"`
}

// ownThreshold ends the note of everything that uses a line VirtLens drew itself.
const ownThreshold = "VirtLens's own threshold, not a standard."

// scopeNote says whose objects a limited user's count covers.
func scopeNote(s *snapshot.Snapshot) string {
	if s != nil && !s.Scope.FullRead {
		return "In the namespaces you can read."
	}
	return ""
}

const (
	day = 86400
	// A node is busy at 75 % real CPU use or more; it needs attention at 80 %
	// real CPU use, or when 90 % of its allocatable memory is committed to VMs.
	cpuBusy                = 7500 // hundredths of a percent, as the nodes table holds them
	cpuAttentionFraction   = 0.80
	memoryAttentionPercent = 90 // percent of allocatable memory
)

// A VM in one of these states has an instance that holds its vCPUs on a node.
var instanceStatuses = []string{"Running", "Migrating", "Paused"}
var holdsInstance = map[string]bool{"Running": true, "Migrating": true, "Paused": true}

// input is one table's rows and what is known about them.
type input struct {
	rows   []tables.Row
	note   string
	reason string // set when the table cannot be read at all
}

func (in input) unreadable() bool { return in.reason != "" }

func table(s *snapshot.Snapshot, id string) input {
	t, ok := tables.Get(id)
	if !ok {
		if id == "findings" {
			return input{reason: "Health checks are not available yet."}
		}
		return input{reason: fmt.Sprintf("The %s table is not available in this version of VirtLens.", id)}
	}
	st := t.State(s)
	if st.Kind == tables.StateRefused || st.Kind == tables.StateNotInstalled {
		return input{reason: st.Message}
	}
	// The page says once that metrics are loading (Dashboard.MetricsLoading); a table's own sentence is not repeated.
	note := strings.TrimSpace(strings.ReplaceAll(st.Message, metrics.LoadingProblem, ""))
	return input{rows: t.Rows(s), note: note}
}

func metricsLoading(s *snapshot.Snapshot) bool {
	return s != nil && s.Metrics != nil && s.Metrics.Loading
}

// unknownForMetrics is an unknown chart whose figures come from the metrics reading. While that reading is still
// running it also carries the note it will have once drawn, so the card does not change size when the bars arrive.
func unknownForMetrics(s *snapshot.Snapshot, id, title, unit, reason, note string) Chart {
	c := unknownChart(id, title, unit, reason)
	if c.Loading = metricsLoading(s); c.Loading {
		c.Note = note
	}
	return c
}

func str(c tables.Cell) (string, bool) { v, ok := c.(string); return v, ok }
func num(c tables.Cell) (int64, bool)  { v, ok := c.(int64); return v, ok }

// esc escapes a value for a query string and keeps a comma readable, as the page's own addresses do.
func esc(v string) string {
	return strings.NewReplacer("+", "%20", "%2C", ",").Replace(url.QueryEscape(v))
}

// eqFilter writes a filter on one value. A backslash escapes the next character of a
// filter value (`\,` is a comma, `\\` a backslash), as the table API reads it.
func eqFilter(col, v string) string {
	return col + ":eq:" + strings.NewReplacer(`\`, `\\`, ",", `\,`).Replace(v)
}

func href(tableID string, filters ...string) string {
	h := "/" + tableID
	for i, f := range filters {
		sep := "&"
		if i == 0 {
			sep = "?"
		}
		h += sep + "filter=" + strings.ReplaceAll(esc(f), "%3A", ":")
	}
	return h
}

func withSort(h, sort string) string {
	if strings.Contains(h, "?") {
		return h + "&sort=" + sort
	}
	return h + "?sort=" + sort
}

func i64(n int) *int64 { v := int64(n); return &v }

func unknownCard(id, label, reason string) Card { return Card{ID: id, Label: label, Reason: reason} }

func unknownChart(id, title, unit, reason string) Chart {
	return Chart{ID: id, Title: title, Unit: unit, State: "unknown", Reason: reason, Points: []Point{}}
}

func okChart(id, title, unit, note string, pts []Point) Chart {
	if pts == nil {
		pts = []Point{}
	}
	return Chart{ID: id, Title: title, Unit: unit, State: "ok", Note: note, Points: pts}
}

func joinNotes(parts ...string) string {
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, " ")
}

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

// Build computes the dashboard from what one user may read.
func Build(s *snapshot.Snapshot) Dashboard {
	vms, nodes, snaps, pvcs := table(s, "vms"), table(s, "nodes"), table(s, "snapshots"), table(s, "pvcs")
	scope := scopeNote(s)
	d := Dashboard{Cards: []Card{}, Charts: []Chart{}, Notices: historyNotices(s), MetricsLoading: metricsLoading(s)}
	d.Cards = append(d.Cards, vmCards(s, vms)...)
	d.Cards = append(d.Cards, nodesCard(nodes), oldSnapshotsCard(s, snaps), findingsCard(s))
	d.Charts = append(d.Charts, countBy("vmsByStatus", "VMs by status", vms, "vms", "status", "Status not known", scope))
	d.Charts = append(d.Charts, perNodeCharts(s, vms, nodes)...)
	d.Charts = append(d.Charts,
		snapshotsByAge(s, snaps),
		findingsChart(s),
		nodesByLoad(s, nodes),
		nodesNeedingAttention(s, nodes),
		countBy("pvcsPerClass", "PVCs per storage class", pvcs, "pvcs", "storageClass", "No storage class", scope),
		countBy("pvcStatus", "PVC status", pvcs, "pvcs", "status", "Status not known", scope),
	)
	return d
}

// historyNotices says when Prometheus keeps less history than the reports that
// need it: availability over 30 days (D15) and right-sizing over its minimum.
// It says nothing while the metrics are unread or unreachable, because the
// cards and charts already say that; it says so when only retention is unknown.
func historyNotices(s *snapshot.Snapshot) []string {
	out := []string{}
	if s == nil || s.Metrics == nil || s.Metrics.Loading || s.Metrics.State != metrics.Connected {
		return out
	}
	held, ok := s.Metrics.Retention()
	if !ok {
		return append(out, "How much history Prometheus keeps is not known, so whether availability and right-sizing have enough data is not known. A reading that has not got it, such as a user limited to their own namespaces or a recorded bundle, cannot say.")
	}
	var unmet []metrics.Need
	if held < metrics.AvailabilityWindow-retentionSlack {
		unmet = append(unmet, metrics.Need{Days: int(metrics.AvailabilityWindow / (24 * time.Hour)), For: "availability"})
	}
	if rs := reports.Current().MinDataDays; held < time.Duration(rs)*24*time.Hour-retentionSlack {
		unmet = append(unmet, metrics.Need{Days: rs, For: "right-sizing"})
	}
	if len(unmet) == 0 {
		return out
	}
	return append(out, metrics.ShortHistory(held, unmet...)+" "+s.HistoryAdvice())
}

// retentionSlack is one subquery step: a Prometheus that holds the whole
// window reads a step short.
const retentionSlack = 5 * time.Minute

func vmCards(s *snapshot.Snapshot, vms input) []Card {
	labels := [][2]string{{"totalVMs", "Total VMs"}, {"runningVMs", "Running"}, {"stoppedVMs", "Stopped"}, {"vcpusAllocated", "vCPUs allocated"}}
	if vms.unreadable() {
		out := make([]Card, len(labels))
		for i, l := range labels {
			out[i] = unknownCard(l[0], l[1], vms.reason)
		}
		return out
	}
	running, stopped, held := 0, 0, 0
	var vcpus int64
	unsized := 0
	for _, r := range vms.rows {
		st, _ := str(r.Cells["status"])
		switch st {
		case "Running":
			running++
		case "Stopped":
			stopped++
		}
		if holdsInstance[st] {
			held++
			if n, ok := num(r.Cells["vcpus"]); ok {
				vcpus += n
			} else {
				unsized++
			}
		}
	}
	scope := scopeNote(s)
	cpu := Card{ID: "vcpusAllocated", Label: "vCPUs allocated", Value: &vcpus, Href: withSort(href("vms", "status:in:"+strings.Join(instanceStatuses, ",")), "vcpus:desc"),
		Note: joinNotes("Of VMs that have a running instance.", scope)}
	if unsized > 0 {
		cpu.Note = joinNotes(cpu.Note, fmt.Sprintf("%s no vCPU figure and are not added in.", plural(unsized, "VM has", "VMs have")))
		if unsized == held {
			cpu.Value, cpu.Reason = nil, "No VM with a running instance has a vCPU figure."
		}
	}
	return []Card{
		{ID: "totalVMs", Label: "Total VMs", Value: i64(len(vms.rows)), Note: joinNotes(vms.note, scope), Href: "/vms"},
		{ID: "runningVMs", Label: "Running", Value: i64(running), Note: scope, Href: href("vms", "status:eq:Running")},
		{ID: "stoppedVMs", Label: "Stopped", Value: i64(stopped), Note: scope, Href: href("vms", "status:eq:Stopped")},
		cpu,
	}
}
func nodesCard(nodes input) Card {
	if nodes.unreadable() {
		return unknownCard("nodesReady", "Nodes ready", nodes.reason)
	}
	// Ready is the status "Ready" exactly, so that the card's link (status eq Ready)
	// opens the nodes it counts. A cordoned node reads "Ready, cordoned" and is named in a note.
	ready, cordoned, unknown := 0, 0, 0
	for _, r := range nodes.rows {
		st, ok := str(r.Cells["status"])
		switch {
		case !ok:
			unknown++
		case st == "Ready":
			ready++
		case st == "Ready, cordoned":
			cordoned++
		}
	}
	c := Card{ID: "nodesReady", Label: "Nodes ready", Value: i64(ready), Total: i64(len(nodes.rows)), Href: href("nodes", "status:eq:Ready"), Note: nodes.note}
	if cordoned > 0 {
		c.Note = joinNotes(c.Note, fmt.Sprintf("%s cordoned (ready, but not accepting new VMs), so not counted here.", plural(cordoned, "node is", "nodes are")))
	}
	if unknown > 0 {
		c.Note = joinNotes(c.Note, fmt.Sprintf("%s report no status and are not counted ready.", plural(unknown, "node", "nodes")))
	}
	return c
}

// An age in seconds. Bucket edges are inclusive on both ends of a whole second,
// so a table filter of the same two numbers selects the same rows.
var ageBuckets = []struct {
	label  string
	lo, hi int64 // hi < 0: no upper edge
}{
	{"< 1 day", 0, day - 1}, {"1–7 days", day, 7 * day}, {"7–30 days", 7*day + 1, 30 * day}, {"> 30 days", 30*day + 1, -1},
}

func ageFilters(lo, hi int64) []string {
	var f []string
	if lo > 0 {
		f = append(f, fmt.Sprintf("age:gte:%d", lo))
	}
	if hi >= 0 {
		f = append(f, fmt.Sprintf("age:lte:%d", hi))
	}
	return f
}

func ageNote(unknown int) string {
	if unknown == 0 {
		return ""
	}
	return fmt.Sprintf("%s no known age and are not counted.", plural(unknown, "snapshot has", "snapshots have"))
}

func snapshotsByAge(s *snapshot.Snapshot, in input) Chart {
	const id, title = "snapshotsByAge", "Snapshots by age"
	if in.unreadable() {
		return unknownChart(id, title, "snapshots", in.reason)
	}
	counts := make([]float64, len(ageBuckets))
	unknown := 0
	for _, r := range in.rows {
		age, ok := num(r.Cells["age"])
		if !ok {
			unknown++
			continue
		}
		for i, b := range ageBuckets {
			if age >= b.lo && (b.hi < 0 || age <= b.hi) {
				counts[i]++
			}
		}
	}
	if unknown > 0 && unknown == len(in.rows) {
		return unknownChart(id, title, "snapshots", "No snapshot has a known age.")
	}
	pts := make([]Point, len(ageBuckets))
	for i, b := range ageBuckets {
		pts[i] = Point{Label: b.label, Value: counts[i], Href: href("snapshots", ageFilters(b.lo, b.hi)...)}
	}
	return okChart(id, title, "snapshots", joinNotes(in.note, scopeNote(s), ageNote(unknown), "Bands of 1, 7 and 30 days. "+ownThreshold), pts)
}

func oldSnapshotsCard(s *snapshot.Snapshot, in input) Card {
	const id, label = "oldSnapshots", "Old snapshots"
	if in.unreadable() {
		return unknownCard(id, label, in.reason)
	}
	old, unknown := 0, 0
	for _, r := range in.rows {
		age, ok := num(r.Cells["age"])
		switch {
		case !ok:
			unknown++
		case age > 30*day:
			old++
		}
	}
	if unknown > 0 && unknown == len(in.rows) {
		return unknownCard(id, label, "No snapshot has a known age.")
	}
	return Card{ID: id, Label: label, Value: i64(old), Href: href("snapshots", "age:gte:"+fmt.Sprint(30*day+1)),
		Note: joinNotes("Older than 30 days. "+ownThreshold, scopeNote(s), ageNote(unknown))}
}

// countBy counts rows by the value of an enum column, largest first.
func countBy(id, title string, in input, tableID, col, noValue, scope string) Chart {
	if in.unreadable() {
		return unknownChart(id, title, tableID, in.reason)
	}
	counts := map[string]int{}
	none := 0
	for _, r := range in.rows {
		if v, ok := str(r.Cells[col]); ok {
			counts[v]++
		} else {
			none++
		}
	}
	pts := make([]Point, 0, len(counts)+1)
	for v, n := range counts {
		pts = append(pts, Point{Label: v, Value: float64(n), Href: href(tableID, eqFilter(col, v))})
	}
	sortPoints(pts)
	if none > 0 {
		pts = append(pts, Point{Label: noValue, Value: float64(none)})
	}
	return okChart(id, title, tableID, joinNotes(in.note, scope), pts)
}

func sortPoints(pts []Point) {
	sort.Slice(pts, func(i, j int) bool {
		if pts[i].Value != pts[j].Value {
			return pts[i].Value > pts[j].Value
		}
		return pts[i].Label < pts[j].Label
	})
}

func nodeHref(name string) string { return href("nodes", eqFilter("name", name)) }

func loadReason(s *snapshot.Snapshot) string {
	switch {
	case s != nil && !s.Scope.FullRead:
		return "VirtLens knows which VMs run on a node only for a user who can read every namespace; your rights cover some."
	case s != nil && s.Refused(snapshot.ResVMIs):
		return s.NotListedBecause(snapshot.ResVMIs, "Your rights do not allow listing running VMs (virtualmachineinstances)") + ", so the VMs on each node are not known."
	}
	return "The running VMs could not be read, so the VMs on each node are not known."
}

// perNodeCharts are the VMs, vCPUs and memory on each node, added up from the VMs
// table's rows by the node each runs on: the bar's link opens exactly those rows.
// A full-read user's chart also lists nodes with no VM (a known zero); a limited
// user's lists only the nodes their own VMs run on, because their count of the
// others would be zero for want of looking.
func perNodeCharts(s *snapshot.Snapshot, vms, nodes input) []Chart {
	specs := []struct{ id, title, unit string }{
		{"vmsPerNode", "VMs per node", "VMs"}, {"vcpuPerNode", "vCPUs allocated per node", "vCPUs"}, {"memoryPerNode", "Memory allocated per node", "bytes"},
	}
	unknown := func(reason string) []Chart {
		out := make([]Chart, len(specs))
		for i, sp := range specs {
			out[i] = unknownChart(sp.id, sp.title, sp.unit, reason)
		}
		return out
	}
	if vms.unreadable() {
		return unknown(vms.reason)
	}
	if !s.IsMissing(snapshot.ResVMIs) && s.Refused(snapshot.ResVMIs) {
		return unknown(loadReason(s))
	}
	type tally struct {
		vms, vcpus, mem int64
		vcpuOK, memOK   bool
	}
	by := map[string]*tally{}
	if s != nil && s.Scope.FullRead && !nodes.unreadable() {
		for _, r := range nodes.rows {
			name, _ := str(r.Cells["name"])
			by[name] = &tally{vcpuOK: true, memOK: true}
		}
	}
	for _, r := range vms.rows {
		node, ok := str(r.Cells["node"])
		if !ok {
			continue
		}
		t := by[node]
		if t == nil {
			t = &tally{vcpuOK: true, memOK: true}
			by[node] = t
		}
		t.vms++
		if n, ok := num(r.Cells["vcpus"]); ok {
			t.vcpus += n
		} else {
			t.vcpuOK = false
		}
		if n, ok := num(r.Cells["memory"]); ok {
			t.mem += n
		} else {
			t.memOK = false
		}
	}
	scope := scopeNote(s)
	build := func(i int, value func(*tally) (int64, bool), opens string) Chart {
		sp := specs[i]
		var pts []Point
		skipped := 0
		for name, t := range by {
			v, ok := value(t)
			if !ok {
				skipped++
				continue
			}
			pts = append(pts, Point{Label: name, Value: float64(v), Href: href("vms", eqFilter("node", name)), Opens: fmt.Sprintf(opens, name)})
		}
		sortPoints(pts)
		note := joinNotes(vms.note, scope)
		if skipped > 0 {
			note = joinNotes(note, fmt.Sprintf("%s not shown: a VM on it has no figure.", plural(skipped, "node is", "nodes are")))
		}
		return okChart(sp.id, sp.title, sp.unit, note, pts)
	}
	return []Chart{
		build(0, func(t *tally) (int64, bool) { return t.vms, true }, "The VMs running on %s."),
		build(1, func(t *tally) (int64, bool) { return t.vcpus, t.vcpuOK }, "The VMs running on %s; their vCPUs add up to this bar."),
		build(2, func(t *tally) (int64, bool) { return t.mem, t.memOK }, "The VMs running on %s; their memory adds up to this bar."),
	}
}
func metricsReason(s *snapshot.Snapshot) string {
	m := (*metrics.Sample)(nil)
	if s != nil {
		m = s.Metrics
	}
	switch {
	case m == nil:
		return "VirtLens took no metrics reading, so real load is not known."
	case m.Loading:
		return "Metrics are still loading, so real load is not known yet."
	case m.State == metrics.Unreachable:
		return "Prometheus could not be read, so real load is not known: " + m.Reason
	case m.State == metrics.NoData:
		return "Prometheus has no data, so real load is not known: " + m.Reason
	}
	return "Prometheus holds no CPU figure for any node, so real load is not known."
}

var loadBuckets = []struct {
	label  string
	lo, hi int64 // hundredths of a percent; hi < 0: no upper edge
	filter []string
}{
	{"< 25 %", 0, 2499, []string{"cpuUsage:lte:24.99"}},
	{"25–50 %", 2500, 4999, []string{"cpuUsage:gte:25", "cpuUsage:lte:49.99"}},
	{"50–75 %", 5000, cpuBusy - 1, []string{"cpuUsage:gte:50", "cpuUsage:lte:74.99"}},
	{"≥ 75 %", cpuBusy, -1, []string{"cpuUsage:gte:75"}},
}

const loadBandsNote = "Bands: under 25 %, 25 to 50 %, 50 to 75 %, 75 % and over of real CPU use. " + ownThreshold

func nodesByLoad(s *snapshot.Snapshot, nodes input) Chart {
	const id, title, unit = "nodesByLoad", "Nodes by real CPU load", "nodes"
	if nodes.unreadable() {
		return unknownChart(id, title, unit, nodes.reason)
	}
	counts := make([]float64, len(loadBuckets))
	unknown := 0
	for _, r := range nodes.rows {
		v, ok := num(r.Cells["cpuUsage"])
		if !ok {
			unknown++
			continue
		}
		for i, b := range loadBuckets {
			if v >= b.lo && (b.hi < 0 || v <= b.hi) {
				counts[i]++
			}
		}
	}
	if len(nodes.rows) > 0 && unknown == len(nodes.rows) {
		return unknownForMetrics(s, id, title, unit, metricsReason(s), loadBandsNote)
	}
	pts := make([]Point, len(loadBuckets))
	for i, b := range loadBuckets {
		pts[i] = Point{Label: b.label, Value: counts[i], Href: href("nodes", b.filter...)}
	}
	note := nodes.note
	if unknown > 0 {
		note = joinNotes(note, fmt.Sprintf("%s no CPU reading and are not counted.", plural(unknown, "node has", "nodes have")))
	}
	note = joinNotes(note, loadBandsNote)
	return okChart(id, title, unit, note, pts)
}

const attentionNote = "A node is listed at 80 % real CPU use or 90 % of its allocatable memory committed. " + ownThreshold

func nodesNeedingAttention(s *snapshot.Snapshot, nodes input) Chart {
	const id, title, unit = "nodesNeedingAttention", "Nodes needing attention", "%"
	if nodes.unreadable() {
		return unknownChart(id, title, unit, nodes.reason)
	}
	type hit struct {
		name     string
		cpu, mem *float64
	}
	var hits []hit
	cpuKnown, memKnown := 0, 0
	for _, r := range nodes.rows {
		name, _ := str(r.Cells["name"])
		h := hit{name: name}
		over := false
		// Unrounded: 79.996 % is not 80 %, and 89.6 % is not 90 %.
		if frac, ok := tables.NodeCPUUsage(s, name); ok {
			cpuKnown++
			p := frac * 100
			h.cpu = &p
			over = over || frac >= cpuAttentionFraction
		}
		alloc, aok := num(r.Cells["memAllocated"])
		avail, vok := num(r.Cells["memAllocatable"])
		if aok && vok && avail > 0 {
			memKnown++
			p := float64(alloc) * 100 / float64(avail)
			h.mem = &p
			over = over || alloc*100 >= memoryAttentionPercent*avail
		}
		if over {
			hits = append(hits, h)
		}
	}
	if len(nodes.rows) > 0 && cpuKnown == 0 && memKnown == 0 {
		return unknownForMetrics(s, id, title, unit, metricsReason(s)+" "+loadReason(s), attentionNote)
	}
	score := func(h hit) float64 {
		best := 0.0
		for _, p := range []*float64{h.cpu, h.mem} {
			if p != nil && *p > best {
				best = *p
			}
		}
		return best
	}
	sort.Slice(hits, func(i, j int) bool {
		if a, b := score(hits[i]), score(hits[j]); a != b {
			return a > b
		}
		return hits[i].name < hits[j].name
	})
	pts := []Point{}
	for _, h := range hits {
		if h.cpu != nil {
			pts = append(pts, Point{Label: h.name, Group: "CPU used", Value: *h.cpu, Href: nodeHref(h.name), Opens: "The node: " + h.name + "."})
		}
		if h.mem != nil {
			pts = append(pts, Point{Label: h.name, Group: "Memory committed", Value: *h.mem, Href: nodeHref(h.name), Opens: "The node: " + h.name + "."})
		}
	}
	note := nodes.note
	if cpuKnown < len(nodes.rows) {
		note = joinNotes(note, fmt.Sprintf("Real CPU use is not known for %s, so they are judged on memory alone.", plural(len(nodes.rows)-cpuKnown, "node", "nodes")))
	}
	if memKnown < len(nodes.rows) {
		note = joinNotes(note, fmt.Sprintf("Committed memory is not known for %s, so they are judged on CPU use alone.", plural(len(nodes.rows)-memKnown, "node", "nodes")))
	}
	note = joinNotes(note, attentionNote)
	return okChart(id, title, unit, note, pts)
}

// The findings are read through the table registry: the health checks add a
// "findings" table with a severity column, and until that table exists there is
// nothing to count and the dashboard says so.
func severityCounts(s *snapshot.Snapshot) (counts map[string]int, order []string, total int, reason string) {
	in := table(s, "findings")
	if in.unreadable() {
		return nil, nil, 0, in.reason
	}
	counts = map[string]int{}
	for _, r := range in.rows {
		sev, ok := str(r.Cells["severity"])
		if !ok {
			sev = "unknown"
		}
		counts[sev]++
	}
	rank := map[string]int{"error": 0, "warning": 1, "info": 2}
	for sev := range counts {
		order = append(order, sev)
	}
	sort.Slice(order, func(i, j int) bool {
		ri, iok := rank[order[i]]
		rj, jok := rank[order[j]]
		switch {
		case iok && jok:
			return ri < rj
		case iok != jok:
			return iok
		}
		return order[i] < order[j]
	})
	return counts, order, len(in.rows), ""
}

func findingsCard(s *snapshot.Snapshot) Card {
	_, _, total, reason := severityCounts(s)
	if reason != "" {
		return unknownCard("findings", "Findings", reason)
	}
	return Card{ID: "findings", Label: "Findings", Value: i64(total), Href: "/health"}
}

func findingsChart(s *snapshot.Snapshot) Chart {
	const id, title = "findingsBySeverity", "Findings by severity"
	counts, order, _, reason := severityCounts(s)
	if reason != "" {
		return unknownChart(id, title, "findings", reason)
	}
	pts := make([]Point, 0, len(order))
	for _, sev := range order {
		p := Point{Label: strings.ToUpper(sev[:1]) + sev[1:], Value: float64(counts[sev])}
		if sev != "unknown" {
			p.Href = "/health?severity=" + esc(sev)
		}
		pts = append(pts, p)
	}
	return okChart(id, title, "findings", "", pts)
}
