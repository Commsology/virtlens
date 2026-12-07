package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sort"
	"testing"
	"testing/fstest"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers/legacy"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/httpapi"
	"github.com/neil1taylor/virtlens/internal/session"
)

// signInPaths are the contract paths TestSignInResponsesMatchTheOpenAPIContract
// exercises: they exist only when the server asks people to sign in, so the
// demo-mode contract test cannot reach them.
var signInPaths = []string{"/api/v1/login", "/api/v1/login/contexts", "/api/v1/logout"}

func TestSignInResponsesMatchTheOpenAPIContract(t *testing.T) {
	openapi3filter.RegisterBodyDecoder("text/csv", openapi3filter.FileBodyDecoder)
	doc, err := openapi3.NewLoader().LoadFromFile("../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	router, err := legacy.NewRouter(doc)
	if err != nil {
		t.Fatal(err)
	}
	api := newFakeCluster(t)
	h := httpapi.New(httpapi.Config{
		Static: fstest.MapFS{"index.html": {Data: []byte("x")}}, Cluster: demo.Cluster(),
		Auth: &httpapi.Auth{Sessions: session.NewStore(time.Now), Logger: slog.New(slog.NewTextHandler(io.Discard, nil))},
	})
	covered := map[string]bool{}
	do := func(method, url string, body any, status int, headers map[string]string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
		t.Helper()
		var rd io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rd = bytes.NewReader(b)
		}
		req := httptest.NewRequest(method, url, rd)
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		for _, c := range cookies {
			req.AddCookie(c)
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
		h.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Errorf("%s %s: status %d, want %d (%s)", method, url, rec.Code, status, rec.Body)
		}
		out := &openapi3filter.ResponseValidationInput{
			RequestValidationInput: in, Status: rec.Code, Header: rec.Header(),
			Options: &openapi3filter.Options{IncludeResponseStatus: true},
		}
		out.SetBodyBytes(rec.Body.Bytes())
		if err := openapi3filter.ValidateResponse(context.Background(), out); err != nil {
			t.Errorf("%s %s: response does not match the contract: %v\n%.200s", method, url, err, rec.Body)
		}
		return rec
	}
	cookie := func(rec *httptest.ResponseRecorder, name string) *http.Cookie {
		for _, c := range rec.Result().Cookies() {
			if c.Name == name {
				return c
			}
		}
		t.Fatalf("no %s cookie", name)
		return nil
	}

	do("GET", "/api/v1/session", nil, 401, nil)
	do("GET", "/api/v1/tables/vms.csv", nil, 401, nil)
	form := do("GET", "/api/v1/login", nil, 200, nil)
	var f struct{ CSRFToken string }
	_ = json.Unmarshal(form.Body.Bytes(), &f)
	lc := cookie(form, "virtlens_login")
	csrf := map[string]string{"X-CSRF-Token": f.CSRFToken}
	token := map[string]string{"apiUrl": api.URL, "token": "tok-alice", "caCertificate": api.ca()}

	do("POST", "/api/v1/login", token, 403, nil)
	do("POST", "/api/v1/login", map[string]string{"apiUrl": api.URL, "token": "tok-wrong", "caCertificate": api.ca()}, 400, csrf, lc)
	do("POST", "/api/v1/login/contexts", map[string]string{"kubeconfig": api.kubeconfig("")}, 200, csrf, lc)
	do("POST", "/api/v1/login/contexts", map[string]string{"kubeconfig": "hello"}, 400, csrf, lc)
	login := do("POST", "/api/v1/login", token, 200, csrf, lc)
	sc := cookie(login, "virtlens_session")
	var s struct{ CSRFToken string }
	_ = json.Unmarshal(login.Body.Bytes(), &s)

	do("GET", "/api/v1/session", nil, 200, nil, sc)
	do("GET", "/api/v1/tables", nil, 200, nil, sc)
	do("GET", "/api/v1/tables/vms", nil, 503, nil, sc)
	do("GET", "/api/v1/tables/vms.csv", nil, 503, nil, sc)
	do("POST", "/api/v1/logout", nil, 403, nil, sc)
	do("POST", "/api/v1/logout", nil, 204, map[string]string{"X-CSRF-Token": s.CSRFToken}, sc)

	sort.Strings(signInPaths)
	for _, p := range signInPaths {
		if !covered[p] {
			t.Errorf("contract path %s was not exercised", p)
		}
	}
}
