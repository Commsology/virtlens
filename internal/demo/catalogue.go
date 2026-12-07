package demo

import (
	"fmt"
	"math/rand/v2"
	"time"

	"k8s.io/apimachinery/pkg/api/resource"
)

// catalogue adds what the templates, quotas, limits, events, migrations, MTV and
// operators tables read. It draws from a generator of its own, so adding or
// changing it never moves a number the other parts of the bundle drew.
//
//	templates   seven common templates in openshift (one deprecated), one of prod's own;
//	            five cluster preferences and one in dev. The instance types are the ones
//	            instancetypes() made.
//	quotas      one in prod, dev and data, from what the running instances there use: prod
//	            has room, dev is at 96 per cent or more, data is over its limit.
//	limits      four limit ranges.
//	migrations  three failed migrations of gateway-01 (its PVC is not shared, so it is the
//	            VM that always fails), two evacuations and two workload updates.
//	events      launcher pod, DataVolume, PVC, migration and VM events in the last day.
//	mtv         three providers, four plans (done, failed, running, never run) and three runs.
//	operators   ten operator objects and seven ClusterServiceVersions, one operator
//	            progressing and one degraded.
func (g *gen) catalogue(seed int64) {
	c := &catGen{g: g, rnd: rand.New(rand.NewPCG(uint64(seed), 0x636174))}
	c.templates()
	c.preferences()
	c.quotas()
	c.limits()
	c.migrations()
	c.events()
	c.mtv()
	c.operators()
}

type catGen struct {
	g   *gen
	rnd *rand.Rand
}

func (c *catGen) uid() string {
	return fmt.Sprintf("%08x-%04x-4%03x-8%03x-%012x", c.rnd.Uint32(), c.rnd.Uint32()&0xffff, c.rnd.Uint32()&0xfff, c.rnd.Uint32()&0xfff, c.rnd.Uint64()&0xffffffffffff)
}

func (c *catGen) created(minDays, maxDays int) string {
	d := minDays + c.rnd.IntN(maxDays-minDays+1)
	return base.Add(-time.Duration(d)*24*time.Hour - time.Duration(c.rnd.IntN(86400))*time.Second).Format(time.RFC3339)
}

func (c *catGen) suffix() string { return fmt.Sprintf("%05x", c.rnd.IntN(0xfffff)) }

func (c *catGen) meta(name, ns string, minDays, maxDays int) map[string]any {
	m := map[string]any{"name": name, "uid": c.uid(), "creationTimestamp": c.created(minDays, maxDays)}
	if ns != "" {
		m["namespace"] = ns
	}
	return m
}

func (c *catGen) templates() {
	type size struct {
		name string
		cpu  int
		mem  string
	}
	small, medium, large := size{"small", 1, "2Gi"}, size{"medium", 1, "4Gi"}, size{"large", 2, "8Gi"}
	tpl := func(ns, name, kind, osLabel, osName, workload string, sz size, deprecated bool) {
		labels := map[string]any{"os.template.kubevirt.io/" + osLabel: "true", "workload.template.kubevirt.io/" + workload: "true",
			"flavor.template.kubevirt.io/" + sz.name: "true", "template.kubevirt.io/type": kind}
		annotations := map[string]any{"name.os.template.kubevirt.io/" + osLabel: osName}
		if deprecated {
			annotations["template.kubevirt.io/deprecated"] = "true"
		}
		meta := c.meta(name, ns, 200, 300)
		meta["labels"], meta["annotations"] = labels, annotations
		c.g.add("template.openshift.io", "v1", "templates", map[string]any{
			"metadata": meta,
			"parameters": []any{map[string]any{"name": "NAME", "description": "VM name", "generate": "expression", "from": "[a-z0-9]{16}"},
				map[string]any{"name": "DATA_SOURCE_NAME", "value": osLabel}, map[string]any{"name": "DATA_SOURCE_NAMESPACE", "value": "openshift-virtualization-os-images"}},
			"objects": []any{map[string]any{"apiVersion": "kubevirt.io/v1", "kind": "VirtualMachine", "metadata": map[string]any{"name": "${NAME}"},
				"spec": map[string]any{"runStrategy": "Halted", "template": map[string]any{"spec": map[string]any{"domain": map[string]any{
					"cpu": map[string]any{"sockets": sz.cpu, "cores": 1, "threads": 1}, "memory": map[string]any{"guest": sz.mem}}}}}}},
		})
	}
	tpl("openshift", "rhel9-server-small", "base", "rhel9.6", "Red Hat Enterprise Linux 9.0 or higher", "server", small, false)
	tpl("openshift", "rhel9-server-medium", "base", "rhel9.6", "Red Hat Enterprise Linux 9.0 or higher", "server", medium, false)
	tpl("openshift", "rhel9-server-large", "base", "rhel9.6", "Red Hat Enterprise Linux 9.0 or higher", "server", large, false)
	tpl("openshift", "rhel8-server-medium", "base", "rhel8.10", "Red Hat Enterprise Linux 8.0 or higher", "server", medium, false)
	tpl("openshift", "fedora-server-small", "base", "fedora", "Fedora Linux", "server", small, false)
	tpl("openshift", "windows2k22-server-medium", "base", "windows2k22", "Microsoft Windows Server 2022", "server", medium, false)
	tpl("openshift", "centos7-server-small", "base", "centos7.0", "CentOS Linux 7 or higher", "server", small, true)
	tpl("prod", "payroll-base", "vm", "rhel9.6", "Red Hat Enterprise Linux 9.0 or higher", "server", medium, false)
}

func (c *catGen) preferences() {
	for _, p := range []struct{ name, os string }{
		{"rhel.9", "linux"}, {"rhel.8", "linux"}, {"fedora", "linux"}, {"ubuntu", "linux"}, {"windows.2k22.virtio", "windows"},
	} {
		meta := c.meta(p.name, "", 300, 400)
		meta["labels"] = map[string]any{"instancetype.kubevirt.io/os-type": p.os, "instancetype.kubevirt.io/vendor": "kubevirt.io"}
		c.g.add("instancetype.kubevirt.io", "v1beta1", "virtualmachineclusterpreferences", map[string]any{"metadata": meta, "spec": map[string]any{}})
	}
	c.g.add("instancetype.kubevirt.io", "v1beta1", "virtualmachinepreferences", map[string]any{"metadata": c.meta("dev-defaults", "dev", 30, 200), "spec": map[string]any{}})
}

// use is what the running instances of a namespace use now: vCPUs, whole GiB of
// memory, and how many run.
type use struct{ cpu, gib, running, vms int64 }

func (c *catGen) use(ns string) use {
	var u use
	for _, vm := range c.g.byName("kubevirt.io", "v1", "virtualmachines") {
		if vm.Str("metadata", "namespace") == ns {
			u.vms++
		}
	}
	for _, vmi := range c.g.byName("kubevirt.io", "v1", "virtualmachineinstances") {
		if vmi.Str("metadata", "namespace") != ns || vmi.Str("status", "nodeName") == "" {
			continue
		}
		u.running++
		topo := vmi.Map("status", "currentCPUTopology")
		sockets, _ := topo.Int("sockets")
		cores, _ := topo.Int("cores")
		threads, _ := topo.Int("threads")
		u.cpu += sockets * cores * threads
		if q, err := resource.ParseQuantity(vmi.Str("status", "memory", "guestCurrent")); err == nil {
			u.gib += q.Value() >> 30
		}
	}
	return u
}

// quotas gives prod room, dev a limit one vCPU above its use, and data a limit
// lowered below its use, which the cluster allows.
func (c *catGen) quotas() {
	for _, q := range []struct {
		ns   string
		hard func(u use) (cpu, gib int64)
	}{
		{"prod", func(u use) (int64, int64) { return (u.cpu*14/10/10 + 1) * 10, (u.gib*14/10/64 + 1) * 64 }},
		{"dev", func(u use) (int64, int64) { return u.cpu + 1, u.gib + 8 }},
		{"data", func(u use) (int64, int64) { return u.cpu - 2, u.gib - 16 }},
	} {
		u := c.use(q.ns)
		cpu, gib := q.hard(u)
		c.g.add("", "v1", "resourcequotas", map[string]any{
			"metadata": c.meta("compute", q.ns, 60, 300),
			"spec":     map[string]any{"hard": map[string]any{"requests.cpu": fmt.Sprint(cpu), "requests.memory": fmt.Sprintf("%dGi", gib)}},
			"status": map[string]any{
				"hard": map[string]any{"requests.cpu": fmt.Sprint(cpu), "requests.memory": fmt.Sprintf("%dGi", gib), "pods": "100", "count/virtualmachines.kubevirt.io": "40"},
				"used": map[string]any{"requests.cpu": fmt.Sprint(u.cpu), "requests.memory": fmt.Sprintf("%dGi", u.gib), "pods": fmt.Sprint(u.running), "count/virtualmachines.kubevirt.io": fmt.Sprint(u.vms)},
			},
		})
	}
}

func (c *catGen) limits() {
	add := func(ns, name string, limits ...any) {
		c.g.add("", "v1", "limitranges", map[string]any{"metadata": c.meta(name, ns, 60, 300), "spec": map[string]any{"limits": limits}})
	}
	add("prod", "container-defaults", map[string]any{"type": "Container",
		"default": map[string]any{"cpu": "500m", "memory": "512Mi"}, "defaultRequest": map[string]any{"cpu": "100m", "memory": "128Mi"},
		"max": map[string]any{"cpu": "8", "memory": "64Gi"}, "min": map[string]any{"cpu": "10m", "memory": "8Mi"}})
	add("dev", "storage-limits", map[string]any{"type": "PersistentVolumeClaim", "min": map[string]any{"storage": "1Gi"}, "max": map[string]any{"storage": "500Gi"}})
	add("data", "container-ratios", map[string]any{"type": "Container", "maxLimitRequestRatio": map[string]any{"cpu": "10", "memory": "4"}})
	add("edge", "pod-limits", map[string]any{"type": "Pod", "max": map[string]any{"cpu": "16", "memory": "128Gi"}})
}

// migrations adds what the older step does not: the VM that cannot be migrated
// failing three times, drains and operator upgrades.
func (c *catGen) migrations() {
	add := func(ns, vm, namePrefix, srcNode, dstNode string, ago time.Duration, ran time.Duration, failed bool, annotation string) {
		start := base.Add(-ago)
		state := map[string]any{"sourceNode": srcNode, "targetNode": dstNode, "startTimestamp": start.Format(time.RFC3339), "mode": "PreCopy"}
		phase := "Succeeded"
		if failed {
			phase = "Failed"
			state["failed"], state["failureReason"] = true, "migration timed out after 150 seconds per GiB of data"
		} else {
			state["completed"] = true
		}
		state["endTimestamp"] = start.Add(ran).Format(time.RFC3339)
		meta := c.meta(namePrefix+c.suffix(), ns, 0, 0)
		meta["creationTimestamp"] = start.Format(time.RFC3339)
		if annotation != "" {
			meta["annotations"] = map[string]any{annotation: srcNode}
		}
		c.g.add("kubevirt.io", "v1", "virtualmachineinstancemigrations", map[string]any{
			"metadata": meta, "spec": map[string]any{"vmiName": vm},
			"status": map[string]any{"phase": phase, "migrationState": state,
				"phaseTransitionTimestamps": []any{map[string]any{"phase": "Pending", "phaseTransitionTimestamp": start.Add(-5 * time.Second).Format(time.RFC3339)},
					map[string]any{"phase": phase, "phaseTransitionTimestamp": start.Add(ran).Format(time.RFC3339)}}},
		})
	}
	for i, ago := range []time.Duration{50 * time.Hour, 30 * time.Hour, 6 * time.Hour} {
		add("edge", "gateway-01", "kubevirt-migrate-vm-", "node-6", fmt.Sprintf("node-%d", 1+i), ago, 5*time.Minute, true, "")
	}
	add("prod", "web-02", "kubevirt-evacuation-", "node-2", "node-3", 74*time.Hour, 38*time.Second, false, "kubevirt.io/evacuationMigration")
	add("prod", "batch-01", "kubevirt-evacuation-", "node-2", "node-6", 74*time.Hour, 91*time.Second, false, "kubevirt.io/evacuationMigration")
	add("dev", "dev-01", "kubevirt-workload-update-", "node-4", "node-1", 120*time.Hour, 45*time.Second, false, "kubevirt.io/workloadUpdateMigration")
	add("prod", "db-02", "kubevirt-workload-update-", "node-4", "node-3", 120*time.Hour, 6*time.Minute, true, "kubevirt.io/workloadUpdateMigration")
}

// events adds the last day's events about launcher pods, DataVolumes, PVCs,
// migrations and VMs. One quotes an address with a port.
func (c *catGen) events() {
	nodeOf := map[string]string{}
	for _, d := range running(vmDefs) {
		nodeOf[d.name] = d.node
	}
	add := func(ns, name, kind, obj, typ, reason, msg, component, host string, ago time.Duration) {
		ts := base.Add(-ago).Format(time.RFC3339)
		src := map[string]any{"component": component}
		if host != "" {
			src["host"] = host
		}
		c.g.add("", "v1", "events", map[string]any{
			"metadata": map[string]any{"name": fmt.Sprintf("%s.%012x", name, c.rnd.Uint64()&0xffffffffffff), "namespace": ns, "uid": c.uid(), "creationTimestamp": ts},
			"type":     typ, "reason": reason, "message": msg, "count": 1 + c.rnd.IntN(3), "firstTimestamp": ts, "lastTimestamp": ts,
			"involvedObject": map[string]any{"kind": kind, "name": obj, "namespace": ns}, "source": src,
		})
	}
	launcher := func(vm string) string { return fmt.Sprintf("virt-launcher-%s-%s", vm, c.suffix()[:5]) }
	for i, d := range []struct{ ns, vm string }{{"prod", "web-01"}, {"prod", "db-01"}, {"dev", "dev-01"}, {"data", "etl-01"}, {"edge", "proxy-01"}} {
		pod := launcher(d.vm)
		add(d.ns, pod, "Pod", pod, "Normal", "Created", "Created container compute", "kubelet", nodeOf[d.vm], time.Duration(3+i*4)*time.Hour)
		add(d.ns, pod, "Pod", pod, "Normal", "Started", "Started container compute", "kubelet", nodeOf[d.vm], time.Duration(3+i*4)*time.Hour-time.Second)
	}
	pod := launcher("web-02")
	add("prod", pod, "Pod", pod, "Warning", "Unhealthy", "Readiness probe failed: dial tcp 10.128.2.14:8080: connect: connection refused", "kubelet", nodeOf["web-02"], 90*time.Minute)
	add("prod", "db-01-rootdisk", "DataVolume", "db-01-rootdisk", "Normal", "Bound", "PVC db-01-rootdisk Bound", "datavolume-controller", "", 20*time.Hour)
	add("prod", "db-01-rootdisk", "PersistentVolumeClaim", "db-01-rootdisk", "Normal", "ProvisioningSucceeded", "Successfully provisioned volume pvc-"+c.uid()[:8],
		"openshift-storage.rbd.csi.ceph.com_csi-rbdplugin-provisioner-"+c.suffix(), "", 20*time.Hour+time.Minute)
	add("data", "import-01-rootdisk", "DataVolume", "import-01-rootdisk", "Warning", "Error", "Unable to connect to the image source: connection refused", "datavolume-controller", "", 4*time.Hour)
	for _, m := range c.g.list("kubevirt.io", "v1", "virtualmachineinstancemigrations").Items {
		if m.Str("spec", "vmiName") == "gateway-01" {
			add("edge", m.Str("metadata", "name"), "VirtualMachineInstanceMigration", m.Str("metadata", "name"), "Warning", "FailedMigration", "migration timed out after 150 seconds per GiB of data", "virt-controller", "", 6*time.Hour+time.Minute)
			break
		}
	}
	add("prod", "web-03", "VirtualMachine", "web-03", "Normal", "SuccessfulCreate", "Started the VirtualMachineInstance", "virtualmachine-controller", "", 8*time.Hour)
}

func (c *catGen) mtv() {
	const ns = "openshift-mtv"
	cond := func(typ, status, category, msg string, ago time.Duration) map[string]any {
		return map[string]any{"type": typ, "status": status, "category": category, "reason": typ, "lastTransitionTime": base.Add(-ago).Format(time.RFC3339)}
	}
	provider := func(name, typ, phase string, conds ...any) {
		c.g.add("forklift.konveyor.io", "v1beta1", "providers", map[string]any{
			"metadata": c.meta(name, ns, 20, 60), "spec": map[string]any{"type": typ},
			"status": map[string]any{"phase": phase, "conditions": conds},
		})
	}
	provider("vcenter-prod", "vsphere", "Ready", cond("ConnectionTestSucceeded", "True", "Required", "Connection test, succeeded.", 24*time.Hour), cond("Validated", "True", "Required", "Validation completed.", 24*time.Hour))
	provider("host", "openshift", "Ready", cond("ConnectionTestSucceeded", "True", "Required", "Connection test, succeeded.", 24*time.Hour))
	provider("esxi-lab", "vsphere", "ConnectionFailed", cond("ConnectionTestFailed", "True", "Critical", "", 2*time.Hour))

	done := func() any {
		return map[string]any{"phase": "Completed", "conditions": []any{map[string]any{"type": "Succeeded", "status": "True", "category": "Advisory"}}}
	}
	running := func() any {
		return map[string]any{"phase": "CopyDisks", "conditions": []any{map[string]any{"type": "Running", "status": "True", "category": "Advisory"}}}
	}
	// As the collector stores them: the failed phase and how many reasons, not the reasons.
	failed := map[string]any{"phase": "CopyDisks", "error": map[string]any{"phase": "CopyDisks", "reasonCount": 1},
		"conditions": []any{map[string]any{"type": "Failed", "status": "True", "category": "Advisory"}}}
	type planDef struct {
		name, source string
		warm         bool
		vms          int
		status       map[string]any
		runVMs       []any
		started, end time.Duration
	}
	plans := []planDef{
		{"wave-1-web", "vcenter-prod", true, 3, map[string]any{"conditions": []any{cond("Succeeded", "True", "Advisory", "The plan execution has SUCCEEDED.", 150*time.Hour)}}, []any{done(), done(), done()}, 160 * time.Hour, 150 * time.Hour},
		{"wave-2-db", "vcenter-prod", false, 2, map[string]any{"conditions": []any{cond("Failed", "True", "Advisory", "The plan execution has FAILED.", 100*time.Hour)}}, []any{done(), failed}, 110 * time.Hour, 100 * time.Hour},
		{"wave-3-batch", "vcenter-prod", false, 4, map[string]any{"conditions": []any{cond("Executing", "True", "Advisory", "The plan is EXECUTING.", 3*time.Hour)}}, []any{done(), running(), running(), running()}, 3 * time.Hour, 0},
		{"wave-4-legacy", "esxi-lab", false, 5, map[string]any{"conditions": []any{cond("Ready", "True", "Required", "The migration plan is ready.", 24*time.Hour)}}, nil, 0, 0},
	}
	// storage.go made one plan, move-erp, executing, and its running migration, so a claim is
	// in use while a VMware disk is copied. This gives them a source, a VM and a progress.
	{
		started := base.Add(-40 * time.Minute).Format(time.RFC3339)
		plan := c.g.find("forklift.konveyor.io", "plans", ns, "move-erp")
		spec := sub(plan, "spec")
		spec["warm"] = false
		spec["provider"] = map[string]any{"source": map[string]any{"name": "vcenter-prod", "namespace": ns}, "destination": map[string]any{"name": "host", "namespace": ns}}
		spec["vms"] = []any{map[string]any{"id": "vm-2041", "name": "legacy-erp"}}
		status := sub(plan, "status")
		status["migration"] = map[string]any{"started": started, "vms": []any{running()}}
		run := c.g.find("forklift.konveyor.io", "migrations", ns, "move-erp-1")
		rs := sub(run, "status")
		rs["started"], rs["vms"] = started, []any{running()}
	}
	for _, p := range plans {
		vms := make([]any, p.vms)
		for i := range vms {
			vms[i] = map[string]any{"id": fmt.Sprintf("vm-%d", 100+i), "name": fmt.Sprintf("%s-vm-%d", p.name, i+1)}
		}
		status := p.status
		if p.runVMs != nil {
			mig := map[string]any{"started": base.Add(-p.started).Format(time.RFC3339), "vms": p.runVMs}
			if p.end != 0 {
				mig["completed"] = base.Add(-p.end).Format(time.RFC3339)
			}
			status["migration"] = mig
		}
		c.g.add("forklift.konveyor.io", "v1beta1", "plans", map[string]any{
			"metadata": c.meta(p.name, ns, 20, 30),
			"spec": map[string]any{"warm": p.warm, "targetNamespace": "prod",
				"provider": map[string]any{"source": map[string]any{"name": p.source, "namespace": ns}, "destination": map[string]any{"name": "host", "namespace": ns}}, "vms": vms},
			"status": status,
		})
		if p.runVMs == nil {
			continue
		}
		run := map[string]any{"started": base.Add(-p.started).Format(time.RFC3339), "vms": p.runVMs, "conditions": p.status["conditions"]}
		if p.end != 0 {
			run["completed"] = base.Add(-p.end).Format(time.RFC3339)
		}
		meta := c.meta(p.name+"-"+c.suffix(), ns, 0, 0)
		meta["creationTimestamp"] = base.Add(-p.started).Format(time.RFC3339)
		c.g.add("forklift.konveyor.io", "v1beta1", "migrations", map[string]any{
			"metadata": meta, "spec": map[string]any{"plan": map[string]any{"name": p.name, "namespace": ns}}, "status": run,
		})
	}
}

func (c *catGen) operators() {
	cond := func(typ, status, reason, msg string) any {
		return map[string]any{"type": typ, "status": status, "reason": reason, "message": msg, "lastTransitionTime": base.Add(-time.Duration(2+c.rnd.IntN(200)) * time.Hour).Format(time.RFC3339)}
	}
	healthy := func() []any {
		return []any{cond("Available", "True", "Available", ""), cond("Progressing", "False", "Idle", ""), cond("Degraded", "False", "Idle", "")}
	}
	object := func(group, version, resource, name, ns string, status map[string]any) {
		c.g.add(group, version, resource, map[string]any{"metadata": c.meta(name, ns, 60, 300), "spec": map[string]any{}, "status": status})
	}
	// HyperConverged and KubeVirt are made by disks.go, with the spec the CPU and Memory
	// tables read; this adds what the Operators table reads.
	c.g.find("hco.kubevirt.io", "hyperconvergeds", "openshift-cnv", "kubevirt-hyperconverged")["status"] = map[string]any{
		"versions":   []any{map[string]any{"name": "operator", "version": "4.21.17"}},
		"conditions": append(healthy(), cond("Upgradeable", "True", "AllComponentsUpgradeable", "")),
	}
	c.g.find("kubevirt.io", "kubevirts", "openshift-cnv", "kubevirt-kubevirt-hyperconverged")["status"] = map[string]any{
		"phase": "Deployed", "observedKubeVirtVersion": "v1.7.0", "conditions": healthy()}
	object("cdi.kubevirt.io", "v1beta1", "cdis", "cdi-kubevirt-hyperconverged", "", map[string]any{
		"phase": "Deployed", "observedVersion": "v1.64.0",
		"conditions": []any{cond("Available", "True", "Available", ""), cond("Progressing", "True", "Deploying", "Deploying CDI apiserver and uploadproxy"), cond("Degraded", "False", "Idle", "")}})
	object("ssp.kubevirt.io", "v1beta2", "ssps", "ssp-kubevirt-hyperconverged", "openshift-cnv", map[string]any{"observedVersion": "v0.26.0", "phase": "Deployed", "conditions": healthy()})
	object("networkaddonsoperator.network.kubevirt.io", "v1", "networkaddonsconfigs", "cluster", "", map[string]any{"observedVersion": "v0.99.0", "conditions": healthy()})
	object("hostpathprovisioner.kubevirt.io", "v1beta1", "hostpathprovisioners", "hostpath-provisioner", "", map[string]any{"observedVersion": "v0.24.0", "conditions": []any{
		cond("Available", "True", "Available", ""), cond("Progressing", "False", "Idle", ""), cond("Degraded", "True", "DaemonSetNotReady", "hostpath-provisioner daemon set is not ready on 1 node")}})
	object("forklift.konveyor.io", "v1beta1", "forkliftcontrollers", "forklift-controller", "openshift-mtv", map[string]any{
		"conditions": []any{cond("Running", "True", "Running", "Awaiting next reconciliation"), cond("Successful", "True", "Successful", "Last reconciliation succeeded")}})
	object("oadp.openshift.io", "v1alpha1", "dataprotectionapplications", "dpa-lab", "openshift-adp", map[string]any{"conditions": []any{cond("Reconciled", "True", "Complete", "Reconcile complete")}})
	object("nmstate.io", "v1", "nmstates", "nmstate", "", map[string]any{"conditions": []any{cond("Available", "True", "SuccessfullyDeployed", ""), cond("Progressing", "False", "SuccessfullyDeployed", ""), cond("Degraded", "False", "SuccessfullyDeployed", "")}})
	// KubeDescheduler's operator sets TargetConfigControllerDegraded, which the table does not read.
	object("operator.openshift.io", "v1", "kubedeschedulers", "cluster", "openshift-kube-descheduler-operator", map[string]any{"conditions": []any{
		cond("TargetConfigControllerDegraded", "False", "AsExpected", "")}})

	for _, csv := range []struct{ name, ns, display, version string }{
		{"kubevirt-hyperconverged-operator.v4.21.17", "openshift-cnv", "OpenShift Virtualization", "4.21.17"},
		{"mtv-operator.v2.10.1", "openshift-mtv", "Migration Toolkit for Virtualization Operator", "2.10.1"},
		{"redhat-oadp-operator.v1.5.1", "openshift-adp", "OADP Operator", "1.5.1"},
		{"kubernetes-nmstate-operator.4.21.0-202611031020", "openshift-nmstate", "Kubernetes NMState Operator", "4.21.0-202611031020"},
		{"clusterkubedescheduleroperator.v5.2.1", "openshift-kube-descheduler-operator", "Kube Descheduler Operator", "5.2.1"},
		{"odf-operator.v4.21.2", "openshift-storage", "OpenShift Data Foundation", "4.21.2"},
		{"lso-operator.v4.21.0", "openshift-local-storage", "Local Storage", "4.21.0"},
	} {
		at := base.Add(-time.Duration(48+c.rnd.IntN(300)) * time.Hour).Format(time.RFC3339)
		c.g.add("operators.coreos.com", "v1alpha1", "clusterserviceversions", map[string]any{
			"metadata": c.meta(csv.name, csv.ns, 10, 60),
			"spec":     map[string]any{"displayName": csv.display, "version": csv.version},
			"status": map[string]any{"phase": "Succeeded", "reason": "InstallSucceeded", "message": "install strategy completed with no errors",
				"conditions": []any{
					map[string]any{"phase": "Installing", "reason": "InstallWaiting", "message": "installing: waiting for deployment to become ready", "lastTransitionTime": at},
					map[string]any{"phase": "Succeeded", "reason": "InstallSucceeded", "message": "install strategy completed with no errors", "lastTransitionTime": at}}},
		})
	}
}
