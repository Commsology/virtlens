package httpapi_test

import (
	"context"
	"encoding/json"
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

func TestWorkbookDiffResponsesMatchTheOpenAPIContract(t *testing.T) {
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
	do := func(method string, body io.Reader, contentType string, csrf bool, status int) []byte {
		t.Helper()
		req := httptest.NewRequest(method, diffPath, body)
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		if csrf {
			req.Header.Set("X-CSRF-Token", token)
		}
		route, params, err := router.FindRoute(req)
		if err != nil {
			t.Fatalf("%s %s: the contract has no such route: %v", method, diffPath, err)
		}
		in := &openapi3filter.RequestValidationInput{Request: req, PathParams: params, Route: route,
			Options: &openapi3filter.Options{AuthenticationFunc: openapi3filter.NoopAuthenticationFunc}}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Errorf("%s: status %d, want %d (%.200s)", method, rec.Code, status, rec.Body)
		}
		out := &openapi3filter.ResponseValidationInput{RequestValidationInput: in, Status: rec.Code, Header: rec.Header(),
			Options: &openapi3filter.Options{IncludeResponseStatus: true}}
		out.SetBodyBytes(rec.Body.Bytes())
		if err := openapi3filter.ValidateResponse(context.Background(), out); err != nil {
			t.Errorf("%s: response does not match the contract: %v\n%.300s", method, err, rec.Body)
		}
		return rec.Body.Bytes()
	}
	var tok struct {
		CSRFToken string `json:"csrfToken"`
	}
	if err := json.Unmarshal(do("GET", nil, "", false, 200), &tok); err != nil {
		t.Fatal(err)
	}
	token = tok.CSRFToken
	base := demoWorkbookBytes(t)
	body, ct := twoFiles(t, base, editedWorkbook(t, base))
	do("POST", body, ct, false, 403)
	body, ct = twoFiles(t, base, editedWorkbook(t, base))
	do("POST", body, ct, true, 200)
	body, ct = twoFiles(t, []byte("text"), base)
	do("POST", body, ct, true, 400)
	body, ct = twoFiles(t, make([]byte, 51<<20), base)
	do("POST", body, ct, true, 413)
	body, ct = twoFiles(t, vmsWorkbook(t, 1), vmsWorkbook(t, 700))
	do("POST", body, ct, true, 200)
}
