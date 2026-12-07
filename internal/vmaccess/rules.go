package vmaccess

import (
	"slices"
	"strings"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// rule is one PolicyRule of a Role or ClusterRole. A rule with no resources (a non-resource URL rule) gives no right
// over any object, and matches nothing here.
type rule struct{ groups, resources, names, verbs []string }

func rulesOf(o snapshot.Object) []rule {
	var out []rule
	for _, r := range o.List("rules") {
		out = append(out, rule{groups: strs(r, "apiGroups"), resources: strs(r, "resources"), names: strs(r, "resourceNames"), verbs: strs(r, "verbs")})
	}
	return out
}

func strs(o snapshot.Object, key string) []string {
	var out []string
	if v, ok := o[key].([]any); ok {
		for _, e := range v {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
	}
	return out
}

func (r rule) equal(o rule) bool {
	return slices.Equal(r.groups, o.groups) && slices.Equal(r.resources, o.resources) && slices.Equal(r.names, o.names) && slices.Equal(r.verbs, o.verbs)
}

// matches follows the Kubernetes RBAC authorizer for a request with no object name: the verb and the group are the
// rule's or "*", and the resource is "*", the resource written with its subresource, or "*/<subresource>". Nothing
// else is a wildcard: "virtualmachines/*" matches no request.
func (r rule) matches(group, resource, verb string) bool {
	if !slices.Contains(r.verbs, "*") && !slices.Contains(r.verbs, verb) {
		return false
	}
	if !slices.Contains(r.groups, "*") && !slices.Contains(r.groups, group) {
		return false
	}
	_, sub, _ := strings.Cut(resource, "/")
	for _, have := range r.resources {
		if have == "*" || have == resource {
			return true
		}
		if sub != "" && have == "*/"+sub {
			return true
		}
	}
	return false
}

// Grades, as numbers, so that a requirement made of several can take the least or the most.
const (
	gradeNo = iota
	gradeNamed
	gradeYes
)

// gradeOf grades one (group, resource, verb) against the rules. A rule without resourceNames gives the right for every
// VM; one with them, for those VMs only, and never for create (the name of a new object is not known when it is
// asked) or deletecollection.
func gradeOf(rules []rule, group, resource, verb string) int {
	best := gradeNo
	for _, r := range rules {
		if !r.matches(group, resource, verb) {
			continue
		}
		switch {
		case len(r.names) == 0:
			return gradeYes
		case verb != "create" && verb != "deletecollection":
			best = gradeNamed
		}
	}
	return best
}

type req struct{ group, resource, verb string }

// action is one right VirtLens reports: the requirements and whether all must hold or any.
type action struct {
	key, label, help string
	all              bool
	reqs             []req
}

const (
	kubevirt     = "kubevirt.io"
	subresources = "subresources.kubevirt.io"
)

func vm(verb string) req        { return req{kubevirt, "virtualmachines", verb} }
func sub(r, verb string) req    { return req{subresources, r, verb} }
func updateSub(r string) []req  { return []req{sub(r, "update")} }
func getSub(rs ...string) []req { return mapReqs(rs, "get") }
func mapReqs(rs []string, verb string) []req {
	var out []req
	for _, r := range rs {
		out = append(out, sub(r, verb))
	}
	return out
}

var actions = []action{
	{key: "view", label: "View", all: true, reqs: []req{vm("get"), vm("list")},
		help: "Read VMs: get and list on virtualmachines. Both are needed."},
	{key: "create", label: "Create", reqs: []req{vm("create")},
		help: "Create VMs. A rule limited to named VMs never gives this, because the name of a new VM is not known when it is asked."},
	{key: "change", label: "Change", reqs: []req{vm("update"), vm("patch")},
		help: "Edit VMs: update or patch on virtualmachines. Editing a VM's run strategy also starts or stops it."},
	{key: "delete", label: "Delete", reqs: []req{vm("delete"), vm("deletecollection")},
		help: "Delete VMs: delete or deletecollection on virtualmachines."},
	{key: "start", label: "Start", reqs: updateSub("virtualmachines/start"), help: "The start subresource (update on virtualmachines/start in subresources.kubevirt.io)."},
	{key: "stop", label: "Stop", reqs: updateSub("virtualmachines/stop"), help: "The stop subresource (update on virtualmachines/stop)."},
	{key: "restart", label: "Restart", reqs: updateSub("virtualmachines/restart"), help: "The restart subresource (update on virtualmachines/restart)."},
	{key: "migrate", label: "Migrate", reqs: []req{sub("virtualmachines/migrate", "update"), {kubevirt, "virtualmachineinstancemigrations", "create"}},
		help: "Start a live migration: the migrate subresource (update on virtualmachines/migrate), or creating a VirtualMachineInstanceMigration. KubeVirt's admin and edit roles give neither; its kubevirt.io:migrate role does."},
	{key: "pause", label: "Pause", reqs: updateSub("virtualmachineinstances/pause"), help: "The pause subresource of a running VM (update on virtualmachineinstances/pause)."},
	{key: "console", label: "Console", reqs: getSub("virtualmachineinstances/console"), help: "The serial console of a running VM (get on virtualmachineinstances/console)."},
	{key: "vnc", label: "VNC", reqs: getSub("virtualmachineinstances/vnc"), help: "The graphical console of a running VM (get on virtualmachineinstances/vnc)."},
	{key: "portforward", label: "Port forward", reqs: getSub("virtualmachineinstances/portforward", "virtualmachines/portforward"),
		help: "Forward a port to a VM (get on virtualmachineinstances/portforward or virtualmachines/portforward)."},
	{key: "dataVolumes", label: "Change DataVolumes", reqs: []req{{"cdi.kubevirt.io", "datavolumes", "create"}, {"cdi.kubevirt.io", "datavolumes", "update"}, {"cdi.kubevirt.io", "datavolumes", "patch"}, {"cdi.kubevirt.io", "datavolumes", "delete"}},
		help: "Create, change or delete DataVolumes (cdi.kubevirt.io)."},
	{key: "snapshots", label: "Take snapshots", reqs: []req{{"snapshot.kubevirt.io", "virtualmachinesnapshots", "create"}},
		help: "Create VM snapshots (snapshot.kubevirt.io)."},
}

// Action is one right as a column of the access table.
type Action struct{ Key, Label, Help string }

// Actions lists the rights in column order.
func Actions() []Action {
	out := make([]Action, 0, len(actions))
	for _, a := range actions {
		out = append(out, Action{Key: a.key, Label: a.label, Help: a.help})
	}
	return out
}

// rights holds the grade of each action, by key.
type rights map[string]int

func noRights() rights { return evaluate(nil) }

func evaluate(rules []rule) rights {
	out := rights{}
	for _, a := range actions {
		g := gradeNo
		if a.all {
			g = gradeYes
		}
		for _, r := range a.reqs {
			x := gradeOf(rules, r.group, r.resource, r.verb)
			if a.all {
				g = min(g, x)
			} else {
				g = max(g, x)
			}
		}
		out[a.key] = g
	}
	return out
}

// none reports that no action is given even for named VMs.
func (r rights) none() bool {
	for _, g := range r {
		if g != gradeNo {
			return false
		}
	}
	return true
}

func (r rights) grades() map[string]string {
	out := make(map[string]string, len(r))
	for k, g := range r {
		out[k] = [...]string{No, Named, Yes}[g]
	}
	return out
}

// roleFlags are what a role's rules say beyond the rights above.
type roleFlags struct{ wildcard, clusterAdmin bool }

func (f roleFlags) any() bool { return f.wildcard || f.clusterAdmin }

func isKubeVirtGroup(g string) bool { return g == kubevirt || strings.HasSuffix(g, "."+kubevirt) }

func flagsOf(rules []rule) roleFlags {
	var f roleFlags
	for _, r := range rules {
		starGroup, starResource, starVerb := slices.Contains(r.groups, "*"), slices.Contains(r.resources, "*"), slices.Contains(r.verbs, "*")
		if starGroup && starResource && starVerb {
			f.clusterAdmin, f.wildcard = true, true
		}
		if starGroup && starResource {
			f.wildcard = true
		}
		if slices.ContainsFunc(r.groups, isKubeVirtGroup) && (starResource || starVerb) {
			f.wildcard = true
		}
	}
	return f
}

// kubeVirtRoles are the roles KubeVirt installs for people, named in the flags.
var kubeVirtRoles = []string{"kubevirt.io:admin", "kubevirt.io:edit", "kubevirt.io:view", "kubevirt.io:migrate"}

func (f roleFlags) names(role string) []string {
	var out []string
	switch {
	case f.clusterAdmin:
		out = append(out, "rights over every resource")
	case f.wildcard:
		out = append(out, "wildcard rule covering kubevirt.io")
	}
	if slices.Contains(kubeVirtRoles, role) {
		out = append(out, "role "+role)
	}
	return out
}
