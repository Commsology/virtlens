package reports_test

import (
	"testing"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/reports"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// For each report, the headline cards that count what is in one kind. A kind the collector stopped reading for size
// (or that was refused) is not known, so these cards must show no number: a count of nothing read is not zero.
var cardsOf = map[string]struct{ vms, nodes []string }{
	reports.Rightsize:   {vms: []string{"*"}},
	reports.Licence:     {vms: []string{"windows-vms", "windows-vcpus", "rhel-vms"}, nodes: []string{"nodes", "cores", "sockets"}},
	reports.Showback:    {vms: []string{"*"}},
	reports.Capacity:    {nodes: []string{"*"}},
	reports.Drain:       {nodes: []string{"*"}},
	reports.Backups:     {vms: []string{"*"}},
	reports.NetPolicies: {vms: []string{"*"}},
	reports.DRStatus:    {vms: []string{"*"}},
	reports.Access:      {},
}

func cappedSnapshot(resource string) *snapshot.Snapshot {
	s := demo.Snapshot()
	s.Scope.Refusals = []snapshot.Refusal{{Resource: resource, Verb: "list", Capped: 50000}}
	delete(s.Objects, resource)
	return s
}

func TestNoReportCardShowsANumberFromAKindThatWasStoppedForSize(t *testing.T) {
	for _, id := range []string{reports.Rightsize, reports.Licence, reports.Showback, reports.Capacity, reports.Drain, reports.Backups, reports.NetPolicies, reports.DRStatus, reports.Access} {
		for resource, pick := range map[string]func(struct{ vms, nodes []string }) []string{
			snapshot.ResVMs:   func(c struct{ vms, nodes []string }) []string { return c.vms },
			snapshot.ResNodes: func(c struct{ vms, nodes []string }) []string { return c.nodes },
		} {
			r, ok := reports.Build(cappedSnapshot(resource), id, reports.Rates{})
			if !ok {
				t.Fatalf("no %s report", id)
			}
			wanted := pick(cardsOf[id])
			for _, c := range r.Summary.Cards {
				in := false
				for _, w := range wanted {
					in = in || w == "*" || w == c.ID
				}
				if in && c.Value != nil {
					t.Errorf("%s with %s capped: card %q shows %d", id, resource, c.ID, *c.Value)
				}
				if in && c.Value == nil && c.Reason == "" {
					t.Errorf("%s with %s capped: card %q is not known and does not say why", id, resource, c.ID)
				}
			}
		}
	}
}
