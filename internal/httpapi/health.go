package httpapi

import (
	"net/http"
	"net/url"
	"slices"
	"sort"

	"github.com/neil1taylor/virtlens/internal/health"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

type refJSON struct {
	Kind      string `json:"kind"`
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
}

type linkJSON struct {
	Table   string   `json:"table"`
	Filters []string `json:"filters"`
}

type findingJSON struct {
	ID         string    `json:"id"`
	Check      string    `json:"check"`
	Severity   string    `json:"severity"`
	Kind       string    `json:"kind"`
	Namespace  *string   `json:"namespace"`
	Object     *string   `json:"object"`
	ObjectKind string    `json:"objectKind"`
	Related    []refJSON `json:"related"`
	Message    string    `json:"message"`
	Impact     string    `json:"impact"`
	Fix        string    `json:"fix"`
	DocURL     string    `json:"docUrl"`
	Link       *linkJSON `json:"link"`
}

type healthJSON struct {
	Counts     map[string]int `json:"counts"`
	Total      int            `json:"total"`
	Findings   []findingJSON  `json:"findings"`
	Notices    []string       `json:"notices"`
	Kinds      []string       `json:"kinds"`
	Namespaces []string       `json:"namespaces"`
}

var (
	healthSeverities = []string{"error", "warning", "info"}
	healthKinds      = []string{"vm", "node", "storage", "network", "snapshot", "platform"}
)

func ptr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// inNamespaces says the finding is about an object in one of the namespaces, or
// lists one among its related objects.
func inNamespaces(f health.Finding, want []string) bool {
	if len(want) == 0 {
		return true
	}
	if slices.Contains(want, f.Object.Namespace) {
		return true
	}
	for _, r := range f.Related {
		if slices.Contains(want, r.Namespace) {
			return true
		}
	}
	return false
}

// healthFilterError is the sentence refusing a severity or kind filter that is not
// one of the known values, or "" when the filters are fine.
func healthFilterError(q url.Values) string {
	for _, f := range []struct {
		name  string
		known []string
	}{{"severity", healthSeverities}, {"kind", healthKinds}} {
		for _, v := range q[f.name] {
			if !slices.Contains(f.known, v) {
				return "unknown " + f.name + ` "` + v + `"; use one of ` + join(f.known)
			}
		}
	}
	return ""
}

// healthOf is the findings one snapshot gives, with the filters severity, kind and
// ns (each may repeat; a value is one of them). The counts are of the findings that
// pass the kind and namespace filters, whatever their severity, so a severity card
// does not change when it is clicked.
func healthOf(snap *snapshot.Snapshot, q url.Values) healthJSON {
	res := tables.HealthOf(snap)
	out := healthJSON{Counts: map[string]int{"error": 0, "warning": 0, "info": 0}, Findings: []findingJSON{}, Notices: res.Notices, Kinds: []string{}, Namespaces: []string{}}
	if out.Notices == nil {
		out.Notices = []string{}
	}
	kinds, namespaces := map[string]bool{}, map[string]bool{}
	for _, f := range res.Findings {
		kinds[f.Kind] = true
		for _, ns := range append([]string{f.Object.Namespace}, relatedNamespaces(f)...) {
			if ns != "" {
				namespaces[ns] = true
			}
		}
		if len(q["kind"]) > 0 && !slices.Contains(q["kind"], f.Kind) || !inNamespaces(f, q["ns"]) {
			continue
		}
		out.Counts[string(f.Severity)]++
		if len(q["severity"]) > 0 && !slices.Contains(q["severity"], string(f.Severity)) {
			continue
		}
		out.Findings = append(out.Findings, findingOf(f))
	}
	out.Total = len(out.Findings)
	for k := range kinds {
		out.Kinds = append(out.Kinds, k)
	}
	for ns := range namespaces {
		out.Namespaces = append(out.Namespaces, ns)
	}
	sort.Strings(out.Kinds)
	sort.Strings(out.Namespaces)
	return out
}

// healthFindings serves the findings the caller's own snapshot gives.
func healthFindings(src source, failed func(http.ResponseWriter, *http.Request, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if why := healthFilterError(q); why != "" {
			writeError(w, http.StatusBadRequest, why)
			return
		}
		snap, err := src(r)
		if err != nil {
			failed(w, r, err)
			return
		}
		writeJSON(w, healthOf(snap, q))
	}
}

func relatedNamespaces(f health.Finding) []string {
	var out []string
	for _, r := range f.Related {
		out = append(out, r.Namespace)
	}
	return out
}

func join(s []string) string {
	out := ""
	for i, v := range s {
		if i > 0 {
			out += ", "
		}
		out += v
	}
	return out
}

func findingOf(f health.Finding) findingJSON {
	j := findingJSON{ID: f.ID(), Check: f.CheckID, Severity: string(f.Severity), Kind: f.Kind,
		Namespace: ptr(f.Object.Namespace), Object: ptr(f.Object.Name), ObjectKind: f.Object.Kind, Related: []refJSON{},
		Message: f.Message, Impact: f.Impact, Fix: f.Fix, DocURL: f.DocURL}
	for _, r := range f.Related {
		j.Related = append(j.Related, refJSON{Kind: r.Kind, Namespace: r.Namespace, Name: r.Name})
	}
	if t, ok := tables.LinkFor(f.Object.Kind); ok && f.Object.Name != "" {
		j.Link = &linkJSON{Table: t.Table, Filters: []string{"name:eq:" + f.Object.Name}}
		if t.Namespaced {
			j.Link.Filters = []string{"namespace:eq:" + f.Object.Namespace, "name:eq:" + f.Object.Name}
		}
	}
	return j
}
