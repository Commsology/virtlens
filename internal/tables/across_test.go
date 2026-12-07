package tables_test

import (
	"bytes"
	"encoding/csv"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/tables"
)

// twoClusters is the same six VMs read from two clusters named east and west,
// west with one more VM, so the totals tell the clusters apart.
func twoClusters(t *testing.T) []tables.ClusterPart {
	t.Helper()
	east := sample(t)
	west := snapOf(t,
		vmSpec{"prod", "web-1", "Running", "4Gi", 2, "node-1", "RHEL 9", true},
		vmSpec{"ops", "bastion", "Running", "2Gi", 1, "node-1", "RHEL 9", true},
	)
	return []tables.ClusterPart{
		{Info: tables.ClusterInfo{Name: "east", UID: "uid-east"}, Snap: east},
		{Info: tables.ClusterInfo{Name: "west", UID: "uid-west"}, Snap: west},
	}
}

func vmsWithCluster(t *testing.T) tables.Table {
	t.Helper()
	tbl, _ := tables.Get("vms")
	return tbl.WithCluster()
}

func queryOf(t *testing.T, tbl tables.Table, raw string) tables.Query {
	t.Helper()
	v, err := url.ParseQuery(raw)
	if err != nil {
		t.Fatal(err)
	}
	q, err := tables.ParseQuery(tbl, v)
	if err != nil {
		t.Fatal(err)
	}
	return q
}

func TestTheClusterColumnIsDefinedOnceAndNoRegistryTableHoldsIt(t *testing.T) {
	col := tables.ClusterColumn()
	if col.Key != "cluster" || col.Label != tables.ClusterColumnLabel || col.Filter != tables.FilterEnum || !col.Sort || !col.Default {
		t.Fatalf("cluster column = %+v", col)
	}
	for _, tbl := range tables.All() {
		if _, has := tbl.Column("cluster"); has {
			t.Errorf("table %s holds a cluster column of its own; the column is added by WithCluster from one definition", tbl.ID)
		}
		with := tbl.WithCluster()
		if with.Columns[0].Key != "cluster" || len(with.Columns) != len(tbl.Columns)+1 {
			t.Errorf("table %s: WithCluster did not put the Cluster column first", tbl.ID)
		}
		if with.Columns[0] != col {
			t.Errorf("table %s: WithCluster did not use the one definition", tbl.ID)
		}
	}
}

func TestRowsAcrossClustersCarryTheirClusterAndKeepIDsApart(t *testing.T) {
	tbl := vmsWithCluster(t)
	parts := twoClusters(t)
	res := tbl.RunAcross(parts, queryOf(t, tbl, "pageSize=100"))
	if res.Total != 8 || res.UnfilteredTotal != 8 {
		t.Fatalf("total %d / %d, want 8 (six east and two west)", res.Total, res.UnfilteredTotal)
	}
	seen := map[string]bool{}
	byCluster := map[string]int{}
	for _, r := range res.Rows {
		if seen[r.ID] {
			t.Errorf("row id %q appears twice: web-1 is in both clusters", r.ID)
		}
		seen[r.ID] = true
		c, _ := r.Cells["cluster"].(string)
		byCluster[c]++
		if !strings.HasPrefix(r.ID, c+"/") {
			t.Errorf("row id %q does not start with its cluster %q", r.ID, c)
		}
	}
	if byCluster["east"] != 6 || byCluster["west"] != 2 {
		t.Errorf("rows by cluster = %v", byCluster)
	}
	if got := res.Facets["cluster"]; got["east"] != 6 || got["west"] != 2 {
		t.Errorf("cluster facet = %v", got)
	}
}

func TestAFilterOnTheClusterColumnKeepsOnlyThatCluster(t *testing.T) {
	tbl := vmsWithCluster(t)
	res := tbl.RunAcross(twoClusters(t), queryOf(t, tbl, "filter=cluster:eq:west&pageSize=100"))
	if res.Total != 2 {
		t.Fatalf("total %d, want 2", res.Total)
	}
	if res.UnfilteredTotal != 8 {
		t.Errorf("unfiltered total %d, want 8", res.UnfilteredTotal)
	}
	for _, r := range res.Rows {
		if r.Cells["cluster"] != "west" {
			t.Errorf("row %v is not from west", r)
		}
	}
}

func TestSortingByClusterAndSearchingByItsName(t *testing.T) {
	tbl := vmsWithCluster(t)
	res := tbl.RunAcross(twoClusters(t), queryOf(t, tbl, "sort=cluster:desc&pageSize=100"))
	if res.Rows[0].Cells["cluster"] != "west" || res.Rows[len(res.Rows)-1].Cells["cluster"] != "east" {
		t.Errorf("descending by cluster did not start with west")
	}
	res = tbl.RunAcross(twoClusters(t), queryOf(t, tbl, "q=west&pageSize=100"))
	if res.Total != 2 {
		t.Errorf("searching the cluster name found %d rows, want the 2 of west", res.Total)
	}
}

func TestRowsAcrossAClusterWithNoSnapshotAreAbsentNotZeroRows(t *testing.T) {
	tbl := vmsWithCluster(t)
	parts := twoClusters(t)
	res := tbl.RunAcross(parts[:1], queryOf(t, tbl, "pageSize=100"))
	if res.Total != 6 {
		t.Errorf("total %d, want 6", res.Total)
	}
	if got := res.Facets["cluster"]; len(got) != 1 {
		t.Errorf("a cluster that was not read must not appear in the facet as 0: %v", got)
	}
}

func TestAMergedCSVLabelsEveryRowWithItsClusterAndUID(t *testing.T) {
	tbl := vmsWithCluster(t)
	parts := twoClusters(t)
	q := queryOf(t, tbl, "columns=name,namespace&sort=name")
	rows := tbl.SelectAcross(parts, q)
	var buf bytes.Buffer
	base, _ := tables.Get("vms")
	if err := tables.WriteCSVMerged(&buf, base, rows, q.Columns, parts); err != nil {
		t.Fatal(err)
	}
	recs, err := csv.NewReader(&buf).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(recs[0], "|"); got != "VM|Namespace|Cluster|Cluster UID" {
		t.Fatalf("header %s", got)
	}
	if len(recs) != 9 {
		t.Fatalf("%d records, want a header and 8 rows", len(recs))
	}
	counts := map[string]int{}
	for _, r := range recs[1:] {
		want := map[string]string{"east": "uid-east", "west": "uid-west"}[r[2]]
		if want == "" || r[3] != want {
			t.Errorf("row %q: cluster and UID do not agree", r)
		}
		counts[r[2]]++
	}
	if counts["east"] != 6 || counts["west"] != 2 {
		t.Errorf("counts %v", counts)
	}
	if !slices.IsSorted(namesOf(recs[1:])) {
		t.Errorf("the merged CSV is not in the requested order")
	}
}

func namesOf(recs [][]string) []string {
	out := make([]string, len(recs))
	for i, r := range recs {
		out[i] = strings.ToLower(r[0])
	}
	return out
}
