package demo

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"sort"
	"time"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// DefaultSeed makes the bundle committed in fixtures/demo.
const DefaultSeed int64 = 1

const (
	totalVMs  = 50
	nodeCount = 6
)

var base = time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC)

// Generate is Bundle loaded into a snapshot.
func Generate(seed int64) *snapshot.Snapshot { return Bundle(seed).Snapshot() }

// Bundle generates the demo cluster as a fixture bundle: about 50 VMs on six
// nodes and the objects around them, the same bundle for the same seed.
//
// The hand-written VMs in vmDefs are the fixed core: each is a state a real
// cluster shows. The seed decides the rest: three more VMs in states the core
// lacks (migrating, a failed import, a volume waiting to bind), the filler VMs
// up to fifty, and every identifier, size, age and address that is not fixed.
func Bundle(seed int64) *fixtures.Bundle {
	g := &gen{rnd: rand.New(rand.NewPCG(uint64(seed), 0x76697274)), usedIP: map[string]bool{}, taken: map[string]bool{}}
	for _, d := range vmDefs {
		g.taken[d.ns+"/"+d.name] = true
		g.usedIP[d.ip] = true
	}
	defs := append([]vmDef(nil), vmDefs...)
	defs = append(defs, g.specials()...)
	for len(defs) < totalVMs {
		defs = append(defs, g.filler())
	}
	for _, d := range defs {
		g.vm(d)
	}
	g.nodes()
	g.virtHandlers()
	g.instancetypes()
	g.console()
	g.namespaces()
	g.storageClasses()
	g.snapshots(defs)
	g.migrations(defs)
	g.events(defs)
	g.extraDisks()
	g.instanceSpecs()
	g.networks(seed)
	g.networkPolicies()
	g.veleroObjects(seed)
	g.rbacObjects()
	g.snapshotObjects(seed)
	g.nodeDevices(seed)
	g.hostpathDisk()
	g.storage()
	g.catalogue(seed)
	g.clusterObjects()
	g.healthConditions()
	g.nodeFailure()
	g.certificates()
	g.checkups()
	g.monitoringConfig()
	g.drObjects(seed)

	b := &fixtures.Bundle{Meta: fixtures.Meta{
		BundleVersion: fixtures.BundleVersion, SanitisationVersion: fixtures.SanitisationVersion,
		ClusterName: Cluster().Name, ClusterVersion: "v1.34.2", CapturedAt: base, VirtLensVersion: fixtures.DemoVersion, FullRead: true,
	}}
	b.Prometheus = g.prometheus()
	b.Lists = append(b.Lists, g.lists()...)
	sort.Slice(b.Lists, func(i, j int) bool { return b.Lists[i].ID() < b.Lists[j].ID() })
	b.Subresources = guestAnswers(b.Lists)
	return b
}

type gen struct {
	rnd    *rand.Rand
	usedIP map[string]bool
	taken  map[string]bool
	out    map[string]*fixtures.List
}

func (g *gen) list(group, version, resource string) *fixtures.List {
	if g.out == nil {
		g.out = map[string]*fixtures.List{}
	}
	id := group + "/" + resource
	if g.out[id] == nil {
		g.out[id] = &fixtures.List{Group: group, Version: version, Resource: resource}
	}
	return g.out[id]
}

// addNamed adds the one object of a kind that is a single named object (the monitoring ConfigMap), which has its own
// list beside the list of the same resource.
func (g *gen) addNamed(group, version, resource, name string, o map[string]any) {
	if g.out == nil {
		g.out = map[string]*fixtures.List{}
	}
	id := group + "/" + resource + "/" + name
	if g.out[id] == nil {
		g.out[id] = &fixtures.List{Group: group, Version: version, Resource: resource, Name: name}
	}
	g.out[id].Items = append(g.out[id].Items, snapshot.Object(o))
}

func (g *gen) add(group, version, resource string, o map[string]any) {
	l := g.list(group, version, resource)
	l.Items = append(l.Items, snapshot.Object(o))
}

// lists returns every list with its items normalised to plain decoded JSON and
// sorted by namespace and name.
func (g *gen) lists() []fixtures.List {
	var out []fixtures.List
	for _, l := range g.out {
		raw, err := json.Marshal(l.Items)
		if err != nil {
			panic(err) // the generator builds only JSON-encodable values
		}
		var items []snapshot.Object
		if err := json.Unmarshal(raw, &items); err != nil {
			panic(err)
		}
		sort.SliceStable(items, func(i, j int) bool {
			return items[i].Str("metadata", "namespace")+"/"+items[i].Str("metadata", "name") <
				items[j].Str("metadata", "namespace")+"/"+items[j].Str("metadata", "name")
		})
		out = append(out, fixtures.List{Group: l.Group, Version: l.Version, Resource: l.Resource, Name: l.Name, Items: items})
	}
	return out
}

func (g *gen) uid() string {
	return fmt.Sprintf("%08x-%04x-4%03x-8%03x-%012x", g.rnd.Uint32(), g.rnd.Uint32()&0xffff, g.rnd.Uint32()&0xfff, g.rnd.Uint32()&0xfff, g.rnd.Uint64()&0xffffffffffff)
}

func (g *gen) age(minDays, maxDays int) string {
	d := minDays + g.rnd.IntN(maxDays-minDays+1)
	return base.Add(-time.Duration(d)*24*time.Hour - time.Duration(g.rnd.IntN(86400))*time.Second).Format(time.RFC3339)
}

func (g *gen) mac() string {
	return fmt.Sprintf("02:00:00:%02x:%02x:%02x", g.rnd.IntN(256), g.rnd.IntN(256), g.rnd.IntN(256))
}

func (g *gen) ip(node string) string {
	var idx int
	_, _ = fmt.Sscanf(node, "node-%d", &idx)
	for {
		ip := fmt.Sprintf("10.%d.%d.%d", 127+idx, 2+g.rnd.IntN(60), 2+g.rnd.IntN(250))
		if !g.usedIP[ip] {
			g.usedIP[ip] = true
			return ip
		}
	}
}

func (g *gen) pick(options ...string) string { return options[g.rnd.IntN(len(options))] }

// specials are VMs in states the fixed core lacks.
func (g *gen) specials() []vmDef {
	return []vmDef{
		{ns: "prod", name: "mig-01", status: "Migrating", node: "node-2", ip: g.ip("node-2"), guestOS: "Red Hat Enterprise Linux 9.6", sockets: 1, cores: 4, mem: "16Gi", instance: true, agent: true},
		{ns: "data", name: "import-01", status: "DataVolumeError", sockets: 1, cores: 2, mem: "8Gi"},
		{ns: "dev", name: "pending-01", status: "WaitingForVolumeBinding", sockets: 1, cores: 2, mem: "4Gi"},
		// Sized by an instance type: one in the VM's namespace, and one that was deleted.
		{ns: "dev", name: "custom-it-01", status: "Stopped", instancetype: "small-custom", itNamespaced: true, itRevision: true},
		{ns: "dev", name: "legacy-it-01", status: "Stopped", instancetype: "old-small"},
	}
}

var (
	fillerRoles = []string{"app", "api", "worker", "ingest", "report", "svc", "jump", "mq"}
	fillerOS    = []string{"Red Hat Enterprise Linux 9.6", "Red Hat Enterprise Linux 8.10", "Ubuntu 24.04.2 LTS", "Fedora Linux 42 (Cloud Edition)", "Debian GNU/Linux 12 (bookworm)"}
)

// filler is one more VM, mostly running, on any node.
func (g *gen) filler() vmDef {
	var ns, name string
	for {
		ns = g.pick("prod", "prod", "dev", "data", "edge")
		name = fmt.Sprintf("%s-%02d", g.pick(fillerRoles...), 1+g.rnd.IntN(9))
		if !g.taken[ns+"/"+name] {
			g.taken[ns+"/"+name] = true
			break
		}
	}
	cores := []int{1, 2, 2, 4, 4, 8}[g.rnd.IntN(6)]
	d := vmDef{ns: ns, name: name, status: "Running", sockets: 1, cores: cores,
		mem: g.pick("2Gi", "4Gi", "8Gi", "16Gi", "32Gi"), instance: true, agent: g.rnd.IntN(10) != 0}
	if g.rnd.IntN(6) == 0 {
		d.status, d.instance, d.agent = "Stopped", false, false
		d.osAnnotation = g.pick("rhel9", "ubuntu", "fedora")
		return d
	}
	d.node = fmt.Sprintf("node-%d", 1+g.rnd.IntN(nodeCount))
	d.ip = g.ip(d.node)
	if d.agent {
		d.guestOS = g.pick(fillerOS...)
	} else {
		d.osAnnotation = g.pick("rhel9", "ubuntu")
	}
	return d
}

// Properties the health checks will look at, on named core VMs.
var (
	evictNone      = map[string]bool{"dev-01": true, "dev-02": true, "build-01": true, "sandbox-01": true}
	notMigratable  = map[string]bool{"gateway-01": true}
	windows        = map[string]bool{"test-win-01": true, "test-win-02": true}
	golden         = map[string]bool{"web-01": true, "web-02": true, "web-03": true, "db-01": true, "dev-01": true, "etl-01": true}
	storageClasses = []string{"ocs-storagecluster-ceph-rbd-virtualization", "ocs-storagecluster-ceph-rbd-virtualization", "ocs-storagecluster-cephfs", "ibmc-vpc-block-10iops-tier"}
)

func (g *gen) vm(d vmDef) {
	vm, vmi := d.vm(), d.vmi()
	meta := vm.Map("metadata")
	meta["uid"] = g.uid()
	meta["creationTimestamp"] = g.age(5, 400)
	meta["labels"] = map[string]any{"app": d.name, "vm.kubevirt.io/name": d.name}
	spec := vm.Map("spec")
	spec["runStrategy"] = map[bool]string{true: "Always", false: "Halted"}[d.status != "Stopped"]
	tpl := spec["template"].(map[string]any)["spec"].(map[string]any)
	tpl["evictionStrategy"] = map[bool]string{true: "None", false: "LiveMigrate"}[evictNone[d.name]]
	dom := tpl["domain"].(map[string]any)
	// A VM whose CPU or memory differs from its instance's has room to grow: the maximums hot-plug needs.
	if d.runSockets > 0 {
		dom["cpu"].(map[string]any)["maxSockets"] = 8
	}
	if d.memNow != "" {
		dom["memory"].(map[string]any)["maxGuest"] = "64Gi"
	}
	mac := g.mac()
	dom["devices"] = map[string]any{
		"disks":      []any{map[string]any{"name": "rootdisk", "disk": map[string]any{"bus": "virtio"}}},
		"interfaces": []any{map[string]any{"name": "default", "model": "virtio", "masquerade": map[string]any{}, "macAddress": mac}},
	}

	claim := d.name + "-rootdisk"
	root := map[string]any{"name": "rootdisk"}
	useDV := golden[d.name] || d.status == "DataVolumeError" || g.rnd.IntN(10) < 6
	if useDV {
		root["dataVolume"] = map[string]any{"name": claim}
	} else {
		root["persistentVolumeClaim"] = map[string]any{"claimName": claim}
	}
	size := g.pick("30Gi", "50Gi", "100Gi", "200Gi")
	if useDV {
		spec["dataVolumeTemplates"] = []any{map[string]any{"metadata": map[string]any{"name": claim},
			"spec": map[string]any{"storage": map[string]any{"resources": map[string]any{"requests": map[string]any{"storage": size}}}}}}
	}
	vols := []any{root}
	if windows[d.name] {
		vols = append(vols, map[string]any{"name": "sysprep", "sysprep": map[string]any{}})
	} else {
		vols = append(vols, map[string]any{"name": "cloudinitdisk", "cloudInitNoCloud": map[string]any{}})
	}
	tpl["volumes"] = vols
	if d.instancetype != "" {
		delete(dom, "memory")
		delete(dom, "cpu")
		spec["preference"] = map[string]any{"name": "rhel.9"}
	}

	ready := d.status == "Running" || d.status == "Migrating"
	st := vm.Map("status")
	st["created"] = d.instance
	st["ready"] = ready
	st["conditions"] = []any{map[string]any{"type": "Ready", "status": title(ready)}}
	st["volumeSnapshotStatuses"] = []any{map[string]any{"name": "rootdisk", "enabled": true}}
	g.add("kubevirt.io", "v1", "virtualmachines", vm)

	g.volume(d, claim, useDV, size)
	if !d.instance {
		return
	}
	imd := vmi.Map("metadata")
	imd["uid"] = g.uid()
	imd["creationTimestamp"] = g.age(0, 30)
	ist := vmi.Map("status")
	phase := "Running"
	conds := []any{map[string]any{"type": "Ready", "status": title(ready)}}
	if d.node == "" {
		phase = "Scheduling"
		conds = []any{map[string]any{"type": "PodScheduled", "status": "False", "reason": "Unschedulable",
			"message": "0/6 nodes are available: 6 Insufficient memory."}}
	} else {
		conds = append(conds, map[string]any{"type": "LiveMigratable", "status": title(!notMigratable[d.name])})
		if notMigratable[d.name] {
			conds[len(conds)-1].(map[string]any)["reason"] = "DisksNotLiveMigratable"
			conds[len(conds)-1].(map[string]any)["message"] = "cannot migrate VMI: PVC " + claim + " is not shared, live migration requires that all PVCs must be shared (using ReadWriteMany access mode)"
		}
		if d.status == "Paused" {
			conds = append(conds, map[string]any{"type": "Paused", "status": "True", "reason": "PausedByUser"})
		}
	}
	if d.node != "" {
		ist["phaseTransitionTimestamps"] = []any{map[string]any{"phase": "Running", "phaseTransitionTimestamp": imd["creationTimestamp"]}}
		ist["machine"] = map[string]any{"type": "pc-q35-rhel9.6.0"}
		ist["volumeStatus"] = []any{map[string]any{"name": "rootdisk",
			"persistentVolumeClaimInfo": map[string]any{"claimName": claim, "capacity": map[string]any{"storage": size}}}}
	}
	ist["phase"] = phase
	ist["conditions"] = append(conds, ist["conditions"].([]any)...)
	if ifs, ok := ist["interfaces"].([]any); ok {
		ifs[0].(map[string]any)["mac"] = mac
	}
	if d.status == "Migrating" {
		ist["migrationState"] = map[string]any{"sourceNode": d.node, "targetNode": "node-4", "completed": false,
			"startTimestamp": base.Add(-2 * time.Minute).Format(time.RFC3339), "migrationUid": g.uid()}
	}
	g.add("kubevirt.io", "v1", "virtualmachineinstances", vmi)
}

func title(b bool) string {
	if b {
		return "True"
	}
	return "False"
}

// volume adds the PVC and, when the VM uses one, the DataVolume under it.
func (g *gen) volume(d vmDef, claim string, useDV bool, size string) {
	sc := storageClasses[g.rnd.IntN(len(storageClasses))]
	phase, dvPhase := "Bound", "Succeeded"
	switch d.status {
	case "WaitingForVolumeBinding":
		phase, dvPhase = "Pending", "WaitForFirstConsumer"
	case "DataVolumeError":
		dvPhase = "Failed"
	}
	// A claim on the file storage class holds a file system; the others are block volumes.
	mode := map[bool]string{true: "Filesystem", false: "Block"}[sc == "ocs-storagecluster-cephfs"]
	pvc := map[string]any{
		"metadata": map[string]any{"name": claim, "namespace": d.ns, "uid": g.uid(), "creationTimestamp": g.age(5, 400)},
		"spec": map[string]any{"accessModes": []any{map[bool]string{true: "ReadWriteMany", false: "ReadWriteOnce"}[sc != "ibmc-vpc-block-10iops-tier" && d.name != "gateway-01"]},
			"storageClassName": sc, "volumeMode": mode, "resources": map[string]any{"requests": map[string]any{"storage": size}}},
		"status": map[string]any{"phase": phase},
	}
	if phase == "Bound" {
		pvc["spec"].(map[string]any)["volumeName"] = "pvc-" + g.uid()
		pvc["status"].(map[string]any)["capacity"] = map[string]any{"storage": size}
	}
	g.add("", "v1", "persistentvolumeclaims", pvc)
	if !useDV {
		return
	}
	dv := map[string]any{
		"metadata": map[string]any{"name": claim, "namespace": d.ns, "uid": g.uid(), "creationTimestamp": g.age(5, 400)},
		"spec": map[string]any{
			"source":  map[string]any{"registry": map[string]any{"url": "docker://quay.io/containerdisks/" + g.pick("centos-stream:9", "fedora:42", "ubuntu:24.04")}},
			"storage": map[string]any{"storageClassName": sc, "resources": map[string]any{"requests": map[string]any{"storage": size}}},
		},
		"status": map[string]any{"phase": dvPhase, "progress": map[string]string{"Succeeded": "100.0%", "Failed": "N/A"}[dvPhase]},
	}
	if dvPhase == "Failed" {
		dv["status"].(map[string]any)["conditions"] = []any{map[string]any{"type": "Running", "status": "False", "reason": "Error",
			"message": "Unable to connect to the image source: connection refused"}}
	}
	g.add("cdi.kubevirt.io", "v1beta1", "datavolumes", dv)
}

// nodes adds six bare metal workers as a ROVS cluster on IBM Cloud VPC shows
// them: named by address-like names here (the demo's own), three zones, a bare
// metal profile each, 0.5 cores of the processors held back, one cordoned.
func (g *gen) nodes() {
	for i := 1; i <= nodeCount; i++ {
		name := fmt.Sprintf("node-%d", i)
		profile, cpu, memKi := "bx2d-metal-96x384", "96", "394240000Ki"
		allocMem := "376Gi"
		if i > 4 {
			profile, memKi, allocMem = "mx2d-metal-96x768", "788480000Ki", "752Gi"
		}
		labels := map[string]any{
			"kubernetes.io/hostname": name, "kubernetes.io/arch": "amd64", "kubernetes.io/os": "linux",
			"node-role.kubernetes.io/worker": "", "node.openshift.io/os_id": "rhcos",
			"node.kubernetes.io/instance-type":                         profile,
			"topology.kubernetes.io/region":                            "demo-region",
			"topology.kubernetes.io/zone":                              fmt.Sprintf("demo-region-%d", 1+(i-1)%3),
			"kubevirt.io/schedulable":                                  map[bool]string{true: "false", false: "true"}[i == 5],
			"feature.node.kubernetes.io/cpu-hardware_multithreading":   "true",
			"host-model-cpu.node.kubevirt.io/Cascadelake-Server-noTSX": "true",
		}
		spec := map[string]any{"unschedulable": i == 5}
		if i == 6 {
			spec["taints"] = []any{map[string]any{"key": "dedicated", "value": "virt", "effect": "NoSchedule"}}
		}
		g.add("", "v1", "nodes", map[string]any{
			"metadata": map[string]any{"name": name, "uid": g.uid(), "creationTimestamp": g.age(200, 400), "labels": labels},
			"spec":     spec,
			"status": map[string]any{
				"capacity": map[string]any{"cpu": cpu, "memory": memKi, "pods": "250"}, "allocatable": map[string]any{"cpu": "95500m", "memory": allocMem, "pods": "250"},
				"conditions": []any{
					map[string]any{"type": "MemoryPressure", "status": "False"}, map[string]any{"type": "DiskPressure", "status": "False"},
					map[string]any{"type": "PIDPressure", "status": "False"}, map[string]any{"type": "Ready", "status": "True"}},
				"addresses": []any{map[string]any{"type": "InternalIP", "address": fmt.Sprintf("10.240.0.%d", 3+i)}, map[string]any{"type": "Hostname", "address": name}},
				"nodeInfo": map[string]any{"kubeletVersion": "v1.34.2", "osImage": "Red Hat Enterprise Linux CoreOS 9.6.20260101-0",
					"kernelVersion": "5.14.0-570.el9.x86_64", "architecture": "amd64"},
			},
		})
	}
}

// virtHandlers adds one ready virt-handler pod per node, as the DaemonSet makes.
func (g *gen) virtHandlers() {
	for i := 1; i <= nodeCount; i++ {
		g.add("", "v1", "pods", map[string]any{
			"metadata": map[string]any{"name": fmt.Sprintf("virt-handler-%05x", g.rnd.IntN(0xfffff)), "namespace": "openshift-cnv",
				"labels": map[string]any{"kubevirt.io": "virt-handler"}},
			"spec":   map[string]any{"nodeName": fmt.Sprintf("node-%d", i)},
			"status": map[string]any{"phase": "Running", "conditions": []any{map[string]any{"type": "Ready", "status": "True"}}},
		})
	}
}

// instancetypes adds the cluster-wide instance types the core VMs name and one
// in dev. The deleted type legacy-it-01 names is not among them.
func (g *gen) instancetypes() {
	for _, it := range []struct {
		name string
		cpu  int
		mem  string
	}{{"u1.medium", 1, "4Gi"}, {"u1.large", 2, "8Gi"}, {"u1.xlarge", 4, "16Gi"}} {
		g.add("instancetype.kubevirt.io", "v1beta1", "virtualmachineclusterinstancetypes", map[string]any{
			"metadata": map[string]any{"name": it.name, "uid": g.uid(), "creationTimestamp": g.age(300, 400)},
			"spec":     map[string]any{"cpu": map[string]any{"guest": it.cpu}, "memory": map[string]any{"guest": it.mem}},
		})
	}
	// custom-it-01 was created when small-custom had 4 vCPUs and 4 GiB; it has been edited down since.
	g.add("apps", "v1", "controllerrevisions", map[string]any{
		"metadata": map[string]any{"name": "custom-it-01-small-custom-rev1", "namespace": "dev", "uid": g.uid(), "creationTimestamp": g.age(30, 200),
			"labels": map[string]any{"instancetype.kubevirt.io/object-name": "small-custom"}},
		"data": map[string]any{"spec": map[string]any{"cpu": map[string]any{"guest": 4}, "memory": map[string]any{"guest": "4Gi"}}},
	})
	g.add("instancetype.kubevirt.io", "v1beta1", "virtualmachineinstancetypes", map[string]any{
		"metadata": map[string]any{"name": "small-custom", "namespace": "dev", "uid": g.uid(), "creationTimestamp": g.age(30, 200)},
		"spec":     map[string]any{"cpu": map[string]any{"guest": 2}, "memory": map[string]any{"guest": "2Gi"}},
	})
}

// console adds the Console object whose status names the web console.
func (g *gen) console() {
	g.add("config.openshift.io", "v1", "consoles", map[string]any{
		"metadata": map[string]any{"name": "cluster", "uid": g.uid(), "creationTimestamp": g.age(300, 400)},
		"status":   map[string]any{"consoleURL": "https://console-openshift-console.apps.demo.example.test"},
	})
}

// clusterObjects adds the Infrastructure and ClusterVersion objects that name the
// demo cluster. It draws nothing from the random source, so no other object moves.
func (g *gen) clusterObjects() {
	g.add("config.openshift.io", "v1", "infrastructures", map[string]any{
		"metadata": map[string]any{"name": "cluster"},
		"status": map[string]any{
			"infrastructureName": Cluster().Name,
			"apiServerURL":       "https://api.demo.example.test:6443",
			"platformStatus":     map[string]any{"type": "IBMCloud"},
		},
	})
	g.add("config.openshift.io", "v1", "clusterversions", map[string]any{
		"metadata": map[string]any{"name": "version"},
		"spec":     map[string]any{"clusterID": "5d1c0f7e-3a42-4c8e-9b61-7f2a8e6d4c10"},
		"status": map[string]any{
			"desired": map[string]any{"version": "4.21.9"},
			"history": []any{map[string]any{"state": "Completed", "version": "4.21.9"}, map[string]any{"state": "Completed", "version": "4.21.7"}},
		},
	})
}

func (g *gen) namespaces() {
	for _, ns := range []string{"prod", "dev", "data", "edge", "default", "openshift-cnv"} {
		g.add("", "v1", "namespaces", map[string]any{
			"metadata": map[string]any{"name": ns, "uid": g.uid(), "creationTimestamp": g.age(300, 400)},
			"status":   map[string]any{"phase": "Active"},
		})
	}
}

func (g *gen) storageClasses() {
	for _, sc := range []struct{ name, provisioner, mode string }{
		{"ocs-storagecluster-ceph-rbd-virtualization", "openshift-storage.rbd.csi.ceph.com", "Immediate"},
		{"ocs-storagecluster-cephfs", "openshift-storage.cephfs.csi.ceph.com", "Immediate"},
		{"ibmc-vpc-block-10iops-tier", "vpc.block.csi.ibm.io", "WaitForFirstConsumer"},
	} {
		meta := map[string]any{"name": sc.name, "uid": g.uid(), "creationTimestamp": g.age(300, 400)}
		if sc.name == storageClasses[0] {
			meta["annotations"] = map[string]any{"storageclass.kubernetes.io/is-default-class": "true"}
		}
		g.add("storage.k8s.io", "v1", "storageclasses", map[string]any{
			"metadata": meta, "provisioner": sc.provisioner, "volumeBindingMode": sc.mode, "allowVolumeExpansion": true, "reclaimPolicy": "Delete",
		})
	}
}

// running lists the VMs with a running instance on a node.
func running(defs []vmDef) []vmDef {
	var out []vmDef
	for _, d := range defs {
		if d.instance && d.node != "" {
			out = append(out, d)
		}
	}
	return out
}

func (g *gen) snapshots(defs []vmDef) {
	vms := running(defs)
	for i := range 7 {
		d := vms[g.rnd.IntN(len(vms))]
		name := fmt.Sprintf("%s-snap-%d", d.name, i+1)
		phase, ready := "Succeeded", true
		status := map[string]any{"phase": phase, "readyToUse": ready, "creationTime": g.age(0, 60)}
		if i == 6 {
			status = map[string]any{"phase": "Failed", "readyToUse": false, "conditions": []any{map[string]any{
				"type": "Ready", "status": "False", "reason": "Error", "message": "failed to take snapshot: volume snapshot class not found"}}}
		}
		g.add("snapshot.kubevirt.io", "v1beta1", "virtualmachinesnapshots", map[string]any{
			"metadata": map[string]any{"name": name, "namespace": d.ns, "uid": g.uid(), "creationTimestamp": g.age(0, 60)},
			"spec":     map[string]any{"source": map[string]any{"apiGroup": "kubevirt.io", "kind": "VirtualMachine", "name": d.name}},
			"status":   status,
		})
	}
}

func (g *gen) migrations(defs []vmDef) {
	vms := running(defs)
	for i, phase := range []string{"Succeeded", "Succeeded", "Succeeded", "Failed", "Running"} {
		d := vms[g.rnd.IntN(len(vms))]
		src := d.node
		dst := fmt.Sprintf("node-%d", 1+g.rnd.IntN(nodeCount))
		if phase == "Running" {
			d, src, dst = vms[0], "node-2", "node-4"
			for _, v := range vms {
				if v.name == "mig-01" {
					d = v
				}
			}
		}
		start := base.Add(-time.Duration(1+i*7) * time.Hour)
		state := map[string]any{"sourceNode": src, "targetNode": dst, "startTimestamp": start.Format(time.RFC3339), "mode": "PreCopy"}
		switch phase {
		case "Succeeded":
			state["completed"], state["endTimestamp"] = true, start.Add(40*time.Second).Format(time.RFC3339)
		case "Failed":
			state["failed"], state["failureReason"] = true, "migration timed out after 150 seconds per GiB of data"
			state["endTimestamp"] = start.Add(5 * time.Minute).Format(time.RFC3339)
		}
		g.add("kubevirt.io", "v1", "virtualmachineinstancemigrations", map[string]any{
			"metadata": map[string]any{"name": fmt.Sprintf("kubevirt-migrate-vm-%05x", g.rnd.IntN(0xfffff)), "namespace": d.ns, "uid": g.uid(), "creationTimestamp": start.Format(time.RFC3339)},
			"spec":     map[string]any{"vmiName": d.name},
			"status":   map[string]any{"phase": phase, "migrationState": state},
		})
	}
}

func (g *gen) events(defs []vmDef) {
	ev := func(d vmDef, kind, typ, reason, msg string, age time.Duration) {
		ts := base.Add(-age).Format(time.RFC3339)
		g.add("", "v1", "events", map[string]any{
			"metadata": map[string]any{"name": fmt.Sprintf("%s.%012x", d.name, g.rnd.Uint64()&0xffffffffffff), "namespace": d.ns, "uid": g.uid(), "creationTimestamp": ts},
			"type":     typ, "reason": reason, "message": msg, "count": 1 + g.rnd.IntN(3),
			"firstTimestamp": ts, "lastTimestamp": ts,
			"involvedObject": map[string]any{"kind": kind, "name": d.name, "namespace": d.ns},
			"source":         map[string]any{"component": "virt-controller"},
		})
	}
	for _, d := range running(defs)[:14] {
		ev(d, "VirtualMachineInstance", "Normal", "Started", "VirtualMachineInstance started.", time.Duration(1+g.rnd.IntN(300))*time.Hour)
	}
	for _, d := range defs {
		switch d.name {
		case "etl-03":
			ev(d, "VirtualMachineInstance", "Warning", "FailedScheduling", "0/6 nodes are available: 6 Insufficient memory.", 3*time.Hour)
		case "pending-01":
			ev(d, "VirtualMachine", "Warning", "FailedBinding", "waiting for first consumer to be created before binding", 30*time.Minute)
		case "import-01":
			ev(d, "VirtualMachine", "Warning", "Error", "Unable to connect to the image source: connection refused", 2*time.Hour)
		case "mig-01":
			ev(d, "VirtualMachineInstance", "Normal", "Migrating", "VirtualMachineInstance is migrating.", 2*time.Minute)
		case "build-02":
			ev(d, "VirtualMachineInstance", "Normal", "Paused", "VMI was paused by the user.", 5*time.Hour)
		case "gateway-01":
			ev(d, "VirtualMachineInstance", "Warning", "FailedMigration", "cannot migrate VMI: PVC is not shared", 26*time.Hour)
		}
	}
}
