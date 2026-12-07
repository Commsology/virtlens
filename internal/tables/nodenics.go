package tables

import (
	"net/netip"
	"sort"
	"strconv"
	"strings"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// nodeNicsTable is "nodeNics" in data-model.md: the interfaces and bridges of each
// node as NMState reports them. One row per interface of a node's NodeNetworkState.
func nodeNicsTable() Table {
	return Table{
		ID:    "nodeNics",
		Title: "Node interfaces",
		About: "One row per network interface of a node, as the NMState operator reports it in the node's NodeNetworkState. It shows the cards, bonds, bridges and VLANs of each node.",
		Columns: []Column{
			{Key: "node", Label: "Node", Type: TypeLink, Default: true, Filter: FilterEnum, Sort: true, LinkTable: "nodes", LinkColumn: "name",
				Help:    "The node the interface is on. Opens it in the Nodes table.",
				Source:  "NodeNetworkState metadata.name, which is the node's name.",
				Unknown: "Never. Every NodeNetworkState has a name."},
			{Key: "name", Label: "Interface", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The interface's name on the node. Empty for a node whose state lists no interfaces.",
				Source:  "NodeNetworkState status.currentState.interfaces[].name.",
				Unknown: "For the one row of a node whose state lists no interfaces (NMState could not read the node)."},
			{Key: "type", Label: "Type", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "As NMState names it: ethernet, bond, linux-bridge, ovs-bridge, ovs-interface, vlan, loopback and so on.",
				Source:  "NodeNetworkState status.currentState.interfaces[].type.",
				Unknown: "For the one row of a node whose state lists no interfaces, and when an interface gives no type."},
			{Key: "state", Label: "State", Type: TypeBadge, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "up, down or ignore, as NMState reports it.",
				Source:  "NodeNetworkState status.currentState.interfaces[].state.",
				Unknown: "For the one row of a node whose state lists no interfaces, and when an interface gives no state."},
			{Key: "mac", Search: SearchMAC, Label: "MAC address", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The address the interface has now. Empty for an interface with none, such as a VLAN or the loopback.",
				Source:  "NodeNetworkState status.currentState.interfaces[].mac-address, in lower case.",
				Unknown: "When the interface has no MAC address (a VLAN or the loopback, for example), and for the one row of a node whose state lists no interfaces."},
			{Key: "mtu", Label: "MTU", Type: TypeInt, Unit: "bytes", Default: true, Filter: FilterRange, Sort: true,
				Help:    "The largest packet the interface sends, in bytes. Empty when NMState reports none.",
				Source:  "NodeNetworkState status.currentState.interfaces[].mtu.",
				Unknown: "When NMState reports no MTU for the interface, and for the one row of a node whose state lists no interfaces."},
			{Key: "speed", Label: "Speed", Type: TypeInt, Unit: "Mbit/s", Default: true, Filter: FilterRange, Sort: true,
				Help:    "The link speed in megabits a second, for an interface with an ethernet block that reports one. Empty when NMState reports none, 0 or -1 (no link), and for interfaces with no ethernet block.",
				Source:  "NodeNetworkState status.currentState.interfaces[].ethernet.speed.",
				Unknown: "When the interface has no ethernet block, when NMState reports 0 or -1 (no link), and for the one row of a node whose state lists no interfaces."},
			{Key: "ipv4", Search: SearchIP, Label: "IPv4", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The addresses the interface has, as address/prefix length. Link-local addresses are left out.",
				Source:  "NodeNetworkState status.currentState.interfaces[].ipv4.address[], each as ip/prefix-length. Link-local addresses are left out.",
				Unknown: "When the interface has no address that is not link-local, and for the one row of a node whose state lists no interfaces."},
			{Key: "ipv6", Search: SearchIP, Label: "IPv6", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "The addresses the interface has, as address/prefix length. Link-local (fe80::) addresses are left out.",
				Source:  "NodeNetworkState status.currentState.interfaces[].ipv6.address[], each as ip/prefix-length. Link-local addresses are left out.",
				Unknown: "When the interface has no address that is not link-local, and for the one row of a node whose state lists no interfaces."},
			{Key: "controller", Label: "Member of", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "The bond or bridge that has this interface as a port.",
				Source:  "NodeNetworkState status.currentState.interfaces[].controller.",
				Unknown: "When the interface is not a port of a bond or bridge, and for the one row of a node whose state lists no interfaces."},
			{Key: "bondMode", Label: "Bond mode", Type: TypeString, Filter: FilterEnum, Sort: true,
				Help:    "For a bond: 802.3ad (LACP), active-backup, balance-xor and so on.",
				Source:  "NodeNetworkState status.currentState.interfaces[].link-aggregation.mode.",
				Unknown: "When the interface is not a bond, and for the one row of a node whose state lists no interfaces."},
			{Key: "ports", Label: "Ports", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "For a bond or a bridge: the interfaces that are its ports, in the order NMState lists them.",
				Source:  "For a bond, link-aggregation.port; otherwise, for a bridge, the names in bridge.port[].name. Both are under status.currentState.interfaces[] of the NodeNetworkState, in the order NMState lists them.",
				Unknown: "When the interface is neither a bond nor a bridge with ports, and for the one row of a node whose state lists no interfaces."},
			{Key: "vlanId", Label: "VLAN ID", Type: TypeInt, Filter: FilterRange, Sort: true,
				Help:    "For a VLAN interface: its VLAN number.",
				Source:  "NodeNetworkState status.currentState.interfaces[].vlan.id.",
				Unknown: "When the interface is not a VLAN, and for the one row of a node whose state lists no interfaces."},
			{Key: "baseInterface", Label: "VLAN on", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "For a VLAN interface: the interface it is made on.",
				Source:  "NodeNetworkState status.currentState.interfaces[].vlan.base-iface.",
				Unknown: "When the interface is not a VLAN, and for the one row of a node whose state lists no interfaces."},
			{Key: "updated", Label: "State read", Type: TypeTime, Filter: FilterNone, Sort: true,
				Help:    "When NMState last read this node's state. A time long ago means the interface list may be out of date.",
				Source:  "NodeNetworkState status.lastSuccessfulUpdateTime. Every row of a node has the same value.",
				Unknown: "When NMState has recorded no successful update for the node."},
		},
		Needs: snapshot.ResNNSs,
		Rows:  nodeNicRows,
	}
}

func nodeNicRows(s *snapshot.Snapshot) []Row {
	if s == nil {
		return nil
	}
	var rows []Row
	for _, st := range s.Of(snapshot.ResNNSs) {
		node := st.Str("metadata", "name")
		updated := nilIfEmpty(st.Str("status", "lastSuccessfulUpdateTime"))
		ifaces := st.List("status", "currentState", "interfaces")
		if len(ifaces) == 0 {
			// A state with no interfaces is a node NMState could not read, not a node with none.
			rows = append(rows, Row{ID: node, Cells: map[string]Cell{
				"node": nilIfEmpty(node), "name": nil, "type": nil, "state": nil, "mac": nil, "mtu": nil, "speed": nil, "ipv4": nil, "ipv6": nil,
				"controller": nil, "bondMode": nil, "ports": nil, "vlanId": nil, "baseInterface": nil, "updated": updated}})
			continue
		}
		for _, i := range ifaces {
			rows = append(rows, Row{ID: node + "/" + i.Str("name"), Cells: map[string]Cell{
				"node": nilIfEmpty(node), "name": nilIfEmpty(i.Str("name")), "type": nilIfEmpty(i.Str("type")), "state": nilIfEmpty(i.Str("state")),
				"mac": nilIfEmpty(strings.ToLower(i.Str("mac-address"))), "mtu": intCell(i, "mtu"), "speed": positiveCell(i, "ethernet", "speed"),
				"ipv4": nilIfEmpty(stateAddresses(i.Map("ipv4"))), "ipv6": nilIfEmpty(stateAddresses(i.Map("ipv6"))),
				"controller": nilIfEmpty(i.Str("controller")), "bondMode": nilIfEmpty(i.Str("link-aggregation", "mode")),
				"ports": nilIfEmpty(strings.Join(ifacePorts(i), ", ")), "vlanId": intCell(i, "vlan", "id"), "baseInterface": nilIfEmpty(i.Str("vlan", "base-iface")),
				"updated": updated}})
		}
	}
	sort.SliceStable(rows, func(a, b int) bool { return rows[a].ID < rows[b].ID })
	return rows
}

// intCell is the integer at the path, or not known.
func intCell(o snapshot.Object, path ...string) Cell {
	if n, ok := o.Int(path...); ok {
		return n
	}
	return nil
}

// positiveCell is the integer at the path when it is above 0. NMState reports 0
// or -1 for a card with no link, which is no speed, not a speed of 0.
func positiveCell(o snapshot.Object, path ...string) Cell {
	if n, ok := o.Int(path...); ok && n > 0 {
		return n
	}
	return nil
}

// stateAddresses are the addresses of an ipv4 or ipv6 block as address/prefix,
// link-local ones left out.
func stateAddresses(block snapshot.Object) string {
	var out []string
	for _, a := range block.List("address") {
		ip := a.Str("ip")
		if addr, err := netip.ParseAddr(ip); err != nil || addr.IsLinkLocalUnicast() {
			continue
		}
		if n, ok := a.Int("prefix-length"); ok {
			out = append(out, ip+"/"+strconv.FormatInt(n, 10))
		} else {
			out = append(out, ip)
		}
	}
	return strings.Join(out, ", ")
}

// ifacePorts are a bond's ports, or a bridge's, in the order NMState lists them.
func ifacePorts(i snapshot.Object) []string {
	if ports := anyStrings(i.Map("link-aggregation")["port"]); len(ports) > 0 {
		return ports
	}
	var out []string
	for _, p := range i.List("bridge", "port") {
		if n := p.Str("name"); n != "" {
			out = append(out, n)
		}
	}
	return out
}
