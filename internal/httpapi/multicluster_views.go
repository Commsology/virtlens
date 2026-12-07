package httpapi

import (
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/neil1taylor/virtlens/internal/reports"
)

// Routes of the views that put the clusters side by side. They exist only on a
// server of several clusters, take no cluster=, and always cover every cluster the
// caller is signed in to (401 when they are signed in to none).
const (
	acrossHealthPath = "GET /api/v1/clusters/health"
	acrossReportPath = "GET /api/v1/clusters/reports/{id}"
)

// registerAcross adds the side-by-side routes to a server of several clusters.
func (a *authn) registerAcross(rt *router) {
	if !a.isMulti() {
		return
	}
	all := a.allReader()
	rt.Handle(acrossHealthPath, a.guardAcross(a.inventoryReady(healthAcross(all))))
	rt.Handle(acrossReportPath, a.guardAcross(a.inventoryReady(reportAcross(all))))
}

// coverage is the sentence that says which clusters a view of several covers: how
// many answered, and each one that did not, with the reason in a few words.
func coverage(reads []clusterRead) (answered, notAnswered int, covers string) {
	var left []string
	for _, c := range reads {
		if c.ok() {
			answered++
			continue
		}
		notAnswered++
		left = append(left, c.name+" ("+strings.ToLower(stateLabel(c.state))+")")
	}
	word := "clusters"
	if len(reads) == 1 {
		word = "cluster"
	}
	covers = fmt.Sprintf("Covers %d of %d %s.", answered, len(reads), word)
	if len(left) > 0 {
		covers += " Not covered: " + strings.Join(left, ", ") + "."
	}
	return answered, notAnswered, covers
}

// clusterHealthJSON is one cluster's part of the health answer. Health is the
// findings of that cluster alone, read with the user's own session on it, and null
// (never an empty result) when the cluster did not answer.
type clusterHealthJSON struct {
	Name    string      `json:"name"`
	State   string      `json:"state"`
	Message string      `json:"message,omitempty"`
	Health  *healthJSON `json:"health"`
}

// healthAcrossJSON is the health of several clusters side by side. Counts and
// Findings add up only the clusters that answered, and are null when none did.
type healthAcrossJSON struct {
	Clusters      []clusterHealthJSON `json:"clusters"`
	Answered      int                 `json:"answered"`
	ClustersTotal int                 `json:"clustersTotal"`
	NotAnswered   int                 `json:"notAnswered"`
	Counts        map[string]int      `json:"counts"`
	Findings      *int                `json:"findings"`
	// NoticeCount is how many things the checks could not tell on the clusters that
	// answered (the length of each cluster's notices), so a sum of findings can be
	// read as "from the checks that could run". Null when none answered.
	NoticeCount *int   `json:"noticeCount"`
	Covers      string `json:"covers"`
}

// healthAcross answers the health of every cluster the user is signed in to. Each
// cluster's findings come from that cluster's own snapshot, so they are the findings
// of the objects that user may read there; they are never merged into one list, and
// the sums say which clusters they cover. The filters severity, kind and ns apply to
// each cluster as they do to one.
func healthAcross(all allReader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if why := healthFilterError(q); why != "" {
			writeError(w, http.StatusBadRequest, why)
			return
		}
		writeJSON(w, buildHealthAcross(q, all(r, readPlain)))
	}
}

func buildHealthAcross(q url.Values, reads []clusterRead) healthAcrossJSON {
	out := healthAcrossJSON{Clusters: []clusterHealthJSON{}, ClustersTotal: len(reads)}
	out.Answered, out.NotAnswered, out.Covers = coverage(reads)
	var counts map[string]int
	findings, notices := 0, 0
	for _, c := range reads {
		entry := clusterHealthJSON{Name: c.name, State: c.state, Message: c.message}
		if c.ok() {
			h := healthOf(c.snap, q)
			entry.Health = &h
			if counts == nil {
				counts = map[string]int{"error": 0, "warning": 0, "info": 0}
			}
			for k, n := range h.Counts {
				counts[k] += n
			}
			findings += h.Total
			notices += len(h.Notices)
		}
		out.Clusters = append(out.Clusters, entry)
	}
	if counts != nil {
		out.Counts, out.Findings, out.NoticeCount = counts, &findings, &notices
	}
	return out
}

// clusterReportJSON is one cluster's report: null, with the state and reason, when
// the cluster did not answer.
type clusterReportJSON struct {
	Name    string          `json:"name"`
	State   string          `json:"state"`
	Message string          `json:"message,omitempty"`
	Report  *reports.Report `json:"report"`
}

// reportAcrossJSON is one report of several clusters side by side. It holds no sum:
// the cards of a report are not all counts (a largest, a share, a time), so adding
// them across clusters would make numbers that mean nothing.
type reportAcrossJSON struct {
	ID            string              `json:"id"`
	Title         string              `json:"title"`
	Clusters      []clusterReportJSON `json:"clusters"`
	Answered      int                 `json:"answered"`
	ClustersTotal int                 `json:"clustersTotal"`
	NotAnswered   int                 `json:"notAnswered"`
	Covers        string              `json:"covers"`
}

// reportAcross answers one report for every cluster the user is signed in to, each
// built from that cluster's own snapshot with the same rates.
func reportAcross(all allReader) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if !slices.ContainsFunc(reports.Index(), func(e reports.IndexEntry) bool { return e.ID == id }) {
			writeError(w, http.StatusNotFound, "unknown report "+`"`+shorten(id)+`"`)
			return
		}
		rates, why := ratesOf(r)
		if why != "" {
			writeError(w, http.StatusBadRequest, why)
			return
		}
		kind := readPlain
		if id == reports.Rightsize {
			kind = readWithUsage
		}
		writeJSON(w, buildReportAcross(id, rates, all(r, kind)))
	}
}

func buildReportAcross(id string, rates reports.Rates, reads []clusterRead) reportAcrossJSON {
	out := reportAcrossJSON{ID: id, Clusters: []clusterReportJSON{}, ClustersTotal: len(reads)}
	for _, e := range reports.Index() {
		if e.ID == id {
			out.Title = e.Title
		}
	}
	out.Answered, out.NotAnswered, out.Covers = coverage(reads)
	for _, c := range reads {
		entry := clusterReportJSON{Name: c.name, State: c.state, Message: c.message}
		if c.ok() {
			rep, _ := reports.Build(c.snap, id, rates)
			entry.Report = &rep
		}
		out.Clusters = append(out.Clusters, entry)
	}
	return out
}
