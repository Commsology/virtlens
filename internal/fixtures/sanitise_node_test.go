package fixtures_test

import (
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// Real-looking values of a ROVS bare metal worker on IBM Cloud VPC. Every string
// in realNodeStrings must be gone from the sanitised bundle.
const (
	nodeIP        = "10.243.64.5"
	nodeIP2       = "10.243.64.6"
	podIP         = "172.30.14.9"
	clusterID     = "d4c9v2jw0e5q8h1k3a6g"
	workerID      = "kube-d4c9v2jw0e5q8h1k3a6g-default-0000a1b2"
	workerPoolID  = "d4c9v2jw0e5q8h1k3a6g-a1b2c3d4"
	instanceID    = "02c7_1c3f5ab2-1111-4222-8333-444455556666"
	subnetID      = "02c7-5d6e7f80-aaaa-4bbb-8ccc-ddddeeeeffff"
	accountID     = "0123456789abcdef0123456789abcdef"
	machineID     = "fedcba9876543210fedcba9876543210"
	systemUUID    = "9a8b7c6d-1234-4abc-9def-0123456789ab"
	bootID        = "aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee"
	customerImage = "de.icr.io/acmepayroll/batch-tools:7"
	vpcVolume     = "kubernetes.io/csi/vpc.block.csi.ibm.io^r010-3f2a1b0c-9999-4888-8777-666655554444"
)

var realNodeStrings = []string{
	nodeIP, nodeIP2, podIP, clusterID, workerID, workerPoolID, instanceID, subnetID, accountID, machineID, systemUUID, bootID,
	"acmepayroll", "r010-3f2a1b0c", "0000a1b2", "example-cluster", "api.example-cluster",
}

func rovsWorker(ip string) snapshot.Object {
	return snapshot.Object{
		"apiVersion": "v1", "kind": "Node",
		"metadata": map[string]any{
			"name": ip, "uid": "7f7f7f7f-1111-4222-8333-999999999999", "creationTimestamp": "2026-09-01T10:00:00Z",
			"labels": map[string]any{
				"beta.kubernetes.io/arch": "amd64", "beta.kubernetes.io/os": "linux",
				"beta.kubernetes.io/instance-type":                         "bx2d-metal-96x384",
				"node.kubernetes.io/instance-type":                         "bx2d-metal-96x384",
				"failure-domain.beta.kubernetes.io/region":                 "eu-de",
				"failure-domain.beta.kubernetes.io/zone":                   "eu-de-2",
				"topology.kubernetes.io/region":                            "eu-de",
				"topology.kubernetes.io/zone":                              "eu-de-2",
				"ibm-cloud.kubernetes.io/iaas-provider":                    "vpc-gen2",
				"ibm-cloud.kubernetes.io/instance-id":                      instanceID,
				"ibm-cloud.kubernetes.io/machine-type":                     "bx2d-metal-96x384",
				"ibm-cloud.kubernetes.io/os":                               "REDHAT_8_64",
				"ibm-cloud.kubernetes.io/region":                           "eu-de",
				"ibm-cloud.kubernetes.io/subnet-id":                        subnetID,
				"ibm-cloud.kubernetes.io/worker-id":                        workerID,
				"ibm-cloud.kubernetes.io/worker-pool-id":                   workerPoolID,
				"ibm-cloud.kubernetes.io/worker-pool-name":                 "default",
				"ibm-cloud.kubernetes.io/worker-version":                   "4.21.17_1534_openshift",
				"ibm-cloud.kubernetes.io/zone":                             "eu-de-2",
				"kubernetes.io/arch":                                       "amd64",
				"kubernetes.io/hostname":                                   ip,
				"kubernetes.io/os":                                         "linux",
				"node-role.kubernetes.io/worker":                           "",
				"node.openshift.io/os_id":                                  "rhcos",
				"kubevirt.io/schedulable":                                  "true",
				"feature.node.kubernetes.io/cpu-hardware_multithreading":   "true",
				"cpu-model.node.kubevirt.io/Cascadelake-Server-noTSX":      "true",
				"host-model-cpu.node.kubevirt.io/Cascadelake-Server-noTSX": "true",
			},
			"annotations": map[string]any{
				"csi.volume.kubernetes.io/nodeid":                        "{\"vpc.block.csi.ibm.io\":\"" + instanceID + "\"}",
				"k8s.ovn.org/host-cidrs":                                 "[\"" + ip + "/24\"]",
				"k8s.ovn.org/node-primary-ifaddr":                        "{\"ipv4\":\"" + ip + "/24\"}",
				"k8s.ovn.org/node-chassis-id":                            systemUUID,
				"machineconfiguration.openshift.io/currentConfig":        "rendered-worker-" + machineID,
				"volumes.kubernetes.io/controller-managed-attach-detach": "true",
				"kubectl.kubernetes.io/last-applied-configuration":       "{\"host\":\"" + ip + "\"}",
			},
			"managedFields": []any{map[string]any{"manager": "kubelet"}},
		},
		"spec": map[string]any{
			"providerID": "ibm://" + accountID + "///" + clusterID + "/" + workerID,
			"taints":     []any{map[string]any{"key": "dedicated", "value": "virt", "effect": "NoSchedule"}},
			"podCIDR":    "172.30.14.0/24", "podCIDRs": []any{"172.30.14.0/24"},
		},
		"status": map[string]any{
			"capacity":    map[string]any{"cpu": "96", "memory": "394240000Ki", "pods": "250"},
			"allocatable": map[string]any{"cpu": "95500m", "memory": "376Gi", "pods": "250"},
			"conditions": []any{
				map[string]any{"type": "MemoryPressure", "status": "False", "message": "kubelet has sufficient memory available"},
				map[string]any{"type": "Ready", "status": "True", "message": "kubelet is posting ready status"},
			},
			"addresses": []any{
				map[string]any{"type": "InternalIP", "address": ip}, map[string]any{"type": "Hostname", "address": ip},
			},
			"nodeInfo": map[string]any{
				"machineID": machineID, "systemUUID": systemUUID, "bootID": bootID,
				"kernelVersion": "5.14.0-570.el9.x86_64", "osImage": "Red Hat Enterprise Linux CoreOS 9.6.20260101-0",
				"kubeletVersion": "v1.34.2+abc", "containerRuntimeVersion": "cri-o://1.34.1-2.rhaos4.21.git0.el9", "architecture": "amd64",
			},
			"images": []any{
				map[string]any{"names": []any{"quay.io/openshift-release-dev/ocp-v4.0-art-dev@sha256:" + strings.Repeat("ab", 32), customerImage}, "sizeBytes": float64(1234)},
				map[string]any{"names": []any{"icr.io/armada-master/ibm-vpc-block-csi-driver:v5.2"}, "sizeBytes": float64(99)},
			},
			"volumesAttached": []any{map[string]any{"name": vpcVolume, "devicePath": "/dev/disk/by-id/virtio-3f2a1b0c-9999-4888"}},
			"volumesInUse":    []any{vpcVolume},
		},
	}
}

func nodeBundle() *fixtures.Bundle {
	vmi := snapshot.Object{
		"apiVersion": "kubevirt.io/v1", "kind": "VirtualMachineInstance",
		"metadata": map[string]any{"name": "web-01", "namespace": "acme-lab"},
		"status": map[string]any{
			"nodeName": nodeIP, "phase": "Running",
			"migrationState": map[string]any{"sourceNode": nodeIP, "targetNode": nodeIP2},
		},
	}
	pod := snapshot.Object{
		"metadata": map[string]any{"name": "virt-handler-abcde", "namespace": "openshift-cnv", "labels": map[string]any{"kubevirt.io": "virt-handler"}},
		"spec":     map[string]any{"nodeName": nodeIP},
		"status":   map[string]any{"phase": "Running", "conditions": []any{map[string]any{"type": "Ready", "status": "True"}}},
	}
	return &fixtures.Bundle{
		Meta: fixtures.Meta{BundleVersion: fixtures.BundleVersion, ClusterName: "example-cluster", CapturedAt: time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC), FullRead: true},
		Lists: []fixtures.List{
			{Version: "v1", Resource: "nodes", Items: []snapshot.Object{rovsWorker(nodeIP), rovsWorker(nodeIP2)}},
			{Group: "kubevirt.io", Version: "v1", Resource: "virtualmachineinstances", Items: []snapshot.Object{vmi}},
			{Version: "v1", Resource: "pods", Items: []snapshot.Object{pod}},
		},
	}
}

func sanitisedNodes(t *testing.T) (*fixtures.Bundle, string) {
	t.Helper()
	out, err := fixtures.Sanitise(nodeBundle(), fixtures.Identity{ClusterName: "example-cluster", APIHost: "api.example-cluster.example.com:6443"})
	if err != nil {
		t.Fatal(err)
	}
	names, content := written(t, out)
	return out, strings.ToLower(names + content)
}

func TestNoRealStringOfARovsNodeSurvives(t *testing.T) {
	_, all := sanitisedNodes(t)
	for _, s := range realNodeStrings {
		if i := strings.Index(all, strings.ToLower(s)); i >= 0 {
			t.Errorf("%q survived: ...%s...", s, all[max(0, i-60):min(len(all), i+80)])
		}
	}
	for _, s := range []string{"last-applied", "managedfields"} {
		if strings.Contains(all, s) {
			t.Errorf("%q survived", s)
		}
	}
}

func TestANodeKeepsTheFactsTheNodesTableReadsAndWhatIsNotIdentifying(t *testing.T) {
	out, _ := sanitisedNodes(t)
	var n snapshot.Object
	for _, o := range out.Snapshot().Nodes() {
		n = o
	}
	labels := n.Map("metadata", "labels")
	for k, want := range map[string]string{
		"topology.kubernetes.io/zone": "eu-de-2", "topology.kubernetes.io/region": "eu-de",
		"node.kubernetes.io/instance-type": "bx2d-metal-96x384", "ibm-cloud.kubernetes.io/machine-type": "bx2d-metal-96x384",
		"ibm-cloud.kubernetes.io/zone": "eu-de-2", "ibm-cloud.kubernetes.io/iaas-provider": "vpc-gen2",
		"ibm-cloud.kubernetes.io/worker-pool-name": "default", "ibm-cloud.kubernetes.io/worker-version": "4.21.17_1534_openshift",
		"kubevirt.io/schedulable": "true", "node-role.kubernetes.io/worker": "",
		"feature.node.kubernetes.io/cpu-hardware_multithreading":   "true",
		"host-model-cpu.node.kubevirt.io/Cascadelake-Server-noTSX": "true",
	} {
		if got, ok := labels[k].(string); !ok || got != want {
			t.Errorf("label %s = %#v, want %q", k, labels[k], want)
		}
	}
	for _, k := range []string{"ibm-cloud.kubernetes.io/worker-id", "ibm-cloud.kubernetes.io/worker-pool-id", "ibm-cloud.kubernetes.io/instance-id", "ibm-cloud.kubernetes.io/subnet-id"} {
		v, ok := labels[k].(string)
		if !ok || v == "" {
			t.Errorf("label %s was dropped (%#v); its key must stay so the shape of the node is the same", k, labels[k])
		}
	}
	if got := n.Str("status", "nodeInfo", "kubeletVersion"); got != "v1.34.2+abc" {
		t.Errorf("kubelet version %q", got)
	}
	if got := n.Str("status", "nodeInfo", "kernelVersion"); got != "5.14.0-570.el9.x86_64" {
		t.Errorf("kernel %q", got)
	}
	if got := n.Str("status", "allocatable", "cpu"); got != "95500m" {
		t.Errorf("allocatable cpu %q", got)
	}
	if got := n.List("spec", "taints")[0]; got.Str("key") != "dedicated" || got.Str("effect") != "NoSchedule" {
		t.Errorf("taint %v", got)
	}
}

func TestANodeNamedByItsAddressKeepsOneFakeEverywhereSoLinksStillResolve(t *testing.T) {
	out, _ := sanitisedNodes(t)
	s := out.Snapshot()
	names := map[string]bool{}
	for _, n := range s.Nodes() {
		names[n.Str("metadata", "name")] = true
	}
	if len(names) != 2 {
		t.Fatalf("two nodes became %v", names)
	}
	vmi := s.VMIs()[0]
	if !names[vmi.Str("status", "nodeName")] || !names[vmi.Str("status", "migrationState", "sourceNode")] || !names[vmi.Str("status", "migrationState", "targetNode")] {
		t.Errorf("the instance's node is not a node of the bundle: %v in %v", vmi["status"], names)
	}
	if !names[s.Pods()[0].Str("spec", "nodeName")] {
		t.Errorf("the virt-handler pod's node is not a node of the bundle")
	}
	for n := range names {
		if !strings.HasPrefix(n, "198.18.") && !strings.HasPrefix(n, "198.19.") {
			t.Errorf("node name %q is not in the benchmarking range", n)
		}
	}
	n := s.Nodes()[0]
	for _, a := range n.List("status", "addresses") {
		if a.Str("address") != n.Str("metadata", "name") {
			t.Errorf("address %v differs from the node's name %q", a, n.Str("metadata", "name"))
		}
	}
}

func TestANodeNamedByAHostNameIsHiddenInItsLabelsAddressesAndReferences(t *testing.T) {
	host := "wkr-3.acme-prod.acmecorp.com"
	n := snapshot.Object{"metadata": map[string]any{"name": host, "labels": map[string]any{"kubernetes.io/hostname": host, "node-role.kubernetes.io/worker": ""}},
		"status": map[string]any{"addresses": []any{map[string]any{"type": "Hostname", "address": host}}}}
	vmi := snapshot.Object{"metadata": map[string]any{"name": "v", "namespace": "ns"}, "status": map[string]any{"nodeName": host}}
	b := &fixtures.Bundle{Meta: fixtures.Meta{BundleVersion: fixtures.BundleVersion, ClusterName: "acme-prod"}, Lists: []fixtures.List{
		{Version: "v1", Resource: "nodes", Items: []snapshot.Object{n}},
		{Group: "kubevirt.io", Version: "v1", Resource: "virtualmachineinstances", Items: []snapshot.Object{vmi}}}}
	out, err := fixtures.Sanitise(b, fixtures.Identity{ClusterName: "acme-prod"})
	if err != nil {
		t.Fatal(err)
	}
	names, content := written(t, out)
	all := strings.ToLower(names + content)
	for _, s := range []string{"wkr-3", "acmecorp", "acme-prod"} {
		if strings.Contains(all, s) {
			t.Errorf("%q survived", s)
		}
	}
	s := out.Snapshot()
	if s.Nodes()[0].Str("metadata", "name") != s.VMIs()[0].Str("status", "nodeName") {
		t.Errorf("the node and the instance that names it no longer match")
	}
}

func TestTheNodesTableReadsTheSameFactsFromASanitisedNode(t *testing.T) {
	tbl, _ := tables.Get("nodes")
	raw := nodeBundle().Snapshot()
	clean, _ := sanitisedNodes(t)
	a, b := tbl.Rows(raw)[0].Cells, tbl.Rows(clean.Snapshot())[0].Cells
	for _, k := range []string{"roles", "status", "cpuCapacity", "cpuAllocatable", "cores", "memCapacity", "memAllocatable", "vmCount",
		"schedulableForVMs", "taints", "kubeletVersion", "osImage", "kernel", "zone", "instanceType", "cpuModel", "virtHandler", "conditions"} {
		if k == "taints" {
			continue // a taint's value is a label value the customer chose and is replaced; checked below
		}
		if a[k] != b[k] {
			t.Errorf("%s: raw %#v, sanitised %#v", k, a[k], b[k])
		}
	}
	if a["taints"] != "dedicated=virt:NoSchedule" || !strings.HasPrefix(cellText(b["taints"]), "dedicated=label-value-") || !strings.HasSuffix(cellText(b["taints"]), ":NoSchedule") {
		t.Errorf("taints: raw %#v, sanitised %#v: the value is replaced and the key and effect stay", a["taints"], b["taints"])
	}
	if a["cores"] != int64(48) {
		t.Errorf("the raw node's cores %v: the check above compared two unknowns", a["cores"])
	}
}

func TestACustomerChosenWorkerPoolNameIsReplacedAndTheIBMDefaultIsKept(t *testing.T) {
	node := func(ip, pool string) snapshot.Object {
		return snapshot.Object{"metadata": map[string]any{"name": ip, "labels": map[string]any{
			"ibm-cloud.kubernetes.io/worker-pool-name": pool, "ibm-cloud.kubernetes.io/worker-pool-id": workerPoolID,
			"ibm-cloud.kubernetes.io/pool-name": "acme-payroll-pool", "ibm-cloud.kubernetes.io/region": "eu-de", "ibm-cloud.kubernetes.io/zone": "eu-de-2"}}}
	}
	b := &fixtures.Bundle{Meta: fixtures.Meta{BundleVersion: fixtures.BundleVersion, ClusterName: "example"}, Lists: []fixtures.List{
		{Version: "v1", Resource: "nodes", Items: []snapshot.Object{node(nodeIP, "acme-payroll-pool"), node(nodeIP2, "default")}}}}
	out, err := fixtures.Sanitise(b, fixtures.Identity{ClusterName: "example"})
	if err != nil {
		t.Fatal(err)
	}
	names, content := written(t, out)
	if all := strings.ToLower(names + content); strings.Contains(all, "payroll") || strings.Contains(all, "acme") {
		t.Errorf("the customer's pool name survived: %s", all)
	}
	var pools []string
	for _, n := range out.Snapshot().Nodes() {
		l := n.Map("metadata", "labels")
		pools = append(pools, l.Str("ibm-cloud.kubernetes.io/worker-pool-name"))
		if l.Str("ibm-cloud.kubernetes.io/region") != "eu-de" || l.Str("ibm-cloud.kubernetes.io/zone") != "eu-de-2" {
			t.Errorf("region or zone changed: %v", l)
		}
	}
	if len(pools) != 2 || (pools[0] != "default" && pools[1] != "default") || pools[0] == pools[1] {
		t.Errorf("pool names %v: want one kept as default and one replaced", pools)
	}
}

func TestAWorkerPoolIdAndNodePoolNameAreReplacedWholeAndTheSameEverywhere(t *testing.T) {
	const (
		cluster  = "k7m2x9q4w8r1t5y3u6p0"
		poolID   = cluster + "-5e1f0a9"
		nodePool = poolID + "-b2d4c6e"
	)
	node := snapshot.Object{
		"metadata": map[string]any{"name": nodeIP, "labels": map[string]any{
			"ibm-cloud.kubernetes.io/worker-pool-id": poolID,
			"hypershift.openshift.io/nodePool":       nodePool,
			"topology.kubernetes.io/zone":            "eu-de-2",
		}, "annotations": map[string]any{"kubevirt.io/pool": nodePool}},
		"spec": map[string]any{"providerID": "ibm://" + accountID + "///" + cluster + "/" + poolID},
	}
	b := &fixtures.Bundle{Meta: fixtures.Meta{BundleVersion: fixtures.BundleVersion, ClusterName: "example"}, Lists: []fixtures.List{
		{Version: "v1", Resource: "nodes", Items: []snapshot.Object{node}}}}
	out, err := fixtures.Sanitise(b, fixtures.Identity{ClusterName: "example"})
	if err != nil {
		t.Fatal(err)
	}
	names, content := written(t, out)
	all := strings.ToLower(names + content)
	for _, frag := range []string{cluster, "5e1f0a9", "b2d4c6e"} {
		if strings.Contains(all, frag) {
			t.Errorf("%q survived: %s", frag, all)
		}
	}
	n := out.Snapshot().Nodes()[0]
	l := n.Map("metadata", "labels")
	pool, np := l.Str("ibm-cloud.kubernetes.io/worker-pool-id"), l.Str("hypershift.openshift.io/nodePool")
	if pool == "" || np == "" || pool == np {
		t.Errorf("pool %q and node pool %q must both be set and differ", pool, np)
	}
	if got := n.Map("metadata", "annotations").Str("kubevirt.io/pool"); got != np {
		t.Errorf("the same node pool name became %q here and %q in the label", got, np)
	}
	if !strings.HasSuffix(n.Str("spec", "providerID"), "/"+pool) {
		t.Errorf("providerID %q does not end in the pool fake %q", n.Str("spec", "providerID"), pool)
	}
}

func TestPublicAPIDomainsStayOnLabelAndAnnotationKeysButNotInValues(t *testing.T) {
	keys := []string{"k8s.ovn.org/host-cidrs", "k8s.v1.cni.cncf.io/network-status", "kubevirt.io/schedulable", "cdi.kubevirt.io/storage.pod.restarts",
		"forklift.konveyor.io/plan", "openshift.io/cluster-monitoring", "kubernetes.io/arch", "ibm-cloud.kubernetes.io/zone",
		"node.openshift.io/os_id", "machineconfiguration.openshift.io/state"}
	ann := map[string]any{}
	for _, k := range keys {
		ann[k] = "x.corp.example.com"
	}
	node := snapshot.Object{"metadata": map[string]any{"name": nodeIP, "annotations": ann, "labels": map[string]any{"k8s.ovn.org/zone-name": "z"}}}
	b := &fixtures.Bundle{Meta: fixtures.Meta{BundleVersion: fixtures.BundleVersion, ClusterName: "example"}, Lists: []fixtures.List{
		{Version: "v1", Resource: "nodes", Items: []snapshot.Object{node}}}}
	out, err := fixtures.Sanitise(b, fixtures.Identity{ClusterName: "example"})
	if err != nil {
		t.Fatal(err)
	}
	n := out.Snapshot().Nodes()[0]
	got := n.Map("metadata", "annotations")
	for _, k := range keys {
		v, ok := got[k]
		if !ok {
			t.Errorf("key %s did not survive: %v", k, got)
			continue
		}
		if v == "x.corp.example.com" || strings.Contains(v.(string), "corp") {
			t.Errorf("the value under %s survived: %v", k, v)
		}
	}
	if _, ok := n.Map("metadata", "labels")["k8s.ovn.org/zone-name"]; !ok {
		t.Errorf("label key k8s.ovn.org/zone-name did not survive")
	}
}
