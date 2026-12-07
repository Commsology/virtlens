package reports_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/reports"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// Worked out by hand, fixtures/edge/capacity. The cluster's memory overcommit is
// 150 %, the CPU ratio is 1, and the custom size is 3 vCPUs and 20 GiB.
//
//	node   allocatable   memory limit (x1.5)   allocated          free (cpu, mem)   accepts
//	cap-a  16 / 64 GiB   96 GiB                4+2 = 6 / 24 GiB   10 / 72 GiB       yes
//	cap-b  32 / 128 GiB  192 GiB               8+4+2+2 = 16 / 56  16 / 136 GiB      yes
//	cap-c   8 / 32 GiB   48 GiB                2 / 8 GiB          6 / 40 GiB        no, cordoned
//	cap-d  16 / 64 GiB   96 GiB                0                  16 / 96 GiB       yes
//
// VMs of a size that fit, per node, the smaller of free cores / cores and free memory / memory:
//
//	small 2/4:   a min(5,18)=5   b min(8,34)=8   d min(8,24)=8   -> 21
//	medium 4/16: a min(2,4)=2    b min(4,8)=4    d min(4,6)=4    -> 10
//	large 8/32:  a min(1,2)=1    b min(2,4)=2    d min(2,3)=2    -> 5
//	custom 3/20: a min(3,3)=3    b min(5,6)=5    d min(5,4)=4    -> 12
//
// N+1: cap-b is the largest. Its four instances (8/32, 4/16, 2/4, 2/4) must run on the
// others, placed largest memory first on the first node that has room, cap-c being closed:
// 8/32 -> a (left 2 / 40), 4/16 -> d (left 12 / 80), 2/4 -> a (left 0 / 36), 2/4 -> d (left 10 / 76). Then:
//
//	small: a 0, d min(5,19)=5 -> 5     medium: d min(2,4)=2 -> 2
//	large: d min(1,2)=1 -> 1           custom: d min(3,3)=3 -> 3
func TestTheHandCalculatedEdgeBundleMatches(t *testing.T) {
	useSettings(t, func(s *reports.Settings) { s.CapacityVCPUs, s.CapacityMemoryGiB = 3, 20 })
	s := loadEdge(t, "capacity")

	rows := tableRows(t, s, "capacity")
	cores := func(n int64) int64 { return n * 1000 }
	want := map[string]map[string]any{
		"cap-a": {"accepts": "Yes", "cpuAllocated": cores(6), "cpuFree": cores(10), "memLimit": 96 * gib, "memAllocated": 24 * gib, "memFree": 72 * gib,
			"fitSmall": int64(5), "fitMedium": int64(2), "fitLarge": int64(1), "fitCustom": int64(3), "largest": "No"},
		"cap-b": {"accepts": "Yes", "cpuFree": cores(16), "memLimit": 192 * gib, "memFree": 136 * gib,
			"fitSmall": int64(8), "fitMedium": int64(4), "fitLarge": int64(2), "fitCustom": int64(5), "largest": "Yes"},
		"cap-c": {"accepts": "Cordoned", "cpuFree": cores(6), "memFree": 40 * gib,
			"fitSmall": int64(0), "fitMedium": int64(0), "fitLarge": int64(0), "fitCustom": int64(0), "largest": "No"},
		"cap-d": {"accepts": "Yes", "cpuFree": cores(16), "memFree": 96 * gib,
			"fitSmall": int64(8), "fitMedium": int64(4), "fitLarge": int64(2), "fitCustom": int64(4), "largest": "No"},
	}
	for node, cols := range want {
		for k, v := range cols {
			if got := rows[node][k]; got != v {
				t.Errorf("%s %s = %v, want %v", node, k, got, v)
			}
		}
	}
	r := buildReport(t, s, "capacity")
	for id, v := range map[string]int64{
		"fit-small": 21, "fit-medium": 10, "fit-large": 5, "fit-custom": 12,
		"fit-small-n1": 5, "fit-medium-n1": 2, "fit-large-n1": 1, "fit-custom-n1": 3,
	} {
		wantCard(t, r, id, v)
	}
	if !strings.Contains(strings.Join(r.Sentences, " "), "cap-b") {
		t.Errorf("the summary does not name the node the N+1 figures remove: %q", r.Sentences)
	}
}

func TestNPlusOneRemovesTheLargestNodeNotTheBusiestOrTheSmallest(t *testing.T) {
	// big has the most memory and nothing on it; busy is full; small is small. Removing big leaves busy and small.
	c := cluster{
		nodes: []string{node("busy", "16", "64Gi"), node("big", "32", "128Gi"), node("small", "8", "32Gi")},
		vmis:  []string{vmi("v1", "busy", 12, "48Gi", "LiveMigrate", "True")},
	}
	r := c.report(t, "capacity")
	// All nodes, size 2/4: busy min(2,4)=2, big min(16,32)=16, small min(4,8)=4 -> 22.
	wantCard(t, r, "fit-small", 22)
	// Without big: busy 2 and small 4 -> 6.
	wantCard(t, r, "fit-small-n1", 6)
	if got := c.rows(t, "capacity")["big"]["largest"]; got != "Yes" {
		t.Errorf("largest of big = %v", got)
	}
}

func TestNPlusOneCountsTheRemovedNodesInstancesAgainstTheRest(t *testing.T) {
	// big runs 10 vCPUs and 10 GiB; the other node has 12 cores: after it takes them 2 cores are left.
	c := cluster{
		nodes: []string{node("big", "32", "128Gi"), node("other", "12", "64Gi")},
		vmis:  []string{vmi("v1", "big", 10, "10Gi", "LiveMigrate", "True")},
	}
	wantCard(t, c.report(t, "capacity"), "fit-small-n1", 1) // 2 cores left / 2 = 1; memory 54 GiB / 4 = 13
}

func TestNPlusOneIsZeroWhenTheRemovedNodesInstancesDoNotAllFit(t *testing.T) {
	c := cluster{
		nodes: []string{node("big", "32", "128Gi"), node("other", "4", "64Gi")},
		vmis:  []string{vmi("v1", "big", 10, "10Gi", "LiveMigrate", "True")},
	}
	r := c.report(t, "capacity")
	wantCard(t, r, "fit-small-n1", 0)
	if !strings.Contains(strings.Join(r.Sentences, " "), "not all of its") {
		t.Errorf("no sentence says the instances do not fit: %q", r.Sentences)
	}
}

func TestMemoryOvercommitOfTheClusterIsHonouredAndAnUnreadableOneIsAssumedAndSaid(t *testing.T) {
	nodes := []string{node("n1", "64", "64Gi")}
	hco := func(pct string) string {
		return `{"metadata":{"name":"hc","namespace":"openshift-cnv"},"spec":{"higherWorkloadDensity":{"memoryOvercommitPercentage":` + pct + `}}}`
	}
	// Free memory 64 GiB x pct; the size 2 vCPUs / 4 GiB is memory-bound (64 cores give 32).
	for pct, want := range map[string]int64{"100": 16, "150": 24, "200": 32} {
		c := cluster{nodes: nodes, hco: hco(pct)}
		if got := c.rows(t, "capacity")["n1"]["fitSmall"]; got != want {
			t.Errorf("%s %%: fit = %v, want %d", pct, got, want)
		}
	}
	c := cluster{nodes: nodes, missing: []string{snapshot.ResHyperConverged}}
	r := c.report(t, "capacity")
	if got := c.rows(t, "capacity")["n1"]["fitSmall"]; got != int64(16) {
		t.Errorf("unreadable setting: fit = %v, want 16 (100 %% assumed)", got)
	}
	if !strings.Contains(strings.Join(r.Notes, " "), "100 %") {
		t.Errorf("the assumption is not said: %q", r.Notes)
	}
}

func TestTheCPURatioSettingScalesTheCoresCounted(t *testing.T) {
	useSettings(t, func(s *reports.Settings) { s.CapacityCPURatio = 4 })
	c := cluster{nodes: []string{node("n1", "8", "256Gi")}}
	// 8 cores x 4 = 32 vCPUs: 16 of size 2; memory 256 GiB / 4 = 64.
	if got := c.rows(t, "capacity")["n1"]["fitSmall"]; got != int64(16) {
		t.Errorf("fit = %v, want 16", got)
	}
}

func TestOverCommittedNodeHasNoRoomAndNeverNegativeFree(t *testing.T) {
	c := cluster{nodes: []string{node("n1", "4", "64Gi")}, vmis: []string{vmi("v1", "n1", 6, "8Gi", "None", "True")}}
	r := c.rows(t, "capacity")["n1"]
	if r["cpuFree"] != int64(0) || r["fitSmall"] != int64(0) {
		t.Errorf("row = %v", r)
	}
}

func TestANodeWhoseAllocatableIsNotKnownIsNeverZeroHeadroomAndTheClusterIsNotKnown(t *testing.T) {
	bare := `{"metadata":{"name":"bare","labels":{"kubevirt.io/schedulable":"true"}},"status":{"conditions":[{"type":"Ready","status":"True"}]}}`
	c := cluster{nodes: []string{node("n1", "8", "32Gi"), bare}}
	row := c.rows(t, "capacity")["bare"]
	for _, k := range []string{"cpuFree", "memFree", "fitSmall", "fitMedium", "fitLarge", "fitCustom"} {
		if row[k] != nil {
			t.Errorf("bare %s = %v, want not known", k, row[k])
		}
	}
	r := c.report(t, "capacity")
	for _, id := range []string{"fit-small", "fit-small-n1"} {
		card := cardOf(t, r, id)
		if card.Value != nil || card.Reason == "" || !strings.Contains(card.Reason, "bare") {
			t.Errorf("%s = %+v, want not known naming the node", id, card)
		}
	}
}

func TestWhenInstancesCannotBeReadHeadroomIsNotKnown(t *testing.T) {
	limited := snapshot.Scope{Namespaces: []string{"team"}, Refusals: []snapshot.Refusal{{Resource: snapshot.ResVMIs, Verb: "list"}}}
	c := cluster{nodes: []string{node("n1", "8", "32Gi")}, scope: &limited}
	row := c.rows(t, "capacity")["n1"]
	if row["cpuFree"] != nil || row["fitSmall"] != nil {
		t.Errorf("row = %v, want not known", row)
	}
	card := cardOf(t, c.report(t, "capacity"), "fit-small")
	if card.Value != nil || card.Reason == "" {
		t.Errorf("card = %+v", card)
	}
}

func TestANodeThatCannotTakeVMsCountsNothingButItsOwnFactsStay(t *testing.T) {
	notReady := `{"metadata":{"name":"down","labels":{"kubevirt.io/schedulable":"true"}},"status":{"capacity":{"cpu":"8","memory":"32Gi"},"allocatable":{"cpu":"8","memory":"32Gi"},"conditions":[{"type":"Ready","status":"False"}]}}`
	noVirt := strings.Replace(node("novirt", "8", "32Gi"), `"kubevirt.io/schedulable":"true"`, `"kubevirt.io/schedulable":"false"`, 1)
	tainted := strings.Replace(node("tainted", "8", "32Gi"), `"spec":{}`, `"spec":{"taints":[{"key":"dedicated","value":"db","effect":"NoSchedule"}]}`, 1)
	c := cluster{nodes: []string{notReady, noVirt, tainted, node("ok", "8", "32Gi")}}
	rows := c.rows(t, "capacity")
	for name, accepts := range map[string]string{"down": "Not ready", "novirt": "Not schedulable for VMs", "tainted": "Tainted", "ok": "Yes"} {
		if rows[name]["accepts"] != accepts {
			t.Errorf("%s accepts = %v, want %s", name, rows[name]["accepts"], accepts)
		}
	}
	if rows["down"]["fitSmall"] != int64(0) || rows["ok"]["fitSmall"] != int64(4) {
		t.Errorf("fits: down %v, ok %v", rows["down"]["fitSmall"], rows["ok"]["fitSmall"])
	}
	wantCard(t, c.report(t, "capacity"), "fit-small", 4)
}

func TestACapacityReportStatesItsOwnLimitsAndTheTableOffersNoUnknownColumns(t *testing.T) {
	c := cluster{nodes: []string{node("n1", "8", "32Gi")}}
	r := c.report(t, "capacity")
	flags := map[string]bool{}
	for _, th := range r.Thresholds {
		flags[th.Flag] = true
	}
	for _, f := range []string{"--capacity-cpu-ratio", "--capacity-vcpus", "--capacity-memory-gib"} {
		if !flags[f] {
			t.Errorf("no threshold says it is set with %s: %+v", f, r.Thresholds)
		}
	}
	if r.Title == "" || r.ID != "capacity" {
		t.Errorf("report = %+v", r)
	}
}

func tableRows(t *testing.T, s *snapshot.Snapshot, id string) map[string]map[string]tables.Cell {
	t.Helper()
	tbl, ok := tables.Get(id)
	if !ok {
		t.Fatalf("no %s table is registered", id)
	}
	return rowsOf(tbl.Rows(s))
}

func buildReport(t *testing.T, s *snapshot.Snapshot, id string) reports.Report {
	t.Helper()
	r, ok := reports.Build(s, id, reports.Rates{})
	if !ok {
		t.Fatalf("no %s report", id)
	}
	return r
}

func TestWhenNoNodeTakesVMsNoRoomIsZeroWithAndWithoutTheLargestNode(t *testing.T) {
	cordoned := node("n1", "8", "32Gi", `"unschedulable":true`)
	r := cluster{nodes: []string{cordoned}}.report(t, "capacity")
	wantCard(t, r, "fit-small", 0)
	wantCard(t, r, "fit-small-n1", 0)
}

// The page maps over the summary's lists and cards, so neither may be null in the answer.
func TestACapacityOrDrainReportNeverSendsANullListOrCards(t *testing.T) {
	for _, id := range []string{"capacity", "drain"} {
		b, err := json.Marshal(cluster{nodes: []string{node("n1", "8", "32Gi")}}.report(t, id))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), `"lists":null`) || strings.Contains(string(b), `"cards":null`) || strings.Contains(string(b), `"notes":null`) {
			t.Errorf("%s: %s", id, b)
		}
	}
}

func TestNPlusOneIsNotKnownWhenAnotherNodesLoadIsNotKnownNotZero(t *testing.T) {
	mystery := `{"metadata":{"name":"mystery","namespace":"team"},"spec":{},"status":{"phase":"Running","nodeName":"o2"}}`
	// big (most memory) holds 10 vCPUs; o1 has 4 cores; o2 has 64 but holds an instance of no known size,
	// so its room is not known. The 10 vCPUs might fit on o2: that is not "would not all fit".
	c := cluster{
		nodes: []string{node("big", "32", "128Gi"), node("o1", "4", "32Gi"), node("o2", "64", "64Gi")},
		vmis:  []string{vmi("v1", "big", 10, "10Gi", "LiveMigrate", "True"), mystery},
	}
	r := c.report(t, "capacity")
	card := cardOf(t, r, "fit-small-n1")
	if card.Value != nil || !strings.Contains(card.Reason, "o2") {
		t.Errorf("fit-small-n1 = %+v, want not known naming o2", card)
	}
	if s := strings.Join(r.Sentences, " "); strings.Contains(s, "not all of its") {
		t.Errorf("a false sentence: %q", s)
	}
}

func TestACapacityReportSaysWhatItDoesNotSubtractAndThatTheLargestNodeIsAnArbitraryChoice(t *testing.T) {
	r := cluster{nodes: []string{node("a", "8", "32Gi"), node("b", "8", "32Gi")}}.report(t, "capacity")
	for _, want := range []string{"overhead", "ODF"} {
		if !strings.Contains(r.ThresholdsNote, want) {
			t.Errorf("the limits note does not say %q: %q", want, r.ThresholdsNote)
		}
	}
	if s := strings.Join(r.Sentences, " "); !strings.Contains(s, "arbitrar") {
		t.Errorf("no sentence says the largest node is chosen arbitrarily between near-identical nodes: %q", s)
	}
}

func TestAMemoryOvercommitBeyondASaneMaximumIsNotKnownAndCannotOverflow(t *testing.T) {
	hco := func(pct string) string {
		return `{"metadata":{"name":"hc","namespace":"openshift-cnv"},"spec":{"higherWorkloadDensity":{"memoryOvercommitPercentage":` + pct + `}}}`
	}
	nodes := []string{node("n1", "64", "512Gi")}
	if got := (cluster{nodes: nodes, hco: hco("1000")}).rows(t, "capacity")["n1"]["fitSmall"]; got != int64(32) {
		t.Errorf("1000 %%: fit = %v, want 32 (cores bound)", got)
	}
	c := cluster{nodes: nodes, hco: hco("9000000000000")}
	row := c.rows(t, "capacity")["n1"]
	if row["fitSmall"] != nil || row["memLimit"] != nil {
		t.Errorf("an absurd setting gave %v, want not known", row)
	}
	if n := strings.Join(c.report(t, "capacity").Notes, " "); !strings.Contains(n, "memory overcommit") {
		t.Errorf("no note says why: %q", n)
	}
}
