package tables

import (
	"fmt"
	"sort"
	"strings"

	"github.com/neil1taylor/virtlens/internal/netpolcover"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// NetPolicies is the id of the network policy coverage table, which the report of the same id
// and the NW001 health check read.
const NetPolicies = "netPolicies"

// netPoliciesTable is "netPolicies" in data-model.md: one row per VM interface, with the policies
// that VirtLens can see select it. The judgement is made by internal/netpolcover, once, for this
// table and for NW001.
func netPoliciesTable() Table {
	return Table{
		ID:    NetPolicies,
		Title: "Network policy coverage",
		About: "One row per network interface of a VM, with the network policies VirtLens can see that select it. It shows which interfaces a policy covers. It does not say what a policy's rules allow.",
		Columns: []Column{
			{Key: "vm", Label: "VM", Type: TypeLink, Default: true, Filter: FilterText, Sort: true, Search: SearchText, LinkTable: "vms", LinkColumn: "name",
				Help:    "The VM the interface belongs to. Opens the VM's page.",
				Source:  "VirtualMachine metadata.name.",
				Unknown: "Never. Every VM has a name."},
			{Key: "namespace", Label: "Namespace", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "The VM's namespace.",
				Source:  "VirtualMachine metadata.namespace.",
				Unknown: "Never. Every VM is in a namespace."},
			{Key: "interface", Label: "Interface", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The interface's name in the VM's spec. A VM that lists none has one, named default, on the pod network.",
				Source:  "The interface names in the VirtualMachine's spec.template.spec.domain.devices.interfaces; if the VM lists none, those of the running VirtualMachineInstance; if neither lists any, one interface named default when the VM has the default pod interface.",
				Unknown: "Never. Every row is made for a named interface."},
			{Key: "status", Label: "VM status", Type: TypeBadge, Filter: FilterEnum, Sort: true,
				Help:    "The VM's status. A VM that is not running is judged by the labels of its template, as its policies will apply when it starts.",
				Source:  "VirtualMachine status.printableStatus.",
				Unknown: "When the VM reports no printableStatus."},
			{Key: "network", Label: "Network", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "Pod network, a primary user-defined network that replaces it (a NetworkPolicy polices both), or a secondary network (a NetworkPolicy does not police it; only a MultiNetworkPolicy can, where it is switched on). Empty when the network attachment definitions could not be read.",
				Source:  "A rule over the interface's network entry. A pod network entry is Pod network, or Primary UDN, Primary CUDN or Primary network when the namespace has a primary user-defined network (read from network attachment definitions and UserDefinedNetworks). A multus network entry is Secondary network.",
				Unknown: "When the network attachment definitions were refused and the interface is on the pod network, and when the interface names neither a pod nor a multus network."},
			{Key: "nad", Label: "Network attachment", Type: TypeLink, Filter: FilterText, Sort: true, LinkTable: "networks", LinkColumn: "ref",
				Help:    "The network attachment definition the interface uses, as namespace/name. Opens it in the Networks table.",
				Source:  "For a multus network, spec.template.spec.networks[].multus.networkName as namespace/name (the VM's own namespace when the name has none). For a primary user-defined network, the network attachment definition that makes it.",
				Unknown: "On the plain pod network, and when the network is not known."},
			{Key: "coverage", Label: "Coverage", Type: TypeBadge, Default: true, Filter: FilterEnum, Sort: true,
				Help: "Policy selects it: a NetworkPolicy (pod network, primary network) or a MultiNetworkPolicy that names the network (secondary network) selects the VM's launcher pod. " +
					"No policy VirtLens can see: none does. That does not mean the interface is unrestricted. " + netpolcover.Tools +
					" Not enforceable here: a secondary network where MultiNetworkPolicy is switched off. Not known: the answer needs something VirtLens could not read, and the reason column says what.",
				Source:  "Worked out once for this table and for the health check NW001. The policies of the VM's namespace are matched against the labels of the VM's launcher pod, taken from the VirtualMachineInstance's metadata.labels when it runs, else from the VM's spec.template.metadata.labels. NetworkPolicies are used for the pod network and primary networks, and MultiNetworkPolicies, which must name the network, for a secondary network.",
				Unknown: "Never. When the answer cannot be worked out, the cell holds the words Not known and the Reason column says why."},
			{Key: "policies", Label: "Policies", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The policies that select the interface, by name. NetworkPolicies for the pod network and primary networks, MultiNetworkPolicies for a secondary network; the one kind is never listed for the other.",
				Source:  "The names of the policies of the VM's namespace whose podSelector selects the launcher pod and that apply to the interface's network.",
				Unknown: "When no policy is confirmed to select the interface, and when the coverage is not known or not enforceable here."},
			{Key: "ingress", Label: "Ingress", Type: TypeBadge, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "Selected by a policy when a policy that selects the interface names ingress in its policy types (no types means ingress). The policy's rules are not read, so a policy that allows everything counts the same as one that allows little. Otherwise no policy VirtLens can see selects ingress.",
				Source:  "A rule over the policies that select the interface: Selected by a policy when one of them isolates ingress (spec.policyTypes names Ingress, or lists no type).",
				Unknown: "When the coverage is not known or not enforceable here, or when a policy that VirtLens cannot decide selects the interface and VirtLens cannot decide whether it isolates ingress."},
			{Key: "egress", Label: "Egress", Type: TypeBadge, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "Selected by a policy when a policy that selects the interface names egress in its policy types (no types means egress only when the policy has egress rules). The policy's rules are not read. Otherwise no policy VirtLens can see selects egress.",
				Source:  "A rule over the policies that select the interface: Selected by a policy when one of them isolates egress (spec.policyTypes names Egress, or lists no type and the policy has egress rules).",
				Unknown: "When the coverage is not known or not enforceable here, or when a policy that VirtLens cannot decide selects the interface and VirtLens cannot decide whether it isolates egress."},
			{Key: "denyAll", Label: "Deny-all policy", Type: TypeBadge, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "Ingress, Egress or Ingress and egress when a policy that selects the interface names that direction and has no rule for it, so it allows nothing that way. None when no such policy is seen.",
				Source:  "A rule over the policies that select the interface: the direction (Ingress, Egress, or Ingress and egress) in which a selecting policy isolates the direction and has no rule for it. None when no such policy is found.",
				Unknown: "When the coverage is not known or not enforceable here, or when VirtLens cannot decide whether a policy is a deny-all policy."},
			{Key: "reason", Label: "Reason", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "Why the coverage is not known or not enforceable here, or a caution about a known one. Empty otherwise.",
				Source:  "A sentence the policy check writes: why the coverage is not known or not enforceable, or a caution about a known one (for example that the VM is not running and its template's labels were used).",
				Unknown: "A dash when there is nothing to say. That is not a missing fact."},
		},
		Needs: snapshot.ResVMs,
		Optional: []Optional{
			{Resource: snapshot.ResNetworkPolicies, Instead: "which NetworkPolicies select a VM is not known"},
			{Resource: snapshot.ResMultiNetworkPolicies, Instead: "which MultiNetworkPolicies select a VM is not known"},
			{Resource: snapshot.ResNADs, Instead: "the network of an interface is not known"},
		},
		Rows: netPolicyRows,
		Note: netPolicyNote,
	}
}

// netPolicyNote is what the page says about the evidence: what is read, what is not, and what could not be read.
func netPolicyNote(s *snapshot.Snapshot) string {
	return strings.Join(append([]string{netpolcover.Tools}, netpolcover.Assess(s).Notes()...), " ")
}

// launcherLabels are the labels of the VM's launcher pod as far as they can be known: those of the
// running instance, which KubeVirt copies from the VM's template, else those of the template. The labels
// on the VM object itself do not reach the pod.
func launcherLabels(vm, vmi snapshot.Object) netpolcover.PodLabels {
	src := vm.Map("spec", "template", "metadata", "labels")
	if vmi != nil {
		src = vmi.Map("metadata", "labels")
	}
	labels := map[string]string{}
	for k, v := range src {
		if s, ok := v.(string); ok {
			labels[k] = s
		}
	}
	return netpolcover.LauncherLabels(labels)
}

func netPolicyRows(s *snapshot.Snapshot) []Row {
	if s == nil {
		return nil
	}
	idx := newNetIndex(s)
	a := netpolcover.Assess(s)
	var rows []Row
	for _, vm := range s.VMs() {
		ns, name := vm.Str("metadata", "namespace"), vm.Str("metadata", "name")
		vmi := s.VMI(ns, name)
		v := vmView{vm: vm, vmi: vmi, tpl: templateSpec(vm), ns: ns, name: name}
		labels := launcherLabels(vm, vmi)
		for _, r := range v.nicRecords() {
			kind, ref := idx.resolve(ns, r.net)
			in := netpolcover.Interface{Namespace: ns, Labels: labels, Running: vmi != nil}
			switch kind {
			case "":
				in.Network = netpolcover.NetUnknown
			case netSecondary:
				in.Network, in.NAD = netpolcover.NetSecondary, ref
				if n, ok := idx.nads[ref]; ok && n.ok {
					in.NADFound, in.NADPlugin, in.NADTopology = true, n.plugin, n.topology
				}
			default:
				in.Network = netpolcover.NetPrimary
			}
			res := a.Of(in)
			rows = append(rows, Row{ID: fmt.Sprintf("%s/%s/%s", ns, name, r.name), Cells: map[string]Cell{
				"vm": name, "namespace": ns, "interface": r.name, "status": nilIfEmpty(vm.Str("status", "printableStatus")),
				"network": nilIfEmpty(kind), "nad": nilIfEmpty(ref), "coverage": res.Coverage,
				"policies": nilIfEmpty(strings.Join(res.Policies, ", ")),
				"ingress":  nilIfEmpty(res.Ingress), "egress": nilIfEmpty(res.Egress), "denyAll": nilIfEmpty(res.DenyAll),
				"reason": nilIfEmpty(res.Reason),
			}})
		}
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
	return rows
}
