package dashboard_test

import (
	"bytes"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/dashboard"
	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

func bundle(t *testing.T, rel string) *snapshot.Snapshot {
	t.Helper()
	b, err := fixtures.ReadFile(filepath.Join("..", "..", "fixtures", rel))
	if err != nil {
		t.Fatal(err)
	}
	return b.Snapshot()
}

var bundles = map[string]string{"demo": "demo/demo.tar.gz", "lab": "lab-2026-11-21.tar.gz"}

func card(t *testing.T, d dashboard.Dashboard, id string) dashboard.Card {
	t.Helper()
	for _, c := range d.Cards {
		if c.ID == id {
			return c
		}
	}
	t.Fatalf("no card %q", id)
	return dashboard.Card{}
}

func chart(t *testing.T, d dashboard.Dashboard, id string) dashboard.Chart {
	t.Helper()
	for _, c := range d.Charts {
		if c.ID == id {
			return c
		}
	}
	t.Fatalf("no chart %q", id)
	return dashboard.Chart{}
}

// open runs the table query an href stands for and returns the matching rows.
func open(t *testing.T, s *snapshot.Snapshot, href string) []tables.Row {
	t.Helper()
	u, err := url.Parse(href)
	if err != nil {
		t.Fatal(err)
	}
	path, query := strings.TrimPrefix(u.Path, "/"), u.Query()
	if path == "health" {
		// The Health view lists the rows of the findings table; its address says
		// the severity as a parameter, the table as a filter.
		path = "findings"
		query = url.Values{}
		for _, sev := range u.Query()["severity"] {
			query.Add("filter", "severity:eq:"+sev)
		}
	}
	tbl, ok := tables.Get(path)
	if !ok {
		t.Fatalf("href %q names no table", href)
	}
	q, err := tables.ParseQuery(tbl, query)
	if err != nil {
		t.Fatalf("href %q is not a valid table query: %v", href, err)
	}
	return tbl.Select(s, q)
}

func TestTheCardsAndChartsAreTheOnesTheTicketNames(t *testing.T) {
	d := dashboard.Build(bundle(t, bundles["demo"]))
	var cards, charts []string
	for _, c := range d.Cards {
		cards = append(cards, c.ID)
	}
	for _, c := range d.Charts {
		charts = append(charts, c.ID)
	}
	wantCards := "totalVMs,runningVMs,stoppedVMs,vcpusAllocated,nodesReady,oldSnapshots,findings"
	wantCharts := "vmsByStatus,vmsPerNode,vcpuPerNode,memoryPerNode,snapshotsByAge,findingsBySeverity,nodesByLoad,nodesNeedingAttention,pvcsPerClass,pvcStatus"
	if strings.Join(cards, ",") != wantCards || strings.Join(charts, ",") != wantCharts {
		t.Fatalf("cards %v charts %v", cards, charts)
	}
}

// A number is what its link opens: opening the href gives exactly the rows counted
// (or, for a per-node chart, the rows the bar adds up).
func TestEveryNumberIsWhatTheTableItsLinkOpensHolds(t *testing.T) {
	countCharts := map[string]bool{"vmsByStatus": true, "snapshotsByAge": true, "nodesByLoad": true, "pvcsPerClass": true, "pvcStatus": true, "vmsPerNode": true}
	for name, rel := range bundles {
		t.Run(name, func(t *testing.T) {
			s := bundle(t, rel)
			d := dashboard.Build(s)
			for _, id := range []string{"totalVMs", "runningVMs", "stoppedVMs", "oldSnapshots", "nodesReady"} {
				c := card(t, d, id)
				if c.Value == nil {
					t.Fatalf("%s: not known on %s: %s", id, name, c.Reason)
				}
				if got := int64(len(open(t, s, c.Href))); got != *c.Value {
					t.Errorf("%s: card says %d, %s has %d rows", id, *c.Value, c.Href, got)
				}
			}
			c := card(t, d, "vcpusAllocated")
			var sum int64
			for _, r := range open(t, s, c.Href) {
				n, _ := r.Cells["vcpus"].(int64)
				sum += n
			}
			if c.Value == nil || *c.Value != sum {
				t.Errorf("vcpusAllocated: card %v, its rows add up to %d", c.Value, sum)
			}
			for _, ch := range d.Charts {
				for _, p := range ch.Points {
					if p.Href == "" {
						continue
					}
					rows := open(t, s, p.Href)
					switch {
					case countCharts[ch.ID]:
						if float64(len(rows)) != p.Value {
							t.Errorf("%s %q: bar says %v, %s has %d rows", ch.ID, p.Label, p.Value, p.Href, len(rows))
						}
					case ch.ID == "vcpuPerNode" || ch.ID == "memoryPerNode":
						col := map[string]string{"vcpuPerNode": "vcpus", "memoryPerNode": "memory"}[ch.ID]
						var total int64
						for _, r := range rows {
							n, _ := r.Cells[col].(int64)
							total += n
						}
						if float64(total) != p.Value || p.Opens == "" {
							t.Errorf("%s %q: bar says %v, %s adds up to %d; opens text %q", ch.ID, p.Label, p.Value, p.Href, total, p.Opens)
						}
					case ch.ID == "nodesNeedingAttention":
						if len(rows) != 1 || p.Opens == "" {
							t.Errorf("%s %q: %s should open one node, got %d (opens %q)", ch.ID, p.Label, p.Href, len(rows), p.Opens)
						}
					case ch.ID == "findingsBySeverity":
					default:
						t.Errorf("chart %s is not covered by this test", ch.ID)
					}
				}
			}
		})
	}
}

func TestGolden(t *testing.T) {
	for name, rel := range bundles {
		t.Run(name, func(t *testing.T) {
			got, err := json.MarshalIndent(dashboard.Build(bundle(t, rel)), "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			got = append(got, '\n')
			path := filepath.Join("testdata", "dashboard-"+name+".json")
			if os.Getenv("UPDATE_GOLDEN") != "" {
				if err := os.WriteFile(path, got, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, want) {
				t.Errorf("dashboard-%s.json differs; run UPDATE_GOLDEN=1 go test ./internal/dashboard and review the diff", name)
			}
		})
	}
}

func obj(t *testing.T, items ...string) []snapshot.Object {
	t.Helper()
	var out []snapshot.Object
	for _, s := range items {
		var o snapshot.Object
		if err := json.Unmarshal([]byte(s), &o); err != nil {
			t.Fatal(err)
		}
		out = append(out, o)
	}
	return out
}

func node(name, ready, cpu, mem string) string {
	return `{"metadata":{"name":"` + name + `"},"status":{"capacity":{"cpu":"` + cpu + `","memory":"` + mem + `"},"allocatable":{"cpu":"` + cpu + `","memory":"` + mem + `"},"conditions":[{"type":"Ready","status":"` + ready + `"}]}}`
}

func cordoned(n string) string {
	return strings.Replace(n, `{"metadata"`, `{"spec":{"unschedulable":true},"metadata"`, 1)
}

func vm(name, status string, cores int) string {
	return `{"metadata":{"namespace":"ns","name":"` + name + `"},"spec":{"template":{"spec":{"domain":{"cpu":{"cores":` + itoa(cores) + `},"memory":{"guest":"4Gi"}}}}},"status":{"printableStatus":"` + status + `"}}`
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

// By hand: three VMs, two running with 2 and 4 vCPUs, one stopped; two nodes,
// one not ready; node n1 holds both running VMs (6 vCPUs, 8 GiB of 16 GiB).
func handSnapshot(t *testing.T) *snapshot.Snapshot {
	return &snapshot.Snapshot{
		Scope: snapshot.Scope{FullRead: true},
		Objects: map[string][]snapshot.Object{
			snapshot.ResVMs: obj(t, vm("a", "Running", 2), vm("b", "Running", 4), vm("c", "Stopped", 8)),
			snapshot.ResVMIs: obj(t,
				`{"metadata":{"namespace":"ns","name":"a"},"spec":{"domain":{"cpu":{"cores":2}}},"status":{"phase":"Running","nodeName":"n1","memory":{"guestCurrent":"4Gi"},"currentCPUTopology":{"cores":2,"sockets":1,"threads":1}}}`,
				`{"metadata":{"namespace":"ns","name":"b"},"spec":{"domain":{"cpu":{"cores":4}}},"status":{"phase":"Running","nodeName":"n1","memory":{"guestCurrent":"4Gi"},"currentCPUTopology":{"cores":4,"sockets":1,"threads":1}}}`),
			snapshot.ResNodes: obj(t, node("n1", "True", "16", "16Gi"), node("n2", "False", "16", "16Gi"), cordoned(node("n3", "True", "16", "16Gi"))),
		},
	}
}

func TestHandCalculatedCards(t *testing.T) {
	d := dashboard.Build(handSnapshot(t))
	want := map[string]int64{"totalVMs": 3, "runningVMs": 2, "stoppedVMs": 1, "vcpusAllocated": 6}
	for id, n := range want {
		if c := card(t, d, id); c.Value == nil || *c.Value != n {
			t.Errorf("%s = %+v, want %d", id, c, n)
		}
	}
	// n1 is Ready, n2 is not ready, n3 is Ready but cordoned: its status reads "Ready, cordoned",
	// which the card does not count as Ready, because its link (status eq Ready) would not open it.
	c := card(t, d, "nodesReady")
	if c.Value == nil || *c.Value != 1 || *c.Total != 3 || !strings.Contains(c.Note, "1 node is cordoned") {
		t.Errorf("nodesReady = %+v, want 1 of 3 and a note about the cordoned node", c)
	}
	if rows := open(t, handSnapshot(t), c.Href); int64(len(rows)) != *c.Value {
		t.Errorf("the card's link opens %d rows, the card says %d", len(rows), *c.Value)
	}
	n1 := chart(t, d, "vmsPerNode")
	if len(n1.Points) != 3 || n1.Points[0].Label != "n1" || n1.Points[0].Value != 2 || n1.Points[1].Value != 0 || n1.Points[0].Href != "/vms?filter=node:eq:n1" {
		t.Errorf("vmsPerNode = %+v: want n1 with 2 first (opening its VMs), then the empty nodes", n1.Points)
	}
}

func TestNoMetricsMeansNotKnownNeverZero(t *testing.T) {
	d := dashboard.Build(handSnapshot(t))
	if c := chart(t, d, "nodesByLoad"); c.State != "unknown" || len(c.Points) != 0 || c.Reason == "" {
		t.Errorf("nodesByLoad with no metrics = %+v", c)
	}
	// Committed memory comes from the VMs, not from metrics, so the attention
	// chart still judges on it; it must say that CPU use is not known.
	if c := chart(t, d, "nodesNeedingAttention"); c.State != "ok" || !strings.Contains(c.Note, "Real CPU use is not known") {
		t.Errorf("nodesNeedingAttention with no metrics = %+v", c)
	}
	// The findings are counted from the objects, not from metrics, so they are
	// known without any; what the checks could not tell is in the Health view.
	if c := chart(t, d, "findingsBySeverity"); c.State != "ok" || len(c.Points) == 0 {
		t.Errorf("findings = %+v", c)
	}
	if c := card(t, d, "findings"); c.Value == nil || *c.Value == 0 || c.Href != "/health" {
		t.Errorf("findings card = %+v", c)
	}
}

func TestSnapshotAgeBucketsAreExactAtTheEdges(t *testing.T) {
	taken := "2026-11-20T00:00:00Z"
	mk := func(name, created string) string {
		return `{"metadata":{"namespace":"ns","name":"` + name + `","creationTimestamp":"` + created + `"},"spec":{"source":{"kind":"VirtualMachine","name":"a"}},"status":{"phase":"Succeeded","readyToUse":true}}`
	}
	s := handSnapshot(t)
	s.TakenAt, _ = timeParse(taken)
	s.Objects[snapshot.ResVMSnapshots] = obj(t,
		mk("h1", "2026-11-19T00:00:01Z"),  // 23 h 59 m 59 s: under a day
		mk("d1", "2026-11-19T00:00:00Z"),  // exactly 1 d: 1-7 d
		mk("d7", "2026-11-13T00:00:00Z"),  // exactly 7 d: 1-7 d
		mk("d8", "2026-11-12T23:59:59Z"),  // 7 d and 1 s: 7-30 d
		mk("m30", "2026-10-21T00:00:00Z"), // exactly 30 d: 7-30 d
		mk("m31", "2026-10-20T23:59:59Z"), // 30 d and 1 s: over 30 d
	)
	d := dashboard.Build(s)
	got := map[string]float64{}
	for _, p := range chart(t, d, "snapshotsByAge").Points {
		got[p.Label] = p.Value
	}
	want := map[string]float64{"< 1 day": 1, "1–7 days": 2, "7–30 days": 2, "> 30 days": 1}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("bucket %q = %v, want %v (all: %v)", k, got[k], v, got)
		}
	}
	if c := card(t, d, "oldSnapshots"); c.Value == nil || *c.Value != 1 {
		t.Errorf("old snapshots = %+v", c)
	}
}

// Sixty nodes: every per-node chart has sixty bars, busiest first, each opening its node.
func TestSixtyNodesGiveSixtyBarsInEveryPerNodeChartAndTheLoadBandsAreUsed(t *testing.T) {
	s := demo.BundleWithNodes(1, 60).Snapshot()
	d := dashboard.Build(s)
	for _, id := range []string{"vmsPerNode", "vcpuPerNode", "memoryPerNode"} {
		c := chart(t, d, id)
		if c.State != "ok" || len(c.Points) != 60 {
			t.Fatalf("%s: state %s, %d points", id, c.State, len(c.Points))
		}
		for i := 1; i < len(c.Points); i++ {
			if c.Points[i].Value > c.Points[i-1].Value {
				t.Fatalf("%s is not sorted busiest first at %d", id, i)
			}
		}
	}
	load := chart(t, d, "nodesByLoad")
	if load.State != "ok" {
		t.Fatalf("load: %+v", load)
	}
	var sum float64
	for _, p := range load.Points {
		if p.Value == 0 {
			t.Errorf("band %q is empty; the generated estate should use every band", p.Label)
		}
		sum += p.Value
	}
	if sum != 60 {
		t.Errorf("bands count %v nodes, want 60", sum)
	}
	if a := chart(t, d, "nodesNeedingAttention"); a.State != "ok" || len(a.Points) == 0 {
		t.Errorf("attention: %+v", a)
	}
}

func nodeNamed(name, cpu, mem string) string { return node(name, "True", cpu, mem) }

func memorySnapshot(t *testing.T, vmMem string) *snapshot.Snapshot {
	vmi := `{"metadata":{"namespace":"ns","name":"a"},"spec":{"domain":{"cpu":{"cores":2}}},"status":{"phase":"Running","nodeName":"n1","memory":{"guestCurrent":"` + vmMem + `"},"currentCPUTopology":{"cores":2,"sockets":1,"threads":1}}}`
	return &snapshot.Snapshot{Scope: snapshot.Scope{FullRead: true}, Objects: map[string][]snapshot.Object{
		snapshot.ResVMs: obj(t, vm("a", "Running", 2)), snapshot.ResVMIs: obj(t, vmi), snapshot.ResNodes: obj(t, nodeNamed("n1", "16", "1000Mi")),
	}}
}

// 896 of 1000 MiB is 89.6 %: below the 90 % line although it rounds to 90. 900 is on it.
func TestAttentionComparesUnroundedMemory(t *testing.T) {
	if p := chart(t, dashboard.Build(memorySnapshot(t, "896Mi")), "nodesNeedingAttention").Points; len(p) != 0 {
		t.Errorf("89.6 %% committed memory was flagged: %+v", p)
	}
	p := chart(t, dashboard.Build(memorySnapshot(t, "900Mi")), "nodesNeedingAttention").Points
	if len(p) != 1 || p[0].Group != "Memory committed" || p[0].Value != 90 {
		t.Errorf("90.0 %% committed memory: %+v", p)
	}
}

func cpuSample(v string) *metrics.Sample {
	raw := `{"status":"success","data":{"resultType":"vector","result":[{"metric":{"instance":"n1"},"value":[1,"` + v + `"]}]}}`
	return metrics.FromRecorded(map[string]json.RawMessage{"m11-node-cpu": json.RawMessage(raw)}, time.Time{})
}

// 79.996 % CPU is stored as 80.00 % in the table's rounded cell; it is not at the 80 % line.
func TestAttentionComparesUnroundedCPU(t *testing.T) {
	s := memorySnapshot(t, "100Mi")
	s.Metrics = cpuSample("0.79996")
	if p := chart(t, dashboard.Build(s), "nodesNeedingAttention").Points; len(p) != 0 {
		t.Errorf("79.996 %% CPU was flagged: %+v", p)
	}
	s.Metrics = cpuSample("0.8")
	p := chart(t, dashboard.Build(s), "nodesNeedingAttention").Points
	if len(p) == 0 || p[0].Group != "CPU used" {
		t.Errorf("80 %% CPU: %+v", p)
	}
}

// Anything that uses a line VirtLens drew itself says so, on the page.
func TestEveryThresholdIsLabelledAsVirtLensOwn(t *testing.T) {
	const say = "VirtLens's own threshold"
	d := dashboard.Build(bundle(t, bundles["lab"]))
	if c := card(t, d, "oldSnapshots"); !strings.Contains(c.Note, say) {
		t.Errorf("old snapshots note: %q", c.Note)
	}
	for _, id := range []string{"snapshotsByAge", "nodesByLoad", "nodesNeedingAttention"} {
		if c := chart(t, d, id); !strings.Contains(c.Note, say) {
			t.Errorf("%s note: %q", id, c.Note)
		}
	}
}

func timeParse(s string) (time.Time, error) { return time.Parse(time.RFC3339, s) }

func TestALinkToAValueWithACommaOrBackslashOpensExactlyThatValuesRows(t *testing.T) {
	// JSON: the statuses are `Paused, soon` and `a\b`. A comma and a backslash both need the filter escape.
	s := &snapshot.Snapshot{Scope: snapshot.Scope{FullRead: true}, Objects: map[string][]snapshot.Object{
		snapshot.ResVMs: obj(t, vm("a", "Paused, soon", 1), vm("b", `a\\b`, 1), vm("c", "Running", 1)),
	}}
	by := chart(t, dashboard.Build(s), "vmsByStatus")
	hrefs := map[string]string{}
	for _, p := range by.Points {
		hrefs[p.Label] = p.Href
	}
	if want := `/vms?filter=status:eq:Paused%5C,%20soon`; hrefs["Paused, soon"] != want {
		t.Errorf("href %q, want %q", hrefs["Paused, soon"], want)
	}
	if want := `/vms?filter=status:eq:a%5C%5Cb`; hrefs[`a\b`] != want {
		t.Errorf("href %q, want %q", hrefs[`a\b`], want)
	}
	for label, href := range hrefs {
		if rows := open(t, s, href); len(rows) != 1 {
			t.Errorf("%q: %s opens %d rows, want 1", label, href, len(rows))
		}
	}
}

func retentionSample(seconds string) *metrics.Sample {
	raw := `{"status":"success","data":{"resultType":"vector","result":[{"metric":{},"value":[1,"` + seconds + `"]}]}}`
	return metrics.FromRecorded(map[string]json.RawMessage{"m23-retention": json.RawMessage(raw)}, time.Time{})
}

func noticesOf(t *testing.T, s *metrics.Sample) string {
	t.Helper()
	snap := bundle(t, "demo/demo.tar.gz")
	snap.Metrics = s
	return strings.Join(dashboard.Build(snap).Notices, "\n")
}

// The lab's case (20 November 2026): Prometheus holds 161 696 seconds, 1.9 days.
func TestTheDashboardSaysWhenPrometheusKeepsLessHistoryThanAvailabilityAndRightSizingNeed(t *testing.T) {
	got := noticesOf(t, retentionSample("161696"))
	for _, want := range []string{"keeps 1.9 days of data", "30 needed for availability", "7 needed for right-sizing", "persistent storage"} {
		if !strings.Contains(got, want) {
			t.Errorf("the notices lack %q: %q", want, got)
		}
	}
}

func TestTheDashboardNamesOnlyTheReportWhoseWindowIsShort(t *testing.T) {
	got := noticesOf(t, retentionSample(itoa(10*86400)))
	if !strings.Contains(got, "30 needed for availability") || strings.Contains(got, "right-sizing") {
		t.Errorf("10 days held: %q", got)
	}
}

func TestTheDashboardSaysNothingWhenPrometheusKeepsTheWholeWindow(t *testing.T) {
	if got := noticesOf(t, retentionSample(itoa(31*86400))); got != "" {
		t.Errorf("31 days held: %q", got)
	}
}

func TestTheDashboardSaysRetentionIsNotKnownRatherThanSayingNothing(t *testing.T) {
	s := metrics.FromRecorded(map[string]json.RawMessage{"m11-node-cpu": json.RawMessage(`{"status":"success","data":{"resultType":"vector","result":[]}}`)}, time.Time{})
	got := noticesOf(t, s)
	if !strings.Contains(got, "not known") || !strings.Contains(got, "much history") {
		t.Errorf("an unread retention was passed over in silence: %q", got)
	}
}

func TestTheDashboardNoticeSaysWhatTheMonitoringConfigurationShowsWhenItWasRead(t *testing.T) {
	snap := bundle(t, "demo/demo.tar.gz") // the demo's configuration has no volumeClaimTemplate for prometheusK8s
	snap.Metrics = retentionSample("161696")
	got := strings.Join(dashboard.Build(snap).Notices, "\n")
	for _, want := range []string{"has no volumeClaimTemplate for prometheusK8s", "loses its history", "docs.redhat.com"} {
		if !strings.Contains(got, want) {
			t.Errorf("the notice lacks %q: %s", want, got)
		}
	}
	if strings.Contains(got, "not known: ") {
		t.Errorf("the configuration was read, yet the notice says it is not known: %s", got)
	}
}

// While the first metrics reading is still running the page says so once, at the top. No card and no chart repeats
// it, and a chart that cannot be drawn for want of it is marked so that the page can show a dash.
func TestWhileMetricsLoadTheDashboardSaysSoOnceNotOnEveryCard(t *testing.T) {
	s := bundle(t, bundles["lab"])
	s.Metrics = metrics.NewLoading()
	d := dashboard.Build(s)
	if !d.MetricsLoading {
		t.Fatal("the dashboard should say the metrics are loading")
	}
	for _, c := range d.Cards {
		if strings.Contains(strings.ToLower(c.Note+c.Reason), "loading") {
			t.Errorf("card %s repeats that metrics are loading: %q %q", c.ID, c.Note, c.Reason)
		}
	}
	for _, c := range d.Charts {
		if strings.Contains(strings.ToLower(c.Note), "loading") {
			t.Errorf("chart %s repeats that metrics are loading in its note: %q", c.ID, c.Note)
		}
	}
	load := chart(t, d, "nodesByLoad")
	if load.State != "unknown" || !load.Loading || load.Reason == "" {
		t.Errorf("the load chart should be unknown, marked loading, with its reason kept: %+v", load)
	}
	if !strings.HasPrefix(load.Note, "Bands:") {
		t.Errorf("the waiting load chart should carry the note it has once drawn, so its card keeps its size: %q", load.Note)
	}
	for _, c := range d.Charts {
		if c.ID != "nodesByLoad" && c.ID != "nodesNeedingAttention" && c.Loading {
			t.Errorf("chart %s is marked loading but does not depend on metrics", c.ID)
		}
	}
}

func TestOnceMetricsAreReadTheDashboardDoesNotSayTheyAreLoading(t *testing.T) {
	d := dashboard.Build(bundle(t, bundles["lab"]))
	if d.MetricsLoading {
		t.Error("the lab bundle has a finished metrics reading")
	}
	for _, c := range d.Charts {
		if c.Loading {
			t.Errorf("chart %s is marked loading with the metrics read", c.ID)
		}
	}
}

func TestAMetricsFailureIsStillSaidOnTheCardsThatNeedThem(t *testing.T) {
	s := bundle(t, bundles["lab"])
	s.Metrics = &metrics.Sample{State: metrics.Unreachable, Reason: "connection refused"}
	d := dashboard.Build(s)
	if d.MetricsLoading {
		t.Error("an unreachable Prometheus is not loading")
	}
	load := chart(t, d, "nodesByLoad")
	if load.Loading || !strings.Contains(load.Reason, "connection refused") {
		t.Errorf("a failed reading should keep its visible reason: %+v", load)
	}
}
