package reports_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/health"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// The demo shows only what a real cluster can show. Regional DR is set up on it for the prod
// namespace, Kasten is installed, and IBM Cloud Backup and Recovery's connector runs, so its VMs fall into
// every state the DR status table names except "not installed" and "not known" (a cluster that can be read
// shows neither for a product that is there).
func TestTheDemoClusterShowsEveryRegionalDRAndKastenState(t *testing.T) {
	s := demo.Snapshot()
	tbl, ok := tables.Get("drStatus")
	if !ok {
		t.Fatal("no drStatus table is registered")
	}
	got := map[string]map[string]bool{"regional": {}, "kasten": {}, "brs": {}, "seen": {}}
	byVM := map[string]map[string]tables.Cell{}
	for _, r := range tbl.Rows(s) {
		byVM[r.ID] = r.Cells
		for k := range got {
			v, _ := r.Cells[k].(string)
			got[k][v] = true
		}
	}
	for k, want := range map[string][]string{
		"regional": {"In a replication group", "Some disks in a replication group", "Group covers its namespace but does not list its disks", "No replication group lists its disks"},
		"kasten":   {"A policy selects it", "A policy selects it, but it takes no scheduled backups", "A restore point, and no policy selects it", "No policy selects it"},
		"brs":      {"Not visible from the cluster"},
		"seen":     {"No DR or backup VirtLens can see"},
	} {
		for _, w := range want {
			if !got[k][w] {
				t.Errorf("no demo VM has %s = %q: %v", k, w, got[k])
			}
		}
	}
	for _, bad := range []string{"Not installed", "Not known"} {
		for k := range got {
			if got[k][bad] {
				t.Errorf("a demo VM has %s = %q", k, bad)
			}
		}
	}
	rows := map[string]map[string]any{}
	for id, c := range byVM {
		rows[id] = map[string]any{}
		for k, v := range c {
			rows[id][k] = v
		}
	}
	if r := rows["prod/web-02"]; !strings.Contains(fmt.Sprint(r["seen"]), "Regional DR") || r["role"] != "Primary" || r["interval"] != "5m" {
		t.Errorf("prod/web-02: %v", r)
	}
	if r := rows["prod/web-03"]; !strings.Contains(fmt.Sprint(r["cloneDisks"]), "web-03-rootdisk") || r["protected"] != "False" {
		t.Errorf("prod/web-03: %v", r)
	}
}

func TestDR001AndDR002FireOnTheDemo(t *testing.T) {
	res := health.Run(demo.Snapshot())
	byCheck := map[string][]string{}
	for _, f := range res.Findings {
		byCheck[f.CheckID] = append(byCheck[f.CheckID], f.Object.Namespace+"/"+f.Object.Name)
	}
	for _, id := range []string{"DR001", "DR002"} {
		if len(byCheck[id]) == 0 {
			t.Errorf("%s does not fire on the demo", id)
		}
	}
	want := map[string]bool{"prod/web-02": false, "prod/web-03": false, "prod/db-01": false}
	for _, n := range byCheck["DR001"] {
		if _, ok := want[n]; ok {
			want[n] = true
		}
	}
	for n, seen := range want {
		if !seen {
			t.Errorf("DR001 does not name %s: %v", n, byCheck["DR001"])
		}
	}
	if got := byCheck["DR002"]; len(got) != 1 || got[0] != "prod/web-03" {
		t.Errorf("DR002 names %v, want prod/web-03", got)
	}
}
