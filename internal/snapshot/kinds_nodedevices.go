package snapshot

import "net/url"

// ResNNSs is the NodeNetworkState: what NMState reports about each node's network.
const ResNNSs = "nodenetworkstates.nmstate.io"

// Like every registered kind it is part of the full-read check. One object per
// node holds that node's interfaces with their MACs and addresses, its routes and
// DNS servers, its OVS database and what the switches it is cabled to say about
// themselves over LLDP, so a user who may not list it is not handed a shared
// snapshot that holds it. It is read at nmstate.io/v1beta1, the version its CRD stores.
func init() {
	Register(Kind{Group: "nmstate.io", Version: "v1beta1", Resource: "nodenetworkstates", Project: projectNodeNetworkState})
}

// projectNodeNetworkState keeps the node's name, when its state was last read and
// for each interface what the node interface table shows: name, type, state, MTU,
// MAC, the interface that contains it, link speed, addresses, bond mode and ports,
// bridge ports and VLAN. Routes, DNS servers, LLDP neighbours, the OVS database,
// free-text descriptions and the permanent MAC are dropped: no table reads them
// and they are the parts of a state that name other machines.
func projectNodeNetworkState(o Object) Object {
	out := Object{"metadata": map[string]any{"name": o.Str("metadata", "name")}}
	status := map[string]any{}
	if v := o.Str("status", "lastSuccessfulUpdateTime"); v != "" {
		status["lastSuccessfulUpdateTime"] = v
	}
	var ifaces []any
	for _, i := range o.List("status", "currentState", "interfaces") {
		ifaces = append(ifaces, projectStateInterface(i))
	}
	if ifaces != nil {
		status["currentState"] = map[string]any{"interfaces": ifaces}
	}
	if len(status) > 0 {
		out["status"] = status
	}
	return out
}

func projectStateInterface(i Object) map[string]any {
	paths := [][]string{{"name"}, {"type"}, {"state"}, {"mtu"}, {"mac-address"}, {"controller"}, {"ethernet", "speed"},
		{"ipv4", "enabled"}, {"ipv4", "address"}, {"ipv6", "enabled"}, {"ipv6", "address"},
		{"link-aggregation", "mode"}, {"link-aggregation", "port"}, {"vlan", "base-iface"}, {"vlan", "id"}}
	kept := map[string]any(copyPaths(i, paths...))
	var ports []any
	for _, p := range i.List("bridge", "port") {
		ports = append(ports, map[string]any{"name": p.Str("name")})
	}
	if ports != nil {
		kept["bridge"] = map[string]any{"port": ports}
	}
	return kept
}

// PublicURL is a URL without the user name and password, the query and the
// fragment, which can hold a credential or a signed token. A string that is not
// an http, https or other scheme://host URL comes back empty rather than as it
// was, because it cannot be told to be free of one.
func PublicURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	u.User, u.RawQuery, u.Fragment, u.RawFragment = nil, "", "", ""
	return u.String()
}
