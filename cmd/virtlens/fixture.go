package main

import (
	"fmt"
	"net/http"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/httpapi"
	"github.com/neil1taylor/virtlens/web"
)

// fixtureHandler serves the bundle at path read-only, the way demo mode serves
// its sample cluster: no sign-in, and the snapshot is fixed.
func fixtureHandler(path string) (http.Handler, error) {
	b, err := fixtures.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("--fixture: %w", err)
	}
	static, err := web.Dist()
	if err != nil {
		return nil, err
	}
	manual, help, err := manualHandlers()
	if err != nil {
		return nil, err
	}
	return httpapi.New(httpapi.Config{Static: static, Cluster: demo.ClusterInfo{Name: b.Meta.ClusterName}, Snapshot: b.Snapshot(), Version: version, Manual: manual, Help: help, LoopbackHostOnly: true, Logger: newLogger()}), nil
}
