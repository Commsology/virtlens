package export

import (
	"html/template"
	"io"
	"strings"

	"github.com/neil1taylor/virtlens/internal/tables"
)

// htmlCell is one cell of the HTML table.
type htmlCell struct {
	Text    string
	Known   bool
	Numeric bool
}

type htmlRow struct {
	ID    string
	Cells []htmlCell
}

type htmlNotKnown struct{ Label, Reason string }

type htmlSection struct {
	ID, Title, Message string
	Readable, Narrowed bool
	WholeCluster       bool
	Headers            []string
	Rows               []htmlRow
	NotKnown           []htmlNotKnown
}

type htmlPage struct {
	Title                                                                   string
	Cluster, UID, ExportedAt, ExportedBy, Version, ReadAt, Scope, Selection string
	NoMatch                                                                 string
	Issues                                                                  []Issue
	Tables                                                                  []htmlSection
}

// WriteHTML writes the report as one self-contained page: its style is inline,
// it holds no script, image, font or link to anywhere else, and it says so itself
// with a policy that forbids every fetch. Every value goes through html/template's
// escaping, so a VM name or an annotation is text and nothing more.
func (r *Report) WriteHTML(w io.Writer) error {
	p := htmlPage{
		Title:   "VirtLens report: " + r.Cluster.Name,
		Cluster: r.Cluster.Name, UID: r.Cluster.UID, ExportedAt: r.Info.At.UTC().Format("2006-01-02 15:04:05 UTC"),
		ExportedBy: r.Info.User, Version: r.Info.Version, Scope: scopeKind(r), Selection: r.Selection.Describe(),
		Issues: r.Issues,
	}
	if r.NoVMMatched() {
		p.NoMatch = NoVMMatchedMessage
	}
	if !r.FullRead {
		p.Scope = "Limited to the namespaces " + strings.Join(r.Namespaces, ", ")
	}
	if !r.TakenAt.IsZero() {
		p.ReadAt = r.TakenAt.UTC().Format("2006-01-02 15:04:05 UTC")
	}
	for _, s := range r.Sections {
		hs := htmlSection{ID: s.Table.ID, Title: s.Table.Title, Message: s.State.Message, Readable: s.Readable(), Narrowed: s.Narrowed, WholeCluster: r.WholeCluster(s)}
		for _, c := range s.Columns {
			hs.Headers = append(hs.Headers, tables.HeaderOf(c))
		}
		if hs.Readable {
			for _, row := range s.Rows {
				hr := htmlRow{ID: row.ID, Cells: make([]htmlCell, len(s.Columns))}
				for j, c := range s.Columns {
					text, known := tables.Text(c, row.Cells[c.Key])
					_, isNum := row.Cells[c.Key].(int64)
					hr.Cells[j] = htmlCell{Text: text, Known: known, Numeric: isNum}
				}
				hs.Rows = append(hs.Rows, hr)
			}
			nk := s.notKnown()
			for _, c := range s.Columns {
				if reason, ok := nk[c.Key]; ok {
					hs.NotKnown = append(hs.NotKnown, htmlNotKnown{tables.HeaderOf(c), reason})
				}
			}
		}
		p.Tables = append(p.Tables, hs)
	}
	return reportTemplate.Execute(w, p)
}

var reportTemplate = template.Must(template.New("report").Funcs(template.FuncMap{"wholeNote": func() string { return WholeClusterNote }}).Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'">
<title>{{.Title}}</title>
<style>
:root{color-scheme:light dark;--bg:#ffffff;--fg:#161616;--muted:#525252;--line:#8d8d8d;--head:#e0e0e0;--link:#0043ce;--warn:#f1c21b}
@media (prefers-color-scheme:dark){:root{--bg:#161616;--fg:#f4f4f4;--muted:#c6c6c6;--line:#6f6f6f;--head:#393939;--link:#78a9ff}}
body{margin:0;padding:1rem 1.5rem;background:var(--bg);color:var(--fg);font:14px/1.5 system-ui,-apple-system,"Segoe UI",Roboto,sans-serif}
h1{font-size:1.6rem;margin:0 0 .5rem}h2{font-size:1.2rem;margin:2rem 0 .5rem}
a{color:var(--link)}
dl{display:grid;grid-template-columns:max-content 1fr;gap:.2rem 1rem;margin:0 0 1rem}dt{font-weight:600}dd{margin:0;overflow-wrap:anywhere}
nav ul{columns:3 14rem;padding-left:1.2rem}
.scroll{overflow-x:auto;max-width:100%;border:1px solid var(--line)}
table{border-collapse:collapse;width:max-content;min-width:100%}
caption{text-align:left;padding:.3rem .5rem;color:var(--muted)}
th,td{border-bottom:1px solid var(--line);padding:.25rem .5rem;text-align:left;vertical-align:top;white-space:nowrap}
th{background:var(--head)}td.num{text-align:right;font-variant-numeric:tabular-nums}
td.nk{color:var(--muted)}
.vh{position:absolute;width:1px;height:1px;overflow:hidden;clip:rect(0 0 0 0);white-space:nowrap}
.note{border-left:4px solid var(--line);padding:.2rem .75rem;margin:.5rem 0}
@media print{.scroll{overflow:visible;border:0}table{width:100%}th,td{white-space:normal}}
</style>
</head>
<body>
<header>
<h1>VirtLens inventory report</h1>
<dl>
<dt>Cluster</dt><dd>{{.Cluster}}</dd>
<dt>Cluster UID</dt><dd>{{if .UID}}{{.UID}}{{else}}not known{{end}}</dd>
<dt>Data read at</dt><dd>{{if .ReadAt}}{{.ReadAt}}{{else}}not known{{end}}</dd>
<dt>Exported at</dt><dd>{{.ExportedAt}}</dd>
<dt>Exported by</dt><dd>{{.ExportedBy}}</dd>
<dt>VirtLens version</dt><dd>{{.Version}}</dd>
<dt>Scope</dt><dd>{{.Scope}}</dd>
<dt>Selection</dt><dd>{{.Selection}}</dd>
</dl>
{{if .NoMatch}}<p class="note">{{.NoMatch}}</p>
{{end}}</header>
<main>
<nav aria-label="Sections of this report">
<ul>
<li><a href="#issues">Issues</a></li>
{{range .Tables}}<li><a href="#t-{{.ID}}">{{.Title}}</a></li>
{{end}}</ul>
</nav>
<section id="issues" aria-labelledby="h-issues">
<h2 id="h-issues">Issues</h2>
{{if .Issues}}<p>Something could not be read, so this report is not complete.</p>
<div class="scroll" role="region" aria-label="Issues table" tabindex="0">
<table>
<thead><tr><th scope="col">Where</th><th scope="col">Problem</th><th scope="col">Detail</th></tr></thead>
<tbody>
{{range .Issues}}<tr><td>{{.Where}}</td><td>{{.Problem}}</td><td>{{.Detail}}</td></tr>
{{end}}</tbody>
</table>
</div>
{{else}}<p>No issues: every read VirtLens made was answered.</p>
{{end}}</section>
{{range .Tables}}<section id="t-{{.ID}}" aria-labelledby="h-{{.ID}}">
<h2 id="h-{{.ID}}">{{.Title}}</h2>
{{if .WholeCluster}}<p class="note">{{wholeNote}}</p>
{{end}}{{if .Narrowed}}<p>Only the rows of the selected virtual machines are shown.</p>
{{end}}{{if .Readable}}{{if .Message}}<p class="note">{{.Message}}</p>
{{end}}<div class="scroll" role="region" aria-label="{{.Title}} table" tabindex="0">
<table>
<caption>{{len .Rows}} rows</caption>
<thead><tr>{{range .Headers}}<th scope="col">{{.}}</th>{{end}}<th scope="col">Cluster</th><th scope="col">Cluster UID</th></tr></thead>
<tbody>
{{$name := $.Cluster}}{{$uid := $.UID}}{{range .Rows}}<tr data-row="{{.ID}}">{{range .Cells}}{{if .Known}}<td{{if .Numeric}} class="num"{{end}}>{{.Text}}</td>{{else}}<td class="nk"><span aria-hidden="true">–</span><span class="vh">not known</span></td>{{end}}{{end}}<td data-cluster="{{$name}}">{{$name}}</td>{{if $uid}}<td>{{$uid}}</td>{{else}}<td class="nk"><span aria-hidden="true">–</span><span class="vh">not known</span></td>{{end}}</tr>
{{end}}</tbody>
</table>
</div>
{{if .NotKnown}}<p>Not known, and why:</p>
<ul>
{{range .NotKnown}}<li>{{.Label}}: {{.Reason}}</li>
{{end}}</ul>
{{end}}{{else}}<p class="note">Not shown. {{.Message}}</p>
{{end}}</section>
{{end}}</main>
</body>
</html>
`))
