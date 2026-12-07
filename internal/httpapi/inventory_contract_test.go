package httpapi_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sort"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers/legacy"
)

// inventoryPaths are the contract paths only a server with a collector can
// answer, so the demo-mode contract test cannot reach them; the test below does.
var inventoryPaths = []string{"/api/v1/refresh"}

func TestInventoryResponsesMatchTheOpenAPIContract(t *testing.T) {
	openapi3filter.RegisterBodyDecoder("text/csv", openapi3filter.FileBodyDecoder)
	doc, err := openapi3.NewLoader().LoadFromFile("../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	router, err := legacy.NewRouter(doc)
	if err != nil {
		t.Fatal(err)
	}
	e := newInvEnv(t, func(o *invOpts) { o.refreshesPerMn = 3 })
	cookie, csrf := e.signIn(t, "tok-admin")
	limited, _ := e.signIn(t, "tok-refused")
	other, otherCSRF := e.signIn(t, "tok-alice") // never read yet, so a closed cluster means no data at all
	covered := map[string]bool{}
	check := func(method, url string, status int, c *http.Cookie, headers map[string]string) {
		t.Helper()
		req := httptest.NewRequest(method, url, nil)
		req.AddCookie(&http.Cookie{Name: c.Name, Value: c.Value})
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		route, params, err := findRoute(doc, router, req)
		if err != nil {
			t.Fatalf("%s %s: the contract has no such route: %v", method, url, err)
		}
		covered[route.Path] = true
		in := &openapi3filter.RequestValidationInput{Request: req, PathParams: params, Route: route}
		if err := openapi3filter.ValidateRequest(context.Background(), in); err != nil {
			t.Errorf("%s %s: request does not match the contract: %v", method, url, err)
		}
		rec := httptest.NewRecorder()
		e.handler.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Errorf("%s %s: status %d, want %d (%s)", method, url, rec.Code, status, rec.Body)
		}
		out := &openapi3filter.ResponseValidationInput{
			RequestValidationInput: in, Status: rec.Code, Header: rec.Header(),
			Options: &openapi3filter.Options{IncludeResponseStatus: true},
		}
		out.SetBodyBytes(rec.Body.Bytes())
		if err := openapi3filter.ValidateResponse(context.Background(), out); err != nil {
			t.Errorf("%s %s: response does not match the contract: %v\n%.300s", method, url, err, rec.Body)
		}
	}
	check("GET", "/api/v1/status", 200, cookie, nil) // loading
	check("GET", "/api/v1/tables/vms", 200, cookie, nil)
	check("GET", "/api/v1/status", 200, cookie, nil) // idle, with a snapshot
	check("GET", "/api/v1/status", 200, limited, nil)
	check("GET", "/api/v1/tables/vms", 200, limited, nil)
	check("GET", "/api/v1/status", 200, limited, nil) // with a refusal
	check("POST", "/api/v1/refresh", 403, cookie, nil)
	check("POST", "/api/v1/refresh", 200, cookie, map[string]string{"X-CSRF-Token": csrf})
	check("POST", "/api/v1/refresh", 200, cookie, map[string]string{"X-CSRF-Token": csrf})
	check("POST", "/api/v1/refresh", 200, cookie, map[string]string{"X-CSRF-Token": csrf})
	check("POST", "/api/v1/refresh", 429, cookie, map[string]string{"X-CSRF-Token": csrf})
	e.cluster.Close()
	check("POST", "/api/v1/refresh", 502, other, map[string]string{"X-CSRF-Token": otherCSRF})
	check("GET", "/api/v1/tables/vms", 502, other, nil)

	sort.Strings(inventoryPaths)
	for _, p := range append([]string{"/api/v1/status"}, inventoryPaths...) {
		if !covered[p] {
			t.Errorf("contract path %s was not exercised", p)
		}
	}
}
