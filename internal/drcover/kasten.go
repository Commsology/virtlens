package drcover

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// What Kasten says of one VM.
const (
	KNotInstalled = "Not installed"
	KPolicy       = "A policy selects it"
	KRestoreOnly  = "A restore point, and no policy selects it"
	KInactive     = "A policy selects it, but it takes no scheduled backups"
	KNone         = "No policy selects it"
	KUnknown      = "Not known"
)

// Kasten is what Kasten's policies and restore points say of one VM.
type Kasten struct {
	State, Why string
	// Policies are the policies that select the VM and that Kasten uses; a paused one and an on-demand one say so.
	Policies []string
	// LastRestore is the action time of the newest restore point that holds the VM, or its namespace.
	LastRestore  time.Time
	HasRestore   bool
	RestoreState string
	// Export is the profile an export action of the selecting policies names; "" when none has one.
	Export string
}

// Kasten's selector keys (docs.kasten.io, Policies API, 9.0.11).
const (
	keyAppNamespace = "k10.kasten.io/appNamespace"
	keyVMNamespace  = "k10.kasten.io/virtualMachineNamespace"
	keyVMRef        = "k10.kasten.io/virtualMachineRef"
	labelAppName    = "k10.kasten.io/appName"
	labelAppType    = "k10.kasten.io/appType"
)

// An answer to "does this policy select this VM": yes, no, or VirtLens cannot decide.
type verdict int

const (
	no verdict = iota
	yes
	maybe
)

type policy struct {
	name, validation string
	paused, backup   bool
	frequency        string
	exports          []string
	matchLabels      map[string]string
	expressions      []expression
}

type expression struct {
	key, operator string
	values        []string
}

type restorePoint struct {
	name, ns, appName, appType, state string
	at                                time.Time
	hasTime                           bool
}

type kastenIndex struct {
	policies      []*policy
	restorePoints []*restorePoint
	rpWhy         string // why restore points could not be read; "" when they were
}

func (a *Assessment) assessKasten(s *snapshot.Snapshot) {
	id := snapshot.ResKastenPolicies
	switch availability(s, id) {
	case neverListed:
		a.Kasten = Product{State: ProdNotKnown, Why: "Kasten's policies were not captured in this bundle, so Kasten is not known."}
		return
	case notServed:
		a.Kasten = Product{State: ProdNotInstalled, Why: "Kasten is not installed: the cluster does not serve " + id + "."}
		return
	case refused:
		a.Kasten = Product{State: ProdNotKnown, Why: s.NotListedBecause(id, "Your rights do not allow listing Kasten's policies") + ", so Kasten is not known."}
		return
	}
	a.Kasten = Product{State: ProdRead}
	x := &kastenIndex{}
	for _, o := range s.Of(id) {
		p := &policy{name: o.Str("metadata", "name"), validation: o.Str("status", "validation"), frequency: o.Str("spec", "frequency"), matchLabels: map[string]string{}}
		p.paused, _ = o.Map("spec")["paused"].(bool)
		for _, act := range o.List("spec", "actions") {
			switch act.Str("action") {
			case "backup":
				p.backup = true
			case "export":
				if n := act.Str("exportParameters", "profile", "name"); n != "" {
					p.exports = append(p.exports, n)
				}
			}
		}
		for k, v := range o.Map("spec", "selector", "matchLabels") {
			if str, ok := v.(string); ok {
				p.matchLabels[k] = str
			} else {
				p.matchLabels[k] = fmt.Sprint(v)
			}
		}
		for _, e := range o.List("spec", "selector", "matchExpressions") {
			ex := expression{key: e.Str("key"), operator: e.Str("operator")}
			vals, _ := e["values"].([]any)
			for _, v := range vals {
				if str, ok := v.(string); ok {
					ex.values = append(ex.values, str)
				}
			}
			p.expressions = append(p.expressions, ex)
		}
		x.policies = append(x.policies, p)
	}
	sort.Slice(x.policies, func(i, j int) bool { return x.policies[i].name < x.policies[j].name })
	switch availability(s, snapshot.ResKastenRestorePoints) {
	case neverListed:
		x.rpWhy = "Kasten's restore points were not captured in this bundle, so the newest restore point is not known."
	case notServed:
		x.rpWhy = "The cluster does not serve " + snapshot.ResKastenRestorePoints + ", so the newest restore point is not known."
	case refused:
		x.rpWhy = s.NotListedBecause(snapshot.ResKastenRestorePoints, "Your rights do not allow listing Kasten's restore points") + ", so the newest restore point is not known."
	default:
		for _, o := range s.Of(snapshot.ResKastenRestorePoints) {
			r := &restorePoint{name: o.Str("metadata", "name"), appName: o.Str("metadata", "labels", labelAppName), appType: o.Str("metadata", "labels", labelAppType), state: o.Str("status", "state")}
			r.ns = o.Str("metadata", "labels", keyAppNamespace)
			r.at, r.hasTime = parseTime(o.Str("status", "actionTime"))
			if !r.hasTime {
				r.at, r.hasTime = parseTime(o.Str("status", "scheduledTime"))
			}
			x.restorePoints = append(x.restorePoints, r)
		}
	}
	a.kasten = x
}

// starMatch matches a name against a pattern whose only wildcard is *. ok is false when the pattern uses another
// wildcard, which VirtLens does not decide.
func starMatch(pattern, name string) (matched, ok bool) {
	if strings.ContainsAny(pattern, "?[]{}\\") {
		return false, false
	}
	parts := strings.Split(pattern, "*")
	if len(parts) == 1 {
		return pattern == name, true
	}
	if !strings.HasPrefix(name, parts[0]) {
		return false, true
	}
	rest := name[len(parts[0]):]
	last := parts[len(parts)-1]
	for _, mid := range parts[1 : len(parts)-1] {
		i := strings.Index(rest, mid)
		if i < 0 {
			return false, true
		}
		rest = rest[i+len(mid):]
	}
	return strings.HasSuffix(rest, last) && len(rest) >= len(last), true
}

// anyMatch reports whether a value of the list matches the name: matched, and whether every pattern could be read.
func anyMatch(values []string, name string) (matched, decided bool) {
	decided = true
	for _, v := range values {
		m, ok := starMatch(v, name)
		if !ok {
			decided = false
			continue
		}
		if m {
			matched = true
		}
	}
	return matched, decided
}

// selects decides whether the policy selects the VM, by Kasten's selector rules (docs.kasten.io, 9.0.11).
func (p *policy) selects(ns, name string, labels map[string]string) verdict {
	var appNS, appNotIn, vmRef, vmNS []string
	var other bool
	hasAppNS, hasRef, hasVMNS := false, false, false
	extraLabels := map[string]string{}
	for k, v := range p.matchLabels {
		if k == keyAppNamespace {
			appNS, hasAppNS = append(appNS, v), true
		} else {
			extraLabels[k] = v
		}
	}
	for _, e := range p.expressions {
		switch {
		case e.key == keyAppNamespace && e.operator == "In":
			appNS, hasAppNS = append(appNS, e.values...), true
		case e.key == keyAppNamespace && e.operator == "NotIn":
			appNotIn = append(appNotIn, e.values...)
		case e.key == keyVMRef && e.operator == "In":
			vmRef, hasRef = append(vmRef, e.values...), true
		case e.key == keyVMNamespace && e.operator == "In":
			vmNS, hasVMNS = append(vmNS, e.values...), true
		default:
			other = true
		}
	}
	modes := 0
	for _, b := range []bool{hasAppNS, hasRef, hasVMNS} {
		if b {
			modes++
		}
	}
	if other || modes != 1 {
		return maybe
	}
	switch {
	case hasRef:
		if len(extraLabels) > 0 {
			return maybe
		}
		hit, decided := false, true
		for _, v := range vmRef {
			vns, vname, ok := strings.Cut(v, "/")
			if !ok || strings.Contains(vns, "*") {
				decided = false
				continue
			}
			m, ok := starMatch(vname, name)
			if !ok {
				decided = false
				continue
			}
			if m && vns == ns {
				hit = true
			}
		}
		return decide(hit, decided)
	case hasVMNS:
		if len(extraLabels) == 0 {
			return maybe
		}
		in, decided := anyMatch(vmNS, ns)
		if !in {
			return decide(false, decided)
		}
		for k, v := range extraLabels {
			if labels[k] != v {
				return no
			}
		}
		return yes
	}
	if len(extraLabels) > 0 {
		return maybe
	}
	for _, v := range appNotIn {
		if v == "*" {
			return maybe
		}
	}
	in, decidedIn := anyMatch(appNS, ns)
	out, decidedOut := anyMatch(appNotIn, ns)
	switch {
	case out:
		return no
	case in && decidedOut:
		return yes
	case !in && decidedIn && decidedOut:
		return no
	}
	return maybe
}

func decide(hit, decided bool) verdict {
	switch {
	case hit:
		return yes
	case decided:
		return no
	}
	return maybe
}

func (a *Assessment) kastenOf(vm snapshot.Object) Kasten {
	switch a.Kasten.State {
	case ProdNotInstalled:
		return Kasten{State: KNotInstalled, Why: a.Kasten.Why}
	case ProdNotKnown:
		return Kasten{State: KUnknown, Why: a.Kasten.Why}
	}
	ns, name := vm.Str("metadata", "namespace"), vm.Str("metadata", "name")
	labels := map[string]string{}
	for k, v := range vm.Map("metadata", "labels") {
		if str, ok := v.(string); ok {
			labels[k] = str
		}
	}
	var k Kasten
	var undecided, unused []string
	active := 0
	var exports []string
	for _, p := range a.kasten.policies {
		if !p.backup {
			continue
		}
		switch p.selects(ns, name, labels) {
		case no:
			continue
		case maybe:
			undecided = append(undecided, p.name)
			continue
		}
		if p.validation != "Success" {
			v := p.validation
			if v == "" {
				v = "not yet validated"
			}
			unused = append(unused, fmt.Sprintf("%s (%s)", p.name, v))
			continue
		}
		label := p.name
		switch {
		case p.paused:
			label += " (paused)"
		case p.frequency == "@onDemand":
			label += " (on demand)"
		default:
			active++
		}
		k.Policies = append(k.Policies, label)
		exports = append(exports, p.exports...)
	}
	k.Export = joinNames(sortedUnique(exports))
	var notes []string
	notes = append(notes, a.restoreOf(&k, ns, name)...)
	if len(unused) > 0 {
		notes = append(notes, fmt.Sprintf("%s select this VM, but Kasten does not use a policy whose validation has not succeeded.", strings.Join(unused, ", ")))
	}
	switch {
	case active > 0:
		k.State = KPolicy
	case len(k.Policies) > 0:
		k.State = KInactive
	case len(undecided) > 0:
		k.State = KUnknown
		notes = append(notes, fmt.Sprintf("Policy %s selects by something VirtLens cannot read, so it may cover this VM.", joinNames(undecided)))
	case a.limited:
		k.State = KUnknown
		notes = append(notes, "Kasten's policies are kept in the namespace Kasten runs in, which is outside your namespaces, so it is not known whether one selects this VM.")
	case k.HasRestore:
		k.State = KRestoreOnly
	default:
		k.State = KNone
	}
	k.Why = strings.Join(notes, " ")
	return k
}

// restoreOf finds the newest restore point that holds the VM or its namespace, and says what could not be read or attributed.
func (a *Assessment) restoreOf(k *Kasten, ns, name string) (notes []string) {
	if a.kasten.rpWhy != "" {
		return []string{a.kasten.rpWhy}
	}
	var unattributed []string
	for _, r := range a.kasten.restorePoints {
		if r.ns != ns {
			continue
		}
		switch {
		case r.appType == "virtualMachine" && r.appName == name, r.appType == "namespace" && r.appName == ns:
		case r.appType == "" && (r.appName == name || r.appName == ns):
			unattributed = append(unattributed, r.name)
			continue
		default:
			continue
		}
		if !r.hasTime {
			continue
		}
		if !k.HasRestore || r.at.After(k.LastRestore) {
			k.LastRestore, k.HasRestore, k.RestoreState = r.at, true, r.state
		}
	}
	if len(unattributed) > 0 {
		notes = append(notes, fmt.Sprintf("Restore point %s has no %s label, so VirtLens cannot tell whether it holds this VM.", joinNames(sortedUnique(unattributed)), "appType"))
	}
	return notes
}
