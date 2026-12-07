package httpapi_test

import (
	"encoding/json"
	"flag"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/httpapi"
)

const (
	budgetVMs    = 2000
	budgetTable  = 2 * time.Second
	budgetMemory = 1 << 30
)

// A budget test runs only when asked for by name: go test -run Budget.
func budgetOnly(t *testing.T) {
	t.Helper()
	if run := flag.Lookup("test.run"); run == nil || !strings.Contains(run.Value.String(), "Budget") {
		t.Skip("budget test: run with go test -run Budget")
	}
}

// TestBudgetEveryTableOf2000VMsAnswersInUnderTwoSecondsAndTheProcessStaysUnderOneGiB asks the API for
// every registered table, as a page of 500 rows and as the whole CSV, on a generated 2 000-VM estate.
func TestBudgetEveryTableOf2000VMsAnswersInUnderTwoSecondsAndTheProcessStaysUnderOneGiB(t *testing.T) {
	budgetOnly(t)
	snap := demo.BundleWithVMs(demo.DefaultSeed, budgetVMs).Snapshot()
	if got := len(snap.VMs()); got != budgetVMs {
		t.Fatalf("the estate has %d VMs, want %d", got, budgetVMs)
	}
	h := httpapi.New(httpapi.Config{Static: fstest.MapFS{"index.html": {Data: []byte("x")}}, Cluster: demo.Cluster(), Snapshot: snap})
	get := func(path string) (*httptest.ResponseRecorder, time.Duration) {
		start := time.Now()
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec, time.Since(start)
	}

	list, _ := get("/api/v1/tables")
	var listed struct {
		Tables []struct{ ID string } `json:"tables"`
	}
	if err := json.Unmarshal(list.Body.Bytes(), &listed); err != nil || len(listed.Tables) == 0 {
		t.Fatalf("no tables listed: %v %s", err, list.Body)
	}
	for _, tbl := range listed.Tables {
		for _, path := range []string{"/api/v1/tables/" + tbl.ID + "?pageSize=500", "/api/v1/tables/" + tbl.ID + ".csv"} {
			rec, took := get(path)
			if rec.Code != 200 {
				t.Errorf("%s: status %d: %s", path, rec.Code, rec.Body)
				continue
			}
			t.Logf("%-45s %8v %9d bytes", path, took.Round(time.Millisecond), rec.Body.Len())
			if took > budgetTable {
				t.Errorf("%s took %v, the budget is %v", path, took, budgetTable)
			}
		}
	}

	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	t.Logf("memory obtained from the system: %d MiB (heap in use %d MiB)", m.Sys>>20, m.HeapInuse>>20)
	if m.Sys > budgetMemory {
		t.Errorf("the process obtained %d MiB from the system, the budget is 1 GiB", m.Sys>>20)
	}
}
