package tables

import (
	"encoding/json"
	"sort"
	"strconv"
	"strings"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

const ovnPlugin = "ovn-k8s-cni-overlay"

// nadInfo is what a NetworkAttachmentDefinition's CNI config says. Every field
// is empty when the config does not say it; ok is false when the config is not
// JSON, so that "says nothing" is told from "cannot be read".
type nadInfo struct {
	obj                             snapshot.Object
	ref                             string // namespace/name
	ok                              bool
	plugin, topology, role, physNet string
	bridge, subnets                 string
	mtu, vlan                       Cell
	ownerKind, ownerName            string // the UDN or CUDN that made it, when one did
}

func parseNAD(o snapshot.Object) nadInfo {
	n := nadInfo{obj: o, ref: o.Str("metadata", "namespace") + "/" + o.Str("metadata", "name")}
	for _, r := range o.List("metadata", "ownerReferences") {
		n.ownerKind, n.ownerName = r.Str("kind"), r.Str("name")
		break
	}
	var cfg map[string]any
	if err := json.Unmarshal([]byte(o.Str("spec", "config")), &cfg); err != nil || cfg == nil {
		return n
	}
	// A conflist keeps its plugins in a list; the first one names the network.
	if _, has := cfg["type"]; !has {
		if plugins, _ := cfg["plugins"].([]any); len(plugins) > 0 {
			if first, _ := plugins[0].(map[string]any); first != nil {
				cfg = first
			}
		}
	}
	n.ok = true
	str := func(k string) string { s, _ := cfg[k].(string); return s }
	n.plugin = str("type")
	n.physNet = str("physicalNetworkName")
	n.bridge = str("bridge")
	if n.bridge == "" {
		n.bridge = str("master")
	}
	n.mtu = numberCell(cfg["mtu"])
	n.vlan = numberCell(cfg["vlan"])
	if n.vlan == nil {
		n.vlan = numberCell(cfg["vlanID"])
	}
	switch n.plugin {
	case ovnPlugin:
		n.topology = strings.ToLower(str("topology"))
		n.role = strings.ToLower(str("role"))
		switch {
		case n.role != "":
		case n.topology == "":
			// OVN-Kubernetes' own attachment definition names no topology and no
			// role: it stands for the cluster default network, which carries the
			// pod network. A NAD a user adds always names a topology.
			n.role = roleClusterDefault
		default:
			n.role = "secondary"
		}
		n.subnets = joinOrNone(splitList(str("subnets")))
	default:
		n.role = "secondary"
		switch n.plugin {
		case "bridge", "cnv-bridge", "ovs":
			n.topology = "bridge"
		case "macvlan", "sriov":
			n.topology = n.plugin
		}
		n.subnets = ipamSummary(cfg["ipam"])
	}
	return n
}

// numberCell reads a JSON number, or a string of digits, as a whole number.
func numberCell(v any) Cell {
	switch x := v.(type) {
	case float64:
		if x == float64(int64(x)) {
			return int64(x)
		}
	case string:
		if n, err := strconv.ParseInt(strings.TrimSpace(x), 10, 64); err == nil {
			return n
		}
	}
	return nil
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func joinOrNone(l []string) string {
	if len(l) == 0 {
		return "none"
	}
	return strings.Join(l, ", ")
}

// ipamSummary names the address pool of a CNI ipam block: its ranges, subnets
// or static addresses, else the name of its type (dhcp), else "none".
func ipamSummary(v any) string {
	ipam, _ := v.(map[string]any)
	if ipam == nil {
		return "none"
	}
	var out []string
	add := func(v any) {
		if s, _ := v.(string); s != "" {
			out = append(out, s)
		}
	}
	add(ipam["range"])
	add(ipam["subnet"])
	if ranges, _ := ipam["ranges"].([]any); ranges != nil {
		for _, set := range ranges {
			items, _ := set.([]any)
			for _, r := range items {
				m, _ := r.(map[string]any)
				if m["subnet"] != nil {
					add(m["subnet"])
				} else {
					add(m["range"])
				}
			}
		}
	}
	if addrs, _ := ipam["addresses"].([]any); addrs != nil {
		for _, a := range addrs {
			m, _ := a.(map[string]any)
			add(m["address"])
		}
	}
	if len(out) == 0 {
		if t, _ := ipam["type"].(string); t != "" {
			return t
		}
		return "none"
	}
	return strings.Join(out, ", ")
}

// primaryNet is the network a namespace's pod network is: the one a UDN or CUDN
// made primary.
type primaryNet struct{ ref, kind string }

// netIndex is what the network tables need from outside a row: the NADs by
// reference and which network is primary in each namespace.
// roleClusterDefault is the role shown for the cluster default network.
const roleClusterDefault = "primary (cluster default)"

type netIndex struct {
	nads    map[string]nadInfo
	nadsOK  bool // the NADs were read: not missing and not refused
	refused bool // the user was refused the NADs: a pod network may be a primary network none of the readable objects shows
	primary map[string]primaryNet
}

func newNetIndex(s *snapshot.Snapshot) *netIndex {
	x := &netIndex{nads: map[string]nadInfo{}, primary: map[string]primaryNet{},
		nadsOK: !s.IsMissing(snapshot.ResNADs) && !s.Refused(snapshot.ResNADs), refused: s.Refused(snapshot.ResNADs)}
	for _, o := range s.Of(snapshot.ResNADs) {
		n := parseNAD(o)
		x.nads[n.ref] = n
		if n.role == "primary" {
			x.primary[o.Str("metadata", "namespace")] = primaryNet{n.ref, kindOfOwner(n.ownerKind)}
		}
	}
	// A UDN says its own role, which is known even where its NAD was not read.
	for _, u := range s.Of(snapshot.ResUDNs) {
		ns := u.Str("metadata", "namespace")
		if _, found := x.primary[ns]; !found && strings.EqualFold(udnSpec(u, false).Str("role"), "primary") {
			x.primary[ns] = primaryNet{ns + "/" + u.Str("metadata", "name"), "UDN"}
		}
	}
	return x
}

func kindOfOwner(kind string) string {
	switch kind {
	case "UserDefinedNetwork":
		return "UDN"
	case "ClusterUserDefinedNetwork":
		return "CUDN"
	}
	return ""
}

// udnSpec is the layer2, layer3 or localnet block of a UDN (or of the network of
// a CUDN, with cluster set), by the topology it names.
func udnSpec(o snapshot.Object, cluster bool) snapshot.Object {
	base := o.Map("spec")
	if cluster {
		base = o.Map("spec", "network")
	}
	topo := strings.ToLower(base.Str("topology"))
	if topo == "" {
		return nil
	}
	return base.Map(topo)
}

// sortedSet returns the members of a set in order.
func sortedSet(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
