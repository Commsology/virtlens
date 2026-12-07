package snapshot

// Kind ids of the network policy kinds the network policy coverage report reads.
const (
	ResNetworkPolicies      = "networkpolicies.networking.k8s.io"
	ResMultiNetworkPolicies = "multi-networkpolicies.k8s.cni.cncf.io"
	ResNetworkConfig        = "networks.operator.openshift.io"
)

// Like every registered kind these are part of the full-read check: a user who may not list them
// reads a snapshot of their own, and the interfaces they decide are not known for that user.
//
// The resource name multi-networkpolicies has a hyphen (seen on a ROVS cluster, in the ROVS
// networking notes). The CRD's version v1beta1 and the network operator's resource are cited
// from their APIs; none of the three kinds was read from a cluster by VirtLens yet. The
// operator's object is "cluster", a cluster-scoped resource a limited user usually cannot list.
func init() {
	Register(Kind{Group: "networking.k8s.io", Version: "v1", Resource: "networkpolicies", Namespaced: true, Project: projectNetworkPolicy})
	Register(Kind{Group: "k8s.cni.cncf.io", Version: "v1beta1", Resource: "multi-networkpolicies", Namespaced: true, Project: projectNetworkPolicy})
	Register(Kind{Group: "operator.openshift.io", Version: "v1", Resource: "networks", Project: projectNetworkConfig})
}

// policyForAnnotation names the networks a multi-network policy applies to.
const policyForAnnotation = "k8s.v1.cni.cncf.io/policy-for"

// projectNetworkPolicy keeps what decides which pods a policy selects and which directions it
// restricts: its name and namespace, the pod selector, the policy types, how many ingress and
// egress rules it has (an empty rule each, so what they allow is not stored: peers hold address
// ranges and ports) and, for a multi-network policy, the networks it names.
func projectNetworkPolicy(o Object) Object {
	out := map[string]any{}
	keepMeta(out, o, "name", "namespace")
	keep(out, o, "metadata", "annotations", policyForAnnotation)
	keep(out, o, "spec", "podSelector")
	keep(out, o, "spec", "policyTypes")
	for _, k := range []string{"ingress", "egress"} {
		if rules, ok := o.Map("spec")[k].([]any); ok {
			counted := make([]any, len(rules))
			for i := range counted {
				counted[i] = map[string]any{}
			}
			setPath(out, counted, "spec", k)
		}
	}
	return Object(out)
}

// projectNetworkConfig keeps the name of the cluster network configuration and its one switch
// that matters here. Its networks, address ranges and MTU are not read.
func projectNetworkConfig(o Object) Object {
	out := map[string]any{}
	keepMeta(out, o, "name")
	keep(out, o, "spec", "useMultiNetworkPolicy")
	return Object(out)
}
