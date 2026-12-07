package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers/legacy"

	"github.com/neil1taylor/virtlens/internal/testcluster"
)

// checkupPaths are the contract paths of the checkups. They exist in the contract whether or not a server was started
// with --enable-checkups; the server answers them only when it was.
var checkupPaths = []string{"/api/v1/checkups/preflight", "/api/v1/checkups/run", "/api/v1/checkups/delete"}

func TestTheCheckupRoutesMatchTheOpenAPIContractInEveryAnswerTheyGive(t *testing.T) {
	doc, err := openapi3.NewLoader().LoadFromFile("../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.Validate(context.Background()); err != nil {
		t.Fatalf("the contract is not valid OpenAPI: %v", err)
	}
	router, err := legacy.NewRouter(doc)
	if err != nil {
		t.Fatal(err)
	}
	e := newCkEnv(t, nil)
	e.cluster.AddUser("tok-carol", testcluster.User{Name: "carol", Namespaces: []string{"team-c"}, ListNamespaces: true, Create: []string{"team-c"}, ClusterWide: []string{"nodes", "storageclasses"}})
	e.cluster.Add("network-attachment-definitions", "team-c", "blue", map[string]any{"metadata": map[string]any{}})
	alice, carol := e.as(t, "tok-alice"), e.as(t, "tok-carol")

	type call struct {
		who    user
		path   string
		body   any
		status int
	}
	run := e.confirmed(t, alice, latencyBody())
	carolBody := latencyBody()
	carolBody["namespace"] = "team-c"
	carolRun := e.confirmed(t, carol, carolBody)
	calls := []call{
		{alice, "/api/v1/checkups/preflight", latencyBody(), 200},
		{alice, "/api/v1/checkups/preflight", map[string]any{"kind": "network-latency", "namespace": "team-b", "networkAttachmentDefinition": "blue"}, 422},
		{alice, "/api/v1/checkups/preflight", map[string]any{"kind": "storage", "namespace": "team-a", "bogus": 1}, 400},
		{carol, "/api/v1/checkups/preflight", carolBody, 200},
		{alice, "/api/v1/checkups/run", run, 202},
		{alice, "/api/v1/checkups/run", run, 403},
		{alice, "/api/v1/checkups/run", e.confirmed(t, alice, latencyBody()), 409},
		{carol, "/api/v1/checkups/run", carolRun, 412},
		{alice, "/api/v1/checkups/run", map[string]any{"kind": "storage", "namespace": "team-a", "confirmNamespace": "oops", "confirmToken": "x"}, 400},
		{alice, "/api/v1/checkups/delete", map[string]any{"namespace": "team-a", "runId": "ffffffffff"}, 404},
		{alice, "/api/v1/checkups/delete", map[string]any{"namespace": "kube-system", "runId": "0a1b2c3d4e"}, 400},
		{alice, "/api/v1/checkups/delete", map[string]any{"namespace": "team-a", "runId": "0a1b2c3d4e"}, 200},
	}
	seen := map[string]map[int]bool{}
	for _, c := range calls {
		raw, _ := json.Marshal(c.body)
		req := httptest.NewRequest(http.MethodPost, c.path, bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-CSRF-Token", c.who.csrf)
		route, params, err := findRoute(doc, router, req)
		if err != nil {
			t.Errorf("%s: the contract has no such route: %v", c.path, err)
			continue
		}
		in := &openapi3filter.RequestValidationInput{Request: req, PathParams: params, Route: route, Options: &openapi3filter.Options{AuthenticationFunc: openapi3filter.NoopAuthenticationFunc}}
		// An unknown field is the point of one request, so only its response is checked against the contract.
		if c.status != 400 {
			if err := openapi3filter.ValidateRequest(context.Background(), in); err != nil {
				t.Errorf("%s %d: the request does not match the contract: %v", c.path, c.status, err)
			}
		}
		got := e.post(t, c.path, c.who, c.body)
		if got.StatusCode != c.status {
			t.Errorf("%s: status %d, want %d: %s", c.path, got.StatusCode, c.status, got.Body)
			continue
		}
		out := &openapi3filter.ResponseValidationInput{RequestValidationInput: in, Status: got.StatusCode, Header: got.Header, Options: &openapi3filter.Options{IncludeResponseStatus: true}}
		out.SetBodyBytes(got.Body)
		if err := openapi3filter.ValidateResponse(context.Background(), out); err != nil {
			t.Errorf("%s %d: the response does not match the contract: %v\n%.300s", c.path, c.status, err, got.Body)
		}
		if seen[c.path] == nil {
			seen[c.path] = map[int]bool{}
		}
		seen[c.path][c.status] = true
	}
	for _, p := range checkupPaths {
		if len(seen[p]) < 2 {
			t.Errorf("%s was exercised with %v", p, seen[p])
		}
	}
}

// The reason a name is refused is the same whether the object exists and the user may not read it, or does not exist:
// a user cannot learn what is in a namespace they cannot read from the checkup form.
func TestTheCheckupFormTellsAUserNothingAboutWhatTheyCannotRead(t *testing.T) {
	e := newCkEnv(t, nil)
	alice := e.as(t, "tok-alice")
	ask := func(body map[string]any) string {
		r := e.post(t, "/api/v1/checkups/preflight", alice, body)
		if r.StatusCode != 422 {
			t.Fatalf("%v: %d %s", body, r.StatusCode, r.Body)
		}
		return withoutRequestID(r.Body)
	}
	strip := func(s string, names ...string) string {
		for _, n := range names {
			s = strings.ReplaceAll(s, n, "X")
		}
		return s
	}
	real := ask(map[string]any{"kind": "network-latency", "namespace": "team-b", "networkAttachmentDefinition": "blue"})
	fake := ask(map[string]any{"kind": "network-latency", "namespace": "team-zz", "networkAttachmentDefinition": "blue"})
	if strip(real, "team-b") != strip(fake, "team-zz") {
		t.Errorf("a namespace that exists and one that does not are told apart:\n%s\n%s", real, fake)
	}
	node := ask(map[string]any{"kind": "network-latency", "namespace": "team-a", "networkAttachmentDefinition": "blue", "sourceNode": "node-9", "targetNode": "node-1"})
	node2 := ask(map[string]any{"kind": "network-latency", "namespace": "team-a", "networkAttachmentDefinition": "blue", "sourceNode": "node-88", "targetNode": "node-1"})
	if strip(node, "node-9") != strip(node2, "node-88") {
		t.Errorf("nodes are told apart:\n%s\n%s", node, node2)
	}
}
