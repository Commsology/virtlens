package httpapi_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers/legacy"
)

// severalClusterPaths are the contract paths only a server of several clusters has, so the
// one-cluster contract test cannot reach them; the test below does.
var severalClusterPaths = []string{"/api/v1/clusters/health", "/api/v1/clusters/reports/{id}"}

// The answers of a several-cluster server match api/openapi.yaml, request and response.
func TestSeveralClusterResponsesMatchTheOpenAPIContract(t *testing.T) {
	openapi3filter.RegisterBodyDecoder("text/csv", openapi3filter.FileBodyDecoder)
	openapi3filter.RegisterBodyDecoder(xlsxType, openapi3filter.FileBodyDecoder)
	doc, err := openapi3.NewLoader().LoadFromFile("../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	router, err := legacy.NewRouter(doc)
	if err != nil {
		t.Fatal(err)
	}
	e := newStartedMEnv(t, func(o *mOpts) { o.timeout = 400 * time.Millisecond })
	sa := e.signIn(t, "a", "tok-alice-a")
	e.get(t, "/api/v1/tables/vms?cluster=a", sa)
	cases := []struct {
		method, url string
		cookies     []signedIn
		status      int
	}{
		{"GET", "/api/v1/session", nil, 200},
		{"GET", "/api/v1/session", []signedIn{sa}, 200},
		{"GET", "/api/v1/tables/vms", []signedIn{sa}, 400},
		{"GET", "/api/v1/tables/vms?cluster=nope", []signedIn{sa}, 404},
		{"GET", "/api/v1/tables/vms?cluster=b", []signedIn{sa}, 401},
		{"GET", "/api/v1/tables/vms?cluster=a", []signedIn{sa}, 200},
		{"GET", "/api/v1/tables/vms?cluster=all&sort=cluster", []signedIn{sa}, 200},
		{"GET", "/api/v1/tables/vms?cluster=all&filter=cluster:eq:a", []signedIn{sa}, 200},
		{"GET", "/api/v1/tables/vms.csv?cluster=all", []signedIn{sa}, 200},
		{"GET", "/api/v1/export.xlsx?cluster=all", []signedIn{sa}, 200},
		{"GET", "/api/v1/export.xlsx?cluster=all&layout=rvtools", []signedIn{sa}, 400},
		{"GET", "/api/v1/tables?cluster=all", []signedIn{sa}, 200},
		{"GET", "/api/v1/dashboard?cluster=all", []signedIn{sa}, 400},
		{"GET", "/api/v1/clusters/health", []signedIn{sa}, 200},
		{"GET", "/api/v1/clusters/health?severity=error&kind=vm&ns=team-a", []signedIn{sa}, 200},
		{"GET", "/api/v1/clusters/health", nil, 401},
		{"GET", "/api/v1/clusters/reports/backups", []signedIn{sa}, 200},
		{"GET", "/api/v1/clusters/reports/nonsense", []signedIn{sa}, 404},
	}
	for _, c := range cases {
		req := httptest.NewRequest(c.method, c.url, nil)
		for _, s := range c.cookies {
			req.AddCookie(s.cookie)
		}
		route, params, err := findRoute(doc, router, req)
		if err != nil {
			t.Errorf("%s: the contract has no such route: %v", c.url, err)
			continue
		}
		in := &openapi3filter.RequestValidationInput{Request: req, PathParams: params, Route: route}
		if err := openapi3filter.ValidateRequest(context.Background(), in); err != nil {
			t.Errorf("%s: request does not match the contract: %v", c.url, err)
		}
		res := e.get(t, c.url, c.cookies...)
		if res.StatusCode != c.status {
			t.Errorf("%s: status %d, want %d: %.200s", c.url, res.StatusCode, c.status, res.Body)
		}
		out := &openapi3filter.ResponseValidationInput{
			RequestValidationInput: in, Status: res.StatusCode, Header: http.Header(res.Header),
			Options: &openapi3filter.Options{IncludeResponseStatus: true},
		}
		out.SetBodyBytes(bytes.Clone(res.Body))
		if err := openapi3filter.ValidateResponse(context.Background(), out); err != nil {
			t.Errorf("%s: response does not match the contract: %v\n%.300s", c.url, err, res.Body)
		}
	}
}
