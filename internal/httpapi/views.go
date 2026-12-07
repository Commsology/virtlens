package httpapi

import (
	"net/http"

	"github.com/neil1taylor/virtlens/internal/tables"
)

const maxTableIDLen = 64

type problemJSON struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

type viewCheckJSON struct {
	Table    string        `json:"table"`
	Valid    bool          `json:"valid"`
	Problems []problemJSON `json:"problems"`
}

// viewCheck says whether a saved view or a shared address still fits the table
// registry of this version: every column, operator, sort, page size and search
// token it names. It reads the registry only, never the snapshot, so its answer
// cannot depend on what the caller may read.
func viewCheck(w http.ResponseWriter, r *http.Request) {
	if len(r.URL.RawQuery) > tables.MaxQueryString {
		writeError(w, http.StatusBadRequest, "the query string is longer than 8 KiB")
		return
	}
	v := r.URL.Query()
	id := v.Get("table")
	if id == "" || len(id) > maxTableIDLen {
		writeError(w, http.StatusBadRequest, "table must name a table, at most 64 characters")
		return
	}
	v.Del("table")
	out := viewCheckJSON{Table: id, Problems: []problemJSON{}}
	for _, p := range tables.CheckView(id, v) {
		out.Problems = append(out.Problems, problemJSON{Field: p.Field, Message: p.Message})
	}
	out.Valid = len(out.Problems) == 0
	writeJSON(w, out)
}
