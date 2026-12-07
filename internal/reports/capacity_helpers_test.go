package reports_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/reports"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// loadEdge reads the hand-written bundle kept as plain JSON files in fixtures/edge/<name>.
func loadEdge(t *testing.T, name string) *snapshot.Snapshot {
	t.Helper()
	dir := filepath.Join("..", "..", "fixtures", "edge", name)
	b := &fixtures.Bundle{}
	raw, err := os.ReadFile(filepath.Join(dir, "meta.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &b.Meta); err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*_*_*.json"))
	for _, f := range files {
		parts := strings.SplitN(strings.TrimSuffix(filepath.Base(f), ".json"), "_", 3)
		group := parts[0]
		if group == "core" {
			group = ""
		}
		var list struct {
			Items []snapshot.Object `json:"items"`
		}
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, &list); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		b.Lists = append(b.Lists, fixtures.List{Group: group, Version: parts[1], Resource: parts[2], Items: list.Items})
	}
	return b.Snapshot()
}

// useSettings sets the report settings for one test.
func useSettings(t *testing.T, change func(*reports.Settings)) {
	t.Helper()
	s := reports.DefaultSettings()
	change(&s)
	if err := reports.Configure(s); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reports.Configure(reports.DefaultSettings()) })
}

// cluster is a small cluster built in code: nodes and instances, and the kinds that
// change the answer.
type cluster struct {
	nodes, vmis []string
	hco         string
	missing     []string
	scope       *snapshot.Scope
}

// node is a Ready node, schedulable for VMs, with the cores and memory given.
func node(name, cores, mem string, mods ...string) string {
	extra := strings.Join(mods, "")
	return fmt.Sprintf(`{"metadata":{"name":%q,"labels":{"kubevirt.io/schedulable":"true"}},"spec":{%s},"status":{"capacity":{"cpu":%q,"memory":%q},"allocatable":{"cpu":%q,"memory":%q},"conditions":[{"type":"Ready","status":"True"}]}}`,
		name, extra, cores, mem, cores, mem)
}

// vmi is a running instance. migratable is "True", "False" or "" for no such condition.
func vmi(name, on string, vcpus int, mem, strategy, migratable string) string {
	cond := ""
	if migratable != "" {
		cond = fmt.Sprintf(`{"type":"LiveMigratable","status":%q,"message":"%s cannot move"}`, migratable, name)
	}
	spec := ""
	if strategy != "" {
		spec = fmt.Sprintf(`"evictionStrategy":%q`, strategy)
	}
	return fmt.Sprintf(`{"metadata":{"name":%q,"namespace":"team"},"spec":{%s},"status":{"phase":"Running","nodeName":%q,"currentCPUTopology":{"sockets":%d,"cores":1,"threads":1},"memory":{"guestCurrent":%q},"conditions":[%s]}}`,
		name, spec, on, vcpus, mem, cond)
}

func (c cluster) snap(t *testing.T) *snapshot.Snapshot {
	t.Helper()
	s := &snapshot.Snapshot{TakenAt: now, Scope: snapshot.Scope{FullRead: true}, Missing: c.missing, Objects: map[string][]snapshot.Object{
		snapshot.ResNodes: parse(t, c.nodes...), snapshot.ResVMIs: parse(t, c.vmis...), snapshot.ResVMs: nil,
	}}
	if c.scope != nil {
		s.Scope = *c.scope
	}
	if c.hco != "" {
		s.Objects[snapshot.ResHyperConverged] = parse(t, c.hco)
	}
	return s
}

func (c cluster) rows(t *testing.T, id string) map[string]map[string]tables.Cell {
	t.Helper()
	tbl, ok := tables.Get(id)
	if !ok {
		t.Fatalf("no %s table is registered", id)
	}
	return rowsOf(tbl.Rows(c.snap(t)))
}

func rowsOf(rs []tables.Row) map[string]map[string]tables.Cell {
	out := map[string]map[string]tables.Cell{}
	for _, r := range rs {
		out[r.ID] = r.Cells
	}
	return out
}

func (c cluster) report(t *testing.T, id string) reports.Report {
	t.Helper()
	r, ok := reports.Build(c.snap(t), id, reports.Rates{})
	if !ok {
		t.Fatalf("no %s report", id)
	}
	return r
}
