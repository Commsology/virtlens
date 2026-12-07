package health

import (
	"fmt"
	"sort"
	"strings"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

const kindNode = "Node"

func init() {
	register(Check{
		ID: "ND001", Title: "Node not ready", Kind: KindNode,
		Needs:      []string{snapshot.ResNodes},
		Run:        checkND001,
		What:       "Reads the Ready condition of each node. It raises one finding per node whose Ready is False, or Unknown because the kubelet has stopped reporting. The finding lists the VMs that run on the node.",
		Severities: []Severity{SevError},
		Unknown:    "A node that reports no Ready condition is left out and counted. The result carries a notice with the count.",
		Fix:        "Open the node in the console and read its conditions and events. Check the machine and its kubelet. If the node is lost, repair or remove it so that its VMs can restart elsewhere.",
	})
	register(Check{
		ID: "ND002", Title: "Node pressure", Kind: KindNode,
		Needs:      []string{snapshot.ResNodes},
		Run:        checkND002,
		What:       "Reads the node conditions MemoryPressure, DiskPressure, PIDPressure and NetworkUnavailable. It raises one finding per node where any of them is True, and names them.",
		Severities: []Severity{SevWarning},
		Unknown:    "A node that reports none of MemoryPressure, DiskPressure and PIDPressure is counted as not known. The result carries a notice with the count.",
		Fix:        "Find what uses the memory, disk or process slots on the node, or what the network plug-in reports. Free it or move VMs to another node.",
	})
	register(Check{
		ID: "ND003", Title: "Node cordoned", Kind: KindNode,
		Needs:      []string{snapshot.ResNodes},
		Run:        checkND003,
		What:       "Reads spec.unschedulable of each node. It raises one finding per node that is cordoned, and lists the VMs that run on it. A node that does not set the field is treated as not cordoned.",
		Severities: []Severity{SevInfo},
		Unknown:    "The check reads one field that a node either sets or does not, so it has no not-known case. If the cluster does not serve nodes or you may not list them, the check does not run and the result says so.",
		Fix:        "If maintenance is over, uncordon the node. If maintenance is still going on, the finding is expected.",
	})
	register(Check{
		ID: "ND004", Title: "virt-handler missing or not ready", Kind: KindNode,
		Run:        checkND004,
		What:       "Reads the virt-handler column of the nodes table, which is built from the virt-handler pods in openshift-cnv. It raises one finding per node where the column is Missing (no virt-handler pod) or Not ready.",
		Severities: []Severity{SevError},
		Unknown:    "If the pods of every namespace were not read, a node's virt-handler state is not known. Those nodes are counted and the result carries a notice. If you may not read the nodes table, the check does not run and the result says so.",
		Fix:        "Read the virt-handler pods in openshift-cnv. The daemon set may be rolling out, the node may be tainted so that the pod cannot run, or the pod may be failing.",
	})
	register(Check{
		ID: "ND005", Title: "Node network policy failing", Kind: KindNode,
		Run:        checkND005,
		What:       "Reads the NodeNetworkConfigurationEnactment objects. It raises one finding per enactment whose Failing condition is True, one for each node and node network policy, with the reason when it has one. An enactment without a node label is skipped.",
		Severities: []Severity{SevWarning},
		Unknown:    "If the cluster does not serve enactments, NMState is not installed and the check says nothing. If you may not list them, the check raises no finding and the result carries a notice that says so.",
		Fix:        "Read the failing enactment's message in the Node network policies table or the console, correct the policy, and let NMState apply it again.",
	})
	register(Check{
		ID: "ND006", Title: "CPU contention on a node", Kind: KindNode,
		Needs:      []string{snapshot.ResVMs, snapshot.ResVMIs},
		Run:        checkND006,
		What:       "Reads the CPU ready figure of each running VM, which is derived from kubevirt_vmi_vcpu_delay_seconds_total over the last 5 minutes. A VM with dedicated CPUs, or whose instance is not in phase Running, is skipped. It raises one finding per node when 2 or more VMs on it wait for a host CPU more than 5 percent of the time per vCPU. One such VM alone is VM008's finding.",
		Severities: []Severity{SevWarning},
		Unknown:    "If metrics were not read or Prometheus cannot be reached, the check does not run and the result carries a notice with the reason. A running VM for which Prometheus has no figure is counted and named in a notice. If you may not read VMs or VM instances, the check does not run and the result says so.",
		Fix:        "Move VMs to other nodes, give some of them fewer vCPUs or dedicated CPUs, or add capacity.",
	})
}

func nodeRef(name string) ObjectRef { return ObjectRef{Kind: kindNode, Name: name} }

// nodeConditions is the status of each condition a node reports.
func nodeConditions(n snapshot.Object) map[string]string {
	out := map[string]string{}
	for _, c := range n.List("status", "conditions") {
		out[c.Str("type")] = c.Str("status")
	}
	return out
}

// vmsOnNodes lists the VMs with a running instance on each node, by node name.
func vmsOnNodes(s *snapshot.Snapshot) map[string][]vmFacts {
	out := map[string][]vmFacts{}
	for _, v := range vmsOf(s) {
		if !v.running() {
			continue
		}
		if node := v.vmi.Str("status", "nodeName"); node != "" {
			out[node] = append(out[node], v)
		}
	}
	return out
}

// onNode says how many VMs run on a node, for the impact line.
func onNode(vms []vmFacts) string {
	if len(vms) == 0 {
		return "No VM runs on it now."
	}
	return fmt.Sprintf("%s on it: %s.", plural(len(vms), "VM runs", "VMs run"), names(vms))
}

func checkND001(in Input) (out Output) {
	on := vmsOnNodes(in.Snap)
	unknown := 0
	for _, n := range in.Snap.Nodes() {
		name := n.Str("metadata", "name")
		status, reported := nodeConditions(n)["Ready"]
		var what string
		switch {
		case !reported || status == "":
			unknown++
			continue
		case status == "True":
			continue
		case status == "False":
			what = "its Ready condition is False"
		default:
			what = "its kubelet has stopped reporting (Ready is Unknown)"
		}
		out.Findings = append(out.Findings, Finding{CheckID: "ND001", Severity: SevError, Kind: KindNode, Object: nodeRef(name), Related: refs(on[name]),
			Message: fmt.Sprintf("Node %s is not ready: %s.", name, what),
			Impact:  "VMs on it are at risk, and no new VM can start there. " + onNode(on[name]),
			Fix:     "Open the node in the console and read its conditions and events; check the machine and its kubelet. If the node is lost, VMs on it need the node to be repaired or removed before they restart elsewhere.",
			DocURL:  docURL("ND001")})
	}
	if unknown > 0 {
		out.Notices = append(out.Notices, fmt.Sprintf("ND001 (node not ready) could not tell for %s: they report no Ready condition.", plural(unknown, "node", "nodes")))
	}
	return out
}

var pressureConditions = []string{"MemoryPressure", "DiskPressure", "PIDPressure"}

func checkND002(in Input) (out Output) {
	unknown := 0
	for _, n := range in.Snap.Nodes() {
		name := n.Str("metadata", "name")
		conds := nodeConditions(n)
		reported := false
		var bad []string
		for _, t := range append(append([]string(nil), pressureConditions...), "NetworkUnavailable") {
			st, ok := conds[t]
			if ok && t != "NetworkUnavailable" {
				reported = true
			}
			if st == "True" {
				bad = append(bad, t)
			}
		}
		if !reported {
			unknown++
		}
		if len(bad) == 0 {
			continue
		}
		out.Findings = append(out.Findings, Finding{CheckID: "ND002", Severity: SevWarning, Kind: KindNode, Object: nodeRef(name),
			Message: fmt.Sprintf("Node %s reports %s.", name, strings.Join(bad, ", ")),
			Impact:  "The kubelet may evict pods, including the launcher pods of VMs, to recover; a node with a network problem may lose its VMs' connections.",
			Fix:     "Find what uses the memory, disk or process slots on the node, or what the network plug-in reports; free it or move VMs to another node.",
			DocURL:  docURL("ND002")})
	}
	if unknown > 0 {
		out.Notices = append(out.Notices, fmt.Sprintf("ND002 (node pressure) could not tell for %s: they report none of MemoryPressure, DiskPressure and PIDPressure.", plural(unknown, "node", "nodes")))
	}
	return out
}

func checkND003(in Input) (out Output) {
	on := vmsOnNodes(in.Snap)
	for _, n := range in.Snap.Nodes() {
		if cordoned, _ := n.Map("spec")["unschedulable"].(bool); !cordoned {
			continue
		}
		name := n.Str("metadata", "name")
		out.Findings = append(out.Findings, Finding{CheckID: "ND003", Severity: SevInfo, Kind: KindNode, Object: nodeRef(name), Related: refs(on[name]),
			Message: fmt.Sprintf("Node %s is cordoned: it is marked unschedulable.", name),
			Impact:  "The capacity of the node is not available to the cluster: no new VMs land here. VMs already on it keep running. " + onNode(on[name]),
			Fix:     "If maintenance is over, uncordon the node. If it is still going on, this is expected.",
			DocURL:  docURL("ND003")})
	}
	return out
}

func checkND004(in Input) (out Output) {
	rows, ok, notice := rowsOf(in, "nodes", "ND004 (virt-handler)")
	if notice != "" {
		out.Notices = append(out.Notices, notice)
	}
	if !ok {
		return out
	}
	unknown := 0
	for _, r := range rows {
		name := cellStr(r, "name")
		var what string
		switch cellStr(r, "virtHandler") {
		case "Ready":
			continue
		case "Missing":
			what = "no virt-handler pod runs on it"
		case "Not ready":
			what = "its virt-handler pod is not ready"
		default:
			unknown++
			continue
		}
		out.Findings = append(out.Findings, Finding{CheckID: "ND004", Severity: SevError, Kind: KindNode, Object: nodeRef(name),
			Message: fmt.Sprintf("Node %s cannot run or move VMs: %s (virt-handler is missing or not ready).", name, what),
			Impact:  "VMs cannot start or migrate on this node.",
			Fix:     "Read the virt-handler pods in openshift-cnv: the daemon set may be rolling out, the node may be tainted so the pod cannot run, or the pod may be failing.",
			DocURL:  docURL("ND004")})
	}
	if unknown > 0 {
		out.Notices = append(out.Notices, fmt.Sprintf("ND004 (virt-handler) could not tell for %s: the pods of every namespace were not read, so VirtLens cannot see virt-handler there.", plural(unknown, "node", "nodes")))
	}
	return out
}

// optionalKind says whether the objects of a kind can be read. A kind the
// cluster does not serve has no object that could be wrong: that is not a
// problem to report. A kind the user may not list is: it says so.
func optionalKind(s *snapshot.Snapshot, id, check, what string) (readable bool, notice string) {
	switch {
	case s.IsMissing(id):
		return false, ""
	case s.Refused(id):
		return false, fmt.Sprintf("%s was not checked: %s.", check, s.NotListedBecause(id, "your rights do not allow listing "+what))
	}
	return true, ""
}

func checkND005(in Input) (out Output) {
	ok, notice := optionalKind(in.Snap, snapshot.ResNNCEs, "ND005 (node network policy)", "node network configuration enactments")
	if notice != "" {
		out.Notices = append(out.Notices, notice)
	}
	if !ok {
		return out
	}
	for _, e := range in.Snap.Of(snapshot.ResNNCEs) {
		reason := ""
		failing := false
		for _, c := range e.List("status", "conditions") {
			if c.Str("type") == "Failing" && c.Str("status") == "True" {
				failing, reason = true, c.Str("reason")
			}
		}
		if !failing {
			continue
		}
		node, policy := e.Str("metadata", "labels", "nmstate.io/node"), e.Str("metadata", "labels", "nmstate.io/policy")
		if node == "" {
			continue
		}
		why := ""
		if reason != "" {
			why = " (reason: " + reason + ")"
		}
		out.Findings = append(out.Findings, Finding{CheckID: "ND005", Severity: SevWarning, Kind: KindNode, Object: nodeRef(node), Variant: policy,
			Message: fmt.Sprintf("Node %s failed to apply the node network policy %s%s.", node, policy, why),
			Impact:  "The VM networks this policy sets up are missing on this node: NMState rolls the node back to its earlier network settings when an enactment fails.",
			Fix:     "Read the failing enactment's message in the Node network policies table or the console, correct the policy, and let NMState apply it again.",
			DocURL:  docURL("ND005")})
	}
	return out
}

// contentionVMs is how many VMs on one node must wait above the CPU ready
// warning level before the node itself is reported. One VM is VM008's finding.
const contentionVMs = 2

func checkND006(in Input) (out Output) {
	if why := sampleProblem(in.Sample); why != "" {
		out.Notices = append(out.Notices, "ND006 (CPU contention on nodes) was not checked: "+why+".")
		return out
	}
	missing := 0
	on := vmsOnNodes(in.Snap)
	var nodes []string
	for n := range on {
		nodes = append(nodes, n)
	}
	sort.Strings(nodes)
	for _, node := range nodes {
		var busy []vmFacts
		for _, v := range on[node] {
			if !v.up() {
				continue
			}
			if d, _ := v.domain(); isTrue(d.Map("cpu"), "dedicatedCpuPlacement") {
				continue
			}
			pct, ok := in.Sample.VM("m2-cpu-ready", v.ns, v.name)
			switch {
			case !ok:
				missing++
			case pct > readyWarning:
				busy = append(busy, v)
			}
		}
		if len(busy) < contentionVMs {
			continue
		}
		out.Findings = append(out.Findings, Finding{CheckID: "ND006", Severity: SevWarning, Kind: KindNode, Object: nodeRef(node), Related: refs(busy),
			Message: fmt.Sprintf("%s on node %s waited for a host CPU more than 5 %% of the time per vCPU over the last 5 minutes: %s.", plural(len(busy), "VM", "VMs"), node, names(busy)),
			Impact:  "The node's CPUs are oversubscribed for these VMs: their guests are slow while looking idle.",
			Fix:     "Move VMs to other nodes, give some of them fewer vCPUs or dedicated CPUs, or add capacity.",
			DocURL:  docURL("ND006")})
	}
	if missing > 0 {
		out.Notices = append(out.Notices, fmt.Sprintf("ND006 (CPU contention on nodes) could not tell for %s: Prometheus has no CPU ready figure for it.", plural(missing, "running VM", "running VMs")))
	}
	return out
}
