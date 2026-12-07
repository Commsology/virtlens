package health

import (
	"fmt"
	"sort"
	"strings"

	"github.com/neil1taylor/virtlens/internal/netpolcover"
	"github.com/neil1taylor/virtlens/internal/notknown"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func init() {
	register(Check{
		ID: "NW001", Title: "VM interface with no network policy VirtLens can see", Kind: KindVM,
		Needs:      []string{snapshot.ResVMs},
		Run:        checkNW001,
		What:       "Reads the network policy coverage table, which matches each VM interface against the NetworkPolicy and MultiNetworkPolicy objects VirtLens can read. It has three variants, each one finding for a set of VMs. Variant none (warning): the VM has an interface that no policy VirtLens can see selects. Variant not-enforceable (information): the interface is on a secondary network, where a NetworkPolicy does not apply and MultiNetworkPolicy is switched off. Variant one-direction (information): a policy selects the interface for ingress or egress but not for the other direction. The check never says an interface is open: a firewall or security group that VirtLens does not read may restrict it.",
		Severities: []Severity{SevWarning, SevInfo},
		Unknown:    "An interface whose coverage cannot be told is counted as not known. The result carries a notice with the count and the reasons, and each finding says how many more interfaces could not be checked. If you may not read the table, the check does not run and the result says so. A policy's rules are not read, so a direction that a policy selects may still allow everything.",
		Fix:        "Add a NetworkPolicy (a default deny for the namespace, then rules for what each VM needs). For a secondary network, add a MultiNetworkPolicy that names the network. Or confirm that a firewall or security group outside VirtLens's view restricts the traffic. For the not-enforceable variant, restrict the network outside the cluster, move the VM to a primary user-defined network, or switch MultiNetworkPolicy on and add policies.",
	})
}

// interfaceNoun and runningVMNoun are the nouns a finding uses to say how many more could not be checked.
var (
	interfaceNoun = notknown.Noun{One: "VM interface", Many: "VM interfaces"}
	runningVMNoun = notknown.Noun{One: "running VM", Many: "running VMs"}
	vmNoun        = notknown.Noun{One: "VM", Many: "VMs"}
)

// alsoOn ends the message of each finding made since index from with how many more could not be checked.
func alsoOn(out *Output, from, unknown int, thing notknown.Noun) {
	for i := from; i < len(out.Findings); i++ {
		out.Findings[i].Message += notknown.Also(unknown, thing)
	}
}

// checkNW001 judges by the netPolicies table, so the Health view and the Network policy coverage
// report give one answer. It never says an interface is open or unprotected: VirtLens reads two kinds
// of policy, and a firewall or security group it does not read may restrict the interface.
func checkNW001(in Input) (out Output) {
	rows, ok, notice := rowsOf(in, "netPolicies", "NW001 (VM interface with no network policy VirtLens can see)")
	if notice != "" {
		out.Notices = append(out.Notices, notice)
	}
	if !ok {
		return out
	}
	byVM := func(vms map[string]ObjectRef) ([]ObjectRef, string) {
		var refs []ObjectRef
		var labels []string
		for _, r := range vms {
			refs = append(refs, r)
		}
		sort.Slice(refs, func(i, j int) bool {
			return refs[i].Namespace+"/"+refs[i].Name < refs[j].Namespace+"/"+refs[j].Name
		})
		for _, r := range refs {
			labels = append(labels, r.Namespace+"/"+r.Name)
		}
		return refs, listOf(labels)
	}
	none, notEnforceable := map[string]ObjectRef{}, map[string]ObjectRef{}
	oneDirection, missingDirs := map[string]ObjectRef{}, map[string]map[string]bool{}
	unknown := 0
	reasons := map[string]bool{}
	for _, r := range rows {
		ref := ObjectRef{Kind: kindVM, Namespace: cellStr(r, "namespace"), Name: cellStr(r, "vm")}
		key := ref.Namespace + "/" + ref.Name
		switch cellStr(r, "coverage") {
		case netpolcover.CoverNone:
			none[key] = ref
		case netpolcover.CoverNotEnforceable:
			notEnforceable[key] = ref
		case netpolcover.CoverSelected:
			// A policy that selects only one direction says nothing of the other: it is named, not hidden.
			for _, d := range []string{"ingress", "egress"} {
				if cellStr(r, d) == netpolcover.DirNone {
					oneDirection[key] = ref
					if missingDirs[key] == nil {
						missingDirs[key] = map[string]bool{}
					}
					missingDirs[key][d] = true
				}
			}
		case netpolcover.CoverUnknown:
			unknown++
			reasons[cellStr(r, "reason")] = true
		}
	}
	if len(none) > 0 {
		refs, labels := byVM(none)
		out.Findings = append(out.Findings, Finding{CheckID: "NW001", Variant: "none", Severity: SevWarning, Kind: KindVM, Object: ObjectRef{Kind: "VirtualMachines"}, Related: refs,
			Message: fmt.Sprintf("%s an interface that no network policy VirtLens can see selects: %s. %s", plural(len(refs), "VM has", "VMs have"), labels, netpolcover.Tools) + notknown.Also(unknown, interfaceNoun),
			Impact:  "If nothing VirtLens does not read restricts them, any pod or VM that can reach these networks can reach these VMs, and they can reach it.",
			Fix:     "Add a NetworkPolicy (a default deny for the namespace, then rules for what each VM needs); for a secondary network, a MultiNetworkPolicy that names the network. Or confirm that a firewall or security group outside VirtLens's view restricts them.",
			DocURL:  docURL("NW001")})
	}
	if len(notEnforceable) > 0 {
		refs, labels := byVM(notEnforceable)
		out.Findings = append(out.Findings, Finding{CheckID: "NW001", Variant: "not-enforceable", Severity: SevInfo, Kind: KindVM, Object: ObjectRef{Kind: "VirtualMachines"}, Related: refs,
			Message: fmt.Sprintf("%s an interface on a secondary network, where a NetworkPolicy does not apply and MultiNetworkPolicy is switched off: %s. A policy cannot be enforced there, so none VirtLens can see applies to that traffic. A firewall or security group VirtLens does not read may restrict it.", plural(len(refs), "VM has", "VMs have"), labels) + notknown.Also(unknown, interfaceNoun),
			Impact:  "Traffic on these networks is selected by no policy that VirtLens can see.",
			Fix:     "Restrict the network outside the cluster (a security group or firewall on the VLAN), move the VM to a primary user-defined network, or switch MultiNetworkPolicy on and add policies (switching it on restarts the network plug-in on every node).",
			DocURL:  docURL("NW001")})
	}
	if len(oneDirection) > 0 {
		refs, _ := byVM(oneDirection)
		var labels []string
		for _, r := range refs {
			key := r.Namespace + "/" + r.Name
			var dirs []string
			for _, d := range []string{"ingress", "egress"} {
				if missingDirs[key][d] {
					dirs = append(dirs, d)
				}
			}
			labels = append(labels, fmt.Sprintf("%s (%s)", key, strings.Join(dirs, ", ")))
		}
		out.Findings = append(out.Findings, Finding{CheckID: "NW001", Variant: "one-direction", Severity: SevInfo, Kind: KindVM, Object: ObjectRef{Kind: "VirtualMachines"}, Related: refs,
			Message: fmt.Sprintf("%s an interface where no policy VirtLens can see selects the direction in brackets: %s. A policy's rules are not read, so a direction a policy does select may still allow everything.", plural(len(refs), "VM has", "VMs have"), listOf(labels)) + notknown.Also(unknown, interfaceNoun),
			Impact:  "A policy that names one direction says nothing of the other; if nothing VirtLens does not read restricts it, traffic that way is not limited.",
			Fix:     "Add a policy that names the other direction (a deny-all with no rules for it, then rules for what the VM needs), or confirm that a firewall or security group VirtLens does not read restricts it.",
			DocURL:  docURL("NW001")})
	}
	if unknown > 0 {
		// Every secondary interface's reason ends with the same sentence; it is said once, at the end.
		var why []string
		secondary := false
		for r := range reasons {
			if strings.Contains(r, netpolcover.SecondaryNote) {
				secondary = true
				r = strings.TrimSpace(strings.ReplaceAll(r, netpolcover.SecondaryNote, ""))
			}
			if r != "" {
				why = append(why, r)
			}
		}
		sort.Strings(why)
		if secondary {
			why = append(why, netpolcover.SecondaryNote)
		}
		out.Notices = append(out.Notices, fmt.Sprintf("NW001 (VM interface with no network policy VirtLens can see) could not tell for %s: %s", plural(unknown, "VM interface", "VM interfaces"), strings.Join(why, " ")))
	}
	return out
}

// listOf is "a, b and c", at most five of them, then "and N more".
func listOf(l []string) string {
	if len(l) > 5 {
		return strings.Join(l[:5], ", ") + fmt.Sprintf(" and %d more", len(l)-5)
	}
	if len(l) > 1 {
		return strings.Join(l[:len(l)-1], ", ") + " and " + l[len(l)-1]
	}
	return strings.Join(l, "")
}
