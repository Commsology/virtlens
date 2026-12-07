package health

import (
	"fmt"
	"sort"
	"strings"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func init() {
	register(Check{
		ID: "VM009", Title: "Duplicate MAC address", Kind: KindVM,
		Needs:      []string{snapshot.ResVMs},
		Run:        checkVM009,
		What:       "Reads the MAC addresses of each VM: the running ones from the instance's status.interfaces and spec interfaces, and the pinned ones from the VM template's macAddress. It raises one finding per MAC address and network that 2 or more VMs hold. It is an error when at least one VM is running with the address, and a warning when the address is only pinned in specs. The variant is the address, with the network when it is a secondary network.",
		Severities: []Severity{SevError, SevWarning},
		Unknown:    "The check compares only the MAC addresses that are set. An interface with no address is not compared.",
		Fix:        "Give each VM its own MAC address. Remove the pinned address from one VM so that KubeVirt assigns one, or change it, then restart the VM.",
	})
	register(Check{
		ID: "VM010", Title: "Duplicate IP address on a network", Kind: KindVM,
		Needs:      []string{snapshot.ResVMs, snapshot.ResVMIs},
		Run:        checkVM010,
		What:       "Reads the IP addresses in the instance status.interfaces of each VM in phase Running, on secondary (multus) networks only. It raises one finding per address and network that 2 or more VMs report. Empty, loopback and link-local addresses are ignored. The pod network is not checked, because its addresses are not unique across VMs.",
		Severities: []Severity{SevError},
		Unknown:    "An interface that reports no usable address is not compared. A VM that is not running keeps no claim on an address.",
		Fix:        "Give one of the VMs another address. Change its static address in the guest, or its DHCP reservation.",
	})
	register(Check{
		ID: "VM015", Title: "Network of the VM does not exist", Kind: KindVM,
		Needs:      []string{snapshot.ResVMs},
		Run:        checkVM015,
		What:       "Reads the secondary (multus) networks that each VM names and looks for a NetworkAttachmentDefinition of that name in the namespace. It raises one finding per VM that names a network with no such definition. It is a warning, and information when the VM is stopped (printableStatus Stopped) and has no instance.",
		Severities: []Severity{SevWarning, SevInfo},
		Unknown:    "If you may not list network attachment definitions in a network's namespace, or the cluster does not serve them, the VM is counted as not known and left out. The result carries a notice with the count.",
		Fix:        "Create the network attachment definition (or the user-defined network that makes it), or correct the network name in the VM.",
	})
}

// macHolders are the VMs that hold one MAC address on one network, and how:
// running with it (the instance's interface has it), or having it pinned in the
// spec.
type macHolders struct {
	running map[string]vmFacts
	pinned  map[string]vmFacts
}

type macOn struct{ mac, network string }

// networkOf maps an interface name to the network it is on: a secondary network
// by its namespace and name, anything else "pod" (the pod network, or the primary
// user-defined network that stands in for it).
func (v vmFacts) networkOf() func(iface string) string {
	nets := v.vmi.List("spec", "networks")
	if len(nets) == 0 {
		nets = v.tpl.List("networks")
	}
	by := map[string]string{}
	for _, n := range nets {
		if ref := n.Str("multus", "networkName"); ref != "" {
			by[n.Str("name")] = qualify(ref, v.ns)
		}
	}
	return func(iface string) string {
		if n, ok := by[iface]; ok {
			return n
		}
		return "pod"
	}
}

func (v vmFacts) macs() (running, pinned []macOn) {
	on := v.networkOf()
	add := func(dst *[]macOn, iface, m string) {
		m = strings.ToLower(strings.TrimSpace(m))
		if m != "" {
			*dst = append(*dst, macOn{m, on(iface)})
		}
	}
	for _, i := range v.vmi.List("status", "interfaces") {
		add(&running, i.Str("name"), i.Str("mac"))
	}
	for _, i := range v.vmi.List("spec", "domain", "devices", "interfaces") {
		add(&running, i.Str("name"), i.Str("macAddress"))
	}
	for _, i := range v.tpl.List("domain", "devices", "interfaces") {
		add(&pinned, i.Str("name"), i.Str("macAddress"))
	}
	return running, pinned
}

func checkVM009(in Input) (out Output) {
	by := map[macOn]*macHolders{}
	get := func(k macOn) *macHolders {
		if by[k] == nil {
			by[k] = &macHolders{running: map[string]vmFacts{}, pinned: map[string]vmFacts{}}
		}
		return by[k]
	}
	for _, v := range vmsOf(in.Snap) {
		r, p := v.macs()
		for _, k := range r {
			get(k).running[v.label()] = v
		}
		for _, k := range p {
			get(k).pinned[v.label()] = v
		}
	}
	var keys []macOn
	for k := range by {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].mac != keys[j].mac {
			return keys[i].mac < keys[j].mac
		}
		return keys[i].network < keys[j].network
	})
	for _, k := range keys {
		h := by[k]
		all := map[string]vmFacts{}
		for l, v := range h.running {
			all[l] = v
		}
		for l, v := range h.pinned {
			all[l] = v
		}
		if len(all) < 2 {
			continue
		}
		var vms []vmFacts
		for _, v := range all {
			vms = append(vms, v)
		}
		sort.Slice(vms, func(i, j int) bool { return vms[i].label() < vms[j].label() })
		how := "is pinned in the specs of " + names(vms)
		sev := SevWarning // pinned only: nothing runs with it yet
		switch {
		case len(h.running) >= 2:
			how = "is in use by the running VMs " + names(vms)
			sev = SevError
		case len(h.running) == 1:
			how = "is in use by a running VM and pinned in the spec of another: " + names(vms)
			sev = SevError
		}
		where := ""
		variant := k.mac
		if k.network != "pod" {
			where = " on the network " + k.network
			variant += "@" + k.network
		}
		impact := "The VMs get each other's traffic and lose packets."
		if sev == SevWarning {
			impact = "When they run together on this network they get each other's traffic and lose packets."
		}
		out.Findings = append(out.Findings, Finding{CheckID: "VM009", Variant: variant, Severity: sev, Kind: KindVM, Object: vms[0].ref(), Related: refs(vms[1:]),
			Message: fmt.Sprintf("The MAC address %s%s %s.", k.mac, where, how),
			Impact:  impact,
			Fix:     "Give each VM its own MAC address: remove the pinned address from one VM so KubeVirt assigns one, or change it, then restart the VM.",
			DocURL:  docURL("VM009")})
	}
	return out
}

// secondaryNetworks maps an interface name of the instance to the network it is
// on, for secondary (multus) networks only. The pod network is left out: its
// addresses are not unique across VMs the way a secondary network's are (the
// guest of a masquerade VM reports the same internal address on every VM).
func (v vmFacts) secondaryNetworks() map[string]string {
	nets := v.vmi.List("spec", "networks")
	if len(nets) == 0 {
		nets = v.tpl.List("networks")
	}
	out := map[string]string{}
	for _, n := range nets {
		if ref := n.Str("multus", "networkName"); ref != "" {
			out[n.Str("name")] = qualify(ref, v.ns)
		}
	}
	return out
}

func qualify(ref, ns string) string {
	if strings.Contains(ref, "/") {
		return ref
	}
	return ns + "/" + ref
}

func usableIP(a string) bool {
	a = strings.TrimSpace(strings.ToLower(a))
	return a != "" && a != "::" && !strings.HasPrefix(a, "169.254.") && !strings.HasPrefix(a, "fe80:") && !strings.HasPrefix(a, "127.")
}

func checkVM010(in Input) (out Output) {
	type key struct{ network, ip string }
	holders := map[key]map[string]vmFacts{}
	for _, v := range vmsOf(in.Snap) {
		if !v.up() {
			continue // an instance that is not running keeps no claim on its address
		}
		nets := v.secondaryNetworks()
		for _, i := range v.vmi.List("status", "interfaces") {
			network, ok := nets[i.Str("name")]
			if !ok {
				continue
			}
			addrs := []string{i.Str("ipAddress")}
			if l, ok := i["ipAddresses"].([]any); ok {
				for _, a := range l {
					if s, ok := a.(string); ok {
						addrs = append(addrs, s)
					}
				}
			}
			for _, a := range addrs {
				if !usableIP(a) {
					continue
				}
				k := key{network, strings.TrimSpace(a)}
				if holders[k] == nil {
					holders[k] = map[string]vmFacts{}
				}
				holders[k][v.label()] = v
			}
		}
	}
	var keys []key
	for k, h := range holders {
		if len(h) > 1 {
			keys = append(keys, k)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].network != keys[j].network {
			return keys[i].network < keys[j].network
		}
		return keys[i].ip < keys[j].ip
	})
	for _, k := range keys {
		var vms []vmFacts
		for _, v := range holders[k] {
			vms = append(vms, v)
		}
		sort.Slice(vms, func(i, j int) bool { return vms[i].label() < vms[j].label() })
		out.Findings = append(out.Findings, Finding{CheckID: "VM010", Variant: k.ip + "@" + k.network, Severity: SevError, Kind: KindVM, Object: vms[0].ref(), Related: refs(vms[1:]),
			Message: fmt.Sprintf("The address %s on the network %s is reported by %s.", k.ip, k.network, names(vms)),
			Impact:  "Two machines with one address on one network break each other's connections.",
			Fix:     "Give one of the VMs another address (change its static address in the guest, or its DHCP reservation).",
			DocURL:  docURL("VM010")})
	}
	return out
}

func checkVM015(in Input) (out Output) {
	nads := map[string]bool{}
	for _, o := range in.Snap.Of(snapshot.ResNADs) {
		nads[o.Str("metadata", "namespace")+"/"+o.Str("metadata", "name")] = true
	}
	unknown := 0
	for _, v := range vmsOf(in.Snap) {
		nets := v.tpl.List("networks")
		if len(nets) == 0 {
			nets = v.vmi.List("spec", "networks")
		}
		var lacking []string
		for _, n := range nets {
			ref := n.Str("multus", "networkName")
			if ref == "" {
				continue
			}
			q := qualify(ref, v.ns)
			ns, _, _ := strings.Cut(q, "/")
			if refusedIn(in.Snap, snapshot.ResNADs, ns) {
				unknown++
				lacking = nil
				break
			}
			if !nads[q] {
				lacking = append(lacking, q)
			}
		}
		if len(lacking) == 0 {
			continue
		}
		sev := SevWarning
		if !v.running() && stopped(v) {
			sev = SevInfo
		}
		out.Findings = append(out.Findings, Finding{CheckID: "VM015", Severity: sev, Kind: KindVM, Object: v.ref(),
			Message: fmt.Sprintf("VM %s names the network %s, which does not exist.", v.label(), strings.Join(lacking, ", ")),
			Impact:  "The VM will not start (or, if it runs, the interface was made before the network was removed).",
			Fix:     "Create the network attachment definition (or the user-defined network that makes it), or correct the network name in the VM.",
			DocURL:  docURL("VM015")})
	}
	if unknown > 0 {
		out.Notices = append(out.Notices, fmt.Sprintf("VM015 could not tell for %s that name a secondary network: %s.", plural(unknown, "VM", "VMs"), in.Snap.NotListedBecause(snapshot.ResNADs, "your rights do not allow listing network attachment definitions in its namespace, or the cluster does not serve them")))
	}
	return out
}

func stopped(v vmFacts) bool {
	return v.status() == "Stopped"
}
