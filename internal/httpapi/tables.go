package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/neil1taylor/virtlens/internal/export"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

type columnJSON struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	Type    string `json:"type"`
	Unit    string `json:"unit,omitempty"`
	Default bool   `json:"default"`
	Filter  string `json:"filter"`
	Sort    bool   `json:"sort"`
	Help    string `json:"help,omitempty"`
	// Set for a link column only.
	LinkTable  string `json:"linkTable,omitempty"`
	LinkColumn string `json:"linkColumn,omitempty"`
	// Set instead for a link column whose rows are about different kinds of
	// object: the key of the cell holding the kind, and the table each kind opens.
	LinkKindColumn string                    `json:"linkKindColumn,omitempty"`
	LinkKinds      map[string]linkKindTarget `json:"linkKinds,omitempty"`
	// The key of the column whose cell says this value is only a lower bound.
	LowerBoundColumn string `json:"lowerBoundColumn,omitempty"`
}

type linkKindTarget struct {
	Table      string `json:"table"`
	Namespaced bool   `json:"namespaced"`
}

// columnOf is the wire form of a registry column.
func columnOf(c tables.Column) columnJSON {
	j := columnJSON{
		Key: c.Key, Label: c.Label, Type: string(c.Type), Unit: c.Unit,
		Default: c.Default, Filter: string(c.Filter), Sort: c.Sort, Help: c.Help,
		LinkTable: c.LinkTable, LinkColumn: c.LinkColumn, LinkKindColumn: c.LinkKindColumn, LowerBoundColumn: c.LowerBoundColumn,
	}
	if c.LinkKindColumn != "" {
		j.LinkKinds = map[string]linkKindTarget{}
		for k, t := range tables.LinkKinds() {
			j.LinkKinds[k] = linkKindTarget{Table: t.Table, Namespaced: t.Namespaced}
		}
	}
	return j
}

type tableJSON struct {
	ID      string       `json:"id"`
	Title   string       `json:"title"`
	Group   string       `json:"group"`
	Columns []columnJSON `json:"columns"`
}

type rowJSON struct {
	ID    string         `json:"id"`
	Cells map[string]any `json:"cells"`
}

type rowsJSON struct {
	Table           string                    `json:"table"`
	State           string                    `json:"state"`
	StateMessage    string                    `json:"stateMessage,omitempty"`
	Total           int                       `json:"total"`
	UnfilteredTotal int                       `json:"unfilteredTotal"`
	Page            int                       `json:"page"`
	PageSize        int                       `json:"pageSize"`
	Rows            []rowJSON                 `json:"rows"`
	Facets          map[string]map[string]int `json:"facets"`
	Totals          []totalJSON               `json:"totals,omitempty"`
	// Hints say which parts of the search text could not be used. They come from the text and the table's columns, never from the data.
	Hints []string `json:"hints,omitempty"`
	// Clusters, in an all-clusters answer, says for every configured cluster
	// whether its rows are in the answer and, if not, why.
	Clusters []clusterNoteJSON `json:"clusters,omitempty"`
}

// clusterNoteJSON is one cluster's part in an all-clusters answer. Rows is the
// number of rows the cluster contributes before any filter, and null when the
// cluster's rows are not known (it did not answer, or its table is unreadable
// for this user): never 0 for that.
type clusterNoteJSON struct {
	Name    string `json:"name"`
	State   string `json:"state"`
	Message string `json:"message,omitempty"`
	Rows    *int   `json:"rows"`
}

type totalJSON struct {
	Key    string      `json:"key"`
	Label  string      `json:"label"`
	Groups []groupJSON `json:"groups"`
}

type groupJSON struct {
	Value       *string `json:"value"`
	Rows        int     `json:"rows"`
	Bytes       *int64  `json:"bytes"`
	UnknownSize int     `json:"unknownSize"`
	FreesBytes  *int64  `json:"freesBytes"`
}

func writeError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg, "requestId": requestID(w)})
}

func listTables(w http.ResponseWriter, r *http.Request) {
	out := struct {
		Groups []string    `json:"groups"`
		Tables []tableJSON `json:"tables"`
	}{Groups: tables.Groups, Tables: []tableJSON{}}
	for _, t := range tables.All() {
		if allClustersAsked(r) {
			t = t.WithCluster()
		}
		tj := tableJSON{ID: t.ID, Title: t.Title, Group: t.Group, Columns: make([]columnJSON, len(t.Columns))}
		for i, c := range t.Columns {
			tj.Columns[i] = columnOf(c)
		}
		out.Tables = append(out.Tables, tj)
	}
	writeJSON(w, out)
}

// source gives a request the snapshot it may read: the signed-in user's own, or
// in demo mode the sample.
type source func(r *http.Request) (*snapshot.Snapshot, error)

// tableRows serves a table as JSON, or as CSV when the id ends in .csv.
func tableRows(src source, failed func(http.ResponseWriter, *http.Request, error), who caller, all allReader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, isCSV := strings.CutSuffix(r.PathValue("id"), ".csv")
		t, ok := tables.Get(id)
		if !ok {
			writeError(w, http.StatusNotFound, "unknown table "+`"`+id+`"`)
			return
		}
		if allClustersAsked(r) {
			tableRowsAcross(w, r, t, isCSV, all)
			return
		}
		if len(r.URL.RawQuery) > tables.MaxQueryString {
			writeError(w, http.StatusBadRequest, "the query string is longer than 8 KiB")
			return
		}
		q, err := tables.ParseQuery(t, r.URL.Query())
		if err != nil {
			var qe *tables.QueryError
			if errors.As(err, &qe) {
				writeError(w, http.StatusBadRequest, qe.Msg)
				return
			}
			writeError(w, http.StatusInternalServerError, "could not read the request")
			return
		}
		snap, err := src(r)
		if err != nil {
			failed(w, r, err)
			return
		}
		if isCSV {
			w.Header().Set("Content-Type", "text/csv; charset=utf-8")
			w.Header().Set("Content-Disposition", `attachment; filename="`+t.ID+`.csv"`)
			w.Header().Set("Cache-Control", "no-store")
			_, fallback := who(r)
			_ = tables.WriteCSVFor(w, t, t.Select(snap, q), q.Columns, export.ClusterOf(snap, fallback))
			return
		}
		res := t.Run(snap, q)
		state := t.State(snap)
		out := rowsJSON{
			Table: t.ID, State: state.Kind, StateMessage: state.Message, Total: res.Total, UnfilteredTotal: res.UnfilteredTotal,
			Page: res.Page, PageSize: res.PageSize, Facets: res.Facets, Hints: q.Hints,
			Rows: make([]rowJSON, len(res.Rows)),
		}
		for i, row := range res.Rows {
			out.Rows[i] = rowJSON{ID: row.ID, Cells: row.Cells}
		}
		for _, tot := range res.Totals {
			tj := totalJSON{Key: tot.Key, Label: tot.Label, Groups: make([]groupJSON, len(tot.Groups))}
			for i, g := range tot.Groups {
				tj.Groups[i] = groupJSON{Value: g.Value, Rows: g.Rows, Bytes: g.Bytes, UnknownSize: g.UnknownSize, FreesBytes: g.FreesBytes}
			}
			out.Totals = append(out.Totals, tj)
		}
		writeJSON(w, out)
	}
}

type diskJSON struct {
	Name          string  `json:"name"`
	Bus           *string `json:"bus"`
	Type          string  `json:"type"`
	Source        *string `json:"source"`
	CapacityBytes *int64  `json:"capacityBytes"`
}

type nicJSON struct {
	Name    string   `json:"name"`
	Model   *string  `json:"model"`
	Binding *string  `json:"binding"`
	Network *string  `json:"network"`
	MAC     *string  `json:"mac"`
	IPs     []string `json:"ips"`
}

type noteJSON struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

type topologyJSON struct {
	Sockets int64 `json:"sockets"`
	Cores   int64 `json:"cores"`
	Threads int64 `json:"threads"`
}

type vmDetailJSON struct {
	ID    string         `json:"id"`
	Cells map[string]any `json:"cells"`
	Disks []diskJSON     `json:"disks"`
	NICs  []nicJSON      `json:"nics"`
	Notes []noteJSON     `json:"notes"`
	// Topology is null when neither the VM nor its instance sets it.
	Topology *topologyJSON `json:"topology"`
	// LastMigration holds the cells of the migrations table's newest row about this VM; null when it never migrated.
	LastMigration map[string]any `json:"lastMigration"`
	// Snapshots are the snapshots table's cells for each snapshot of this VM.
	Snapshots []map[string]any `json:"snapshots"`
}

// vmDetail serves one VM from the snapshot the caller may read. A VM that is
// not in it, because it does not exist or is in a namespace the caller cannot
// read, gets the same plain 404 that names nothing.
func vmDetail(src source, failed func(http.ResponseWriter, *http.Request, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		snap, err := src(r)
		if err != nil {
			failed(w, r, err)
			return
		}
		d, ok := tables.VMDetailOf(snap, r.PathValue("ns"), r.PathValue("name"))
		if !ok {
			writeError(w, http.StatusNotFound, "No such VM.")
			return
		}
		out := vmDetailJSON{ID: d.ID, Cells: d.Cells, Disks: []diskJSON{}, NICs: []nicJSON{}, Notes: []noteJSON{}, LastMigration: d.LastMigration, Snapshots: []map[string]any{}}
		if d.Topology != nil {
			out.Topology = &topologyJSON{d.Topology.Sockets, d.Topology.Cores, d.Topology.Threads}
		}
		out.Snapshots = append(out.Snapshots, d.Snapshots...)
		for _, x := range d.Disks {
			out.Disks = append(out.Disks, diskJSON{Name: x.Name, Bus: x.Bus, Type: x.Type, Source: x.Source, CapacityBytes: x.CapacityBytes})
		}
		for _, x := range d.NICs {
			ips := x.IPs
			if ips == nil {
				ips = []string{}
			}
			out.NICs = append(out.NICs, nicJSON{Name: x.Name, Model: x.Model, Binding: x.Binding, Network: x.Network, MAC: x.MAC, IPs: ips})
		}
		for _, x := range d.Notes {
			out.Notes = append(out.Notes, noteJSON{Title: x.Title, Text: x.Text})
		}
		writeJSON(w, out)
	}
}
