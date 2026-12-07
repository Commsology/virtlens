package httpapi

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/neil1taylor/virtlens/internal/tables"
)

// DefaultSearchesPerMinute is how many searches one session may make in a
// minute. The search box asks as the person types, once they pause.
const DefaultSearchesPerMinute = 120

type searchHitJSON struct {
	Column string `json:"column"`
	Label  string `json:"label"`
	Value  string `json:"value"`
	Rows   int    `json:"rows"`
	Href   string `json:"href"`
	VM     string `json:"vm,omitempty"`
}

type searchGroupJSON struct {
	Table string          `json:"table"`
	Title string          `json:"title"`
	Total int             `json:"total"`
	Hits  []searchHitJSON `json:"hits"`
}

type searchJSON struct {
	Total     int               `json:"total"`
	Truncated bool              `json:"truncated"`
	Groups    []searchGroupJSON `json:"groups"`
}

// search serves the global search over the snapshot the caller may read, so a
// limited user finds only what is in their own namespaces. Each session (the one
// demo user, in demo mode) may search a limited number of times a minute.
func search(src source, failed func(http.ResponseWriter, *http.Request, error), limit *limiter) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := strings.TrimSpace(r.URL.Query().Get("q"))
		switch n := utf8.RuneCountInString(q); {
		case n < tables.MinSearchLength:
			writeError(w, http.StatusBadRequest, "Type at least 2 characters to search.")
			return
		case n > tables.MaxSearchLength:
			writeError(w, http.StatusBadRequest, "That search is too long. Use at most 128 characters.")
			return
		}
		key := "demo"
		if sess := sessionIn(r); sess != nil {
			key = sess.ID
		}
		if !limit.allow(key) {
			w.Header().Set("Retry-After", "60")
			writeError(w, http.StatusTooManyRequests, "Too many searches. Wait a minute and try again.")
			return
		}
		snap, err := src(r)
		if err != nil {
			failed(w, r, err)
			return
		}
		res := tables.Search(snap, q)
		out := searchJSON{Total: res.Total, Truncated: res.Truncated, Groups: make([]searchGroupJSON, len(res.Groups))}
		for i, g := range res.Groups {
			gj := searchGroupJSON{Table: g.Table, Title: g.Title, Total: g.Total, Hits: make([]searchHitJSON, len(g.Hits))}
			for j, h := range g.Hits {
				gj.Hits[j] = searchHitJSON{Column: h.Column, Label: h.Label, Value: h.Value, Rows: h.Rows, Href: h.Href, VM: h.VM}
			}
			out.Groups[i] = gj
		}
		writeJSON(w, out)
	}
}
