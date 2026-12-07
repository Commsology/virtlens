package export

import (
	"bytes"
	"fmt"
	"io"
	"sort"
	"strings"
	"unicode"
)

// The page is A4 in points. Text is set in Helvetica, one of the 14 fonts every
// PDF reader has, so no font is embedded and no library is needed.
const (
	pageWidth, pageHeight = 595, 842
	margin                = 40
	fontSize              = 9
	leading               = 11.5
	wrapAt                = 95  // characters; Helvetica averages about half the font size a character
	maxLineChars          = 190 // a longer logical line is cut with an ellipsis mark
	maxBodyLines          = 60
)

// WritePDF writes the one-page summary of the selection: the cluster, when the
// data was read and by whom, the scope, the VM totals, the findings by severity,
// each section with its row count, and the issues. What does not fit on the page
// is counted, not dropped silently: the HTML and JSON exports hold all of it.
func (r *Report) WritePDF(w io.Writer) error {
	lines := r.summaryLines()
	if len(lines) > maxBodyLines {
		lines = append(lines[:maxBodyLines-1], "More lines were left out to keep this to one page.")
	}
	var content bytes.Buffer
	fmt.Fprintf(&content, "BT /F2 14 Tf %d %d Td (%s) Tj ET\n", margin, pageHeight-margin-14, pdfText("VirtLens summary"))
	fmt.Fprintf(&content, "BT /F1 %d Tf %.1f TL %d %d Td\n", fontSize, leading, margin, pageHeight-margin-14-22)
	for _, l := range lines {
		fmt.Fprintf(&content, "(%s) Tj T*\n", pdfText(l))
	}
	content.WriteString("ET\n")

	objects := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %d %d] /Resources << /Font << /F1 4 0 R /F2 5 0 R >> >> /Contents 6 0 R >>", pageWidth, pageHeight),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>",
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold /Encoding /WinAnsiEncoding >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", content.Len(), content.String()),
	}
	var out bytes.Buffer
	out.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects))
	for i, o := range objects {
		offsets[i] = out.Len()
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, off := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	_, err := w.Write(out.Bytes())
	return err
}

// pdfText is s as the inside of a PDF string in WinAnsi: printable ASCII and
// Latin-1 letters are kept (Latin-1 as octal escapes), the PDF delimiters are
// escaped, and any other character is shown as ?.
func pdfText(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\\' || r == '(' || r == ')':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r >= 0x20 && r < 0x7F:
			b.WriteRune(r)
		case r >= 0xA0 && r <= 0xFF && unicode.IsPrint(r):
			fmt.Fprintf(&b, `\%03o`, r)
		default:
			b.WriteByte('?')
		}
	}
	return b.String()
}

func (r *Report) summaryLines() []string {
	var out []string
	add := func(format string, a ...any) {
		out = append(out, wrap(clip(fmt.Sprintf(format, a...)))...)
	}
	uid := r.Cluster.UID
	if uid == "" {
		uid = "not known"
	}
	readAt := "not known"
	if !r.TakenAt.IsZero() {
		readAt = r.TakenAt.UTC().Format("2006-01-02 15:04:05 UTC")
	}
	scope := "Full"
	if !r.FullRead {
		scope = "Limited to the namespaces " + strings.Join(r.Namespaces, ", ")
	}
	add("Cluster: %s", r.Cluster.Name)
	add("Cluster UID: %s", uid)
	add("Data read at: %s", readAt)
	add("Exported at: %s", r.Info.At.UTC().Format("2006-01-02 15:04:05 UTC"))
	add("Exported by: %s", r.Info.User)
	add("VirtLens version: %s", r.Info.Version)
	add("Scope: %s", scope)
	add("Selection: %s", r.Selection.Describe())
	add("Characters outside Western European text are shown as ?; the HTML and JSON exports hold them exactly.")
	out = append(out, "")
	out = append(out, r.vmLines()...)
	out = append(out, r.otherLines()...)
	out = append(out, "")
	sections := r.Sections
	add("Sections (%d):", len(sections))
	const maxSections = 30
	// Sections that are readable go two to a line, so that a growing registry of tables does not push
	// the issues, and the count of those left out, off the one page. One that is not known has a line of its own.
	var pending string
	for i, s := range sections {
		if i == maxSections {
			if pending != "" {
				add("  %s", pending)
				pending = ""
			}
			add("  and %d more", len(sections)-maxSections)
			break
		}
		if !s.Readable() {
			if pending != "" {
				add("  %s", pending)
				pending = ""
			}
			add("  %s: not known. %s", s.Table.Title, s.State.Message)
			continue
		}
		item := fmt.Sprintf("%s: %d rows", s.Table.Title, len(s.Rows))
		if pending == "" {
			pending = item
			continue
		}
		add("  %s;  %s", pending, item)
		pending = ""
	}
	if pending != "" {
		add("  %s", pending)
	}
	out = append(out, "")
	add("Issues (%d):", len(r.Issues))
	room := maxBodyLines - len(out) - 1
	shown := 0
	for _, is := range r.Issues {
		l := issueLines(is)
		if shown+len(l) > room {
			break
		}
		out = append(out, l...)
		shown += len(l)
	}
	if left := r.countIssuesNotShown(out); left > 0 {
		if left == 1 {
			add("  1 more issue is in the HTML and JSON exports.")
		} else {
			add("  %d more issues are in the HTML and JSON exports.", left)
		}
	}
	return out
}

// countIssuesNotShown is how many issues have no line in the lines so far.
func (r *Report) countIssuesNotShown(lines []string) int {
	joined := strings.Join(lines, "\n")
	n := 0
	for _, is := range r.Issues {
		if !strings.Contains(joined, issueLines(is)[0]) {
			n++
		}
	}
	return n
}

// clip cuts a line that is longer than maxLineChars and ends it with three dots
// (a single ellipsis character is not WinAnsi and would print as ?).
func clip(l string) string {
	if rs := []rune(l); len(rs) > maxLineChars {
		return string(rs[:maxLineChars-3]) + "..."
	}
	return l
}

func issueLines(is Issue) []string {
	return wrap(clip(fmt.Sprintf("  %s: %s. %s", is.Where, is.Problem, is.Detail)))
}

// wrap breaks a line into pieces of at most wrapAt characters, at spaces where it can.
func wrap(s string) []string {
	rs := []rune(s)
	if len(rs) <= wrapAt {
		return []string{s}
	}
	var out []string
	indent := strings.Repeat(" ", len(rs)-len([]rune(strings.TrimLeft(s, " "))))
	for len(rs) > wrapAt {
		cut := wrapAt
		for i := wrapAt; i > wrapAt/2; i-- {
			if rs[i] == ' ' {
				cut = i
				break
			}
		}
		out = append(out, strings.TrimRight(string(rs[:cut]), " "))
		rs = []rune(indent + "  " + strings.TrimLeft(string(rs[cut:]), " "))
	}
	return append(out, string(rs))
}

// vmLines are the totals of the chosen VMs, with the number of VMs left out of
// each sum for want of a known value.
func (r *Report) vmLines() []string {
	if !readable(r.VMsState) {
		return wrap("VMs: not known. " + r.VMsState.Message)
	}
	out := []string{fmt.Sprintf("VMs: %d", len(r.VMs))}
	if r.NoVMMatched() {
		out = append(out, NoVMMatchedMessage)
	}
	byStatus := map[string]int{}
	for _, row := range r.VMs {
		if s, ok := row.Cells["status"].(string); ok {
			byStatus[s]++
		}
	}
	statuses := make([]string, 0, len(byStatus))
	for s := range byStatus {
		statuses = append(statuses, s)
	}
	sort.Strings(statuses)
	for _, s := range statuses {
		out = append(out, fmt.Sprintf("  %s: %d", s, byStatus[s]))
	}
	for _, sum := range []struct{ label, key string }{
		{"vCPUs", "vcpus"}, {"Memory (bytes)", "memory"}, {"Provisioned storage (bytes)", "storage"},
	} {
		var total int64
		unknown, known := 0, 0
		for _, row := range r.VMs {
			if v, ok := row.Cells[sum.key].(int64); ok {
				total += v
				known++
			} else {
				unknown++
			}
		}
		line := sum.label + ": not known"
		if known > 0 {
			line = fmt.Sprintf("%s: %d", sum.label, total)
		}
		if unknown > 0 {
			line += fmt.Sprintf(" (%d of %d VMs have no known value and are not counted)", unknown, len(r.VMs))
		}
		out = append(out, wrap(line)...)
	}
	return out
}

// wholeSuffix says, when the selection picks VMs, that a count is of the whole cluster.
func (r *Report) wholeSuffix() string {
	if r.Selection.Narrows() {
		return ", whole cluster (not narrowed by the VM selection)"
	}
	return ""
}

// otherLines are the node count and the findings by severity of the whole
// cluster: the VM selection does not narrow them.
func (r *Report) otherLines() []string {
	line := "Nodes: not known. " + r.Nodes.State.Message
	if readable(r.Nodes.State) {
		line = fmt.Sprintf("Nodes: %d", r.Nodes.Total) + r.wholeSuffix()
	}
	out := wrap(line)
	switch {
	case !readable(r.Findings.State):
		out = append(out, wrap("Findings: not known. "+r.Findings.State.Message)...)
	default:
		levels := make([]string, 0, len(r.Findings.By))
		for l := range r.Findings.By {
			levels = append(levels, l)
		}
		sort.Strings(levels)
		parts := make([]string, len(levels))
		for i, l := range levels {
			parts[i] = fmt.Sprintf("%s %d", l, r.Findings.By[l])
		}
		line := fmt.Sprintf("Findings: %d", r.Findings.Total)
		if len(parts) > 0 {
			line += " (" + strings.Join(parts, ", ") + ")"
		}
		line += r.wholeSuffix()
		out = append(out, wrap(line)...)
	}
	return out
}
