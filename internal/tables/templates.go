package tables

import (
	"regexp"
	"sort"
	"strings"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// templatesTable is "templates" in data-model.md: OpenShift VM templates, and the
// instance types and preferences that size and configure a VM the newer way.
func templatesTable() Table {
	return Table{
		ID:      "templates",
		Title:   "Templates and instance types",
		About:   "One row per OpenShift Template, instance type, cluster instance type, preference or cluster preference that the cluster holds. It shows what a VM can be built from and how many VMs use each.",
		RVSheet: "vTemplate",
		Columns: []Column{
			{Key: "name", Search: SearchText, Label: "Name", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The object's name.",
				Source:  "metadata.name of the object.",
				Unknown: "Never. Every object has a name."},
			{Key: "kind", Label: "Kind", Type: TypeBadge, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "Template (an OpenShift Template for a VM), Instance type or Cluster instance type (a size), Preference or Cluster preference (guest settings). The cluster ones are not in a namespace.",
				Source:  "Set by the resource the row is read from: Template, VirtualMachineClusterInstancetype, VirtualMachineInstancetype, VirtualMachineClusterPreference or VirtualMachinePreference.",
				Unknown: "Never. Every row comes from one of those five resources."},
			{Key: "namespace", Search: SearchText, Label: "Namespace", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "Empty for a cluster instance type or cluster preference.",
				Source:  "metadata.namespace of the object.",
				Unknown: "A cluster instance type and a cluster preference are not in a namespace, so the cell is not known for them."},
			{Key: "vcpus", Label: "vCPUs", Type: TypeInt, Default: true, Filter: FilterRange, Sort: true,
				Help:    "A template's sockets x cores x threads, or an instance type's guest CPUs. Empty for a preference, and for a template that has no VM in it.",
				Source:  "Template: the VirtualMachine object inside the template's objects list, spec.template.spec.domain.cpu sockets x cores x threads, where a part that is not set counts as 1. Instance type: spec.cpu.guest.",
				Unknown: "Not known for a preference. Not known for a template that holds no VirtualMachine object or whose cpu sets none of sockets, cores and threads. Not known for an instance type whose spec.cpu.guest is missing or 0."},
			{Key: "memory", Label: "Memory", Type: TypeBytes, Unit: "bytes", Default: true, Filter: FilterRange, Sort: true,
				Help:    "The guest memory. A template's can be a parameter, and then it is the parameter's default. Empty for a preference.",
				Source:  "Template: the same VirtualMachine's spec.template.spec.domain.memory.guest, else spec.template.spec.domain.resources.requests.memory. A value written as ${NAME} is replaced by the default value of that parameter in the template's parameters list. Instance type: spec.memory.guest.",
				Unknown: "Not known for a preference. Not known for a template that holds no VirtualMachine object, or whose memory is missing, is 0, cannot be read as a quantity or names a parameter that has no value. Not known for an instance type whose spec.memory.guest is missing or 0."},
			{Key: "os", Label: "OS", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "A template's operating system, from its os.template.kubevirt.io labels. A preference's os-type label.",
				Source:  "Template: the first annotation, in key order, that starts with name.os.template.kubevirt.io/ and has a value; else the part after os.template.kubevirt.io/ in the first label that starts with it. Preference: the label instancetype.kubevirt.io/os-type. An instance type has no operating system.",
				Unknown: "Not known when none of those is present. Always not known for an instance type or a cluster instance type."},
			{Key: "workload", Label: "Workload", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "A template's workload.template.kubevirt.io label (server, desktop, highperformance), or an instance type's class.",
				Source:  "Template: the part after workload.template.kubevirt.io/ in the first label, in key order, that starts with it. Instance type: the label instancetype.kubevirt.io/class.",
				Unknown: "Not known when the label is missing. Always not known for a preference."},
			{Key: "flavor", Label: "Flavor", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "A template's flavor.template.kubevirt.io label (tiny, small, medium...), or an instance type's size label.",
				Source:  "Template: the part after flavor.template.kubevirt.io/ in the first label, in key order, that starts with it. Instance type: the label instancetype.kubevirt.io/size.",
				Unknown: "Not known when the label is missing. Always not known for a preference."},
			{Key: "usedBy", Label: "Used by", Type: TypeInt, Default: true, Filter: FilterRange, Sort: true,
				Help:    "VMs that name this template, instance type or preference. Needs the right to read the VMs of every namespace; empty without it.",
				Source:  "Counts the VirtualMachines that name the object. Template: the VM labels vm.kubevirt.io/template and vm.kubevirt.io/template.namespace. Instance type and preference: spec.instancetype and spec.preference of the VM, by name and kind; no kind or a cluster kind means the cluster object, and the namespaced kind means the object in the VM's own namespace.",
				Unknown: "Not known when VirtLens could not read the VMs of every namespace, because the count would then be too low. When the VMs were all read and none uses the object, the cell shows 0."},
			{Key: "deprecated", Label: "Deprecated", Type: TypeBadge, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "Yes when the object carries the deprecated annotation. A deprecated template or instance type still works but is going away.",
				Source:  "Template: the annotation template.kubevirt.io/deprecated equal to true. Instance type and preference: the annotation instancetype.kubevirt.io/deprecated equal to true. Yes when it is, otherwise No.",
				Unknown: "Never. An object without the annotation is shown as No."},
			{Key: "created", Label: "Created", Type: TypeTime, Filter: FilterNone, Sort: true,
				Help:    "When the object was created.",
				Source:  "metadata.creationTimestamp of the object.",
				Unknown: "Not known when the object has no creation time or the time cannot be read."},
		},
		Needs: snapshot.ResTemplates,
		Also:  []string{snapshot.ResInstancetypes, snapshot.ResClusterInstancetypes, snapshot.ResPreferences, snapshot.ResClusterPreferences},
		Rows:  templateRows,
	}
}

// Kinds of row, in display order, with the id prefix and the label of each.
var templateKinds = []struct{ prefix, label string }{
	{"Template", "Template"}, {"ClusterInstanceType", "Cluster instance type"}, {"InstanceType", "Instance type"},
	{"ClusterPreference", "Cluster preference"}, {"Preference", "Preference"},
}

var paramRef = regexp.MustCompile(`^\$\{([A-Za-z0-9_]+)\}$`)

// templateUsage counts the VMs that name each template, instance type and
// preference, keyed like the row ids.
func templateUsage(s *snapshot.Snapshot) map[string]int {
	out := map[string]int{}
	for _, vm := range s.VMs() {
		ns := vm.Str("metadata", "namespace")
		if name, tns := vm.Str("metadata", "labels", "vm.kubevirt.io/template"), vm.Str("metadata", "labels", "vm.kubevirt.io/template.namespace"); name != "" && tns != "" {
			out["Template/"+tns+"/"+name]++
		}
		for _, ref := range []struct{ field, cluster, namespaced, clusterKey, nsKey string }{
			{"instancetype", "VirtualMachineClusterInstancetype", "VirtualMachineInstancetype", "ClusterInstanceType", "InstanceType"},
			{"preference", "VirtualMachineClusterPreference", "VirtualMachinePreference", "ClusterPreference", "Preference"},
		} {
			name := vm.Str("spec", ref.field, "name")
			if name == "" {
				continue
			}
			switch vm.Str("spec", ref.field, "kind") {
			case "", ref.cluster:
				out[ref.clusterKey+"/"+name]++
			case ref.namespaced:
				out[ref.nsKey+"/"+ns+"/"+name]++
			}
		}
	}
	return out
}

func templateRows(s *snapshot.Snapshot) []Row {
	if s == nil {
		return nil
	}
	known := vmsReadable(s)
	usage := map[string]int{}
	if known {
		usage = templateUsage(s)
	}
	byKind := map[string][]Row{}
	add := func(kind string, o snapshot.Object, id string, cells map[string]Cell) {
		cells["name"] = o.Str("metadata", "name")
		cells["namespace"] = nilIfEmpty(o.Str("metadata", "namespace"))
		cells["created"] = timeCell(o.Str("metadata", "creationTimestamp"))
		cells["usedBy"] = countCell(known, usage[id])
		for _, k := range templateKinds {
			if k.prefix == kind {
				cells["kind"] = k.label
			}
		}
		byKind[kind] = append(byKind[kind], Row{ID: id, Cells: cells})
	}
	for _, o := range s.Of(snapshot.ResTemplates) {
		id := "Template/" + o.Str("metadata", "namespace") + "/" + o.Str("metadata", "name")
		cells := templateSize(o)
		cells["os"], cells["workload"], cells["flavor"] = templateOS(o), nilIfEmpty(labelSuffix(o, "workload.template.kubevirt.io/")), nilIfEmpty(labelSuffix(o, "flavor.template.kubevirt.io/"))
		cells["deprecated"] = yesOrNo(o.Str("metadata", "annotations", "template.kubevirt.io/deprecated") == "true")
		add("Template", o, id, cells)
	}
	for _, kind := range []struct{ res, prefix string }{{snapshot.ResClusterInstancetypes, "ClusterInstanceType"}, {snapshot.ResInstancetypes, "InstanceType"}} {
		for _, o := range s.Of(kind.res) {
			cells := map[string]Cell{"os": nil}
			if n, ok := o.Int("spec", "cpu", "guest"); ok && n > 0 {
				cells["vcpus"] = n
			}
			if b, ok := parseBytes(o.Str("spec", "memory", "guest")); ok && b > 0 {
				cells["memory"] = b
			}
			cells["workload"] = nilIfEmpty(o.Str("metadata", "labels", "instancetype.kubevirt.io/class"))
			cells["flavor"] = nilIfEmpty(o.Str("metadata", "labels", "instancetype.kubevirt.io/size"))
			cells["deprecated"] = yesOrNo(o.Str("metadata", "annotations", "instancetype.kubevirt.io/deprecated") == "true")
			add(kind.prefix, o, rowID(kind.prefix, o), cells)
		}
	}
	for _, kind := range []struct{ res, prefix string }{{snapshot.ResClusterPreferences, "ClusterPreference"}, {snapshot.ResPreferences, "Preference"}} {
		for _, o := range s.Of(kind.res) {
			cells := map[string]Cell{"os": nilIfEmpty(o.Str("metadata", "labels", "instancetype.kubevirt.io/os-type")),
				"deprecated": yesOrNo(o.Str("metadata", "annotations", "instancetype.kubevirt.io/deprecated") == "true")}
			add(kind.prefix, o, rowID(kind.prefix, o), cells)
		}
	}
	var rows []Row
	for _, k := range templateKinds {
		part := byKind[k.prefix]
		sort.SliceStable(part, func(i, j int) bool { return part[i].ID < part[j].ID })
		rows = append(rows, part...)
	}
	return rows
}

func rowID(prefix string, o snapshot.Object) string {
	if ns := o.Str("metadata", "namespace"); ns != "" {
		return prefix + "/" + ns + "/" + o.Str("metadata", "name")
	}
	return prefix + "/" + o.Str("metadata", "name")
}

func yesOrNo(b bool) string {
	if b {
		return "Yes"
	}
	return "No"
}

// templateSize reads the CPU and memory of the VM in a template. A value that is
// a parameter is the parameter's default.
func templateSize(o snapshot.Object) map[string]Cell {
	cells := map[string]Cell{"vcpus": nil, "memory": nil}
	var vm snapshot.Object
	for _, obj := range o.List("objects") {
		if obj.Str("kind") == "VirtualMachine" {
			vm = obj
			break
		}
	}
	if vm == nil {
		return cells
	}
	params := map[string]string{}
	for _, p := range o.List("parameters") {
		params[p.Str("name")] = p.Str("value")
	}
	resolve := func(v string) string {
		if m := paramRef.FindStringSubmatch(v); m != nil {
			return params[m[1]]
		}
		return v
	}
	domain := vm.Map("spec", "template", "spec", "domain")
	if n, ok := topologyProduct(domain.Map("cpu")); ok {
		cells["vcpus"] = n
	}
	mem := resolve(domain.Str("memory", "guest"))
	if mem == "" {
		mem = resolve(domain.Str("resources", "requests", "memory"))
	}
	if b, ok := parseBytes(mem); ok && b > 0 {
		cells["memory"] = b
	}
	return cells
}

// labelSuffix is the first, in key order, of the labels with the prefix, without it.
func labelSuffix(o snapshot.Object, prefix string) string {
	var keys []string
	for k := range o.Map("metadata", "labels") {
		if strings.HasPrefix(k, prefix) {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return ""
	}
	sort.Strings(keys)
	return strings.TrimPrefix(keys[0], prefix)
}

// templateOS is the template's own name for its OS (the name.os annotation), else
// the id in its first os.template.kubevirt.io label.
func templateOS(o snapshot.Object) Cell {
	var keys []string
	for k := range o.Map("metadata", "annotations") {
		if strings.HasPrefix(k, "name.os.template.kubevirt.io/") {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		if v := o.Str("metadata", "annotations", k); v != "" {
			return v
		}
	}
	return nilIfEmpty(labelSuffix(o, "os.template.kubevirt.io/"))
}
