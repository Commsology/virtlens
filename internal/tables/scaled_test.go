package tables_test

import (
	"bytes"
	"encoding/csv"
	"net/url"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

func twoNodes(t *testing.T) *snapshot.Snapshot {
	t.Helper()
	big := `{"metadata":{"name":"big"},"status":{"capacity":{"cpu":"96"},"allocatable":{"cpu":"95500m","memory":"376Gi"}}}`
	small := `{"metadata":{"name":"small"},"status":{"capacity":{"cpu":"8"},"allocatable":{"cpu":"7500m","memory":"30Gi"}}}`
	top := `"currentCPUTopology":{"sockets":1,"cores":24,"threads":1},"memory":{"guestCurrent":"14Gi"}`
	return &snapshot.Snapshot{Scope: snapshot.Scope{FullRead: true}, Objects: map[string][]snapshot.Object{
		snapshot.ResNodes: objs(t, big, small),
		snapshot.ResVMIs:  objs(t, vmiOn("small", "Running", top)),
	}}
}

func nodeCSV(t *testing.T, raw string) [][]string {
	t.Helper()
	tbl := nodesTable(t)
	v, _ := url.ParseQuery(raw)
	q, err := tables.ParseQuery(tbl, v)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := tables.WriteCSV(&buf, tbl, tbl.Select(twoNodes(t), q), q.Columns); err != nil {
		t.Fatal(err)
	}
	recs, err := csv.NewReader(&buf).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	return recs
}

func TestCoresAndRatiosAreWrittenAsPlainDecimalsInTheCSV(t *testing.T) {
	recs := nodeCSV(t, "columns=name,cpuCapacity,cpuAllocatable,cpuOvercommit,memOvercommit&sort=name")
	if got := strings.Join(recs[0], "|"); got != "Node|CPU capacity (cores)|CPU allocatable (cores)|CPU overcommit (ratio)|Memory overcommit (ratio)" {
		t.Fatalf("header %s", got)
	}
	if got := strings.Join(recs[1], "|"); got != "big|96|95.5|0|0" {
		t.Errorf("big: %s (millicores must not leak into the file)", got)
	}
	if got := strings.Join(recs[2], "|"); got != "small|8|7.5|3.2|0.47" {
		t.Errorf("small: %s", got)
	}
}

func TestARangeFilterOnCoresAndRatiosTakesDecimals(t *testing.T) {
	tbl := nodesTable(t)
	for raw, want := range map[string]string{
		"filter=cpuOvercommit:gte:3":    "small",
		"filter=cpuOvercommit:gte:3.2":  "small",
		"filter=cpuOvercommit:gte:3.21": "",
		"filter=cpuAllocatable:eq:95.5": "big",
		"filter=cpuAllocatable:lte:7.5": "small",
		"filter=cpuCapacity:gte:8":      "big,small",
		"filter=name:eq:small":          "small",
	} {
		v, _ := url.ParseQuery(raw)
		q, err := tables.ParseQuery(tbl, v)
		if err != nil {
			t.Fatalf("%s: %v", raw, err)
		}
		var got []string
		for _, r := range tbl.Select(twoNodes(t), q) {
			got = append(got, r.ID)
		}
		if strings.Join(got, ",") != want {
			t.Errorf("%s -> %v, want %s", raw, got, want)
		}
	}
	v, _ := url.ParseQuery("filter=cpuOvercommit:gte:lots")
	if _, err := tables.ParseQuery(tbl, v); err == nil {
		t.Error("a word is not a number")
	}
}

func TestTheNodeColumnOfTheVMsTableLinksToTheNodesTableFilteredToThatNode(t *testing.T) {
	vms, _ := tables.Get("vms")
	col, ok := vms.Column("node")
	if !ok || col.Type != tables.TypeLink || col.LinkTable != "nodes" || col.LinkColumn != "name" {
		t.Fatalf("%+v", col)
	}
	nodes, ok := tables.Get(col.LinkTable)
	if !ok {
		t.Fatal("the link names a table that does not exist")
	}
	target, ok := nodes.Column(col.LinkColumn)
	if !ok || (target.Filter != tables.FilterText && target.Filter != tables.FilterEnum) {
		t.Fatalf("the link's column cannot be filtered with eq: %+v", target)
	}
}

func TestEveryLinkColumnNamesAnExistingTableAndFilterableColumn(t *testing.T) {
	for _, tbl := range tables.All() {
		for _, c := range tbl.Columns {
			if c.Type != tables.TypeLink {
				if c.LinkTable != "" || c.LinkColumn != "" || c.LinkKindColumn != "" {
					t.Errorf("%s.%s is not a link but names a target", tbl.ID, c.Key)
				}
				continue
			}
			if c.LinkKindColumn != "" {
				// Its target depends on the row's kind: the kind must be a column of the same table and every kind it can name must open a real table.
				if c.LinkTable != "" || c.LinkColumn != "" {
					t.Errorf("%s.%s names one target and a kind column", tbl.ID, c.Key)
				}
				if _, ok := tbl.Column(c.LinkKindColumn); !ok {
					t.Errorf("%s.%s takes its kind from missing column %q", tbl.ID, c.Key, c.LinkKindColumn)
				}
				for kind, to := range tables.LinkKinds() {
					target, ok := tables.Get(to.Table)
					if !ok {
						t.Errorf("kind %s opens missing table %q", kind, to.Table)
						continue
					}
					for _, col := range []string{"name", "namespace"} {
						if tc, ok := target.Column(col); (col == "name" || to.Namespaced) && (!ok || tc.Filter == tables.FilterNone) {
							t.Errorf("kind %s opens %s, whose %s cannot be filtered", kind, to.Table, col)
						}
					}
				}
				continue
			}
			target, ok := tables.Get(c.LinkTable)
			if !ok {
				t.Errorf("%s.%s links to missing table %q", tbl.ID, c.Key, c.LinkTable)
				continue
			}
			if tc, ok := target.Column(c.LinkColumn); !ok || tc.Filter == tables.FilterNone {
				t.Errorf("%s.%s links to %s.%s which cannot be filtered", tbl.ID, c.Key, c.LinkTable, c.LinkColumn)
			}
		}
	}
}
