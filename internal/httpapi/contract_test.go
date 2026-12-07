package httpapi_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sort"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/legacy"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/httpapi"
)

// Every request here is checked against api/openapi.yaml, both the request
// (its parameters) and the response (status, headers and body).
func TestResponsesMatchTheOpenAPIContract(t *testing.T) {
	openapi3filter.RegisterBodyDecoder("text/csv", openapi3filter.FileBodyDecoder)
	openapi3filter.RegisterBodyDecoder(xlsxType, openapi3filter.FileBodyDecoder)
	openapi3filter.RegisterBodyDecoder("application/gzip", openapi3filter.FileBodyDecoder)
	loader := openapi3.NewLoader()
	doc, err := loader.LoadFromFile("../../api/openapi.yaml")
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
	h := httpapi.New(httpapi.Config{
		Static: fstest.MapFS{"index.html": {Data: []byte("x")}}, Cluster: demo.Cluster(), Snapshot: demo.Snapshot(),
		Help: realHelp(t, realManual(t)).Handler(),
	})

	requests := []struct {
		url    string
		status int
	}{
		{"/api/v1/session", 200},
		{"/api/v1/status", 200},
		{"/api/v1/tables", 200},
		{"/api/v1/tables/vms", 200},
		{"/api/v1/tables/vms?q=web&filter=status:in:Running,Paused&filter=vcpus:gte:2&sort=memory:desc&page=2&pageSize=5", 200},
		{"/api/v1/tables/vms?filter=name:eq:sandbox-01", 200},
		{"/api/v1/tables/vms?filter=status:eq:Nothing", 200},
		{"/api/v1/tables/vms?filter=colour:eq:red", 400},
		{"/api/v1/tables/nope", 404},
		{"/api/v1/tables/vms.csv", 200},
		{"/api/v1/tables/vms.csv?filter=status:eq:Stopped&sort=name&columns=name,memory", 200},
		{"/api/v1/tables/vms.csv?sort=colour", 400},
		{"/api/v1/tables/nope.csv", 404},
		{"/api/v1/dashboard", 200},
		{"/api/v1/reports", 200},
		{"/api/v1/reports/rightsize", 200},
		{"/api/v1/reports/licence", 200},
		{"/api/v1/reports/showback", 200},
		{"/api/v1/reports/capacity", 200},
		{"/api/v1/reports/drain", 200},
		{"/api/v1/reports/backups", 200},
		{"/api/v1/reports/access", 200},
		{"/api/v1/tables/access.csv", 200},
		{"/api/v1/tables/backups.csv", 200},
		{"/api/v1/reports/netPolicies", 200},
		{"/api/v1/tables/netPolicies.csv", 200},
		{"/api/v1/tables/capacity.csv", 200},
		{"/api/v1/tables/drain", 200},
		{"/api/v1/tables/drainVMs.csv", 200},
		{"/api/v1/reports/showback?currency=USD&vcpu=10&memory=2&storage=0.5", 400},
		{"/api/v1/reports/showback?vcpu=-1", 400},
		{"/api/v1/reports/nope", 404},
		{"/api/v1/tables/rightsize", 200},
		{"/api/v1/tables/licence.csv", 200},
		{"/api/v1/tables/vms?q=status:running+-ns:dev+colour:red", 200},
		{"/api/v1/views/check?table=vms&q=status:running&filter=vcpus:gte:2&sort=memory:desc&columns=name,memory&pageSize=50", 200},
		{"/api/v1/views/check?table=vms&filter=colour:eq:red&pageSize=9000", 200},
		{"/api/v1/views/check?table=nope", 200},
		{"/api/v1/search?q=etl-01", 200},
		{"/api/v1/search?q=zzzzqq", 200},
		{"/api/v1/search?q=a", 400},
		{"/api/v1/export.xlsx", 200},
		{"/api/v1/export.xlsx?layout=native", 200},
		{"/api/v1/export.xlsx?layout=rvtools", 200},
		{"/api/v1/export.xlsx?layout=other", 400},
		{"/api/v1/health", 200},
		{"/api/v1/health?severity=error&kind=vm&ns=prod", 200},
		{"/api/v1/vms/prod/web-01", 200},
		{"/api/v1/vms/prod/nope", 404},
		{"/api/v1/vms/prod/web-01/metrics", 200},
		{"/api/v1/vms/prod/web-01/metrics?range=7d", 200},
		{"/api/v1/vms/prod/nope/metrics", 404},
		{"/api/v1/vms/prod/web-01/guest", 200},
		{"/api/v1/vms/prod/report-01/guest", 200},
		{"/api/v1/vms/prod/nope/guest", 404},
		{"/api/v1/vms/prod/web-01/activity", 200},
		{"/api/v1/vms/prod/nope/activity", 404},
		{"/api/v1/vms/prod/web-01/findings", 200},
		{"/api/v1/vms/prod/nope/findings", 404},
		{"/api/v1/vms/prod/web-01/diagnostics", 200},
		{"/api/v1/vms/prod/nope/diagnostics", 404},
		{"/api/v1/nodes/node-1/findings", 200},
		{"/api/v1/nodes/nope/findings", 404},
		{"/api/v1/nodes/node-1/diagnostics", 200},
		{"/api/v1/nodes/nope/diagnostics", 404},
		{"/api/v1/storageclasses/ocs-storagecluster-cephfs/findings", 200},
		{"/api/v1/storageclasses/nope/findings", 404},
		{"/api/v1/topology/overview", 200},
		{"/api/v1/topology/node?focus=node-1", 200},
		{"/api/v1/topology/node?focus=node-1&group=prod", 200},
		{"/api/v1/topology/vm?focus=prod/web-01", 200},
		{"/api/v1/topology/vm", 400},
		{"/api/v1/topology/vm?focus=prod/nope", 404},
		{"/api/v1/help", 200},
		{"/healthz", 200},
		{"/readyz", 200},
	}
	covered := map[string]bool{}
	for _, c := range requests {
		req := httptest.NewRequest(http.MethodGet, c.url, nil)
		route, params, err := findRoute(doc, router, req)
		if err != nil {
			t.Errorf("%s: the contract has no such route: %v", c.url, err)
			continue
		}
		covered[route.Path] = true
		in := &openapi3filter.RequestValidationInput{Request: req, PathParams: params, Route: route}
		if err := openapi3filter.ValidateRequest(context.Background(), in); err != nil {
			t.Errorf("%s: request does not match the contract: %v", c.url, err)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != c.status {
			t.Errorf("%s: status %d, want %d", c.url, rec.Code, c.status)
		}
		body, _ := io.ReadAll(bytes.NewReader(rec.Body.Bytes()))
		out := &openapi3filter.ResponseValidationInput{
			RequestValidationInput: in, Status: rec.Code, Header: rec.Header(),
			Options: &openapi3filter.Options{IncludeResponseStatus: true},
		}
		out.SetBodyBytes(body)
		if err := openapi3filter.ValidateResponse(context.Background(), out); err != nil {
			t.Errorf("%s: response does not match the contract: %v\n%.200s", c.url, err, body)
		}
	}
	var missing []string
	for p := range doc.Paths.Map() {
		if !covered[p] && !slices.Contains(signInPaths, p) && !slices.Contains(inventoryPaths, p) && !slices.Contains(migrationPaths, p) && !slices.Contains(checkupPaths, p) && !slices.Contains(severalClusterPaths, p) && p != diffPath && p != exportPath && p != mcpPath {
			missing = append(missing, p)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Errorf("contract paths no request exercises: %v", missing)
	}
}

// The router cannot tell /tables/{id} from /tables/{id}.csv (it reads "vms.csv"
// as the id), so a .csv request is matched to its path by hand.
func findRoute(doc *openapi3.T, router routers.Router, req *http.Request) (*routers.Route, map[string]string, error) {
	const csvPath = "/api/v1/tables/{id}.csv"
	if id, ok := strings.CutPrefix(req.URL.Path, "/api/v1/tables/"); ok && strings.HasSuffix(id, ".csv") {
		item := doc.Paths.Find(csvPath)
		return &routers.Route{Spec: doc, Path: csvPath, PathItem: item, Method: req.Method, Operation: item.Get},
			map[string]string{"id": strings.TrimSuffix(id, ".csv")}, nil
	}
	return router.FindRoute(req)
}
