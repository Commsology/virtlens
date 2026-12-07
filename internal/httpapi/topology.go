package httpapi

import (
	"errors"
	"net/http"
	"strings"

	"github.com/neil1taylor/virtlens/internal/objectgraph"
	"github.com/neil1taylor/virtlens/internal/snapcache"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/topology"
)

// graphSource reads the object graph of one VM for a request: with the caller's
// own credentials on a cluster, from the recorded answers in demo mode. nil with
// no error means it was not read.
type graphSource func(r *http.Request, snap *snapshot.Snapshot, ns, name string) (*objectgraph.Result, error)

// topologyView serves one topology view of the snapshot the caller may read.
// The graph is built from the table rows of that snapshot, so a limited user's
// graph holds only their own namespaces and a hub or VM they cannot read is a
// plain 404, as it is on the VM routes.
//
// The VM view also uses the cluster's object graph of the focus VM, read for this
// request with the caller's own token, and only for a VM the caller's snapshot
// holds (any other is a 404, so the cluster is never asked about it).
func topologyView(src source, failed func(http.ResponseWriter, *http.Request, error), graphs graphSource) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		for _, key := range []string{"focus", "group", "showEmpty"} {
			if len(q[key]) > 1 {
				writeError(w, http.StatusBadRequest, "Give "+key+" once.")
				return
			}
		}
		var opts []topology.Option
		switch q.Get("showEmpty") {
		case "":
		case "true":
			opts = append(opts, topology.WithEmptyStorageClasses())
		default:
			writeError(w, http.StatusBadRequest, "Give showEmpty as true, or leave it out.")
			return
		}
		snap, err := src(r)
		if err != nil {
			failed(w, r, err)
			return
		}
		if ns, name, ok := strings.Cut(q.Get("focus"), "/"); ok && r.PathValue("view") == topology.ForVM && snap.VM(ns, name) != nil {
			res, err := graphs(r, snap, ns, name)
			if errors.Is(err, snapcache.ErrSessionEnded) {
				failed(w, r, err)
				return
			}
			opts = append(opts, topology.WithObjectGraph(res))
		}
		g, err := topology.Build(snap, r.PathValue("view"), q.Get("focus"), q.Get("group"), opts...)
		switch {
		case errors.Is(err, topology.ErrFocusRequired):
			writeError(w, http.StatusBadRequest, "This view needs a focus: the VM as namespace/name.")
		case errors.Is(err, topology.ErrGroupNeedsFocus):
			writeError(w, http.StatusBadRequest, "A group can only be opened inside one focus.")
		case errors.Is(err, topology.ErrUnknownView):
			writeError(w, http.StatusNotFound, "There is no such topology view.")
		case err != nil:
			writeError(w, http.StatusNotFound, "Nothing like that is in your inventory.")
		default:
			writeJSON(w, g)
		}
	}
}
