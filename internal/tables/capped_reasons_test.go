package tables_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func TestTablesNameACapNotRightsWhenAKindWasStoppedForSize(t *testing.T) {
	c := remediationCluster()
	c.scope = snapshot.Scope{FullRead: true, Refusals: []snapshot.Refusal{{Resource: rNHC, Verb: "list", Capped: 50000}}}
	msg := c.state(t, "nodeRemediation").Message
	if !strings.Contains(msg, "more than 50000 objects, so VirtLens stopped reading it") || strings.Contains(msg, "rights") {
		t.Errorf("%q", msg)
	}
}
