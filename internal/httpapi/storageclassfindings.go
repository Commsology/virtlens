package httpapi

import (
	"net/http"

	"k8s.io/apimachinery/pkg/util/validation"

	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

type storageClassFindingsJSON struct {
	StorageClass string `json:"storageClass"`
	// Findings are those about the class and those that list it among their related objects
	// (ST008 for a Ceph pool shared by several classes names each class that way).
	Findings []findingJSON `json:"findings"`
	// Notices say what the checks could not tell, so an empty list is not read as a clean
	// bill of health.
	Notices []string `json:"notices"`
}

// storageClassFindings serves the findings that concern one storage class, from the snapshot
// the caller may read. A class the caller cannot list is the same plain 404 as one that does
// not exist.
func storageClassFindings(src source, failed func(http.ResponseWriter, *http.Request, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("name")
		if len(validation.IsDNS1123Subdomain(name)) > 0 {
			writeError(w, http.StatusNotFound, "No such storage class.")
			return
		}
		snap, err := src(r)
		if err != nil {
			failed(w, r, err)
			return
		}
		found := false
		for _, c := range snap.Of(snapshot.ResStorageClasses) {
			if c.Str("metadata", "name") == name {
				found = true
				break
			}
		}
		if !found {
			writeError(w, http.StatusNotFound, "No such storage class.")
			return
		}
		res := tables.HealthOf(snap)
		out := storageClassFindingsJSON{StorageClass: name, Findings: []findingJSON{}, Notices: res.Notices}
		if out.Notices == nil {
			out.Notices = []string{}
		}
		for _, f := range res.About("StorageClass", "", name) {
			out.Findings = append(out.Findings, findingOf(f))
		}
		writeJSON(w, out)
	}
}
