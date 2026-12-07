package reports

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
	"github.com/neil1taylor/virtlens/internal/vmaccess"
)

// Access is the id of the who-can-do-what report and of its table.
const Access = "access"

// accessDefault are the rights shown without choosing columns.
var accessDefault = map[string]bool{"view": true, "create": true, "change": true, "delete": true, "start": true, "stop": true, "migrate": true, "console": true}

// accessLeftOut is what the answer does not look at, in the words of the page.
const accessLeftOut = "This is what the role bindings VirtLens could read allow. It does not look at admission (a webhook or policy can refuse what a role allows), " +
	"impersonation, authorizer webhooks or any other authorizer, SecurityContextConstraints (they are not RBAC), or the members of a group: " +
	"the cluster does not know them, so a group is one row and a user's groups are not added to the user. " +
	"Some subjects are authorised without a binding: the group system:masters and any other superuser the cluster treats as authorised outside RBAC, so a subject with no row is not known to have no access. " +
	"\"named VMs only\" is slightly generous for view: a list of a resource limited by names is allowed only with a name field selector. " +
	"The rights shown are not all there are: other subresources (unpause, softreboot, reset, freeze, addvolume, memorydump, usbredir and more) exist and are not shown. " +
	"A binding with a cluster-wide role applies in every namespace and has the Namespace \"All namespaces\"."

func accessTable() tables.Table {
	cols := []tables.Column{
		{Key: "namespace", Label: "Namespace", Type: tables.TypeString, Default: true, Filter: tables.FilterEnum, Sort: true,
			Help:   "Where the binding applies: the namespace of a RoleBinding, or \"All namespaces\" for a ClusterRoleBinding. A cluster-wide binding also applies in every namespace; filter this column to a namespace and \"All namespaces\" to see everything that applies there.",
			Source: "metadata.namespace of the RoleBinding; the text \"All namespaces\" for a ClusterRoleBinding, which has no namespace.", Unknown: "Never. Every binding is either a RoleBinding, which has a namespace, or a ClusterRoleBinding, which shows \"All namespaces\"."},
		{Key: "subjectKind", Label: "Subject kind", Type: tables.TypeString, Default: true, Filter: tables.FilterEnum, Sort: true,
			Help:   "User, Group or ServiceAccount. A group's members are not known to the cluster, so they are not listed.",
			Source: "subjects[].kind of the binding. A subject of any other kind is left out of the table.", Unknown: "Never. Only rows of kind User, Group or ServiceAccount are made."},
		{Key: "subject", Label: "Subject", Type: tables.TypeString, Default: true, Filter: tables.FilterText, Sort: true, Help: "The name the binding gives.",
			Source: "subjects[].name of the RoleBinding or ClusterRoleBinding.", Unknown: "Never. A row is made for every subject the binding lists."},
		{Key: "subjectNamespace", Label: "Subject namespace", Type: tables.TypeString, Filter: tables.FilterEnum, Sort: true, Help: "The namespace of a service account.",
			Source: "subjects[].namespace of the binding, for a service account. When the binding leaves it out, the namespace of the RoleBinding is used. A service account with no namespace in a ClusterRoleBinding gives no row.", Unknown: "Empty (shown as a dash) for a user or a group, which have no namespace."},
		{Key: "role", Label: "Role", Type: tables.TypeString, Default: true, Filter: tables.FilterText, Sort: true,
			Help:   "The Role or ClusterRole the binding names. kubevirt.io:admin, kubevirt.io:edit and kubevirt.io:view are KubeVirt's, aggregated into admin, edit and view.",
			Source: "roleRef.name of the binding.", Unknown: "Never. Every binding names a role."},
		{Key: "roleKind", Label: "Role kind", Type: tables.TypeString, Filter: tables.FilterEnum, Sort: true, Help: "Role or ClusterRole.",
			Source: "roleRef.kind of the binding.", Unknown: "Never. Every binding names a role and its kind."},
		{Key: "grantedBy", Label: "Granted by", Type: tables.TypeString, Default: true, Filter: tables.FilterEnum, Sort: true, Help: "RoleBinding (one namespace) or ClusterRoleBinding (all).",
			Source: "The kind of the object the row was read from: RoleBinding or ClusterRoleBinding.", Unknown: "Never. A row is made from one of these two kinds."},
		{Key: "binding", Label: "Binding", Type: tables.TypeString, Filter: tables.FilterText, Sort: true, Help: "The name of the binding.",
			Source: "metadata.name of the RoleBinding or ClusterRoleBinding.", Unknown: "Never. Every Kubernetes object has a name."},
	}
	for _, a := range vmaccess.Actions() {
		cols = append(cols, tables.Column{Key: a.Key, Label: a.Label, Type: tables.TypeBadge, Default: accessDefault[a.Key], Filter: tables.FilterEnum, Sort: true,
			Help:    a.Help + " yes: a rule gives it for every VM. named VMs only: only rules with resourceNames give it. no: the role's rules do not. Empty: not known, and the reason column says why.",
			Source:  "Worked out from the rules of the Role or ClusterRole the binding names: the verbs on the resource or subresource that this right needs.",
			Unknown: "A dash when the rules of the role could not be read: the role could not be listed with the user's rights, the cluster does not serve it, or the binding names a kind of role other than Role or ClusterRole. The Reason column says why. A role that does not exist gives \"no\", not a dash."})
	}
	cols = append(cols,
		tables.Column{Key: "flags", Label: "Flags", Type: tables.TypeString, Default: true, Filter: tables.FilterText, Sort: true,
			Help:   "Rights over every resource, a wildcard rule covering kubevirt.io, a KubeVirt role by name, or a group that reaches everyone signed in.",
			Source: "Worked out from the role's rules (a rule with a star for group, resource and verb, a star that reaches kubevirt.io, a role named kubevirt.io:admin, edit or view) and from the subject (a broad group that reaches everyone).", Unknown: "A dash when none of these applies. That is the usual case and does not mean something could not be read."},
		tables.Column{Key: "reason", Label: "Reason", Type: tables.TypeString, Default: true, Filter: tables.FilterText, Sort: true,
			Help:   "Why the rights are not known, that the role does not exist, or that an aggregated role is behind. Empty otherwise.",
			Source: "Worked out when the role is looked up: a role that could not be listed, a role that does not exist, a role of an unknown kind, or an aggregated ClusterRole whose selected roles have rules the cluster has not copied into it.", Unknown: "A dash when the role was read, exists and is not behind. That is the usual case."})
	return tables.Table{
		ID:      Access,
		Title:   "Who can do what",
		About:   "One row is one subject (a user, a group or a service account) named by one role binding, with the rights over VMs that the binding's role gives. It answers who may view, change, start, stop or open a console on VMs, from the role bindings the cluster holds.",
		Columns: cols,
		Needs:   snapshot.ResRoleBindings,
		Also:    []string{snapshot.ResClusterRoleBindings},
		Optional: []tables.Optional{
			{Resource: snapshot.ResRoles, Instead: "the rights of a Role are not known"},
			{Resource: snapshot.ResClusterRoles, Instead: "the rights of a ClusterRole are not known"},
		},
		Rows:       accessRows,
		Note:       accessNote,
		Unreadable: accessUnreadable,
	}
}

// accessUnreadable is the sentence for a snapshot with neither kind of binding: a recording that never listed them.
func accessUnreadable(s *snapshot.Snapshot) string {
	r := vmaccess.Assess(s)
	if r.RoleBindings.Read || r.ClusterBindings.Read {
		return ""
	}
	return "Not known: " + bindingsWhy(r) + ", so who can do what to the VMs is not known."
}

// bindingsWhy says why no binding could be read: one reason when both kinds share it, else both.
func bindingsWhy(r vmaccess.Result) string {
	for _, prefix := range []string{"the recording this inventory comes from never listed ", "your rights do not allow listing ", "the cluster does not serve "} {
		if strings.HasPrefix(r.RoleBindings.Why, prefix) && strings.HasPrefix(r.ClusterBindings.Why, prefix) {
			return prefix + snapshot.ResRoleBindings + " or " + snapshot.ResClusterRoleBindings
		}
	}
	return r.RoleBindings.Why + "; " + r.ClusterBindings.Why
}

func accessNote(s *snapshot.Snapshot) string {
	r := vmaccess.Assess(s)
	parts := []string{accessLeftOut}
	if !r.ClusterBindings.Read {
		parts = append(parts, "The cluster-wide bindings could not be read ("+r.ClusterBindings.Why+"), so a subject may hold rights in every namespace that this table does not show.")
	}
	if len(r.UnreadNamespaces) > 0 {
		parts = append(parts, fmt.Sprintf("The role bindings of %s could not be read: the rights in those namespaces are not known, and a namespace with no row is not known to have no access.", strings.Join(r.UnreadNamespaces, ", ")))
	}
	unknown := 0
	for _, e := range r.Entries {
		if !e.Known {
			unknown++
		}
	}
	if unknown > 0 {
		parts = append(parts, fmt.Sprintf("%s could not be read, so its rights are not known (the Reason column says why); an empty cell is not \"no\".", plural(unknown, "row's role", "rows' roles")))
	}
	parts = append(parts, r.Notes...)
	if r.NoVMRights > 0 {
		if r.NoVMRights == 1 {
			parts = append(parts, "1 binding was read that gives no right over VMs; it is not listed.")
		} else {
			parts = append(parts, fmt.Sprintf("%d bindings were read that give no right over VMs; they are not listed.", r.NoVMRights))
		}
	}
	return strings.Join(parts, " ")
}

func accessRows(s *snapshot.Snapshot) []tables.Row {
	if s == nil {
		return nil
	}
	var rows []tables.Row
	for _, e := range vmaccess.Assess(s).Entries {
		c := map[string]tables.Cell{
			"namespace": e.Scope, "subjectKind": e.SubjectKind, "subject": e.Subject, "subjectNamespace": nilIfEmpty(e.SubjectNamespace),
			"role": e.Role, "roleKind": e.RoleKind, "grantedBy": e.GrantedBy, "binding": e.Binding,
			"flags": nilIfEmpty(strings.Join(e.Flags, ", ")), "reason": nilIfEmpty(e.Reason),
		}
		for _, a := range vmaccess.Actions() {
			c[a.Key] = nil
			if g, ok := e.Rights[a.Key]; ok {
				c[a.Key] = g
			}
		}
		rows = append(rows, tables.Row{ID: strings.Join([]string{e.Scope, e.GrantedBy, e.Binding, e.SubjectKind, e.Subject, e.SubjectNamespace}, "/"), Cells: c})
	}
	return rows
}

// subjectKey identifies one subject whatever bindings name it.
func subjectKey(e vmaccess.Entry) string {
	return e.SubjectKind + "/" + e.SubjectNamespace + "/" + e.Subject
}

func buildAccess(s *snapshot.Snapshot) Report {
	r := Report{}
	a := vmaccess.Assess(s)
	var missing []string
	if !a.RoleBindings.Read {
		missing = append(missing, a.RoleBindings.Why)
	}
	if !a.ClusterBindings.Read {
		missing = append(missing, a.ClusterBindings.Why)
	}
	unknownBindings, unknownCluster := map[string]bool{}, map[string]bool{}
	for _, e := range a.Entries {
		if !e.Known {
			unknownBindings[e.GrantedBy+"/"+e.Scope+"/"+e.Binding] = true
			if e.ClusterWide {
				unknownCluster[e.Binding] = true
			}
		}
	}
	// A count is shown only when everything it rests on was read: a count that leaves out what could not be read
	// would be taken for the whole.
	why := func(clusterOnly bool) string {
		switch {
		case clusterOnly && !a.ClusterBindings.Read:
			return "Not known: " + a.ClusterBindings.Why + "."
		case clusterOnly && len(unknownCluster) > 0:
			return fmt.Sprintf("%s have roles that could not be read, so the count could be higher.", plural(len(unknownCluster), "cluster binding", "cluster bindings"))
		case clusterOnly:
			return ""
		case len(missing) == 2:
			return "Not known: " + bindingsWhy(a) + "."
		case len(missing) == 1:
			return "Not known: " + missing[0] + "."
		case len(unknownBindings) > 0:
			return fmt.Sprintf("%s have roles that could not be read, so the count could be higher.", plural(len(unknownBindings), "binding", "bindings"))
		case len(a.UnreadNamespaces) > 0:
			return fmt.Sprintf("The role bindings of %s could not be read, so the count could be higher.", strings.Join(a.UnreadNamespaces, ", "))
		}
		return ""
	}
	reason := why(false)
	count := func(id, label string, clusterOnly bool, only func(vmaccess.Entry) bool) Card {
		if why := why(clusterOnly); why != "" {
			return unknownCard(id, label, why)
		}
		seen := map[string]bool{}
		for _, e := range a.Entries {
			if only(e) && (!clusterOnly || e.ClusterWide) {
				seen[subjectKey(e)] = true
			}
		}
		return countCard(id, label, len(seen))
	}
	some := func(e vmaccess.Entry) bool {
		for _, g := range e.Rights {
			if g != vmaccess.No {
				return true
			}
		}
		return false
	}
	can := func(action string) func(vmaccess.Entry) bool {
		return func(e vmaccess.Entry) bool { return e.Rights[action] == vmaccess.Yes }
	}
	notKnown := countCard("notknown", "Bindings whose rights are not known", len(unknownBindings))
	if len(missing) == 2 {
		notKnown = unknownCard("notknown", notKnown.Label, "Not known: "+bindingsWhy(a)+".")
	}
	r.Summary.Cards = []Card{
		count("subjects", "Subjects with rights over VMs", false, some),
		count("delete", "Subjects who can delete VMs", false, can("delete")),
		count("console", "Subjects who can open a console", false, func(e vmaccess.Entry) bool {
			return e.Rights["console"] == vmaccess.Yes || e.Rights["vnc"] == vmaccess.Yes
		}),
		count("clusterwide", "Subjects with rights in every namespace", true, some),
		notKnown,
	}
	if len(missing) == 2 {
		r.Sentences = []string{"Who can do what to the VMs is not known: no role binding could be read."}
		return r
	}
	subjects := map[string]bool{}
	for _, e := range a.Entries {
		if some(e) {
			subjects[subjectKey(e)] = true
		}
	}
	readThrough := plural(a.BindingsRead, "binding", "bindings")
	switch {
	case reason == "":
		r.Sentences = []string{fmt.Sprintf("%s hold rights over VMs through the %s VirtLens could read.", plural(len(subjects), "subject", "subjects"), readThrough)}
	case len(subjects) == 0:
		// "0 subjects" would read as no one having access when part of the answer could not be read.
		r.Sentences = []string{fmt.Sprintf("No subject was found with rights over VMs through the %s VirtLens could read, and some bindings could not be fully read: %s", readThrough, strings.TrimPrefix(reason, "Not known: "))}
	default:
		r.Sentences = []string{fmt.Sprintf("%s hold rights over VMs through the %s VirtLens could read, and some bindings could not be fully read: %s", plural(len(subjects), "subject", "subjects"), readThrough, strings.TrimPrefix(reason, "Not known: "))}
	}
	if reason != "" {
		r.Sentences = append(r.Sentences, "Some of what is not known is listed in the notes, so the people named here are not everyone who has access.")
	}
	var broad []string
	for _, e := range a.Entries {
		if e.ClusterWide && !vmaccess.PlatformSubject(e) && (e.Rights["delete"] == vmaccess.Yes || e.Rights["console"] == vmaccess.Yes || e.ClusterAdmin) && !slices.Contains(broad, e.Subject) {
			broad = append(broad, e.Subject)
		}
	}
	sort.Strings(broad)
	if len(broad) > 0 {
		names := ""
		switch {
		case len(broad) > 3:
			names = strings.Join(broad[:3], ", ") + fmt.Sprintf(" and %d more", len(broad)-3)
		case len(broad) > 1:
			names = strings.Join(broad[:len(broad)-1], ", ") + " and " + broad[len(broad)-1]
		default:
			names = broad[0]
		}
		r.Sentences = append(r.Sentences, "Subjects with rights to delete VMs, open a console or do anything, in every namespace, include "+names+" (the platform's own are left out).")
	}
	if reason == "" {
		list := List{ID: "rights", Title: "Subjects who hold each right"}
		for _, act := range vmaccess.Actions() {
			seen := map[string]bool{}
			for _, e := range a.Entries {
				if e.Rights[act.Key] == vmaccess.Yes {
					seen[subjectKey(e)] = true
				}
			}
			list.Rows = append(list.Rows, ListRow{Label: act.Label, Value: int64(len(seen))})
		}
		r.Summary.Lists = []List{list}
	}
	return r
}
