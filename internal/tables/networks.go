package tables

import (
	"fmt"
	"sort"
	"strings"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// networksTable is "networks" in data-model.md: one row per NetworkAttachment-
// Definition, UserDefinedNetwork and ClusterUserDefinedNetwork. The NADs a UDN
// or CUDN makes are rows too, with the network that made them in Managed by.
func networksTable() Table {
	return Table{
		ID:    "networks",
		Title: "Networks",
		About: "One row is a network a VM can attach to: a NetworkAttachmentDefinition (NAD), a UserDefinedNetwork (UDN) or a ClusterUserDefinedNetwork (CUDN). Use it to see each network's type, address pool, VLAN and how many VMs use it. A NAD that a UDN or CUDN made also has a row.",
		Columns: []Column{
			{Key: "name", Search: SearchText, Label: "Name", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The name of the network object.",
				Source:  "metadata.name of the NetworkAttachmentDefinition, UserDefinedNetwork or ClusterUserDefinedNetwork.",
				Unknown: "Never. Every object has a name."},
			{Key: "kind", Label: "Kind", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "NAD is a network attachment definition, UDN a user-defined network in one namespace, CUDN a cluster user-defined network that can span namespaces.",
				Source:  "Set by VirtLens from the kind of object the row is made from: NAD, UDN or CUDN.",
				Unknown: "Never. Every row is made from one of the three kinds."},
			{Key: "namespaces", Label: "Namespaces", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The namespace of a NAD or UDN. For a CUDN, the namespaces it has made a NAD in; not known when the NADs could not be read.",
				Source:  "NAD and UDN: metadata.namespace. CUDN: the namespaces of the NADs whose first owner reference is this CUDN, sorted. It reads none when no such NAD exists. When the NADs are only partly readable, it says so after the list.",
				Unknown: "A CUDN row is empty when the NADs could not be read: the cluster has no NAD resource, or your user was refused it. A NAD or UDN row is never empty."},
			{Key: "topology", Label: "Topology", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "layer2, layer3 or localnet for an OVN-Kubernetes network; bridge, macvlan or sriov for other NADs. Empty when a NAD's plugin is none of these.",
				Source:  "NAD: read from spec.config (a JSON text). For the OVN-Kubernetes plugin it is the topology field in lower case. For the bridge, cnv-bridge and ovs plugins it is bridge. For macvlan and sriov it is that plugin name. UDN: spec.topology in lower case. CUDN: spec.network.topology in lower case. For a conflist the first plugin is read.",
				Unknown: "A dash when spec.config is not valid JSON, when the NAD uses a plugin that is none of OVN-Kubernetes, bridge, cnv-bridge, ovs, macvlan or sriov, when an OVN-Kubernetes NAD names no topology (it stands for the cluster default network), or when a UDN or CUDN names none."},
			{Key: "role", Label: "Role", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "primary networks replace the pod network; secondary ones are extra interfaces. \"primary (cluster default)\" is the platform's own OVN-Kubernetes network that carries the pod network: a NetworkPolicy polices it.",
				Source:  "NAD with the OVN-Kubernetes plugin: the role field of spec.config in lower case. When it is absent and the config names no topology, VirtLens shows primary (cluster default). When it is absent and a topology is named, it shows secondary. Every other NAD plugin is secondary. UDN and CUDN: the role field of the layer2, layer3 or localnet block, in lower case.",
				Unknown: "A dash when a NAD's spec.config is not valid JSON, or when a UDN or CUDN has no topology block or the block has no role."},
			{Key: "subnets", Label: "Subnets", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The address pool: the subnets of an OVN-Kubernetes network, or the range of a NAD's IPAM. None when the network gives out no addresses, so the guest uses its own or DHCP outside.",
				Source:  "NAD with the OVN-Kubernetes plugin: the subnets field of spec.config, split at commas. Other NADs: the ipam block of spec.config (range, subnet, ranges or addresses), else the ipam type, else none. UDN and CUDN: the subnets of the topology block. A subnet that has a host subnet size shows it as per node.",
				Unknown: "A dash when a NAD's spec.config is not valid JSON, or when a UDN or CUDN has no topology block. A network that gives out no addresses shows none, which is a known answer."},
			{Key: "mtu", Label: "MTU", Type: TypeInt, Filter: FilterRange, Sort: true,
				Help:    "Empty when the network does not set one: it then uses the cluster's OVN MTU, or the plugin's default.",
				Source:  "NAD: the mtu field of spec.config (a number or a string of digits). UDN and CUDN: the mtu field of the topology block.",
				Unknown: "A dash when the network sets no MTU, or when a NAD's spec.config is not valid JSON. The network then uses the cluster MTU or the plugin default."},
			{Key: "physicalNetwork", Label: "Physical network", Type: TypeString, Filter: FilterEnum, Sort: true,
				Help:    "The physical network name of a localnet network, which an NNCP's bridge mapping connects to a bridge on each node.",
				Source:  "NAD: the physicalNetworkName field of spec.config. UDN and CUDN: the physicalNetworkName field of the topology block.",
				Unknown: "A dash when the network names none, which is the case for every network that is not localnet, or when a NAD's spec.config is not valid JSON."},
			{Key: "bridge", Label: "Bridge", Type: TypeString, Filter: FilterEnum, Sort: true,
				Help:    "The bridge of a bridge NAD, or the parent interface of a macvlan one.",
				Source:  "NAD only: the bridge field of spec.config, else its master field.",
				Unknown: "A dash for every UDN and CUDN, and for a NAD that sets neither field or whose spec.config is not valid JSON."},
			{Key: "vlan", Label: "VLAN", Type: TypeInt, Default: true, Filter: FilterRange, Sort: true,
				Help:    "The VLAN ID, when the network sets one.",
				Source:  "NAD: the vlan field of spec.config, else its vlanID field (a number or a string of digits). UDN and CUDN: vlan.access.id of the topology block.",
				Unknown: "A dash when the network sets no VLAN, or when a NAD's spec.config is not valid JSON."},
			{Key: "vmCount", Label: "VMs", Type: TypeInt, Default: true, Filter: FilterRange, Sort: true,
				Help:    "VMs with at least one interface on the network, counted once each. A primary network counts the VMs on the pod network of its namespace. Not known unless you may read the VMs of every namespace.",
				Source:  "Counted by VirtLens: the VMs that have at least one interface on this network, each counted once. The interfaces come from the VM's template, or from the running VMI when the template lists none. A pod-network interface counts for the primary network of its namespace. A CUDN counts the VMs on its NADs. It is 0 when KubeVirt is not installed.",
				Unknown: "A dash when you may not read the VMs of every namespace, or when the VM list was refused. A CUDN row is also empty when the NADs could not be read."},
			{Key: "status", Label: "Status", Type: TypeBadge, Filter: FilterEnum, Sort: true,
				Help:    "Ready when every condition of a UDN or CUDN is true. A NAD has no status.",
				Source:  "UDN and CUDN: worked out from status.conditions. Ready when every condition is True, Not ready when one is False, Unknown otherwise.",
				Unknown: "A dash for every NAD, because a NAD has no status, and for a UDN or CUDN that has no conditions yet."},
			{Key: "conditions", Label: "Conditions", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "The conditions of a UDN or CUDN, as type=status.",
				Source:  "UDN and CUDN: each entry of status.conditions as type=status, joined with commas.",
				Unknown: "A dash for every NAD, and for a UDN or CUDN that has no conditions yet."},
			{Key: "managedBy", Label: "Managed by", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "For a NAD, the UDN or CUDN that made it, or none when it was made by hand. Edit the UDN or CUDN, not its NADs.",
				Source:  "NAD: the kind (UDN or CUDN) and name of the first owner reference of the NAD. It reads none when the NAD has no owner reference.",
				Unknown: "A dash for every UDN and CUDN row, because no other network makes them. A NAD row always has a value."},
			{Key: "plugin", Label: "Plugin", Type: TypeString, Filter: FilterEnum, Sort: true,
				Help:    "The CNI plugin of the NAD's config; UDNs and CUDNs are built on the OVN-Kubernetes plugin.",
				Source:  "NAD: the type field of spec.config (for a conflist, of its first plugin). UDN and CUDN: always the OVN-Kubernetes plugin name, because they are built on it.",
				Unknown: "A dash when a NAD's spec.config is not valid JSON or has no type."},
			{Key: "ref", Search: SearchText, Label: "Reference", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "namespace/name of a NAD or UDN, or the name of a CUDN. What the Network attachment column of the Network interfaces table links to.",
				Source:  "Built by VirtLens: namespace/name for a NAD or UDN, the name alone for a CUDN.",
				Unknown: "Never. Every object has a name."},
			{Key: "created", Label: "Created", Type: TypeTime, Filter: FilterNone, Sort: true,
				Help:    "When the network object was created.",
				Source:  "metadata.creationTimestamp of the network object.",
				Unknown: "A dash when the object carries no creationTimestamp."},
		},
		Needs: snapshot.ResNADs,
		Also:  []string{snapshot.ResUDNs, snapshot.ResCUDNs},
		Rows:  networkRows,
	}
}

func networkRows(s *snapshot.Snapshot) []Row {
	if s == nil {
		return nil
	}
	idx := newNetIndex(s)
	usage, usageKnown := networkUsage(s, idx)
	count := func(refs ...string) Cell {
		if !usageKnown {
			return nil
		}
		vms := map[string]bool{}
		for _, r := range refs {
			for vm := range usage[r] {
				vms[vm] = true
			}
		}
		return int64(len(vms))
	}
	var rows []Row
	for _, ref := range sortedNADRefs(idx) {
		n := idx.nads[ref]
		meta := n.obj
		managed := "none"
		if n.ownerName != "" {
			kind := kindOfOwner(n.ownerKind)
			if kind == "" {
				kind = n.ownerKind
			}
			managed = kind + " " + n.ownerName
		}
		c := map[string]Cell{
			"name": meta.Str("metadata", "name"), "kind": "NAD", "namespaces": meta.Str("metadata", "namespace"),
			"managedBy": managed, "ref": n.ref, "vmCount": count(n.ref), "created": nilIfEmpty(meta.Str("metadata", "creationTimestamp")),
		}
		if n.ok {
			c["plugin"], c["topology"], c["role"] = nilIfEmpty(n.plugin), nilIfEmpty(n.topology), nilIfEmpty(n.role)
			c["subnets"], c["mtu"], c["vlan"] = n.subnets, n.mtu, n.vlan
			c["bridge"], c["physicalNetwork"] = nilIfEmpty(n.bridge), nilIfEmpty(n.physNet)
		}
		rows = append(rows, Row{ID: "NAD/" + n.ref, Cells: c})
	}
	for _, u := range s.Of(snapshot.ResUDNs) {
		ns, name := u.Str("metadata", "namespace"), u.Str("metadata", "name")
		c := ovnCells(u, false)
		c["name"], c["kind"], c["namespaces"], c["ref"] = name, "UDN", ns, ns+"/"+name
		c["vmCount"] = count(ns + "/" + name)
		c["created"] = nilIfEmpty(u.Str("metadata", "creationTimestamp"))
		rows = append(rows, Row{ID: "UDN/" + ns + "/" + name, Cells: c})
	}
	for _, u := range s.Of(snapshot.ResCUDNs) {
		name := u.Str("metadata", "name")
		c := ovnCells(u, true)
		c["name"], c["kind"], c["ref"] = name, "CUDN", name
		c["created"] = nilIfEmpty(u.Str("metadata", "creationTimestamp"))
		if idx.nadsOK {
			nsSet, refs := map[string]bool{}, []string{}
			for _, ref := range sortedNADRefs(idx) {
				if n := idx.nads[ref]; n.ownerKind == "ClusterUserDefinedNetwork" && n.ownerName == name {
					nsSet[n.obj.Str("metadata", "namespace")] = true
					refs = append(refs, ref)
				}
			}
			c["namespaces"] = joinOrNone(sortedSet(nsSet))
			if partialNADs(s) {
				if len(nsSet) == 0 {
					c["namespaces"] = "none you can see"
				} else {
					c["namespaces"] = c["namespaces"].(string) + " (and possibly others you cannot see)"
				}
			}
			c["vmCount"] = count(refs...)
		}
		rows = append(rows, Row{ID: "CUDN/" + name, Cells: c})
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
	return rows
}

// partialNADs says the NADs read are not every NAD: the user is not a full-read
// user, or was refused them in some namespace.
func partialNADs(s *snapshot.Snapshot) bool {
	if !s.Scope.FullRead {
		return true
	}
	for _, r := range s.Scope.Refusals {
		if r.Resource == snapshot.ResNADs {
			return true
		}
	}
	return false
}

func sortedNADRefs(x *netIndex) []string {
	refs := make([]string, 0, len(x.nads))
	for r := range x.nads {
		refs = append(refs, r)
	}
	sort.Strings(refs)
	return refs
}

// ovnCells reads a UDN, or with cluster set a CUDN, whose topology block holds
// the role, subnets, MTU and for a localnet the physical network and VLAN.
func ovnCells(o snapshot.Object, cluster bool) map[string]Cell {
	base := o.Map("spec")
	if cluster {
		base = o.Map("spec", "network")
	}
	topo := strings.ToLower(base.Str("topology"))
	block := udnSpec(o, cluster)
	c := map[string]Cell{"plugin": ovnPlugin, "topology": nilIfEmpty(topo), "managedBy": nil}
	if block != nil {
		c["role"] = nilIfEmpty(strings.ToLower(block.Str("role")))
		c["subnets"] = udnSubnets(block)
		if n, ok := block.Int("mtu"); ok {
			c["mtu"] = n
		}
		c["physicalNetwork"] = nilIfEmpty(block.Str("physicalNetworkName"))
		if n, ok := block.Int("vlan", "access", "id"); ok {
			c["vlan"] = n
		}
	}
	status, conds := conditionSummary(o)
	c["status"], c["conditions"] = status, conds
	return c
}

func udnSubnets(block snapshot.Object) Cell {
	var out []string
	for _, v := range anyList(block["subnets"]) {
		switch x := v.(type) {
		case string:
			out = append(out, x)
		case map[string]any:
			cidr, _ := x["cidr"].(string)
			if host, ok := snapshot.Object(x).Int("hostSubnet"); ok && cidr != "" {
				cidr = fmt.Sprintf("%s (/%d per node)", cidr, host)
			}
			if cidr != "" {
				out = append(out, cidr)
			}
		}
	}
	return joinOrNone(out)
}

func anyList(v any) []any {
	l, _ := v.([]any)
	return l
}

// conditionSummary is "Ready", "Not ready" or "Unknown" and the conditions as
// type=status. Neither is known for an object with no conditions.
func conditionSummary(o snapshot.Object) (status, conds Cell) {
	list := o.List("status", "conditions")
	if len(list) == 0 {
		return nil, nil
	}
	var parts []string
	state := "Ready"
	for _, c := range list {
		parts = append(parts, c.Str("type")+"="+c.Str("status"))
		switch c.Str("status") {
		case "True":
		case "False":
			state = "Not ready"
		default:
			if state == "Ready" {
				state = "Unknown"
			}
		}
	}
	return state, strings.Join(parts, ", ")
}

// networkUsage maps a NAD reference to the VMs with an interface on it. It is
// known when KubeVirt is not installed (nothing uses a network) and when the
// user may read the VMs of every namespace.
func networkUsage(s *snapshot.Snapshot, idx *netIndex) (map[string]map[string]bool, bool) {
	out := map[string]map[string]bool{}
	if s.IsMissing(snapshot.ResVMs) {
		return out, true
	}
	if !s.Scope.FullRead || s.Refused(snapshot.ResVMs) {
		return nil, false
	}
	for _, vm := range s.VMs() {
		ns, name := vm.Str("metadata", "namespace"), vm.Str("metadata", "name")
		v := vmView{vm: vm, vmi: s.VMI(ns, name), tpl: templateSpec(vm), ns: ns, name: name}
		for _, r := range v.nicRecords() {
			if _, ref := idx.resolve(ns, r.net); ref != "" {
				if out[ref] == nil {
					out[ref] = map[string]bool{}
				}
				out[ref][ns+"/"+name] = true
			}
		}
	}
	return out, true
}
