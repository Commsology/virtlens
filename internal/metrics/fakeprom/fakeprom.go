// Package fakeprom is a fake Prometheus for tests. It replays recorded answers
// (the prometheus/<query-id>.json of a fixture bundle) to the queries VirtLens
// builds, records every request, and can behave as the namespace-limited port
// of the Thanos querier.
package fakeprom

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/neil1taylor/virtlens/internal/metrics"
)

// Options say which port the fake stands in for.
type Options struct {
	// Tenancy makes it the namespace port (9092): a query without a namespace is
	// refused, and only series of that namespace come back, as the real port
	// enforces.
	Tenancy bool
	// Delay holds every answer back by this long.
	Delay time.Duration
	// TLS serves https with a certificate Client trusts.
	TLS bool
}

// Request is one query the fake received.
type Request struct {
	Method, Path  string
	PromQL        string
	Namespace     string // the namespace parameter, "" when none
	Authorization string
}

// Server is the fake.
type Server struct {
	*httptest.Server
	opts    Options
	answers map[string]json.RawMessage

	mu       sync.Mutex
	requests []Request
	history  history
}

// history is what the fake answers to range queries and to the availability
// queries of a VM page.
type history struct {
	ranges     map[string]func(time.Time) float64
	share      float64
	earliest   time.Time
	noHistory  bool
	failAvail  bool
	failEarly  bool
	configured bool
}

// SetRange makes the range query with the given id (see metrics.RangeQuery)
// answer one series whose value at each step is f of the step's time. A query
// with none set answers with no series.
func (s *Server) SetRange(id string, f func(time.Time) float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.history.ranges == nil {
		s.history.ranges = map[string]func(time.Time) float64{}
	}
	s.history.ranges[id] = f
}

// SetAvailability sets the answer to the availability query, between 0 and 1.
func (s *Server) SetAvailability(share float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.history.share, s.history.configured = share, true
}

// SetEarliest sets the time of the earliest sample the fake holds. The default
// is a year ago, as if retention were long.
func (s *Server) SetEarliest(t time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.history.earliest = t
}

// SetNoHistory makes the availability queries answer with no series, as a
// Prometheus that holds no kubevirt_vmi_info does.
func (s *Server) SetNoHistory() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.history.noHistory = true
}

// FailAvailability makes the availability query answer with an error.
func (s *Server) FailAvailability() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.history.failAvail = true
}

// FailEarliest makes the earliest-sample query answer with an error.
func (s *Server) FailEarliest() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.history.failEarly = true
}

// New starts a fake that answers from the recorded responses by query id. A
// query with no recorded answer gets an answer with no series, as a real
// Prometheus does for a metric it does not have.
func New(answers map[string]json.RawMessage, o Options) *Server {
	s := &Server{opts: o, answers: answers}
	if o.TLS {
		s.Server = httptest.NewTLSServer(http.HandlerFunc(s.serve))
	} else {
		s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	}
	return s
}

// Requests returns what the fake has been asked, in order of arrival.
func (s *Server) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Request(nil), s.requests...)
}

// Vector builds an instant-query answer from rows. Each row is label name and
// value pairs followed by the sample value: {"namespace","a","name","vm","0.5"}.
func Vector(rows ...[]string) json.RawMessage {
	result := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		labels := map[string]string{}
		for i := 0; i+1 < len(r)-1; i += 2 {
			labels[r[i]] = r[i+1]
		}
		result = append(result, map[string]any{"metric": labels, "value": []any{1700000000, r[len(r)-1]}})
	}
	b, _ := json.Marshal(map[string]any{"status": "success", "data": map[string]any{"resultType": "vector", "result": result}})
	return b
}

func fail(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "error", "errorType": "bad_data", "error": msg})
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	req := Request{Method: r.Method, Path: r.URL.Path, PromQL: r.Form.Get("query"), Namespace: r.Form.Get("namespace"), Authorization: r.Header.Get("Authorization")}
	s.mu.Lock()
	s.requests = append(s.requests, req)
	s.mu.Unlock()
	if r.URL.Path != "/api/v1/query" && r.URL.Path != "/api/v1/query_range" {
		fail(w, http.StatusNotFound, "not found")
		return
	}
	if !strings.HasPrefix(req.Authorization, "Bearer ") {
		fail(w, http.StatusUnauthorized, "no token")
		return
	}
	if s.opts.Tenancy && req.Namespace == "" {
		fail(w, http.StatusForbidden, "the namespace port needs a namespace")
		return
	}
	if r.URL.Path == "/api/v1/query_range" {
		s.serveRange(w, r, req)
		return
	}
	if s.serveHistory(w, req) {
		return
	}
	sel, err := metrics.NewSelector(req.Namespace)
	if err != nil {
		fail(w, http.StatusBadRequest, "bad namespace")
		return
	}
	queries := metrics.Templates(sel)
	for days := 1; days <= metrics.MaxWindowDays; days++ {
		win, _ := metrics.NewWindow(days)
		queries = append(queries, metrics.UsageTemplates(sel, win)...)
	}
	for _, q := range queries {
		if q.PromQL != req.PromQL {
			continue
		}
		time.Sleep(s.opts.Delay)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(s.answerFor(q.ID, req.Namespace))
		return
	}
	fail(w, http.StatusBadRequest, fmt.Sprintf("unknown query %q", req.PromQL))
}

func (s *Server) answerFor(id, namespace string) []byte {
	raw, ok := s.answers[id]
	if !ok {
		return Vector()
	}
	if namespace == "" {
		return raw
	}
	type item struct {
		Metric map[string]string `json:"metric"`
		Value  []any             `json:"value"`
	}
	var a struct {
		Status string `json:"status"`
		Data   struct {
			ResultType string `json:"resultType"`
			Result     []item `json:"result"`
		} `json:"data"`
	}
	if json.Unmarshal(raw, &a) != nil {
		return raw
	}
	kept := []item{}
	for _, x := range a.Data.Result {
		if x.Metric["namespace"] == namespace {
			kept = append(kept, x)
		}
	}
	a.Data.Result = kept
	b, _ := json.Marshal(a)
	return b
}

var (
	vmMatchers   = regexp.MustCompile(`namespace="([^"]*)",name="([^"]*)"`)
	availQuery   = regexp.MustCompile(`^avg_over_time\(\(max\(kubevirt_vmi_info\{namespace="([^"]*)",name="([^"]*)",phase="running"\}\) or vector\(0\)\)\[(\d+)m:5m\]\)$`)
	earlierQuery = regexp.MustCompile(`^min_over_time\(timestamp\(max\(kubevirt_vmi_info\{namespace="([^"]*)"\}\)\)\[(\d+)m:5m\]\)$`)
)

// serveHistory answers the availability and earliest-sample queries when that
// is what the query is.
func (s *Server) serveHistory(w http.ResponseWriter, req Request) bool {
	s.mu.Lock()
	h := s.history
	s.mu.Unlock()
	vector := func(v float64) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(Vector([]string{strconv.FormatFloat(v, 'f', -1, 64)}))
	}
	if m := availQuery.FindStringSubmatch(req.PromQL); m != nil {
		if !s.historyQueryIsExact(req, m[1], m[2], m[3]) {
			fail(w, http.StatusBadRequest, fmt.Sprintf("unknown query %q", req.PromQL))
			return true
		}
		if h.failAvail {
			fail(w, http.StatusServiceUnavailable, "the query failed")
			return true
		}
		if h.noHistory {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(Vector())
			return true
		}
		share := h.share
		if !h.configured {
			share = 1
		}
		vector(share)
		return true
	}
	if m := earlierQuery.FindStringSubmatch(req.PromQL); m != nil {
		if _, err := metrics.NewVMSelector(m[1], "x"); err != nil || (req.Namespace != "" && req.Namespace != m[1]) {
			fail(w, http.StatusBadRequest, "bad namespace")
			return true
		}
		if h.failEarly {
			fail(w, http.StatusServiceUnavailable, "the query failed")
			return true
		}
		if h.noHistory {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(Vector())
			return true
		}
		e := h.earliest
		if e.IsZero() {
			e = time.Now().Add(-365 * 24 * time.Hour)
		}
		vector(float64(e.Unix()))
		return true
	}
	return false
}

// historyQueryIsExact checks the query is the template for that VM and window,
// not just something shaped like it.
func (s *Server) historyQueryIsExact(req Request, ns, name, minutes string) bool {
	n, err := strconv.Atoi(minutes)
	sel, err2 := metrics.NewVMSelector(ns, name)
	if err != nil || err2 != nil || (req.Namespace != "" && req.Namespace != ns) {
		return false
	}
	want, err := sel.AvailabilityQuery(time.Duration(n) * time.Minute)
	return err == nil && want == req.PromQL
}

func (s *Server) serveRange(w http.ResponseWriter, r *http.Request, req Request) {
	m := vmMatchers.FindStringSubmatch(req.PromQL)
	if m == nil {
		fail(w, http.StatusBadRequest, fmt.Sprintf("unknown query %q", req.PromQL))
		return
	}
	sel, err := metrics.NewVMSelector(m[1], m[2])
	if err != nil || (req.Namespace != "" && req.Namespace != m[1]) {
		fail(w, http.StatusBadRequest, "bad namespace")
		return
	}
	start, e1 := strconv.ParseInt(r.Form.Get("start"), 10, 64)
	end, e2 := strconv.ParseInt(r.Form.Get("end"), 10, 64)
	step, e3 := strconv.ParseInt(r.Form.Get("step"), 10, 64)
	if e1 != nil || e2 != nil || e3 != nil || step <= 0 || end < start {
		fail(w, http.StatusBadRequest, "bad range")
		return
	}
	for _, q := range sel.RangeTemplates() {
		if q.PromQL != req.PromQL {
			continue
		}
		s.mu.Lock()
		f := s.history.ranges[q.ID]
		s.mu.Unlock()
		values := [][]any{}
		if f != nil {
			for t := start; t <= end; t += step {
				values = append(values, []any{t, strconv.FormatFloat(f(time.Unix(t, 0)), 'f', -1, 64)})
			}
		}
		result := []map[string]any{}
		if len(values) > 0 {
			result = append(result, map[string]any{"metric": map[string]string{}, "values": values})
		}
		b, _ := json.Marshal(map[string]any{"status": "success", "data": map[string]any{"resultType": "matrix", "result": result}})
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(b)
		return
	}
	fail(w, http.StatusBadRequest, fmt.Sprintf("unknown query %q", req.PromQL))
}
