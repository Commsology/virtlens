package demo

import (
	"fmt"
)

// The edge cases of the network policy coverage report (T46). Each holds the objects of one
// situation, written as the JSON a cluster returns; every number in a test is calculated by hand
// from the comment above its case.
func init() {
	for name, e := range netPolicyEdgeCases() {
		edgeCases[name] = e
	}
}

const (
	kNP     = "networking.k8s.io/v1/networkpolicies"
	kMNP    = "k8s.cni.cncf.io/v1beta1/multi-networkpolicies"
	kConfig = "operator.openshift.io/v1/networks"
)

// polVM is a VM with the labels on its template and, when it runs, on its instance, and the
// interfaces and networks given as JSON object lists.
func polVM(ns, name, labels string, running bool, ifaces, networks string, autoPod bool) (vm, vmi string) {
	strategy, status := "Halted", "Stopped"
	if running {
		strategy, status = "Always", "Running"
	}
	devices := fmt.Sprintf(`"interfaces":[%s]`, ifaces)
	if !autoPod {
		devices += `,"autoattachPodInterface":false`
	}
	vm = fmt.Sprintf(`{"metadata":{"name":%q,"namespace":%q},"spec":{"runStrategy":%q,"template":{"metadata":{"labels":{%s}},"spec":{"networks":[%s],
	  "domain":{"cpu":{"cores":1},"memory":{"guest":"1Gi"},"devices":{%s}}}}},"status":{"printableStatus":%q}}`, name, ns, strategy, labels, networks, devices, status)
	if running {
		vmi = fmt.Sprintf(`{"metadata":{"name":%q,"namespace":%q,"labels":{%s,"kubevirt.io/nodeName":"node-1"}},"status":{"nodeName":"node-1"}}`, name, ns, labels)
	}
	return vm, vmi
}

const (
	podIface = `{"name":"default","masquerade":{}}`
	podNet   = `{"name":"default","pod":{}}`
)

func edgeNP(ns, name, spec string) string {
	return fmt.Sprintf(`{"metadata":{"name":%q,"namespace":%q},"spec":%s}`, name, ns, spec)
}

func edgeMNP(ns, name, policyFor, spec string) string {
	return fmt.Sprintf(`{"metadata":{"name":%q,"namespace":%q,"annotations":{"k8s.v1.cni.cncf.io/policy-for":%q}},"spec":%s}`, name, ns, policyFor, spec)
}

func edgeConfig(on bool) string {
	return fmt.Sprintf(`{"metadata":{"name":"cluster"},"spec":{"useMultiNetworkPolicy":%t}}`, on)
}

func vmsOf(pairs ...[2]string) (vms, vmis []string) {
	for _, p := range pairs {
		vms = append(vms, p[0])
		if p[1] != "" {
			vmis = append(vmis, p[1])
		}
	}
	return vms, vmis
}

func pair(vm, vmi string) [2]string { return [2]string{vm, vmi} }

func netPolicyEdgeCases() map[string]edge {
	pod := func(ns, name, labels string, running bool) [2]string {
		return pair(polVM(ns, name, labels, running, podIface, podNet, true))
	}
	const denyBoth = `{"podSelector":{},"policyTypes":["Ingress","Egress"]}`

	// The pod network, with and without a default deny.
	//   shop/web-1     app=web, running. shop's default-deny selects every pod and names both directions with no rule:
	//                  Policy selects it, ingress and egress restricted, deny-all both.
	//   shop/legacy-1  app=legacy, stopped. The same policy, judged by its template, and the row says it is not running.
	//   data/db-1      app=db, running. allow-db selects app=db, isolates ingress and has one ingress rule: restricted
	//                  ingress, egress not, deny-all none. data/cache-1 (app=cache) is not selected: no policy VirtLens can see.
	//   batch/batch-1  no policy in its namespace (another namespace has one): no policy VirtLens can see, direction cells
	//                  "no policy VirtLens can see", deny-all none.
	//   lookup/look-1  its only policy selects by vm.kubevirt.io/name, a label KubeVirt may put on the pod and the VM
	//                  does not carry: not known.
	podVMs, podVMIs := vmsOf(
		pod("shop", "web-1", `"app":"web"`, true), pod("shop", "legacy-1", `"app":"legacy"`, false),
		pod("data", "db-1", `"app":"db"`, true), pod("data", "cache-1", `"app":"cache"`, true),
		pod("batch", "batch-1", `"app":"batch"`, true), pod("lookup", "look-1", `"app":"look"`, true))
	podNetwork := edge{
		vms: podVMs, vmis: podVMIs,
		kinds: map[string][]string{
			kNP: {
				edgeNP("shop", "default-deny", denyBoth),
				edgeNP("data", "allow-db", `{"podSelector":{"matchLabels":{"app":"db"}},"policyTypes":["Ingress"],"ingress":[{"from":[{"podSelector":{}}],"ports":[{"port":5432}]}]}`),
				edgeNP("lookup", "by-vm-name", `{"podSelector":{"matchLabels":{"vm.kubevirt.io/name":"look-1"}},"policyTypes":["Ingress"]}`),
				edgeNP("elsewhere", "unrelated", denyBoth),
			},
			kConfig: {edgeConfig(false)},
		},
	}

	// A primary user-defined network replaces the pod network, and a NetworkPolicy polices it.
	//   team/pay-1  app=pay: allow-pay selects app=pay and isolates ingress: Primary UDN, policy selects it, ingress restricted.
	//   team/pay-2  app=other: no policy VirtLens can see.
	primaryVMs, primaryVMIs := vmsOf(pod("team", "pay-1", `"app":"pay"`, true), pod("team", "pay-2", `"app":"other"`, true))
	primary := edge{
		vms: primaryVMs, vmis: primaryVMIs,
		nads: []string{netNAD("team", "payroll", `{"cniVersion":"1.0.0","name":"team.payroll","type":"ovn-k8s-cni-overlay","netAttachDefName":"team/payroll","topology":"layer2","role":"primary","subnets":"172.31.8.0/22"}`, "UserDefinedNetwork/payroll")},
		udns: []string{`{"metadata":{"name":"payroll","namespace":"team"},"spec":{"topology":"Layer2","layer2":{"role":"Primary","subnets":["172.31.8.0/22"]}}}`},
		kinds: map[string][]string{
			kNP:     {edgeNP("team", "allow-pay", `{"podSelector":{"matchLabels":{"app":"pay"}},"policyTypes":["Ingress"],"ingress":[{}]}`)},
			kConfig: {edgeConfig(false)},
		},
	}

	// Secondary networks. vlan-205 is a localnet network of OVN-Kubernetes, legacy-bridge a cnv-bridge.
	//   net/s1  app=s1, running: its pod network and a NIC on vlan-205.
	//   net/s2  app=s2, running: only a NIC on vlan-205 (no pod network).
	//   net/s3  app=s3, running: only a NIC on legacy-bridge.
	// net's deny-all selects every pod on the pod network and nothing on a secondary network.
	secNADs := []string{
		netNAD("net", "vlan-205", `{"cniVersion":"1.0.0","name":"cluster_udn_vlan-205","type":"ovn-k8s-cni-overlay","netAttachDefName":"net/vlan-205","topology":"localnet","role":"secondary","physicalNetworkName":"vpc-vlans","vlanID":205}`, "ClusterUserDefinedNetwork/vlan-205"),
		netNAD("net", "legacy-bridge", `{"cniVersion":"0.3.1","name":"legacy-bridge","type":"cnv-bridge","bridge":"br-legacy","vlan":410}`, ""),
	}
	secIface := func(name, bridgeNet string) (string, string) {
		return fmt.Sprintf(`{"name":%q,"bridge":{}}`, name), fmt.Sprintf(`{"name":%q,"multus":{"networkName":%q}}`, name, bridgeNet)
	}
	s1i, s1n := secIface("vlan", "vlan-205")
	s2i, s2n := secIface("vlan", "vlan-205")
	s3i, s3n := secIface("legacy", "legacy-bridge")
	secVMs, secVMIs := vmsOf(
		pair(polVM("net", "s1", `"app":"s1"`, true, podIface+","+s1i, podNet+","+s1n, true)),
		pair(polVM("net", "s2", `"app":"s2"`, true, s2i, s2n, false)),
		pair(polVM("net", "s3", `"app":"s3"`, true, s3i, s3n, false)))
	secondaryOff := edge{
		vms: secVMs, vmis: secVMIs, nads: secNADs,
		kinds: map[string][]string{kNP: {edgeNP("net", "deny-all", denyBoth)}, kConfig: {edgeConfig(false)}},
	}
	// With MultiNetworkPolicy on: vlan-in names net/vlan-205, selects app=s1 and isolates ingress; for-legacy names legacy-bridge
	// and selects every pod; stray names no network. So s1/vlan is selected by vlan-in only (not by deny-all), s2/vlan has no
	// policy VirtLens can see, and s3/legacy is a bridge network, which OVN-Kubernetes does not enforce, so it is not known.
	secondaryOn := edge{
		vms: secVMs, vmis: secVMIs, nads: secNADs,
		kinds: map[string][]string{
			kNP: {edgeNP("net", "deny-all", denyBoth)},
			kMNP: {
				edgeMNP("net", "vlan-in", "net/vlan-205", `{"podSelector":{"matchLabels":{"app":"s1"}},"policyTypes":["Ingress"]}`),
				edgeMNP("net", "for-legacy", "legacy-bridge", `{"podSelector":{}}`),
				edgeMNP("net", "stray", "", `{"podSelector":{}}`),
			},
			kConfig: {edgeConfig(true)},
		},
	}
	return map[string]edge{
		"netpolicy-pod-network":   podNetwork,
		"netpolicy-primary-udn":   primary,
		"netpolicy-secondary-off": secondaryOff,
		"netpolicy-secondary-on":  secondaryOn,
	}
}
