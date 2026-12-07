package demo

import (
	"fmt"
	"math/rand/v2"
	"sort"
	"time"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// networks adds the networks the demo cluster has, the policies that build them
// on the nodes, and the interfaces of the VMs that use them. It draws from a
// generator of its own, so adding or changing it never moves a number the other
// parts of the bundle drew.
//
//	prod, data  CUDN vpc-vlan-205, a localnet network on VLAN 205, secondary
//	prod        legacy-vlan-410, a NAD made by hand: a bridge on VLAN 410
//	dev         UDN dev-primary, layer2 primary: the VMs' pod network, l2bridge binding
//	edge        CUDN edge-primary, layer2 primary: the VMs' pod network, passt binding
//	data        UDN data-l3, layer3 secondary
//
// Two policies: br-eth1-localnet builds the bridge on every node, and fails on
// node-6; eth1-jumbo sets the MTU of the card on every node.
func (g *gen) networks(seed int64) {
	r := rand.New(rand.NewPCG(uint64(seed), 0x6e65746b))
	n := &netGen{g: g, rnd: r, vms: g.byName("kubevirt.io", "v1", "virtualmachines"), vmis: g.byName("kubevirt.io", "v1", "virtualmachineinstances")}

	n.udn("dev", "dev-primary", map[string]any{"topology": "Layer2", "layer2": map[string]any{"role": "Primary", "subnets": []any{"172.31.8.0/22"}, "mtu": 8900}})
	n.udn("data", "data-l3", map[string]any{"topology": "Layer3", "layer3": map[string]any{"role": "Secondary",
		"subnets": []any{map[string]any{"cidr": "10.150.0.0/16", "hostSubnet": 24}}, "mtu": 8900}})
	n.cudn("edge-primary", []string{"edge"}, map[string]any{"topology": "Layer2", "layer2": map[string]any{"role": "Primary", "subnets": []any{"172.31.16.0/22"}, "mtu": 8900}},
		map[string]any{"matchExpressions": []any{map[string]any{"key": "kubernetes.io/metadata.name", "operator": "In", "values": []any{"edge"}}}})
	n.cudn("vpc-vlan-205", []string{"prod", "data"}, map[string]any{"topology": "Localnet", "localnet": map[string]any{"role": "Secondary", "physicalNetworkName": "vpc-vlans",
		"vlan": map[string]any{"mode": "Access", "access": map[string]any{"id": 205}}, "ipam": map[string]any{"mode": "Disabled"}}},
		map[string]any{"matchExpressions": []any{map[string]any{"key": "kubernetes.io/metadata.name", "operator": "In", "values": []any{"prod", "data"}}}})
	n.handmadeNAD("prod", "legacy-vlan-410", `{"cniVersion":"0.3.1","name":"legacy-vlan-410","type":"cnv-bridge","bridge":"br-legacy","vlan":410,"macspoofchk":true,`+
		`"ipam":{"type":"whereabouts","range":"192.168.77.0/24","range_start":"192.168.77.20","range_end":"192.168.77.200"}}`)

	// Primary networks replace the pod network, so the VMs on them have addresses in the network's subnet.
	n.primary("dev", "l2bridge", "172.31.8")
	n.primary("edge", "passt", "172.31.16")
	n.agentFacts()

	// db-01 also has an IPv6 address, and a link-local one besides, as a guest with router advertisements does.
	for _, vm := range []struct {
		ns, name, network string
		ips               []string
	}{
		{"prod", "db-01", "vpc-vlan-205", []string{"10.205.4.21", "fd00:205::21", "fe80::ff:fe00:21"}}, {"prod", "db-02", "vpc-vlan-205", []string{"10.205.4.21"}},
		{"data", "etl-01", "vpc-vlan-205", []string{"10.205.4.31"}}, {"data", "etl-02", "vpc-vlan-205", []string{"10.205.4.32"}},
		{"data", "warehouse-01", "vpc-vlan-205", []string{"10.205.4.33"}},
		{"prod", "legacy-app", "legacy-vlan-410", []string{"192.168.77.25"}},
		{"data", "etl-02", "data-l3", []string{"10.150.3.7"}},
		// A network attachment definition that was deleted while VMs still name it.
		{"prod", "cache-01", "vlan-300", []string{"192.168.30.8"}}, {"edge", "monitor-01", "vlan-300", nil},
	} {
		n.secondary(vm.ns, vm.name, vm.network, vm.ips)
	}

	g.nmstate(r)
}

type netGen struct {
	g         *gen
	rnd       *rand.Rand
	vms, vmis map[string]snapshot.Object
}

func (n *netGen) mac() string {
	return fmt.Sprintf("02:00:00:%02x:%02x:%02x", n.rnd.IntN(256), n.rnd.IntN(256), n.rnd.IntN(256))
}

func (n *netGen) uid() string {
	return fmt.Sprintf("%08x-%04x-4%03x-8%03x-%012x", n.rnd.Uint32(), n.rnd.Uint32()&0xffff, n.rnd.Uint32()&0xfff, n.rnd.Uint32()&0xfff, n.rnd.Uint64()&0xffffffffffff)
}

func (n *netGen) created(minDays, maxDays int) string {
	d := minDays + n.rnd.IntN(maxDays-minDays+1)
	return base.Add(-time.Duration(d) * 24 * time.Hour).Format(time.RFC3339)
}

func created(c string) []any {
	return []any{map[string]any{"type": "NetworkCreated", "status": "True", "reason": "NetworkAttachmentDefinitionCreated",
		"message": "NetworkAttachmentDefinition has been created", "lastTransitionTime": c}}
}

// ovnConfig is the CNI config OVN-Kubernetes writes into the NAD of a UDN or CUDN.
func ovnConfig(name, ns, topology, role string, spec map[string]any) string {
	subnets := ""
	var cidrs []string
	switch topology {
	case "layer3":
		for _, s := range spec["subnets"].([]any) {
			m := s.(map[string]any)
			cidrs = append(cidrs, fmt.Sprintf("%v/%v", m["cidr"], m["hostSubnet"]))
		}
	default:
		for _, s := range spec["subnets"].([]any) {
			cidrs = append(cidrs, s.(string))
		}
	}
	for i, c := range cidrs {
		if i > 0 {
			subnets += ","
		}
		subnets += c
	}
	extra := ""
	if topology == "localnet" {
		extra = `,"physicalNetworkName":"vpc-vlans","vlanID":205`
	}
	mtu := ""
	if v, ok := spec["mtu"]; ok {
		mtu = fmt.Sprintf(`,"mtu":%v`, v)
	}
	sub := ""
	if subnets != "" {
		sub = fmt.Sprintf(`,"subnets":%q`, subnets)
	}
	return fmt.Sprintf(`{"cniVersion":"1.0.0","name":"cluster_udn_%s","type":"ovn-k8s-cni-overlay","netAttachDefName":"%s/%s","topology":"%s","role":"%s"%s%s%s}`,
		name, ns, name, topology, role, sub, mtu, extra)
}

func (n *netGen) ownedNAD(ns, name, config, ownerKind, ownerUID string) {
	n.g.add("k8s.cni.cncf.io", "v1", "network-attachment-definitions", map[string]any{
		"metadata": map[string]any{"name": name, "namespace": ns, "uid": n.uid(), "creationTimestamp": n.created(20, 60),
			"labels":          map[string]any{"k8s.ovn.org/user-defined-network": ""},
			"ownerReferences": []any{map[string]any{"apiVersion": "k8s.ovn.org/v1", "kind": ownerKind, "name": name, "uid": ownerUID, "controller": true}}},
		"spec": map[string]any{"config": config},
	})
}

func (n *netGen) udn(ns, name string, spec map[string]any) {
	uid, at := n.uid(), n.created(20, 60)
	n.g.add("k8s.ovn.org", "v1", "userdefinednetworks", map[string]any{
		"metadata": map[string]any{"name": name, "namespace": ns, "uid": uid, "creationTimestamp": at},
		"spec":     spec, "status": map[string]any{"conditions": created(at)},
	})
	topo, block := topologyOf(spec)
	n.ownedNAD(ns, name, ovnConfig(name, ns, topo, block["role"].(string), block), "UserDefinedNetwork", uid)
}

func topologyOf(spec map[string]any) (string, map[string]any) {
	for _, t := range []string{"layer2", "layer3", "localnet"} {
		if b, ok := spec[t].(map[string]any); ok {
			role := b["role"].(string)
			out := map[string]any{}
			for k, v := range b {
				out[k] = v
			}
			out["role"] = map[string]string{"Primary": "primary", "Secondary": "secondary"}[role]
			return t, out
		}
	}
	panic("demo: a network with no topology block")
}

func (n *netGen) cudn(name string, namespaces []string, network, selector map[string]any) {
	uid, at := n.uid(), n.created(20, 60)
	list := ""
	for i, ns := range namespaces {
		if i > 0 {
			list += ", "
		}
		list += ns
	}
	n.g.add("k8s.ovn.org", "v1", "clusteruserdefinednetworks", map[string]any{
		"metadata": map[string]any{"name": name, "uid": uid, "creationTimestamp": at},
		"spec":     map[string]any{"namespaceSelector": selector, "network": network},
		"status": map[string]any{"conditions": []any{map[string]any{"type": "NetworkCreated", "status": "True", "reason": "NetworkAttachmentDefinitionCreated",
			"message": "NetworkAttachmentDefinition has been created in following namespaces: [" + list + "]", "lastTransitionTime": at}}},
	})
	topo, block := topologyOf(network)
	for _, ns := range namespaces {
		cfg := ovnConfig(name, ns, topo, block["role"].(string), blockWithSubnets(block))
		n.ownedNAD(ns, name, cfg, "ClusterUserDefinedNetwork", uid)
	}
}

// blockWithSubnets gives a block with no subnets (a localnet with IPAM off) an empty list, which ovnConfig leaves out.
func blockWithSubnets(b map[string]any) map[string]any {
	if _, ok := b["subnets"]; !ok {
		b["subnets"] = []any{}
	}
	return b
}

func (n *netGen) handmadeNAD(ns, name, config string) {
	n.g.add("k8s.cni.cncf.io", "v1", "network-attachment-definitions", map[string]any{
		"metadata": map[string]any{"name": name, "namespace": ns, "uid": n.uid(), "creationTimestamp": n.created(200, 380)},
		"spec":     map[string]any{"config": config},
	})
}

func anyStrings(in []string) []any {
	out := make([]any, len(in))
	for i, s := range in {
		out[i] = s
	}
	return out
}

func vmKey(o snapshot.Object) string {
	return o.Str("metadata", "namespace") + "/" + o.Str("metadata", "name")
}

// byName indexes a list of the generator's by namespace and name.
func (g *gen) byName(group, version, resource string) map[string]snapshot.Object {
	out := map[string]snapshot.Object{}
	for _, o := range g.list(group, version, resource).Items {
		out[vmKey(o)] = o
	}
	return out
}

func devices(vm snapshot.Object) map[string]any {
	return vm.Map("spec", "template", "spec", "domain", "devices")
}

// primary moves every VM of a namespace onto a primary network: its pod
// interface takes the binding, and the running instance's address is in the
// network's subnet (prefix is its first three octets).
func (n *netGen) primary(ns, binding, prefix string) {
	host := 10
	for _, key := range sortedKeys(n.vms) {
		vm := n.vms[key]
		if vm.Str("metadata", "namespace") != ns {
			continue
		}
		for _, i := range devices(vm)["interfaces"].([]any) {
			iface := i.(map[string]any)
			delete(iface, "masquerade")
			iface["binding"] = map[string]any{"name": binding}
		}
		if vmi := n.vmis[key]; vmi != nil {
			for _, i := range vmi.List("status", "interfaces") {
				if i.Str("ipAddress") != "" {
					ip := fmt.Sprintf("%s.%d", prefix, host)
					host++
					i["ipAddress"], i["ipAddresses"] = ip, []any{ip}
				}
			}
		}
	}
}

func sortedKeys(m map[string]snapshot.Object) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// agentFacts gives every running instance's interfaces the facts the instance
// reports besides their address: link state, the guest's name for the
// interface, where the facts came from and the queue count.
func (n *netGen) agentFacts() {
	for _, key := range sortedKeys(n.vmis) {
		vmi := n.vmis[key]
		if vmi.Str("status", "nodeName") == "" {
			continue
		}
		agent := false
		for _, c := range vmi.List("status", "conditions") {
			agent = agent || (c.Str("type") == "AgentConnected" && c.Str("status") == "True")
		}
		for idx, i := range vmi.List("status", "interfaces") {
			i["linkState"], i["queueCount"] = "up", 1
			if agent {
				i["interfaceName"], i["infoSource"] = fmt.Sprintf("enp%ds0", idx+1), "domain, guest-agent, multus-status"
			} else {
				i["infoSource"] = "domain, multus-status"
			}
		}
	}
}

// secondary adds an interface on a NAD to a VM and to its running instance.
func (n *netGen) secondary(ns, vmName, network string, ips []string) {
	key := ns + "/" + vmName
	vm := n.vms[key]
	if vm == nil {
		panic("demo: no VM " + key)
	}
	spec := vm.Map("spec", "template", "spec")
	idx := len(devices(vm)["interfaces"].([]any))
	ifName := fmt.Sprintf("net%d", idx)
	mac := n.mac()
	devices(vm)["interfaces"] = append(devices(vm)["interfaces"].([]any), map[string]any{"name": ifName, "model": "virtio", "bridge": map[string]any{}, "macAddress": mac})
	spec["networks"] = append(spec["networks"].([]any), map[string]any{"name": ifName, "multus": map[string]any{"networkName": network}})
	vmi := n.vmis[key]
	if vmi == nil || vmi.Str("status", "nodeName") == "" {
		return
	}
	agent := false
	for _, c := range vmi.List("status", "conditions") {
		agent = agent || (c.Str("type") == "AgentConnected" && c.Str("status") == "True")
	}
	entry := map[string]any{"name": ifName, "mac": mac, "ipAddress": ips[0], "ipAddresses": anyStrings(ips), "linkState": "up", "queueCount": 1, "infoSource": "domain, multus-status"}
	if agent {
		entry["interfaceName"], entry["infoSource"] = fmt.Sprintf("enp%ds0", idx+1), "domain, guest-agent, multus-status"
	}
	st := vmi.Map("status")
	have, _ := st["interfaces"].([]any)
	st["interfaces"] = append(have, entry)
}

// nmstate adds the two policies and an enactment of each on every node. One
// enactment fails, as one does on a node whose card is not the one the policy
// names; the policy it belongs to is then degraded.
func (g *gen) nmstate(r *rand.Rand) {
	policies := []struct {
		name       string
		interfaces []any
		mappings   []any
	}{
		{"br-eth1-localnet",
			[]any{map[string]any{"name": "br-eth1", "type": "ovs-bridge", "state": "up", "ipv4": map[string]any{"enabled": false}, "ipv6": map[string]any{"enabled": false},
				"bridge": map[string]any{"options": map[string]any{"stp": false}, "port": []any{map[string]any{"name": "eth1"}}}}},
			[]any{map[string]any{"localnet": "vpc-vlans", "bridge": "br-eth1", "state": "present"}}},
		{"eth1-jumbo", []any{map[string]any{"name": "eth1", "type": "ethernet", "state": "up", "mtu": 9000}}, nil},
	}
	hex := func() string {
		return fmt.Sprintf("%08x-%04x-4%03x-8%03x-%012x", r.Uint32(), r.Uint32()&0xffff, r.Uint32()&0xfff, r.Uint32()&0xfff, r.Uint64()&0xffffffffffff)
	}
	for _, p := range policies {
		at := base.Add(-time.Duration(20+r.IntN(40)) * 24 * time.Hour)
		failing := p.name == "br-eth1-localnet"
		desired := map[string]any{"interfaces": p.interfaces}
		if p.mappings != nil {
			desired["ovn"] = map[string]any{"bridge-mappings": p.mappings}
		}
		conds := []any{
			cond("Available", !failing, "SuccessfullyConfigured", "6/6 nodes successfully configured", at.Add(time.Minute)),
			cond("Degraded", failing, "FailedToConfigure", "", at.Add(time.Minute)),
			cond("Progressing", false, "ConfigurationProgressing", "", at.Add(time.Minute)),
		}
		if failing {
			conds[0] = cond("Available", false, "FailedToConfigure", "", at.Add(time.Minute))
			conds[1] = cond("Degraded", true, "FailedToConfigure", "1/6 nodes failed to configure", at.Add(time.Minute))
		}
		g.add("nmstate.io", "v1", "nodenetworkconfigurationpolicies", map[string]any{
			"metadata": map[string]any{"name": p.name, "uid": hex(), "generation": 1, "creationTimestamp": at.Format(time.RFC3339)},
			"spec":     map[string]any{"nodeSelector": map[string]any{"node-role.kubernetes.io/worker": ""}, "desiredState": desired},
			"status":   map[string]any{"conditions": conds},
		})
		for i := 1; i <= nodeCount; i++ {
			node := fmt.Sprintf("node-%d", i)
			done := at.Add(time.Duration(i) * time.Minute)
			var c []any
			if failing && i == nodeCount {
				c = []any{
					cond("Failing", true, "FailedToConfigure", "error reconciling NodeNetworkConfigurationPolicy at desired state apply: failed to execute nmstatectl set: Error: ovs-bridge br-eth1: port eth1 not found", done),
					cond("Available", false, "FailedToConfigure", "", done), cond("Progressing", false, "FailedToConfigure", "", done),
					cond("Pending", false, "FailedToConfigure", "", done), cond("Aborted", false, "FailedToConfigure", "", done),
				}
			} else {
				c = []any{
					cond("Available", true, "SuccessfullyConfigured", "successfully reconciled", done),
					cond("Failing", false, "SuccessfullyConfigured", "", done), cond("Progressing", false, "SuccessfullyConfigured", "", done),
					cond("Pending", false, "SuccessfullyConfigured", "", done), cond("Aborted", false, "SuccessfullyConfigured", "", done),
				}
			}
			g.add("nmstate.io", "v1beta1", "nodenetworkconfigurationenactments", map[string]any{
				"metadata": map[string]any{"name": node + "." + p.name, "uid": hex(), "creationTimestamp": done.Format(time.RFC3339),
					"labels": map[string]any{"nmstate.io/node": node, "nmstate.io/policy": p.name}},
				"status": map[string]any{"policyGeneration": 1, "conditions": c},
			})
		}
	}
}

func cond(typ string, on bool, reason, msg string, at time.Time) map[string]any {
	c := map[string]any{"type": typ, "status": map[bool]string{true: "True", false: "False"}[on], "reason": reason, "lastTransitionTime": at.Format(time.RFC3339)}
	if msg != "" {
		c["message"] = msg
	}
	return c
}
