package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers/legacy"
)

type totalsBody struct {
	Total  int `json:"total"`
	Totals []struct {
		Key    string `json:"key"`
		Label  string `json:"label"`
		Groups []struct {
			Value       *string `json:"value"`
			Rows        int     `json:"rows"`
			Bytes       *int64  `json:"bytes"`
			UnknownSize int     `json:"unknownSize"`
			FreesBytes  *int64  `json:"freesBytes"`
		} `json:"groups"`
	} `json:"totals"`
}

func getTotals(t *testing.T, path string) (totalsBody, map[string]any) {
	t.Helper()
	rec := httptest.NewRecorder()
	nodesHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	if rec.Code != 200 {
		t.Fatalf("%s: status %d: %s", path, rec.Code, rec.Body)
	}
	var b totalsBody
	if err := json.Unmarshal(rec.Body.Bytes(), &b); err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &raw)
	return b, raw
}

func TestTheOrphanedContentsAnswerCarriesTotalsByClassDriverAndNamespace(t *testing.T) {
	b, _ := getTotals(t, "/api/v1/tables/snapshotContents")
	if len(b.Totals) != 3 || b.Totals[0].Key != "class" || b.Totals[1].Key != "driver" || b.Totals[2].Key != "sourceNamespace" {
		t.Fatalf("totals %+v", b.Totals)
	}
	rows := 0
	for _, g := range b.Totals[1].Groups {
		rows += g.Rows
	}
	orphans, _ := getTotals(t, "/api/v1/tables/snapshotContents?filter=status:eq:Orphan")
	if rows != orphans.Total || orphans.Total == 0 || orphans.Total >= b.Total {
		t.Errorf("the driver totals add up to %d rows, the table has %d orphans of %d contents: only orphans are counted", rows, orphans.Total, b.Total)
	}
	var unknown bool
	for _, g := range b.Totals[2].Groups {
		if g.Bytes == nil && g.UnknownSize > 0 {
			unknown = true
		}
	}
	if !unknown {
		t.Error("a namespace whose only content has no size must have null bytes and an unknownSize, not 0 bytes")
	}
}

func TestTheTotalsFollowTheFiltersOfTheRequest(t *testing.T) {
	all, _ := getTotals(t, "/api/v1/tables/snapshotContents")
	some, _ := getTotals(t, "/api/v1/tables/snapshotContents?filter=freesSpace:eq:Yes&pageSize=1")
	if some.Total == 0 || some.Total >= all.Total {
		t.Fatalf("filter left %d of %d", some.Total, all.Total)
	}
	rows := 0
	for _, g := range some.Totals[0].Groups {
		rows += g.Rows
	}
	if rows != some.Total {
		t.Errorf("the class totals count %d rows after the filter, the table says %d, with a page of 1", rows, some.Total)
	}
	none, _ := getTotals(t, "/api/v1/tables/snapshotContents?q=no-such-thing")
	for _, tot := range none.Totals {
		if len(tot.Groups) != 0 {
			t.Errorf("%s groups %v for a search that matches nothing", tot.Key, tot.Groups)
		}
	}
}

func TestATableWithNoTotalsHasNoTotalsKey(t *testing.T) {
	_, raw := getTotals(t, "/api/v1/tables/snapshots")
	if _, ok := raw["totals"]; ok {
		t.Error("the snapshots table says it has totals")
	}
}

func TestTheSnapshotTablesAnswersMatchTheContract(t *testing.T) {
	openapi3filter.RegisterBodyDecoder("text/csv", openapi3filter.FileBodyDecoder)
	doc, err := openapi3.NewLoader().LoadFromFile("../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	router, err := legacy.NewRouter(doc)
	if err != nil {
		t.Fatal(err)
	}
	h := nodesHandler()
	for _, url := range []string{
		"/api/v1/tables", "/api/v1/tables/snapshots", "/api/v1/tables/snapshotContents", "/api/v1/tables/snapshotContents?filter=driver:eq:vpc.block.csi.ibm.io",
		"/api/v1/tables/snapshots.csv", "/api/v1/tables/snapshotContents.csv",
	} {
		req := httptest.NewRequest(http.MethodGet, url, nil)
		route, params, err := findRoute(doc, router, req)
		if err != nil {
			t.Errorf("%s: %v", url, err)
			continue
		}
		in := &openapi3filter.RequestValidationInput{Request: req, PathParams: params, Route: route}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Errorf("%s: status %d", url, rec.Code)
		}
		out := &openapi3filter.ResponseValidationInput{RequestValidationInput: in, Status: rec.Code, Header: rec.Header(), Options: &openapi3filter.Options{IncludeResponseStatus: true}}
		out.SetBodyBytes(rec.Body.Bytes())
		if err := openapi3filter.ValidateResponse(context.Background(), out); err != nil {
			t.Errorf("%s: response does not match the contract: %v", url, err)
		}
	}
}

func TestTheOrphanCSVHasTheRowsTheScreenHas(t *testing.T) {
	rec := httptest.NewRecorder()
	nodesHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/tables/snapshotContents.csv?filter=freesSpace:eq:No", nil))
	b, _ := getTotals(t, "/api/v1/tables/snapshotContents?filter=freesSpace:eq:No")
	lines := strings.Split(strings.TrimSpace(rec.Body.String()), "\n")
	if len(lines)-1 != b.Total || b.Total == 0 {
		t.Errorf("%d CSV rows for %d rows on screen", len(lines)-1, b.Total)
	}
}
