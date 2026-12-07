package metrics_test

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/metrics/fakeprom"
)

func recorded() *metrics.Sample {
	return metrics.FromRecorded(map[string]json.RawMessage{
		"vmi-info":           fakeprom.Vector([]string{"namespace", "app", "2"}),
		"node-cpu-present":   fakeprom.Vector([]string{"3"}),
		"m1-cpu-used":        fakeprom.Vector([]string{"namespace", "app", "name", "web", "0.25"}, []string{"namespace", "app", "name", "idle", "0"}),
		"m2-cpu-ready":       fakeprom.Vector([]string{"namespace", "app", "name", "web", "1.5"}),
		"m3-mem-used":        fakeprom.Vector([]string{"namespace", "app", "name", "web", "1073741824"}),
		"m3-mem-resident":    fakeprom.Vector([]string{"namespace", "app", "name", "web", "2147483648"}, []string{"namespace", "app", "name", "nobal", "536870912"}),
		"m4-net-rx":          fakeprom.Vector([]string{"namespace", "app", "name", "web", "interface", "default", "2048"}),
		"m6-iops-read":       fakeprom.Vector([]string{"namespace", "app", "name", "web", "drive", "rootdisk", "120"}, []string{"namespace", "app", "name", "web", "drive", "logs", "0.4"}),
		"m7-latency-read":    fakeprom.Vector([]string{"namespace", "app", "name", "web", "drive", "rootdisk", "2.5"}, []string{"namespace", "app", "name", "web", "drive", "logs", "7"}),
		"m11-node-cpu":       fakeprom.Vector([]string{"instance", "wkr-1", "0.3725"}, []string{"instance", "10.0.0.7:9100", "0.5"}),
		"m12-node-mem":       fakeprom.Vector([]string{"instance", "wkr-1", "NaN"}),
		"m16-pvc-used":       fakeprom.Vector([]string{"namespace", "app", "persistentvolumeclaim", "data", "5000"}),
		"m15-ceph-stored":    fakeprom.Vector([]string{"pool_id", "1", "300"}),
		"m15-ceph-max-avail": fakeprom.Vector([]string{"pool_id", "1", "700"}),
		"m15-ceph-metadata":  fakeprom.Vector([]string{"pool_id", "1", "name", "ocs-pool", "1"}),
	}, time.Unix(1700000000, 0))
}

func TestValuesAreReadByTheLabelsTheirQueryIsKeyedBy(t *testing.T) {
	s := recorded()
	check := func(name string, got float64, ok bool, want float64) {
		t.Helper()
		if !ok || math.Abs(got-want) > 1e-9 {
			t.Errorf("%s = %v (known %v), want %v", name, got, ok, want)
		}
	}
	v, ok := s.VM("m1-cpu-used", "app", "web")
	check("cpu", v, ok, 0.25)
	v, ok = s.VM("m2-cpu-ready", "app", "web")
	check("ready", v, ok, 1.5)
	v, ok = s.Drive("m6-iops-read", "app", "web", "rootdisk")
	check("iops", v, ok, 120)
	v, ok = s.Interface("m4-net-rx", "app", "web", "default")
	check("rx", v, ok, 2048)
	v, ok = s.PVC("m16-pvc-used", "app", "data")
	check("pvc", v, ok, 5000)
	v, ok = s.Node("m11-node-cpu", "wkr-1")
	check("node by name", v, ok, 0.3725)
	v, ok = s.Node("m11-node-cpu", "wkr-2", "10.0.0.7")
	check("node by address", v, ok, 0.5)
}

func TestAVMWithNoSeriesIsNotKnownNeverZero(t *testing.T) {
	s := recorded()
	if _, ok := s.VM("m1-cpu-used", "app", "ghost"); ok {
		t.Error("a VM with no series has a CPU value")
	}
	if v, ok := s.VM("m1-cpu-used", "app", "idle"); !ok || v != 0 {
		t.Error("a measured zero must stay a known zero")
	}
	if _, ok := s.VM("m4-net-rx", "app", "web"); ok {
		t.Error("a VM-keyed lookup must not match an interface-keyed query")
	}
	if _, ok := s.Node("m11-node-cpu", "nobody"); ok {
		t.Error("an unknown node has a value")
	}
	var none *metrics.Sample
	if _, ok := none.VM("m1-cpu-used", "app", "web"); ok {
		t.Error("a nil sample answers")
	}
}

func TestANotANumberAnswerIsNotKnown(t *testing.T) {
	if _, ok := recorded().Node("m12-node-mem", "wkr-1"); ok {
		t.Error("NaN was read as a value")
	}
}

func TestLatencyIsNotKnownWhenThatDrivesIopsAreBelowOne(t *testing.T) {
	s := recorded()
	if v, ok := s.Latency(metrics.Read, "app", "web", "rootdisk"); !ok || v != 2.5 {
		t.Errorf("busy drive: %v %v", v, ok)
	}
	if v, ok := s.Latency(metrics.Read, "app", "web", "logs"); ok {
		t.Errorf("0.4 IOPS gave a latency of %v", v)
	}
	if _, ok := s.Latency(metrics.Read, "app", "web", "nodrive"); ok {
		t.Error("a drive with no IOPS series has a latency")
	}
	if _, ok := s.Latency(metrics.Write, "app", "web", "rootdisk"); ok {
		t.Error("write latency without a write series")
	}
}

func TestMemoryUsedIsTheGuestsOwnFigureAndTheHostsResidentSizeIsSeparate(t *testing.T) {
	s := recorded()
	if v, ok := s.MemoryUsed("app", "web"); !ok || v != 1073741824 {
		t.Errorf("web: %v %v", v, ok)
	}
	if v, ok := s.MemoryResident("app", "web"); !ok || v != 2147483648 {
		t.Errorf("web resident: %v %v", v, ok)
	}
	if v, ok := s.MemoryUsed("app", "nobal"); ok {
		t.Errorf("no balloon stats must be not known, not the resident size: %v", v)
	}
	if v, ok := s.MemoryResident("app", "nobal"); !ok || v != 536870912 {
		t.Errorf("no balloon stats, resident: %v %v", v, ok)
	}
	if _, ok := s.MemoryUsed("app", "ghost"); ok {
		t.Error("no series at all must be not known")
	}
	if _, ok := s.MemoryResident("app", "ghost"); ok {
		t.Error("no series at all must be not known")
	}
}

func TestACephPoolIsFoundByTheNameInItsMetadataSeries(t *testing.T) {
	stored, avail, ok := recorded().CephPool("ocs-pool")
	if !ok || stored != 300 || avail != 700 {
		t.Errorf("%v %v %v", stored, avail, ok)
	}
	if _, _, ok := recorded().CephPool("other"); ok {
		t.Error("a pool with no metadata is known")
	}
}

func TestTheStateIsConnectedWhenBothCheckSeriesAreThere(t *testing.T) {
	s := recorded()
	if s.State != metrics.Connected {
		t.Fatalf("state %q: %s", s.State, s.Reason)
	}
}

func TestTheStateIsNoDataWhenTheClusterAnswersWithoutTheCheckSeries(t *testing.T) {
	for name, raw := range map[string]map[string]json.RawMessage{
		"no VMI info": {"vmi-info": fakeprom.Vector(), "node-cpu-present": fakeprom.Vector([]string{"3"})},
		"no node CPU": {"vmi-info": fakeprom.Vector([]string{"namespace", "app", "2"}), "node-cpu-present": fakeprom.Vector()},
	} {
		s := metrics.FromRecorded(raw, time.Now())
		if s.State != metrics.NoData || s.Reason == "" {
			t.Errorf("%s: state %q reason %q", name, s.State, s.Reason)
		}
	}
}

func TestACheckThatWasNotAskedDoesNotDecideTheState(t *testing.T) {
	// A namespace user cannot read node-exporter series, so only VMI info decides.
	s := metrics.FromRecorded(map[string]json.RawMessage{"vmi-info": fakeprom.Vector([]string{"namespace", "app", "2"})}, time.Now())
	if s.State != metrics.Connected {
		t.Fatalf("%q: %s", s.State, s.Reason)
	}
}

func TestAnUnreachableSampleKnowsNothingAndSaysWhy(t *testing.T) {
	s := metrics.NewUnreachable("Prometheus did not answer.")
	if s.State != metrics.Unreachable || s.Reason != "Prometheus did not answer." {
		t.Fatalf("%+v", s)
	}
	if _, ok := s.VM("m1-cpu-used", "app", "web"); ok {
		t.Error("an unreachable sample has values")
	}
}

func TestAVMTotalIsNotKnownWhenAnyOfItsDrivesOrInterfacesHasNoSeries(t *testing.T) {
	s := recorded()
	if v, ok := s.SumOver("m6-iops-read", "drive", "app", "web", []string{"rootdisk", "logs"}); !ok || math.Abs(v-120.4) > 1e-9 {
		t.Errorf("both drives have series: %v %v", v, ok)
	}
	if v, ok := s.SumOver("m6-iops-read", "drive", "app", "web", []string{"rootdisk", "logs", "cloudinit"}); ok {
		t.Errorf("a drive with no series gave a partial total of %v", v)
	}
	if _, ok := s.SumOver("m4-net-rx", "interface", "app", "web", []string{"default", "second"}); ok {
		t.Error("an interface with no series gave a partial total")
	}
	if _, ok := s.SumOver("m4-net-rx", "interface", "app", "web", nil); ok {
		t.Error("with no interfaces named nothing can be checked, so nothing is known")
	}
}

func TestAnInstanceAddressMatchesANodeAddressInAnySpellingOfIt(t *testing.T) {
	v := fakeprom.Vector
	s := metrics.FromRecorded(map[string]json.RawMessage{
		"m11-node-cpu": v([]string{"instance", "[2001:db8::1]:9100", "0.1"}, []string{"instance", "10.0.0.7:9100", "0.2"}, []string{"instance", "::ffff:10.0.0.8", "0.3"}),
	}, time.Now())
	for node, want := range map[string][]string{
		"a": {"2001:0db8:0000:0000:0000:0000:0000:0001"},
		"b": {"2001:DB8::1"},
		"c": {"10.0.0.7"},
		"d": {"::ffff:10.0.0.7"},
		"e": {"10.0.0.8"},
	} {
		if _, ok := s.Node("m11-node-cpu", node, want...); !ok {
			t.Errorf("node %s with address %v was not matched", node, want)
		}
	}
	if _, ok := s.Node("m11-node-cpu", "x", "10.0.0.70"); ok {
		t.Error("a different address matched")
	}
}

func TestALoadingSampleKnowsNothingAndSaysItIsLoading(t *testing.T) {
	s := metrics.NewLoading()
	if !s.Loading || !strings.Contains(s.Problem(), "loading") {
		t.Fatalf("%+v %q", s, s.Problem())
	}
	if _, ok := s.VM("m1-cpu-used", "app", "web"); ok {
		t.Error("a loading sample has values")
	}
}
