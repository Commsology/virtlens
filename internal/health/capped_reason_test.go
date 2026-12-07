package health_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/health"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// A kind the collector stopped reading because it held too many objects is not known, and a check that needed it
// says so; it must never say the person's rights were the reason.
func TestChecksThatNeededACappedKindSayItWasCappedNotThatRightsAreMissing(t *testing.T) {
	s := demo.Snapshot()
	s.Scope.Refusals = []snapshot.Refusal{{Resource: snapshot.ResNodes, Verb: "list", Capped: 50000, Why: "not complete: more than 50000 objects"}}
	delete(s.Objects, snapshot.ResNodes)
	text := strings.Join(health.Run(s).Notices, "\n")
	if !strings.Contains(text, "has more than 50000 objects, so VirtLens stopped reading it") {
		t.Errorf("no notice says the nodes were capped:\n%s", text)
	}
	if strings.Contains(text, "your rights do not allow listing nodes") || strings.Contains(text, "your rights do not allow listing node network") {
		t.Errorf("a notice blames the person's rights for a cap:\n%s", text)
	}
}
