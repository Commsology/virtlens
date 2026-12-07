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

// The four storage tables are listed, answered, filtered and exported through
// the same routes as the rest, and each answer matches the contract.
func TestTheStorageTablesAnswersMatchTheContract(t *testing.T) {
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
		"/api/v1/tables/storageClasses", "/api/v1/tables/storageClasses.csv",
		"/api/v1/tables/pvcs", "/api/v1/tables/pvcs?filter=orphan:eq:Yes&sort=capacity:desc", "/api/v1/tables/pvcs?filter=category:eq:Golden%20image", "/api/v1/tables/pvcs.csv",
		"/api/v1/tables/dataVolumes", "/api/v1/tables/dataVolumes?filter=phase:eq:Failed", "/api/v1/tables/dataVolumes.csv",
		"/api/v1/tables/images", "/api/v1/tables/images.csv",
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
			t.Errorf("%s: response does not match the contract: %v\n%.300s", url, err, rec.Body.Bytes())
		}
	}
}

func TestEachStorageTableHasRowsInTheDemoAndAFilterThatKeepsSome(t *testing.T) {
	h := nodesHandler()
	for url, min := range map[string]int{
		"/api/v1/tables/storageClasses": 4, "/api/v1/tables/pvcs": 10, "/api/v1/tables/dataVolumes": 3, "/api/v1/tables/images": 3,
		"/api/v1/tables/pvcs?filter=orphan:eq:Review": 1, "/api/v1/tables/pvcs?filter=orphan:eq:Yes": 1,
	} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, url, nil))
		var body struct {
			State string `json:"state"`
			Total int    `json:"total"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("%s: %v", url, err)
		}
		if body.State != "ok" || body.Total < min {
			t.Errorf("%s: state %s, %d rows, want at least %d", url, body.State, body.Total, min)
		}
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/tables", nil))
	for _, id := range []string{`"id":"storageClasses"`, `"id":"pvcs"`, `"id":"dataVolumes"`, `"id":"images"`} {
		if !strings.Contains(rec.Body.String(), id) {
			t.Errorf("the table list lacks %s", id)
		}
	}
}
