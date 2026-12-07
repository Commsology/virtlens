package httpapi_test

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/httpapi"
)

// The page re-reads on the status's interval. Demo data never changes, but the
// page should still behave as it does against a cluster, so a person (and the
// end-to-end test) can see auto-refresh keep their place.
func TestDemoStatusTellsThePageToReadAgainEverySixtySeconds(t *testing.T) {
	h := httpapi.New(httpapi.Config{Static: fstest.MapFS{"index.html": {Data: []byte("x")}}, Cluster: demo.Cluster(), Snapshot: demo.Snapshot()})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/status", nil))
	var st map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &st)
	if st["refreshIntervalSeconds"] != float64(60) || st["refreshable"] != false {
		t.Fatalf("%v", st)
	}
}

func TestDemoStatusReportsTheUpdateCheckOffByDefault(t *testing.T) {
	h := httpapi.New(httpapi.Config{Static: fstest.MapFS{"index.html": {Data: []byte("x")}}, Cluster: demo.Cluster(), Snapshot: demo.Snapshot()})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/status", nil))
	var st map[string]map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &st)
	if st["update"]["state"] != "off" || st["update"]["enabled"] != false {
		t.Fatalf("%v", st["update"])
	}
}
