package httpapi_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/httpapi"
)

// deadlineWriter records the write deadlines a handler sets through http.ResponseController.
type deadlineWriter struct {
	http.ResponseWriter
	set []time.Time
}

func (d *deadlineWriter) SetWriteDeadline(t time.Time) error { d.set = append(d.set, t); return nil }

// The server gives every response a short write time. A download or an answer that can be slow to build or to
// take (a workbook, a report, a CSV file, an upload's report, an MCP call) is given a longer one by the handler.
func TestDownloadsAndUploadsGetALongWriteTimeAndOtherRoutesKeepTheServers(t *testing.T) {
	h := httpapi.New(httpapi.Config{Static: fstest.MapFS{"index.html": {Data: []byte("x")}}, Cluster: demo.Cluster(), Snapshot: demo.Snapshot()})
	for _, c := range []struct {
		method, path string
		long         bool
	}{
		{"GET", "/api/v1/export.xlsx", true},
		{"GET", "/api/v1/export?format=html", true},
		{"GET", "/api/v1/tables/vms.csv", true},
		{"GET", "/api/v1/migration-check", true},
		{"GET", "/api/v1/workbook-diff", true},
		{"POST", "/mcp", true},
		{"GET", "/api/v1/tables/vms", false},
		{"GET", "/api/v1/session", false},
		{"GET", "/api/v1/dashboard", false},
		{"GET", "/", false},
	} {
		w := &deadlineWriter{ResponseWriter: httptest.NewRecorder()}
		req := httptest.NewRequest(c.method, c.path, strings.NewReader("{}"))
		req.Host = "localhost"
		req.Header.Set("Content-Type", "application/json")
		h.ServeHTTP(w, req)
		var longest time.Duration
		for _, d := range w.set {
			longest = max(longest, time.Until(d))
		}
		if c.long && longest < 5*time.Minute {
			t.Errorf("%s %s: longest write deadline set is %v, want at least 5 minutes", c.method, c.path, longest)
		}
		if !c.long && len(w.set) > 0 {
			t.Errorf("%s %s sets its own write deadline (%v); it should keep the server's", c.method, c.path, w.set)
		}
	}
}
