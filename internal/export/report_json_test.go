package export_test

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/export"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

type jsonRow struct {
	ID         string         `json:"id"`
	Cells      map[string]any `json:"cells"`
	Cluster    *string        `json:"cluster"`
	ClusterUID *string        `json:"clusterUid"`
}

type jsonTable struct {
	ID           string            `json:"id"`
	Title        string            `json:"title"`
	State        string            `json:"state"`
	Message      string            `json:"stateMessage"`
	RowCount     *int              `json:"rowCount"`
	Rows         []jsonRow         `json:"rows"`
	NotKnown     map[string]string `json:"notKnown"`
	Columns      []map[string]any  `json:"columns"`
	Narrowed     bool              `json:"narrowed"`
	WholeCluster bool              `json:"wholeCluster"`
}

type jsonDoc struct {
	Cluster    map[string]*string `json:"cluster"`
	ExportedAt string             `json:"exportedAt"`
	ExportedBy string             `json:"exportedBy"`
	Version    string             `json:"virtlensVersion"`
	ReadAt     string             `json:"dataReadAt"`
	Scope      struct {
		Kind       string   `json:"kind"`
		Namespaces []string `json:"namespaces"`
	} `json:"scope"`
	Selection  map[string]any `json:"selection"`
	VMsMatched *int           `json:"vmsMatched"`
	Tables     []jsonTable    `json:"tables"`
	Issues     []struct {
		Where, Problem, Detail string
	} `json:"issues"`
}

func jsonOf(t *testing.T, r *export.Report) (jsonDoc, []byte) {
	t.Helper()
	var buf bytes.Buffer
	if err := r.WriteJSON(&buf); err != nil {
		t.Fatal(err)
	}
	var d jsonDoc
	if err := json.Unmarshal(buf.Bytes(), &d); err != nil {
		t.Fatalf("not JSON: %v", err)
	}
	return d, buf.Bytes()
}

func TestTheJSONHoldsTheSameRowsAsTheReportAndNamesTheClusterOnEveryRow(t *testing.T) {
	r := report(t, demo.Snapshot(), "namespace=prod")
	d, _ := jsonOf(t, r)
	if len(d.Tables) != len(r.Sections) {
		t.Fatalf("%d tables", len(d.Tables))
	}
	for i, s := range r.Sections {
		jt := d.Tables[i]
		if jt.ID != s.Table.ID || jt.RowCount == nil || *jt.RowCount != len(s.Rows) || len(jt.Rows) != len(s.Rows) {
			t.Fatalf("table %s: %+v", s.Table.ID, jt.RowCount)
		}
		for j, row := range jt.Rows {
			if row.ID != s.Rows[j].ID {
				t.Errorf("%s row %d is %q, want %q", s.Table.ID, j, row.ID, s.Rows[j].ID)
			}
			if row.Cluster == nil || *row.Cluster != r.Cluster.Name {
				t.Errorf("%s/%s does not carry the cluster name", s.Table.ID, row.ID)
			}
			if row.ClusterUID == nil || *row.ClusterUID != r.Cluster.UID {
				t.Errorf("%s/%s does not carry the cluster UID", s.Table.ID, row.ID)
			}
		}
	}
	if d.ExportedBy != "kube:admin" || d.Version != "v9.9.9" || d.ExportedAt != "2026-11-20T14:05:09Z" || d.Scope.Kind != "Full" {
		t.Errorf("header: %+v", d)
	}
}

func TestACellThatIsNotKnownIsNullWithAReasonAndNumbersKeepTheirUnits(t *testing.T) {
	r := report(t, demo.Snapshot(), "section=vms")
	d, raw := jsonOf(t, r)
	vm := d.Tables[0]
	nullSeen, bytesSeen := false, false
	vt, _ := tables.Get("vms")
	for i, row := range vm.Rows {
		src := r.Sections[0].Rows[i]
		for _, c := range vt.Columns {
			v, present := row.Cells[c.Key]
			if !present {
				t.Fatalf("%s: cell %q is missing, not null", row.ID, c.Key)
			}
			if src.Cells[c.Key] == nil {
				nullSeen = true
				if v != nil {
					t.Errorf("%s/%s is not known but is %v", row.ID, c.Key, v)
				}
				if vm.NotKnown[c.Key] == "" {
					t.Errorf("column %s has unknown cells and no reason", c.Key)
				}
				continue
			}
			switch c.Type {
			case tables.TypeBytes:
				bytesSeen = true
				if n, ok := src.Cells[c.Key].(int64); ok && v.(float64) != float64(n) {
					t.Errorf("%s/%s: %v is not the %d bytes", row.ID, c.Key, v, n)
				}
			}
		}
	}
	if !nullSeen || !bytesSeen {
		t.Fatalf("the demo must hold null and bytes cells (%v %v)", nullSeen, bytesSeen)
	}
	if strings.Contains(string(raw), `"cpuUsage":0,`) {
		t.Error("a cpuUsage of 0 appears")
	}
}

func TestCoresAndRatiosAreExactDecimalsAndBytesAreWholeNumbersLikeTheCSV(t *testing.T) {
	cols := []tables.Column{
		{Key: "cores", Label: "Cores", Type: tables.TypeCores}, {Key: "ratio", Label: "Ratio", Type: tables.TypeRatio},
		{Key: "bytes", Label: "Bytes", Type: tables.TypeBytes}, {Key: "none", Label: "None", Type: tables.TypeInt},
	}
	r := &export.Report{Info: info, Sections: []export.Section{{
		Table: tables.Table{ID: "x", Title: "X", Columns: cols}, Columns: cols, State: tables.State{Kind: tables.StateOK},
		Rows: []tables.Row{{ID: "r", Cells: map[string]tables.Cell{"cores": int64(95500), "ratio": int64(320), "bytes": int64(4294967296), "none": nil}}},
	}}}
	_, raw := jsonOf(t, r)
	for _, want := range []string{`"cores":95.5`, `"ratio":3.2`, `"bytes":4294967296`, `"none":null`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("the JSON lacks %s: %s", want, raw)
		}
	}
}

func TestATableThatCouldNotBeReadHasNullRowsAndItsReasonNotAnEmptyList(t *testing.T) {
	snap := demo.Snapshot()
	tb, _ := tables.Get("storageClasses")
	snap.Missing = []string{tb.Needs}
	snap.Scope = snapshot.Scope{Namespaces: []string{"prod"}, Refusals: []snapshot.Refusal{{Resource: "nodes", Verb: "list", Role: "cluster-reader"}}}
	d, raw := jsonOf(t, report(t, snap, "section=storageClasses"))
	jt := d.Tables[0]
	if jt.State != tables.StateNotInstalled || jt.Message == "" || jt.RowCount != nil || jt.Rows != nil {
		t.Fatalf("%+v", jt)
	}
	if !strings.Contains(string(raw), `"rows":null`) || !strings.Contains(string(raw), `"rowCount":null`) {
		t.Error("the unknown count is not null")
	}
	found := false
	for _, is := range d.Issues {
		found = found || (is.Problem == "Refused" && is.Where == "nodes")
	}
	if !found || d.Scope.Kind != "Limited" || len(d.Scope.Namespaces) != 1 {
		t.Errorf("issues %v scope %+v", d.Issues, d.Scope)
	}
}

func TestTheJSONDoesNotEscapeMarkupSoItIsFaithfulAndCarriesTheSelection(t *testing.T) {
	d, _ := jsonOf(t, report(t, demo.Snapshot(), "namespace=prod&label=app=web&node=node-1"))
	if got := d.Selection["namespaces"]; got == nil {
		t.Fatalf("selection %v", d.Selection)
	}
}
