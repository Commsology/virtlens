package httpapi

import (
	"net/http"

	"github.com/neil1taylor/virtlens/internal/dashboard"
)

// dashboardOf serves the dashboard computed from the snapshot the caller may
// read, so a limited user's numbers cover only their own namespaces.
func dashboardOf(src source, failed func(http.ResponseWriter, *http.Request, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		snap, err := src(r)
		if err != nil {
			failed(w, r, err)
			return
		}
		writeJSON(w, dashboard.Build(snap))
	}
}
