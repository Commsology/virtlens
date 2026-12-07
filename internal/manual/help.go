package manual

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
)

// HelpEntry is where a Help link goes: the address of a manual page, relative to the program's own address, and
// the page's title for the link's accessible name.
type HelpEntry struct {
	Path  string `json:"path"`
	Title string `json:"title"`
}

// Help is what the web interface and the console plugin read to link each of their pages to its manual page, so
// that neither holds a copy of the list. A page with no manual page is given the contents of the manual: a Help
// link that goes nowhere is worse than none, and the contents is where a reader can look for the page.
type Help struct {
	Contents    HelpEntry            `json:"contents"`
	Tables      map[string]HelpEntry `json:"tables"`
	Reports     map[string]HelpEntry `json:"reports"`
	Pages       map[string]HelpEntry `json:"pages"`
	PluginPages map[string]HelpEntry `json:"pluginPages"`
	body        []byte
}

// slugsFile is the part of docs/manual/reference/slugs.json that Help reads.
type slugsFile struct {
	Tables      map[string]string  `json:"tables"`
	Reports     map[string]string  `json:"reports"`
	WebPages    map[string]slugRef `json:"webPages"`
	PluginPages map[string]slugRef `json:"pluginPages"`
	// The rest of the file is for other readers; it is named here so that a misspelt field above is still refused.
	HealthChecks json.RawMessage `json:"healthChecks"`
	CommandLine  json.RawMessage `json:"commandLine"`
	API          json.RawMessage `json:"api"`
}

// slugRef is a manual page, or null with the reason there is none.
type slugRef struct {
	Page   *string `json:"page"`
	Reason string  `json:"reason"`
}

// Help reads slugs.json against the loaded manual. It fails when a name is not a page of the manual, so a Help
// link cannot go to a page that does not exist, and when a page has neither a manual page nor a reason.
func (m *Manual) Help(slugs []byte) (*Help, error) {
	var f slugsFile
	dec := json.NewDecoder(bytes.NewReader(slugs))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("slugs.json: %w", err)
	}
	h := &Help{Contents: HelpEntry{Path: "/docs/", Title: "Manual contents"}}
	entry := func(what, id, slug string) (HelpEntry, error) {
		p, ok := m.bySlug[slug]
		if !ok || strings.ContainsAny(slug, "/#") {
			return HelpEntry{}, fmt.Errorf("slugs.json: %s %s names %q, which is not a page of the manual", what, id, slug)
		}
		return HelpEntry{Path: "/docs/" + slug, Title: p.Title}, nil
	}
	plain := func(what string, in map[string]string) (map[string]HelpEntry, error) {
		out := map[string]HelpEntry{}
		for _, id := range sortedKeys(in) {
			e, err := entry(what, id, in[id])
			if err != nil {
				return nil, err
			}
			out[id] = e
		}
		return out, nil
	}
	refs := func(what string, in map[string]slugRef) (map[string]HelpEntry, error) {
		out := map[string]HelpEntry{}
		for _, id := range sortedKeys(in) {
			r := in[id]
			switch {
			case r.Page != nil:
				e, err := entry(what, id, *r.Page)
				if err != nil {
					return nil, err
				}
				out[id] = e
			case r.Reason == "":
				return nil, fmt.Errorf("slugs.json: %s %s has neither a manual page nor a reason", what, id)
			default:
				out[id] = h.Contents
			}
		}
		return out, nil
	}
	var err error
	if h.Tables, err = plain("the table", f.Tables); err != nil {
		return nil, err
	}
	if h.Reports, err = plain("the report", f.Reports); err != nil {
		return nil, err
	}
	if h.Pages, err = refs("the web page", f.WebPages); err != nil {
		return nil, err
	}
	if h.PluginPages, err = refs("the plugin page", f.PluginPages); err != nil {
		return nil, err
	}
	if h.body, err = json.Marshal(h); err != nil {
		return nil, err
	}
	return h, nil
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// Handler answers a read of the help map. It holds no cluster data and is the same for everyone, so it needs no
// sign-in: the sign-in page has a Help link too.
func (h *Help) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(h.body)
	})
}
