package snapshot

// Kind ids of the objects that say how the cluster recovers VMs when a node fails: the Node
// Health Check operator's checks, the OpenShift Machine API's health checks, the templates
// that name the remediator a check uses, and the Node Maintenance operator's requests. The
// node failure table and the checks NR001 to NR003 read them; the Operators table lists the
// four operators by them.
const (
	ResNodeHealthChecks    = "nodehealthchecks.remediation.medik8s.io"
	ResMachineHealthChecks = "machinehealthchecks.machine.openshift.io"
	ResSNRTemplates        = "selfnoderemediationtemplates.self-node-remediation.medik8s.io"
	ResFARTemplates        = "fenceagentsremediationtemplates.fence-agents-remediation.medik8s.io"
	ResNodeMaintenances    = "nodemaintenances.nodemaintenance.medik8s.io"
)

// Group, version and scope are cited from the operators' API types (medik8s/node-healthcheck-operator
// api/v1alpha1 at v0.11.0 and main, medik8s/self-node-remediation api/v1alpha1, medik8s/fence-agents-remediation
// api/v1alpha1, medik8s/node-maintenance-operator api/v1beta1, openshift/api machine/v1beta1), not seen on a
// cluster. Like every registered kind each is part of the full-read check: a user who may not list one reads
// a snapshot of their own, and what needs it says so.
func init() {
	Register(Kind{Group: "remediation.medik8s.io", Version: "v1alpha1", Resource: "nodehealthchecks", Project: projectNodeHealthCheck})
	Register(Kind{Group: "machine.openshift.io", Version: "v1beta1", Resource: "machinehealthchecks", Namespaced: true, Project: projectMachineHealthCheck})
	Register(Kind{Group: "self-node-remediation.medik8s.io", Version: "v1alpha1", Resource: "selfnoderemediationtemplates", Namespaced: true, Project: projectSNRTemplate})
	Register(Kind{Group: "fence-agents-remediation.medik8s.io", Version: "v1alpha1", Resource: "fenceagentsremediationtemplates", Namespaced: true, Project: projectFARTemplate})
	Register(Kind{Group: "nodemaintenance.medik8s.io", Version: "v1beta1", Resource: "nodemaintenances", Project: projectNodeMaintenance})
}

// keepTemplateRef keeps the kind, name and namespace of a reference to a remediation template.
// The API version, uid and resource version say nothing a check reads.
func keepTemplateRef(out map[string]any, o Object, path ...string) {
	for _, k := range []string{"kind", "name", "namespace"} {
		keep(out, o, append(append([]string{}, path...), k)...)
	}
}

func keepConditions(out map[string]any, o Object) {
	if c := conditionList(o.List("status", "conditions"), "type", "status", "reason", "message"); c != nil {
		keep(out, Object{"status": map[string]any{"conditions": c}}, "status", "conditions")
	}
}

// projectNodeHealthCheck keeps which nodes a check selects, when it treats one as unhealthy, how
// many may be remediated at once, which remediator it uses, and what the operator says about it:
// its phase, why, its conditions and the nodes it is remediating. It drops the free text of the
// pause requests and every operator-internal field.
func projectNodeHealthCheck(o Object) Object {
	out := map[string]any{}
	keepMeta(out, o, "name", "creationTimestamp")
	keep(out, o, "spec", "selector", "matchLabels")
	keep(out, o, "spec", "selector", "matchExpressions")
	keep(out, o, "spec", "minHealthy")
	keep(out, o, "spec", "maxUnhealthy")
	var conds []any
	for _, c := range o.List("spec", "unhealthyConditions") {
		kept := map[string]any{}
		keepKeys(kept, c, "type", "status", "duration")
		conds = append(conds, kept)
	}
	if conds != nil {
		keep(out, Object{"spec": map[string]any{"unhealthyConditions": conds}}, "spec", "unhealthyConditions")
	}
	keepTemplateRef(out, o, "spec", "remediationTemplate")
	var steps []any
	for _, e := range o.List("spec", "escalatingRemediations") {
		step := map[string]any{}
		keepKeys(step, e, "order", "timeout")
		ref := map[string]any{}
		keepKeys(ref, e.Map("remediationTemplate"), "kind", "name", "namespace")
		step["remediationTemplate"] = ref
		steps = append(steps, step)
	}
	if steps != nil {
		keep(out, Object{"spec": map[string]any{"escalatingRemediations": steps}}, "spec", "escalatingRemediations")
	}
	for _, k := range []string{"observedNodes", "healthyNodes", "phase", "reason"} {
		keep(out, o, "status", k)
	}
	keepConditions(out, o)
	var under []any
	for _, n := range o.List("status", "unhealthyNodes") {
		kept := map[string]any{"name": n.Str("name")}
		var rems []any
		for _, r := range n.List("remediations") {
			rem := map[string]any{"resource": map[string]any{"kind": r.Str("resource", "kind")}}
			keepKeys(rem, r, "started", "timedOut")
			rems = append(rems, rem)
		}
		if rems != nil {
			kept["remediations"] = rems
		}
		under = append(under, kept)
	}
	if under != nil {
		keep(out, Object{"status": map[string]any{"unhealthyNodes": under}}, "status", "unhealthyNodes")
	}
	return Object(out)
}

// projectMachineHealthCheck keeps what a Machine API health check selects and watches. Its
// selector is over Machines, which VirtLens does not read.
func projectMachineHealthCheck(o Object) Object {
	out := map[string]any{}
	keepMeta(out, o, "name", "namespace", "creationTimestamp")
	keep(out, o, "spec", "selector", "matchLabels")
	keep(out, o, "spec", "selector", "matchExpressions")
	keep(out, o, "spec", "maxUnhealthy")
	keep(out, o, "spec", "nodeStartupTimeout")
	var conds []any
	for _, c := range o.List("spec", "unhealthyConditions") {
		kept := map[string]any{}
		keepKeys(kept, c, "type", "status", "timeout")
		conds = append(conds, kept)
	}
	if conds != nil {
		keep(out, Object{"spec": map[string]any{"unhealthyConditions": conds}}, "spec", "unhealthyConditions")
	}
	keepTemplateRef(out, o, "spec", "remediationTemplate")
	for _, k := range []string{"expectedMachines", "currentHealthy", "remediationsAllowed"} {
		keep(out, o, "status", k)
	}
	return Object(out)
}

// projectSNRTemplate keeps the template's name and the strategy its remediations use.
func projectSNRTemplate(o Object) Object {
	out := map[string]any{}
	keepMeta(out, o, "name", "namespace", "creationTimestamp")
	keep(out, o, "spec", "template", "spec", "remediationStrategy")
	return Object(out)
}

// projectFARTemplate keeps the template's name, the fence agent and the strategy. The agent's
// parameters (addresses, user names) and the names of the secrets that hold its passwords are not read.
func projectFARTemplate(o Object) Object {
	out := map[string]any{}
	keepMeta(out, o, "name", "namespace", "creationTimestamp")
	keep(out, o, "spec", "template", "spec", "agent")
	keep(out, o, "spec", "template", "spec", "remediationStrategy")
	return Object(out)
}

// projectNodeMaintenance keeps the node a maintenance is for and its phase. The reason and the
// errors are free text and name pods.
func projectNodeMaintenance(o Object) Object {
	out := map[string]any{}
	keepMeta(out, o, "name", "creationTimestamp")
	keep(out, o, "spec", "nodeName")
	keep(out, o, "status", "phase")
	return Object(out)
}
