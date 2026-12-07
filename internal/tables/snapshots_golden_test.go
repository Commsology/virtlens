package tables_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// snapGolden is a whole table for one snapshot: its state, every row and, for a
// table with totals, the totals of all rows.
func snapGolden(t *testing.T, id string, s *snapshot.Snapshot) []byte {
	t.Helper()
	tbl := netTable(t, id)
	st := tbl.State(s)
	res := tbl.Run(s, tables.Query{Page: 1, PageSize: 500})
	out := struct {
		State, Message string
		Rows           []tables.Row
		Totals         []tables.Total `json:",omitempty"`
	}{st.Kind, st.Message, tbl.Rows(s), res.Totals}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	if err := enc.Encode(out); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestTheSnapshotTablesMatchTheirGoldenFilesOnEveryBundle(t *testing.T) {
	lab, err := fixtures.ReadFile("../../fixtures/lab-2026-11-21.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	demoBundle, err := fixtures.ReadFile("../../fixtures/demo/demo.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	type tc struct {
		table, name string
		s           *snapshot.Snapshot
	}
	var cases []tc
	for _, id := range []string{"snapshots", "snapshotContents"} {
		cases = append(cases, tc{id, "demo", demoBundle.Snapshot()}, tc{id, "lab", lab.Snapshot()})
		for _, e := range []string{"snapshot-policies", "vm-managed-snapshot", "snapshot-verdicts"} {
			cases = append(cases, tc{id, "edge-" + e, netEdge(t, e).Snapshot()})
		}
	}
	for _, c := range cases {
		path := filepath.Join("testdata", "golden", c.table+"-"+c.name+".json")
		got := snapGolden(t, c.table, c.s)
		if os.Getenv("UPDATE_GOLDEN") != "" {
			if err := os.WriteFile(path, got, 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("%s: %v (run UPDATE_GOLDEN=1 go test ./internal/tables, and review the file)", path, err)
			continue
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s differs from %s; if the change is intended run UPDATE_GOLDEN=1 go test ./internal/tables and review the diff", c.table, path)
		}
	}
}

// The lab holds no VM snapshot, no VM snapshot content and no restore (those
// kinds are served, with no object). It holds 13 CSI VolumeSnapshots and 20
// VolumeSnapshotContents (raw files of the 20 November 2026 recapture). Of the
// contents, 7 are bound to no VolumeSnapshot: one is a pre-provisioned content
// (Retain, a snapshot handle) whose VolumeSnapshot does not exist yet, so it is
// Waiting to be bound; two name a VolumeSnapshot that no longer exists and four
// name one that is bound to a newer content (the OS image snapshots the import
// crons replaced); those six are Delete orphans.
func TestTheLabBundleHolds13VolumeSnapshotsAnd7UnboundContents(t *testing.T) {
	lab, err := fixtures.ReadFile("../../fixtures/lab-2026-11-21.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	s := lab.Snapshot()
	rows := netTable(t, "snapshots").Rows(s)
	if len(rows) != 13 {
		t.Errorf("snapshots has %d rows, want the 13 volume snapshots", len(rows))
	}
	for _, r := range rows {
		if r.Cells["kind"] != "VolumeSnapshot" {
			t.Errorf("%s: kind %v, the lab has no VM snapshot", r.ID, r.Cells["kind"])
		}
	}
	policies := map[string]int{}
	for _, r := range netTable(t, "snapshotContents").Rows(s) {
		policies[fmt.Sprint(r.Cells["status"])+"/"+fmt.Sprint(r.Cells["deletionPolicy"])]++
	}
	if policies["Waiting to be bound/Retain"] != 1 || policies["Orphan/Delete"] != 6 || len(policies) != 2 {
		t.Errorf("unbound contents %v, want 1 Waiting to be bound (Retain) and 6 Orphan (Delete)", policies)
	}
}

func edgeRows(t *testing.T, edge, table string) map[string]map[string]tables.Cell {
	t.Helper()
	out := map[string]map[string]tables.Cell{}
	for _, r := range netTable(t, table).Rows(netEdge(t, edge).Snapshot()) {
		out[r.ID] = r.Cells
	}
	return out
}

func TestTheSnapshotPoliciesEdgeBundleMatchesTheHandCalculation(t *testing.T) {
	rows := edgeRows(t, "snapshot-policies", "snapshotContents")
	if len(rows) != 5 {
		t.Fatalf("%d orphans: %v", len(rows), keys(rows))
	}
	for id, want := range map[string]tables.Cell{"retain": "No", "delete": "Yes", "unknown-policy": nil, "away": "Yes", "no-size": "No"} {
		if got, ok := rows[id]["freesSpace"]; !ok || got != want {
			t.Errorf("%s frees space %v (row present %v), want %v", id, got, ok, want)
		}
	}
	if rows["retain"]["size"] != rows["delete"]["size"] || rows["retain"]["driver"] != rows["delete"]["driver"] {
		t.Errorf("retain and delete differ in more than the policy: %v %v", rows["retain"], rows["delete"])
	}
	for _, not := range []string{"bound", "moved-to"} {
		if rows[not] != nil {
			t.Errorf("%s has a VolumeSnapshot and is not an orphan", not)
		}
	}
	s := netEdge(t, "snapshot-policies").Snapshot()
	tbl := netTable(t, "snapshotContents")
	res := tbl.Run(s, tables.Query{Page: 1, PageSize: 25})
	gib := int64(1 << 30)
	const none = -1 // not known
	check := func(key, value string, rows int, bytes, frees int64, unknown int) {
		t.Helper()
		g, ok := totalOf(res, key, value)
		if !ok || g.Rows != rows || g.UnknownSize != unknown || (bytes == 0) != (g.Bytes == nil) || (bytes != 0 && *g.Bytes != bytes*gib) || (frees == none) != (g.FreesBytes == nil) || (frees != none && *g.FreesBytes != frees*gib) {
			t.Errorf("%s %q: %+v, want %d rows, %d GiB, %d GiB freed, %d with no size", key, value, g, rows, bytes, frees, unknown)
		}
	}
	// rbd: retain 100 + delete 100 + unknown-policy 50 + away 10, of which delete and away (110) are freed; unknown-policy's is not counted as freed.
	check("driver", "rbd.csi", 4, 260, 110, 0)
	// vpc: one Retain content with no size: nothing is freed, and that is known.
	check("driver", "vpc.csi", 1, 0, 0, 1)
	check("sourceNamespace", "team", 3, 210, 110, 0)
	// dev: unknown-policy (50 GiB, policy unknown) and no-size (Retain): whether anything is freed is not known.
	check("sourceNamespace", "dev", 2, 50, none, 1)
	check("class", "rbd-retain", 1, 100, 0, 0)
	check("class", "rbd", 3, 160, 110, 0)
	check("class", "", 1, 0, 0, 1)
}

func TestTheVMManagedSnapshotEdgeBundleMatchesTheHandCalculation(t *testing.T) {
	rows := edgeRows(t, "vm-managed-snapshot", "snapshots")
	for id, want := range map[string]map[string]tables.Cell{
		"VMSnapshot/team/nightly": {"vm": "db-01", "ready": "Ready", "indications": "Online, NoGuestAgent", "deletionPolicy": "Retain", "size": int64(80 << 30),
			"sourcePVC": "db-data, db-root", "snapshotClass": "rbd", "vmSnapshot": nil},
		"VMSnapshot/team/broken": {"ready": "Not ready", "phase": "Failed", "error": "failed to take snapshot: volume snapshot class not found", "size": nil, "sourcePVC": nil},
		// Owner reference.
		"VolumeSnapshot/team/vmsnapshot-1-volume-rootdisk": {"vmSnapshot": "nightly", "vm": "db-01", "size": int64(50 << 30), "deletionPolicy": "Delete", "snapshotClass": "rbd", "sourcePVC": "db-root"},
		// Only the content's volume backups name it.
		"VolumeSnapshot/team/vmsnapshot-1-volume-data": {"vmSnapshot": "nightly", "vm": "db-01", "size": int64(30 << 30)},
		// Made by hand: db-01 is the one VM that uses its claim; no content, so the class decides the policy.
		"VolumeSnapshot/team/by-hand": {"vmSnapshot": nil, "vm": "db-01", "size": int64(30 << 30), "deletionPolicy": "Delete", "content": nil},
	} {
		got := rows[id]
		if got == nil {
			t.Errorf("no row %s in %v", id, keys(rows))
			continue
		}
		for k, w := range want {
			if got[k] != w {
				t.Errorf("%s %s = %#v, want %#v", id, k, got[k], w)
			}
		}
	}
	if orphans := edgeRows(t, "vm-managed-snapshot", "snapshotContents"); len(orphans) != 0 {
		t.Errorf("contents of volume snapshots that exist are orphans: %v", keys(orphans))
	}
}

func TestTheSnapshotVerdictsEdgeBundleMatchesTheHandCalculation(t *testing.T) {
	rows := edgeRows(t, "snapshot-verdicts", "snapshotContents")
	want := map[string]string{"pre": "Waiting to be bound", "dying": "Being deleted", "orphan-delete": "Orphan", "orphan-retain": "Orphan"}
	if len(rows) != len(want) {
		t.Fatalf("%d rows %v, want %d: live is bound, made is named by a VM snapshot content, member by a group snapshot content", len(rows), keys(rows), len(want))
	}
	for id, status := range want {
		if rows[id]["status"] != status {
			t.Errorf("%s status %v, want %s", id, rows[id]["status"], status)
		}
	}
	if rows["dying"]["freesSpace"] != nil || rows["pre"]["freesSpace"] != nil {
		t.Error("only an orphan promises that deleting it frees space")
	}
	res := netTable(t, "snapshotContents").Run(netEdge(t, "snapshot-verdicts").Snapshot(), tables.Query{Page: 1, PageSize: 25})
	gib := int64(1 << 30)
	// Only the two orphans count: 20 GiB (Delete, freed) and 30 GiB (Retain, not freed). pre (40 GB) and dying (10 GiB) do not.
	g, ok := totalOf(res, "driver", "rbd.csi")
	if !ok || g.Rows != 2 || g.Bytes == nil || *g.Bytes != 50*gib || g.FreesBytes == nil || *g.FreesBytes != 20*gib || g.UnknownSize != 0 {
		t.Errorf("rbd.csi %+v", g)
	}
}
