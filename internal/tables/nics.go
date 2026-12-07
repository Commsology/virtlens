package tables

import (
	"net/netip"
	"slices"
	"sort"
	"strings"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// nicsTable is "nics" in data-model.md: one row per network interface of a VM.
// Configured facts come from the VM, running facts from the instance.
func nicsTable() Table {
	return Table{
		ID:      "nics",
		Title:   "Network interfaces",
		About:   "One row per network interface of a VM. It shows how each interface is set up, the addresses the running VM reports on it, and its traffic.",
		RVSheet: "vNetwork",
		Columns: []Column{
			{Key: "vm", Label: "VM", RVToolsName: "VM", Type: TypeLink, Default: true, Filter: FilterText, Sort: true, LinkTable: "vms", LinkColumn: "name",
				Help:    "The VM the interface belongs to. Opens the VM's page.",
				Source:  "VirtualMachine metadata.name.",
				Unknown: "Never. Every VM has a name."},
			{Key: "namespace", Label: "Namespace", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "The VM's namespace.",
				Source:  "VirtualMachine metadata.namespace.",
				Unknown: "Never. Every VM is in a namespace."},
			{Key: "name", Label: "Interface", RVToolsName: "NIC label", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The interface's name in the VM's spec. A VM that lists none has one, named default, on the pod network.",
				Source:  "The interface names in the VirtualMachine's spec.template.spec.domain.devices.interfaces; if the VM lists none, those of the running VirtualMachineInstance; if the VM lists networks but no interfaces, one interface per network; if neither lists any, one interface named default when the VM has the default pod interface.",
				Unknown: "Never. Every row is made for a named interface."},
			{Key: "model", Label: "Model", RVToolsName: "Adapter", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "The virtual device model, such as virtio or e1000e. Empty when the VM leaves it to the default.",
				Source:  "The model of that interface entry (the VirtualMachine's, or the instance's when the VM lists no interfaces).",
				Unknown: "When the interface sets no model, so KubeVirt uses its default."},
			{Key: "binding", Label: "Binding", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "How the interface connects the guest to the network: masquerade, bridge, sriov, macvtap, passt, slirp, or the name of a binding plugin such as l2bridge. The VM's own setting, else the running instance's. Empty when neither names one.",
				Source:  "The VirtualMachine's interface entry first: binding.name, else the first of masquerade, bridge, sriov, macvtap, passt and slirp that is present. If the VM names none, the same fields of the VirtualMachineInstance's spec.domain.devices.interfaces entry of that name. The VM's setting wins when both exist.",
				Unknown: "When neither the VM nor the instance names a binding."},
			{Key: "network", Label: "Network", RVToolsName: "Network", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "Pod network, a primary user-defined network (UDN or CUDN) that replaces it, or a secondary network. A pod network shows as a primary user-defined network only when its namespace's network attachment definitions or UDNs could be read.",
				Source:  "A rule over the interface's entry in spec.template.spec.networks (the instance's when the VM lists none). A pod entry is Pod network, or Primary UDN, Primary CUDN or Primary network when the namespace has a primary user-defined network. A multus entry is Secondary network.",
				Unknown: "When the entry is neither pod nor multus, and when the interface is on the pod network and the network attachment definitions were refused."},
			{Key: "nad", Label: "Network attachment", Type: TypeLink, Default: true, Filter: FilterText, Sort: true, LinkTable: "networks", LinkColumn: "ref",
				Help:    "The network attachment definition the interface uses, as namespace/name. Empty on the plain pod network. Opens it in the Networks table.",
				Source:  "For a multus network, networks[].multus.networkName as namespace/name (the VM's own namespace when the name has none). For a primary user-defined network, the network attachment definition that makes it.",
				Unknown: "On the plain pod network, and when the network is not known."},
			{Key: "mac", Search: SearchMAC, Label: "MAC address", RVToolsName: "Mac Address", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The address the VM sets, else the one the running instance reports.",
				Source:  "The interface entry's macAddress in the VirtualMachine; if that is empty, status.interfaces[].mac of the VirtualMachineInstance for the interface of the same name. The VM wins when both exist.",
				Unknown: "When the VM sets no address and the VM is not running or the instance reports none."},
			{Key: "ipv4", Search: SearchIP, Label: "IPv4", RVToolsName: "IPv4 Address", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "Addresses the running VM reports on this interface, link-local ones left out. Needs a running VM.",
				Source:  "The VirtualMachineInstance's status.interfaces[] entry of the same name: ipAddress and ipAddresses, the IPv4 ones, each once, in the order reported. Link-local addresses and the loopback interface are left out.",
				Unknown: "When the VM is not running, or the instance reports no IPv4 address that is not link-local for the interface."},
			{Key: "ipv6", Search: SearchIP, Label: "IPv6", RVToolsName: "IPv6 Address", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "Routable IPv6 addresses the running VM reports on this interface. Link-local (fe80::) addresses are left out. Needs a running VM.",
				Source:  "The VirtualMachineInstance's status.interfaces[] entry of the same name: ipAddress and ipAddresses, the IPv6 ones, each once, in the order reported. Link-local addresses and the loopback interface are left out.",
				Unknown: "When the VM is not running, or the instance reports no IPv6 address that is not link-local for the interface."},
			{Key: "primary", Label: "Primary", Type: TypeBadge, Filter: FilterEnum, Sort: true,
				Help:    "Yes for the interface on the VM's main network: the multus network marked default, else the pod network, else the first interface. The VMs table's Primary IP comes from it.",
				Source:  "A rule: the interface on the VM's main network, which is the multus network marked default, else the pod network, else the first interface. When the VM runs and that interface has no routable address, the first interface that has one.",
				Unknown: "Never. Every interface is marked Yes or No."},
			{Key: "linkState", Label: "Link state", Type: TypeString, Filter: FilterEnum, Sort: true,
				Help:    "up or down, as the running instance reports it.",
				Source:  "VirtualMachineInstance status.interfaces[].linkState for the interface of the same name.",
				Unknown: "When the VM is not running, or the instance reports no link state."},
			{Key: "interfaceName", Label: "Guest interface", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "The interface's name inside the guest. Needs the guest agent.",
				Source:  "VirtualMachineInstance status.interfaces[].interfaceName for the interface of the same name.",
				Unknown: "When the VM is not running, or the instance reports none (the guest agent has not reported it)."},
			{Key: "infoSource", Label: "Info source", Type: TypeString, Filter: FilterEnum, Sort: true,
				Help:    "Where the running instance's facts about the interface came from: domain, guest-agent, multus-status.",
				Source:  "VirtualMachineInstance status.interfaces[].infoSource for the interface of the same name.",
				Unknown: "When the VM is not running, or the instance reports none."},
			{Key: "queueCount", Label: "Queues", Type: TypeInt, Filter: FilterRange, Sort: true,
				Help:    "The number of queues the running interface has.",
				Source:  "VirtualMachineInstance status.interfaces[].queueCount for the interface of the same name.",
				Unknown: "When the VM is not running, or the instance reports none."},
			{Key: "rx", Label: "Received (per second)", Type: TypeBytes, Unit: "bytes", Filter: FilterRange, Sort: true,
				Help:    "Bytes this interface received each second over the last five minutes. Empty when the VM is not running or Prometheus has no figure under this interface's name.",
				Source:  "Prometheus, query template m4-net-rx: the rate over five minutes of kubevirt_vmi_network_receive_bytes_total for the VM's namespace, name and interface name.",
				Unknown: "When the VM is not running, when metrics were not read, or when Prometheus has no series under this interface's name."},
			{Key: "tx", Label: "Sent (per second)", Type: TypeBytes, Unit: "bytes", Filter: FilterRange, Sort: true,
				Help:    "Bytes this interface sent each second over the last five minutes. Empty when the VM is not running or Prometheus has no figure under this interface's name.",
				Source:  "Prometheus, query template m5-net-tx: the rate over five minutes of kubevirt_vmi_network_transmit_bytes_total for the VM's namespace, name and interface name.",
				Unknown: "When the VM is not running, when metrics were not read, or when Prometheus has no series under this interface's name."},
			{Key: "node", Label: "Node", Type: TypeLink, Filter: FilterEnum, Sort: true, LinkTable: "nodes", LinkColumn: "name",
				Help:    "The node the VM runs on. Empty when the VM is not running.",
				Source:  "VirtualMachineInstance status.nodeName.",
				Unknown: "When the VM is not running."},
		},
		Needs: snapshot.ResVMs,
		Rows:  nicRows,
	}
}

// nicRec is one interface of a VM with the network it names.
type nicRec struct {
	name string
	spec snapshot.Object // the interface's own spec, from the VM else the instance
	net  snapshot.Object // the network entry the interface names
}

// nicRecords are the interfaces of a VM: the ones its spec lists, else the
// running instance's, else the one default interface on the pod network.
func (v vmView) nicRecords() []nicRec {
	nets := v.tpl.List("networks")
	if len(nets) == 0 {
		nets = v.vmi.List("spec", "networks")
	}
	byName := map[string]snapshot.Object{}
	for _, n := range nets {
		byName[n.Str("name")] = n
	}
	list := v.nicList()
	if len(list) == 0 && len(nets) > 0 {
		// Networks with no interface list (a spec KubeVirt would complete): one interface per network.
		for _, n := range nets {
			list = append(list, snapshot.Object{"name": n.Str("name")})
		}
	}
	if len(list) == 0 {
		if v.tpl == nil || !v.defaultPodNIC() {
			return nil
		}
		return []nicRec{{name: "default", net: snapshot.Object{"name": "default", "pod": map[string]any{}}}}
	}
	var out []nicRec
	for _, i := range list {
		name := i.Str("name")
		out = append(out, nicRec{name: name, spec: i, net: byName[name]})
	}
	return out
}

// primaryInterface is the interface the VM's Primary IP comes from, and the one
// the table marks Primary. It is the interface on the main network; when the VM
// runs and that interface has no routable address, the first interface that has
// one. The VMs table and this one both use it.
func (v vmView) primaryInterface(recs []nicRec) string {
	main := v.mainInterface(recs)
	if v.vmi == nil {
		return main
	}
	has := func(name string) bool {
		for _, i := range v.vmi.List("status", "interfaces") {
			if i.Str("name") == name {
				return firstRoutable(i) != ""
			}
		}
		return false
	}
	if has(main) {
		return main
	}
	for _, r := range recs {
		if has(r.name) {
			return r.name
		}
	}
	return main
}

// mainInterface is the name of the interface on the VM's main network.
func (v vmView) mainInterface(recs []nicRec) string {
	var nets []snapshot.Object
	for _, r := range recs {
		if r.net != nil {
			nets = append(nets, r.net)
		}
	}
	if n := primaryNetworkName(nets); n != "" {
		return n
	}
	if len(recs) > 0 {
		return recs[0].name
	}
	return ""
}

// bindingNames are the keys of an interface that name its binding.
var bindingNames = []string{"masquerade", "bridge", "sriov", "macvtap", "passt", "slirp"}

// binding is the interface's binding plugin or built-in binding: the VM's own
// setting, else the running instance's, else "".
func (v vmView) binding(r nicRec) string {
	for _, i := range []snapshot.Object{r.spec, v.vmiInterface(r.name)} {
		if b := i.Str("binding", "name"); b != "" {
			return b
		}
		for _, k := range bindingNames {
			if i.Has(k) {
				return k
			}
		}
	}
	return ""
}

func (v vmView) vmiInterface(name string) snapshot.Object {
	for _, i := range v.vmi.List("spec", "domain", "devices", "interfaces") {
		if i.Str("name") == name {
			return i
		}
	}
	return nil
}

// ref is the namespace/name a multus network name stands for: a name with no
// namespace is in the VM's own.
func nadRef(networkName, vmNamespace string) string {
	if strings.Contains(networkName, "/") {
		return networkName
	}
	return vmNamespace + "/" + networkName
}

const (
	netPod       = "Pod network"
	netSecondary = "Secondary network"
)

// resolve says what network an interface is on: its kind and the network
// attachment definition's reference. The pod network of a namespace with a
// primary UDN or CUDN is that network.
func (x *netIndex) resolve(ns string, net snapshot.Object) (kind, ref string) {
	switch {
	case net.Has("pod"):
		if p, ok := x.primary[ns]; ok {
			switch p.kind {
			case "UDN":
				return "Primary UDN", p.ref
			case "CUDN":
				return "Primary CUDN", p.ref
			}
			return "Primary network", p.ref
		}
		if x.refused {
			return "", "" // the NADs that would say whether this is a primary network were refused
		}
		return netPod, ""
	case net.Has("multus"):
		return netSecondary, nadRef(net.Str("multus", "networkName"), ns)
	}
	return "", ""
}

func nicRows(s *snapshot.Snapshot) []Row {
	if s == nil {
		return nil
	}
	idx := newNetIndex(s)
	var rows []Row
	for _, vm := range s.VMs() {
		ns, name := vm.Str("metadata", "namespace"), vm.Str("metadata", "name")
		v := vmView{vm: vm, vmi: s.VMI(ns, name), tpl: templateSpec(vm), ns: ns, name: name}
		recs := v.nicRecords()
		main := v.primaryInterface(recs)
		status := map[string]snapshot.Object{}
		for _, i := range v.vmi.List("status", "interfaces") {
			status[i.Str("name")] = i
		}
		for _, r := range recs {
			st := status[r.name]
			kind, ref := idx.resolve(ns, r.net)
			v4, v6 := splitAddresses(st)
			mac := r.spec.Str("macAddress")
			if mac == "" {
				mac = st.Str("mac")
			}
			var queues Cell
			if n, ok := st.Int("queueCount"); ok {
				queues = n
			}
			rows = append(rows, Row{ID: ns + "/" + name + "/" + r.name, Cells: map[string]Cell{
				"vm": name, "namespace": ns, "name": r.name,
				"model":         nilIfEmpty(r.spec.Str("model")),
				"binding":       nilIfEmpty(v.binding(r)),
				"network":       nilIfEmpty(kind),
				"nad":           nilIfEmpty(ref),
				"mac":           nilIfEmpty(mac),
				"ipv4":          nilIfEmpty(strings.Join(v4, ", ")),
				"ipv6":          nilIfEmpty(strings.Join(v6, ", ")),
				"primary":       map[bool]string{true: "Yes", false: "No"}[r.name == main],
				"linkState":     nilIfEmpty(st.Str("linkState")),
				"interfaceName": nilIfEmpty(st.Str("interfaceName")),
				"infoSource":    nilIfEmpty(st.Str("infoSource")),
				"queueCount":    queues,
				"node":          nilIfEmpty(v.vmi.Str("status", "nodeName")),
			}})
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
	return rows
}

// splitAddresses are the routable addresses an interface reports, IPv4 and IPv6
// apart, each once, in the order reported. Link-local and loopback addresses are left out.
func splitAddresses(st snapshot.Object) (v4, v6 []string) {
	for _, a := range routableAddresses(st) {
		addr, err := netip.ParseAddr(a)
		if err != nil {
			continue
		}
		switch {
		case addr.Is4() && !slices.Contains(v4, a):
			v4 = append(v4, a)
		case addr.Is6() && !slices.Contains(v6, a):
			v6 = append(v6, a)
		}
	}
	return v4, v6
}
