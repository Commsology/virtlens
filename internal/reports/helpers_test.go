package reports_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/metrics/fakeprom"
	"github.com/neil1taylor/virtlens/internal/reports"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// now is when every test snapshot was taken.
var now = time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)

const gib = int64(1) << 30

func parse(t *testing.T, items ...string) []snapshot.Object {
	t.Helper()
	var out []snapshot.Object
	for _, s := range items {
		var o snapshot.Object
		if err := json.Unmarshal([]byte(s), &o); err != nil {
			t.Fatalf("%v: %s", err, s)
		}
		out = append(out, o)
	}
	return out
}

// runningVM is a running VM with a fixed shape: sockets x 1 core x 1 thread, mem guest memory.
func runningVM(ns, name string, vcpus int, mem, node, osName string) (vm, vmi string) {
	vm = fmt.Sprintf(`{"metadata":{"name":%q,"namespace":%q,"creationTimestamp":"2026-01-01T00:00:00Z"},"spec":{"runStrategy":"Always","template":{"spec":{"domain":{"cpu":{"sockets":%d,"cores":1,"threads":1},"memory":{"guest":%q}}}}},"status":{"printableStatus":"Running"}}`, name, ns, vcpus, mem)
	guest := ""
	if osName != "" {
		guest = fmt.Sprintf(`,"guestOSInfo":{"prettyName":%q}`, osName)
	}
	vmi = fmt.Sprintf(`{"metadata":{"name":%q,"namespace":%q},"status":{"phase":"Running","nodeName":%q,"currentCPUTopology":{"sockets":%d,"cores":1,"threads":1},"memory":{"guestCurrent":%q}%s}}`, name, ns, node, vcpus, mem, guest)
	return
}

// stoppedVM is a Stopped VM. readyAt is when its Ready condition last changed, "" for no such condition.
func stoppedVM(ns, name, created, readyAt string) string {
	conds := ""
	if readyAt != "" {
		conds = fmt.Sprintf(`,"conditions":[{"type":"Ready","status":"False","reason":"VMINotExists","lastTransitionTime":%q}]`, readyAt)
	}
	return fmt.Sprintf(`{"metadata":{"name":%q,"namespace":%q,"creationTimestamp":%q},"spec":{"runStrategy":"Halted","template":{"spec":{"domain":{"cpu":{"sockets":2,"cores":1,"threads":1},"memory":{"guest":"4Gi"}}}}},"status":{"printableStatus":"Stopped"%s}}`, name, ns, created, conds)
}

func withStatus(vm, status string) string {
	var o map[string]any
	_ = json.Unmarshal([]byte(vm), &o)
	o["status"].(map[string]any)["printableStatus"] = status
	b, _ := json.Marshal(o)
	return string(b)
}

type world struct {
	vms, vmis, nodes, pvcs []string
	scope                  snapshot.Scope
	missing                []string
	usage                  *metrics.Sample
}

func (w world) snap(t *testing.T) *snapshot.Snapshot {
	t.Helper()
	sc := w.scope
	if !sc.FullRead && sc.Namespaces == nil && len(sc.Refusals) == 0 {
		sc.FullRead = true
	}
	return &snapshot.Snapshot{TakenAt: now, Scope: sc, Missing: w.missing, Usage: w.usage, Objects: map[string][]snapshot.Object{
		snapshot.ResVMs: parse(t, w.vms...), snapshot.ResVMIs: parse(t, w.vmis...), snapshot.ResNodes: parse(t, w.nodes...), snapshot.ResPVCs: parse(t, w.pvcs...),
	}}
}

func (w world) rows(t *testing.T, id string) map[string]map[string]tables.Cell {
	t.Helper()
	tbl, ok := tables.Get(id)
	if !ok {
		t.Fatalf("no %s table is registered", id)
	}
	out := map[string]map[string]tables.Cell{}
	for _, r := range tbl.Rows(w.snap(t)) {
		out[r.ID] = r.Cells
	}
	return out
}

func (w world) report(t *testing.T, id string) reports.Report {
	t.Helper()
	r, ok := reports.Build(w.snap(t), id, reports.Rates{})
	if !ok {
		t.Fatalf("no %s report", id)
	}
	return r
}

// usage builds a connected seven-day usage sample from VM figures.
type figure struct {
	ns, name string
	cpuP95   string // cores
	memAvg   string // bytes, "" for none
	ageDays  float64
	// gaps is the fraction of the window's five-minute samples with no series, 0 for none.
	gaps float64
}

func usageOf(figs []figure, retentionDays float64) *metrics.Sample {
	return usageWithout(figs, retentionDays)
}

// usageWithout is usageOf with the queries named left out, as a query that got no answer is.
func usageWithout(figs []figure, retentionDays float64, skip ...string) *metrics.Sample {
	var cpu, mem, age, cov [][]string
	for _, f := range figs {
		cpu = append(cpu, []string{"namespace", f.ns, "name", f.name, f.cpuP95})
		if f.memAvg != "" {
			mem = append(mem, []string{"namespace", f.ns, "name", f.name, f.memAvg})
		}
		age = append(age, []string{"namespace", f.ns, "name", f.name, fmt.Sprint(f.ageDays * 86400)})
		cov = append(cov, []string{"namespace", f.ns, "name", f.name, fmt.Sprint(1 - f.gaps)})
	}
	raw := map[string]json.RawMessage{
		"u1-cpu-p95": fakeprom.Vector(cpu...), "u2-mem-avg": fakeprom.Vector(mem...), "u3-data-age": fakeprom.Vector(age...),
		"u5-coverage": fakeprom.Vector(cov...),
	}
	for _, id := range skip {
		delete(raw, id)
	}
	if retentionDays >= 0 {
		raw["u4-retention"] = fakeprom.Vector([]string{fmt.Sprint(retentionDays * 86400)})
	}
	s := metrics.FromRecorded(raw, now)
	s.WindowDays = 7
	return s
}

func cardOf(t *testing.T, r reports.Report, id string) reports.Card {
	t.Helper()
	for _, c := range r.Summary.Cards {
		if c.ID == id {
			return c
		}
	}
	t.Fatalf("no card %q in %+v", id, r.Summary.Cards)
	return reports.Card{}
}

func wantCard(t *testing.T, r reports.Report, id string, want int64) {
	t.Helper()
	c := cardOf(t, r, id)
	if c.Value == nil || *c.Value != want {
		got := "not known (" + c.Reason + ")"
		if c.Value != nil {
			got = fmt.Sprint(*c.Value)
		}
		t.Errorf("card %s = %s, want %d", id, got, want)
	}
}

func wantUnknownCard(t *testing.T, r reports.Report, id, reasonPart string) {
	t.Helper()
	c := cardOf(t, r, id)
	if c.Value != nil || c.Reason == "" || !contains(c.Reason, reasonPart) {
		t.Errorf("card %s = %v reason %q, want not known mentioning %q", id, c.Value, c.Reason, reasonPart)
	}
}

func contains(s, sub string) bool { return strings.Contains(s, sub) }
