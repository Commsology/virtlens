package export

import (
	"bytes"
	"encoding/json"
	"io"
	"time"

	"github.com/neil1taylor/virtlens/internal/tables"
)

type jsonCluster struct {
	Name                  string  `json:"name"`
	UID                   *string `json:"uid"`
	APIURL                *string `json:"apiUrl"`
	Platform              *string `json:"platform"`
	OpenShiftVersion      *string `json:"openshiftVersion"`
	VirtualizationVersion *string `json:"virtualizationVersion"`
}

type jsonScope struct {
	Kind       string   `json:"kind"`
	Namespaces []string `json:"namespaces"`
}

type jsonSelection struct {
	Sections   []string `json:"sections"`
	Namespaces []string `json:"namespaces"`
	Nodes      []string `json:"nodes"`
	Labels     []string `json:"labels"`
}

type jsonColumn struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Type  string `json:"type"`
	Unit  string `json:"unit,omitempty"`
}

type jsonRow struct {
	ID         string         `json:"id"`
	Cells      map[string]any `json:"cells"`
	Cluster    string         `json:"cluster"`
	ClusterUID *string        `json:"clusterUid"`
}

// jsonTableHead is a table without its rows; the rows are written one at a time.
type jsonTableHead struct {
	ID           string            `json:"id"`
	Title        string            `json:"title"`
	State        string            `json:"state"`
	Message      string            `json:"stateMessage,omitempty"`
	Narrowed     bool              `json:"narrowed"`
	WholeCluster bool              `json:"wholeCluster"`
	Note         string            `json:"note,omitempty"`
	RowCount     *int              `json:"rowCount"`
	Columns      []jsonColumn      `json:"columns"`
	NotKnown     map[string]string `json:"notKnown"`
}

type jsonIssue struct {
	Where   string `json:"where"`
	Problem string `json:"problem"`
	Detail  string `json:"detail"`
}

// jsonHead is everything of the report that comes before its tables.
type jsonHead struct {
	Cluster    jsonCluster   `json:"cluster"`
	ExportedAt string        `json:"exportedAt"`
	ExportedBy string        `json:"exportedBy"`
	Version    string        `json:"virtlensVersion"`
	DataReadAt *string       `json:"dataReadAt"`
	Scope      jsonScope     `json:"scope"`
	Selection  jsonSelection `json:"selection"`
	VMsMatched *int          `json:"vmsMatched"`
	Note       string        `json:"note,omitempty"`
}

// nilIfEmpty is a text that is not known as null, never as "".
func nilIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func list(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// marshal is v as compact JSON, with markup left as it is.
func marshal(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

// WriteJSON writes the report as one JSON document, in pieces (the head, then each
// table, then each row), so a writer that has had enough ends the file at once. A
// value that is not known is null, with the reason in the table's notKnown; a table
// that could not be read has rows and rowCount null, never an empty list. Bytes are
// whole bytes, cores and ratios are decimals, as in the CSV.
func (r *Report) WriteJSON(w io.Writer) error {
	ew := &errw{w: w}
	head := jsonHead{
		Cluster: jsonCluster{Name: r.Cluster.Name, UID: nilIfEmpty(r.Cluster.UID), APIURL: nilIfEmpty(r.Cluster.APIURL),
			Platform: nilIfEmpty(r.Cluster.Platform), OpenShiftVersion: nilIfEmpty(r.Cluster.OpenShiftVersion),
			VirtualizationVersion: nilIfEmpty(r.Cluster.VirtualizationVersion)},
		ExportedAt: r.Info.At.UTC().Format(time.RFC3339), ExportedBy: r.Info.User, Version: r.Info.Version,
		Scope:     jsonScope{Kind: scopeKind(r), Namespaces: list(r.Namespaces)},
		Selection: jsonSelection{list(r.Selection.Sections), list(r.Selection.Namespaces), list(r.Selection.Nodes), list(r.Selection.Labels)},
	}
	if readable(r.VMsState) {
		n := len(r.VMs)
		head.VMsMatched = &n
	}
	if r.NoVMMatched() {
		head.Note = NoVMMatchedMessage
	}
	if !r.TakenAt.IsZero() {
		at := r.TakenAt.UTC().Format(time.RFC3339)
		head.DataReadAt = &at
	}
	if err := writeOpen(ew, head, `,"tables":[`); err != nil {
		return err
	}
	clusterUID := nilIfEmpty(r.Cluster.UID)
	for i, s := range r.Sections {
		jt := jsonTableHead{ID: s.Table.ID, Title: s.Table.Title, State: s.State.Kind, Message: s.State.Message,
			Narrowed: s.Narrowed, WholeCluster: r.WholeCluster(s), Columns: make([]jsonColumn, len(s.Columns)), NotKnown: s.notKnown()}
		if jt.WholeCluster {
			jt.Note = WholeClusterNote
		}
		for j, c := range s.Columns {
			jt.Columns[j] = jsonColumn{c.Key, c.Label, string(c.Type), c.Unit}
		}
		if s.Readable() {
			n := len(s.Rows)
			jt.RowCount = &n
		}
		if i > 0 {
			ew.puts(",")
		}
		if err := writeOpen(ew, jt, `,"rows":`); err != nil {
			return err
		}
		if s.Readable() {
			ew.puts("[")
			for k, row := range s.Rows {
				cells := make(map[string]any, len(s.Columns))
				for _, c := range s.Columns {
					cells[c.Key] = jsonCell(c, row.Cells[c.Key])
				}
				raw, err := marshal(jsonRow{ID: row.ID, Cells: cells, Cluster: r.Cluster.Name, ClusterUID: clusterUID})
				if err != nil {
					return err
				}
				if k > 0 {
					ew.puts(",")
				}
				ew.put(raw)
			}
			ew.puts("]")
		} else {
			ew.puts("null")
		}
		ew.puts("}")
	}
	issues := make([]jsonIssue, 0, len(r.Issues))
	for _, is := range r.Issues {
		issues = append(issues, jsonIssue(is))
	}
	raw, err := marshal(issues)
	if err != nil {
		return err
	}
	ew.puts(`],"issues":`)
	ew.put(raw)
	ew.puts("}\n")
	return ew.err
}

// writeOpen writes v as an object without its closing brace, then tail, so more
// members can follow it. A comma before tail's first member is the caller's.
func writeOpen(ew *errw, v any, tail string) error {
	raw, err := marshal(v)
	if err != nil {
		return err
	}
	ew.put(raw[:len(raw)-1])
	ew.puts(tail)
	return ew.err
}

func scopeKind(r *Report) string {
	if r.FullRead {
		return "Full"
	}
	return "Limited"
}

// jsonCell is a cell as a JSON value: text as a string, a count or a size as a
// whole number, cores and ratios as exact decimals, and a cell that is not known as null.
func jsonCell(c tables.Column, v tables.Cell) any {
	switch x := v.(type) {
	case string:
		return x
	case int64:
		return json.Number(tables.ScaledNumber(c, x))
	}
	return nil
}
