package tables_test

import (
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

func search(t *testing.T, q string) tables.SearchResult {
	t.Helper()
	return tables.Search(demo.Snapshot(), q)
}

func group(t *testing.T, r tables.SearchResult, table string) tables.SearchGroup {
	t.Helper()
	for _, g := range r.Groups {
		if g.Table == table {
			return g
		}
	}
	return tables.SearchGroup{}
}

func hitFor(g tables.SearchGroup, column string) (tables.SearchHit, bool) {
	for _, h := range g.Hits {
		if h.Column == column {
			return h, true
		}
	}
	return tables.SearchHit{}, false
}

func TestANameMatchesAnyCaseAndLinksToTheRowThroughTheFilterEscapeRule(t *testing.T) {
	for _, q := range []string{"etl-01", "ETL-0", "tl-01"} {
		h, ok := hitFor(group(t, search(t, q), "vms"), "name")
		if !ok {
			t.Fatalf("%q: no hit on the VM name", q)
		}
		if h.Value != "etl-01" || h.VM != "data/etl-01" || h.Rows != 1 || h.Label != "VM" {
			t.Errorf("%q: %+v", q, h)
		}
		if h.Href != "/vms?filter=name:eq:etl-01&filter=namespace:eq:data" {
			t.Errorf("%q: href %q selects the row by name and namespace", q, h.Href)
		}
	}
}

func TestAnExactNameRanksBeforeAPartialOne(t *testing.T) {
	g := group(t, search(t, "db-01"), "vms")
	if len(g.Hits) == 0 || g.Hits[0].Value != "db-01" {
		t.Fatalf("hits %+v", g.Hits)
	}
}

func TestAnIPv4AddressMatchesWholeOrByPrefixButNotInTheMiddle(t *testing.T) {
	for _, q := range []string{"10.129.2.90", "10.129.2.9", "10.129.", "10.1"} {
		r := search(t, q)
		if _, ok := hitFor(group(t, r, "nics"), "ipv4"); !ok {
			t.Errorf("%q: no hit on a NIC's IPv4", q)
		}
		if _, ok := hitFor(group(t, r, "vms"), "ip"); !ok && !hasAny(group(t, r, "vms"), "ip", "ips") {
			t.Errorf("%q: no hit on a VM's address", q)
		}
	}
	if r := search(t, "129.2.90"); len(group(t, r, "nics").Hits) != 0 || hasAny(group(t, r, "vms"), "ip", "ips") {
		t.Errorf("an address is matched from its start, not from the middle: %+v", r)
	}
}

func hasAny(g tables.SearchGroup, cols ...string) bool {
	for _, c := range cols {
		if _, ok := hitFor(g, c); ok {
			return true
		}
	}
	return false
}

func TestOneAddressOfAListMatchesAndTheLinkSelectsTheRowsThatHoldIt(t *testing.T) {
	h, ok := hitFor(group(t, search(t, "10.205.4.31"), "vms"), "ips")
	if !ok {
		t.Fatal("no hit on the All IPs column")
	}
	if h.Value != "10.205.4.31" || !strings.Contains(h.Href, "ips:eq:10.205.4.31") {
		t.Errorf("%+v: the value is the one address, the link an eq filter that matches one whole element", h)
	}
}

func TestAnIPv6AddressMatchesInAnyCaseAndInExpandedForm(t *testing.T) {
	for _, q := range []string{"fd00:205::21", "FD00:205::21", "fd00:0205:0:0:0:0:0:21", "fd00:205"} {
		if _, ok := hitFor(group(t, search(t, q), "nics"), "ipv6"); !ok {
			t.Errorf("%q: no hit on a NIC's IPv6", q)
		}
	}
}

func TestAMACMatchesWithAnySeparatorAndCase(t *testing.T) {
	for _, q := range []string{"02:00:00:2c:27:f7", "02-00-00-2C-27-F7", "0200.002c.27f7", "02:00:00", "2c27f7", "2C:27:F7"} {
		h, ok := hitFor(group(t, search(t, q), "nics"), "mac")
		if !ok {
			t.Errorf("%q: no hit on a NIC's MAC", q)
			continue
		}
		if h.Value == "" || !strings.HasPrefix(h.Href, "/nics?filter=mac:") {
			t.Errorf("%q: %+v", q, h)
		}
	}
	if r := search(t, "27:f"); len(group(t, r, "nics").Hits) != 0 {
		t.Errorf("a MAC query needs at least four hex digits: %+v", group(t, r, "nics").Hits)
	}
}

func TestANodeNameMatchesAndCollapsesTheRowsOnThatNode(t *testing.T) {
	h, ok := hitFor(group(t, search(t, "node-3"), "vms"), "node")
	if !ok {
		t.Fatal("no hit on the VMs' node column")
	}
	if h.Rows < 2 || h.Value != "node-3" || h.Href != "/vms?filter=node:eq:node-3" || h.VM != "" {
		t.Errorf("%+v: one hit for the node, counting its VMs, linking to the VMs on it", h)
	}
}

func TestANamespaceMatchesAndLinksToTheRowsInIt(t *testing.T) {
	h, ok := hitFor(group(t, search(t, "prod"), "vms"), "namespace")
	if !ok || h.Value != "prod" || h.Href != "/vms?filter=namespace:eq:prod" || h.Rows < 2 {
		t.Fatalf("%+v %v", h, ok)
	}
}

func TestALabelMatchesAndLinksToTheVMsThatCarryIt(t *testing.T) {
	h, ok := hitFor(group(t, search(t, "app=archive"), "vms"), "labels")
	if !ok {
		t.Fatal("no hit on labels")
	}
	if h.Value != "app=archive-01" || h.Href != "/vms?filter=labels:eq:app=archive-01" {
		t.Errorf("%+v", h)
	}
}

func TestACommaInAMatchedValueIsEscapedInTheLink(t *testing.T) {
	h, ok := hitFor(group(t, search(t, "10.205.4.31"), "vms"), "ips")
	if !ok {
		t.Fatal("no hit")
	}
	for _, f := range strings.Split(h.Href, "&filter=") {
		if strings.Contains(f, "ips:") && strings.Contains(f, ", ") {
			t.Errorf("an unescaped list in %q", h.Href)
		}
	}
}

func TestHitsAreLimitedPerTableAndInAllAndSaySoWithoutHidingTheCount(t *testing.T) {
	r := search(t, "-0")
	g := group(t, r, "vms")
	if len(g.Hits) != tables.SearchPerTable || g.Total <= tables.SearchPerTable {
		t.Fatalf("vms: %d hits shown of %d", len(g.Hits), g.Total)
	}
	shown := 0
	for _, g := range r.Groups {
		if len(g.Hits) > tables.SearchPerTable {
			t.Errorf("%s shows %d hits", g.Table, len(g.Hits))
		}
		shown += len(g.Hits)
	}
	if shown > tables.SearchTotal {
		t.Errorf("%d hits shown, limit %d", shown, tables.SearchTotal)
	}
	if r.Total < shown {
		t.Errorf("total %d is less than the %d shown", r.Total, shown)
	}
}

func TestNothingMatchesNothing(t *testing.T) {
	r := search(t, "zzzzqq")
	if len(r.Groups) != 0 || r.Total != 0 {
		t.Errorf("%+v", r)
	}
}

func TestATextQueryDoesNotReachIntoAddressColumns(t *testing.T) {
	if r := search(t, "masquerade"); r.Total != 0 {
		t.Errorf("binding is not a searchable column: %+v", r)
	}
}

func TestSearchableColumnsAreFlaggedInTheRegistryAndAreStrings(t *testing.T) {
	flagged := map[string][]string{}
	for _, tb := range tables.All() {
		for _, c := range tb.Columns {
			if c.Search == tables.SearchNone {
				continue
			}
			if c.Type != tables.TypeString && c.Type != tables.TypeLink {
				t.Errorf("%s.%s: a searchable column holds text", tb.ID, c.Key)
			}
			flagged[tb.ID] = append(flagged[tb.ID], c.Key)
		}
	}
	for table, cols := range map[string][]string{"vms": {"name", "namespace", "node", "ip", "ips", "labels"}, "nics": {"mac", "ipv4", "ipv6"}, "nodes": {"name"}, "nodeNics": {"mac", "ipv4", "ipv6"}} {
		for _, c := range cols {
			if !slices.Contains(flagged[table], c) {
				t.Errorf("%s.%s is not flagged searchable", table, c)
			}
		}
	}
	if len(flagged) < 15 {
		t.Errorf("only %d tables have a searchable column", len(flagged))
	}
}

func TestEveryHitLinkIsATableTheNavigationKnows(t *testing.T) {
	r := search(t, "e")
	for _, g := range r.Groups {
		for _, h := range g.Hits {
			if !strings.HasPrefix(h.Href, "/"+g.Table+"?") {
				t.Errorf("%s: href %q", g.Table, h.Href)
			}
		}
	}
}

func TestAVMWhoseNameAndHostNameAreTheSameIsOneHit(t *testing.T) {
	g := group(t, search(t, "etl-01"), "vms")
	var n int
	for _, h := range g.Hits {
		if h.Value == "etl-01" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("%d hits for one VM: %+v", n, g.Hits)
	}
}

// rowsOpenedBy is how many rows the table behind a hit's link shows for the demo snapshot.
func rowsOpenedBy(t *testing.T, s *snapshot.Snapshot, href string) int {
	t.Helper()
	path, raw, _ := strings.Cut(href, "?")
	tbl, ok := tables.Get(strings.TrimPrefix(path, "/"))
	if !ok {
		t.Fatalf("%q: no such table", href)
	}
	v, err := url.ParseQuery(raw)
	if err != nil {
		t.Fatalf("%q: %v", href, err)
	}
	q, err := tables.ParseQuery(tbl, v)
	if err != nil {
		t.Fatalf("%q: %v", href, err)
	}
	return tbl.Run(s, q).Total
}

func vmWithLabels(ns, name string, labels map[string]string) string {
	b, _ := json.Marshal(map[string]any{"metadata": map[string]any{"namespace": ns, "name": name, "labels": labels}})
	return string(b)
}

func TestALabelLinkOpensExactlyTheRowsCountedNotThoseWhoseLabelsOnlyStartWithIt(t *testing.T) {
	s := snapFrom(t, kindsOf{snapshot.ResVMs: {
		vmWithLabels("n", "one", map[string]string{"team": "ops"}),
		vmWithLabels("n", "two", map[string]string{"team": "ops2"}),
		vmWithLabels("n", "three", map[string]string{"app": "x", "team": "ops"}),
	}})
	g := group(t, tables.Search(s, "team=ops"), "vms")
	var seen int
	for _, h := range g.Hits {
		if h.Column != "labels" {
			continue
		}
		seen++
		if got := rowsOpenedBy(t, s, h.Href); got != h.Rows {
			t.Errorf("%q counts %d rows but its link %q opens %d", h.Value, h.Rows, h.Href, got)
		}
	}
	if seen != 2 {
		t.Fatalf("want a hit for team=ops and one for team=ops2, got %+v", g.Hits)
	}
}

func TestEveryLinkOnTheDemoEstateOpensExactlyTheRowsItsHitCounted(t *testing.T) {
	s := demo.Snapshot()
	for _, q := range []string{"10.205.4.3", "10.205.4.", "10.129.2.9", "app=", "team=", "node-", "prod", "etl", "fd00:205"} {
		for _, g := range tables.Search(s, q).Groups {
			for _, h := range g.Hits {
				if h.Column == "name" && g.Table == "vms" {
					continue // a name is selected with its namespace and counted by name alone
				}
				if got := rowsOpenedBy(t, s, h.Href); got != h.Rows {
					t.Errorf("%q in %s.%s: counted %d rows, link %q opens %d", q, g.Table, h.Column, h.Rows, h.Href, got)
				}
			}
		}
	}
}

func TestALabelValueWithACommaOrABackslashHasALinkThatOpensItsVM(t *testing.T) {
	s := snapFrom(t, kindsOf{snapshot.ResVMs: {
		vmWithLabels("n", "odd", map[string]string{"tier": "a,b", "path": `c\d`}),
		vmWithLabels("n", "plain", map[string]string{"tier": "a"}),
	}})
	for q, want := range map[string]string{"tier=a,b": `tier=a,b`, `path=c\d`: `path=c\d`} {
		h, ok := hitFor(group(t, tables.Search(s, q), "vms"), "labels")
		if !ok || h.Value != want {
			t.Fatalf("%q: %+v %v", q, h, ok)
		}
		if got := rowsOpenedBy(t, s, h.Href); got != 1 {
			t.Errorf("%q: link %q opens %d rows, want 1", q, h.Href, got)
		}
		if strings.Contains(h.Href, "tier=a,b") || strings.Contains(h.Href, `c\d`) {
			t.Errorf("%q: the comma or backslash is not escaped in %q", q, h.Href)
		}
	}
}

func TestFourHexDigitsWithNoSeparatorAreNotAMACFragment(t *testing.T) {
	for _, q := range []string{"cafe", "0200", "2c27f"} {
		if r := search(t, q); len(group(t, r, "nics").Hits) != 0 {
			t.Errorf("%q matched a MAC address: %+v", q, group(t, r, "nics").Hits)
		}
	}
	for _, q := range []string{"2c27f7", "02:00", "2c:27", "0200.002c"} {
		if _, ok := hitFor(group(t, search(t, q), "nics"), "mac"); !ok {
			t.Errorf("%q should still find the MAC", q)
		}
	}
}

func TestAnAddressLinkOpensExactlyTheRowsCountedNotThoseWhoseAddressOnlyStartsWithIt(t *testing.T) {
	vm := func(name string) string {
		return `{"metadata":{"namespace":"n","name":"` + name + `"}}`
	}
	vmi := func(name string, addrs ...string) string {
		var ifs []string
		for _, a := range addrs {
			ifs = append(ifs, `{"name":"`+a+`","ipAddress":"`+a+`"}`)
		}
		return `{"metadata":{"namespace":"n","name":"` + name + `"},"status":{"interfaces":[` + strings.Join(ifs, ",") + `]}}`
	}
	s := snapFrom(t, kindsOf{
		snapshot.ResVMs:  {vm("a"), vm("b"), vm("c")},
		snapshot.ResVMIs: {vmi("a", "10.1.2.3"), vmi("b", "10.1.2.30"), vmi("c", "10.9.9.9", "10.1.2.3")},
	})
	var seen int
	for _, h := range group(t, tables.Search(s, "10.1.2.3"), "vms").Hits {
		if h.Column != "ip" && h.Column != "ips" {
			continue
		}
		seen++
		if got := rowsOpenedBy(t, s, h.Href); got != h.Rows {
			t.Errorf("%q counts %d rows but its link %q opens %d", h.Value, h.Rows, h.Href, got)
		}
	}
	if seen != 2 {
		t.Errorf("want one hit for 10.1.2.3 and one for 10.1.2.30, got %d", seen)
	}
}
