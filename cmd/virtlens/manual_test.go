package main

import (
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/fixtures"
)

// Every way the program serves the web interface serves its own manual, whose footer names this build's version.
func TestTheBinaryServesItsManualAtDocsWhichNamesTheVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "b.tar.gz")
	if err := fixtures.WriteFile(path, demo.Bundle(demo.DefaultSeed)); err != nil {
		t.Fatal(err)
	}
	h, err := fixtureHandler(path)
	if err != nil {
		t.Fatal(err)
	}
	rec := newRecorder()
	h.ServeHTTP(rec, mustGet(t, "/docs/"))
	body, _ := io.ReadAll(rec.Body)
	if rec.Code != http.StatusOK || !strings.Contains(string(body), "What VirtLens is") || !strings.Contains(string(body), "VirtLens "+version) {
		t.Fatalf("%d %.300s", rec.Code, body)
	}
	m, _, err := manualHandlers()
	if err != nil {
		t.Fatal(err)
	}
	rec = newRecorder()
	m.ServeHTTP(rec, mustGet(t, "/docs/search?q=cluster"))
	if rec.Code != http.StatusOK {
		t.Fatalf("search: %d", rec.Code)
	}
}

// Every way the program serves the web interface also answers the help map the Help links read, and the map names
// only pages that the manual it serves has.
func TestTheBinaryAnswersTheHelpMapAndEveryPageItNamesIsServed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "b.tar.gz")
	if err := fixtures.WriteFile(path, demo.Bundle(demo.DefaultSeed)); err != nil {
		t.Fatal(err)
	}
	h, err := fixtureHandler(path)
	if err != nil {
		t.Fatal(err)
	}
	rec := newRecorder()
	h.ServeHTTP(rec, mustGet(t, "/api/v1/help"))
	var help struct {
		Tables map[string]struct{ Path string } `json:"tables"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&help); err != nil || rec.Code != http.StatusOK || help.Tables["vms"].Path != "/docs/table-vms" {
		t.Fatalf("%d %v %+v", rec.Code, err, help)
	}
	rec = newRecorder()
	h.ServeHTTP(rec, mustGet(t, help.Tables["vms"].Path))
	if rec.Code != http.StatusOK {
		t.Fatalf("the page the help map names: %d", rec.Code)
	}
}
