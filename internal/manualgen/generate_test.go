package manualgen_test

import (
	"encoding/json"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/neil1taylor/virtlens/internal/health"
	"github.com/neil1taylor/virtlens/internal/manual"
	"github.com/neil1taylor/virtlens/internal/manualgen"
	"github.com/neil1taylor/virtlens/internal/reports"
	"github.com/neil1taylor/virtlens/internal/tables"
)

func goodColumn(key string) tables.Column {
	return tables.Column{Key: key, Label: strings.ToUpper(key), Type: tables.TypeString, Filter: tables.FilterText, Sort: true,
		Help: "What " + key + " shows.", Source: "VirtualMachine spec." + key, Unknown: "Never. Every row has one."}
}

func goodInput() manualgen.Input {
	return manualgen.Input{
		Tables: []tables.Table{
			{ID: "vms", Title: "Virtual machines", About: "One row per VM.", Needs: "virtualmachines.kubevirt.io", Columns: []tables.Column{goodColumn("name"), goodColumn("node")}},
			{ID: "netPolicies", Title: "Network policies", About: "One row per policy.", Columns: []tables.Column{goodColumn("policy")}},
		},
		Checks: []health.Check{{ID: "VM001", Title: "VM cannot run", Kind: health.KindVM, Needs: []string{"virtualmachines.kubevirt.io"},
			What: "Looks at the VM status.", Severities: []health.Severity{health.SevError}, Unknown: "Not run when VMs are not listed.", Fix: "Start the VM."}},
		Reports: []manualgen.Report{{ID: "vms", Title: "VM report", What: "Counts VMs.",
			Cards: []manualgen.Item{{ID: "all", Label: "All VMs", Means: "Every VM.", Unknown: "When VMs cannot be listed."}}}},
		Routes:   []manualgen.Route{{Method: "GET", Path: "/api/v1/tables", Summary: "List the tables", SignIn: true}, {Method: "GET", Path: "/healthz", Summary: "Liveness probe"}},
		Commands: []manualgen.Command{{Name: "serve", Flags: []manualgen.Flag{{Name: "port", Type: "int", Default: "8080", Usage: "port to listen on"}}}},
		Intros: map[string]string{manualgen.GroupTables: "Intro.", manualgen.GroupReports: "Intro.", manualgen.GroupHealth: "Intro.",
			manualgen.GroupCommandLine: "Intro.", manualgen.GroupAPI: "Intro."},
		Diagrams: map[string]manualgen.Diagram{
			manualgen.GroupTables: goodDiagram("tables"), manualgen.GroupReports: goodDiagram("reports"), manualgen.GroupHealth: goodDiagram("health-checks"),
			manualgen.GroupCommandLine: goodDiagram("command-line"), manualgen.GroupAPI: goodDiagram("api"),
		},
	}
}

func goodDiagram(group string) manualgen.Diagram {
	return manualgen.Diagram{Slug: "reference-" + group, Alt: "A diagram of " + group + ".", Sentence: "Bold labels show the " + group + ".", Key: []string{"1. First.", "2. Second."}}
}

func TestGenerateMakesEveryPageSlugAndTheContentsOfAGoodInput(t *testing.T) {
	files, err := manualgen.Generate(goodInput())
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"reference-tables.md", "table-vms.md", "table-net-policies.md", "reference-reports.md", "report-vms.md", "reference-health-checks.md",
		"reference-command-line.md", "command-serve.md", "reference-api.md", "contents.txt", "slugs.json"} {
		if files[name] == "" {
			t.Errorf("%s is not made", name)
		}
	}
	for name, body := range files {
		if strings.HasSuffix(name, ".md") && !strings.Contains(body, manualgen.Marker) {
			t.Errorf("%s does not say it is generated", name)
		}
	}
	var slugs manualgen.Slugs
	if err := json.Unmarshal([]byte(files["slugs.json"]), &slugs); err != nil {
		t.Fatal(err)
	}
	if slugs.Tables["netPolicies"] != "table-net-policies" || slugs.Reports["vms"] != "report-vms" || slugs.HealthChecks.Anchors["VM001"] != "vm001" ||
		slugs.CommandLine.Commands["serve"] != "command-serve" || slugs.HealthChecks.Page != "reference-health-checks" {
		t.Errorf("slugs.json: %+v", slugs)
	}
	for _, slug := range append(append(mapValues(slugs.Tables), mapValues(slugs.Reports)...), slugs.HealthChecks.Page, slugs.CommandLine.Page, slugs.API) {
		if files[slug+".md"] == "" || !strings.Contains(files["contents.txt"], "\n"+slug+"\n") {
			t.Errorf("slugs.json names %s, which is not a listed page", slug)
		}
	}
}

func mapValues(m map[string]string) []string {
	var out []string
	for _, v := range m {
		out = append(out, v)
	}
	return out
}

func TestGenerateRefusesWhatHasNothingToPrint(t *testing.T) {
	cases := []struct {
		name string
		edit func(in *manualgen.Input)
		want string
	}{
		{"a missing intro", func(in *manualgen.Input) { delete(in.Intros, manualgen.GroupAPI) }, "intro"},
		{"an empty intro", func(in *manualgen.Input) { in.Intros[manualgen.GroupTables] = "  \n" }, "intro"},
		{"a table with no About", func(in *manualgen.Input) { in.Tables[0].About = "" }, "vms"},
		{"a column with no Source", func(in *manualgen.Input) { in.Tables[0].Columns[1].Source = "" }, "node has no Source"},
		{"a column with no Unknown", func(in *manualgen.Input) { in.Tables[0].Columns[0].Unknown = " " }, "name has no Unknown"},
		{"a column with no Help", func(in *manualgen.Input) { in.Tables[1].Columns[0].Help = "" }, "policy has no Help"},
		{"a check with no What", func(in *manualgen.Input) { in.Checks[0].What = "" }, "VM001 has no What"},
		{"a check with no Fix", func(in *manualgen.Input) { in.Checks[0].Fix = "" }, "VM001 has no Fix"},
		{"a check with no Unknown", func(in *manualgen.Input) { in.Checks[0].Unknown = "" }, "VM001 has no Unknown"},
		{"a check with no severity", func(in *manualgen.Input) { in.Checks[0].Severities = nil }, "no severities"},
		{"a check registered twice", func(in *manualgen.Input) { in.Checks = append(in.Checks, in.Checks[0]) }, "twice"},
		{"a report with no What", func(in *manualgen.Input) { in.Reports[0].What = "" }, "report vms"},
		{"two tables with one page name", func(in *manualgen.Input) {
			in.Tables = append(in.Tables, tables.Table{ID: "net-policies", Title: "X", About: "x", Columns: []tables.Column{goodColumn("a")}})
		}, "table-net-policies"},
		{"a route with no summary", func(in *manualgen.Input) { in.Routes[1].Summary = "" }, "healthz"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := goodInput()
			c.edit(&in)
			_, err := manualgen.Generate(in)
			if err == nil {
				t.Fatal("Generate accepted it")
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Fatalf("error %q does not mention %q", err, c.want)
			}
		})
	}
}

// linkedPages are the hand-written pages that the generated pages' next steps link to.
var linkedPages = []string{"search-tokens", "saved-views", "troubleshoot-not-known", "tutorial-export-workbook", "tutorial-reports",
	"tutorial-health-findings", "site-rules", "install-with-helm", "chart-permissions", "scheduled-export", "connect-ai-assistant",
	"tutorial-compare-workbooks", "getting-started", "sign-in-methods"}

// Registry text is plain text. Whatever Markdown or HTML it holds must come out as the words it holds, and must
// not make a link, a tag or a table cell the page did not mean.
func TestRegistryTextWithMarkupComesOutAsPlainTextTheManualAccepts(t *testing.T) {
	in := goodInput()
	hostile := "Shows <script>alert(1)</script> and a [link](https://example.com/x) with *stars*, _under_ and a | pipe, `code | pipe` and <b>bold</b>."
	in.Tables[0].Columns[0].Help = hostile
	in.Tables[0].Columns[0].Source = "`VirtualMachine` spec.a|b and an odd ` backtick"
	in.Checks[0].Fix = "Run <img src=x onerror=1> now."
	files, err := manualgen.Generate(in)
	if err != nil {
		t.Fatal(err)
	}
	src := fstest.MapFS{
		"contents.txt":           {Data: []byte("# S\nindex\nnot-known\nread-only\n" + strings.Join(linkedPages, "\n") + "\n")},
		"index.md":               {Data: []byte("# Start\n\ntext\n")},
		"not-known.md":           {Data: []byte("# What a dash means\n\ntext\n")},
		"read-only.md":           {Data: []byte("# Read only\n\ntext\n")},
		"reference/contents.txt": {Data: []byte(files["contents.txt"])},
	}
	for _, p := range linkedPages {
		src[p+".md"] = &fstest.MapFile{Data: []byte("# " + p + "\n\ntext\n")}
	}
	for name, body := range files {
		if strings.HasSuffix(name, ".md") {
			src["reference/"+name] = &fstest.MapFile{Data: []byte(body)}
		}
	}
	for _, d := range in.Diagrams {
		src["images/"+d.Slug+".drawio.svg"] = &fstest.MapFile{Data: []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="1" height="1"/>`)}
	}
	m, err := manual.Load(src, manual.Options{})
	if err != nil {
		t.Fatalf("the manual refuses the generated pages: %v", err)
	}
	var page string
	for _, p := range m.Pages() {
		if p.Slug == "table-vms" {
			page = string(p.Body)
			if !strings.Contains(p.Text, "alert(1)") || !strings.Contains(p.Text, "example.com/x") {
				t.Errorf("the words of the registry text are lost from the page text: %.300s", p.Text)
			}
		}
	}
	for _, bad := range []string{"<script", "<b>", `href="https://example.com/x"`, "<em>stars</em>", "<em>under</em>"} {
		if strings.Contains(page, bad) {
			t.Errorf("registry text became markup %q in the page: %s", bad, page)
		}
	}
	if !strings.Contains(page, "<code>code | pipe</code>") {
		t.Errorf("a code span of the registry text is lost: %s", page)
	}
}

func TestTwoColumnsWithOneLabelGetTheirKeyInTheHeading(t *testing.T) {
	in := goodInput()
	a, b := goodColumn("a"), goodColumn("b")
	a.Label, b.Label = "Same", "Same"
	in.Tables[0].Columns = []tables.Column{a, b}
	files, err := manualgen.Generate(in)
	if err != nil {
		t.Fatal(err)
	}
	page := files["table-vms.md"]
	if !strings.Contains(page, "### Same (a)") || !strings.Contains(page, "### Same (b)") {
		t.Errorf("the headings are not told apart:\n%s", page)
	}
}

func TestParseFlagHelpReadsWhatTheFlagPackagePrints(t *testing.T) {
	help := "Usage of serve:\n  -bind string\n    \taddress to listen on (default \"127.0.0.1\")\n  -demo\n    \tserve a sample (see --fixture) cluster\n" +
		"  -o string\n    \twrite here\n  -refresh duration\n    \thow often (default 1m0s)\n  -v\twrite more\n"
	c, err := manualgen.ParseFlagHelp("serve", help)
	if err != nil {
		t.Fatal(err)
	}
	want := []manualgen.Flag{
		{Name: "bind", Type: "string", Default: "127.0.0.1", Usage: "address to listen on"},
		{Name: "demo", Usage: "serve a sample (see --fixture) cluster"},
		{Name: "o", Type: "string", Usage: "write here"},
		{Name: "refresh", Type: "duration", Default: "1m0s", Usage: "how often"},
		{Name: "v", Usage: "write more"},
	}
	if len(c.Flags) != len(want) {
		t.Fatalf("flags %+v", c.Flags)
	}
	for i := range want {
		if c.Flags[i] != want[i] {
			t.Errorf("flag %d: %+v, want %+v", i, c.Flags[i], want[i])
		}
	}
	for _, bad := range []string{"Usage of x:\n  -a string\n", "Usage of x:\nsurprise line\n"} {
		if _, err := manualgen.ParseFlagHelp("x", bad); err == nil {
			t.Errorf("ParseFlagHelp accepted %q", bad)
		}
	}
}

func TestReportsPackageDocsAreUsedForTheReportPage(t *testing.T) {
	in, err := manualgen.FromRegistries()
	if err != nil {
		t.Fatal(err)
	}
	if len(in.Reports) != len(reports.Index()) {
		t.Fatalf("%d reports, want %d", len(in.Reports), len(reports.Index()))
	}
}

func TestFieldPathsAndMetricNamesInPlainTextAreWrittenAsCodeAndOrdinaryWordsAreNot(t *testing.T) {
	in := goodInput()
	in.Tables[0].Columns[0].Help = "Reads status.printableStatus and kubevirt_vmi_phase_count, label node.kubernetes.io/instance-type, i.e. not a path, e.g. 4.19 or and/or."
	files, err := manualgen.Generate(in)
	if err != nil {
		t.Fatal(err)
	}
	page := files["table-vms.md"]
	for _, want := range []string{"`status.printableStatus`", "`kubevirt_vmi_phase_count`", "`node.kubernetes.io/instance-type`"} {
		if !strings.Contains(page, want) {
			t.Errorf("%s is not written as code:\n%s", want, page)
		}
	}
	for _, bad := range []string{"`i.e`", "`e.g`", "`4.19`", "`and/or`"} {
		if strings.Contains(page, bad) {
			t.Errorf("%s was wrongly written as code", bad)
		}
	}
}

func TestParseNavReadsEveryPageAndItsKind(t *testing.T) {
	src := "const SECTIONS = [{ items: [item('Dashboard'), { ...item('VMs', 'vms'), table: true }, { ...item('Health'), health: true }, { ...item('Right-sizing', 'rightsize'), report: true }, item('Compare workbooks')] }]\n" +
		"const item = (label: string) => ({})"
	got, err := manualgen.ParseNav(src)
	if err != nil {
		t.Fatal(err)
	}
	want := []manualgen.NavItem{{ID: "dashboard", Kind: "other"}, {ID: "vms", Kind: "table"}, {ID: "health", Kind: "health"}, {ID: "rightsize", Kind: "report"}, {ID: "compare-workbooks", Kind: "other"}}
	if len(got) != len(want) {
		t.Fatalf("%+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%d: %+v, want %+v", i, got[i], want[i])
		}
	}
	if _, err := manualgen.ParseNav("nothing here"); err == nil {
		t.Error("ParseNav accepted a source with no pages")
	}
	if _, err := manualgen.ParseNav("item('A') item(label)"); err == nil {
		t.Error("ParseNav missed an item call it could not read")
	}
}

func TestEveryWebPageGetsAManualPageOrAReasonAndOneWithNeitherFails(t *testing.T) {
	in := goodInput()
	in.Nav = []manualgen.NavItem{{ID: "vms", Kind: "table"}, {ID: "dashboard", Kind: "other"}}
	in.WebOverrides = map[string]manualgen.Override{"dashboard": {Reason: "Not written."}, "sign-in": {Page: "getting-started"}}
	files, err := manualgen.Generate(in)
	if err != nil {
		t.Fatal(err)
	}
	var s manualgen.Slugs
	if err := json.Unmarshal([]byte(files["slugs.json"]), &s); err != nil {
		t.Fatal(err)
	}
	if p := s.WebPages["vms"]; p.Page == nil || *p.Page != "table-vms" {
		t.Errorf("vms: %+v", p)
	}
	if p := s.WebPages["dashboard"]; p.Page != nil || p.Reason != "Not written." {
		t.Errorf("dashboard: %+v", p)
	}
	if p := s.WebPages["sign-in"]; p.Page == nil || *p.Page != "getting-started" {
		t.Errorf("sign-in: %+v", p)
	}
	bad := map[string]func(in *manualgen.Input){
		"a page with no override":            func(in *manualgen.Input) { delete(in.WebOverrides, "dashboard") },
		"an override with both":              func(in *manualgen.Input) { in.WebOverrides["dashboard"] = manualgen.Override{Page: "x", Reason: "y"} },
		"an override with neither":           func(in *manualgen.Input) { in.WebOverrides["dashboard"] = manualgen.Override{} },
		"an override for a derived page":     func(in *manualgen.Input) { in.WebOverrides["vms"] = manualgen.Override{Reason: "x"} },
		"a table page of an unknown table":   func(in *manualgen.Input) { in.Nav = append(in.Nav, manualgen.NavItem{ID: "ghost", Kind: "table"}) },
		"a report page of an unknown report": func(in *manualgen.Input) { in.Nav = append(in.Nav, manualgen.NavItem{ID: "ghost", Kind: "report"}) },
		"a page listed twice":                func(in *manualgen.Input) { in.Nav = append(in.Nav, manualgen.NavItem{ID: "vms", Kind: "table"}) },
	}
	for name, edit := range bad {
		t.Run(name, func(t *testing.T) {
			in := goodInput()
			in.Nav = []manualgen.NavItem{{ID: "vms", Kind: "table"}, {ID: "dashboard", Kind: "other"}}
			in.WebOverrides = map[string]manualgen.Override{"dashboard": {Reason: "Not written."}}
			edit(&in)
			if _, err := manualgen.Generate(in); err == nil {
				t.Fatal("Generate accepted it")
			}
		})
	}
}

func TestEveryPluginPageGetsAManualPageOrAReasonAndOneWithNeitherFails(t *testing.T) {
	good := func() manualgen.Input {
		in := goodInput()
		in.Nav = []manualgen.NavItem{{ID: "vms", Kind: "table"}}
		in.WebOverrides = map[string]manualgen.Override{}
		in.PluginOverrides = map[string]manualgen.Override{"virtlens": {Page: "reference-tables"}, "node-tab": {Reason: "Not written."}}
		return in
	}
	files, err := manualgen.Generate(good())
	if err != nil {
		t.Fatal(err)
	}
	var s manualgen.Slugs
	if err := json.Unmarshal([]byte(files["slugs.json"]), &s); err != nil {
		t.Fatal(err)
	}
	if p := s.PluginPages["virtlens"]; p.Page == nil || *p.Page != "reference-tables" {
		t.Errorf("virtlens: %+v", p)
	}
	if p := s.PluginPages["node-tab"]; p.Page != nil || p.Reason != "Not written." {
		t.Errorf("node-tab: %+v", p)
	}
	bad := map[string]func(in *manualgen.Input){
		"an override with both":    func(in *manualgen.Input) { in.PluginOverrides["virtlens"] = manualgen.Override{Page: "x", Reason: "y"} },
		"an override with neither": func(in *manualgen.Input) { in.PluginOverrides["virtlens"] = manualgen.Override{} },
	}
	for name, edit := range bad {
		t.Run(name, func(t *testing.T) {
			in := good()
			edit(&in)
			if _, err := manualgen.Generate(in); err == nil {
				t.Fatal("Generate accepted it")
			}
		})
	}
}

func TestEveryGeneratedPageShowsTheDiagramOfItsGroupAndStartsWithATitleAndADescription(t *testing.T) {
	files, err := manualgen.Generate(goodInput())
	if err != nil {
		t.Fatal(err)
	}
	for page, group := range map[string]string{"reference-tables": "tables", "table-vms": "tables", "report-vms": "reports", "reference-health-checks": "health-checks",
		"command-serve": "command-line", "reference-api": "reference-api"} {
		want := "images/reference-" + strings.TrimPrefix(group, "reference-") + ".drawio.svg"
		body := files[page+".md"]
		lines := strings.Split(body, "\n")
		if !strings.HasPrefix(lines[0], "# ") || lines[1] != "" || len(lines[2]) < 120 || strings.HasPrefix(lines[2], "Generated") {
			t.Errorf("%s: the title and short description are wrong:\n%.400s", page, body)
		}
		if !strings.Contains(body, "]("+want+")") || !strings.Contains(body, "[Download the diagram]("+want+")") || !strings.Contains(body, "Bold labels show") {
			t.Errorf("%s lacks the diagram block for %s", page, want)
		}
	}
}

func TestGenerateRefusesAGroupWithNoDiagramAndATitleOrDescriptionOfTheWrongLength(t *testing.T) {
	in := goodInput()
	delete(in.Diagrams, manualgen.GroupAPI)
	if _, err := manualgen.Generate(in); err == nil || !strings.Contains(err.Error(), "diagram") {
		t.Errorf("a group with no diagram: %v", err)
	}
	in = goodInput()
	in.Tables[0].Title = strings.Repeat("A very long title of a table ", 3)
	if _, err := manualgen.Generate(in); err == nil || !strings.Contains(err.Error(), "characters") {
		t.Errorf("a title of the wrong length: %v", err)
	}
}

func TestALongSectionIsSplitAtItsSubHeadingsAndOneThatCannotBeSplitFails(t *testing.T) {
	in := goodInput()
	long := strings.Repeat("word ", 90)
	for i := 0; i < 12; i++ {
		c := goodColumn("c" + strings.Repeat("x", i))
		c.Help = long
		in.Tables[0].Columns = append(in.Tables[0].Columns, c)
	}
	files, err := manualgen.Generate(in)
	if err != nil {
		t.Fatal(err)
	}
	if page := files["table-vms.md"]; !strings.Contains(page, "## Columns (part 1 of ") || !strings.Contains(page, "(part 2 of ") {
		t.Errorf("the columns were not split:\n%.1500s", page)
	}
	in = goodInput()
	in.Tables[0].Columns[0].Help = strings.Repeat("word ", 900)
	if _, err := manualgen.Generate(in); err == nil || !strings.Contains(err.Error(), "cannot be split") {
		t.Errorf("a column too long to split: %v", err)
	}
}

func TestADiagramLayoutGivesItsAltTextSentenceKeyAndNote(t *testing.T) {
	layout := `{"title":"Read a thing","frames":[{"label":"Outside","muted":true},{"label":"Inside"}],
"nodes":[{"label":"Second\nnode","x":300,"y":1},{"label":"First [node]","x":100,"y":1}],
"legend":["Bold: how it works","1  First step","2  Second step.","A closing note"]}`
	d, err := manualgen.DiagramFromLayout("thing", []byte(layout))
	if err != nil {
		t.Fatal(err)
	}
	if d.Slug != "thing" || d.Alt != "Read a thing: a diagram of First node, Second node, drawn inside Outside, Inside." ||
		d.Sentence != "Bold labels show how it works. Grey frames show the surrounding context." ||
		len(d.Key) != 2 || d.Key[0] != "1. First step." || d.Key[1] != "2. Second step." || d.Note != "A closing note." {
		t.Errorf("%+v", d)
	}
	for _, bad := range []string{"{", `{"title":"t","nodes":[{"label":"a"}],"legend":["No bold","1  x"]}`, `{"title":"t","nodes":[],"legend":["Bold: x","1  y"]}`} {
		if _, err := manualgen.DiagramFromLayout("x", []byte(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestTheSentenceThatIsTheDescriptionIsNotRepeatedAsTheFirstParagraph(t *testing.T) {
	in := goodInput()
	in.Tables[0].About = "One row per VM, which is the main inventory of the cluster. It shows each VM's size, state, address and storage in one place."
	files, err := manualgen.Generate(in)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(files["table-vms.md"], "One row per VM, which is the main inventory"); n != 1 {
		t.Errorf("the About text is on the page %d times", n)
	}
}
