package httpapi

import (
	"net/http"

	"github.com/neil1taylor/virtlens/internal/tables"
)

type vmFindingsJSON struct {
	VM string `json:"vm"`
	// Node is the node the VM runs on, null when it does not run.
	Node *string `json:"node"`
	// Findings are about the VM (or list it among the VMs of one line); NodeFindings
	// are about its node. Both are always lists, so an empty one is "found none".
	Findings     []findingJSON `json:"findings"`
	NodeFindings []findingJSON `json:"nodeFindings"`
	// Notices say what the checks could not tell, so an empty list is not read as
	// a clean bill of health.
	Notices []string `json:"notices"`
}

// vmFindings serves the findings that concern one VM, from the snapshot the
// caller may read, and those of the node it runs on. A VM the caller cannot read
// is the same plain 404 as one that does not exist.
func vmFindings(src source, failed func(http.ResponseWriter, *http.Request, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		snap, err := src(r)
		if err != nil {
			failed(w, r, err)
			return
		}
		ns, name := r.PathValue("ns"), r.PathValue("name")
		detail, ok := tables.VMDetailOf(snap, ns, name)
		if !ok {
			writeError(w, http.StatusNotFound, "No such VM.")
			return
		}
		res := tables.HealthOf(snap)
		out := vmFindingsJSON{VM: ns + "/" + name, Findings: []findingJSON{}, NodeFindings: []findingJSON{}, Notices: res.Notices}
		if out.Notices == nil {
			out.Notices = []string{}
		}
		for _, f := range res.About("VirtualMachine", ns, name) {
			if f.Object.Kind != "Node" {
				out.Findings = append(out.Findings, findingOf(f))
			}
		}
		if node, _ := detail.Cells["node"].(string); node != "" {
			out.Node = &node
			for _, f := range res.About("Node", "", node) {
				out.NodeFindings = append(out.NodeFindings, findingOf(f))
			}
		}
		writeJSON(w, out)
	}
}
