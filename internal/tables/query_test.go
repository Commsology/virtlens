package tables_test

import (
	"fmt"
	"net/url"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

type vmSpec struct {
	ns, name, status, mem string
	cpus                  int
	node, os              string
	agent                 bool
}

// snapOf builds a snapshot of VMs; a VM with a node has a running instance.
func snapOf(t *testing.T, specs ...vmSpec) *snapshot.Snapshot {
	t.Helper()
	var vms, vmis []string
	for _, s := range specs {
		cpu := ""
		if s.cpus > 0 {
			cpu = fmt.Sprintf(`"cpu":{"cores":%d},`, s.cpus)
		}
		vms = append(vms, fmt.Sprintf(`{"metadata":{"name":%q,"namespace":%q},"status":{"printableStatus":%q},
		  "spec":{"template":{"spec":{"domain":{%s"memory":{"guest":%q}}}}}}`, s.name, s.ns, s.status, cpu, s.mem))
		if s.node != "" {
			ag := "False"
			if s.agent {
				ag = "True"
			}
			vmis = append(vmis, fmt.Sprintf(`{"metadata":{"name":%q,"namespace":%q},"status":{"nodeName":%q,
			  "guestOSInfo":{"prettyName":%q},"conditions":[{"type":"AgentConnected","status":%q}]}}`, s.name, s.ns, s.node, s.os, ag))
		}
	}
	return &snapshot.Snapshot{Objects: map[string][]snapshot.Object{snapshot.ResVMs: objs(t, vms...), snapshot.ResVMIs: objs(t, vmis...)}}
}

func sample(t *testing.T) *snapshot.Snapshot {
	return snapOf(t,
		vmSpec{"prod", "web-1", "Running", "4Gi", 2, "node-1", "RHEL 9", true},
		vmSpec{"prod", "web-2", "Running", "8Gi", 4, "node-2", "RHEL 9", true},
		vmSpec{"prod", "db-1", "Running", "32Gi", 8, "node-1", "RHEL 8", false},
		vmSpec{"dev", "test-1", "Stopped", "2Gi", 1, "", "", false},
		vmSpec{"dev", "test-2", "Stopped", "", 0, "", "", false},
		vmSpec{"dev", "win-1", "Running", "16Gi", 4, "node-3", "Windows Server 2022", true},
	)
}

func parse(t *testing.T, raw string) (tables.Query, error) {
	t.Helper()
	tbl, _ := tables.Get("vms")
	v, err := url.ParseQuery(raw)
	if err != nil {
		t.Fatal(err)
	}
	return tables.ParseQuery(tbl, v)
}

func run(t *testing.T, raw string) tables.Result {
	t.Helper()
	q, err := parse(t, raw)
	if err != nil {
		t.Fatalf("ParseQuery(%q): %v", raw, err)
	}
	tbl, _ := tables.Get("vms")
	return tbl.Run(sample(t), q)
}

func ids(r tables.Result) string {
	var out []string
	for _, row := range r.Rows {
		out = append(out, row.ID)
	}
	return strings.Join(out, ",")
}

func TestParseQueryRejectsWhatItCannotUnderstandAndNamesTheProblem(t *testing.T) {
	for _, c := range []struct{ raw, want string }{
		{"filter=colour:eq:red", `unknown filter column "colour"`},
		{"filter=status:like:Run", `unknown filter operator "like"`},
		{"filter=status:gte:Run", `operator "gte" is not valid for column "status"`},
		{"filter=vcpus:contains:2", `operator "contains" is not valid for column "vcpus"`},
		{"filter=status", `malformed filter "status"`},
		{"filter=status:eq", `malformed filter "status:eq"`},
		{"filter=vcpus:gte:many", `"many" is not a number`},
		{"filter=memory:gte:lots", `"lots" is not a number`},
		{"sort=colour:asc", `unknown sort column "colour"`},
		{"sort=name:sideways", `unknown sort direction "sideways"`},
		{"page=0", `page must be a whole number of 1 or more`},
		{"page=two", `page must be a whole number of 1 or more`},
		{"pageSize=0", `pageSize must be a whole number from 1 to 500`},
		{"pageSize=501", `pageSize must be a whole number from 1 to 500`},
		{"columns=name,colour", `unknown column "colour"`},
	} {
		_, err := parse(t, c.raw)
		if err == nil {
			t.Errorf("%s: no error", c.raw)
			continue
		}
		var qe *tables.QueryError
		if !asQueryError(err, &qe) {
			t.Errorf("%s: error %T is not a *QueryError, so the API would answer 500 instead of 400", c.raw, err)
		}
		if !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error %q does not contain %q", c.raw, err, c.want)
		}
	}
}

func TestParseQueryDefaults(t *testing.T) {
	q, err := parse(t, "")
	if err != nil {
		t.Fatal(err)
	}
	if q.Page != 1 || q.PageSize != 25 || q.SortKey != "" || len(q.Filters) != 0 || q.Q != "" || q.Columns != nil {
		t.Fatalf("defaults: %+v", q)
	}
}

func TestFilterValuesMayContainColons(t *testing.T) {
	q, err := parse(t, "filter=ip:contains:fd00::1")
	if err != nil {
		t.Fatal(err)
	}
	if q.Filters[0].Values[0] != "fd00::1" {
		t.Fatalf("value %q", q.Filters[0].Values[0])
	}
}

func TestFiltersEqInContainsGteLteAndTheyCombine(t *testing.T) {
	for _, c := range []struct{ raw, want string }{
		{"filter=status:eq:Stopped", "dev/test-1,dev/test-2"},
		{"filter=status:in:Stopped,Paused", "dev/test-1,dev/test-2"},
		{"filter=name:contains:WEB", "prod/web-1,prod/web-2"},
		{"filter=vcpus:gte:4", "dev/win-1,prod/db-1,prod/web-2"},
		{"filter=vcpus:lte:1", "dev/test-1"},
		{"filter=vcpus:eq:2", "prod/web-1"},
		{"filter=memory:gte:16Gi", "dev/win-1,prod/db-1"},
		{"filter=memory:lte:4294967296&filter=namespace:eq:prod", "prod/web-1"},
		{"filter=status:eq:Running&filter=agent:eq:Connected&filter=namespace:eq:dev", "dev/win-1"},
	} {
		if got := ids(run(t, c.raw)); got != c.want {
			t.Errorf("%s: got %s, want %s", c.raw, got, c.want)
		}
	}
}

func TestAnUnknownValueNeverMatchesAFilter(t *testing.T) {
	// test-2 has no vCPU count and no memory. "not known" is not 0 and is not 1.
	if got := ids(run(t, "filter=vcpus:lte:1")); strings.Contains(got, "test-2") {
		t.Errorf("a VM with unknown vCPUs matched vcpus<=1: %s", got)
	}
	if got := ids(run(t, "filter=memory:lte:1Gi")); got != "" {
		t.Errorf("a VM with unknown memory matched memory<=1Gi: %s", got)
	}
}

func TestSearchMatchesAnyCellCaseInsensitively(t *testing.T) {
	for _, c := range []struct{ raw, want string }{
		{"q=windows", "dev/win-1"},
		{"q=NODE-1", "prod/db-1,prod/web-1"},
		{"q=stopped", "dev/test-1,dev/test-2"},
		{"q=nothing-like-this", ""},
	} {
		if got := ids(run(t, c.raw)); got != c.want {
			t.Errorf("%s: got %s, want %s", c.raw, got, c.want)
		}
	}
}

func TestSortAscendingDescendingNumericAndUnknownLast(t *testing.T) {
	for _, c := range []struct{ raw, want string }{
		{"sort=name:asc", "prod/db-1,dev/test-1,dev/test-2,prod/web-1,prod/web-2,dev/win-1"},
		{"sort=vcpus:desc", "prod/db-1,dev/win-1,prod/web-2,prod/web-1,dev/test-1,dev/test-2"},
		{"sort=vcpus:asc", "dev/test-1,prod/web-1,dev/win-1,prod/web-2,prod/db-1,dev/test-2"},
		{"sort=memory:desc", "prod/db-1,dev/win-1,prod/web-2,prod/web-1,dev/test-1,dev/test-2"},
		{"sort=node", "prod/db-1,prod/web-1,prod/web-2,dev/win-1,dev/test-1,dev/test-2"},
	} {
		if got := ids(run(t, c.raw)); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", c.raw, got, c.want)
		}
	}
}

func TestPagingReturnsTheSliceAndTheTotals(t *testing.T) {
	r := run(t, "sort=name&page=2&pageSize=4")
	if ids(r) != "prod/web-2,dev/win-1" || r.Total != 6 || r.UnfilteredTotal != 6 || r.Page != 2 || r.PageSize != 4 {
		t.Fatalf("page 2: %s total=%d page=%d size=%d", ids(r), r.Total, r.Page, r.PageSize)
	}
	past := run(t, "page=9&pageSize=4")
	if len(past.Rows) != 0 || past.Total != 6 {
		t.Fatalf("past the end: %d rows, total %d", len(past.Rows), past.Total)
	}
}

func TestTotalsDistinguishAnEmptyTableFromNoMatches(t *testing.T) {
	r := run(t, "filter=status:eq:Nope")
	if r.Total != 0 || r.UnfilteredTotal != 6 {
		t.Fatalf("no match: total=%d unfiltered=%d", r.Total, r.UnfilteredTotal)
	}
	tbl, _ := tables.Get("vms")
	empty := tbl.Run(&snapshot.Snapshot{}, tables.Query{Page: 1, PageSize: 25})
	if empty.Total != 0 || empty.UnfilteredTotal != 0 || empty.Rows == nil {
		t.Fatalf("empty: %+v (Rows must be an empty list, not null)", empty)
	}
}

func TestFacetsCountEachEnumColumnIgnoringItsOwnFilter(t *testing.T) {
	r := run(t, "filter=status:eq:Stopped&filter=namespace:eq:dev")
	if r.Facets["status"]["Running"] != 1 || r.Facets["status"]["Stopped"] != 2 {
		t.Errorf("status facet %v: the status filter must not narrow its own counts", r.Facets["status"])
	}
	if r.Facets["namespace"]["prod"] != 0 || r.Facets["namespace"]["dev"] != 2 {
		t.Errorf("namespace facet %v: other filters must narrow it", r.Facets["namespace"])
	}
	if _, ok := r.Facets["name"]; ok {
		t.Error("a text column has no facet")
	}
	if got := run(t, "").Facets["agent"]; got["Connected"] != 3 || got["Not connected"] != 1 || len(got) != 2 {
		t.Errorf("agent facet %v: unknown values are not counted as a value", got)
	}
}

func TestInFilterValuesEscapeCommasAndBackslashes(t *testing.T) {
	for _, c := range []struct {
		raw  string
		want []string
	}{
		{`filter=status:in:Stopped,Paused`, []string{"Stopped", "Paused"}},
		{`filter=status:in:Ready\, cordoned`, []string{"Ready, cordoned"}},
		{`filter=status:in:Ready\, cordoned,Running`, []string{"Ready, cordoned", "Running"}},
		{`filter=status:in:a\\,b`, []string{`a\`, "b"}},
		{`filter=status:in:a\\\,b`, []string{`a\,b`}},
		{`filter=status:in:a:b,c`, []string{"a:b", "c"}},
		{`filter=status:eq:Ready\, cordoned`, []string{"Ready, cordoned"}},
		{`filter=name:contains:a\,b`, []string{"a,b"}},
	} {
		q, err := parse(t, c.raw)
		if err != nil {
			t.Errorf("%s: %v", c.raw, err)
			continue
		}
		if got := q.Filters[0].Values; strings.Join(got, "|") != strings.Join(c.want, "|") {
			t.Errorf("%s: values %q, want %q", c.raw, got, c.want)
		}
	}
}

func TestAnUnfinishedOrUnknownEscapeIsRefused(t *testing.T) {
	for _, raw := range []string{`filter=status:in:a\`, `filter=status:in:a\xb`, `filter=status:eq:a\`} {
		_, err := parse(t, raw)
		var qe *tables.QueryError
		if err == nil || !asQueryError(err, &qe) || !strings.Contains(err.Error(), "escape") {
			t.Errorf("%s: want a QueryError naming the escape, got %v", raw, err)
		}
	}
}

func TestAValueWithACommaSelectsExactlyItsRows(t *testing.T) {
	snap := snapOf(t,
		vmSpec{"prod", "a", "Ready, cordoned", "4Gi", 2, "node-1", "Linux, custom", true},
		vmSpec{"prod", "b", "Ready", "4Gi", 2, "node-1", "Linux", true},
		vmSpec{"prod", "c", "Cordoned", "4Gi", 2, "node-1", "custom", true},
	)
	tbl, _ := tables.Get("vms")
	for _, c := range []struct{ raw, want string }{
		{`filter=status:in:Ready\, cordoned`, "prod/a"},
		{`filter=status:eq:Ready\, cordoned`, "prod/a"},
		{`filter=status:in:Ready\, cordoned,Cordoned`, "prod/a,prod/c"},
		{`filter=os:in:Linux\, custom`, "prod/a"},
		{`filter=status:in:Ready,Cordoned`, "prod/b,prod/c"},
	} {
		v, _ := url.ParseQuery(c.raw)
		q, err := tables.ParseQuery(tbl, v)
		if err != nil {
			t.Fatalf("%s: %v", c.raw, err)
		}
		if got := ids(tbl.Run(snap, q)); got != c.want {
			t.Errorf("%s: got %s, want %s", c.raw, got, c.want)
		}
	}
}

func TestAFilterOnLabelsAndStorageClassesWithCommasSelectsOnlyThoseRows(t *testing.T) {
	snap := &snapshot.Snapshot{Objects: map[string][]snapshot.Object{snapshot.ResVMs: objs(t,
		`{"metadata":{"name":"a","namespace":"p","labels":{"app":"shop","tier":"web"}},"status":{"printableStatus":"Running"}}`,
		`{"metadata":{"name":"b","namespace":"p","labels":{"app":"shop"}},"status":{"printableStatus":"Running"}}`,
	)}}
	tbl, _ := tables.Get("vms")
	v, _ := url.ParseQuery(`filter=labels:in:app=shop\, tier=web`)
	q, err := tables.ParseQuery(tbl, v)
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(tbl.Run(snap, q)); got != "p/a" {
		t.Errorf("labels with a comma selected %q, want p/a", got)
	}
	disks, _ := tables.Get("disks")
	v, _ = url.ParseQuery(`filter=storageClass:in:fast\,ssd,slow`)
	q, err = tables.ParseQuery(disks, v)
	if err != nil {
		t.Fatal(err)
	}
	if got := q.Filters[0].Values; len(got) != 2 || got[0] != "fast,ssd" || got[1] != "slow" {
		t.Errorf("storage class values %q", got)
	}
}
