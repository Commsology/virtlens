package demo

// rbacObjects adds the roles and bindings that decide who can do what to the demo cluster's VMs.
//
// The ClusterRoles named kubevirt.io:* follow what KubeVirt installs (its rbac generator, cluster.go; fewer
// subresources than the real ones, the same verbs for the rights the access table reports). admin, edit and view are
// aggregated: the cluster copies into each the rules of the roles whose label selects it, and so does this generator,
// so the demo shows an aggregation that is complete. Every name is made up.
//
//	prod:  web-admins (group) admin; priya has a Role limited to web-02; every service account of prod may view
//	data:  data-team (group) and the etl-runner service account edit
//	dev:   dev-team admin, and may migrate; sam admin
//	edge:  every signed-in user may view (kubevirt.io:view)
//	every namespace: platform-sre kubevirt.io:admin (can delete and open consoles everywhere), audit read-only through a
//	  wildcard on kubevirt.io, the descheduler's service account may migrate, the platform's own cluster-admin subjects
func (g *gen) rbacObjects() {
	const rbac, v = "rbac.authorization.k8s.io", "v1"
	rule := func(groups []any, resources []any, verbs ...string) map[string]any {
		vs := make([]any, len(verbs))
		for i, s := range verbs {
			vs[i] = s
		}
		return map[string]any{"apiGroups": groups, "resources": resources, "verbs": vs}
	}
	named := func(r map[string]any, names ...string) map[string]any {
		ns := make([]any, len(names))
		for i, s := range names {
			ns[i] = s
		}
		r["resourceNames"] = ns
		return r
	}
	grp := func(s ...string) []any {
		out := make([]any, len(s))
		for i, x := range s {
			out[i] = x
		}
		return out
	}
	kv, sub, snap, cdi := grp("kubevirt.io"), grp("subresources.kubevirt.io"), grp("snapshot.kubevirt.io"), grp("cdi.kubevirt.io")
	everyVerb := []string{"get", "delete", "create", "update", "patch", "list", "watch"}
	editorRules := func(extraVerbs ...string) []any {
		return []any{
			rule(sub, grp("virtualmachineinstances/console", "virtualmachineinstances/vnc", "virtualmachineinstances/vnc/screenshot", "virtualmachineinstances/portforward",
				"virtualmachineinstances/guestosinfo", "virtualmachineinstances/filesystemlist", "virtualmachineinstances/userlist", "virtualmachines/expand-spec", "virtualmachines/portforward"), "get"),
			rule(sub, grp("virtualmachineinstances/pause", "virtualmachineinstances/unpause", "virtualmachineinstances/addvolume", "virtualmachineinstances/removevolume",
				"virtualmachineinstances/freeze", "virtualmachineinstances/unfreeze", "virtualmachineinstances/softreboot", "virtualmachineinstances/reset",
				"virtualmachines/start", "virtualmachines/stop", "virtualmachines/restart", "virtualmachines/addvolume", "virtualmachines/removevolume"), "update"),
			rule(kv, grp("virtualmachines", "virtualmachineinstances", "virtualmachineinstancepresets", "virtualmachineinstancereplicasets"), append(append([]string{}, everyVerb...), extraVerbs...)...),
			rule(kv, grp("virtualmachineinstancemigrations"), "get", "list", "watch"),
			rule(snap, grp("virtualmachinesnapshots", "virtualmachinesnapshotcontents", "virtualmachinerestores"), append(append([]string{}, everyVerb...), extraVerbs...)...),
		}
	}
	viewRules := []any{
		rule(sub, grp("virtualmachineinstances/guestosinfo", "virtualmachineinstances/filesystemlist", "virtualmachineinstances/userlist", "virtualmachines/expand-spec"), "get"),
		rule(kv, grp("virtualmachines", "virtualmachineinstances", "virtualmachineinstancepresets", "virtualmachineinstancereplicasets", "virtualmachineinstancemigrations"), "get", "list", "watch"),
		rule(snap, grp("virtualmachinesnapshots", "virtualmachinesnapshotcontents", "virtualmachinerestores"), "get", "list", "watch"),
	}
	podsRule := rule(grp(""), grp("pods", "services"), "get", "list", "watch")

	type role struct {
		name   string
		labels map[string]any
		rules  []any
	}
	selected := map[string][]role{} // aggregate label -> the roles it selects, whose rules the cluster copies
	var clusterRoles []role
	add := func(r role) {
		clusterRoles = append(clusterRoles, r)
		for k := range r.labels {
			selected[k] = append(selected[k], r)
		}
	}
	add(role{"kubevirt.io:admin", map[string]any{"rbac.authorization.k8s.io/aggregate-to-admin": "true"}, editorRules("deletecollection")})
	add(role{"cdi.kubevirt.io:admin", map[string]any{"rbac.authorization.k8s.io/aggregate-to-admin": "true", "rbac.authorization.k8s.io/aggregate-to-edit": "true"},
		[]any{rule(cdi, grp("datavolumes"), "*")}})
	add(role{"kubevirt.io:edit", map[string]any{"rbac.authorization.k8s.io/aggregate-to-edit": "true"}, editorRules()})
	add(role{"kubevirt.io:view", map[string]any{"rbac.authorization.k8s.io/aggregate-to-view": "true"}, viewRules})
	add(role{"kubevirt.io:migrate", nil, []any{rule(sub, grp("virtualmachines/migrate"), "update"), rule(kv, grp("virtualmachineinstancemigrations"), everyVerb...)}})
	add(role{"kubevirt.io:default", nil, []any{rule(kv, grp("kubevirts"), "get", "list"), rule(sub, grp("version", "guestfs"), "get", "list")}})
	add(role{"vm-auditor", nil, []any{rule(kv, grp("*"), "get", "list", "watch")}})
	add(role{"cluster-admin", nil, []any{rule(grp("*"), grp("*"), "*")}})
	for _, agg := range []struct{ name, label string }{{"admin", "admin"}, {"edit", "edit"}, {"view", "view"}} {
		key := "rbac.authorization.k8s.io/aggregate-to-" + agg.label
		rules := []any{podsRule}
		for _, r := range selected[key] {
			rules = append(rules, r.rules...)
		}
		g.add(rbac, v, "clusterroles", map[string]any{
			"metadata":        map[string]any{"name": agg.name},
			"aggregationRule": map[string]any{"clusterRoleSelectors": []any{map[string]any{"matchLabels": map[string]any{key: "true"}}}},
			"rules":           rules,
		})
	}
	for _, r := range clusterRoles {
		md := map[string]any{"name": r.name}
		if r.labels != nil {
			md["labels"] = r.labels
		}
		g.add(rbac, v, "clusterroles", map[string]any{"metadata": md, "rules": r.rules})
	}

	g.add(rbac, v, "roles", map[string]any{
		"metadata": map[string]any{"name": "web-02-support", "namespace": "prod"},
		"rules": []any{
			named(rule(kv, grp("virtualmachines"), "get", "list"), "web-02"),
			named(rule(sub, grp("virtualmachineinstances/console"), "get"), "web-02"),
		},
	})

	subject := func(kind, name, ns string) map[string]any {
		s := map[string]any{"kind": kind, "name": name}
		if ns != "" {
			s["namespace"] = ns
		}
		return s
	}
	roleBinding := func(ns, name, kind, role string, subjects ...map[string]any) {
		ss := make([]any, len(subjects))
		for i, s := range subjects {
			ss[i] = s
		}
		g.add(rbac, v, "rolebindings", map[string]any{
			"metadata": map[string]any{"name": name, "namespace": ns},
			"roleRef":  map[string]any{"kind": kind, "name": role}, "subjects": ss,
		})
	}
	clusterBinding := func(name, role string, subjects ...map[string]any) {
		ss := make([]any, len(subjects))
		for i, s := range subjects {
			ss[i] = s
		}
		g.add(rbac, v, "clusterrolebindings", map[string]any{
			"metadata": map[string]any{"name": name}, "roleRef": map[string]any{"kind": "ClusterRole", "name": role}, "subjects": ss,
		})
	}
	roleBinding("prod", "web-admins", "ClusterRole", "admin", subject("Group", "web-admins", ""))
	roleBinding("prod", "web-02-support", "Role", "web-02-support", subject("User", "priya", ""))
	roleBinding("prod", "sa-viewers", "ClusterRole", "view", subject("Group", "system:serviceaccounts:prod", ""))
	roleBinding("data", "data-editors", "ClusterRole", "edit", subject("Group", "data-team", ""), subject("ServiceAccount", "etl-runner", "data"))
	roleBinding("dev", "dev-admins", "ClusterRole", "admin", subject("Group", "dev-team", ""), subject("User", "sam", ""))
	roleBinding("dev", "dev-migrators", "ClusterRole", "kubevirt.io:migrate", subject("Group", "dev-team", ""))
	roleBinding("edge", "edge-view", "ClusterRole", "kubevirt.io:view", subject("Group", "system:authenticated", ""))

	clusterBinding("platform-vm-admins", "kubevirt.io:admin", subject("Group", "platform-sre", ""))
	clusterBinding("vm-auditors", "vm-auditor", subject("Group", "audit", ""))
	clusterBinding("kubevirt.io:default", "kubevirt.io:default", subject("Group", "system:authenticated", ""))
	clusterBinding("descheduler-migrate", "kubevirt.io:migrate", subject("ServiceAccount", "descheduler", "openshift-kube-descheduler-operator"))
	clusterBinding("cluster-admins", "cluster-admin", subject("Group", "system:masters", ""), subject("Group", "system:cluster-admins", ""), subject("User", "ops-lead", ""))
	clusterBinding("hco-operator", "cluster-admin", subject("ServiceAccount", "hco-operator", "openshift-cnv"))
}
