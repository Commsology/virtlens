package reports

import (
	"fmt"
	"strings"

	"github.com/neil1taylor/virtlens/internal/notknown"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// Report ids, which are also the ids of their tables.
const (
	Rightsize = "rightsize"
	Licence   = "licence"
	Showback  = "showback"
	Capacity  = "capacity"
	Drain     = "drain"
	// DrainVMs is the drain report's second table, one row per instance.
	DrainVMs = "drainVMs"
)

// Report is what a report page shows above its table.
type Report struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// Scope says, when the user is limited, that the counts cover only their namespaces.
	Scope string `json:"scope,omitempty"`
	// Notes are sentences about what could not be read.
	Notes []string `json:"notes"`
	// Thresholds are the lines the report draws, with the flag that sets each.
	Thresholds     []Threshold `json:"thresholds"`
	ThresholdsNote string      `json:"thresholdsNote,omitempty"`
	Summary        Summary     `json:"summary"`
	// Sentences are the short plain-English summary above the cards.
	Sentences []string `json:"sentences,omitempty"`
	// Related are the other tables of the report, shown under its own.
	Related []Related `json:"related,omitempty"`
	// Rates and Amounts are the showback report's: the rates in force, and what they
	// make of each namespace's current allocation.
	Rates   *RatesView `json:"rates,omitempty"`
	Amounts *Amounts   `json:"amounts,omitempty"`
}

// Related is a second table a report shows under its own.
type Related struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// Threshold is one line a report draws.
type Threshold struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Value string `json:"value"`
	Unit  string `json:"unit"`
	Flag  string `json:"flag"`
}

// Summary is the short block above a report's table.
type Summary struct {
	Cards []Card `json:"cards"`
	Lists []List `json:"lists"`
}

// Card is one number. Value is nil when it is not known; Reason then says why.
type Card struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Value  *int64 `json:"value"`
	Unit   string `json:"unit,omitempty"`
	Reason string `json:"reason,omitempty"`
	Note   string `json:"note,omitempty"`
}

// List is a short list of counts. Reason is set, with no rows, when the list
// could not be made: an empty list would read as "there are none".
type List struct {
	ID     string    `json:"id"`
	Title  string    `json:"title"`
	Rows   []ListRow `json:"rows"`
	Reason string    `json:"reason,omitempty"`
}

// ListRow is one count of a list.
type ListRow struct {
	Label string `json:"label"`
	Value int64  `json:"value"`
}

// RatesView is the rates in force, as the page shows them.
type RatesView struct {
	Currency        string   `json:"currency"`
	VCPUMonth       *float64 `json:"vcpuMonth"`
	MemoryGiBMonth  *float64 `json:"memoryGiBMonth"`
	StorageGiBMonth *float64 `json:"storageGiBMonth"`
	// CurrencyRule is the rule the server refuses a currency label by.
	CurrencyRule CurrencyRule `json:"currencyRule"`
}

const scopeNote = "Covers only the namespaces you can read."

// scopeOf is the sentence for a limited user, "" for a full-read one.
func scopeOf(s *snapshot.Snapshot) string {
	if s != nil && !s.Scope.FullRead {
		return scopeNote
	}
	return ""
}

func init() {
	vm := tables.ConsoleOf("VirtualMachine", "namespace", "vm")
	node := tables.ConsoleOf("Node", "", "node")
	tables.Register(tables.In("Reports", tables.WithConsole(rightsizeTable(), "the VM", vm)))
	tables.Register(tables.In("Reports", tables.WithConsole(licenceTable(), "the node", node)))
	tables.Register(tables.In("Reports", tables.WithConsole(showbackTable(), "the namespace", tables.ConsoleOf("Namespace", "", "namespace"))))
	tables.Register(tables.In("Reports", tables.WithConsole(capacityTable(), "the node", node)))
	tables.Register(tables.In("Reports", tables.WithConsole(drainTable(), "the node", node)))
	tables.Register(tables.In("Reports", tables.WithConsole(drainVMsTable(), "the VM", vm)))
	tables.Register(tables.In("Reports", tables.WithConsole(backupsTable(), "the VM", vm)))
	tables.Register(tables.In("Reports", tables.WithConsoleAs(accessTable(), "consoleLink", "OpenShift page", "the binding that grants the right", tables.ConsoleByKind("grantedBy", "namespace", "binding"))))
	tables.Register(tables.In("Reports", tables.WithConsole(drStatusTable(), "the VM", vm)))
}

// Build computes the report with the id for the snapshot, using rates in place of
// the configured ones where it has any. It is false for an id that is no report.
func Build(s *snapshot.Snapshot, id string, rates Rates) (Report, bool) {
	var r Report
	switch id {
	case Rightsize:
		r = buildRightsize(s)
	case Licence:
		r = buildLicence(s)
	case Showback:
		r = buildShowback(s, rates)
	case Capacity:
		r = buildCapacity(s)
	case Drain:
		r = buildDrain(s)
	case Backups:
		r = buildBackups(s)
	case Access:
		r = buildAccess(s)
	case NetPolicies:
		r = buildNetPolicies(s)
	case DRStatus:
		r = buildDRStatus(s)
	default:
		return Report{}, false
	}
	r.ID = id
	guardCards(s, &r)
	r.Scope = scopeOf(s)
	if tbl, ok := tables.Get(id); ok {
		r.Title = tbl.Title
		if msg := tbl.State(s).Message; msg != "" {
			r.Notes = append(r.Notes, msg)
		}
	}
	if r.Notes == nil {
		r.Notes = []string{}
	}
	if r.Summary.Cards == nil {
		r.Summary.Cards = []Card{}
	}
	if r.Summary.Lists == nil {
		r.Summary.Lists = []List{}
	}
	if r.Thresholds == nil {
		r.Thresholds = []Threshold{}
	}
	return r, true
}

// IndexEntry is one report in the list a client reads before it opens any.
type IndexEntry struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// Index lists every report Build makes, in the order a person reads them. It is the
// one list: the route that serves it and the route that opens a report both use it, so a
// report cannot be openable and unlisted. Titles are the titles of the reports' tables.
func Index() []IndexEntry {
	ids := []string{Rightsize, Licence, Showback, Capacity, Drain, Backups, NetPolicies, DRStatus, Access}
	out := make([]IndexEntry, 0, len(ids))
	for _, id := range ids {
		title := id
		if tbl, ok := tables.Get(id); ok {
			title = tbl.Title
		}
		out = append(out, IndexEntry{ID: id, Title: title})
	}
	return out
}

func known(n int) *int64 { v := int64(n); return &v }

func i64(v int64) *int64 { return &v }

func unknownCard(id, label, reason string) Card { return Card{ID: id, Label: label, Reason: reason} }

// vmNoun is the noun of a headline that counts VMs.
var vmNoun = notknown.Noun{One: "VM", Many: "VMs"}

// foundCard counts what was found among the things that could be checked. When none could be checked the card is not
// known and says why; when some could not, the count stands and the note says how many are left out. It is the card
// form of notknown.Headline, so a card and the sentence above it agree.
func foundCard(id, label string, found, total, unknown int, thing notknown.Noun, reason string) Card {
	switch {
	case unknown <= 0:
		return countCard(id, label, found)
	case unknown >= total:
		return unknownCard(id, label, reason)
	}
	c := countCard(id, label, found)
	notCounted := "are not counted"
	if unknown == 1 {
		notCounted = "is not counted"
	}
	c.Note = fmt.Sprintf("%d %s could not be checked and %s. %s", unknown, thing.Of(unknown), notCounted, reason)
	return c
}

// reasonsWhere joins the distinct reasons of the rows whose cell key holds value.
func reasonsWhere(rows []tables.Row, key, value string) string {
	var rs []string
	for _, r := range rows {
		if v, _ := r.Cells[key].(string); v == value {
			rs = append(rs, str(r.Cells["reason"]))
		}
	}
	return notknown.Reasons(rs...)
}

func plural(n int, one, many string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, one)
	}
	return fmt.Sprintf("%d %s", n, many)
}

// vmRows are the rows of the vms table for the snapshot: the one place a VM's
// vCPUs, memory, status and storage are worked out.
func vmRows(s *snapshot.Snapshot) []tables.Row {
	t, ok := tables.Get("vms")
	if !ok {
		return nil
	}
	return t.Rows(s)
}

// vmsUnreadable says why no VM could be counted, "" when the VMs were listed. It
// is the VMs table's own sentence, so a card and the page note agree.
func vmsUnreadable(s *snapshot.Snapshot) string {
	t, ok := tables.Get("vms")
	if !ok {
		return ""
	}
	if st := t.State(s); st.Kind != tables.StateOK {
		return st.Message
	}
	return ""
}

func str(c tables.Cell) string { v, _ := c.(string); return v }

func num(c tables.Cell) (int64, bool) { v, ok := c.(int64); return v, ok }

// holdsInstance says a VM in this status has an instance that holds its vCPUs and
// memory on a node.
func holdsInstance(status string) bool {
	return status == "Running" || status == "Migrating" || status == "Paused"
}

// cardKinds says, for each report, the kind of object that each headline card counts ("*" for every card of the
// report not named). A report is built from the rows of its tables, and a kind that could not be read leaves those
// rows empty, so a card that counts them would read zero. guardCards turns such a card into "not known".
var cardKinds = map[string]map[string]string{
	Rightsize:   {"*": snapshot.ResVMs},
	Licence:     {"nodes": snapshot.ResNodes, "cores": snapshot.ResNodes, "sockets": snapshot.ResNodes},
	Showback:    {"*": snapshot.ResVMs},
	Capacity:    {"*": snapshot.ResNodes},
	Drain:       {"*": snapshot.ResNodes},
	Backups:     {"*": snapshot.ResVMs},
	NetPolicies: {"*": snapshot.ResVMs},
	DRStatus:    {"*": snapshot.ResVMs},
}

// guardCards makes every card that counts a kind this user could not read (refused, or stopped for size) a card
// with no value and the reason, never a zero.
func guardCards(s *snapshot.Snapshot, r *Report) {
	for i, c := range r.Summary.Cards {
		if c.Value == nil {
			continue
		}
		kind, ok := cardKinds[r.ID][c.ID]
		if !ok {
			kind, ok = cardKinds[r.ID]["*"]
		}
		if !ok || !s.Refused(kind) {
			continue
		}
		why := s.NotListedBecause(kind, "your rights do not allow listing "+kind)
		r.Summary.Cards[i] = Card{ID: c.ID, Label: c.Label, Unit: c.Unit, Reason: strings.ToUpper(why[:1]) + why[1:] + ", so this is not known."}
	}
}
