package health

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/metrics"
	"github.com/neil1taylor/virtlens/internal/metrics/fakeprom"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

var taken = time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)

func ago(d time.Duration) string { return taken.Add(-d).Format(time.RFC3339) }

// world is a small cluster in which every check passes: one running VM on one
// node, with everything the checks read. A case changes one thing and says what
// the check must then do.
type world struct {
	vm, vmi map[string]any
	extra   map[string][]snapshot.Object
	nodes   []snapshot.Object
	prom    map[string]json.RawMessage
	scope   snapshot.Scope
	missing []string
	// unread are kinds a recorded bundle never captured.
	unread []string
	nosamp bool
}

type M = map[string]any
type L = []any

func healthy() *world {
	w := &world{extra: map[string][]snapshot.Object{}}
	w.vm = M{
		"metadata": M{"namespace": "prod", "name": "web"},
		"spec": M{"runStrategy": "Always", "template": M{"metadata": M{"annotations": M{"vm.kubevirt.io/os": "rhel9"}}, "spec": M{
			"domain": M{
				"cpu":       M{"sockets": 1, "cores": 2, "threads": 1},
				"resources": M{"limits": M{"memory": "4Gi"}},
				"machine":   M{"type": "pc-q35-rhel9.6.0"},
				"devices": M{
					"disks":      L{M{"name": "root", "disk": M{"bus": "virtio"}}},
					"interfaces": L{M{"name": "default", "masquerade": M{}, "model": "virtio", "macAddress": "02:00:00:00:00:01"}},
					"rng":        M{},
				},
			},
			"networks": L{M{"name": "default", "pod": M{}}},
		}}},
		"status": M{"printableStatus": "Running", "conditions": L{M{"type": "Ready", "status": "True", "lastTransitionTime": ago(time.Hour)}}},
	}
	w.vmi = M{
		"metadata": M{"namespace": "prod", "name": "web"},
		"spec": M{"evictionStrategy": "LiveMigrate", "domain": M{
			"cpu":       M{"sockets": 1, "cores": 2, "threads": 1, "model": "host-model"},
			"devices":   M{"disks": L{M{"name": "root", "disk": M{"bus": "virtio"}}}, "interfaces": L{M{"name": "default", "model": "virtio", "macAddress": "02:00:00:00:00:01"}}, "rng": M{}},
			"resources": M{"limits": M{"memory": "4Gi"}},
		}, "networks": L{M{"name": "default", "pod": M{}}}},
		"status": M{
			"phase": "Running", "nodeName": "node-1",
			"currentCPUTopology": M{"sockets": 1, "cores": 2, "threads": 1},
			"machine":            M{"type": "pc-q35-rhel9.6.0"},
			"guestOSInfo":        M{"id": "rhel", "name": "Red Hat Enterprise Linux"},
			"interfaces":         L{M{"name": "default", "mac": "02:00:00:00:00:01", "ipAddress": "10.0.0.5"}},
			"conditions": L{
				M{"type": "Ready", "status": "True", "lastTransitionTime": ago(time.Hour)},
				M{"type": "LiveMigratable", "status": "True"},
				M{"type": "AgentConnected", "status": "True", "lastProbeTime": ago(time.Minute)},
			},
			"phaseTransitionTimestamps": L{M{"phase": "Running", "phaseTransitionTimestamp": ago(time.Hour)}},
		},
	}
	w.nodes = []snapshot.Object{{"metadata": M{"name": "node-1"}, "status": M{"allocatable": M{"cpu": "7910m"}, "conditions": L{
		M{"type": "Ready", "status": "True"}, M{"type": "MemoryPressure", "status": "False"},
		M{"type": "DiskPressure", "status": "False"}, M{"type": "PIDPressure", "status": "False"}}}}}
	// A snapshot of the VM an hour ago: the VM is protected.
	w.extra[snapshot.ResVMSnapshots] = []snapshot.Object{{"metadata": M{"namespace": "prod", "name": "web-daily", "creationTimestamp": ago(time.Hour)},
		"spec": M{"source": M{"apiGroup": "kubevirt.io", "kind": "VirtualMachine", "name": "web"}}, "status": M{"readyToUse": true, "creationTime": ago(time.Hour)}}}
	w.extra[snapshot.ResKubeVirt] = []snapshot.Object{{"metadata": M{"name": "kv", "namespace": "openshift-cnv"},
		"spec": M{"configuration": M{"evictionStrategy": "LiveMigrate", "cpuModel": ""}}}}
	// A check that selects every node and acts, so that the worker the VM runs on is covered (NR001).
	w.extra[snapshot.ResNodeHealthChecks] = []snapshot.Object{{"metadata": M{"name": "workers"}, "spec": M{"selector": M{},
		"remediationTemplate": M{"kind": "SelfNodeRemediationTemplate", "name": "snr", "namespace": "openshift-workload-availability"}}, "status": M{"phase": "Enabled"}}}
	w.extra[snapshot.ResNADs] = []snapshot.Object{{"metadata": M{"namespace": "prod", "name": "vlan10"}}}
	w.extra[snapshot.ResMonitoringConfig] = []snapshot.Object{monitoringConfig(true)}
	w.prom = map[string]json.RawMessage{
		"vmi-info":                     fakeprom.Vector([]string{"namespace", "prod", "1"}),
		"node-cpu-present":             fakeprom.Vector([]string{"3"}),
		"m2-cpu-ready":                 fakeprom.Vector([]string{"namespace", "prod", "name", "web", "1.5"}),
		"m6-iops-read":                 fakeprom.Vector([]string{"namespace", "prod", "name", "web", "drive", "root", "20"}),
		"m6-iops-write":                fakeprom.Vector([]string{"namespace", "prod", "name", "web", "drive", "root", "30"}),
		"m17-deprecated-machine-types": fakeprom.Vector([]string{"machine_type", "pc-i440fx-rhel7.6.0", "node", "node-1", "1"}),
		"m18-hco-health":               fakeprom.Vector([]string{"0"}),
		metrics.AlertsID:               json.RawMessage(`[]`),
		"m20-kubelet-client-cert":      fakeprom.Vector([]string{"node", "node-1", "2592000"}),
		"m21-kubelet-serving-cert":     fakeprom.Vector([]string{"node", "node-1", "2592000"}),
		"m22-apiserver-client-cert":    fakeprom.Vector([]string{"2592000"}),
	}
	return w
}

// snap builds the snapshot of the world.
func (w *world) snap() *snapshot.Snapshot {
	vm, vmi := snapshot.Object(w.vm), snapshot.Object(w.vmi)
	s := &snapshot.Snapshot{TakenAt: taken, Scope: w.scope, Missing: w.missing, Unread: w.unread, Objects: map[string][]snapshot.Object{}}
	if vm != nil {
		s.Objects[snapshot.ResVMs] = []snapshot.Object{vm}
	}
	if vmi != nil {
		s.Objects[snapshot.ResVMIs] = []snapshot.Object{vmi}
	}
	if w.nodes != nil {
		s.Objects[snapshot.ResNodes] = w.nodes
	}
	for k, v := range w.extra {
		s.Objects[k] = append(s.Objects[k], v...)
	}
	if !w.nosamp && w.prom != nil {
		s.Metrics = metrics.FromRecorded(w.prom, taken)
	}
	return s
}

// run is the result of one check on the world.
func (w *world) run(t *testing.T, id string) (findings []Finding, notices []string) {
	t.Helper()
	res := Run(w.snap())
	for _, f := range res.Findings {
		if f.CheckID == id {
			findings = append(findings, f)
		}
	}
	for _, n := range res.Notices {
		if contains(n, id) {
			notices = append(notices, n)
		}
	}
	return findings, notices
}

func contains(s, sub string) bool { return len(sub) > 0 && indexOf(s, sub) >= 0 }

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

// set puts value at the path of a nested map, making the maps on the way.
func set(root map[string]any, value any, path ...string) {
	cur := root
	for _, k := range path[:len(path)-1] {
		next, _ := cur[k].(map[string]any)
		if next == nil {
			next = map[string]any{}
			cur[k] = next
		}
		cur = next
	}
	cur[path[len(path)-1]] = value
}

func del(root map[string]any, path ...string) {
	cur := root
	for _, k := range path[:len(path)-1] {
		next, _ := cur[k].(map[string]any)
		if next == nil {
			return
		}
		cur = next
	}
	delete(cur, path[len(path)-1])
}

// vmWith is a second VM named name in namespace ns, copied from the world's.
func (w *world) clone(ns, name string, edit func(vm, vmi map[string]any)) (vm, vmi map[string]any) {
	b, _ := json.Marshal([]any{w.vm, w.vmi})
	var both []map[string]any
	_ = json.Unmarshal(b, &both)
	vm, vmi = both[0], both[1]
	for _, o := range []map[string]any{vm, vmi} {
		if o == nil {
			continue
		}
		set(o, ns, "metadata", "namespace")
		set(o, name, "metadata", "name")
	}
	if edit != nil {
		edit(vm, vmi)
	}
	return vm, vmi
}

func (w *world) addVM(vm, vmi map[string]any) {
	w.extra[snapshot.ResVMs] = append(w.extra[snapshot.ResVMs], snapshot.Object(vm))
	if vmi != nil {
		w.extra[snapshot.ResVMIs] = append(w.extra[snapshot.ResVMIs], snapshot.Object(vmi))
	}
}
