package demo

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"time"

	"github.com/neil1taylor/virtlens/internal/metrics"
)

// healthConditions puts on named core VMs the conditions the health checks
// report, so that every VM check fires on the demo cluster at least once. Each
// is a state a real cluster can be in. It uses no random numbers, so adding a
// condition does not move any other generated value.
//
//	VM002 legacy-app    running, not ready for 40 minutes
//	VM003 edge/proxy-02 instance Failed, run strategy Manual
//	VM006 warehouse-01  104 vCPUs on a 95.5-core node (vmDefs)
//	VM009 web-02/03     one MAC on two running VMs; dev-03/04 pinned in two stopped
//	                    VMs; cache-01's MAC pinned in stopped archive-01
//	VM010 db-01/db-02   one static address on the VLAN network (networks.go)
//	VM011 test-win-01/02 Windows with no Hyper-V enlightenments
//	VM014 db-01         restart required
//	VM015 cache-01      names a network that does not exist (networks.go)
//	VM018 web-03        launcher from before the last KubeVirt update
//	VM019 legacy-app    machine type libvirt marks deprecated (prometheus)
//
// The node, storage and platform checks that a metric or a node condition can
// show are here too:
//
//	ND002 node-5        memory pressure
//	ND006 node-3        etl-01 (11.8 %) and web-03 (5.9 %) both wait above 5 % (readyOf)
//	ST007 ST008         Ceph HEALTH_WARN, one raised check, and the block pool 85 % full (prometheus)
//	PL002 PL003         HyperConverged health warning, one firing KubeVirt alert (prometheus)
func (g *gen) healthConditions() {
	vm := func(ns, name string) map[string]any { return g.find("kubevirt.io", "virtualmachines", ns, name) }
	vmi := func(ns, name string) map[string]any {
		return g.find("kubevirt.io", "virtualmachineinstances", ns, name)
	}
	cond := func(o map[string]any, typ, status, message string, when time.Time) {
		st := sub(o, "status")
		list, _ := st["conditions"].([]any)
		c := map[string]any{"type": typ, "status": status, "lastTransitionTime": when.Format(time.RFC3339)}
		if message != "" {
			c["message"] = message
		}
		for i, e := range list {
			if e.(map[string]any)["type"] == typ {
				list[i] = c
				return
			}
		}
		st["conditions"] = append(list, c)
	}

	// VM002
	stuck := base.Add(-40 * time.Minute)
	cond(vmi("prod", "legacy-app"), "Ready", "False", "guest agent is not responding", stuck)
	cond(vm("prod", "legacy-app"), "Ready", "False", "", stuck)

	// VM003: the failed instance stays because the run strategy is Manual, and
	// the VM reads as stopped.
	crashed := vm("edge", "proxy-02")
	sub(crashed, "spec")["runStrategy"] = "Manual"
	sub(crashed, "status")["printableStatus"] = "Stopped"
	sub(crashed, "status")["ready"] = false
	cond(crashed, "Ready", "False", "", base.Add(-3*time.Hour))
	failed := vmi("edge", "proxy-02")
	sub(failed, "status")["phase"] = "Failed"
	cond(failed, "Ready", "False", "", base.Add(-3*time.Hour))

	// VM009
	mac := func(o map[string]any) string {
		return sub(o, "spec", "template", "spec", "domain", "devices")["interfaces"].([]any)[0].(map[string]any)["macAddress"].(string)
	}
	pin := func(o map[string]any, m string) {
		sub(o, "spec", "template", "spec", "domain", "devices")["interfaces"].([]any)[0].(map[string]any)["macAddress"] = m
	}
	pinRunning := func(ns, name, m string) {
		pin(vm(ns, name), m)
		sub(vmi(ns, name), "status")["interfaces"].([]any)[0].(map[string]any)["mac"] = m
	}
	pinRunning("prod", "web-03", mac(vm("prod", "web-02")))
	pin(vm("dev", "dev-04"), mac(vm("dev", "dev-03")))
	pin(vm("data", "archive-01"), mac(vm("prod", "cache-01")))

	// VM014
	cond(vm("prod", "db-01"), "RestartRequired", "True", "a memory change waits for a restart", base.Add(-26*time.Hour))

	// VM018
	sub(vmi("prod", "web-03"), "metadata")["labels"] = map[string]any{"kubevirt.io/outdatedLauncherImage": "registry.redhat.io/container-native-virtualization/virt-launcher-rhel9@sha256:old"}

	// VM019
	old := "pc-q35-rhel8.6.0"
	sub(vm("prod", "legacy-app"), "spec", "template", "spec", "domain")["machine"] = map[string]any{"type": old}
	sub(vmi("prod", "legacy-app"), "status")["machine"] = map[string]any{"type": old}

	// ND002
	cond(g.find("", "nodes", "", "node-5"), "MemoryPressure", "True", "kubelet has insufficient memory available", base.Add(-2*time.Hour))
}

// vector is a Prometheus instant-query answer from rows of label name and value
// pairs followed by the sample value.
func vector(rows ...[]string) json.RawMessage {
	result := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		labels := map[string]string{}
		for i := 0; i+1 < len(r)-1; i += 2 {
			labels[r[i]] = r[i+1]
		}
		result = append(result, map[string]any{"metric": labels, "value": []any{base.Unix(), r[len(r)-1]}})
	}
	b, err := json.Marshal(map[string]any{"status": "success", "data": map[string]any{"resultType": "vector", "result": result}})
	if err != nil {
		panic(err) // plain strings and numbers
	}
	return b
}

// readyOf is the CPU ready the demo gives a VM: a small figure from its name,
// and a few set by hand so the check has something to say.
func readyOf(ns, name string) float64 {
	switch ns + "/" + name {
	case "dev/build-01":
		return 6.4 // above 5 %: a warning
	case "data/etl-01":
		return 11.8 // above 10 %: an error
	case "prod/db-02":
		return 14.2 // dedicated CPUs: never reported
	case "prod/web-03":
		return 5.9 // with etl-01 on node-3: two VMs above 5 % on one node
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(ns + "/" + name))
	return float64(h.Sum32()%25) / 10
}

// iopsOf is the read and write rate of a VM's root disk: a small figure from its
// name, and a busy database disk (1 190 in all) so the IOThreads check has
// something to say. A disk always does at least one operation a second read and one written, which is what a
// latency needs to be worked out.
func iopsOf(ns, name string) (read, write int) {
	if ns+"/"+name == "prod/db-01" {
		return 880, 310
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(name + ns))
	n := int(h.Sum32() % 400)
	return max(n, 1), max(n/3, 1)
}

// prometheus is the metrics the demo cluster answers: for every VM that is running its CPU, memory, CPU ready, network,
// disk rates and latency, and its usage over seven days (usage.go); the load of each node; and the machine type a node's
// libvirt marks deprecated.
func (g *gen) prometheus() map[string]json.RawMessage {
	var ready, reads, writes [][]string
	nodes := map[string]bool{}
	namespaces := map[string]int{}
	figures := g.runningFigures()
	for _, f := range figures {
		ready = append(ready, []string{"namespace", f.ns, "name", f.name, fmt.Sprintf("%.2f", f.ready)})
		for _, d := range f.drives {
			reads = append(reads, []string{"namespace", f.ns, "name", f.name, "drive", d.name, fmt.Sprintf("%g", d.readIOPS)})
			writes = append(writes, []string{"namespace", f.ns, "name", f.name, "drive", d.name, fmt.Sprintf("%g", d.writeIOPS)})
		}
		namespaces[f.ns]++
	}
	for _, v := range g.list("kubevirt.io", "", "virtualmachineinstances").Items {
		if node := v.Str("status", "nodeName"); node != "" && v.Str("status", "phase") == "Running" {
			nodes[node] = true
		}
	}
	var info [][]string
	for _, ns := range []string{"data", "dev", "edge", "prod"} {
		if namespaces[ns] > 0 {
			info = append(info, []string{"namespace", ns, fmt.Sprint(namespaces[ns])})
		}
	}
	out := map[string]json.RawMessage{
		"vmi-info":                     vector(info...),
		"node-cpu-present":             vector([]string{fmt.Sprint(len(nodes))}),
		"m2-cpu-ready":                 vector(ready...),
		"m6-iops-read":                 vector(reads...),
		"m6-iops-write":                vector(writes...),
		"m17-deprecated-machine-types": vector([]string{"machine_type", "pc-q35-rhel8.6.0", "node", "node-3", "1"}),
		// The block pool is 85 % full (8.5 of 10 TiB): above the 80 % warning, below the 90 % error.
		"m15-ceph-metadata":      vector([]string{"pool_id", "1", "name", "ocs-storagecluster-cephblockpool", "1"}),
		"m15-ceph-stored":        vector([]string{"pool_id", "1", "9345848836096"}),
		"m15-ceph-max-avail":     vector([]string{"pool_id", "1", "1649267441664"}),
		"m15-ceph-health":        vector([]string{"1"}),
		"m15-ceph-health-detail": vector([]string{"name", "POOL_NEAR_FULL", "severity", "HEALTH_WARN", "1"}),
		"m18-hco-health":         vector([]string{"1"}),
		// M20 to M22: the kubelets' certificates (node-3's client certificate has 2 days left, the rest 21 to 26) and
		// the API servers' client certificates (first percentile of 18 days).
		"m20-kubelet-client-cert":   vector(kubeletCertificates("client")...),
		"m21-kubelet-serving-cert":  vector(kubeletCertificates("serving")...),
		"m22-apiserver-client-cert": vector([]string{fmt.Sprint(18 * 86400)}),
		// One virtualization alert fires, and one more instance of it and another alert are silenced in Alertmanager.
		metrics.AlertsID: json.RawMessage(`[
			{"metric":{"alertname":"KubeVirtVMIExcessiveMigrations","severity":"warning","operator_health_impact":"warning","kubernetes_operator_part_of":"kubevirt"},"state":"active"},
			{"metric":{"alertname":"KubeVirtVMIExcessiveMigrations","severity":"warning","operator_health_impact":"warning","kubernetes_operator_part_of":"kubevirt"},"state":"suppressed"},
			{"metric":{"alertname":"VirtHandlerRESTErrorsHigh","severity":"critical","operator_health_impact":"critical","kubernetes_operator_part_of":"kubevirt"},"state":"suppressed"}]`),
	}
	for id, rows := range g.metricAnswers(figures) {
		out[id] = vector(rows...)
	}
	for id, rows := range usageAnswers(figures) {
		out[id] = vector(rows...)
	}
	return out
}
