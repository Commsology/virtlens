package httpapi_test

import (
	"context"
	"io"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers/legacy"
	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/httpapi"
)

// migrationPaths are the contract paths of the migration check. They are not
// in the demo-mode contract test's request list because they need a body.
var migrationPaths = []string{"/api/v1/migration-check", "/api/v1/migration-check/clear"}

func TestMigrationCheckResponsesMatchTheOpenAPIContract(t *testing.T) {
	doc, err := openapi3.NewLoader().LoadFromFile("../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	router, err := legacy.NewRouter(doc)
	if err != nil {
		t.Fatal(err)
	}
	h := httpapi.New(httpapi.Config{Static: fstest.MapFS{"index.html": {Data: []byte("x")}}, Cluster: demo.Cluster(), Snapshot: demo.Snapshot()})
	token := ""
	covered := map[string]bool{}
	do := func(method, path string, body io.Reader, contentType string, csrf bool, status int) []byte {
		t.Helper()
		req := httptest.NewRequest(method, path, body)
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		if csrf {
			req.Header.Set("X-CSRF-Token", token)
		}
		route, params, err := router.FindRoute(req)
		if err != nil {
			t.Fatalf("%s %s: the contract has no such route: %v", method, path, err)
		}
		covered[route.Path] = true
		in := &openapi3filter.RequestValidationInput{Request: req, PathParams: params, Route: route,
			Options: &openapi3filter.Options{MultiError: false, AuthenticationFunc: openapi3filter.NoopAuthenticationFunc}}
		if method == "GET" {
			if err := openapi3filter.ValidateRequest(context.Background(), in); err != nil {
				t.Errorf("%s %s: request does not match the contract: %v", method, path, err)
			}
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Errorf("%s %s: status %d, want %d (%s)", method, path, rec.Code, status, rec.Body)
		}
		out := &openapi3filter.ResponseValidationInput{RequestValidationInput: in, Status: rec.Code, Header: rec.Header(),
			Options: &openapi3filter.Options{IncludeResponseStatus: true}}
		out.SetBodyBytes(rec.Body.Bytes())
		if err := openapi3filter.ValidateResponse(context.Background(), out); err != nil {
			t.Errorf("%s %s: response does not match the contract: %v\n%.300s", method, path, err, rec.Body)
		}
		return rec.Body.Bytes()
	}
	empty := do("GET", "/api/v1/migration-check", nil, "", false, 200)
	token = decodeCheck(t, resp{Body: empty}).CSRFToken

	body, ct := multipartBody(t, "file", "vcenter.xlsx", rvtoolsFile(t, "archive-01", "not-there"))
	do("POST", "/api/v1/migration-check", body, ct, false, 403)
	body, ct = multipartBody(t, "file", "notes.txt", []byte("text"))
	do("POST", "/api/v1/migration-check", body, ct, true, 400)
	body, ct = multipartBody(t, "file", "vcenter.xlsx", rvtoolsFile(t, "archive-01", "not-there"))
	do("POST", "/api/v1/migration-check", body, ct, true, 200)
	do("GET", "/api/v1/migration-check", nil, "", false, 200)
	do("POST", "/api/v1/migration-check/clear", nil, "", false, 403)
	do("POST", "/api/v1/migration-check/clear", nil, "", true, 204)

	for _, p := range migrationPaths {
		if !covered[p] {
			t.Errorf("contract path %s was not exercised", p)
		}
	}
}
