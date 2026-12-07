package httpapi_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// The console plugin's tests read recorded answers of the demo API (console-plugin/src/testdata). A recording
// written by hand goes stale when the API changes, so these three are made here, from the demo handler (rows are the first five of each table):
//
//	UPDATE_GOLDEN=1 go test ./internal/httpapi -run TheConsolePluginsRecordedAnswers
//
// and the test fails when a file differs from what the demo gives now.
const pluginTestdata = "../../console-plugin/src/testdata"

func demoGet(t *testing.T, path string, headers map[string]string) json.RawMessage {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	demoHandler().ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("%s: %d %.200s", path, rec.Code, rec.Body.String())
	}
	return json.RawMessage(bytes.TrimSpace(rec.Body.Bytes()))
}

func recordedReports(t *testing.T) map[string]any {
	t.Helper()
	list := demoGet(t, "/api/v1/reports", nil)
	var entries struct {
		Reports []struct {
			ID string `json:"id"`
		} `json:"reports"`
	}
	if err := json.Unmarshal(list, &entries); err != nil {
		t.Fatal(err)
	}
	reports := map[string]json.RawMessage{}
	for _, e := range entries.Reports {
		reports[e.ID] = demoGet(t, "/api/v1/reports/"+e.ID, nil)
	}
	// What the page asks showback with once rates are entered.
	rates := url.PathEscape(`{"currency":"USD","vcpu":"10","memory":"2","storage":"0.1"}`)
	withRates := map[string]json.RawMessage{"showback": demoGet(t, "/api/v1/reports/showback", map[string]string{"X-VirtLens-Rates": rates})}
	return map[string]any{"list": list, "reports": reports, "withRates": withRates}
}

func TestTheConsolePluginsRecordedAnswersAreWhatTheDemoGivesNow(t *testing.T) {
	tables := demoGet(t, "/api/v1/tables", nil)
	var listed struct {
		Tables []struct {
			ID string `json:"id"`
		} `json:"tables"`
	}
	if err := json.Unmarshal(tables, &listed); err != nil {
		t.Fatal(err)
	}
	rows := map[string]json.RawMessage{}
	for _, tb := range listed.Tables {
		rows[tb.ID] = demoGet(t, "/api/v1/tables/"+tb.ID+"?pageSize=5", nil)
	}
	files := map[string]any{
		"reports-demo.json": recordedReports(t),
		"tables-demo.json":  tables,
		"rows-demo.json":    rows,
	}
	for name, want := range files {
		path := filepath.Join(pluginTestdata, name)
		var enc bytes.Buffer
		e := json.NewEncoder(&enc)
		e.SetEscapeHTML(false)
		if err := e.Encode(want); err != nil {
			t.Fatal(err)
		}
		wantBytes := bytes.TrimSpace(enc.Bytes())
		var pretty bytes.Buffer
		if err := json.Indent(&pretty, wantBytes, "", " "); err != nil {
			t.Fatal(err)
		}
		pretty.WriteByte('\n')
		if os.Getenv("UPDATE_GOLDEN") != "" {
			if err := os.WriteFile(path, pretty.Bytes(), 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var a, b any
		if err := json.Unmarshal(got, &a); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(wantBytes, &b); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(a, b) {
			t.Errorf("%s differs from the demo's answers; run UPDATE_GOLDEN=1 go test ./internal/httpapi -run TheConsolePluginsRecordedAnswers and review the diff", name)
		}
	}
}
