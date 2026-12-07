// Package health holds the health checks: pure functions of an inventory
// snapshot and its metrics sample that return findings. A check never reads the
// cluster. What it cannot tell, because an input is missing, it leaves out and
// says so in a notice: "no data" is never "healthy".
package health

import (
	"fmt"
	"sort"
	"strings"

	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// Severity of a finding.
type Severity string

// The severities, worst first.
const (
	SevError   Severity = "error"
	SevWarning Severity = "warning"
	SevInfo    Severity = "info"
)

func (s Severity) rank() int {
	switch s {
	case SevError:
		return 0
	case SevWarning:
		return 1
	}
	return 2
}

// Finding kinds, which the Health view filters by.
const (
	KindVM       = "vm"
	KindNode     = "node"
	KindStorage  = "storage"
	KindPlatform = "platform"
	// KindSnapshot is for what is about snapshots and the protection they give.
	KindSnapshot = "snapshot"
)

// ObjectRef names one object. Kind is the Kubernetes kind.
type ObjectRef struct {
	Kind      string
	Namespace string
	Name      string
}

// Finding is one check's result about one object, or about a set of them.
type Finding struct {
	CheckID string
	// Variant tells apart the findings of a check that has several parts (the
	// tuning check); empty for the others.
	Variant  string
	Severity Severity
	Kind     string
	// Object is what the finding is about. A finding about a set of VMs has an
	// Object with no name and lists the VMs in Related.
	Object  ObjectRef
	Related []ObjectRef
	// Message says what is the matter, Impact what it costs, Fix what to do.
	Message string
	Impact  string
	Fix     string
	DocURL  string
}

// ID is stable between refreshes: check, variant and object.
func (f Finding) ID() string {
	parts := []string{f.CheckID}
	if f.Variant != "" {
		parts = append(parts, f.Variant)
	}
	if f.Object.Name != "" {
		parts = append(parts, f.Object.Namespace+"/"+f.Object.Name)
	}
	return strings.Join(parts, "/")
}

// Input is what a check reads.
type Input struct {
	Snap   *snapshot.Snapshot
	Sample *metrics.Sample
}

// Output is what a check returns: its findings, and one sentence for each
// thing it could not tell.
type Output struct {
	Findings []Finding
	Notices  []string
}

// Check is one rule.
type Check struct {
	ID    string
	Title string
	Kind  string
	// Needs are the resources the check cannot run without. When one is not
	// served or the user may not list it, the check does not run and the result
	// says so.
	Needs []string
	Run   func(Input) Output
	// What says what the check looks at and when it raises a finding. Severities lists every severity its
	// findings can have. Unknown says how the check can fail to tell (an input missing, a right missing, a
	// figure not read) and what it does then; a check never answers "healthy" for what it could not read. Fix
	// says what a person does about a finding. The manual prints all four, so none may be empty.
	What       string
	Severities []Severity
	Unknown    string
	Fix        string
}

// Result is every finding for one snapshot, worst first, and the notices.
type Result struct {
	Findings []Finding
	Notices  []string
	// NodeNotices are the notices of checks that concern nodes (kind node), and
	// of any such check that did not run. A count of a node's findings is exact
	// only when there are none.
	NodeNotices []string
}

// Run runs every check on the snapshot and its own metrics sample.
func Run(s *snapshot.Snapshot) Result {
	var res Result
	if s == nil {
		return res
	}
	in := Input{Snap: s, Sample: s.Metrics}
	skipped := map[string][]string{} // reason -> check ids
	var reasons []string
	seen := map[string]bool{}
	nodeSeen := map[string]bool{}
	note := func(n string, node bool) {
		if !seen[n] {
			seen[n] = true
			res.Notices = append(res.Notices, n)
		}
		if node && !nodeSeen[n] {
			nodeSeen[n] = true
			res.NodeNotices = append(res.NodeNotices, n)
		}
	}
	all := append([]Check(nil), registry...)
	builtIn := len(registry)
	var endSite func() []string
	if p := site.Load(); p != nil {
		var cs []Check
		cs, endSite = (*p).Begin()
		all = append(all, cs...)
	}
	nodeCheck := map[string]bool{}
	for _, c := range all {
		nodeCheck[c.ID] = c.Kind == KindNode
	}
	for i, c := range all {
		why := ""
		for _, need := range c.Needs {
			switch {
			case s.IsMissing(need):
				why = fmt.Sprintf("the cluster does not serve %s", need)
			case s.Refused(need):
				why = s.NotListedBecause(need, fmt.Sprintf("your rights do not allow listing %s", need))
			}
			if why != "" {
				break
			}
		}
		if why != "" {
			if skipped[why] == nil {
				reasons = append(reasons, why)
			}
			skipped[why] = append(skipped[why], c.ID)
			continue
		}
		var out Output
		if i < builtIn {
			out = c.Run(in)
		} else {
			out = runSite(c, in)
		}
		res.Findings = append(res.Findings, out.Findings...)
		for _, n := range out.Notices {
			note(n, c.Kind == KindNode)
		}
	}
	if endSite != nil {
		for _, n := range endSite() {
			note(n, false)
		}
	}
	for _, why := range reasons {
		node := false
		for _, id := range skipped[why] {
			node = node || nodeCheck[id]
		}
		tail := "The notice at the top of the page says which role would allow it."
		if strings.Contains(why, "VirtLens stopped reading it") {
			tail = "The notice at the top of the page says how the person who runs VirtLens can raise the limit."
		}
		note(fmt.Sprintf("Not checked, because %s: %s. %s", why, strings.Join(skipped[why], ", "), tail), node)
	}
	sort.SliceStable(res.Findings, func(i, j int) bool {
		a, b := res.Findings[i], res.Findings[j]
		if a.Severity.rank() != b.Severity.rank() {
			return a.Severity.rank() < b.Severity.rank()
		}
		return a.ID() < b.ID()
	})
	return res
}

// Checks lists the registered checks in ID order.
func Checks() []Check {
	out := append([]Check(nil), registry...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

var registry []Check

func register(c Check) { registry = append(registry, c) }

// About is the findings of one object: those whose Object it is, and those that
// list it in Related (a fleet line names its VMs there). An object with no name
// has none, because a finding about a set has an Object with no name.
func (r Result) About(kind, namespace, name string) []Finding {
	if name == "" {
		return nil
	}
	want := ObjectRef{Kind: kind, Namespace: namespace, Name: name}
	var out []Finding
	for _, f := range r.Findings {
		if f.Object == want {
			out = append(out, f)
			continue
		}
		for _, rel := range f.Related {
			if rel == want {
				out = append(out, f)
				break
			}
		}
	}
	return out
}
