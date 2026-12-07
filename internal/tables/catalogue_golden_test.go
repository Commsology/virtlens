package tables_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

var catalogueTables = []string{"templates", "quotas", "limits", "migrations", "mtv", "events", "operators"}

func catGolden(t *testing.T, id string, s *snapshot.Snapshot) []byte {
	t.Helper()
	tbl := catTable(t, id)
	st := tbl.State(s)
	out := struct {
		State, Message string
		Rows           []tables.Row
	}{st.Kind, st.Message, tbl.Rows(s)}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	if err := enc.Encode(out); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// Which edge bundle exercises which tables.
var catalogueEdges = map[string][]string{
	"template-usage":     {"templates"},
	"quota-states":       {"quotas", "limits"},
	"event-window":       {"events"},
	"migration-failures": {"migrations"},
	"mtv-states":         {"mtv"},
	"operator-states":    {"operators"},
}

func TestTheCatalogueTablesMatchTheirGoldenFilesOnEveryBundle(t *testing.T) {
	lab, err := fixtures.ReadFile("../../fixtures/lab-2026-11-21.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	demoBundle, err := fixtures.ReadFile("../../fixtures/demo/demo.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	type tc struct {
		table, name string
		s           *snapshot.Snapshot
	}
	var cases []tc
	for _, id := range catalogueTables {
		cases = append(cases, tc{id, "demo", demoBundle.Snapshot()}, tc{id, "lab", lab.Snapshot()})
	}
	for edge, ids := range catalogueEdges {
		for _, id := range ids {
			cases = append(cases, tc{id, "edge-" + edge, netEdge(t, edge).Snapshot()})
		}
	}
	for _, c := range cases {
		path := filepath.Join("testdata", "golden", c.table+"-"+c.name+".json")
		got := catGolden(t, c.table, c.s)
		if os.Getenv("UPDATE_GOLDEN") != "" {
			if err := os.WriteFile(path, got, 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("%s: %v (run UPDATE_GOLDEN=1 go test ./internal/tables, and review the file)", path, err)
			continue
		}
		if !bytes.Equal(got, want) {
			t.Errorf("%s differs from %s; if the change is intended run UPDATE_GOLDEN=1 go test ./internal/tables and review the diff", c.table, path)
		}
	}
}

// What the lab bundle holds of the catalogue kinds, counted in the raw files of
// the bundle (21 November 2026 recapture, 70 kinds): 77 templates, 65 cluster
// instance types, 54 cluster preferences and no namespaced ones; the ten
// platform components and 20 ClusterServiceVersions; one resource quota with
// five resources, all with hard 0; two MTV providers and no plan or run; no
// limit range and no live migration object; no event (the lab held none when it was read: the cluster
// keeps events for an hour).
func TestTheLabBundleCatalogueTablesMatchTheRawObjects(t *testing.T) {
	lab, err := fixtures.ReadFile("../../fixtures/lab-2026-11-21.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	s := lab.Snapshot()
	count := func(rows []tables.Row, key string) map[string]int {
		out := map[string]int{}
		for _, r := range rows {
			out[fmt.Sprint(r.Cells[key])]++
		}
		return out
	}
	want := map[string]int{"templates": 196, "operators": 34, "quotas": 5, "mtv": 2, "limits": 0, "events": 0, "migrations": 0}
	for _, id := range catalogueTables {
		rows := catTable(t, id).Rows(s)
		if len(rows) != want[id] {
			t.Errorf("%s has %d rows, want %d", id, len(rows), want[id])
		}
		switch id {
		case "templates":
			k := count(rows, "kind")
			if k["Template"] != 77 || k["Cluster instance type"] != 65 || k["Cluster preference"] != 54 || len(k) != 3 {
				t.Errorf("kinds %v", k)
			}
			for _, r := range rows {
				if r.Cells["usedBy"] == nil {
					t.Errorf("%s: the VMs of a full-read capture were all read, so the count is known", r.ID)
				}
			}
			// 10 VMs name u1.medium and fedora, one names u1.xlarge and windows.2k22.virtio.
			for id, n := range map[string]int64{"ClusterInstanceType/u1.medium": 10, "ClusterInstanceType/u1.xlarge": 1, "ClusterPreference/fedora": 10, "ClusterPreference/windows.2k22.virtio": 1} {
				for _, r := range rows {
					if r.ID == id && r.Cells["usedBy"] != n {
						t.Errorf("%s usedBy %v, want %d", id, r.Cells["usedBy"], n)
					}
				}
			}
		case "operators":
			if k := count(rows, "kind"); k["ClusterServiceVersion"] != 20 {
				t.Errorf("kinds %v", k)
			}
			// Raw: every component but two has an object. HostPathProvisioner is served
			// with no object; KubeDescheduler is in the bundle's missing list.
			wantInstalled := map[string]string{"HyperConverged": "Installed", "KubeVirt": "Installed", "CDI": "Installed", "SSP": "Installed",
				"NetworkAddonsConfig": "Installed", "HostPathProvisioner": "No instance", "ForkliftController": "Installed",
				"DataProtectionApplication": "Installed", "NMState": "Installed", "Descheduler": "Not installed"}
			for _, r := range rows {
				if w, ok := wantInstalled[fmt.Sprint(r.Cells["kind"])]; ok && r.Cells["installed"] != w {
					t.Errorf("%s: %v, want %s", r.ID, r.Cells["installed"], w)
				}
				if r.Cells["kind"] == "HyperConverged" && (r.Cells["version"] != "4.21.17" || r.Cells["status"] != "Available") {
					t.Errorf("HyperConverged: version %v status %v", r.Cells["version"], r.Cells["status"])
				}
				if r.Cells["kind"] == "ForkliftController" && r.Cells["version"] != "2.12.10" {
					t.Errorf("ForkliftController version %v", r.Cells["version"])
				}
			}
		case "quotas":
			for _, r := range rows {
				if r.Cells["hard"] != "0" || r.Cells["used"] != "0" || r.Cells["percent"] != nil {
					t.Errorf("%s: hard %v used %v percent %v: a hard of 0 has no percentage", r.ID, r.Cells["hard"], r.Cells["used"], r.Cells["percent"])
				}
			}
		case "mtv":
			if k := count(rows, "kind"); k["Provider"] != 2 {
				t.Errorf("kinds %v", k)
			}
			if k := count(rows, "sourceType"); k["openshift"] != 1 || k["vsphere"] != 1 {
				t.Errorf("source types %v", k)
			}
		}
	}
}

func catEdgeRows(t *testing.T, edge, table string) map[string]map[string]tables.Cell {
	t.Helper()
	out := map[string]map[string]tables.Cell{}
	for _, r := range catTable(t, table).Rows(netEdge(t, edge).Snapshot()) {
		out[r.ID] = r.Cells
	}
	return out
}

func TestTheTemplateUsageEdgeBundleMatchesTheHandCalculation(t *testing.T) {
	catWant(t, "templates", catEdgeRows(t, "template-usage", "templates"), map[string]map[string]tables.Cell{
		"Template/openshift/rhel9-server-small":  {"vcpus": int64(2), "memory": gi(4), "usedBy": int64(2), "deprecated": "No"},
		"Template/openshift/centos7-server-tiny": {"vcpus": int64(1), "deprecated": "Yes", "usedBy": int64(0)},
		"Template/prod/payroll-base":             {"usedBy": int64(1)},
		"ClusterInstanceType/u1.medium":          {"usedBy": int64(2)},
		"InstanceType/dev/small-custom":          {"usedBy": int64(1)}, "InstanceType/data/small-custom": {"usedBy": int64(0)},
		"ClusterPreference/rhel.9": {"usedBy": int64(1)}, "Preference/dev/rhel.9": {"usedBy": int64(1)},
	})
}

func TestTheQuotaStatesEdgeBundleMatchesTheHandCalculation(t *testing.T) {
	q := catEdgeRows(t, "quota-states", "quotas")
	catWant(t, "quotas", q, map[string]map[string]tables.Cell{
		"prod/compute/cpu": {"percent": int64(2500)}, "prod/compute/pods": {"percent": int64(12500)}, "prod/compute/count/virtualmachines.kubevirt.io": {"percent": int64(3000)},
		"prod/compute/requests.storage": {"percent": nil}, "dev/new/cpu": {"used": nil, "percent": nil}, "dev/half/cpu": {"percent": int64(2500)}, "dev/empty": {"resource": nil},
	})
	if len(q) != 10 {
		t.Errorf("%d quota rows, want 10", len(q))
	}
	if l := catEdgeRows(t, "quota-states", "limits"); len(l) != 4 {
		t.Errorf("%d limit rows, want 4", len(l))
	}
}

func TestTheEventWindowEdgeBundleMatchesTheHandCalculation(t *testing.T) {
	s := netEdge(t, "event-window").Snapshot()
	var ids []string
	for _, r := range catTable(t, "events").Rows(s) {
		ids = append(ids, r.ID)
	}
	want := []string{"prod/new", "prod/migration", "prod/pod", "prod/mid", "prod/edge", "prod/no-time"}
	if len(ids) != len(want) {
		t.Fatalf("rows %v, want %v", ids, want)
	}
	for i := range want {
		if ids[i] != want[i] {
			t.Fatalf("rows %v, want %v", ids, want)
		}
	}
	rows := catEdgeRows(t, "event-window", "events")
	catWant(t, "events", rows, map[string]map[string]tables.Cell{
		"prod/migration": {"vm": "a", "time": "2026-11-19T08:45:00Z", "count": int64(9)},
		"prod/pod":       {"vm": "my-vm-with-dashes", "message": "dial tcp [address]: connect: connection refused", "source": "kubelet (node-1)"},
	})
}

func TestTheMigrationFailuresEdgeBundleMatchesTheHandCalculation(t *testing.T) {
	catWant(t, "migrations", catEdgeRows(t, "migration-failures", "migrations"), map[string]map[string]tables.Cell{
		"prod/kubevirt-evacuation-a1":      {"duration": int64(40), "reason": "Evacuation", "failures": int64(0)},
		"prod/kubevirt-migrate-vm-b2":      {"end": nil, "duration": nil, "reason": "Manual"},
		"prod/kubevirt-workload-update-c3": {"duration": nil, "start": "2026-11-19T08:00:00Z", "end": "2026-11-19T08:03:00Z", "startBasis": "first phase change (includes queued time)", "sourceNode": nil, "reason": "Workload update"},
		"prod/m1":                          {"duration": int64(300), "startBasis": "source node", "failures": int64(3), "attempts": int64(3)},
		"prod/m2":                          {"failures": int64(3), "failureReason": "dial tcp [address]: i/o timeout"},
		"prod/m3":                          {"failures": int64(3), "failureReason": nil},
		"edge/m4":                          {"failures": int64(1), "attempts": int64(1)},
		"prod/kubevirt-migrate-vm-x1":      {"crossCluster": "Yes"},
	})
}

func TestTheMTVStatesEdgeBundleMatchesTheHandCalculation(t *testing.T) {
	catWant(t, "mtv", catEdgeRows(t, "mtv-states", "mtv"), map[string]map[string]tables.Cell{
		"Plan/openshift-mtv/wave-1": {"phase": "Succeeded", "vmCount": int64(3), "succeeded": int64(2), "failed": int64(1), "migrations": int64(2), "warm": "Yes", "sourceType": "vsphere", "message": "see the MTV plan in the console for details"},
		"Plan/openshift-mtv/wave-2": {"phase": "Ready", "succeeded": nil, "failed": nil, "migrations": int64(0)},
		"Plan/openshift-mtv/wave-3": {"phase": "Running", "succeeded": int64(0), "failed": int64(0)},
		"Plan/openshift-mtv/wave-4": {"phase": "Failed", "failed": int64(1)}, "Plan/openshift-mtv/wave-5": {"phase": "Canceled"},
		"Plan/openshift-mtv/wave-6":          {"phase": "Not ready", "message": "see the MTV plan in the console for details"},
		"Migration/openshift-mtv/wave-1-abc": {"phase": "Failed", "vmCount": int64(2), "succeeded": int64(1), "failed": int64(1)},
		"Provider/openshift-mtv/broken":      {"phase": "ConnectionFailed", "message": "see the MTV plan in the console for details"},
	})
}

func TestTheOperatorStatesEdgeBundleMatchesTheHandCalculation(t *testing.T) {
	catWant(t, "operators", catEdgeRows(t, "operator-states", "operators"), map[string]map[string]tables.Cell{
		"Operator/HyperConverged/openshift-cnv/kubevirt-hyperconverged":    {"version": "4.21.17", "status": "Available", "message": nil},
		"Operator/KubeVirt/openshift-cnv/kubevirt-kubevirt-hyperconverged": {"status": "Progressing", "message": "updating [address]"},
		"Operator/CDI/cdi-kubevirt-hyperconverged":                         {"status": "Degraded", "message": "cdi-deployment is degraded"},
		"Operator/SSP/openshift-cnv/ssp-kubevirt-hyperconverged":           {"status": "Unavailable"},
		"Operator/ForkliftController/openshift-mtv/forklift-controller":    {"status": nil, "version": "2.10.1"},
		"Operator/DataProtectionApplication":                               {"installed": "Not installed"}, "Operator/Descheduler": {"installed": "Not installed"},
		"Operator/NMState":                           {"installed": "No instance"},
		"CSV/openshift-storage/odf-operator.v4.21.0": {"status": "Degraded"},
	})
}
