// Package tables is the table registry: the only place a column is defined.
// Every screen table, CSV and workbook sheet is built from an entry here.
package tables

import (
	"fmt"
	"strings"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// ColType says how a cell's value is typed and shown.
type ColType string

// Column types. A cell of type int, bytes, cores or ratio is an int64; string,
// badge and link are strings. A nil cell means "not known" and is never shown as
// zero. Cores are whole millicores (95500 is 95.5 cores) and a ratio is whole
// hundredths (320 is 3.2), so a fraction is exact, sorts as a number and takes
// the same filters as an int.
const (
	TypeString ColType = "string"
	TypeInt    ColType = "int"
	TypeBytes  ColType = "bytes"
	TypeBadge  ColType = "badge"
	TypeCores  ColType = "cores"
	TypeRatio  ColType = "ratio"
	// TypeLink is a string that names an object of another table. The column's
	// LinkTable and LinkColumn say which: the view opens that table filtered to
	// LinkColumn equal to the cell's value.
	TypeLink     ColType = "link"
	TypeURL      ColType = "url"
	TypeTime     ColType = "time"
	TypeDuration ColType = "duration"
)

// FilterKind says which filters a column accepts.
type FilterKind string

// Filter kinds. Enum columns take eq and in and report a count per value;
// text columns take eq, in and contains; range columns take eq, gte and lte.
const (
	FilterNone  FilterKind = "none"
	FilterEnum  FilterKind = "enum"
	FilterText  FilterKind = "text"
	FilterRange FilterKind = "range"
)

// Column defines one column of a table.
type Column struct {
	Key         string
	Label       string
	RVToolsName string // the RVTools column the RVTools layout writes; "" if none
	Type        ColType
	Unit        string // "bytes", "cores" ...; shown in CSV headers
	Default     bool   // visible by default
	Filter      FilterKind
	Sort        bool
	Help        string // tooltip, plain English
	// Source says where the value comes from: the object and field it is read from, the metric it is
	// worked out from, or the rule that makes it. It names the VirtualMachine or the VirtualMachineInstance
	// where the column takes a configured or a running fact. The manual prints it.
	Source string
	// Unknown says when the cell is not known and what shows then. A column that always has a value says
	// "Never." and the reason. A test reads every bundle the repository holds and fails when a column that
	// says "Never." has an empty cell in any of them. The manual prints it.
	Unknown string
	// Search says whether and how the global search reads this column.
	Search SearchKind
	// LinkTable and LinkColumn are set for a TypeLink column whose every value
	// opens the same table. The target column must take an eq filter.
	LinkTable, LinkColumn string
	// LinkKindColumn is set instead of them for a TypeLink column whose rows are
	// about objects of different kinds. It is the key of the cell of the same row
	// that holds the Kubernetes kind; LinkFor says which table that kind opens.
	// A kind no table lists opens nothing.
	LinkKindColumn string
	// LowerBoundColumn is the key of another column of the table whose cell is
	// not nil when this column's value is only a lower bound. The view shows
	// "N+" and the other column's Help as the reason.
	LowerBoundColumn string
}

// LinkTarget is the table that lists objects of one Kubernetes kind. The column
// to match is always "name"; a namespaced kind is matched on "namespace" too.
type LinkTarget struct {
	Table      string
	Namespaced bool
}

var linkTargets = map[string]LinkTarget{
	"VirtualMachine":         {"vms", true},
	"Node":                   {"nodes", false},
	"PersistentVolumeClaim":  {"pvcs", true},
	"StorageClass":           {"storageClasses", false},
	"DataVolume":             {"dataVolumes", true},
	"VolumeSnapshot":         {"snapshots", true},
	"VirtualMachineSnapshot": {"snapshots", true},
	"VolumeSnapshotContent":  {"snapshotContents", false},
}

// LinkFor is the table that lists objects of the kind, or false when none does.
func LinkFor(kind string) (LinkTarget, bool) {
	t, ok := linkTargets[kind]
	return t, ok
}

// LinkKinds is every kind LinkFor knows, for a view that must decide from the
// kind alone.
func LinkKinds() map[string]LinkTarget {
	out := make(map[string]LinkTarget, len(linkTargets))
	for k, v := range linkTargets {
		out[k] = v
	}
	return out
}

// Cell is a string, an int64 or nil (not known).
type Cell = any

// Row is one table row. ID is stable between refreshes so a view can match rows.
type Row struct {
	ID    string
	Cells map[string]Cell
	// SearchOnly is text the table's search reads in addition to the cells: values
	// that belong to the row but have no column of this table (a VM's MAC
	// addresses are cells of the NICs table). It is never shown or exported.
	SearchOnly []string `json:"-"`
}

// Groups are the headings the tables are listed under, in the order they are listed: GET /api/v1/tables sends
// them, and the console plugin's table chooser shows them (#343).
var Groups = []string{"Inventory", "Storage", "Network", "Platform", "Reports"}

// Table is one registry entry.
type Table struct {
	ID    string
	Title string
	// Group is the heading the table is listed under: one of Groups.
	Group string
	// About says in a sentence or two what the table lists: what one row is and what the table is for. The
	// manual prints it, so it may not be empty.
	About   string
	RVSheet string // the RVTools sheet, "" if none
	Columns []Column
	// Needs is the resource ("<plural>.<group>") the table's rows come from. A
	// cluster that does not serve it makes the table "not installed"; a user who
	// may not list it, "refused".
	Needs string
	// Also names the other resources a table of several kinds reads. The table
	// is not installed only when none of Needs and Also is served, and refused
	// only when each is missing or refused and at least one is refused. While
	// some are readable the table shows their rows and the state carries a note
	// naming the others.
	Also []string
	// Optional lists resources the rows are better for but can be built without.
	// When a user may not list one the table is partial, not refused.
	Optional []Optional
	Rows     func(s *snapshot.Snapshot) []Row
	// NoConsole says why the rows have no link to the OpenShift web console: what a row is that the console
	// has no page for. A table with a console column leaves it empty; every other table must say.
	NoConsole string
	// HealthRows, when set, is what the health checks read in place of Rows. A
	// table that shows findings sets it to its rows without them.
	HealthRows func(s *snapshot.Snapshot) []Row
	// Totals, when set, makes a query also report grouped totals of the rows
	// that match its search and filters.
	Totals *TotalsDef
	// Unreadable, when set, says in a sentence why this view cannot supply the
	// table although the kinds it names are served and not wholly refused, or ""
	// when it can. A table whose rows are a judgement over every object of a kind
	// (an orphan is one nothing refers to) uses it for a user who cannot read them all.
	Unreadable func(s *snapshot.Snapshot) string
	// Note, when set, says in a sentence what part of this table is not shown as
	// known for this user, or "". It is added to the state's message while the
	// state stays ok.
	Note func(s *snapshot.Snapshot) string
}

// TotalsDef says which columns a table's totals group by and which column is
// summed. Sum is a bytes column. FreesColumn and FreesValue name the rows whose
// bytes are freed by deleting the object: those whose cell equals the value.
// OnlyColumn and OnlyValue, when set, count only the rows whose cell equals the
// value; the others are listed but not totalled.
type TotalsDef struct {
	By                      []string
	Sum                     string
	FreesColumn, FreesValue string
	OnlyColumn, OnlyValue   string
}

// Total is the totals of one grouping: one entry per value of the column.
type Total struct {
	Key    string // the column
	Label  string
	Groups []GroupTotal
}

// GroupTotal is one group of rows that share a value of the column. Value is nil
// for rows where that cell is not known. Bytes is the sum of the sizes that are
// known, nil when none is; UnknownSize counts the rows whose size is not known,
// so a sum that leaves some out says so. FreesBytes is the known bytes of the
// rows that deleting would free. It is 0 when every row is known not to free
// anything, and nil when some row might free something that is not counted: its
// policy is not known, or it frees space but its size is not.
type GroupTotal struct {
	Value       *string
	Rows        int
	Bytes       *int64
	UnknownSize int
	FreesBytes  *int64
	uncertain   bool
}

// Optional is a resource a table reads besides the one it needs, and what the
// table shows when it cannot be read, as the end of a sentence.
type Optional struct {
	Resource, Instead string
}

// State kinds of a table's data. Partial means the rows are there but a resource
// that fills some of their cells was refused.
const (
	StateOK           = "ok"
	StateNotInstalled = "not_installed"
	StateRefused      = "refused"
	StatePartial      = "partial"
)

// State says whether a table's data could be read, and if not why, in a
// sentence for the person looking at an empty table.
type State struct {
	Kind    string
	Message string
}

// State reports whether the snapshot could supply this table. A snapshot of
// nothing (nil) is not a failure to read.
func (t Table) State(s *snapshot.Snapshot) State {
	if s == nil {
		return State{Kind: StateOK}
	}
	if t.Needs == "" {
		// A table of results over several kinds (the findings) has no one kind to
		// be missing; its note says what could not be read.
		if t.Note != nil {
			return State{Kind: StateOK, Message: t.Note(s)}
		}
		return State{Kind: StateOK}
	}
	needs := append([]string{t.Needs}, t.Also...)
	var missing, refused []string
	for _, id := range needs {
		switch {
		case s.IsMissing(id):
			missing = append(missing, id)
		case s.Refused(id):
			refused = append(refused, id)
		}
	}
	switch {
	case len(missing) == len(needs) && len(needs) == 1:
		return State{StateNotInstalled, fmt.Sprintf("%s is not installed on this cluster (the cluster does not serve it), so there is nothing to list here.", missing[0])}
	case len(missing) == len(needs):
		return State{StateNotInstalled, fmt.Sprintf("%s are not installed on this cluster (the cluster does not serve them), so there is nothing to list here.", joinWords(missing))}
	case len(missing)+len(refused) == len(needs):
		return State{StateRefused, "Not readable: " + refusedWhy(s, refused, true)}
	}
	if t.Unreadable != nil {
		if msg := t.Unreadable(s); msg != "" {
			return State{StateRefused, msg}
		}
	}
	var notes []string
	if t.Note != nil {
		if n := t.Note(s); n != "" {
			notes = append(notes, n)
		}
	}
	if len(missing) > 0 {
		notes = append(notes, fmt.Sprintf("%s not installed on this cluster, so none are listed.", plural(missing, "is", "are")))
	}
	if len(refused) > 0 {
		notes = append(notes, upperFirst(refusedWhy(s, refused, false)))
	}
	var partial []string
	tail := "The notice at the top of the page says which role would allow it."
	for _, o := range t.Optional {
		if s.Refused(o.Resource) {
			why := "your rights do not allow listing " + o.Resource
			if _, capped := s.CappedAt(o.Resource); capped {
				why = s.NotListedBecause(o.Resource, "")
				tail = noticeAt(s, o.Resource)
			}
			partial = append(partial, fmt.Sprintf("%s, so %s", why, o.Instead))
		}
	}
	if len(partial) > 0 {
		msg := "Partly shown: " + strings.Join(partial, "; and ") + ". " + tail
		return State{StatePartial, strings.Join(append([]string{msg}, notes...), " ")}
	}
	return State{Kind: StateOK, Message: strings.Join(notes, " ")}
}

// noticeAt is what to do about a kind that was not read: the role to ask for, or, for a kind stopped for size, the
// limit to raise.
func noticeAt(s *snapshot.Snapshot, id string) string {
	if _, capped := s.CappedAt(id); capped {
		return "The notice at the top of the page says how the person who runs VirtLens can raise the limit."
	}
	return "The notice at the top of the page says which role would allow it."
}

// refusedWhy says why the kinds are not shown: the person's rights, or a cap that stopped the read. The two read
// differently because only one of them is the person's to fix. whole is the form that stands alone as a table's
// message ("Not readable: ..."); otherwise it is a note that follows others.
func refusedWhy(s *snapshot.Snapshot, ids []string, whole bool) string {
	var rights, capped []string
	for _, id := range ids {
		if _, ok := s.CappedAt(id); ok {
			capped = append(capped, s.NotListedBecause(id, ""))
		} else {
			rights = append(rights, id)
		}
	}
	var parts []string
	if len(rights) > 0 {
		role := "The notice at the top of the page says which role would allow it."
		if whole {
			parts = append(parts, fmt.Sprintf("your rights do not allow listing %s. %s", joinWords(rights), role))
		} else {
			parts = append(parts, fmt.Sprintf("your rights do not allow listing %s, so none are shown. %s", joinWords(rights), role))
		}
	}
	if len(capped) > 0 {
		parts = append(parts, "not complete: "+strings.Join(capped, "; and ")+", so none are shown and they are not known. The notice at the top of the page says how the person who runs VirtLens can raise the limit.")
	}
	return strings.Join(parts, " ")
}

func upperFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func plural(ids []string, one, many string) string {
	if len(ids) == 1 {
		return ids[0] + " " + one
	}
	return joinWords(ids) + " " + many
}

// joinWords is "a", "a and b", "a, b and c".
func joinWords(w []string) string {
	if len(w) < 2 {
		return strings.Join(w, "")
	}
	return strings.Join(w[:len(w)-1], ", ") + " and " + w[len(w)-1]
}

// Column returns the column with the key.
func (t Table) Column(key string) (Column, bool) {
	for _, c := range t.Columns {
		if c.Key == key {
			return c, true
		}
	}
	return Column{}, false
}

// registry holds the tables in display order, which is the order of the side
// navigation. A table is added here, in one place, so the order does not depend
// on file names.
var registry []Table

func init() {
	registry = []Table{
		In("Inventory", withConsoleOf(withMetrics(vmsTable()), "the VM", "VirtualMachine", "namespace", "name")),
		In("Inventory", withConsoleOf(withMetrics(nodesTable()), "the node", "Node", "", "name")),
		In("Storage", partOf(withMetrics(disksTable()), "disk of a VM")),
		In("Network", partOf(withMetrics(nicsTable()), "network interface of a VM")),
		In("Network", WithConsole(networksTable(), "the network", networkObject)),
		In("Reports", partOf(netPoliciesTable(), "network interface of a VM")),
		In("Network", WithConsole(nodeNetworkTable(), "the policy or its enactment on the node", nodeNetworkObject)),
		In("Inventory", withConsoleOf(withMetrics(cpuTable()), "the VM", "VirtualMachine", "namespace", "vm")),
		In("Inventory", withConsoleOf(withMetrics(memoryTable()), "the VM", "VirtualMachine", "namespace", "vm")),
		In("Network", partOf(nodeNicsTable(), "network interface of a node")),
		In("Inventory", partOf(cdromsTable(), "CD-ROM drive of a VM")),
		In("Inventory", partOf(devicesTable(), "host device or GPU of a VM")),
		In("Storage", partOf(withMetrics(partitionsTable()), "partition inside a guest")),
		In("Storage", withConsoleOf(withMetrics(storageClassesTable()), "the storage class", "StorageClass", "", "name")),
		In("Storage", withConsoleOf(withMetrics(pvcsTable()), "the PVC", "PersistentVolumeClaim", "namespace", "name")),
		In("Storage", withConsoleOf(dataVolumesTable(), "the DataVolume", "DataVolume", "namespace", "name")),
		In("Storage", withConsoleOf(imagesTable(), "the DataSource", "DataSource", "namespace", "name")),
		In("Storage", WithConsole(snapshotsTable(), "the snapshot", snapshotObject)),
		In("Storage", withConsoleOf(snapshotContentsTable(), "the snapshot content", "VolumeSnapshotContent", "", "name")),
		In("Inventory", WithConsole(templatesTable(), "the template, instance type or preference", templateObject)),
		In("Platform", withConsoleOf(quotasTable(), "the quota", "ResourceQuota", "namespace", "name")),
		In("Platform", withConsoleOf(limitsTable(), "the limit range", "LimitRange", "namespace", "name")),
		In("Inventory", withConsoleOf(migrationsTable(), "the live migration", "VirtualMachineInstanceMigration", "namespace", "name")),
		In("Inventory", WithConsole(mtvTable(), "the plan, migration or provider", ConsoleByKind("kind", "namespace", "name"))),
		In("Inventory", partOf(eventsTable(), "event")),
		In("Platform", WithConsole(operatorsTable(), "the operator's object", operatorObject)),
		In("Platform", WithConsole(withMetrics(certificatesTable()), "the Certificate", certificateObject)),
		In("Platform", WithConsole(nodeRemediationTable(), "the health check or node", ConsoleByKind("kind", "namespace", "name"))),
		In("Platform", withConsoleOf(checkupsTable(), "the ConfigMap that holds the result", "ConfigMap", "namespace", "name")),
		In("Platform", WithConsole(findingsTable(), "the object the finding is about", ConsoleByKind("objectKind", "namespace", "object"))),
	}
}

// In puts a table under one of Groups. The reports and the activity table, registered from their own packages, use it too.
func In(group string, t Table) Table {
	t.Group = group
	return t
}

func withConsoleOf(t Table, opens, kind, nsKey, nameKey string) Table {
	return WithConsole(t, opens, ConsoleOf(kind, nsKey, nameKey))
}

// partOf marks a table whose row is a part of an object, or a record, that the console has no page for.
func partOf(t Table, what string) Table {
	t.NoConsole = "A row is one " + what + ", which has no page of its own in the OpenShift web console."
	return t
}

// All returns every registered table in display order.
func All() []Table { return registry }

// Get returns the table with the id.
func Get(id string) (Table, bool) {
	for _, t := range registry {
		if t.ID == id {
			return t, true
		}
	}
	return Table{}, false
}

// Register adds a table to the end of the registry. A package that builds its
// tables from other tables' rows (the reports) uses it from its init, because it
// imports this package and so cannot be listed above. A second table with the
// same id is a programming error.
func Register(t Table) {
	for _, have := range registry {
		if have.ID == t.ID {
			panic("tables: " + t.ID + " is registered twice")
		}
	}
	registry = append(registry, t)
}
