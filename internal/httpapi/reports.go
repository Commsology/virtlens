package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/neil1taylor/virtlens/internal/reports"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// reportAware is the source for the tables endpoint: the right-sizing table
// reads the usage over days, which is started in the background and never awaited,
// the Guest file systems table reads the guest agents, also started in the background
// and never awaited, and every other table, licence and showback included, reads the
// snapshot alone, so only right-sizing costs Prometheus a usage query and only the
// Guest file systems table costs the cluster a read of every guest agent.
func reportAware(plain, withUsage, withGuest source) source {
	return func(r *http.Request) (*snapshot.Snapshot, error) {
		switch kindOfTable(strings.TrimSuffix(r.PathValue("id"), ".csv")) {
		case readWithUsage:
			return withUsage(r)
		case readWithGuest:
			return withGuest(r)
		}
		return plain(r)
	}
}

// readKind says which of a snapshot's attachments a table needs.
type readKind int

const (
	readPlain readKind = iota
	readWithUsage
	readWithGuest
)

func kindOfTable(id string) readKind {
	switch id {
	case reports.Rightsize:
		return readWithUsage
	case "partitions":
		return readWithGuest
	}
	return readPlain
}

// listReports serves the reports there are, so a client that cannot name them (the
// console plugin) can offer each one. It reads no cluster data, so it is the same for
// every signed-in user.
func listReports(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, struct {
		Reports []reports.IndexEntry `json:"reports"`
	}{reports.Index()})
}

// reportOf serves a report: its summary, thresholds and notes, computed from the
// snapshot the caller may read. The rows are the report's table, read through the
// tables endpoint.
func reportOf(plain, withUsage source, failed func(http.ResponseWriter, *http.Request, error)) http.HandlerFunc {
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
		src := plain
		if id == reports.Rightsize {
			src = withUsage
		}
		snap, err := src(r)
		if err != nil {
			failed(w, r, err)
			return
		}
		rep, _ := reports.Build(snap, id, rates)
		writeJSON(w, rep)
	}
}

func shorten(s string) string {
	if len(s) > 40 {
		return s[:40]
	}
	return s
}

// ratesHeader carries the showback rates: a JSON object of strings (currency, vcpu,
// memory, storage), escaped as a URL path segment so a currency symbol fits. They
// are not read from the address, which reaches proxy logs and browser history.
const ratesHeader = "X-VirtLens-Rates"

// maxRatesHeader keeps the header small: four short values need far less.
const maxRatesHeader = 512

// ratesOf reads the showback rates a request carries. A value that is not a plain
// non-negative number, or a currency that is not a short label, is refused with a
// sentence that does not repeat it.
func ratesOf(r *http.Request) (reports.Rates, string) {
	var rates reports.Rates
	q := r.URL.Query()
	for _, key := range []string{"currency", "vcpu", "memory", "storage"} {
		if q.Has(key) {
			return rates, "Showback rates are not read from the address. Send them in the " + ratesHeader + " header."
		}
	}
	raw := r.Header.Get(ratesHeader)
	if raw == "" {
		return rates, ""
	}
	if len(raw) > maxRatesHeader {
		return rates, "The " + ratesHeader + " header is too long."
	}
	text, err := url.PathUnescape(raw)
	if err != nil {
		return rates, "The " + ratesHeader + " header is not escaped text."
	}
	given, err := parseRates(text)
	if err != nil {
		return rates, "The " + ratesHeader + " header is not a JSON object of currency, vcpu, memory and storage, each given once."
	}
	rates.Currency = given["currency"]
	for key, dst := range map[string]**float64{"vcpu": &rates.VCPUMonth, "memory": &rates.MemoryGiBMonth, "storage": &rates.StorageGiBMonth} {
		v, ok := given[key]
		if !ok || v == "" {
			continue
		}
		n, err := strconv.ParseFloat(v, 64)
		if err != nil {
			return rates, "The " + key + " rate is not a number."
		}
		*dst = &n
	}
	if err := rates.Validate(); err != nil {
		return rates, "The rates cannot be used: " + err.Error() + "."
	}
	return rates, ""
}

// parseRates reads one JSON object of string values with only the four known keys,
// each at most once.
func parseRates(text string) (map[string]string, error) {
	dec := json.NewDecoder(strings.NewReader(text))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil, errors.New("not an object")
	}
	out := map[string]string{}
	for dec.More() {
		k, err := dec.Token()
		key, isKey := k.(string)
		if err != nil || !isKey {
			return nil, errors.New("bad key")
		}
		switch key {
		case "currency", "vcpu", "memory", "storage":
		default:
			return nil, errors.New("unknown key")
		}
		if _, dup := out[key]; dup {
			return nil, errors.New("repeated key")
		}
		var v string
		if err := dec.Decode(&v); err != nil {
			return nil, err
		}
		out[key] = v
	}
	if t, err := dec.Token(); err != nil || t != json.Delim('}') {
		return nil, errors.New("not closed")
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("trailing text")
	}
	return out, nil
}
