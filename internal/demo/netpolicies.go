package demo

// networkPolicies adds the policies the demo cluster has, and the cluster network configuration that says
// MultiNetworkPolicy is switched on. It draws no random numbers, so it moves nothing another part drew.
//
// A demo VM's own labels (app, vm.kubevirt.io/name) are on the VM object, not on its template, so they do not
// reach its launcher pod; the policies select by the label KubeVirt puts on every launcher pod, kubevirt.io=virt-launcher.
//
//	prod  default-deny-ingress isolates ingress of every pod and allows nothing in; allow-from-edge also selects every pod
//	      and allows something in. MultiNetworkPolicy prod-vlan-205 names prod/vpc-vlan-205 and isolates ingress on it.
//	      legacy-app is on a bridge network, which OVN-Kubernetes does not enforce: not known. cache-01 names a network
//	      that was deleted: not known.
//	data  deny-all names both directions with no rule. No MultiNetworkPolicy: its VLAN interfaces have no policy VirtLens can see.
//	dev   no policy at all (its pod network is a primary UDN): no policy VirtLens can see.
//	edge  monitor-only selects pods labelled tier=monitoring, which no VM has: a policy that exists and selects nothing.
//
// MultiNetworkPolicy is on, so no demo interface is "not enforceable here"; the edge case netpolicy-secondary-off holds it.
func (g *gen) networkPolicies() {
	launcher := map[string]any{"matchLabels": map[string]any{"kubevirt.io": "virt-launcher"}}
	policy := func(group, version, resource, ns, name string, annotations map[string]any, spec map[string]any) {
		meta := map[string]any{"name": name, "namespace": ns, "creationTimestamp": base.AddDate(0, 0, -45).Format("2006-01-02T15:04:05Z")}
		if annotations != nil {
			meta["annotations"] = annotations
		}
		g.add(group, version, resource, map[string]any{"metadata": meta, "spec": spec})
	}
	np := func(ns, name string, spec map[string]any) {
		policy("networking.k8s.io", "v1", "networkpolicies", ns, name, nil, spec)
	}
	np("prod", "default-deny-ingress", map[string]any{"podSelector": map[string]any{}, "policyTypes": []any{"Ingress"}})
	np("prod", "allow-from-edge", map[string]any{"podSelector": launcher, "policyTypes": []any{"Ingress"},
		"ingress": []any{map[string]any{"from": []any{map[string]any{"namespaceSelector": map[string]any{"matchLabels": map[string]any{"kubernetes.io/metadata.name": "edge"}}}}}}})
	np("data", "deny-all", map[string]any{"podSelector": map[string]any{}, "policyTypes": []any{"Ingress", "Egress"}})
	np("edge", "monitor-only", map[string]any{"podSelector": map[string]any{"matchLabels": map[string]any{"tier": "monitoring"}}, "policyTypes": []any{"Ingress"},
		"ingress": []any{map[string]any{"ports": []any{map[string]any{"port": 9100, "protocol": "TCP"}}}}})
	policy("k8s.cni.cncf.io", "v1beta1", "multi-networkpolicies", "prod", "prod-vlan-205", map[string]any{"k8s.v1.cni.cncf.io/policy-for": "prod/vpc-vlan-205"},
		map[string]any{"podSelector": launcher, "policyTypes": []any{"Ingress"}, "ingress": []any{map[string]any{"from": []any{map[string]any{"ipBlock": map[string]any{"cidr": "10.205.4.0/24"}}}}}})
	g.add("operator.openshift.io", "v1", "networks", map[string]any{"metadata": map[string]any{"name": "cluster"}, "spec": map[string]any{"useMultiNetworkPolicy": true}})
}
