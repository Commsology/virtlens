package nodefailure

import (
	"fmt"
	"sort"
	"strings"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// nhcView is a NodeHealthCheck with the workers its selector matches.
type nhcView struct {
	check    Check
	selected map[string]bool
	// err names what stopped the selector being read: an operator a label selector does not have.
	err string
}

func (v nhcView) selects(worker string) bool { return v.selected[worker] }

func newNHC(o snapshot.Object, workers []snapshot.Object, on map[string][]VMRef) nhcView {
	c := Check{Kind: KindNHC, Name: o.Str("metadata", "name"), State: o.Str("status", "phase")}
	sel := o.Map("spec", "selector")
	c.Selector = selectorText(sel)
	c.Unhealthy = unhealthyText(o.List("spec", "unhealthyConditions"), "duration")
	c.Threshold = thresholdText(o)
	c.Remediator = remediatorText(o)
	if n, ok := o.Int("status", "observedNodes"); ok {
		c.Observed = &n
	}
	if n, ok := o.Int("status", "healthyNodes"); ok {
		c.Healthy = &n
	}
	for _, u := range o.List("status", "unhealthyNodes") {
		if len(u.List("remediations")) > 0 {
			c.Remediating++
		}
	}
	if c.State == "Disabled" {
		for _, cond := range o.List("status", "conditions") {
			if cond.Str("type") == "Disabled" && cond.Str("status") == "True" && cond.Str("message") != "" {
				c.Why = cond.Str("message")
			}
		}
	}
	if c.Why == "" && c.State != "Enabled" && c.State != "Remediating" {
		c.Why = o.Str("status", "reason")
	}
	v := nhcView{check: c, selected: map[string]bool{}}
	for _, n := range workers {
		ok, err := matches(sel, n.Map("metadata", "labels"))
		if err != "" {
			v.err = err
			v.check.Workers = nil
			return v
		}
		if ok {
			name := n.Str("metadata", "name")
			v.selected[name] = true
			v.check.Workers = append(v.check.Workers, name)
			v.check.VMs += len(on[name])
		}
	}
	return v
}

func machineCheck(o snapshot.Object) Check {
	return Check{Kind: KindMHC, Name: o.Str("metadata", "name"), Namespace: o.Str("metadata", "namespace"),
		Selector:  selectorText(o.Map("spec", "selector")),
		Unhealthy: unhealthyText(o.List("spec", "unhealthyConditions"), "timeout"),
		Threshold: thresholdText(o), Remediator: remediatorText(o)}
}

func values(e snapshot.Object) []string {
	var out []string
	l, _ := e["values"].([]any)
	for _, v := range l {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// matches evaluates a Kubernetes label selector against a node's labels. err is set for an operator
// a label selector does not have. An empty selector selects every node: the operator's own type says
// this is what an existing check with none does.
func matches(sel, labels snapshot.Object) (bool, string) {
	for k, want := range sel.Map("matchLabels") {
		if got, ok := labels[k]; !ok || got != want {
			return false, ""
		}
	}
	for _, e := range sel.List("matchExpressions") {
		key, op := e.Str("key"), e.Str("operator")
		got, present := labels[key].(string)
		in := false
		for _, v := range values(e) {
			if present && v == got {
				in = true
			}
		}
		switch op {
		case "In":
			if !in {
				return false, ""
			}
		case "NotIn":
			if in {
				return false, ""
			}
		case "Exists":
			if _, has := labels[key]; !has {
				return false, ""
			}
		case "DoesNotExist":
			if _, has := labels[key]; has {
				return false, ""
			}
		default:
			return false, "operator " + op
		}
	}
	return true, ""
}

// selectorText writes a label selector as a person reads one.
func selectorText(sel snapshot.Object) string {
	var parts []string
	labels := sel.Map("matchLabels")
	keys := make([]string, 0, len(labels))
	for k := range labels {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		parts = append(parts, fmt.Sprintf("%s=%v", k, labels[k]))
	}
	for _, e := range sel.List("matchExpressions") {
		key, vals := e.Str("key"), strings.Join(values(e), ", ")
		switch e.Str("operator") {
		case "In":
			parts = append(parts, fmt.Sprintf("%s in (%s)", key, vals))
		case "NotIn":
			parts = append(parts, fmt.Sprintf("%s not in (%s)", key, vals))
		case "Exists":
			parts = append(parts, key)
		case "DoesNotExist":
			parts = append(parts, "!"+key)
		default:
			parts = append(parts, fmt.Sprintf("%s %s (%s)", key, e.Str("operator"), vals))
		}
	}
	if len(parts) == 0 {
		return "all nodes"
	}
	return strings.Join(parts, ", ")
}

func unhealthyText(conds []snapshot.Object, durationKey string) string {
	var parts []string
	for _, c := range conds {
		parts = append(parts, fmt.Sprintf("%s=%s for %s", c.Str("type"), c.Str("status"), c.Str(durationKey)))
	}
	return strings.Join(parts, "; ")
}

func thresholdText(o snapshot.Object) string {
	var parts []string
	if v, ok := o.Map("spec")["minHealthy"]; ok && v != nil {
		parts = append(parts, fmt.Sprintf("min healthy %v", v))
	}
	if v, ok := o.Map("spec")["maxUnhealthy"]; ok && v != nil {
		parts = append(parts, fmt.Sprintf("max unhealthy %v", v))
	}
	return strings.Join(parts, "; ")
}

// remediatorText names the kind of template a check creates its remediation from, in the order
// an escalating check tries them.
func remediatorText(o snapshot.Object) string {
	if steps := o.List("spec", "escalatingRemediations"); len(steps) > 0 {
		sort.SliceStable(steps, func(i, j int) bool {
			a, _ := steps[i].Int("order")
			b, _ := steps[j].Int("order")
			return a < b
		})
		var kinds []string
		for _, s := range steps {
			kinds = append(kinds, s.Str("remediationTemplate", "kind"))
		}
		return strings.Join(kinds, ", then ")
	}
	return o.Str("spec", "remediationTemplate", "kind")
}
