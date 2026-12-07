package demo

import (
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// vmDef is one hand-written demo VM. A VM with a running instance has status
// Running, Paused or ErrorUnschedulable; a stopped one has none.
type vmDef struct {
	ns, name, status string
	node, ip         string // of the instance; empty when not scheduled or not running
	guestOS          string // from the guest agent
	osAnnotation     string // the template's own idea of the OS
	instancetype     string // the VM is sized only by this; no domain sizing in its spec
	itNamespaced     bool   // the instance type is a namespaced one, in the VM's own namespace
	itRevision       bool   // the VM names a controller revision of its instance type, which differs from the live one
	sockets, cores   int    // configured topology
	runSockets       int    // running sockets when different from configured (CPU hot-plug)
	mem, memNow      string // configured memory; the guest's current memory when it differs
	instance         bool   // a VMI exists
	agent            bool
}

// Grouped by namespace: prod, dev, data, edge.
// Every state here is one a real cluster can show.
var vmDefs = []vmDef{
	{ns: "prod", name: "web-01", status: "Running", node: "node-1", ip: "10.131.0.11", guestOS: "Red Hat Enterprise Linux 9.6", sockets: 1, cores: 2, mem: "4Gi", instance: true, agent: true},
	{ns: "prod", name: "web-02", status: "Running", node: "node-2", ip: "10.128.2.14", guestOS: "Red Hat Enterprise Linux 9.6", sockets: 1, cores: 2, mem: "4Gi", instance: true, agent: true},
	{ns: "prod", name: "web-03", status: "Running", node: "node-3", ip: "10.129.2.9", guestOS: "Red Hat Enterprise Linux 9.6", sockets: 1, cores: 2, mem: "4Gi", instance: true, agent: true},
	{ns: "prod", name: "db-01", status: "Running", node: "node-1", ip: "10.131.0.30", guestOS: "Red Hat Enterprise Linux 8.10", sockets: 2, cores: 4, mem: "64Gi", instance: true, agent: true},
	{ns: "prod", name: "db-02", status: "Running", node: "node-4", ip: "10.130.2.31", guestOS: "Red Hat Enterprise Linux 8.10", sockets: 2, cores: 4, mem: "64Gi", instance: true, agent: true},
	{ns: "prod", name: "cache-01", status: "Running", node: "node-5", ip: "10.128.4.7", guestOS: "Fedora Linux 42 (Cloud Edition)", sockets: 1, cores: 2, mem: "8Gi", instance: true, agent: true},
	{ns: "prod", name: "queue-01", status: "Running", node: "node-6", ip: "10.129.4.21", guestOS: "Ubuntu 24.04.2 LTS", sockets: 1, cores: 4, mem: "16Gi", instance: true, agent: true},
	{ns: "prod", name: "batch-01", status: "Running", node: "node-2", ip: "10.128.2.40", guestOS: "Red Hat Enterprise Linux 9.6", sockets: 1, cores: 4, runSockets: 2, mem: "16Gi", memNow: "24Gi", instance: true, agent: true},
	{ns: "prod", name: "legacy-app", status: "Running", node: "node-3", ip: "10.129.2.50", osAnnotation: "rhel7", sockets: 1, cores: 2, mem: "8Gi", instance: true},
	{ns: "prod", name: "report-01", status: "Stopped", osAnnotation: "rhel9", sockets: 1, cores: 2, mem: "8Gi"},
	{ns: "dev", name: "dev-01", status: "Running", node: "node-4", ip: "10.130.2.60", guestOS: "Red Hat Enterprise Linux 9.6", sockets: 1, cores: 2, mem: "4Gi", instance: true, agent: true},
	{ns: "dev", name: "dev-02", status: "Running", node: "node-5", ip: "10.128.4.61", guestOS: "Ubuntu 24.04.2 LTS", sockets: 1, cores: 2, mem: "4Gi", instance: true, agent: true},
	{ns: "dev", name: "dev-03", status: "Stopped", osAnnotation: "ubuntu", sockets: 1, cores: 2, mem: "4Gi"},
	{ns: "dev", name: "dev-04", status: "Stopped", osAnnotation: "fedora", sockets: 1, cores: 1, mem: "2Gi"},
	{ns: "dev", name: "build-01", status: "Running", node: "node-6", ip: "10.129.4.70", guestOS: "Red Hat Enterprise Linux 9.6", sockets: 1, cores: 8, mem: "32Gi", instance: true, agent: true},
	{ns: "dev", name: "build-02", status: "Paused", node: "node-6", ip: "10.129.4.71", guestOS: "Red Hat Enterprise Linux 9.6", sockets: 1, cores: 8, mem: "32Gi", instance: true, agent: true},
	{ns: "dev", name: "test-win-01", status: "Running", node: "node-1", ip: "10.131.0.80", guestOS: "Windows Server 2022 Standard", sockets: 1, cores: 4, mem: "16Gi", instance: true, agent: true},
	{ns: "dev", name: "test-win-02", status: "Running", node: "node-2", ip: "10.128.2.81", guestOS: "Windows Server 2019 Standard", sockets: 1, cores: 4, mem: "16Gi", instance: true},
	{ns: "dev", name: "sandbox-01", status: "Stopped", instancetype: "u1.medium"},
	{ns: "data", name: "etl-01", status: "Running", node: "node-3", ip: "10.129.2.90", guestOS: "Red Hat Enterprise Linux 9.6", sockets: 2, cores: 4, mem: "48Gi", instance: true, agent: true},
	{ns: "data", name: "etl-02", status: "Running", node: "node-4", ip: "10.130.2.91", guestOS: "Red Hat Enterprise Linux 9.6", sockets: 2, cores: 4, mem: "48Gi", instance: true, agent: true},
	{ns: "data", name: "etl-03", status: "ErrorUnschedulable", sockets: 4, cores: 8, mem: "512Gi", instance: true},
	{ns: "data", name: "warehouse-01", status: "Running", node: "node-5", ip: "10.128.4.100", guestOS: "Red Hat Enterprise Linux 8.10", sockets: 8, cores: 13, mem: "128Gi", instance: true, agent: true},
	{ns: "data", name: "archive-01", status: "Stopped", sockets: 1, cores: 2, mem: "8Gi"},
	{ns: "edge", name: "gateway-01", status: "Running", node: "node-6", ip: "10.129.4.110", guestOS: "Debian GNU/Linux 12 (bookworm)", sockets: 1, cores: 2, mem: "2Gi", instance: true, agent: true},
	{ns: "edge", name: "gateway-02", status: "Running", node: "node-1", ip: "10.131.0.111", guestOS: "Debian GNU/Linux 12 (bookworm)", sockets: 1, cores: 2, mem: "2Gi", instance: true, agent: true},
	{ns: "edge", name: "proxy-01", status: "Running", node: "node-2", ip: "10.128.2.120", guestOS: "Alpine Linux v3.22", sockets: 1, cores: 1, mem: "1Gi", instance: true, agent: true},
	{ns: "edge", name: "proxy-02", status: "Running", node: "node-3", ip: "10.129.2.121", guestOS: "Alpine Linux v3.22", sockets: 1, cores: 1, mem: "1Gi", instance: true, agent: true},
	{ns: "edge", name: "monitor-01", status: "Stopped", osAnnotation: "ubuntu", sockets: 1, cores: 2, mem: "4Gi"},
}

// Snapshot returns the demo cluster's inventory: the generated bundle for the
// default seed, the same one committed as fixtures/demo/demo.tar.gz. It builds
// a new value each call and never changes.
func Snapshot() *snapshot.Snapshot { return Generate(DefaultSeed) }

func (d vmDef) vm() snapshot.Object {
	domain := map[string]any{}
	if d.sockets > 0 {
		domain["cpu"] = map[string]any{"sockets": d.sockets, "cores": d.cores, "threads": 1}
	}
	if d.mem != "" {
		domain["memory"] = map[string]any{"guest": d.mem}
	}
	meta := map[string]any{}
	if d.osAnnotation != "" {
		meta["annotations"] = map[string]any{"vm.kubevirt.io/os": d.osAnnotation}
	}
	spec := map[string]any{"template": map[string]any{
		"metadata": meta,
		"spec": map[string]any{
			"domain":   domain,
			"networks": []any{map[string]any{"name": "default", "pod": map[string]any{}}},
		},
	}}
	if d.instancetype != "" {
		it := map[string]any{"name": d.instancetype}
		if d.itNamespaced {
			it["kind"] = "VirtualMachineInstancetype"
		}
		if d.itRevision {
			it["revisionName"] = d.name + "-" + d.instancetype + "-rev1"
		}
		spec["instancetype"] = it
	}
	return snapshot.Object{
		"metadata": map[string]any{"name": d.name, "namespace": d.ns},
		"spec":     spec,
		"status":   map[string]any{"printableStatus": d.status},
	}
}

func (d vmDef) vmi() snapshot.Object {
	status := map[string]any{}
	if d.node != "" {
		status["nodeName"] = d.node
	}
	sockets := d.sockets
	if d.runSockets > 0 {
		sockets = d.runSockets
	}
	if sockets > 0 && d.node != "" {
		status["currentCPUTopology"] = map[string]any{"sockets": sockets, "cores": d.cores, "threads": 1}
	}
	if d.node != "" && d.mem != "" {
		now := d.memNow
		if now == "" {
			now = d.mem
		}
		status["memory"] = map[string]any{"guestCurrent": now}
	}
	if d.ip != "" {
		status["interfaces"] = []any{map[string]any{"name": "default", "ipAddress": d.ip, "ipAddresses": []any{d.ip}}}
	}
	if d.guestOS != "" {
		status["guestOSInfo"] = map[string]any{"prettyName": d.guestOS}
	}
	agent := "False"
	if d.agent {
		agent = "True"
	}
	status["conditions"] = []any{map[string]any{"type": "AgentConnected", "status": agent}}
	return snapshot.Object{
		"metadata": map[string]any{"name": d.name, "namespace": d.ns},
		"status":   status,
	}
}
