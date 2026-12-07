// Package topology builds the graphs of the topology views from a snapshot.
//
// A graph is built from the rows of the table registry, so it can only hold what
// the caller's own snapshot lets that table show, and a link on a node opens the
// table filtered to the rows the node stands for. No view returns more than
// MaxNodes nodes: above that, the objects under each hub are grouped, and what
// still does not fit is replaced by one "+N more" node that says how many it
// hides and where to read them.
package topology

import "errors"

// MaxNodes is the most nodes any view draws.
const MaxNodes = 300

// maxEdges is the most links the overview draws; it says how many it left out.
const maxEdges = 600

// Views.
const (
	Overview  = "overview"
	ByNode    = "node"
	ByStorage = "storage"
	ByNS      = "namespace"
	ByNetwork = "network"
	ForVM     = "vm"
)

// Views lists every view in the order the screen offers them.
func Views() []string { return []string{Overview, ByNode, ByStorage, ByNS, ByNetwork, ForVM} }

// Errors a request can get wrong.
var (
	ErrUnknownView     = errors.New("unknown topology view")
	ErrFocusRequired   = errors.New("this view needs a focus: the VM as namespace/name")
	ErrNotFound        = errors.New("nothing like that is in the inventory")
	ErrGroupNeedsFocus = errors.New("a group can only be opened inside one focus")
)

// Node status, which sets its colour. "unknown" is never drawn as healthy.
const (
	StatusOK      = "ok"
	StatusWarning = "warning"
	StatusError   = "error"
	StatusOff     = "off"
	// StatusNeutral is an object that has no state of its own (a namespace, a storage class).
	StatusNeutral = "neutral"
	StatusUnknown = "unknown"
)

// Link opens a table: the rows with every filter true. A filter is column:op:value.
type Link struct {
	Table   string   `json:"table"`
	Filters []string `json:"filters"`
}

// Drill opens a view of one hub, and of one group of what hangs under it.
type Drill struct {
	View  string `json:"view"`
	Focus string `json:"focus"`
	Group string `json:"group,omitempty"`
}

// Node is one box of the graph. Kind is node, vm, pvc, storageClass, namespace,
// network, dataVolume, instanceType, secret, configMap, serviceAccount,
// containerDisk, or group and more, which stand for several objects (Count).
type Node struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"`
	Label  string `json:"label"`
	Detail string `json:"detail"`
	Status string `json:"status"`
	// Count is how many objects a group or "+N more" node stands for.
	Count int `json:"count"`
	// Link is the table that lists what the node stands for; nil for an object no table lists.
	Link *Link `json:"link"`
	// Drill is the view that shows what is inside the node; nil when there is none.
	Drill *Drill `json:"drill"`
}

// Edge joins two nodes. Label says how many, or how they relate.
type Edge struct {
	ID     string `json:"id"`
	Source string `json:"source"`
	Target string `json:"target"`
	Label  string `json:"label"`
}

// Graph is one view, ready to draw.
type Graph struct {
	View  string `json:"view"`
	Focus string `json:"focus"`
	Group string `json:"group"`
	Title string `json:"title"`
	// State is ok, refused or not_installed: refused and not_installed draw nothing and Message says why.
	State   string `json:"state"`
	Message string `json:"message"`
	// Notes say what the graph leaves out or could not read.
	Notes []string `json:"notes"`
	// TotalObjects is how many boxes the view would need with no grouping.
	TotalObjects int `json:"totalObjects"`
	// HiddenEmpty is how many storage classes with no claims the overview left out; they are not in TotalObjects.
	HiddenEmpty int `json:"hiddenEmpty"`
	// Grouped says that some boxes stand for several objects.
	Grouped bool   `json:"grouped"`
	Nodes   []Node `json:"nodes"`
	Edges   []Edge `json:"edges"`
	// ObjectGraph says whether the cluster's own object graph was used. Only the
	// VM view has it; every other view leaves it null.
	ObjectGraph *ObjectGraphInfo `json:"objectGraph"`
}

// ObjectGraphInfo says what became of the cluster's object graph for a VM view.
// State is ok (it was read and used), off (the cluster's feature gate is not
// enabled), absent (the cluster does not serve it), refused (this user may not
// read it), failed (any other failure) or not_read (it was not asked for, as in a
// fixture bundle with no recorded answer). Anything but ok leaves the view built
// from the VM's spec, and what the graph would have added is not known.
type ObjectGraphInfo struct {
	State string `json:"state"`
	// Reason is the cluster's own words, or ours when the cluster gave none.
	Reason string `json:"reason"`
	// Added is how many boxes the graph added to what the spec view draws.
	Added int `json:"added"`
}
