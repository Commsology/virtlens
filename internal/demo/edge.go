package demo

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// EdgeBundles returns the small hand-written bundles in fixtures/edge, by file
// name without the extension. Each holds the objects of one tricky case, written
// as the JSON a cluster returns, so a test can name the case it exercises.
func EdgeBundles() map[string]*fixtures.Bundle {
	out := map[string]*fixtures.Bundle{}
	for name, e := range edgeCases {
		out[name] = e.bundle(name)
	}
	for name, b := range catalogueEdgeBundles() {
		out[name] = b
	}
	return out
}

// edge is one case: JSON objects by kind id.
type edge struct {
	vms, vmis, instancetypes, clusterInstancetypes, consoles []string
	// kinds holds the objects of every other kind, by "group/version/resource"
	// ("" for the core group): the storage and MTV objects of the storage cases.
	kinds                                              map[string][]string
	pvcs, datavolumes, hyperconverged, kubevirts       []string
	nads, udns, cudns, nncps, nnces                    []string
	nnss                                               []string
	volumeSnapshots, snapshotContents, snapshotClasses []string
	vmSnapshots, vmSnapshotContents, groupContents     []string
	// subresources holds the recorded answers of subresources, by "<ns>/<vm>/<name>".
	subresources map[string]string
}

var edgeCases = map[string]edge{
	// Sized only by an instance type: a cluster-wide one, a namespaced one, one
	// that was deleted, and a running VM whose instance type is not in the list.
	"instancetype-only": {
		clusterInstancetypes: []string{
			`{"metadata":{"name":"u1.medium"},"spec":{"cpu":{"guest":1},"memory":{"guest":"4Gi"}}}`,
			`{"metadata":{"name":"u1.xlarge"},"spec":{"cpu":{"guest":4},"memory":{"guest":"16Gi"}}}`,
		},
		instancetypes: []string{
			`{"metadata":{"name":"small-custom","namespace":"team"},"spec":{"cpu":{"guest":2},"memory":{"guest":"2Gi"}}}`,
		},
		vms: []string{
			itVM("it-cluster", `"instancetype":{"name":"u1.medium"},"preference":{"name":"fedora"}`),
			itVM("it-namespaced", `"instancetype":{"name":"small-custom","kind":"VirtualMachineInstancetype"}`),
			itVM("it-missing", `"instancetype":{"name":"deleted-type"}`),
			itVM("it-running", `"instancetype":{"name":"u1.large"},"preference":{"name":"rhel.9"}`),
		},
		vmis: []string{
			`{"metadata":{"name":"it-running","namespace":"team"},
			  "spec":{"domain":{"cpu":{"sockets":2,"cores":1,"threads":1},"memory":{"guest":"8Gi"}}},
			  "status":{"nodeName":"node-1","currentCPUTopology":{"sockets":2,"cores":1,"threads":1},"memory":{"guestCurrent":"8Gi"}}}`,
		},
	},
	// Old VMs that say spec.running, not spec.runStrategy, and VMs whose spec
	// gives no size the table can use.
	"stopped-spec-running": {
		vms: []string{
			`{"metadata":{"name":"old-stopped","namespace":"legacy"},
			  "spec":{"running":false,"template":{"spec":{"domain":{"cpu":{"sockets":2,"cores":1},"memory":{"guest":"2Gi"}}}}},
			  "status":{"printableStatus":"Stopped"}}`,
			`{"metadata":{"name":"old-running","namespace":"legacy"},
			  "spec":{"running":true,"template":{"spec":{"domain":{"cpu":{"cores":1},"memory":{"guest":"1Gi"}}}}},
			  "status":{"printableStatus":"Running"}}`,
			`{"metadata":{"name":"no-sizing","namespace":"legacy"},
			  "spec":{"running":false,"template":{"spec":{"domain":{}}}},
			  "status":{"printableStatus":"Stopped"}}`,
			`{"metadata":{"name":"tiny-request","namespace":"legacy"},
			  "spec":{"running":false,"template":{"spec":{"domain":{"resources":{"requests":{"cpu":"100m","memory":"256Mi"}}}}}},
			  "status":{"printableStatus":"Stopped"}}`,
		},
		vmis: []string{
			`{"metadata":{"name":"old-running","namespace":"legacy"},
			  "status":{"nodeName":"node-2","currentCPUTopology":{"cores":1},"memory":{"guestCurrent":"1Gi"}}}`,
		},
	},
	// A CPU change that is waiting for the guest, one that can never apply
	// because it is above the maximum, and a memory change that is waiting.
	"cpu-hotplug": {
		vms: []string{
			hotVM("hp-pending", `"sockets":4,"cores":1,"threads":1,"maxSockets":8`, "4Gi"),
			hotVM("hp-impossible", `"sockets":16,"cores":1,"threads":1,"maxSockets":8`, "4Gi"),
			hotVM("hp-memory", `"sockets":2,"cores":1,"threads":1,"maxSockets":8`, "8Gi"),
		},
		vmis: []string{
			hotVMI("hp-pending", `"sockets":4,"maxSockets":8`, 2, "4Gi", ""),
			hotVMI("hp-impossible", `"sockets":16,"maxSockets":8`, 2, "4Gi", ""),
			hotVMI("hp-memory", `"sockets":2,"maxSockets":8`, 2, "4Gi", `"maxGuest":"16Gi"`),
		},
		consoles: []string{consoleObj("https://console-openshift-console.apps.edge.example.test")},
	},
	// VMs with no pod network: one running, one stopped, one with no NIC at all.
	"secondary-network-only": {
		vms: []string{
			netVM("sec-running", "Running"),
			netVM("sec-stopped", "Stopped"),
			`{"metadata":{"name":"sec-no-nic","namespace":"net"},
			  "spec":{"runStrategy":"Halted","template":{"spec":{"domain":{"cpu":{"cores":1},"memory":{"guest":"1Gi"},"devices":{"autoattachPodInterface":false}}}}},
			  "status":{"printableStatus":"Stopped"}}`,
		},
		vmis: []string{
			`{"metadata":{"name":"sec-running","namespace":"net"},
			  "status":{"nodeName":"node-3","interfaces":[{"name":"vlan10","ipAddress":"198.51.100.10","ipAddresses":["198.51.100.10","fe80::1"]}]}}`,
		},
		consoles: []string{consoleObj("https://console-openshift-console.apps.edge.example.test/")},
	},
	// Interfaces in every state the NICs table has a cell for: dual stack with a
	// link-local address to skip, a link-local address only, a link that is down,
	// binding plugins, and a VM whose main network is a multus network marked default.
	"nic-states": {
		vms: []string{
			nicVM("ds-01", `{"name":"default","model":"virtio","masquerade":{},"macAddress":"02:00:00:00:01:01"}`, `{"name":"default","pod":{}}`),
			nicVM("ll-01", `{"name":"default","passt":{}},{"name":"second","binding":{"name":"passt"}}`, `{"name":"default","pod":{}},{"name":"second","multus":{"networkName":"net/ll-nad"}}`),
			nicVM("def-01", `{"name":"mgmt","bridge":{}},{"name":"data","bridge":{}}`, `{"name":"mgmt","multus":{"networkName":"mgmt-nad"}},{"name":"data","multus":{"networkName":"data-nad","default":true}}`),
			nicVM("down-01", `{"name":"default","model":"e1000e","masquerade":{}}`, `{"name":"default","pod":{}}`),
		},
		vmis: []string{
			nicVMI("ds-01", "node-1", `{"name":"default","mac":"02:00:00:00:01:01","ipAddress":"10.0.2.5","ipAddresses":["10.0.2.5","fd10:0:2::5","fe80::5"],"linkState":"up","interfaceName":"enp1s0","infoSource":"domain, guest-agent, multus-status","queueCount":4}`),
			nicVMI("ll-01", "node-2", `{"name":"default","ipAddress":"fe80::1","ipAddresses":["fe80::1"],"linkState":"up"},{"name":"second","ipAddress":"169.254.5.5","ipAddresses":["169.254.5.5"]}`),
			nicVMI("def-01", "node-3", `{"name":"mgmt","ipAddress":"192.0.2.10","ipAddresses":["192.0.2.10"],"linkState":"up"},{"name":"data","ipAddress":"198.51.100.20","ipAddresses":["198.51.100.20"],"linkState":"up"}`),
			nicVMI("down-01", "node-4", `{"name":"default","mac":"02:00:00:00:04:04","ipAddress":"10.0.2.9","ipAddresses":["10.0.2.9"],"linkState":"down","infoSource":"domain"}`),
		},
	},
	// Networks of every kind: a hand-made bridge NAD, an OVN localnet NAD, a NAD with a
	// config that is not JSON, a macvlan NAD with DHCP, a layer2 primary UDN and a layer3
	// secondary UDN that is not ready, and a localnet CUDN with a NAD in two namespaces.
	// team's pod network is the primary UDN payroll. By hand: vlan-205 is used by v2 and
	// v3 (v3 has two interfaces on it, counted once) = 2; payroll by v1 and v3, through
	// their pod networks = 2; acme-localnet by a, b and c = 3 (b and c are in infra).
	"network-kinds": {
		nads: []string{
			netNAD("team", "vlan-205", `{"cniVersion":"0.3.1","name":"vlan-205","type":"cnv-bridge","bridge":"br-vm","vlan":205,"mtu":1500,"ipam":{"type":"whereabouts","range":"10.205.4.0/24"}}`, ""),
			netNAD("team", "bare", `{"cniVersion":"0.3.1","name":"bare","type":"bridge","bridge":"br1"}`, ""),
			netNAD("team", "broken", `not json`, ""),
			netNAD("team", "mac", `{"type":"macvlan","master":"ens3","ipam":{"type":"dhcp"}}`, ""),
			netNAD("team", "payroll", `{"cniVersion":"1.0.0","name":"team.payroll","type":"ovn-k8s-cni-overlay","netAttachDefName":"team/payroll","topology":"layer2","role":"primary","subnets":"172.31.8.0/22","mtu":8900}`, "UserDefinedNetwork/payroll"),
			netNAD("team", "acme-localnet", `{"cniVersion":"1.0.0","name":"cluster_udn_acme-localnet","type":"ovn-k8s-cni-overlay","netAttachDefName":"team/acme-localnet","topology":"localnet","role":"secondary","physicalNetworkName":"vpc-vlans","vlanID":205}`, "ClusterUserDefinedNetwork/acme-localnet"),
			netNAD("infra", "acme-localnet", `{"cniVersion":"1.0.0","name":"cluster_udn_acme-localnet","type":"ovn-k8s-cni-overlay","netAttachDefName":"infra/acme-localnet","topology":"localnet","role":"secondary","physicalNetworkName":"vpc-vlans","vlanID":205}`, "ClusterUserDefinedNetwork/acme-localnet"),
		},
		udns: []string{
			`{"metadata":{"name":"payroll","namespace":"team","creationTimestamp":"2026-10-01T10:00:00Z"},"spec":{"topology":"Layer2","layer2":{"role":"Primary","subnets":["172.31.8.0/22"],"mtu":8900}},
			  "status":{"conditions":[{"type":"NetworkCreated","status":"True","reason":"NetworkAttachmentDefinitionCreated","lastTransitionTime":"2026-10-01T10:00:05Z"}]}}`,
			`{"metadata":{"name":"tenant","namespace":"dev"},"spec":{"topology":"Layer3","layer3":{"role":"Secondary","subnets":[{"cidr":"192.168.40.0/24","hostSubnet":26}]}},
			  "status":{"conditions":[{"type":"NetworkCreated","status":"False","reason":"SyncError","message":"failed to create NAD"}]}}`,
		},
		cudns: []string{
			`{"metadata":{"name":"acme-localnet","creationTimestamp":"2026-10-02T10:00:00Z"},"spec":{"namespaceSelector":{"matchLabels":{"net":"yes"}},"network":{"topology":"Localnet",
			  "localnet":{"role":"Secondary","physicalNetworkName":"vpc-vlans","subnets":["10.77.0.0/16"],"vlan":{"mode":"Access","access":{"id":205}}}}},
			  "status":{"conditions":[{"type":"NetworkCreated","status":"True","lastTransitionTime":"2026-10-02T10:00:05Z"}]}}`,
		},
		vms: []string{
			nicVMIn("team", "v1", `{"name":"default","binding":{"name":"l2bridge"}}`, `{"name":"default","pod":{}}`),
			nicVMIn("team", "v2", `{"name":"vlan","bridge":{}}`, `{"name":"vlan","multus":{"networkName":"vlan-205"}}`),
			nicVMIn("team", "v3", `{"name":"default","binding":{"name":"l2bridge"}},{"name":"vlan","bridge":{}},{"name":"vlan2","bridge":{}}`,
				`{"name":"default","pod":{}},{"name":"vlan","multus":{"networkName":"team/vlan-205"}},{"name":"vlan2","multus":{"networkName":"vlan-205"}}`),
			nicVMIn("team", "a", `{"name":"n","bridge":{}}`, `{"name":"n","multus":{"networkName":"acme-localnet"}}`),
			nicVMIn("infra", "b", `{"name":"n","bridge":{}}`, `{"name":"n","multus":{"networkName":"acme-localnet"}}`),
			nicVMIn("infra", "c", `{"name":"n","bridge":{}}`, `{"name":"n","multus":{"networkName":"acme-localnet"}}`),
		},
	},
	// Policies in every state: one that worked on three nodes, one that failed on one,
	// is still applying on another and waits on the third (so the policy is degraded),
	// one whose selector matches no node, an enactment whose policy was deleted, and
	// one whose labels are missing, so its node comes from its name.
	"node-network-states": {
		nncps: []string{
			nncp("policy-a", `"Available","True","SuccessfullyConfigured","3/3 nodes successfully configured"`),
			nncp("policy-b", `"Degraded","True","FailedToConfigure","1/3 nodes failed to configure"`),
			nncp("policy-c", `"Degraded","True","NoMatchingNode","no node matches the selector"`),
		},
		nnces: []string{
			nncePair("node-1", "policy-a", "Available", "SuccessfullyConfigured", "ok"), nncePair("node-2", "policy-a", "Available", "SuccessfullyConfigured", "ok"),
			nncePair("node-3", "policy-a", "Available", "SuccessfullyConfigured", "ok"),
			nncePair("node-1", "policy-b", "Failing", "FailedToConfigure", "bridge br-vm: port enp1 not found"),
			nncePair("node-2", "policy-b", "Progressing", "ConfigurationProgressing", "applying"),
			nncePair("node-3", "policy-b", "Pending", "MaxUnavailableLimitReached", "waiting for node-1"),
			nncePair("node-1", "deleted-policy", "Available", "SuccessfullyConfigured", "ok"),
			`{"metadata":{"name":"node-2.policy-a-copy","creationTimestamp":"2026-11-10T10:00:00Z"},"status":{"conditions":[{"type":"Available","status":"True","reason":"SuccessfullyConfigured","lastTransitionTime":"2026-11-10T10:00:05Z"}]}}`,
		},
	},
	// A Windows guest: EFI with secure boot, a persistent vTPM, Hyper-V
	// enlightenments, sysprep, a template label and a restart that is needed.
	"windows": {
		vms: []string{`{"metadata":{"name":"win-01","namespace":"win","uid":"11111111-1111-4111-8111-111111111111","creationTimestamp":"2026-10-01T08:00:00Z",
		   "labels":{"app":"win-01","vm.kubevirt.io/template":"windows2k22-server-medium","vm.kubevirt.io/template.namespace":"openshift","kubevirt.io/domain":"win-01","team":"ops"},
		   "annotations":{"description":"Windows test VM"}},
		  "spec":{"runStrategy":"Always","preference":{"name":"windows.2k22.virtio"},
		   "template":{"metadata":{"annotations":{"vm.kubevirt.io/os":"windows2k22"}},
		    "spec":{"hostname":"WIN-01","evictionStrategy":"LiveMigrate",
		     "domain":{"cpu":{"sockets":1,"cores":4,"threads":1},"memory":{"guest":"16Gi"},
		      "firmware":{"uuid":"22222222-2222-4222-8222-222222222222","bootloader":{"efi":{"secureBoot":true,"persistent":true}}},
		      "machine":{"type":"pc-q35-rhel9.6.0"},"features":{"hyperv":{"relaxed":{"enabled":true},"vapic":{"enabled":true}}},
		      "devices":{"tpm":{"persistent":true},"disks":[{"name":"rootdisk","disk":{"bus":"sata"}},{"name":"sysprep","cdrom":{"bus":"sata"}}],
		       "interfaces":[{"name":"default","model":"e1000e","masquerade":{}}]}},
		     "networks":[{"name":"default","pod":{}}],
		     "volumes":[{"name":"rootdisk","persistentVolumeClaim":{"claimName":"win-01-root"}},{"name":"sysprep","sysprep":{}}]}}},
		  "status":{"printableStatus":"Running","conditions":[{"type":"Ready","status":"True"},{"type":"RestartRequired","status":"True"}]}}`},
		vmis: []string{`{"metadata":{"name":"win-01","namespace":"win"},
		  "status":{"nodeName":"node-4","phaseTransitionTimestamps":[{"phase":"Pending","phaseTransitionTimestamp":"2026-11-18T08:00:00Z"},{"phase":"Running","phaseTransitionTimestamp":"2026-11-18T08:01:00Z"}],
		   "currentCPUTopology":{"sockets":1,"cores":4,"threads":1},"memory":{"guestCurrent":"16Gi"},"machine":{"type":"pc-q35-rhel9.6.0"},
		   "guestOSInfo":{"prettyName":"Windows Server 2022 Datacenter"},
		   "volumeStatus":[{"name":"rootdisk","persistentVolumeClaimInfo":{"claimName":"win-01-root","capacity":{"storage":"80Gi"}}}],
		   "interfaces":[{"name":"default","mac":"02:00:00:aa:bb:01","ipAddress":"198.51.100.20","ipAddresses":["198.51.100.20"],"linkState":"up"}],
		   "conditions":[{"type":"AgentConnected","status":"True"},
		    {"type":"LiveMigratable","status":"False","reason":"DisksNotLiveMigratable","message":"PVC win-01-root is not shared"},
		    {"type":"StorageLiveMigratable","status":"True"}]}}`},
		consoles: []string{consoleObj("https://console-openshift-console.apps.edge.example.test/")},
	},
}

func nicVM(name, ifaces, networks string) string { return nicVMIn("nic", name, ifaces, networks) }

func nicVMIn(ns, name, ifaces, networks string) string {
	return fmt.Sprintf(`{"metadata":{"name":%q,"namespace":%q},"spec":{"runStrategy":"Always","template":{"spec":{"networks":[%s],
	  "domain":{"cpu":{"cores":1},"memory":{"guest":"1Gi"},"devices":{"interfaces":[%s]}}}}},"status":{"printableStatus":"Running"}}`, name, ns, networks, ifaces)
}

func nicVMI(name, node, ifaces string) string {
	return fmt.Sprintf(`{"metadata":{"name":%q,"namespace":"nic"},"status":{"nodeName":%q,"interfaces":[%s]}}`, name, node, ifaces)
}

// netNAD is a NAD; owner is "<kind>/<name>" of the UDN or CUDN that made it.
func netNAD(ns, name, config, owner string) string {
	own := ""
	if owner != "" {
		kind, oname, _ := strings.Cut(owner, "/")
		own = fmt.Sprintf(`,"ownerReferences":[{"kind":%q,"name":%q}]`, kind, oname)
	}
	cfg, err := json.Marshal(config)
	if err != nil {
		panic(err) // a string is always encodable
	}
	return fmt.Sprintf(`{"metadata":{"name":%q,"namespace":%q,"creationTimestamp":"2026-10-01T10:00:00Z"%s},"spec":{"config":%s}}`, name, ns, own, cfg)
}

// nncp is a policy for every worker with one condition, "type","status","reason","message".
func nncp(name, cond string) string {
	return fmt.Sprintf(`{"metadata":{"name":%q,"creationTimestamp":"2026-11-01T10:00:00Z"},"spec":{"nodeSelector":{"node-role.kubernetes.io/worker":""},
	  "desiredState":{"interfaces":[{"name":"br-vm","type":"ovs-bridge","state":"up"}],"ovn":{"bridge-mappings":[{"localnet":"vpc-vlans","bridge":"br-vm","state":"present"}]}}},
	  "status":{"conditions":[%s]}}`, name, condJSON(cond))
}

// condJSON turns `"type","status","reason","message"` into a condition object.
func condJSON(args string) string {
	f := strings.Split(args, `","`)
	for i := range f {
		f[i] = strings.Trim(f[i], `"`)
	}
	return fmt.Sprintf(`{"type":%q,"status":%q,"reason":%q,"message":%q,"lastTransitionTime":"2026-11-10T10:05:00Z"}`, f[0], f[1], f[2], f[3])
}

// nncePair is an enactment of a policy on a node with the one condition that is true.
func nncePair(node, policy, typ, reason, msg string) string {
	return fmt.Sprintf(`{"metadata":{"name":"%s.%s","creationTimestamp":"2026-11-10T10:00:00Z","labels":{"nmstate.io/node":%q,"nmstate.io/policy":%q}},
	  "status":{"conditions":[{"type":%q,"status":"True","reason":%q,"message":%q,"lastTransitionTime":"2026-11-10T10:05:00Z"}]}}`, node, policy, node, policy, typ, reason, msg)
}

func consoleObj(url string) string {
	return fmt.Sprintf(`{"metadata":{"name":"cluster"},"status":{"consoleURL":%q}}`, url)
}

// itVM is a stopped VM in namespace team sized only by the instance type fields given.
func itVM(name, itFields string) string {
	return fmt.Sprintf(`{"metadata":{"name":%q,"namespace":"team"},
	  "spec":{"runStrategy":"Halted",%s,
	   "dataVolumeTemplates":[{"metadata":{"name":"%s-root"},"spec":{"storage":{"resources":{"requests":{"storage":"30Gi"}}}}}],
	   "template":{"spec":{"domain":{"devices":{"disks":[{"name":"root","disk":{"bus":"virtio"}}]},"resources":{}},
	    "volumes":[{"name":"root","dataVolume":{"name":"%s-root"}}]}}},
	  "status":{"printableStatus":"Stopped"}}`, name, itFields, name, name)
}

func hotVM(name, cpu, mem string) string {
	return fmt.Sprintf(`{"metadata":{"name":%q,"namespace":"hot"},
	  "spec":{"runStrategy":"Always","template":{"spec":{"domain":{"cpu":{%s},"memory":{"guest":%q}}}}},
	  "status":{"printableStatus":"Running"}}`, name, cpu, mem)
}

func hotVMI(name, specCPU string, runSockets int, guestNow, memExtra string) string {
	mem := `"guest":"4Gi"`
	if memExtra != "" {
		mem = `"guest":"8Gi",` + memExtra
	}
	return fmt.Sprintf(`{"metadata":{"name":%q,"namespace":"hot"},
	  "spec":{"domain":{"cpu":{%s},"memory":{%s}}},
	  "status":{"nodeName":"node-1","currentCPUTopology":{"sockets":%d,"cores":1,"threads":1},"memory":{"guestCurrent":%q}}}`,
		name, specCPU, mem, runSockets, guestNow)
}

func netVM(name, printable string) string {
	strategy := map[string]string{"Running": "Always", "Stopped": "Halted"}[printable]
	return fmt.Sprintf(`{"metadata":{"name":%q,"namespace":"net"},
	  "spec":{"runStrategy":%q,"template":{"spec":{"networks":[{"name":"vlan10","multus":{"networkName":"vlan10-nad"}}],
	   "domain":{"cpu":{"cores":2},"memory":{"guest":"2Gi"},"devices":{"autoattachPodInterface":false,"interfaces":[{"name":"vlan10","model":"virtio","bridge":{}}]}}}}},
	  "status":{"printableStatus":%q}}`, name, strategy, printable)
}

func (e edge) bundle(name string) *fixtures.Bundle {
	b := &fixtures.Bundle{Meta: fixtures.Meta{
		BundleVersion: fixtures.BundleVersion, SanitisationVersion: fixtures.SanitisationVersion,
		ClusterName: "edge-" + name, ClusterVersion: "v1.34.2", CapturedAt: base, VirtLensVersion: "edge", FullRead: true,
	}}
	add := func(group, version, resource string, items []string) {
		if len(items) == 0 {
			return
		}
		l := fixtures.List{Group: group, Version: version, Resource: resource}
		for _, s := range items {
			var o snapshot.Object
			if err := json.Unmarshal([]byte(s), &o); err != nil {
				panic(fmt.Sprintf("edge bundle %s: %v", name, err)) // a literal in this file is not valid JSON
			}
			l.Items = append(l.Items, o)
		}
		sort.SliceStable(l.Items, func(i, j int) bool {
			return l.Items[i].Str("metadata", "namespace")+"/"+l.Items[i].Str("metadata", "name") <
				l.Items[j].Str("metadata", "namespace")+"/"+l.Items[j].Str("metadata", "name")
		})
		b.Lists = append(b.Lists, l)
	}
	add("kubevirt.io", "v1", "virtualmachines", e.vms)
	add("kubevirt.io", "v1", "virtualmachineinstances", e.vmis)
	add("instancetype.kubevirt.io", "v1beta1", "virtualmachineinstancetypes", e.instancetypes)
	add("instancetype.kubevirt.io", "v1beta1", "virtualmachineclusterinstancetypes", e.clusterInstancetypes)
	add("config.openshift.io", "v1", "consoles", e.consoles)
	for _, key := range sortedKindKeys(e.kinds) {
		parts := strings.SplitN(key, "/", 3)
		add(parts[0], parts[1], parts[2], e.kinds[key])
	}
	add("", "v1", "persistentvolumeclaims", e.pvcs)
	add("cdi.kubevirt.io", "v1beta1", "datavolumes", e.datavolumes)
	add("kubevirt.io", "v1", "kubevirts", e.kubevirts)
	add("hco.kubevirt.io", "v1beta1", "hyperconvergeds", e.hyperconverged)
	add("k8s.cni.cncf.io", "v1", "network-attachment-definitions", e.nads)
	add("k8s.ovn.org", "v1", "userdefinednetworks", e.udns)
	add("k8s.ovn.org", "v1", "clusteruserdefinednetworks", e.cudns)
	add("nmstate.io", "v1", "nodenetworkconfigurationpolicies", e.nncps)
	add("nmstate.io", "v1beta1", "nodenetworkconfigurationenactments", e.nnces)
	add("nmstate.io", "v1beta1", "nodenetworkstates", e.nnss)
	add("snapshot.storage.k8s.io", "v1", "volumesnapshots", e.volumeSnapshots)
	add("snapshot.storage.k8s.io", "v1", "volumesnapshotcontents", e.snapshotContents)
	add("snapshot.storage.k8s.io", "v1", "volumesnapshotclasses", e.snapshotClasses)
	add("snapshot.kubevirt.io", "v1beta1", "virtualmachinesnapshots", e.vmSnapshots)
	add("snapshot.kubevirt.io", "v1beta1", "virtualmachinesnapshotcontents", e.vmSnapshotContents)
	add("groupsnapshot.storage.k8s.io", "v1beta1", "volumegroupsnapshotcontents", e.groupContents)
	sort.Slice(b.Lists, func(i, j int) bool { return b.Lists[i].ID() < b.Lists[j].ID() })
	for key, body := range e.subresources {
		if b.Subresources == nil {
			b.Subresources = map[string]json.RawMessage{}
		}
		b.Subresources[key] = json.RawMessage(body)
	}
	return b
}

func sortedKindKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
