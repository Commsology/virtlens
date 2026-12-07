package backupcover

import (
	"path"
	"strings"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// tri is a yes, a no, or a case VirtLens cannot decide. An undecided answer never
// becomes a yes or a no: the VM it concerns is shown as not known.
type tri int

const (
	no tri = iota
	yes
	maybe
)

func and(a, b tri) tri {
	switch {
	case a == no || b == no:
		return no
	case a == maybe || b == maybe:
		return maybe
	}
	return yes
}

func not(a tri) tri {
	switch a {
	case yes:
		return no
	case no:
		return yes
	}
	return maybe
}

// any is yes when one is, else maybe when one is, else no.
func anyOf(l []tri) tri {
	out := no
	for _, t := range l {
		switch t {
		case yes:
			return yes
		case maybe:
			out = maybe
		}
	}
	return out
}

// strings reads a list of strings at the key of a spec.
func stringsAt(spec snapshot.Object, key string) []string {
	l, _ := spec[key].([]any)
	var out []string
	for _, e := range l {
		if s, ok := e.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// spec is a backup's selection, as Velero reads it: which namespaces, which resources and
// which labels. It is the "spec" of a Backup and the "template" of a Schedule.
type spec struct {
	includedNS, excludedNS []string
	// resource is whether the VM objects themselves are selected by the resource lists: the same
	// for every VM, so it is worked out once.
	resource tri
	labels   func(map[string]string) tri
	nsCache  map[string]tri
}

func parseSpec(o snapshot.Object) *spec {
	s := &spec{includedNS: stringsAt(o, "includedNamespaces"), excludedNS: stringsAt(o, "excludedNamespaces"), nsCache: map[string]tri{}}
	s.resource = and(and(resourceIncluded(stringsAt(o, "includedResources")), resourceIncluded(stringsAt(o, "includedNamespaceScopedResources"))),
		not(or2(resourceExcluded(stringsAt(o, "excludedResources")), resourceExcluded(stringsAt(o, "excludedNamespaceScopedResources")))))
	sel, _ := o["labelSelector"].(map[string]any)
	or, _ := o["orLabelSelectors"].([]any)
	s.labels = func(l map[string]string) tri {
		out := yes
		if len(sel) > 0 {
			out = and(out, selectorMatches(sel, l))
		}
		if len(or) > 0 {
			var each []tri
			for _, e := range or {
				m, _ := e.(map[string]any)
				each = append(each, selectorMatches(m, l))
			}
			out = and(out, anyOf(each))
		}
		return out
	}
	return s
}

// resourceExcluded is whether an exclude list names VMs: an empty list excludes nothing.
func resourceExcluded(list []string) tri {
	if len(list) == 0 {
		return no
	}
	return resourceListed(list)
}

func or2(a, b tri) tri { return anyOf([]tri{a, b}) }

// vmResources are the names Velero accepts for the VirtualMachine resource.
var vmResources = map[string]bool{
	"virtualmachines": true, "virtualmachines.kubevirt.io": true, "virtualmachine": true, "virtualmachine.kubevirt.io": true, "vm": true, "vms": true,
}

// resourceMatches says whether one entry of a resource list names VirtualMachines. Velero allows a lone
// star and no other pattern in a resource list, so any other pattern is one VirtLens cannot decide.
func resourceMatches(entry string) tri {
	switch {
	case entry == "*":
		return yes
	case strings.ContainsAny(entry, "*?[]{}!\\"):
		return maybe
	case vmResources[strings.ToLower(entry)]:
		return yes
	}
	return no
}

// resourceIncluded is whether an include list lets VMs through: an empty list lets everything through.
func resourceIncluded(list []string) tri {
	if len(list) == 0 {
		return yes
	}
	return resourceListed(list)
}

// resourceListed is whether any entry of the list names VMs.
func resourceListed(list []string) tri {
	var each []tri
	for _, e := range list {
		each = append(each, resourceMatches(e))
	}
	return anyOf(each)
}

// namespaceMatches says whether one entry of a namespace list matches the namespace. A name matches
// itself; a pattern of * ? and [ ] matches as a glob; other pattern characters VirtLens cannot decide.
func namespaceMatches(entry, ns string) tri {
	switch {
	case entry == ns:
		return yes
	case strings.ContainsAny(entry, "{}!\\"):
		return maybe
	case strings.ContainsAny(entry, "*?["):
		ok, err := path.Match(entry, ns)
		switch {
		case err != nil:
			return maybe
		case ok:
			return yes
		}
	}
	return no
}

func (s *spec) namespace(ns string) tri {
	if t, ok := s.nsCache[ns]; ok {
		return t
	}
	inc := yes
	if len(s.includedNS) > 0 {
		var each []tri
		for _, e := range s.includedNS {
			each = append(each, namespaceMatches(e, ns))
		}
		inc = anyOf(each)
	}
	exc := no
	var each []tri
	for _, e := range s.excludedNS {
		each = append(each, namespaceMatches(e, ns))
	}
	if len(each) > 0 {
		exc = anyOf(each)
	}
	t := and(inc, not(exc))
	s.nsCache[ns] = t
	return t
}

// selects says whether the spec selects the VM of the namespace with the labels.
func (s *spec) selects(ns string, labels map[string]string) tri {
	t := s.namespace(ns)
	if t == no {
		return no
	}
	t = and(t, s.resource)
	if t == no {
		return no
	}
	return and(t, s.labels(labels))
}

// selectorMatches is a Kubernetes label selector against a set of labels. An operator it does not
// know is undecided.
func selectorMatches(sel map[string]any, labels map[string]string) tri {
	out := yes
	if ml, ok := sel["matchLabels"].(map[string]any); ok {
		for k, v := range ml {
			want, _ := v.(string)
			if have, present := labels[k]; !present || have != want {
				out = no
			}
		}
	}
	exprs, _ := sel["matchExpressions"].([]any)
	for _, e := range exprs {
		m, _ := e.(map[string]any)
		key, _ := m["key"].(string)
		op, _ := m["operator"].(string)
		var values []string
		if l, ok := m["values"].([]any); ok {
			for _, v := range l {
				if s, ok := v.(string); ok {
					values = append(values, s)
				}
			}
		}
		have, present := labels[key]
		in := false
		for _, v := range values {
			if v == have {
				in = true
			}
		}
		var t tri
		switch op {
		case "In":
			t = boolTri(present && in)
		case "NotIn":
			t = boolTri(!present || !in)
		case "Exists":
			t = boolTri(present)
		case "DoesNotExist":
			t = boolTri(!present)
		default:
			t = maybe
		}
		out = and(out, t)
	}
	return out
}

func boolTri(b bool) tri {
	if b {
		return yes
	}
	return no
}
