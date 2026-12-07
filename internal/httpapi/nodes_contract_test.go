package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers/legacy"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/httpapi"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func nodesHandler() http.Handler {
	return httpapi.New(httpapi.Config{
		Static: fstest.MapFS{"index.html": {Data: []byte("x")}}, Cluster: demo.Cluster(), Snapshot: demo.Generate(demo.DefaultSeed),
	})
}

// The nodes table brings column types and a link target the contract did not
// have; every one of its answers is checked against the contract.
func TestTheNodesTableAnswersMatchTheContract(t *testing.T) {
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
		"/api/v1/tables", "/api/v1/tables/nodes", "/api/v1/tables/nodes?filter=name:eq:node-1",
		"/api/v1/tables/nodes?filter=cpuOvercommit:gte:0.5&sort=cpuOvercommit:desc", "/api/v1/tables/nodes.csv",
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

func TestTheTablesListSaysWhereALinkColumnLeads(t *testing.T) {
	rec := httptest.NewRecorder()
	nodesHandler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/tables", nil))
	var body struct {
		Tables []struct {
			ID      string `json:"id"`
			Columns []struct {
				Key        string `json:"key"`
				Type       string `json:"type"`
				LinkTable  string `json:"linkTable"`
				LinkColumn string `json:"linkColumn"`
			} `json:"columns"`
		} `json:"tables"`
	}
	if err := json.NewDecoder(bytes.NewReader(rec.Body.Bytes())).Decode(&body); err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, tbl := range body.Tables {
		for _, c := range tbl.Columns {
			if tbl.ID == "vms" && c.Key == "node" {
				found = c.Type == "link" && c.LinkTable == "nodes" && c.LinkColumn == "name"
			}
		}
	}
	if !found {
		t.Fatalf("the VMs table's node column does not carry its link target: %s", rec.Body.Bytes())
	}
}

func TestAnUnreadableNodesListIsARefusedStateNamingTheNodesPermission(t *testing.T) {
	s := demo.Generate(demo.DefaultSeed)
	s.Objects["nodes"] = nil
	s.Scope.Refusals = append(s.Scope.Refusals, refusal("nodes"))
	h := httpapi.New(httpapi.Config{Static: fstest.MapFS{"index.html": {Data: []byte("x")}}, Cluster: demo.Cluster(), Snapshot: s})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/tables/nodes", nil))
	body, _ := io.ReadAll(rec.Body)
	var out struct {
		State        string `json:"state"`
		StateMessage string `json:"stateMessage"`
		Total        int    `json:"total"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatal(err)
	}
	if out.State != "refused" || !strings.Contains(out.StateMessage, "listing nodes") || out.Total != 0 {
		t.Fatalf("%s", body)
	}
}

func refusal(resource string) snapshot.Refusal {
	return snapshot.Refusal{Resource: resource, Verb: "list", Role: "Ask for a cluster role that allows only: list " + resource + "."}
}
