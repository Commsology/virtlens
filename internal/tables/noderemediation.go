package tables

import (
	"strings"

	"github.com/neil1taylor/virtlens/internal/nodefailure"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// nodeRemediationTable is "nodeRemediation" in data-model.md: the checks that decide a node is
// unhealthy and what is done about it, and the workers no check that acts is known to cover.
// It judges configuration (nodefailure.Assess); it does not say that recovery will work.
func nodeRemediationTable() Table {
	return Table{
		ID:    "nodeRemediation",
		Title: "Node failure handling",
		About: "One row per node health check (NodeHealthCheck or MachineHealthCheck), and one row per worker node that no check that acts is known to cover. It shows whether VMs would be recovered when a node fails. It judges configuration, not whether recovery would work.",
		Columns: []Column{
			{Key: "kind", Label: "Kind", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "NodeHealthCheck or MachineHealthCheck: a check that decides a node or machine is unhealthy. Node: a worker that no NodeHealthCheck that acts is known to select; the State says whether it is not covered or not known.",
				Source:  "The kind of the object the row is about: NodeHealthCheck, MachineHealthCheck, or Node for a worker that is not covered or not known to be covered.",
				Unknown: "Never. Every row is about one of those three kinds."},
			{Key: "name", Search: SearchText, Label: "Name", Type: TypeLink, LinkKindColumn: "kind", Default: true, Filter: FilterText, Sort: true,
				Help:    "The check's name, or for a Node row the worker's name.",
				Source:  "The object's metadata.name: the check's name, or the node's name.",
				Unknown: "Never. Every object has a name."},
			{Key: "namespace", Label: "Namespace", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "Only a MachineHealthCheck is in a namespace.",
				Source:  "MachineHealthCheck metadata.namespace.",
				Unknown: "Always for a NodeHealthCheck and for a Node row, which have no namespace."},
			{Key: "state", Label: "State", Type: TypeBadge, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "For a NodeHealthCheck, the phase its operator reports: Enabled and Remediating act; Paused and Disabled start no remediation. Empty when it reports none. A MachineHealthCheck reports no phase. For a Node: Not covered (every kind that could cover it was read and none selects it) or Not known (a kind was refused or never captured, or a MachineHealthCheck exists: its selector is over Machines, which VirtLens does not read). Only a check's phase is read: its minHealthy limit, an active storm (StormActive) and a check that is enabled but throttled are not modelled.",
				Source:  "The `status.phase` of a NodeHealthCheck. A MachineHealthCheck has none. For a Node row it is one of two words that VirtLens sets. Not covered: every kind that could cover the node was read, and no NodeHealthCheck in phase Enabled or Remediating selects it by its labels. Not known: a kind was refused or not captured, a selector cannot be read, a selecting check reports no phase, or a MachineHealthCheck exists, because its selector is over Machines, which VirtLens does not read. A worker that is covered has no row.",
				Unknown: "A dash for a NodeHealthCheck that reports no phase, and for every MachineHealthCheck. A Node row shows the words Not known, never a dash."},
			{Key: "selector", Label: "Selector", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The label selector the check applies. A NodeHealthCheck selects nodes; with no selector it selects every node. A MachineHealthCheck selects Machines.",
				Source:  "spec.selector of the check (matchLabels and matchExpressions), written as text. An empty selector is shown as the words all nodes.",
				Unknown: "For a Node row."},
			{Key: "workers", Label: "Workers selected", Type: TypeInt, Default: true, Filter: FilterRange, Sort: true,
				Help:    "Worker nodes whose labels match a NodeHealthCheck's selector. Empty for a MachineHealthCheck, whose Machines VirtLens does not read.",
				Source:  "Rule: the number of worker nodes whose labels match the NodeHealthCheck's spec.selector. A selector with an operator VirtLens does not know counts as matching none.",
				Unknown: "For a MachineHealthCheck, whose selector is over Machines that VirtLens does not read, and for a Node row. A NodeHealthCheck that selects no worker shows 0."},
			{Key: "workerNames", Label: "Workers", Type: TypeString, Filter: FilterText, Sort: true, Help: "The workers counted in Workers selected.",
				Source:  "The names of the workers counted in Workers selected, joined with commas.",
				Unknown: "For a MachineHealthCheck and a Node row, and for a NodeHealthCheck that selects no worker."},
			{Key: "vms", Label: "VMs running", Type: TypeInt, Default: true, Filter: FilterRange, Sort: true,
				Help:    "VMs running now on the workers selected, or on the worker. Empty when the VMs or their instances could not be read.",
				Source:  "Rule: the number of VMs whose VirtualMachineInstance status.nodeName is one of the selected workers; for a Node row, the number on that worker.",
				Unknown: "When the VirtualMachines or the VirtualMachineInstances were not read in full (not served, refused, or not captured in the bundle), and for a MachineHealthCheck."},
			{Key: "unhealthy", Label: "Unhealthy when", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The node conditions and how long each must last before the node is called unhealthy, as the check says them.",
				Source:  "The check's spec.unhealthyConditions, each as type=status for duration (a MachineHealthCheck uses its timeout).",
				Unknown: "When the check lists no unhealthy conditions, and for a Node row."},
			{Key: "threshold", Label: "Threshold", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "min healthy: remediation is allowed only while at least that many selected nodes are healthy. max unhealthy: only while no more than that many are not. Empty when the check sets neither.",
				Source:  "The check's spec.minHealthy and spec.maxUnhealthy, each shown as min healthy or max unhealthy with its value.",
				Unknown: "When the check sets neither, and for a Node row."},
			{Key: "remediator", Label: "Remediator", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "The kind of template the check creates its remediation from (SelfNodeRemediationTemplate, FenceAgentsRemediationTemplate, or another provider's). An escalating check lists them in the order it tries them.",
				Source:  "The kind of spec.remediationTemplate. For a check with spec.escalatingRemediations, the kind of each step's remediationTemplate, in the order of the steps, joined with the words then.",
				Unknown: "When the check names no template, and for a Node row."},
			{Key: "observed", Label: "Nodes observed", Type: TypeInt, Filter: FilterRange, Sort: true, Help: "From the check's status.",
				Source:  "NodeHealthCheck status.observedNodes.",
				Unknown: "When the check's status has no observedNodes, and always for a MachineHealthCheck and a Node row."},
			{Key: "healthy", Label: "Nodes healthy", Type: TypeInt, Filter: FilterRange, Sort: true, Help: "From the check's status.",
				Source:  "NodeHealthCheck status.healthyNodes.",
				Unknown: "When the check's status has no healthyNodes, and always for a MachineHealthCheck and a Node row."},
			{Key: "remediating", Label: "Remediating now", Type: TypeInt, Filter: FilterRange, Sort: true,
				Help:    "Nodes the check is remediating at this moment (its status lists a remediation for them).",
				Source:  "Rule: the number of entries of the NodeHealthCheck's status.unhealthyNodes that list at least one remediation.",
				Unknown: "For a MachineHealthCheck and a Node row."},
			{Key: "reason", Label: "Reason", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "For a check that is not acting, what its operator says. For a Node, why it is not covered or not known.",
				Source:  "For a NodeHealthCheck that is not Enabled or Remediating, the message of its Disabled condition when that is true, otherwise status.reason. For a Node row, a sentence VirtLens writes from the coverage rule in State, naming what was or was not selected or read.",
				Unknown: "For a check that is acting, for a MachineHealthCheck, and when the operator gives no reason."},
		},
		Rows: nodeRemediationRows,
		Note: nodeRemediationNote,
	}
}

func optInt(n *int64) Cell {
	if n == nil {
		return nil
	}
	return *n
}

func nodeRemediationRows(s *snapshot.Snapshot) []Row {
	if s == nil {
		return nil
	}
	a := nodefailure.Assess(s)
	var rows []Row
	for _, c := range a.Checks {
		cells := map[string]Cell{
			"kind": c.Kind, "name": c.Name, "namespace": nilIfEmpty(c.Namespace), "state": nilIfEmpty(c.State),
			"selector": nilIfEmpty(c.Selector), "workers": nil, "workerNames": nil, "vms": nil,
			"unhealthy": nilIfEmpty(c.Unhealthy), "threshold": nilIfEmpty(c.Threshold), "remediator": nilIfEmpty(c.Remediator),
			"observed": optInt(c.Observed), "healthy": optInt(c.Healthy), "remediating": nil, "reason": nilIfEmpty(c.Why),
		}
		id := c.Kind + "/" + c.Name
		if c.Kind == nodefailure.KindNHC {
			cells["workers"], cells["remediating"] = int64(len(c.Workers)), int64(c.Remediating)
			cells["workerNames"] = nilIfEmpty(strings.Join(c.Workers, ", "))
			if c.VMs >= 0 {
				cells["vms"] = int64(c.VMs)
			}
		} else {
			id = c.Kind + "/" + c.Namespace + "/" + c.Name
		}
		rows = append(rows, Row{ID: id, Cells: cells})
	}
	for _, w := range a.Workers {
		if w.Coverage == nodefailure.Covered {
			continue
		}
		state := "Not covered"
		if w.Coverage == nodefailure.NotKnown {
			state = "Not known"
		}
		cells := map[string]Cell{
			"kind": "Node", "name": w.Name, "namespace": nil, "state": state, "selector": nil, "workers": nil, "workerNames": nil, "vms": nil,
			"unhealthy": nil, "threshold": nil, "remediator": nil, "observed": nil, "healthy": nil, "remediating": nil, "reason": nilIfEmpty(w.Reason),
		}
		if a.VMsKnown {
			cells["vms"] = int64(len(w.VMs))
		}
		rows = append(rows, Row{ID: "Node/" + w.Name, Cells: cells})
	}
	return rows
}

// nodeRemediationNote says what the table could not read, so that an empty table is not taken for a
// cluster with nothing to cover.
func nodeRemediationNote(s *snapshot.Snapshot) string {
	a := nodefailure.Assess(s)
	var notes []string
	switch a.NodeHealthChecks {
	case nodefailure.NotServed:
		notes = append(notes, "NodeHealthCheck is not served by this cluster (the Node Health Check operator's API is not installed), so no check is listed.")
	case nodefailure.Refused:
		notes = append(notes, s.NotListedBecause(snapshot.ResNodeHealthChecks, "Your rights do not allow listing NodeHealthChecks")+", so no check is shown and no worker is known to be covered. "+noticeAt(s, snapshot.ResNodeHealthChecks))
	case nodefailure.Unread:
		notes = append(notes, "This bundle was captured before VirtLens read NodeHealthChecks, so no check is shown and no worker is known to be covered.")
	}
	switch a.MachineHealthChecks {
	case nodefailure.Refused:
		notes = append(notes, s.NotListedBecause(snapshot.ResMachineHealthChecks, "Your rights do not allow listing MachineHealthChecks")+", so none is shown. "+noticeAt(s, snapshot.ResMachineHealthChecks))
	case nodefailure.Unread:
		notes = append(notes, "This bundle was captured before VirtLens read MachineHealthChecks, so none is shown.")
	}
	return strings.Join(notes, " ")
}
