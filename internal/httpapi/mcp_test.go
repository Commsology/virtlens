package httpapi_test

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers/legacy"

	"github.com/neil1taylor/virtlens/internal/access"
	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/httpapi"
	"github.com/neil1taylor/virtlens/internal/session"
)

const mcpPath = "/mcp"

// mcpPost sends one JSON-RPC message to the MCP endpoint of an in-cluster VirtLens.
func (e *icEnv) mcpPost(t *testing.T, r icReq, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest("POST", mcpPath, strings.NewReader(body))
	req.RemoteAddr = r.remote
	req.Header.Set("Content-Type", "application/json")
	for k, v := range r.header {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	e.handler.ServeHTTP(rec, req)
	return rec
}

func mcpCall(tool, args string) string {
	return `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"` + tool + `","arguments":` + args + `}}`
}

// mcpData is the structured result of a tool call.
func mcpData(t *testing.T, rec *httptest.ResponseRecorder) (data map[string]any, isError bool, sc map[string]any) {
	t.Helper()
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var out struct {
		Result struct {
			IsError           bool           `json:"isError"`
			StructuredContent map[string]any `json:"structuredContent"`
		} `json:"result"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("not JSON: %.300s", rec.Body)
	}
	d, _ := out.Result.StructuredContent["data"].(map[string]any)
	return d, out.Result.IsError, out.Result.StructuredContent
}

func mcpRowIDs(t *testing.T, rec *httptest.ResponseRecorder) []string {
	t.Helper()
	d, isErr, sc := mcpData(t, rec)
	if isErr {
		t.Fatalf("tool error: %v", sc)
	}
	ids := []string{}
	for _, r := range d["rows"].([]any) {
		ids = append(ids, r.(map[string]any)["id"].(string))
	}
	return ids
}

func TestAMCPCallReadsWithTheCallersOwnRightsAndNothingMore(t *testing.T) {
	e := newICEnv(t, false)
	alice := viaBearer("tok-alice", "")
	admin := viaBearer("tok-admin", "")

	got := mcpRowIDs(t, e.mcpPost(t, alice, mcpCall("query_table", `{"table":"vms","pageSize":100}`)))
	if len(got) != 1 || got[0] != "team-a/a-vm" {
		t.Fatalf("alice sees %v, want only team-a/a-vm", got)
	}
	if all := mcpRowIDs(t, e.mcpPost(t, admin, mcpCall("query_table", `{"table":"vms","pageSize":100}`))); len(all) != 2 {
		t.Fatalf("the full-read user sees %v", all)
	}
	// A filter naming another team's namespace still returns nothing of it.
	if got := mcpRowIDs(t, e.mcpPost(t, alice, mcpCall("query_table", `{"table":"vms","filters":[{"column":"namespace","op":"eq","values":["team-b"]}]}`))); len(got) != 0 {
		t.Fatalf("a filter on team-b gave alice %v", got)
	}

	// Another team's VM is the same answer as one that does not exist.
	_, _, foreign := mcpData(t, e.mcpPost(t, alice, mcpCall("get_vm", `{"namespace":"team-b","name":"b-vm"}`)))
	_, _, missing := mcpData(t, e.mcpPost(t, alice, mcpCall("get_vm", `{"namespace":"team-a","name":"zz-vm"}`)))
	if foreign["status"] != float64(404) || foreign["error"] != missing["error"] || foreign["status"] != missing["status"] {
		t.Errorf("a VM of another team is told apart from a missing one: %v / %v", foreign, missing)
	}
	if _, isErr, sc := mcpData(t, e.mcpPost(t, alice, mcpCall("get_vm", `{"namespace":"team-a","name":"a-vm"}`))); isErr {
		t.Errorf("alice's own VM: %v", sc)
	}

	var bodies []string
	for _, c := range [][2]string{
		{"list_tables", `{}`}, {"list_findings", `{}`}, {"list_findings", `{"namespace":["team-b"]}`},
		{"get_report", `{"report":"capacity"}`}, {"get_report", `{"report":"drain"}`}, {"get_report", `{"report":"backups"}`}, {"get_report", `{"report":"access"}`},
		{"query_table", `{"table":"vms","q":"b-vm"}`}, {"query_table", `{"table":"nodes"}`},
	} {
		rec := e.mcpPost(t, alice, mcpCall(c[0], c[1]))
		if rec.Code != 200 {
			t.Fatalf("%s: %d %s", c[0], rec.Code, rec.Body)
		}
		bodies = append(bodies, rec.Body.String())
	}
	bodies = append(bodies, foreign["error"].(string))
	for _, b := range bodies {
		for _, secret := range []string{"b-vm", "node-b", "team-b-"} {
			if strings.Contains(b, secret) {
				t.Errorf("another team's data (%q) reached a limited user: %.300s", secret, b)
			}
		}
	}
	for _, call := range e.cluster.Calls() {
		if call.Token == "tok-alice" && strings.HasSuffix(call.Path, "/virtualmachines") && !strings.Contains(call.Path, "/namespaces/team-a/") {
			t.Errorf("alice's read was not limited to her namespace: %s", call.Path)
		}
	}
	if v := e.cluster.Violations(); len(v) != 0 {
		t.Fatalf("writes to the cluster: %v", v)
	}
	if strings.Contains(e.logs.String(), "tok-alice") || strings.Contains(e.logs.String(), "tok-admin") {
		t.Error("a token is in the log")
	}
}

func TestMCPNeedsABearerTokenAndRefusesTheProxyHeaderAndOtherSites(t *testing.T) {
	e := newICEnv(t, false)
	msg := mcpCall("list_tables", `{}`)
	if rec := e.mcpPost(t, icReq{remote: otherIP}, msg); rec.Code != 401 {
		t.Errorf("no token: %d %s", rec.Code, rec.Body)
	}
	if rec := e.mcpPost(t, icReq{remote: otherIP, header: map[string]string{"Authorization": "Bearer nope"}}, msg); rec.Code != 401 {
		t.Errorf("a token the cluster does not know: %d %s", rec.Code, rec.Body)
	}
	// The proxy's header comes with a browser's cookie, which another site can make a browser send: a bearer header cannot be forged that way.
	if rec := e.mcpPost(t, viaSidecar("tok-alice", ""), msg); rec.Code != 403 || !strings.Contains(rec.Body.String(), "Authorization: Bearer") {
		t.Errorf("the proxy's header: %d %s", rec.Code, rec.Body)
	}
	foreign := viaBearer("tok-alice", "")
	foreign.header["Origin"] = "https://evil.example"
	if rec := e.mcpPost(t, foreign, msg); rec.Code != 403 {
		t.Errorf("a foreign Origin: %d %s", rec.Code, rec.Body)
	}
	if rec := e.mcpPost(t, viaBearer("tok-alice", ""), msg); rec.Code != 200 {
		t.Errorf("a bearer token: %d %s", rec.Code, rec.Body)
	}
	get := httptest.NewRecorder()
	req := httptest.NewRequest("GET", mcpPath, nil)
	req.RemoteAddr = otherIP
	req.Header.Set("Authorization", "Bearer tok-alice")
	e.handler.ServeHTTP(get, req)
	if get.Code != 405 {
		t.Errorf("GET: %d", get.Code)
	}
}

func TestMCPIsNotOfferedWhereASessionCookieSignsPeopleIn(t *testing.T) {
	e := newInvEnv(t, nil)
	cookie, csrf := e.signIn(t, "tok-alice")
	for name, opts := range map[string][]reqOpt{"signed in": {withCookies(cookie), withCSRF(csrf)}, "not signed in": nil} {
		r := e.do(t, "POST", mcpPath, json.RawMessage(mcpCall("list_tables", `{}`)), opts...)
		if r.StatusCode != 403 || !strings.Contains(string(r.Body), "--in-cluster") {
			t.Errorf("%s: %d %s", name, r.StatusCode, r.Body)
		}
	}
}

func TestMCPResponsesMatchTheOpenAPIContract(t *testing.T) {
	doc, err := openapi3.NewLoader().LoadFromFile("../../api/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	router, err := legacy.NewRouter(doc)
	if err != nil {
		t.Fatal(err)
	}
	h := httpapi.New(httpapi.Config{Static: fstest.MapFS{"index.html": {Data: []byte("x")}}, Cluster: demo.Cluster(), Snapshot: demo.Snapshot()})
	for _, c := range []struct {
		body   string
		status int
	}{
		{`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`, 200},
		{`{"jsonrpc":"2.0","id":"a","method":"tools/list"}`, 200},
		{mcpCall("list_tables", `{}`), 200},
		{mcpCall("query_table", `{"table":"vms","pageSize":5}`), 200},
		{mcpCall("get_vm", `{"namespace":"prod","name":"nope"}`), 200},
		{mcpCall("get_report", `{"report":"licence"}`), 200},
		{mcpCall("list_findings", `{"severity":["error"]}`), 200},
		{mcpCall("nope", `{}`), 200},
		{`{"jsonrpc":"2.0","method":"notifications/initialized"}`, 202},
		{`{"jsonrpc":"2.0","id":1,`, 400},
	} {
		req := httptest.NewRequest("POST", mcpPath, strings.NewReader(c.body))
		req.Header.Set("Content-Type", "application/json")
		route, params, err := router.FindRoute(req)
		if err != nil {
			t.Fatalf("the contract has no POST %s: %v", mcpPath, err)
		}
		in := &openapi3filter.RequestValidationInput{Request: req, PathParams: params, Route: route,
			Options: &openapi3filter.Options{AuthenticationFunc: openapi3filter.NoopAuthenticationFunc}}
		// A message that is not JSON cannot match the request schema; that is what its 400 is for.
		if err := openapi3filter.ValidateRequest(context.Background(), in); err != nil && c.status != 400 {
			t.Errorf("%.80s: request does not match the contract: %v", c.body, err)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != c.status {
			t.Errorf("%.80s: status %d, want %d (%.200s)", c.body, rec.Code, c.status, rec.Body)
		}
		out := &openapi3filter.ResponseValidationInput{RequestValidationInput: in, Status: rec.Code, Header: rec.Header(),
			Options: &openapi3filter.Options{IncludeResponseStatus: true}}
		body, _ := io.ReadAll(rec.Body)
		out.SetBodyBytes(body)
		if err := openapi3filter.ValidateResponse(context.Background(), out); err != nil {
			t.Errorf("%.80s: response does not match the contract: %v\n%.300s", c.body, err, body)
		}
	}
	for _, m := range []string{"GET", "DELETE"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(m, mcpPath, nil))
		if rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s %s: %d", m, mcpPath, rec.Code)
		}
	}
}

// mcpAs sends one POST with the Host and Origin a browser or client could send.
func mcpAs(h http.Handler, host, origin, bearer string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", "http://"+host+mcpPath, strings.NewReader(mcpCall("list_tables", `{}`)))
	req.RemoteAddr = otherIP
	req.Header.Set("Content-Type", "application/json")
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// With a kubeconfig's own credentials the endpoint answers only on a loopback
// host name. A web page that points its own name at 127.0.0.1 sends that name as
// Host and Origin, which agree with each other, so the Origin check alone would
// pass it: the refusal rests on the Host check, and these requests pin it.
func TestInSingleUserModeMCPAnswersOnlyOnALoopbackHostNameAndNeverToAnotherOrigin(t *testing.T) {
	e := newInvEnv(t, nil)
	ca := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: e.cluster.Certificate().Raw})
	cfg, name, err := access.TokenConfig(e.cluster.URL, "tok-admin", ca)
	if err != nil {
		t.Fatal(err)
	}
	sess := session.Permanent(session.User{Name: "kube:admin"}, name, cfg)
	sess.SetFullRead(true, time.Now())
	h := httpapi.New(httpapi.Config{
		Static: fstest.MapFS{"index.html": {Data: []byte("x")}}, Cluster: demo.Cluster(), Cache: e.cache,
		Auth: &httpapi.Auth{Sessions: e.store, Single: sess, Logger: slog.New(slog.NewTextHandler(io.Discard, nil))},
	})
	for _, c := range []struct {
		host, origin string
		want         int
	}{
		{"127.0.0.1:8080", "", 200}, {"localhost:8080", "http://localhost:8080", 200}, {"[::1]:8080", "", 200},
		{"evil.example", "", 403}, {"evil.example", "http://evil.example", 403}, {"10.0.0.5:8080", "", 403},
		{"127.0.0.1:8080", "http://evil.example", 403}, {"localhost:8080", "http://127.0.0.1:8080", 403},
	} {
		if rec := mcpAs(h, c.host, c.origin, ""); rec.Code != c.want {
			t.Errorf("Host %q Origin %q: %d, want %d (%.120s)", c.host, c.origin, rec.Code, c.want, rec.Body)
		}
	}
	if v := e.cluster.Violations(); len(v) != 0 {
		t.Fatalf("writes: %v", v)
	}
}

// In a pod and in demo mode a non-loopback Host is the normal case (a Service
// name), so it is not refused; what protects those modes is that a pod needs a
// bearer token a browser cannot add to a cross-site request, and demo mode holds
// nothing private. Their Origin check still refuses another origin.
func TestInAPodAndInDemoModeMCPTakesAServiceHostNameButNotAForeignOrigin(t *testing.T) {
	e := newICEnv(t, false)
	svc := "virtlens.virtlens.svc:8080"
	if rec := mcpAs(e.handler, svc, "", "tok-alice"); rec.Code != 200 {
		t.Errorf("a pod, a Service host name and a token: %d %s", rec.Code, rec.Body)
	}
	if rec := mcpAs(e.handler, svc, "", ""); rec.Code != 401 {
		t.Errorf("a pod with no token: %d", rec.Code)
	}
	if rec := mcpAs(e.handler, svc, "https://evil.example", "tok-alice"); rec.Code != 403 {
		t.Errorf("a pod and a foreign origin: %d", rec.Code)
	}
	d := httpapi.New(httpapi.Config{Static: fstest.MapFS{"index.html": {Data: []byte("x")}}, Cluster: demo.Cluster(), Snapshot: demo.Snapshot()})
	if rec := mcpAs(d, svc, "", ""); rec.Code != 200 {
		t.Errorf("demo mode: %d", rec.Code)
	}
	if rec := mcpAs(d, svc, "https://evil.example", ""); rec.Code != 403 {
		t.Errorf("demo mode and a foreign origin: %d", rec.Code)
	}
}
