package reports_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/reports"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// The Access report reads role bindings; when they were stopped for size its Not known sentence says so and does
// not blame the person's rights.
func TestTheAccessReportNamesTheCapWhenBindingsWereStoppedForSize(t *testing.T) {
	s := demo.Snapshot()
	s.Scope.Refusals = []snapshot.Refusal{
		{Resource: snapshot.ResRoleBindings, Verb: "list", Capped: 50000},
		{Resource: snapshot.ResClusterRoleBindings, Verb: "list", Capped: 50000},
	}
	delete(s.Objects, snapshot.ResRoleBindings)
	delete(s.Objects, snapshot.ResClusterRoleBindings)
	b, ok := reports.Build(s, "access", reports.Rates{})
	if !ok {
		t.Fatal("no access report")
	}
	j, _ := json.Marshal(b)
	text := string(j)
	if !strings.Contains(text, "more than 50000 objects, so VirtLens stopped reading it") || strings.Contains(text, "your rights do not allow listing") {
		t.Errorf("%s", text)
	}
}
