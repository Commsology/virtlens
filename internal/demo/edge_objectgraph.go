package demo

// The edge case of the VM dependency view that reads the cluster's object graph.
// graph-vm runs on node-1 with a data volume (and its claim), a secret mounted as
// a volume, a secondary network and an instance type; the recorded answer of its
// virtualmachines/objectgraph subresource is written the way KubeVirt's source
// builds it (pkg/virt-api/rest/objectgraph.go, read 21 November 2026): the VM at
// the root; its instance with the launcher pod under it; the instance type
// (optional, cluster-wide, so with an empty namespace; core objects have an empty apiGroup, as KubeVirt sends them) and the revision the VM's status points at; the data
// volume with its claim under it; the secret; the network attachment definition
// (optional). **It was not seen on a cluster (UNPROVEN: the real answer, and how the instance type, preference and revision nodes map onto boxes)**: the lab has the gate off, so this
// answer is a hand-written reading of the source, not a recording.
//
// Hand reading of the view built from it, in namespace graph: the spec draws the
// VM, node-1, the data volume, its claim and the claim's class, the secret, the
// network and the instance type (see TestTheObjectGraphEdgeBundle...). The graph
// adds the instance, the launcher pod and the revision: 3 boxes. The data volume,
// claim, secret, network attachment definition and instance type are boxes the
// spec already draws or draws under another kind, so they are not added again.
// no-record has no recorded answer and reads "not read".
func init() {
	const graph = `{
 "objectReference":{"apiGroup":"kubevirt.io","kind":"VirtualMachine","name":"graph-vm","namespace":"graph"},
 "labels":{"kubevirt.io/dependency-type":"Compute"},
 "children":[
  {"objectReference":{"apiGroup":"kubevirt.io","kind":"VirtualMachineInstance","name":"graph-vm","namespace":"graph"},
   "labels":{"kubevirt.io/dependency-type":"Compute"},
   "children":[{"objectReference":{"apiGroup":"","kind":"Pod","name":"virt-launcher-graph-vm-x7k2p","namespace":"graph"},"labels":{"kubevirt.io/dependency-type":"Compute"}}]},
  {"objectReference":{"apiGroup":"instancetype.kubevirt.io","kind":"VirtualMachineClusterInstancetype","name":"u1.medium","namespace":""},"optional":true},
  {"objectReference":{"apiGroup":"apps","kind":"ControllerRevision","name":"graph-vm-u1.medium-rev1","namespace":"graph"}},
  {"objectReference":{"apiGroup":"cdi.kubevirt.io","kind":"DataVolume","name":"graph-vm-root","namespace":"graph"},
   "children":[{"objectReference":{"apiGroup":"","kind":"PersistentVolumeClaim","name":"graph-vm-root","namespace":"graph"}}]},
  {"objectReference":{"apiGroup":"","kind":"Secret","name":"graph-vm-keys","namespace":"graph"}},
  {"objectReference":{"apiGroup":"k8s.cni.cncf.io","kind":"NetworkAttachmentDefinition","name":"vlan10-nad","namespace":"graph"},"optional":true}
 ]}`
	edgeCases["object-graph"] = edge{
		vms: []string{
			`{"metadata":{"name":"graph-vm","namespace":"graph"},"spec":{"runStrategy":"Always","instancetype":{"name":"u1.medium"},
			  "template":{"spec":{"networks":[{"name":"vlan10","multus":{"networkName":"vlan10-nad"}}],
			   "domain":{"devices":{"disks":[{"name":"root","disk":{"bus":"virtio"}}],"interfaces":[{"name":"vlan10","bridge":{}}]}},
			   "volumes":[{"name":"root","dataVolume":{"name":"graph-vm-root"}},{"name":"keys","secret":{"secretName":"graph-vm-keys"}}]}}},
			  "status":{"printableStatus":"Running","created":true}}`,
			`{"metadata":{"name":"no-record","namespace":"graph"},"spec":{"runStrategy":"Halted","template":{"spec":{"domain":{"cpu":{"cores":1},"memory":{"guest":"1Gi"}}}}},
			  "status":{"printableStatus":"Stopped"}}`,
		},
		vmis: []string{
			`{"metadata":{"name":"graph-vm","namespace":"graph"},"spec":{"domain":{"cpu":{"cores":2},"memory":{"guest":"4Gi"}}},
			  "status":{"nodeName":"node-1","phase":"Running","currentCPUTopology":{"cores":2},"memory":{"guestCurrent":"4Gi"}}}`,
		},
		clusterInstancetypes: []string{`{"metadata":{"name":"u1.medium"},"spec":{"cpu":{"guest":2},"memory":{"guest":"4Gi"}}}`},
		pvcs:                 []string{boundPVC("graph", "graph-vm-root", "ocs-storagecluster-ceph-rbd-virtualization", "30Gi", "")},
		nads:                 []string{netNAD("graph", "vlan10-nad", `{"cniVersion":"0.3.1","name":"vlan10-nad","type":"cnv-bridge","bridge":"br-vm","vlan":10}`, "")},
		datavolumes:          []string{`{"metadata":{"name":"graph-vm-root","namespace":"graph"},"spec":{"storage":{"resources":{"requests":{"storage":"30Gi"}}}},"status":{"phase":"Succeeded"}}`},
		subresources:         map[string]string{"graph/graph-vm/objectgraph": graph},
	}
}
