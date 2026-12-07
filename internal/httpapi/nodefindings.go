package httpapi

import (
	"net/http"

	"k8s.io/apimachinery/pkg/util/validation"

	"github.com/neil1taylor/virtlens/internal/diagnostics"
	"github.com/neil1taylor/virtlens/internal/tables"
)

type nodeFindingsJSON struct {
	Node string `json:"node"`
	// Findings are the ones the nodes table counts for the node: those about it and those
	// that list it among their related objects (VM006 names the node a VM has more vCPUs than).
	Findings []findingJSON `json:"findings"`
	// Notices say what the checks could not tell, so an empty list is not read as a clean
	// bill of health.
	Notices []string `json:"notices"`
}

// nodeFindings serves the findings that concern one node, from the snapshot the caller may
// read. A node the caller cannot list is the same plain 404 as one that does not exist.
func nodeFindings(src source, failed func(http.ResponseWriter, *http.Request, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("name")
		if len(validation.IsDNS1123Subdomain(name)) > 0 {
			writeError(w, http.StatusNotFound, "No such node.")
			return
		}
		snap, err := src(r)
		if err != nil {
			failed(w, r, err)
			return
		}
		if !diagnostics.Exists(snap, diagnostics.Subject{Kind: diagnostics.Node, Name: name}) {
			writeError(w, http.StatusNotFound, "No such node.")
			return
		}
		res := tables.HealthOf(snap)
		out := nodeFindingsJSON{Node: name, Findings: []findingJSON{}, Notices: res.Notices}
		if out.Notices == nil {
			out.Notices = []string{}
		}
		for _, f := range res.About("Node", "", name) {
			out.Findings = append(out.Findings, findingOf(f))
		}
		writeJSON(w, out)
	}
}
