package main

import (
	"io/fs"
	"net/http"

	docs "github.com/neil1taylor/virtlens/docs/manual"
	"github.com/neil1taylor/virtlens/internal/manual"
)

// manualHandlers are the manual built into this binary, for /docs, and the help map that says which page of it
// explains each page of the application, for /api/v1/help. It reads the pages when the program starts and fails
// then, with the page and the problem, if one is wrong or the map names a page that is not there; the tests load
// the same pages, so a release cannot.
func manualHandlers() (manualPages, help http.Handler, err error) {
	m, err := manual.Load(docs.Files(), manual.Options{Version: version})
	if err != nil {
		return nil, nil, err
	}
	slugs, err := fs.ReadFile(docs.Files(), "reference/slugs.json")
	if err != nil {
		return nil, nil, err
	}
	h, err := m.Help(slugs)
	if err != nil {
		return nil, nil, err
	}
	return m.Handler(), h.Handler(), nil
}
