// Package vmaccess works out, from the role bindings and roles a user may read, which subjects may do what to VMs.
//
// It answers one question: what do the bindings VirtLens could read allow. It reads a snapshot and nothing else:
// it never asks the cluster whether a right exists (no SubjectAccessReview, no impersonation), so it holds no client
// and imports none. What it does not look at is said by the table that shows its answer: admission, other
// authorizers, SecurityContextConstraints, and who the members of a group are.
package vmaccess

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/neil1taylor/virtlens/internal/platformns"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// AllNamespaces is the scope of a ClusterRoleBinding.
const AllNamespaces = "All namespaces"

// The grades of a right. A right that is not known has no grade at all.
const (
	Yes   = "yes"
	Named = "named VMs only"
	No    = "no"
)

// Entry is one subject of one binding, with the rights the binding's role gives it.
type Entry struct {
	// Scope is the namespace of a RoleBinding, or AllNamespaces for a ClusterRoleBinding.
	Scope       string
	ClusterWide bool
	// SubjectKind is User, Group or ServiceAccount. SubjectNamespace is a service account's.
	SubjectKind, Subject, SubjectNamespace string
	Role, RoleKind                         string
	GrantedBy, Binding                     string
	// Known says the role's rules could be read. When false Rights is empty and Reason says why.
	Known  bool
	Rights map[string]string
	Flags  []string
	// Wildcard: a rule reaches kubevirt.io through a star. ClusterAdmin: a rule with a star for group, resource and verb.
	Wildcard, ClusterAdmin bool
	// Reason says why the rights are not known, that the role does not exist, or that the role is aggregated and the
	// cluster has not yet copied the rules of a role it selects. Empty otherwise.
	Reason string
}

// Source says whether a kind of binding was read, wholly or in part.
type Source struct {
	Read bool
	Why  string
}

// Result is what Assess works out.
type Result struct {
	Entries []Entry
	// BindingsRead counts the bindings looked at; NoVMRights those that give no right over VMs, which are not listed.
	BindingsRead, NoVMRights int
	RoleBindings             Source
	ClusterBindings          Source
	// Notes are sentences about what was found while resolving roles (an aggregation that is behind).
	Notes []string
	// UnreadNamespaces are the user's namespaces whose role bindings could not be read.
	UnreadNamespaces []string
}

// Assess reads the snapshot's RBAC objects. A nil snapshot has nothing.
func Assess(s *snapshot.Snapshot) Result {
	var res Result
	if s == nil {
		return res
	}
	a := &assessor{s: s, behind: map[string]string{}}
	a.index()
	res.RoleBindings = Source{Read: a.why(snapshot.ResRoleBindings) == "", Why: a.why(snapshot.ResRoleBindings)}
	res.ClusterBindings = Source{Read: a.why(snapshot.ResClusterRoleBindings) == "", Why: a.why(snapshot.ResClusterRoleBindings)}
	if res.RoleBindings.Read {
		for _, ns := range s.Scope.Namespaces {
			if a.refusedIn(snapshot.ResRoleBindings, ns) {
				res.UnreadNamespaces = append(res.UnreadNamespaces, ns)
			}
		}
		for _, b := range s.Of(snapshot.ResRoleBindings) {
			a.binding(&res, b, false)
		}
	}
	if res.ClusterBindings.Read {
		for _, b := range s.Of(snapshot.ResClusterRoleBindings) {
			a.binding(&res, b, true)
		}
	}
	sort.SliceStable(res.Entries, func(i, j int) bool {
		x, y := res.Entries[i], res.Entries[j]
		return strings.Join([]string{x.Scope, x.Subject, x.SubjectKind, x.SubjectNamespace, x.Binding}, "\x00") <
			strings.Join([]string{y.Scope, y.Subject, y.SubjectKind, y.SubjectNamespace, y.Binding}, "\x00")
	})
	for _, name := range sortedKeys(a.behind) {
		res.Notes = append(res.Notes, a.behind[name])
	}
	return res
}

type assessor struct {
	s            *snapshot.Snapshot
	roles        map[string]snapshot.Object // "namespace/name"
	clusterRoles map[string]snapshot.Object
	// behind holds, by role name, the sentence about an aggregated role whose rules lack those of a role it selects.
	behind map[string]string
}

func (a *assessor) index() {
	a.roles, a.clusterRoles = map[string]snapshot.Object{}, map[string]snapshot.Object{}
	for _, r := range a.s.Of(snapshot.ResRoles) {
		a.roles[r.Str("metadata", "namespace")+"/"+r.Str("metadata", "name")] = r
	}
	for _, r := range a.s.Of(snapshot.ResClusterRoles) {
		a.clusterRoles[r.Str("metadata", "name")] = r
	}
}

// why says, in a sentence, why a kind could not be read at all, or "" when it was read at least in part.
func (a *assessor) why(id string) string {
	switch {
	case a.s.IsMissing(id):
		return fmt.Sprintf("the cluster does not serve %s", id)
	case a.s.IsUnread(id):
		return fmt.Sprintf("the recording this inventory comes from never listed %s", id)
	case a.s.Refused(id):
		return a.s.NotListedBecause(id, fmt.Sprintf("your rights do not allow listing %s", id))
	}
	return ""
}

// refusedIn reports whether the kind could not be read in the namespace: the kind as a whole, or that namespace.
func (a *assessor) refusedIn(id, ns string) bool {
	if a.why(id) != "" {
		return true
	}
	for _, r := range a.s.Scope.Refusals {
		if r.Resource == id && (r.Namespace == "" || r.Namespace == ns) {
			return true
		}
	}
	return false
}

// binding turns one binding into the entries of its subjects.
func (a *assessor) binding(res *Result, b snapshot.Object, cluster bool) {
	res.BindingsRead++
	ns := b.Str("metadata", "namespace")
	scope, grantedBy := ns, "RoleBinding"
	if cluster {
		scope, grantedBy = AllNamespaces, "ClusterRoleBinding"
	}
	role := a.resolve(b.Str("roleRef", "kind"), b.Str("roleRef", "name"), ns)
	if role.known && role.reason == "" && role.rights.none() && !role.flags.any() {
		res.NoVMRights++
		return
	}
	for _, sub := range b.List("subjects") {
		kind, name, subNS := sub.Str("kind"), sub.Str("name"), sub.Str("namespace")
		if kind != "User" && kind != "Group" && kind != "ServiceAccount" {
			continue
		}
		if kind == "ServiceAccount" {
			// A binding may leave out a service account's namespace and mean its own; a cluster binding has none to mean.
			if subNS == "" {
				subNS = ns
			}
			if subNS == "" {
				continue
			}
		} else {
			subNS = ""
		}
		e := Entry{Scope: scope, ClusterWide: cluster, SubjectKind: kind, Subject: name, SubjectNamespace: subNS,
			Role: b.Str("roleRef", "name"), RoleKind: b.Str("roleRef", "kind"), GrantedBy: grantedBy, Binding: b.Str("metadata", "name"),
			Known: role.known, Reason: role.reason, Wildcard: role.flags.wildcard, ClusterAdmin: role.flags.clusterAdmin}
		if role.known {
			e.Rights = role.rights.grades()
		}
		e.Flags = append(e.Flags, role.flags.names(e.Role)...)
		e.Flags = append(e.Flags, SubjectFlags(kind, name)...)
		res.Entries = append(res.Entries, e)
	}
}

// resolved is the rules a binding's role gives.
type resolved struct {
	known  bool
	reason string
	rights rights
	flags  roleFlags
}

// resolve finds the rules of the role a binding names. A Role is looked for in the binding's namespace only.
func (a *assessor) resolve(kind, name, ns string) resolved {
	var obj snapshot.Object
	switch kind {
	case "Role":
		if a.refusedIn(snapshot.ResRoles, ns) {
			why := a.why(snapshot.ResRoles)
			if why == "" {
				why = fmt.Sprintf("your rights do not allow listing %s in %s", snapshot.ResRoles, ns)
			}
			return resolved{reason: fmt.Sprintf("The rights are not known: the Role %s could not be read (%s).", name, why)}
		}
		obj = a.roles[ns+"/"+name]
		if obj == nil {
			return resolved{known: true, rights: noRights(), reason: fmt.Sprintf("There is no such Role %q in %s, so the binding gives nothing.", name, ns)}
		}
	case "ClusterRole":
		if why := a.why(snapshot.ResClusterRoles); why != "" {
			return resolved{reason: fmt.Sprintf("The rights are not known: the ClusterRole %s could not be read (%s).", name, why)}
		}
		obj = a.clusterRoles[name]
		if obj == nil {
			return resolved{known: true, rights: noRights(), reason: fmt.Sprintf("There is no such ClusterRole %q, so the binding gives nothing.", name)}
		}
	default:
		return resolved{reason: fmt.Sprintf("The rights are not known: the binding names a role of kind %q.", kind)}
	}
	rules := rulesOf(obj)
	out := resolved{known: true, rights: evaluate(rules), flags: flagsOf(rules)}
	if kind == "ClusterRole" {
		out.reason = a.aggregation(name, obj, rules)
	}
	return out
}

// aggregation says, for an aggregated ClusterRole, which roles it selects whose rules the cluster has not yet copied
// into it. The cluster's authorizer reads only the stored rules, so VirtLens does too; the sentence says they are behind.
func (a *assessor) aggregation(name string, obj snapshot.Object, stored []rule) string {
	selectors := obj.List("aggregationRule", "clusterRoleSelectors")
	if len(selectors) == 0 {
		return ""
	}
	var lacking []string
	for _, other := range sortedKeys(a.clusterRoles) {
		o := a.clusterRoles[other]
		if other == name || !selects(selectors, o.Map("metadata", "labels")) {
			continue
		}
		for _, r := range rulesOf(o) {
			if !slices.ContainsFunc(stored, func(have rule) bool { return have.equal(r) }) {
				lacking = append(lacking, other)
				break
			}
		}
	}
	if len(lacking) == 0 {
		return ""
	}
	msg := fmt.Sprintf("The ClusterRole %s is aggregated, and the cluster has not yet copied the rules of %s into it. VirtLens uses the rules the cluster stores, which are the ones its authorizer reads.", name, strings.Join(lacking, ", "))
	a.behind[name] = msg
	return msg
}

// selects reports whether any selector picks a role with these labels. A selector with no terms picks every role.
func selects(selectors []snapshot.Object, labels map[string]any) bool {
	for _, sel := range selectors {
		if selectorMatches(sel, labels) {
			return true
		}
	}
	return false
}

func selectorMatches(sel snapshot.Object, labels map[string]any) bool {
	for k, v := range sel.Map("matchLabels") {
		if got, ok := labels[k].(string); !ok || got != fmt.Sprint(v) {
			return false
		}
	}
	for _, e := range sel.List("matchExpressions") {
		got, has := labels[e.Str("key")].(string)
		var values []string
		if raw, ok := e["values"].([]any); ok {
			for _, v := range raw {
				if s, ok := v.(string); ok {
					values = append(values, s)
				}
			}
		}
		switch e.Str("operator") {
		case "In":
			if !has || !slices.Contains(values, got) {
				return false
			}
		case "NotIn":
			if has && slices.Contains(values, got) {
				return false
			}
		case "Exists":
			if !has {
				return false
			}
		case "DoesNotExist":
			if has {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// SubjectFlags says who a broad group reaches. A group's members are not known to the cluster, so the flag says who
// the name can mean. Other subjects have none.
func SubjectFlags(kind, name string) []string {
	if kind != "Group" {
		return nil
	}
	switch name {
	case "system:authenticated":
		return []string{"every signed-in user"}
	case "system:unauthenticated":
		return []string{"everyone, signed in or not"}
	case "system:serviceaccounts":
		return []string{"every service account"}
	}
	if ns, ok := strings.CutPrefix(name, "system:serviceaccounts:"); ok && ns != "" {
		return []string{"every service account in " + ns}
	}
	return nil
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// PlatformSubject reports a subject the platform itself owns, whose broad rights are expected: the groups and users
// named system:... (but not a group that reaches every user, which is a choice someone made), the OpenShift
// kubeadmin user, and the service accounts of the platform's own namespaces,
// by exact name: a customer can make a namespace called kube-x, and the default namespace is a customer's.
func PlatformSubject(e Entry) bool {
	if len(SubjectFlags(e.SubjectKind, e.Subject)) > 0 {
		return false
	}
	switch e.SubjectKind {
	case "ServiceAccount":
		ns := e.SubjectNamespace
		return ns != "default" && platformns.Is(ns)
	default:
		return e.Subject == "kube:admin" || strings.HasPrefix(e.Subject, "system:")
	}
}
