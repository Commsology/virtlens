package snapshot_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func TestAReasonSaysTheListWasCappedNotThatRightsAreMissing(t *testing.T) {
	capped := &snapshot.Snapshot{Scope: snapshot.Scope{FullRead: true, Refusals: []snapshot.Refusal{{Resource: "nodes", Verb: "list", Capped: 50000}}}}
	got := capped.NotListedBecause("nodes", "your rights do not allow listing nodes")
	if got != "the list of nodes has more than 50000 objects, so VirtLens stopped reading it" {
		t.Errorf("%q", got)
	}
	if got := capped.NotListedBecause("nodes", "Your rights do not allow listing nodes"); !strings.HasPrefix(got, "The list of nodes has more than 50000 objects") {
		t.Errorf("a reason that starts a sentence keeps its capital: %q", got)
	}
	refused := &snapshot.Snapshot{Scope: snapshot.Scope{FullRead: true, Refusals: []snapshot.Refusal{{Resource: "nodes", Verb: "list"}}}}
	if got := refused.NotListedBecause("nodes", "your rights do not allow listing nodes"); got != "your rights do not allow listing nodes" {
		t.Errorf("a refusal keeps the words it had: %q", got)
	}
	if got := (*snapshot.Snapshot)(nil).NotListedBecause("nodes", "x"); got != "x" {
		t.Errorf("%q", got)
	}
}
