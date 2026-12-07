package tables_test

import (
	"net/url"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/tables"
)

func qs(q string) string { return "q=" + url.QueryEscape(q) }

func TestTokensFilterByColumnAndNegateWithAMinus(t *testing.T) {
	for _, c := range []struct{ q, want string }{
		{"status:running", "dev/win-1,prod/db-1,prod/web-1,prod/web-2"},
		{"status:running -ns:dev", "prod/db-1,prod/web-1,prod/web-2"},
		{"status:running node:node-1 -ns:dev", "prod/db-1,prod/web-1"},
		{"status:running node:node-1,node-3", "dev/win-1,prod/db-1,prod/web-1"},
		{"STATUS:RUNNING NODE:NODE-2", "prod/web-2"},
		{"ns:prod", "prod/db-1,prod/web-1,prod/web-2"},
		{"namespace:dev -status:stopped", "dev/win-1"},
		{"name:web", "prod/web-1,prod/web-2"},
		{"-name:web ns:prod", "prod/db-1"},
		{"vcpus:4", "dev/win-1,prod/web-2"},
		{"vcpus:>=4", "dev/win-1,prod/db-1,prod/web-2"},
		{"vcpus:<=2", "dev/test-1,prod/web-1"},
		{"-vcpus:>=4", "dev/test-1,prod/web-1"},
		{"memory:>=16Gi", "dev/win-1,prod/db-1"},
		{`os:"Windows Server"`, "dev/win-1"},
	} {
		if got := ids(run(t, qs(c.q))); got != c.want {
			t.Errorf("%q:\n got %s\nwant %s", c.q, got, c.want)
		}
	}
}

func TestFreeTextStaysOneSearchAndQuotesAndAMinusMakeSeparateTerms(t *testing.T) {
	for _, c := range []struct{ q, want string }{
		{"windows server", "dev/win-1"},
		{"windows  server", "dev/win-1"},
		{`"RHEL 9"`, "prod/web-1,prod/web-2"},
		{"rhel -web", "prod/db-1"},
		{`status:running "rhel 9" -web-2`, "prod/web-1"},
		{`"-1"`, "dev/test-1,dev/win-1,prod/db-1,prod/web-1"},
		{"-rhel ns:prod", ""},
		{"status:stopped -test-1", "dev/test-2"},
	} {
		if got := ids(run(t, qs(c.q))); got != c.want {
			t.Errorf("%q:\n got %s\nwant %s", c.q, got, c.want)
		}
	}
}

func TestANegatedTokenNeverMatchesARowWhoseCellIsNotKnown(t *testing.T) {
	// test-1 and test-2 run nowhere: their node is not known, which is not "not node-1".
	if got := ids(run(t, qs("-node:node-1"))); got != "dev/win-1,prod/web-2" {
		t.Errorf("-node:node-1 matched %s", got)
	}
	if got := ids(run(t, qs("-vcpus:>=4"))); strings.Contains(got, "test-2") {
		t.Errorf("-vcpus:>=4 matched a VM whose vCPUs are not known: %s", got)
	}
}

func TestQuotesHoldSpacesAndEscapesAreRead(t *testing.T) {
	q, err := parse(t, qs(`name:"a b" name:"say \"hi\"" name:x\,y`))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range q.Filters {
		got = append(got, f.Column+"/"+f.Op+"/"+strings.Join(f.Values, "|"))
	}
	want := []string{"name/contains/a b", `name/contains/say "hi"`, "name/contains/x,y"}
	if strings.Join(got, ";") != strings.Join(want, ";") {
		t.Errorf("filters %v, want %v", got, want)
	}
}

func TestATokenThatCannotBeUsedGivesAHintAndIsLeftOutNotAnError(t *testing.T) {
	for _, c := range []struct {
		q, hint string
	}{
		{"colour:red", `colour`},
		{"status:running colour:red", `colour`},
		{"created:2026", `created`},
		{"vcpus:many", `many`},
		{"vcpus:>4", `>4`},
		{`name:"never closed`, `quote`},
		{`name:a\x`, `escape`},
	} {
		q, err := parse(t, qs(c.q))
		if err != nil {
			t.Errorf("%q: an error, want a hint: %v", c.q, err)
			continue
		}
		if len(q.Hints) == 0 || !strings.Contains(strings.Join(q.Hints, " "), c.hint) {
			t.Errorf("%q: hints %q do not mention %q", c.q, q.Hints, c.hint)
		}
	}
	for _, c := range []struct{ q, rows string }{
		{"status:running colour:red", ""},
		{"created:2026", "dev/test-1,dev/test-2,dev/win-1,prod/db-1,prod/web-1,prod/web-2"},
		{"vcpus:many", "dev/test-1,dev/test-2,dev/win-1,prod/db-1,prod/web-1,prod/web-2"},
	} {
		if got := ids(run(t, qs(c.q))); got != c.rows {
			t.Errorf("%q: rows %s, want %s", c.q, got, c.rows)
		}
	}
}

func TestAnUnknownKeyHintListsTheTablesColumnsAndNothingFromTheData(t *testing.T) {
	q, err := parse(t, qs("colour:red"))
	if err != nil {
		t.Fatal(err)
	}
	h := strings.Join(q.Hints, " ")
	for _, want := range []string{"colour", "status", "namespace", "ns"} {
		if !strings.Contains(h, want) {
			t.Errorf("hint %q does not name %q", h, want)
		}
	}
}

func TestWordsWithMoreThanOneColonAreAddressesNotTokens(t *testing.T) {
	for _, q := range []string{"fd00::1", "02:00:00:2c:27:f7", "10.1.2.3:8080", "http://example.test", "a:", ":b", "-:x"} {
		parsed, err := parse(t, qs(q))
		if err != nil {
			t.Errorf("%q: %v", q, err)
			continue
		}
		if len(parsed.Hints) != 0 || len(parsed.Filters) != 0 {
			t.Errorf("%q was read as a token: hints %q filters %v", q, parsed.Hints, parsed.Filters)
		}
	}
}

func TestATokenSearchIsLimitedInLengthAndNumber(t *testing.T) {
	for name, q := range map[string]string{
		"too long":   "name:" + strings.Repeat("x", 513),
		"too many":   strings.Repeat("name:a ", 21),
		"many words": strings.Repeat("a ", 400),
	} {
		_, err := parse(t, qs(q))
		var qe *tables.QueryError
		if !asQueryError(err, &qe) {
			t.Errorf("%s: %v, want a QueryError", name, err)
		}
	}
	if _, err := parse(t, qs(strings.Repeat("name:a ", 20))); err != nil {
		t.Errorf("twenty tokens: %v", err)
	}
}

func TestATokenOnAnEnumColumnDoesNotHideItsOwnFacets(t *testing.T) {
	r := run(t, qs("status:running"))
	if r.Facets["status"]["Stopped"] != 2 || r.Facets["status"]["Running"] != 4 {
		t.Errorf("status facets %v", r.Facets["status"])
	}
}

func TestPlainSearchWithNoTokenReadsAsItAlwaysDid(t *testing.T) {
	for _, c := range []struct{ q, want string }{
		{"windows", "dev/win-1"},
		{"NODE-1", "prod/db-1,prod/web-1"},
		{"rhel 9", "prod/web-1,prod/web-2"},
		{"nothing-like-this", ""},
	} {
		if got := ids(run(t, qs(c.q))); got != c.want {
			t.Errorf("%q: got %s, want %s", c.q, got, c.want)
		}
	}
}

func TestACSVSelectionReadsTokensToo(t *testing.T) {
	tbl, _ := tables.Get("vms")
	q, err := parse(t, qs("status:running -ns:dev"))
	if err != nil {
		t.Fatal(err)
	}
	if got := len(tbl.Select(sample(t), q)); got != 3 {
		t.Errorf("%d rows, want 3", got)
	}
}

func TestNonASCIITextIsOneTermNotCutAtBytesThatLookLikeSpaces(t *testing.T) {
	for _, c := range []struct{ q, term string }{
		{"voilà", "voilà"},
		{"Å", "å"},
		{"Р", "р"},
		{"😀", "😀"},
		{"-voilà", ""},
	} {
		q, err := parse(t, qs(c.q))
		if err != nil {
			t.Fatal(err)
		}
		want := []string{c.term}
		if c.term == "" {
			want = nil
		}
		if strings.Join(q.Terms, "|") != strings.Join(want, "|") {
			t.Errorf("%q: terms %q, want %q", c.q, q.Terms, want)
		}
	}
	if q, _ := parse(t, qs("-voilà")); len(q.NotTerms) != 1 || q.NotTerms[0] != "voilà" {
		t.Errorf("negated: %q", q.NotTerms)
	}
	snap := snapOf(t, vmSpec{"prod", "voilà-1", "Running", "4Gi", 2, "node-1", "RHEL 9", true}, vmSpec{"prod", "plain-1", "Running", "4Gi", 2, "node-1", "RHEL 9", true})
	tbl, _ := tables.Get("vms")
	for _, q := range []string{"voilà", "name:voilà", "-name:plain"} {
		parsed, _ := parse(t, qs(q))
		if got := len(tbl.Select(snap, parsed)); got != 1 {
			t.Errorf("%q matched %d rows, want 1", q, got)
		}
	}
}

func TestAnEmptyQuotedTermIsIgnoredWithAHintAndALoneQuoteIsATextCharacter(t *testing.T) {
	for _, q := range []string{`-""`, `""`, `status:running -""`} {
		parsed, err := parse(t, qs(q))
		if err != nil {
			t.Fatal(err)
		}
		if len(parsed.Hints) == 0 || len(parsed.NotTerms) != 0 {
			t.Errorf("%q: hints %q notTerms %q", q, parsed.Hints, parsed.NotTerms)
		}
		for _, term := range parsed.Terms {
			if term == "" {
				t.Errorf("%q: an empty term would match every row", q)
			}
		}
	}
	if got := len(run(t, qs(`-""`)).Rows); got != 6 {
		t.Errorf(`-"" hid rows: %d shown`, got)
	}
	parsed, _ := parse(t, qs(`"`))
	if len(parsed.Terms) != 1 || parsed.Terms[0] != `"` || len(parsed.Hints) != 0 {
		t.Errorf(`a lone quote: terms %q hints %q`, parsed.Terms, parsed.Hints)
	}
	if got := ids(run(t, qs(`"`))); got != "" {
		t.Errorf(`a lone quote matched %s`, got)
	}
}
