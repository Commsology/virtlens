// Package fakeloki is a fake LokiStack gateway for tests. It answers the audit
// tenant's query_range with the lines it was given, records every request (method,
// path, query, token), and can refuse or fail on demand. It does not run LogQL:
// it returns every line it holds, so a test shows what VirtLens does with
// lines the query would have left out, and reads the recorded query to check
// what was asked.
package fakeloki

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Request is one call the fake received.
type Request struct {
	Method, Path  string
	Query         string
	Limit         string
	Start, End    string
	Authorization string
}

// Server is the fake.
type Server struct {
	*httptest.Server

	mu       sync.Mutex
	requests []Request
	lines    []string
	allowed  map[string]bool
	status   int
}

// New starts a fake holding no lines that accepts every bearer token.
func New() *Server {
	s := &Server{}
	s.Server = httptest.NewServer(http.HandlerFunc(s.serve))
	return s
}

// NewTLS is New served over https, with a certificate signed by no authority the system trusts: a client verifies it only
// when given Certificate() as an authority.
func NewTLS() *Server {
	s := &Server{}
	s.Server = httptest.NewTLSServer(http.HandlerFunc(s.serve))
	return s
}

// SetLines sets the audit lines the fake holds, newest first, as Loki's streams
// return them for a query.
func (s *Server) SetLines(lines ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lines = lines
}

// AllowOnly makes the gateway refuse every token but these with HTTP 403, as it
// does for a user with no right to read the audit tenant.
func (s *Server) AllowOnly(tokens ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.allowed = map[string]bool{}
	for _, t := range tokens {
		s.allowed["Bearer "+t] = true
	}
}

// FailWith makes every answer this HTTP status; 0 turns it off.
func (s *Server) FailWith(code int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status = code
}

// Requests returns what the fake has been asked, in order of arrival.
func (s *Server) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Request(nil), s.requests...)
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	req := Request{Method: r.Method, Path: r.URL.Path, Query: q.Get("query"), Limit: q.Get("limit"), Start: q.Get("start"), End: q.Get("end"),
		Authorization: r.Header.Get("Authorization")}
	s.mu.Lock()
	s.requests = append(s.requests, req)
	lines, allowed, status := s.lines, s.allowed, s.status
	s.mu.Unlock()
	if r.Method != http.MethodGet {
		http.Error(w, "only GET", http.StatusMethodNotAllowed)
		return
	}
	if !strings.HasSuffix(r.URL.Path, "/api/logs/v1/audit/loki/api/v1/query_range") {
		http.NotFound(w, r)
		return
	}
	switch {
	case status != 0:
		http.Error(w, "forced", status)
		return
	case !strings.HasPrefix(req.Authorization, "Bearer "):
		http.Error(w, "no token", http.StatusUnauthorized)
		return
	case allowed != nil && !allowed[req.Authorization]:
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if n, err := strconv.Atoi(req.Limit); err == nil && n < len(lines) {
		lines = lines[:n]
	}
	values := make([][2]string, len(lines))
	for i, l := range lines {
		values[i] = [2]string{strconv.FormatInt(time.Now().UnixNano(), 10), l}
	}
	w.Header().Set("Content-Type", "application/json")
	result := []any{}
	if len(values) > 0 {
		result = append(result, map[string]any{"stream": map[string]string{"log_type": "audit"}, "values": values})
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": map[string]any{"resultType": "streams", "result": result}})
}
