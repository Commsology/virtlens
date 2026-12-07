package reports_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// Worked out by hand, fixtures/edge/capacity (the sizes and free room are in capacity_test.go).
//
//	cap-a: a-vm1 and a-vm2 are LiveMigrate and migratable -> 2 migrate; 4/16 and 2/8 go to cap-b (room) -> Ready
//	cap-b: b-migrates migrates; b-blocked (LiveMigrate, not migratable: the PVC is not shared) blocks;
//	       b-none (None) and b-pending-x (LiveMigrateIfPossible, not migratable) shut down -> Blocked, naming b-blocked
//	cap-c: cordoned, c-vm1 migrates and fits -> Ready
//	cap-d: no instances, so no room is needed -> Ready
func TestTheDrainReportOfTheHandCalculatedBundle(t *testing.T) {
	s := loadEdge(t, "capacity")
	rows := tableRows(t, s, "drain")
	want := map[string]map[string]any{
		"cap-a": {"vms": int64(2), "migrate": int64(2), "shutdown": int64(0), "block": int64(0), "unknown": int64(0), "room": "Yes", "verdict": "Ready"},
		"cap-b": {"vms": int64(4), "migrate": int64(1), "shutdown": int64(2), "block": int64(1), "unknown": int64(0), "room": "Yes", "verdict": "Blocked"},
		"cap-c": {"vms": int64(1), "migrate": int64(1), "shutdown": int64(0), "block": int64(0), "unknown": int64(0), "room": "Yes", "verdict": "Ready"},
		"cap-d": {"vms": int64(0), "migrate": int64(0), "shutdown": int64(0), "block": int64(0), "unknown": int64(0), "room": "Not needed", "verdict": "Ready"},
	}
	for node, cols := range want {
		for k, v := range cols {
			if got := rows[node][k]; got != v {
				t.Errorf("%s %s = %v, want %v", node, k, got, v)
			}
		}
	}
	blocked, _ := rows["cap-b"]["blockedBy"].(string)
	if !strings.Contains(blocked, "team/b-blocked") || !strings.Contains(blocked, "PVC data is not shared") {
		t.Errorf("blockedBy = %q, want the VM and the cluster's reason", blocked)
	}
	if rows["cap-a"]["blockedBy"] != nil {
		t.Errorf("a node with no blocker names none: %v", rows["cap-a"]["blockedBy"])
	}

	vms := tableRows(t, s, "drainVMs")
	outcomes := map[string]string{"team/a-vm1": "Migrates", "team/b-migrates": "Migrates", "team/b-blocked": "Blocks the drain",
		"team/b-none": "Shuts down", "team/b-pending-x": "Shuts down", "team/c-vm1": "Migrates"}
	for id, o := range outcomes {
		if vms[id]["outcome"] != o {
			t.Errorf("%s outcome = %v, want %s", id, vms[id]["outcome"], o)
		}
	}
	if r, _ := vms["team/b-blocked"]["reason"].(string); !strings.Contains(r, "PVC data is not shared") {
		t.Errorf("b-blocked reason = %q", r)
	}
	if r, _ := vms["team/b-none"]["reason"].(string); !strings.Contains(r, "None") {
		t.Errorf("b-none reason = %q", r)
	}
}

func TestWhatEachEvictionStrategyDoesToAnInstanceOnADrain(t *testing.T) {
	cases := []struct {
		strategy, migratable, outcome string
	}{
		{"LiveMigrate", "True", "Migrates"},
		{"LiveMigrate", "False", "Blocks the drain"},
		{"LiveMigrate", "", "Not known"},
		{"LiveMigrateIfPossible", "True", "Migrates"},
		{"LiveMigrateIfPossible", "False", "Shuts down"},
		{"LiveMigrateIfPossible", "", "Not known"},
		{"None", "False", "Shuts down"},
		{"None", "", "Shuts down"},
		{"External", "True", "Blocks the drain"},
		{"", "True", "Not known"},
		{"Unheard", "True", "Not known"},
	}
	for _, tc := range cases {
		c := cluster{nodes: []string{node("n1", "8", "32Gi"), node("n2", "8", "32Gi")}, vmis: []string{vmi("v", "n1", 1, "1Gi", tc.strategy, tc.migratable)}}
		got := c.rows(t, "drainVMs")["team/v"]["outcome"]
		if got != tc.outcome {
			t.Errorf("%q / migratable %q: %v, want %s", tc.strategy, tc.migratable, got, tc.outcome)
		}
	}
}

func TestAnInstanceWithNoStrategyOfItsOwnTakesTheClustersDefault(t *testing.T) {
	c := cluster{nodes: []string{node("n1", "8", "32Gi"), node("n2", "8", "32Gi")}, vmis: []string{vmi("v", "n1", 1, "1Gi", "", "True")}}
	s := c.snap(t)
	s.Objects[snapshot.ResKubeVirt] = parse(t, `{"metadata":{"name":"kubevirt"},"spec":{"configuration":{"evictionStrategy":"LiveMigrate"}}}`)
	if got := tableRows(t, s, "drainVMs")["team/v"]["outcome"]; got != "Migrates" {
		t.Errorf("outcome = %v", got)
	}
}

func TestADrainIsNeverReadyWhileAnyInstanceIsNotKnown(t *testing.T) {
	c := cluster{nodes: []string{node("n1", "8", "32Gi"), node("n2", "8", "32Gi")}, vmis: []string{
		vmi("fine", "n1", 1, "1Gi", "LiveMigrate", "True"), vmi("odd", "n1", 1, "1Gi", "LiveMigrate", "")}}
	row := c.rows(t, "drain")["n1"]
	if row["verdict"] != "Not known" || row["unknown"] != int64(1) {
		t.Errorf("row = %v", row)
	}
}

func TestADrainWithNoRoomSaysSoAndOneThatFitsDoesNot(t *testing.T) {
	c := cluster{nodes: []string{node("n1", "16", "64Gi"), node("n2", "4", "8Gi")}, vmis: []string{
		vmi("big", "n1", 8, "16Gi", "LiveMigrate", "True"),
		vmi("on-n2", "n2", 1, "1Gi", "LiveMigrate", "True")}}
	rows := c.rows(t, "drain")
	// n1's big instance needs 8 vCPUs and 16 GiB; n2 has 3 cores and 7 GiB free.
	if rows["n1"]["room"] != "No" || rows["n1"]["verdict"] != "No room" {
		t.Errorf("n1 = %v", rows["n1"])
	}
	// n2's instance needs 1 / 1 GiB; n1 has 16 cores and 64 GiB less 8 / 16 free.
	if rows["n2"]["room"] != "Yes" || rows["n2"]["verdict"] != "Ready" {
		t.Errorf("n2 = %v", rows["n2"])
	}
}

func TestInstancesAreCheckedOneByOneNotAsOnePooledTotal(t *testing.T) {
	// Two nodes each have 6 free cores; two 4-core instances fit (one each), a 10-core one does not though 12 are free in all.
	c := cluster{nodes: []string{node("src", "32", "128Gi"), node("p", "6", "64Gi"), node("q", "6", "64Gi")}, vmis: []string{
		vmi("ten", "src", 10, "1Gi", "LiveMigrate", "True")}}
	if got := c.rows(t, "drain")["src"]["room"]; got != "No" {
		t.Errorf("room = %v, want No: no single node has 10 free cores", got)
	}
}

func TestADrainAloneOnTheClusterHasNowhereToGo(t *testing.T) {
	c := cluster{nodes: []string{node("only", "8", "32Gi")}, vmis: []string{vmi("v", "only", 1, "1Gi", "LiveMigrate", "True")}}
	if got := c.rows(t, "drain")["only"]["verdict"]; got != "No room" {
		t.Errorf("verdict = %v", got)
	}
}

func TestRoomIsNotKnownWhenAnotherNodesHeadroomIsNot(t *testing.T) {
	bare := `{"metadata":{"name":"bare","labels":{"kubevirt.io/schedulable":"true"}},"status":{"conditions":[{"type":"Ready","status":"True"}]}}`
	c := cluster{nodes: []string{node("n1", "8", "32Gi"), bare}, vmis: []string{vmi("v", "n1", 1, "1Gi", "LiveMigrate", "True")}}
	row := c.rows(t, "drain")["n1"]
	if row["room"] != nil || row["verdict"] != "Not known" {
		t.Errorf("row = %v, want room and verdict not known", row)
	}
}

func TestWhenInstancesCannotBeReadNoNodeIsReadyToDrain(t *testing.T) {
	limited := snapshot.Scope{Namespaces: []string{"team"}, Refusals: []snapshot.Refusal{{Resource: snapshot.ResVMIs, Verb: "list"}}}
	c := cluster{nodes: []string{node("n1", "8", "32Gi")}, scope: &limited}
	row := c.rows(t, "drain")["n1"]
	if row["verdict"] != "Not known" || row["vms"] != nil {
		t.Errorf("row = %v", row)
	}
	r := c.report(t, "drain")
	if len(r.Notes) == 0 {
		t.Errorf("the report says nothing about what could not be read")
	}
}

func TestTheDrainSummaryCountsNodesByVerdict(t *testing.T) {
	r := buildReport(t, loadEdge(t, "capacity"), "drain")
	wantCard(t, r, "ready", 3)
	wantCard(t, r, "blocked", 1)
	if len(r.Related) != 1 || r.Related[0].ID != "drainVMs" {
		t.Errorf("related = %+v, want the per-VM table", r.Related)
	}
}

func TestANodeWhoseVMsShutDownIsSaidToShutThemDownNotReady(t *testing.T) {
	c := cluster{nodes: []string{node("n1", "8", "32Gi"), node("n2", "8", "32Gi")}, vmis: []string{
		vmi("moves", "n1", 1, "1Gi", "LiveMigrate", "True"), vmi("stops", "n1", 1, "1Gi", "None", "True")}}
	row := c.rows(t, "drain")["n1"]
	if row["verdict"] != "Shuts VMs down" || row["shutdown"] != int64(1) {
		t.Errorf("row = %v", row)
	}
	wantCard(t, c.report(t, "drain"), "shuts", 1)
	wantCard(t, c.report(t, "drain"), "ready", 1) // n2 has nothing on it
}

func TestADrainReportSaysWhatItDoesNotCheckInNotesCardsAndColumnHelp(t *testing.T) {
	r := cluster{nodes: []string{node("n1", "8", "32Gi")}}.report(t, "drain")
	notes := strings.Join(r.Notes, " ")
	for _, want := range []string{"PodDisruptionBudgets", "node selectors", "one node at a time", "first-fit"} {
		if !strings.Contains(notes, want) {
			t.Errorf("the notes do not say %q: %q", want, notes)
		}
	}
	if c := cardOf(t, r, "ready"); !strings.Contains(c.Note, "PodDisruptionBudgets") {
		t.Errorf("the ready card does not carry the caveat: %+v", c)
	}
	tbl, _ := tables.Get("drain")
	for _, col := range tbl.Columns {
		if col.Key == "verdict" && !strings.Contains(col.Help, "PodDisruptionBudgets") {
			t.Errorf("the verdict column help does not say what is not checked: %q", col.Help)
		}
	}
}
