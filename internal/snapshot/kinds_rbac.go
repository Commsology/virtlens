package snapshot

// Kind ids of the RBAC objects the who-can-do-what report reads.
const (
	ResRoles               = "roles.rbac.authorization.k8s.io"
	ResRoleBindings        = "rolebindings.rbac.authorization.k8s.io"
	ResClusterRoles        = "clusterroles.rbac.authorization.k8s.io"
	ResClusterRoleBindings = "clusterrolebindings.rbac.authorization.k8s.io"
)

// The four kinds are read like every registered kind, so they are part of the full-read check: a user who may not
// list all of them reads a snapshot of their own, in which a Role and a RoleBinding come from the user's namespaces
// only and a ClusterRole and a ClusterRoleBinding are refused unless the user may list them. The report says what it
// could not read; it never turns a refusal into an empty list.
func init() {
	Register(Kind{Group: "rbac.authorization.k8s.io", Version: "v1", Resource: "roles", Namespaced: true, Project: projectRole})
	Register(Kind{Group: "rbac.authorization.k8s.io", Version: "v1", Resource: "rolebindings", Namespaced: true, Project: projectBinding})
	Register(Kind{Group: "rbac.authorization.k8s.io", Version: "v1", Resource: "clusterroles", Project: projectClusterRole})
	Register(Kind{Group: "rbac.authorization.k8s.io", Version: "v1", Resource: "clusterrolebindings", Project: projectBinding})
}

// projectRole keeps a Role's name, namespace and the resource rules. Annotations (OpenShift puts a free-text
// description there), labels and every field of a rule but the four the authorizer reads are dropped.
func projectRole(o Object) Object {
	out := map[string]any{}
	keepMeta(out, o, "name", "namespace", "creationTimestamp")
	keepRules(out, o)
	return Object(out)
}

// projectClusterRole keeps what projectRole keeps, and the labels and the aggregation rule: the cluster fills an
// aggregated role's rules from the roles its selectors pick by label, and the report checks that it has.
func projectClusterRole(o Object) Object {
	out := map[string]any{}
	keepMeta(out, o, "name", "creationTimestamp", "labels")
	if sel := o.List("aggregationRule", "clusterRoleSelectors"); len(sel) > 0 {
		var kept []any
		for _, s := range sel {
			k := map[string]any{}
			keep(k, s, "matchLabels")
			keep(k, s, "matchExpressions")
			kept = append(kept, k)
		}
		setPath(out, kept, "aggregationRule", "clusterRoleSelectors")
	}
	keepRules(out, o)
	return Object(out)
}

// keepRules keeps each rule that names resources, with its apiGroups, resources, resourceNames and verbs. A rule that
// names only non-resource URLs gives no right over any object and is dropped.
func keepRules(out map[string]any, o Object) {
	var rules []any
	for _, r := range o.List("rules") {
		if len(stringsAt(r, "resources")) == 0 {
			continue
		}
		kept := map[string]any{}
		for _, k := range []string{"apiGroups", "resources", "resourceNames", "verbs"} {
			if v := stringsAt(r, k); v != nil {
				kept[k] = v
			}
		}
		rules = append(rules, kept)
	}
	if rules != nil {
		out["rules"] = rules
	}
}

// stringsAt returns the strings of the array at a key, as an []any (the decoded JSON form), or nil.
func stringsAt(o Object, key string) []any {
	v, _ := o[key].([]any)
	var out []any
	for _, e := range v {
		if s, ok := e.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// projectBinding keeps what a binding of either kind says: its name and namespace, the role it names and its subjects
// (kind, name and, for a service account, namespace).
func projectBinding(o Object) Object {
	out := map[string]any{}
	keepMeta(out, o, "name", "namespace", "creationTimestamp")
	for _, k := range []string{"kind", "name"} {
		keep(out, o, "roleRef", k)
	}
	var subjects []any
	for _, s := range o.List("subjects") {
		kept := map[string]any{}
		for _, k := range []string{"kind", "name", "namespace"} {
			if v := s.Str(k); v != "" {
				kept[k] = v
			}
		}
		subjects = append(subjects, kept)
	}
	if subjects != nil {
		out["subjects"] = subjects
	}
	return Object(out)
}
