package export

import (
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// Format is the kind of file a report export writes.
type Format string

// The report formats.
const (
	FormatHTML    Format = "html"
	FormatJSON    Format = "json"
	FormatAnsible Format = "ansible"
	FormatPDF     Format = "pdf"
)

// ParseFormat reads a format name. No name means the HTML report.
func ParseFormat(s string) (Format, error) {
	switch f := Format(s); f {
	case "":
		return FormatHTML, nil
	case FormatHTML, FormatJSON, FormatAnsible, FormatPDF:
		return f, nil
	}
	return "", &RequestError{fmt.Sprintf("unknown format %q; use html, json, ansible or pdf", s)}
}

// ContentType is the media type of a file in the format.
func (f Format) ContentType() string {
	switch f {
	case FormatJSON:
		return "application/json"
	case FormatAnsible:
		return "application/yaml; charset=utf-8"
	case FormatPDF:
		return "application/pdf"
	}
	return "text/html; charset=utf-8"
}

// ReportFileName is virtlens-<cluster>-<yyyymmdd-hhmm> with an ending that says
// what the file is. None of them is a workbook name, so a clean-up of old
// workbook exports never takes them.
func ReportFileName(cluster string, at time.Time, f Format) string {
	stem := fileStem(cluster, at)
	switch f {
	case FormatJSON:
		return stem + ".json"
	case FormatAnsible:
		return stem + "-inventory.yml"
	case FormatPDF:
		return stem + "-summary.pdf"
	}
	return stem + ".html"
}

// Limits on a request. Output size is limited where the file is written.
const (
	MaxSelectorValues = 100
	maxValueLen       = 253
	// MaxQueryBytes is the longest query string an export request may have.
	MaxQueryBytes = 8192
)

// RequestError is a request that names something invalid. Its text is a plain
// sentence for the person who made the request.
type RequestError struct{ Msg string }

func (e *RequestError) Error() string { return e.Msg }

func badf(format string, a ...any) error { return &RequestError{fmt.Sprintf(format, a...)} }

// Selection says what a report holds. Sections names tables (every table when
// empty). The others pick virtual machines: a VM is chosen when its namespace is
// one of Namespaces, its node one of Nodes and it has every label of Labels
// ("key" or "key=value"); a selector left empty chooses every VM.
type Selection struct {
	Sections   []string
	Namespaces []string
	Nodes      []string
	Labels     []string
}

var (
	dnsLabel     = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)
	dnsSubdomain = regexp.MustCompile(`^[a-z0-9]([-a-z0-9.]*[a-z0-9])?$`)
	labelName    = regexp.MustCompile(`^[A-Za-z0-9]([-A-Za-z0-9_.]*[A-Za-z0-9])?$`)
)

// ParseSelection reads and checks the selectors of a request: section,
// namespace, node and label, each repeated or comma-separated. Anything that is
// not a table id or a valid Kubernetes name is refused, so no selector value
// can be anything but a name.
func ParseSelection(v url.Values) (Selection, error) {
	var sel Selection
	var err error
	if sel.Sections, err = values(v, "section", len(tables.All()), func(s string) error {
		if _, ok := tables.Get(s); !ok {
			return badf("unknown section %q; use the id of a table", s)
		}
		return nil
	}); err != nil {
		return sel, err
	}
	if sel.Namespaces, err = values(v, "namespace", MaxSelectorValues, func(s string) error {
		if len(s) > 63 || !dnsLabel.MatchString(s) {
			return badf("%q is not a namespace name", s)
		}
		return nil
	}); err != nil {
		return sel, err
	}
	if sel.Nodes, err = values(v, "node", MaxSelectorValues, func(s string) error {
		if len(s) > maxValueLen || !dnsSubdomain.MatchString(s) {
			return badf("%q is not a node name", s)
		}
		return nil
	}); err != nil {
		return sel, err
	}
	sel.Labels, err = values(v, "label", MaxSelectorValues, validLabel)
	return sel, err
}

func validLabel(s string) error {
	key, val, _ := strings.Cut(s, "=")
	name := key
	if prefix, n, ok := strings.Cut(key, "/"); ok {
		name = n
		if len(prefix) > maxValueLen || !dnsSubdomain.MatchString(prefix) {
			return badf("%q is not a label: the key's prefix is not a DNS name", s)
		}
	}
	if len(name) > 63 || !labelName.MatchString(name) {
		return badf("%q is not a label: use key or key=value", s)
	}
	if val != "" && (len(val) > 63 || !labelName.MatchString(val)) {
		return badf("%q is not a label: the value is not a valid label value", s)
	}
	return nil
}

// values collects a parameter's values, splitting on commas, in order and
// without repeats. More than max values, or one that check refuses, is an error
// that names the parameter.
func values(v url.Values, param string, max int, check func(string) error) ([]string, error) {
	var out []string
	n := 0
	for _, raw := range v[param] {
		for _, s := range strings.Split(raw, ",") {
			if n++; n > max {
				return nil, badf("too many %s values: at most %d", param, max)
			}
			if s == "" {
				return nil, badf("a %s value is empty", param)
			}
			if err := check(s); err != nil {
				return nil, err
			}
			if !slices.Contains(out, s) {
				out = append(out, s)
			}
		}
	}
	return out, nil
}

// Narrows reports whether the selection picks some VMs rather than all of them.
func (s Selection) Narrows() bool {
	return len(s.Namespaces)+len(s.Nodes)+len(s.Labels) > 0
}

// Describe is the VM selection as a sentence.
func (s Selection) Describe() string {
	if !s.Narrows() {
		return "All virtual machines"
	}
	var parts []string
	for _, p := range []struct {
		name string
		v    []string
	}{{"namespace", s.Namespaces}, {"node", s.Nodes}, {"label", s.Labels}} {
		if len(p.v) > 0 {
			parts = append(parts, p.name+" "+strings.Join(p.v, " or "))
		}
	}
	return "Virtual machines with " + strings.Join(parts, " and ")
}

// matches says whether a VMs-table row is chosen.
func (s Selection) matches(c map[string]tables.Cell) bool {
	if len(s.Namespaces) > 0 && !slices.Contains(s.Namespaces, str(c["namespace"])) {
		return false
	}
	if len(s.Nodes) > 0 && !slices.Contains(s.Nodes, str(c["node"])) {
		return false
	}
	if len(s.Labels) == 0 {
		return true
	}
	have := labelsOf(c["labels"])
	for _, want := range s.Labels {
		key, val, withValue := strings.Cut(want, "=")
		got, ok := have[key]
		if !ok || (withValue && val != "" && got != val) {
			return false
		}
	}
	return true
}

func str(c tables.Cell) string { s, _ := c.(string); return s }

// labelsOf reads the Labels column ("k=v, k2=v2") back into a map. A key given
// twice keeps its first value.
func labelsOf(c tables.Cell) map[string]string {
	out := map[string]string{}
	s := str(c)
	if s == "" {
		return out
	}
	for _, part := range strings.Split(s, ", ") {
		k, v, _ := strings.Cut(part, "=")
		if _, dup := out[k]; !dup {
			out[k] = v
		}
	}
	return out
}

// Issue is something the read could not supply.
type Issue struct{ Where, Problem, Detail string }

// Section is one table of a report: the rows chosen, or the reason there are none.
type Section struct {
	Table   tables.Table
	Columns []tables.Column // default columns first, then the rest, as the workbook has them
	State   tables.State
	Rows    []tables.Row // nil when the state says the table could not be read
	// Narrowed is true when the VM selection removed rows from this section.
	Narrowed bool
}

// Readable says whether the section's rows are known.
func (s Section) Readable() bool {
	return s.State.Kind != tables.StateRefused && s.State.Kind != tables.StateNotInstalled
}

// Report is one selection of one snapshot, which every format is written from.
// The snapshot is the caller's own, so a report holds only what the caller may read.
type Report struct {
	Cluster    tables.ClusterInfo
	Info       Info
	TakenAt    time.Time
	FullRead   bool
	Namespaces []string // a limited user's namespaces
	Selection  Selection
	Sections   []Section
	// VMs are the chosen rows of the VMs table, whether or not it is a section.
	VMs      []tables.Row
	VMsState tables.State
	// Nodes and Findings are counted over the whole cluster, whichever sections
	// were chosen and whatever VMs: the VM selection does not narrow them.
	Nodes, Findings Tally
	Issues          []Issue
}

// Tally counts the rows of a table, and by the value of one column. When State
// says the table could not be read the counts are not known and are not used.
type Tally struct {
	State tables.State
	Total int
	By    map[string]int
}

func tally(snap *snapshot.Snapshot, tableID, by string) Tally {
	t, _ := tables.Get(tableID)
	out := Tally{State: t.State(snap), By: map[string]int{}}
	if !readable(out.State) {
		return out
	}
	for _, row := range t.Select(snap, tables.Query{}) {
		out.Total++
		if v, ok := row.Cells[by].(string); ok && by != "" {
			out.By[v]++
		}
	}
	return out
}

// BuildReport applies the selection to the snapshot. A table that has a VM
// column and a namespace column belongs to a VM and keeps only the rows of the
// chosen VMs; a table without them (nodes, storage, templates...) is not narrowed.
func BuildReport(snap *snapshot.Snapshot, info Info, sel Selection) *Report {
	all := tables.All()
	r := &Report{Cluster: ClusterOf(snap, info.ClusterFallback), Info: info, Selection: sel, FullRead: true}
	if snap != nil {
		r.TakenAt = snap.TakenAt
		r.FullRead = snap.Scope.FullRead
		r.Namespaces = slices.Clone(snap.Scope.Namespaces)
	}
	vmTable, _ := tables.Get("vms")
	r.VMsState = vmTable.State(snap)
	chosen := map[string]bool{}
	if readable(r.VMsState) {
		for _, row := range vmTable.Select(snap, tables.Query{}) {
			if sel.matches(row.Cells) {
				r.VMs = append(r.VMs, row)
				chosen[row.ID] = true
			}
		}
	}
	r.Nodes, r.Findings = tally(snap, "nodes", ""), tally(snap, "findings", "severity")
	for _, t := range all {
		if len(sel.Sections) > 0 && !slices.Contains(sel.Sections, t.ID) {
			continue
		}
		s := Section{Table: t, Columns: ordered(t), State: t.State(snap)}
		if readable(s.State) {
			s.Rows = []tables.Row{}
			_, hasVM := t.Column("vm")
			_, hasNS := t.Column("namespace")
			s.Narrowed = sel.Narrows() && (t.ID == "vms" || (hasVM && hasNS))
			for _, row := range t.Select(snap, tables.Query{}) {
				if s.Narrowed && !belongsToChosen(t.ID, row, chosen) {
					continue
				}
				s.Rows = append(s.Rows, row)
			}
		}
		r.Sections = append(r.Sections, s)
	}
	for _, is := range append(collectIssues(snap, all), summaryIssues(snap)...) {
		r.Issues = append(r.Issues, Issue{is.where, is.problem, is.detail})
	}
	return r
}

// belongsToChosen says whether a row is one of a chosen VM: in the VMs table, the
// row is the VM; in another, its VM and namespace cells name it. A row whose VM
// is not known is not any chosen VM's.
func belongsToChosen(tableID string, row tables.Row, chosen map[string]bool) bool {
	if tableID == "vms" {
		return chosen[row.ID]
	}
	vm, ok := row.Cells["vm"].(string)
	return ok && chosen[str(row.Cells["namespace"])+"/"+vm]
}

// Notes a report carries about its selection.
const (
	NoVMMatchedMessage = "No VM matched this selection."
	WholeClusterNote   = "Whole cluster: this table is not narrowed by the VM selection."
)

// NoVMMatched is true when a selection that picks VMs matched none, so a count of
// zero is a result and not a failure to read.
func (r *Report) NoVMMatched() bool {
	return readable(r.VMsState) && r.Selection.Narrows() && len(r.VMs) == 0
}

// WholeCluster is true for a section the VM selection did not narrow although it
// narrows others: its rows are the cluster's, not the selected VMs'.
func (r *Report) WholeCluster(s Section) bool {
	return r.Selection.Narrows() && !s.Narrowed && s.Readable()
}

func readable(s tables.State) bool {
	return s.Kind != tables.StateRefused && s.Kind != tables.StateNotInstalled
}

// notKnown says, for each column of the section that has a cell that is not
// known, why that can be: the column's own help, and the section's note.
func (s Section) notKnown() map[string]string {
	out := map[string]string{}
	for _, c := range s.Columns {
		for _, row := range s.Rows {
			if row.Cells[c.Key] != nil {
				continue
			}
			reason := strings.TrimSpace(c.Help)
			if reason == "" {
				reason = "The cluster did not report this value."
			}
			if s.State.Message != "" {
				reason += " " + s.State.Message
			}
			out[c.Key] = reason
			break
		}
	}
	return out
}
