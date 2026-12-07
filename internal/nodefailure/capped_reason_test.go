package nodefailure_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/nodefailure"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func TestAWorkersCoverageSaysWhenTheChecksWereCappedNotThatRightsAreMissing(t *testing.T) {
	s := &snapshot.Snapshot{Scope: snapshot.Scope{FullRead: true, Refusals: []snapshot.Refusal{{Resource: snapshot.ResNodeHealthChecks, Verb: "list", Capped: 50000}}},
		Objects: map[string][]snapshot.Object{snapshot.ResNodes: {{"metadata": map[string]any{"name": "w1", "labels": map[string]any{"node-role.kubernetes.io/worker": ""}}}}}}
	a := nodefailure.Assess(s)
	if len(a.Workers) != 1 {
		t.Fatalf("%+v", a.Workers)
	}
	why := a.Workers[0].Reason
	if !strings.Contains(why, "more than 50000 objects, so VirtLens stopped reading it") || strings.Contains(why, "rights") {
		t.Errorf("%q", why)
	}
}
