package tables_test

import (
	"net/url"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/tables"
)

func check(t *testing.T, table, raw string) []tables.Problem {
	t.Helper()
	v, err := url.ParseQuery(raw)
	if err != nil {
		t.Fatal(err)
	}
	return tables.CheckView(table, v)
}

func fields(ps []tables.Problem) string {
	var out []string
	for _, p := range ps {
		out = append(out, p.Field)
	}
	return strings.Join(out, ",")
}

func TestAViewThatNamesOnlyWhatTheTableHasHasNoProblems(t *testing.T) {
	raw := "q=" + url.QueryEscape("status:running -ns:dev") + "&filter=vcpus:gte:2&filter=status:in:Running,Paused&sort=memory:desc&columns=name,memory,status&pageSize=50"
	if ps := check(t, "vms", raw); len(ps) != 0 {
		t.Errorf("problems: %+v", ps)
	}
	if ps := check(t, "vms", ""); len(ps) != 0 {
		t.Errorf("the empty view has problems: %+v", ps)
	}
}

func TestEveryProblemOfAViewIsReportedNotJustTheFirst(t *testing.T) {
	ps := check(t, "vms", "filter=colour:eq:red&filter=status:like:Run&sort=shade&columns=name,hue,tint&pageSize=9000&q="+url.QueryEscape("flavour:sweet"))
	if got := fields(ps); got != "filter,filter,sort,columns,columns,pageSize,q" {
		t.Fatalf("fields %s: %+v", got, ps)
	}
	for _, want := range []string{"colour", "like", "shade", "hue", "tint", "flavour"} {
		found := false
		for _, p := range ps {
			found = found || strings.Contains(p.Message, want)
		}
		if !found {
			t.Errorf("no problem names %q: %+v", want, ps)
		}
	}
}

func TestAViewOfATableThatDoesNotExistSaysSo(t *testing.T) {
	ps := check(t, "nope", "filter=name:eq:x")
	if len(ps) != 1 || ps[0].Field != "table" || !strings.Contains(ps[0].Message, `"nope"`) {
		t.Errorf("%+v", ps)
	}
}

func TestAViewIsLimitedInSizeAndNumber(t *testing.T) {
	for name, raw := range map[string]string{
		"a long value":      "filter=name:contains:" + strings.Repeat("x", 257),
		"many filters":      strings.Repeat("filter=name:contains:a&", 21),
		"a long search":     "q=" + strings.Repeat("x", 513),
		"a repeated column": "columns=name,name",
		"too many columns":  "columns=" + strings.Repeat("name,", 80),
	} {
		if ps := check(t, "vms", raw); len(ps) == 0 {
			t.Errorf("%s: no problem", name)
		}
	}
	if ps := check(t, "vms", strings.Repeat("filter=name:contains:a&", 20)); len(ps) != 0 {
		t.Errorf("twenty filters: %+v", ps)
	}
}

func TestAViewDoesNotCarryAPage(t *testing.T) {
	if ps := check(t, "vms", "page=0"); len(ps) != 0 {
		t.Errorf("a page is not part of a view and is ignored: %+v", ps)
	}
}

func TestTheWorkAndTheReportOfACheckAreCapped(t *testing.T) {
	cols := "columns=" + strings.Repeat("nope,", 50000)
	filters := strings.Repeat("filter=colour:eq:x&", 5000)
	for name, raw := range map[string]string{"columns": cols, "filters": filters, "both": cols + "&" + filters} {
		ps := check(t, "vms", raw)
		if len(ps) == 0 || len(ps) > 51 {
			t.Fatalf("%s: %d problems, want 1 to 51", name, len(ps))
		}
		if len(ps) == 51 && !strings.Contains(ps[50].Message, "more") {
			t.Errorf("%s: the last line does not say how many more: %q", name, ps[50].Message)
		}
	}
	v, _ := url.ParseQuery(cols + "&" + filters)
	tbl, _ := tables.Get("vms")
	if _, err := tables.ParseQuery(tbl, v); err == nil {
		t.Error("ParseQuery accepted it")
	}
}
