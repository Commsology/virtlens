package siterules

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/health"
	"github.com/neil1taylor/virtlens/internal/tables"
)

func TestTheExampleRulesLoadAndFindThingsInTheDemo(t *testing.T) {
	s, err := Load("../../examples/site-rules.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if p := s.Problems(); len(p) != 0 {
		t.Fatalf("problems = %+v", p)
	}
	health.SetSite(s)
	t.Cleanup(func() { health.SetSite(nil) })
	res := tables.HealthOf(demo.Snapshot())
	count := map[string]int{}
	for _, f := range res.Findings {
		if strings.HasPrefix(f.CheckID, "SITE-") {
			count[f.CheckID]++
		}
	}
	// The demo's VMs carry only an app label, so each lacks an owner label.
	if count["SITE-OWNER-LABEL"] != 50 {
		t.Errorf("owner-label found %d, want all 50 VMs", count["SITE-OWNER-LABEL"])
	}
	if count["SITE-GUEST-AGENT-REQUIRED"] != 2 {
		t.Errorf("guest-agent-required found %d, want the 2 running VMs whose agent is not connected (a third, etl-03, is not running)", count["SITE-GUEST-AGENT-REQUIRED"])
	}
	if count["SITE-VM-NAMING"] != 0 {
		t.Errorf("vm-naming found %d in the demo, whose names all follow the pattern", count["SITE-VM-NAMING"])
	}
}
