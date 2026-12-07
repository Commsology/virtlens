package metrics_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/metrics/fakeprom"
)

func TestTheDeprecatedMachineTypeQueryIsAFixedClusterWideTemplate(t *testing.T) {
	var found *metrics.Query
	for _, q := range metrics.Templates(sel(t, "")) {
		if q.ID == "m17-deprecated-machine-types" {
			q := q
			found = &q
		}
	}
	if found == nil {
		t.Fatal("no template m17-deprecated-machine-types")
	}
	if found.PromQL != "kubevirt_node_deprecated_machine_types" || !found.ClusterOnly {
		t.Errorf("query %q cluster-only %v", found.PromQL, found.ClusterOnly)
	}
	for _, q := range metrics.Templates(sel(t, "payroll-prod")) {
		if q.ID == "m17-deprecated-machine-types" {
			t.Error("a namespace user is asked a cluster-wide figure")
		}
	}
}

func TestDeprecatedMachineTypeIsKnownOnlyWhenTheFigureWasRead(t *testing.T) {
	asked := metrics.FromRecorded(map[string]json.RawMessage{
		"m17-deprecated-machine-types": fakeprom.Vector([]string{"machine_type", "pc-i440fx-rhel7.6.0", "node", "n1", "1"}),
	}, time.Unix(1700000000, 0))
	cases := []struct {
		name                      string
		s                         *metrics.Sample
		mt, node                  string
		wantDeprecated, wantKnown bool
	}{
		{"on its node", asked, "pc-i440fx-rhel7.6.0", "n1", true, true},
		{"on another node", asked, "pc-i440fx-rhel7.6.0", "n2", false, true},
		{"a stopped VM: any node", asked, "pc-i440fx-rhel7.6.0", "", true, true},
		{"a current type", asked, "pc-q35-rhel9.6.0", "n1", false, true},
		{"not asked", metrics.FromRecorded(map[string]json.RawMessage{}, time.Now()), "pc-i440fx-rhel7.6.0", "n1", false, false},
		{"no sample", nil, "pc-i440fx-rhel7.6.0", "n1", false, false},
		{"unreachable", metrics.NewUnreachable("no route"), "pc-i440fx-rhel7.6.0", "n1", false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d, k := c.s.DeprecatedMachineType(c.mt, c.node)
			if d != c.wantDeprecated || k != c.wantKnown {
				t.Errorf("deprecated %v known %v, want %v %v", d, k, c.wantDeprecated, c.wantKnown)
			}
		})
	}
}
