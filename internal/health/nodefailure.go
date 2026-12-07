package health

import (
	"fmt"
	"sort"
	"strings"

	"github.com/neil1taylor/virtlens/internal/nodefailure"
	"github.com/neil1taylor/virtlens/internal/notknown"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// The node failure checks judge configuration: whether the cluster is set up so that a VM on a failed
// node can be started elsewhere. None of them says that recovery will work, and none claims there is no
// remediation: they say what VirtLens looked for and did not find.

func init() {
	register(Check{
		ID: "NR001", Title: "Workers with VMs that no node health check covers", Kind: KindNode,
		Needs:      []string{snapshot.ResNodes, snapshot.ResVMs, snapshot.ResVMIs},
		Run:        checkNR001,
		What:       "Reads the node failure configuration only. For each worker that runs at least one VM, it checks whether a NodeHealthCheck or MachineHealthCheck selects the worker, and raises a warning (variant uncovered) when none does. It also raises a warning (variants disabled and paused) for each NodeHealthCheck that is Disabled or Paused. It raises a warning (variant operator) for each Node Health Check, Self Node Remediation or Fence Agents Remediation operator whose ClusterServiceVersion is Degraded. The check cannot tell that a remediation will work.",
		Severities: []Severity{SevWarning},
		Unknown:    "A worker whose coverage cannot be told is counted as not known. The result carries a notice with the count and the reasons, and each finding says how many more workers could not be checked. If you may not read the Operators table, the operator part does not run and the result says so. A tool that VirtLens does not read may handle node failure instead. If the cluster does not serve nodes, VMs or VM instances, the check does not run and the result says so.",
		Fix:        "Create a NodeHealthCheck whose selector matches the worker and whose remediationTemplate names a Self Node Remediation or Fence Agents Remediation template. For a disabled or paused check, read its conditions. For a degraded operator, read its ClusterServiceVersion and its pods.",
	})
	register(Check{
		ID: "NR002", Title: "VMs whose run strategy does not restart them elsewhere", Kind: KindVM,
		Needs:      []string{snapshot.ResVMs, snapshot.ResVMIs},
		Run:        checkNR002,
		What:       "Looks at each VM whose instance is in phase Running and reads its run strategy (spec.runStrategy, else spec.running, else status.runStrategy). It raises one finding per strategy (variants Manual and Once), each for a set of VMs. The strategies Always, RerunOnFailure and Halted are not reported. The finding rests on KubeVirt's documentation of these run strategies.",
		Severities: []Severity{SevInfo},
		Unknown:    "A running VM that sets no run strategy, or one VirtLens does not know, is counted as not known. The result carries a notice with the count, and each finding says how many more VMs could not be checked.",
		Fix:        "To make the VM come back by itself, set runStrategy to Always, or to RerunOnFailure to restart it only after a crash or a node failure.",
	})
	register(Check{
		ID: "NR003", Title: "VMs with a disk that exists on one node only", Kind: KindVM,
		Needs:      []string{snapshot.ResVMs, snapshot.ResVMIs, snapshot.ResStorageClasses},
		Run:        checkNR003,
		What:       "Reads the Disks table. For each running VM it looks for a disk that exists on one node only: a host disk, or a claim on a storage class whose provisioner is kubevirt.io.hostpath-provisioner or topolvm.io. A claim on a class with no provisioner (kubernetes.io/no-provisioner) is listed apart as one that may exist on one node only. It raises one finding (variant local) for the set of VMs. VMs with ReadWriteOnce Ceph block volumes are not a finding, only a notice.",
		Severities: []Severity{SevWarning},
		Unknown:    "A disk whose storage class is not known or was not read is counted as not known, and a Ceph block claim with no access modes also. The result carries a notice with the count, and the finding says how many more disks could not be checked. A second notice names the VMs that use ReadWriteOnce Ceph block volumes, because VirtLens does not read the fencing setup. If you may not read the Disks table, the check does not run and the result says so.",
		Fix:        "Put the disks on storage that every node can reach (a replicated class such as ODF), or keep backups (see BK001) and plan the restore.",
	})
}

func vmRefs(l []nodefailure.VMRef) []ObjectRef {
	out := make([]ObjectRef, len(l))
	for i, v := range l {
		out[i] = ObjectRef{Kind: kindVM, Namespace: v.Namespace, Name: v.Name}
	}
	return out
}

func refNames(l []nodefailure.VMRef) string {
	var parts []string
	for _, v := range l {
		parts = append(parts, v.Namespace+"/"+v.Name)
	}
	if len(parts) > 5 {
		return strings.Join(parts[:5], ", ") + fmt.Sprintf(" and %d more", len(parts)-5)
	}
	if len(parts) > 1 {
		return strings.Join(parts[:len(parts)-1], ", ") + " and " + parts[len(parts)-1]
	}
	return strings.Join(parts, "")
}

// remediationOperators are the operators of the Operators table whose health NR001 judges: the ones
// that act when a node fails. Node Maintenance acts on a drain, not on a failure.
var remediationOperators = map[string]bool{"Node Health Check": true, "Self Node Remediation": true, "Fence Agents Remediation": true}

// selected says which workers a check selects, at most five of them.
func selected(workers []string) string {
	switch {
	case len(workers) == 0:
		return "no worker"
	case len(workers) > 5:
		return fmt.Sprintf("%d workers (%s and %d more)", len(workers), strings.Join(workers[:5], ", "), len(workers)-5)
	}
	return plural(len(workers), "worker", "workers") + " (" + strings.Join(workers, ", ") + ")"
}

const nr001Caveat = "VirtLens checks the configuration only: it cannot tell that a remediation will work, for example that a watchdog or fence agent can reach the machine or that the node's volumes can be released. It reads a check's phase only: its minHealthy limit, an active storm (StormActive) and a check that is enabled but throttled are not modelled."

func checkNR001(in Input) (out Output) {
	a := nodefailure.Assess(in.Snap)
	reasons := map[string]bool{}
	unknown := 0
	byName := map[string][]nodefailure.VMRef{}
	for _, w := range a.Workers {
		byName[w.Name] = w.VMs
		if len(w.VMs) == 0 {
			continue // a worker that runs nothing now has nothing to lose
		}
		switch w.Coverage {
		case nodefailure.NotKnown:
			unknown++
			reasons[w.Reason] = true
		case nodefailure.NotCovered:
			out.Findings = append(out.Findings, Finding{CheckID: "NR001", Variant: "uncovered", Severity: SevWarning, Kind: KindNode, Object: nodeRef(w.Name), Related: vmRefs(w.VMs),
				Message: fmt.Sprintf("Worker %s runs %s (%s) and is not covered by a node health check: %s VirtLens reads only NodeHealthChecks and MachineHealthChecks; a tool it does not read may do this instead.", w.Name, plural(len(w.VMs), "VM", "VMs"), refNames(w.VMs), w.Reason),
				Impact:  "VirtLens found nothing configured that would remove this worker's VMs from it if the worker failed. A VM with runStrategy Always is restarted on another node only after the failed node is remediated or its Node object is deleted.",
				Fix:     "Create a NodeHealthCheck whose selector matches this worker and whose remediationTemplate names a Self Node Remediation or Fence Agents Remediation template. If the cluster does not serve NodeHealthCheck, install the Node Health Check operator and a remediation operator from the software catalog first. " + nr001Caveat,
				DocURL:  docURL("NR001")})
		}
	}
	alsoOn(&out, 0, unknown, notknown.Noun{One: "worker that runs VMs", Many: "workers that run VMs"})
	for _, c := range a.Checks {
		if c.Kind != nodefailure.KindNHC || (c.State != "Disabled" && c.State != "Paused") {
			continue
		}
		var on []nodefailure.VMRef
		for _, w := range c.Workers {
			on = append(on, byName[w]...)
		}
		why := c.Why
		if why == "" {
			why = "its operator gives no reason"
		}
		out.Findings = append(out.Findings, Finding{CheckID: "NR001", Variant: strings.ToLower(c.State), Severity: SevWarning, Kind: KindNode, Object: ObjectRef{Kind: "NodeHealthCheck", Name: c.Name}, Related: vmRefs(on),
			Message: fmt.Sprintf("NodeHealthCheck %s is %s: %s. It selects %s.", c.Name, strings.ToLower(c.State), why, selected(c.Workers)),
			Impact:  "A check that is disabled or paused starts no remediation, so what it selects is as exposed as if it did not exist.",
			Fix:     "Read the check's conditions (oc get nodehealthcheck " + c.Name + " -o yaml). The operator disables a check whose remediation template is missing or invalid, or that a MachineHealthCheck conflicts with, and pauses it while a pause request is set. " + nr001Caveat,
			DocURL:  docURL("NR001")})
	}
	if unknown > 0 {
		var why []string
		for r := range reasons {
			why = append(why, r)
		}
		sort.Strings(why)
		out.Notices = append(out.Notices, fmt.Sprintf("NR001 (node failure handling) could not tell for %s: %s", plural(unknown, "worker that runs VMs", "workers that run VMs"), strings.Join(why, " ")))
	}

	rows, ok, notice := rowsOf(in, "operators", "NR001 (node failure operators)")
	if notice != "" {
		out.Notices = append(out.Notices, notice)
	}
	if !ok {
		return out
	}
	for _, r := range rows {
		op := cellStr(r, "operator")
		if cellStr(r, "kind") != "ClusterServiceVersion" || !remediationOperators[op] || cellStr(r, "status") != "Degraded" {
			continue
		}
		name := cellStr(r, "name")
		msg := fmt.Sprintf("The %s operator (%s) is degraded.", op, name)
		if m := cellStr(r, "message"); m != "" {
			msg += " It says: " + m
		}
		out.Findings = append(out.Findings, Finding{CheckID: "NR001", Variant: "operator", Severity: SevWarning, Kind: KindPlatform, Object: ObjectRef{Kind: "ClusterServiceVersion", Namespace: cellStr(r, "namespace"), Name: name},
			Message: msg,
			Impact:  "A node health check can only act through its operators; a degraded one may start no remediation when a node fails.",
			Fix:     "Read the operator's ClusterServiceVersion and its pods in its namespace; the Operators table shows the same status. " + nr001Caveat,
			DocURL:  docURL("NR001")})
	}
	return out
}

// runStrategyOf is the strategy that decides what happens to a VM when its instance goes away: the
// spec's run strategy, else the old running flag (true is Always, false Halted), else the last
// strategy the VM recorded. known is false when none of them says.
func runStrategyOf(vm snapshot.Object) (strategy string, known bool) {
	if s := vm.Str("spec", "runStrategy"); s != "" {
		return s, true
	}
	if running, ok := vm.Map("spec")["running"].(bool); ok {
		if running {
			return "Always", true
		}
		return "Halted", true
	}
	if s := vm.Str("status", "runStrategy"); s != "" {
		return s, true
	}
	return "", false
}

func checkNR002(in Input) (out Output) {
	byStrategy := map[string][]vmFacts{}
	unknown := 0
	for _, v := range vmsOf(in.Snap) {
		if !v.up() {
			continue // no instance, or one that is not in phase Running: nothing is running to lose
		}
		s, known := runStrategyOf(v.vm)
		switch {
		case !known:
			unknown++
		case s == "Always", s == "RerunOnFailure", s == "Halted":
			// Always and RerunOnFailure restart on node failure (KubeVirt's run strategies page); a
			// running VM whose strategy is Halted is being stopped.
		case s == "Manual", s == "Once":
			byStrategy[s] = append(byStrategy[s], v)
		default:
			unknown++
		}
	}
	for _, s := range []string{"Manual", "Once"} {
		vms := byStrategy[s]
		if len(vms) == 0 {
			continue
		}
		what := "leaves starting them to a person"
		if s == "Once" {
			what = "runs them once and never again, whether they ended cleanly or failed"
		}
		// KubeVirt's run strategies page says what each does; the lab chapter tested a node failure for
		// Always only, so this is the documentation's statement, not something seen on a cluster.
		out.Findings = append(out.Findings, Finding{CheckID: "NR002", Variant: s, Severity: SevInfo, Kind: KindVM, Object: ObjectRef{Kind: "VirtualMachines"}, Related: refs(vms),
			Message: fmt.Sprintf("%s run strategy %s: %s. KubeVirt's documentation says the strategy %s, so after a node failure they are not expected to be restarted on another node (the documentation's statement, not seen on a cluster).", plural(len(vms), "running VM has", "running VMs have"), s, names(vms), what),
			Impact:  "These VMs stay down after a node failure until someone starts them by hand. That is the VM's own setting, and right for a VM that must never restart by itself.",
			Fix:     "If the VM should come back by itself, set runStrategy to Always, or to RerunOnFailure to restart it only after a crash or a node failure.",
			DocURL:  docURL("NR002")})
	}
	alsoOn(&out, 0, unknown, runningVMNoun)
	if unknown > 0 {
		out.Notices = append(out.Notices, fmt.Sprintf("NR002 (run strategy) could not tell for %s: they set no run strategy, or one VirtLens does not know.", plural(unknown, "running VM", "running VMs")))
	}
	return out
}

// nodeLocalProvisioners are the provisioners whose volumes exist on one node only: the KubeVirt hostpath
// provisioner and the LVM Storage operator (TopoLVM). A class with no provisioner (kubernetes.io/no-provisioner)
// holds local volumes, which Kubernetes requires a node affinity for, and also static volumes of NFS or iSCSI
// that every node can reach; it is judged apart, as "may exist only on one node".
var nodeLocalProvisioners = map[string]bool{"kubevirt.io.hostpath-provisioner": true, "topolvm.io": true}

func checkNR003(in Input) (out Output) {
	rows, ok, notice := rowsOf(in, "disks", "NR003 (disks)")
	if notice != "" {
		out.Notices = append(out.Notices, notice)
	}
	if !ok {
		return out
	}
	prov := map[string]string{}
	for _, c := range in.Snap.Of(snapshot.ResStorageClasses) {
		prov[c.Str("metadata", "name")] = c.Str("provisioner")
	}
	// A class with no provisioner holds volumes made by hand or by the Local Storage operator, which are on one
	// node, and static volumes of NFS or iSCSI, which every node can reach: VirtLens does not read which. The
	// other provisioners and a host disk are on one node.
	type local struct {
		ref       ObjectRef
		sure, may []string
	}
	byVM := map[string]*local{}
	var order []string
	unknown, rwoCeph := 0, map[string]bool{}
	add := func(r map[string]any, what string, maybe bool) {
		key := cellStr(r, "namespace") + "/" + cellStr(r, "vm")
		if byVM[key] == nil {
			byVM[key] = &local{ref: ObjectRef{Kind: kindVM, Namespace: cellStr(r, "namespace"), Name: cellStr(r, "vm")}}
			order = append(order, key)
		}
		if maybe {
			byVM[key].may = append(byVM[key].may, what)
		} else {
			byVM[key].sure = append(byVM[key].sure, what)
		}
	}
	for _, r := range rows {
		if cellStr(r, "node") == "" {
			continue // the VM is not running, so it has no node to lose
		}
		switch {
		case strings.Contains(cellStr(r, "volumeType"), "hostDisk"):
			add(r, "a host disk", false)
		case cellStr(r, "pvc") == "":
			// containerDisk, emptyDisk, cloud-init: nothing that outlives the VM's restart
		case cellStr(r, "storageClass") == "":
			unknown++
		default:
			p, known := prov[cellStr(r, "storageClass")]
			switch {
			case !known || p == "":
				unknown++
			case p == "kubernetes.io/no-provisioner":
				add(r, "class "+cellStr(r, "storageClass"), true)
			case nodeLocalProvisioners[p]:
				add(r, "class "+cellStr(r, "storageClass"), false)
			case strings.HasSuffix(p, ".rbd.csi.ceph.com"):
				// A claim that grants ReadWriteMany can be attached on two nodes. One that grants only
				// ReadWriteOnce or ReadWriteOncePod cannot, and moves only once its node is fenced.
				modes := cellStr(r, "accessModes")
				switch {
				case modes == "":
					unknown++
				case strings.Contains(modes, "ReadWriteOnce") && !strings.Contains(modes, "ReadWriteMany"):
					rwoCeph[cellStr(r, "namespace")+"/"+cellStr(r, "vm")] = true
				}
			}
		}
	}
	if len(order) > 0 {
		sort.Strings(order)
		var rel []ObjectRef
		var sure, may []string
		for _, k := range order {
			rel = append(rel, byVM[k].ref)
			if len(byVM[k].sure) > 0 {
				sure = append(sure, fmt.Sprintf("%s (%s)", k, strings.Join(byVM[k].sure, ", ")))
			}
			if len(byVM[k].may) > 0 {
				may = append(may, fmt.Sprintf("%s (%s)", k, strings.Join(byVM[k].may, ", ")))
			}
		}
		var parts []string
		if len(sure) > 0 {
			parts = append(parts, fmt.Sprintf("%s a disk on storage that exists only on one node: %s.", plural(len(sure), "running VM has", "running VMs have"), strings.Join(sure, "; ")))
		}
		if len(may) > 0 {
			parts = append(parts, fmt.Sprintf("%s a disk on a class with no provisioner, whose volumes may exist only on one node (they are also what static NFS or iSCSI volumes use, which every node can reach): %s.", plural(len(may), "running VM has", "running VMs have"), strings.Join(may, "; ")))
		}
		out.Findings = append(out.Findings, Finding{CheckID: "NR003", Variant: "local", Severity: SevWarning, Kind: KindVM, Object: ObjectRef{Kind: "VirtualMachines"}, Related: rel,
			Message: strings.Join(parts, " ") + " If that node fails the VM cannot start on another node, because its disk is on the failed one." + notknown.Also(unknown, notknown.Noun{One: "disk of a running VM", Many: "disks of running VMs"}),
			Impact:  "The VM stays down until its node returns, or its data is restored from a backup or snapshot kept elsewhere. Remediation cannot move a disk that is on the failed node.",
			Fix:     "Put the disks on storage every node can reach (a replicated class such as ODF), or keep backups (see BK001) and plan the restore.",
			DocURL:  docURL("NR003")})
	}
	if unknown > 0 {
		out.Notices = append(out.Notices, fmt.Sprintf("NR003 (disks) could not tell for %s: the storage class of the claim is not known or was not read.", plural(unknown, "disk of a running VM", "disks of running VMs")))
	}
	if len(rwoCeph) > 0 {
		out.Notices = append(out.Notices, fmt.Sprintf("NR003 (disks) could not tell whether %s can start on another node after a node failure: they use ReadWriteOnce Ceph block volumes, which another node can attach only after the failed node is fenced (Ceph network fencing is not on by default), and VirtLens does not read the fencing setup.", plural(len(rwoCeph), "running VM", "running VMs")))
	}
	return out
}
