// Package netpolcover says, for each VM interface, whether a network policy that VirtLens can
// see selects it. The network policy coverage report and the NW001 health check both use the
// answer, so they cannot disagree.
//
// VirtLens reads NetworkPolicy and MultiNetworkPolicy objects and the cluster network
// configuration that says whether MultiNetworkPolicy is on. It does not read
// AdminNetworkPolicy, BaselineAdminNetworkPolicy, EgressFirewall, firewalls or security groups,
// so an interface nothing was found for is "no policy VirtLens can see", never "unprotected".
package netpolcover

import (
	"fmt"
	"sort"
	"strings"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// What the coverage of one interface is, in the words a person reads.
const (
	CoverSelected       = "Policy selects it"
	CoverNone           = "No policy VirtLens can see"
	CoverNotEnforceable = "Not enforceable here"
	CoverUnknown        = "Not known"
)

// The words of the direction cells. A direction is selected when a policy that selects the interface names it in its policy
// types. The rules of a policy are not read, so nothing here says the direction is restricted: a policy may allow everything.
const (
	DirSelected = "Selected by a policy"
	DirNone     = "No policy VirtLens can see"
)

// Tools is what VirtLens reads and does not read, as a sentence.
const Tools = "VirtLens reads NetworkPolicy and MultiNetworkPolicy objects and whether MultiNetworkPolicy is switched on. " +
	"It does not read AdminNetworkPolicy, BaselineAdminNetworkPolicy, EgressFirewall, firewalls or security groups outside the cluster, " +
	"so an interface shown as having no policy VirtLens can see may still be restricted by one of them."

// SecondaryNote goes wherever a secondary interface is judged.
const SecondaryNote = "A NetworkPolicy does not police a secondary network (measured on a ROVS cluster), and neither does an admin network policy; only a MultiNetworkPolicy can."

// NetKind is the kind of network an interface is on, as far as a policy is concerned.
type NetKind int

// The kinds of network.
const (
	// NetUnknown: which network the interface is on could not be told.
	NetUnknown NetKind = iota
	// NetPrimary: the pod network, or a primary user-defined network that replaces it. A NetworkPolicy polices it.
	NetPrimary
	// NetSecondary: a network attached with multus. Only a MultiNetworkPolicy can police it.
	NetSecondary
)

// PodLabels are the labels the VM's launcher pod will carry, as far as they are known.
type PodLabels struct{ Known map[string]string }

// LauncherLabels works out the launcher pod's labels from the labels of the VM's template (or of its
// running instance, which has the same ones). KubeVirt adds kubevirt.io=virt-launcher to the pod, and
// it may add others that VirtLens does not read (see mayHave).
func LauncherLabels(labels map[string]string) PodLabels {
	known := make(map[string]string, len(labels)+1)
	for k, v := range labels {
		known[k] = v
	}
	known["kubevirt.io"] = "virt-launcher"
	return PodLabels{Known: known}
}

// mayHave says KubeVirt may have put a label with this key on the pod although the VM does not carry
// it: the keys in its own domain (kubevirt.io/created-by, vm.kubevirt.io/name ...). The lab's pods are
// projected without their labels, so VirtLens cannot read them, and a VM does not carry them.
func (p PodLabels) mayHave(key string) bool {
	prefix, _, hasSlash := strings.Cut(key, "/")
	if !hasSlash {
		return key == "kubevirt.io"
	}
	return prefix == "kubevirt.io" || strings.HasSuffix(prefix, ".kubevirt.io")
}

type match int

const (
	no match = iota
	yes
	maybe
)

// selects applies a label selector (a Kubernetes LabelSelector) to the pod's labels. A nil or empty
// selector selects every pod. Every requirement must hold. A requirement on a label the pod may carry
// without VirtLens knowing it, and a selector that cannot be valid, are "maybe"; a requirement that
// certainly fails makes the answer "no" whatever else is unknown.
func selects(sel snapshot.Object, p PodLabels) match {
	out := yes
	add := func(m match) {
		switch {
		case m == no:
			out = no
		case m == maybe && out == yes:
			out = maybe
		}
	}
	for k, v := range sel.Map("matchLabels") {
		want, ok := v.(string)
		if !ok {
			add(maybe)
			continue
		}
		add(requirement(p, k, "In", []string{want}))
	}
	for _, e := range sel.List("matchExpressions") {
		add(requirement(p, e.Str("key"), e.Str("operator"), valuesOf(e)))
	}
	return out
}

func valuesOf(e snapshot.Object) []string {
	raw, _ := e.Map()["values"].([]any)
	var out []string
	for _, v := range raw {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func requirement(p PodLabels, key, op string, values []string) match {
	if key == "" {
		return maybe
	}
	got, present := p.Known[key]
	absent := func(otherwise match) match {
		if p.mayHave(key) {
			return maybe
		}
		return otherwise
	}
	listed := func() bool {
		for _, v := range values {
			if v == got {
				return true
			}
		}
		return false
	}
	switch op {
	case "In":
		switch {
		case len(values) == 0:
			return maybe
		case !present:
			return absent(no)
		case listed():
			return yes
		}
		return no
	case "NotIn":
		switch {
		case len(values) == 0:
			return maybe
		case !present:
			return absent(yes)
		case listed():
			return no
		}
		return yes
	case "Exists":
		if present {
			return yes
		}
		return absent(no)
	case "DoesNotExist":
		if present {
			return no
		}
		return absent(yes)
	}
	return maybe
}

// undecidedKeys are the labels a selector names that the pod may carry and the VM does not.
func undecidedKeys(sel snapshot.Object, p PodLabels) []string {
	var keys []string
	add := func(k string) {
		if _, has := p.Known[k]; !has && p.mayHave(k) {
			keys = append(keys, k)
		}
	}
	for k := range sel.Map("matchLabels") {
		add(k)
	}
	for _, e := range sel.List("matchExpressions") {
		add(e.Str("key"))
	}
	sort.Strings(keys)
	return keys
}

// policy is a NetworkPolicy or MultiNetworkPolicy as the verdict needs it.
type policy struct {
	ns, name string
	selector snapshot.Object
	// isolates say the policy's types name the direction; denies say it has no rule for it.
	isolatesIn, isolatesEg bool
	deniesIn, deniesEg     bool
	networks               map[string]bool // a multi-network policy's networks, as namespace/name
}

func parsePolicy(o snapshot.Object, multi bool) *policy {
	p := &policy{ns: o.Str("metadata", "namespace"), name: o.Str("metadata", "name"), selector: o.Map("spec", "podSelector")}
	spec := o.Map("spec")
	ingress, _ := spec["ingress"].([]any)
	egress, _ := spec["egress"].([]any)
	if types, _ := spec["policyTypes"].([]any); len(types) > 0 {
		for _, t := range types {
			switch t {
			case "Ingress":
				p.isolatesIn = true
			case "Egress":
				p.isolatesEg = true
			}
		}
	} else {
		// The API server's default: every policy isolates ingress, and egress only when it has egress rules.
		p.isolatesIn = true
		p.isolatesEg = len(egress) > 0
	}
	p.deniesIn = p.isolatesIn && len(ingress) == 0
	p.deniesEg = p.isolatesEg && len(egress) == 0
	if multi {
		p.networks = map[string]bool{}
		for _, n := range strings.Split(o.Str("metadata", "annotations", "k8s.v1.cni.cncf.io/policy-for"), ",") {
			if n = strings.TrimSpace(n); n == "" {
				continue
			} else if !strings.Contains(n, "/") {
				n = p.ns + "/" + n
			}
			p.networks[n] = true
		}
	}
	return p
}

// Interface is one VM interface and the network it is on.
type Interface struct {
	Namespace string
	Labels    PodLabels
	// Running says the VM has an instance. A stopped VM is judged by its template's labels.
	Running bool
	Network NetKind
	// NAD is the namespace/name of a secondary network's attachment definition. NADFound says its
	// configuration was read; NADPlugin and NADTopology are what it says.
	NAD         string
	NADFound    bool
	NADPlugin   string
	NADTopology string
}

// Result is what one interface's policies come to. Policies, Ingress, Egress and DenyAll are empty
// when the coverage is not known or not enforceable here.
type Result struct {
	Coverage string
	// Reason says why the coverage is not known or not enforceable, or a caution about a known one.
	Reason   string
	Policies []string
	// Ingress and Egress are DirSelected or DirNone; DenyAll is Ingress, Egress, "Ingress and egress" or None.
	Ingress, Egress, DenyAll string
}

type mnpState int

const (
	mnpOff mnpState = iota
	mnpOn
	mnpUnknown
)

// Assessment is what one snapshot says about every interface's policies.
type Assessment struct {
	s    *snapshot.Snapshot
	nps  map[string][]*policy // by namespace
	mnps map[string][]*policy
	// refused lists, by kind, the namespaces a limited user was refused.
	refused map[string]map[string]bool

	mnp       mnpState
	mnpWhy    string // why the switch is not known, or how it was inferred
	mnpSource string // "configuration" or "inferred"
}

// Assess reads the snapshot once.
func Assess(s *snapshot.Snapshot) *Assessment {
	a := &Assessment{s: s, nps: map[string][]*policy{}, mnps: map[string][]*policy{}, refused: map[string]map[string]bool{}}
	for _, r := range s.Scope.Refusals {
		if r.Namespace != "" {
			if a.refused[r.Resource] == nil {
				a.refused[r.Resource] = map[string]bool{}
			}
			a.refused[r.Resource][r.Namespace] = true
		}
	}
	for _, o := range s.Of(snapshot.ResNetworkPolicies) {
		p := parsePolicy(o, false)
		a.nps[p.ns] = append(a.nps[p.ns], p)
	}
	for _, o := range s.Of(snapshot.ResMultiNetworkPolicies) {
		p := parsePolicy(o, true)
		a.mnps[p.ns] = append(a.mnps[p.ns], p)
	}
	a.readSwitch()
	return a
}

const (
	npName  = "NetworkPolicy"
	mnpName = "MultiNetworkPolicy"
)

// issue says why the kind cannot be read for the namespace, or "" when it can.
func (a *Assessment) issue(res, kind, ns string) string {
	s := a.s
	switch {
	case s.IsUnread(res):
		return kind + " objects were not captured in this bundle, so they are not known."
	case s.IsMissing(res):
		return "The cluster does not serve " + kind + ", so its objects cannot be read."
	case s.Refused(res):
		return s.NotListedBecause(res, "Your rights do not allow listing "+kind+" objects") + ", so they are not known."
	case ns != "" && a.refused[res][ns]:
		return fmt.Sprintf("Your rights do not allow listing %s objects in namespace %s, so the ones there are not known.", kind, ns)
	}
	return ""
}

// configProblem says in a phrase why the cluster network configuration gave no answer.
func (a *Assessment) configProblem() string {
	s := a.s
	switch {
	case s.IsUnread(snapshot.ResNetworkConfig):
		return "was not captured in this bundle"
	case s.IsMissing(snapshot.ResNetworkConfig):
		return "is not served by the cluster"
	case s.Refused(snapshot.ResNetworkConfig):
		return "could not be listed (" + s.NotListedBecause(snapshot.ResNetworkConfig, "your rights do not allow it") + ")"
	}
	return "has no object to read"
}

// readSwitch works out whether MultiNetworkPolicy is on. The cluster network configuration says; when it
// cannot be read, the kind being served stands in for it (on ROVS the CRD does not exist until the switch
// is turned on). The reverse is never done: a kind that is not served does not say the switch is off.
func (a *Assessment) readSwitch() {
	s := a.s
	configured := !s.IsUnread(snapshot.ResNetworkConfig) && !s.IsMissing(snapshot.ResNetworkConfig) && !s.Refused(snapshot.ResNetworkConfig)
	if configured && len(s.Of(snapshot.ResNetworkConfig)) > 0 {
		if on, _ := s.Of(snapshot.ResNetworkConfig)[0].Map("spec")["useMultiNetworkPolicy"].(bool); on {
			a.mnp = mnpOn
		} else {
			a.mnp = mnpOff
		}
		a.mnpSource = "configuration"
		return
	}
	if !s.IsMissing(snapshot.ResMultiNetworkPolicies) && !s.IsUnread(snapshot.ResMultiNetworkPolicies) {
		a.mnp, a.mnpSource = mnpOn, "inferred"
		a.mnpWhy = fmt.Sprintf("The cluster network configuration %s, so MultiNetworkPolicy is taken to be on because the cluster serves it (inferred).", a.configProblem())
		return
	}
	a.mnp = mnpUnknown
	a.mnpWhy = fmt.Sprintf("Whether MultiNetworkPolicy is on is not known: the cluster network configuration %s, and MultiNetworkPolicy is not known to be served.", a.configProblem())
}

// Notes are sentences about what could not be read, for the page above the table.
func (a *Assessment) Notes() []string {
	var out []string
	add := func(res, kind string) bool {
		if msg := a.issue(res, kind, ""); msg != "" {
			out = append(out, msg)
			return true
		}
		return false
	}
	add(snapshot.ResNetworkPolicies, npName)
	switch a.mnp {
	case mnpUnknown:
		out = append(out, a.mnpWhy)
	case mnpOn:
		if a.mnpSource == "inferred" {
			out = append(out, a.mnpWhy)
		}
		add(snapshot.ResMultiNetworkPolicies, mnpName)
	}
	for _, res := range []struct{ id, kind string }{{snapshot.ResNetworkPolicies, npName}, {snapshot.ResMultiNetworkPolicies, mnpName}} {
		if res.id == snapshot.ResMultiNetworkPolicies && a.mnp != mnpOn || a.s.Refused(res.id) {
			continue
		}
		var nss []string
		for ns := range a.refused[res.id] {
			nss = append(nss, ns)
		}
		sort.Strings(nss)
		for _, ns := range nss {
			out = append(out, a.issue(res.id, res.kind, ns))
		}
	}
	return out
}

func unknown(reason string) Result { return Result{Coverage: CoverUnknown, Reason: reason} }

// Of works out the coverage of one interface.
func (a *Assessment) Of(i Interface) Result {
	var r Result
	switch i.Network {
	case NetPrimary:
		r = a.ofPrimary(i)
	case NetSecondary:
		r = a.ofSecondary(i)
	default:
		return unknown("Which network this interface is on is not known (the network attachment definitions could not be read), so which policies could apply is not known.")
	}
	if r.Coverage != CoverUnknown && !i.Running {
		r.Reason = strings.TrimSpace(r.Reason + " The VM is not running: its policies are worked out from its template's labels, as they will apply when it starts.")
	}
	return r
}

func (a *Assessment) ofPrimary(i Interface) Result {
	if msg := a.issue(snapshot.ResNetworkPolicies, npName, i.Namespace); msg != "" {
		return unknown(msg)
	}
	return judge(a.nps[i.Namespace], i.Labels, func(*policy) bool { return true })
}

func (a *Assessment) ofSecondary(i Interface) Result {
	if !i.NADFound {
		return unknown(fmt.Sprintf("The network attachment definition %s was not read, so what kind of network this is is not known. %s", i.NAD, SecondaryNote))
	}
	switch a.mnp {
	case mnpOff:
		return Result{Coverage: CoverNotEnforceable, Reason: "MultiNetworkPolicy is switched off in the cluster network configuration (useMultiNetworkPolicy), so nothing here can enforce a policy on this network. " + SecondaryNote}
	case mnpUnknown:
		return unknown(a.mnpWhy + " " + SecondaryNote)
	}
	plugin := i.NADPlugin
	if plugin != "ovn-k8s-cni-overlay" {
		return unknown(fmt.Sprintf("This network uses the %q plugin. OVN-Kubernetes enforces MultiNetworkPolicy on its own networks; on others a separate component does, and VirtLens has not seen it enforced for a VM, so whether a policy applies is not known. %s", plugin, SecondaryNote))
	}
	if msg := a.issue(snapshot.ResMultiNetworkPolicies, mnpName, i.Namespace); msg != "" {
		return unknown(msg + " " + SecondaryNote)
	}
	r := judge(a.mnps[i.Namespace], i.Labels, func(p *policy) bool { return p.networks[i.NAD] })
	notes := []string{r.Reason}
	if a.mnpSource == "inferred" {
		notes = append(notes, a.mnpWhy)
	}
	if i.NADTopology == "localnet" && r.Coverage != CoverUnknown {
		notes = append(notes, "OVN-Kubernetes is documented to enforce MultiNetworkPolicy on a localnet network, but that has not been seen on a cluster.")
	}
	notes = append(notes, SecondaryNote)
	r.Reason = strings.TrimSpace(strings.Join(notes, " "))
	return r
}

// judge works out an interface's result from the policies of its namespace that apply to its network.
func judge(pols []*policy, labels PodLabels, applies func(*policy) bool) Result {
	var confirmed, undecided []*policy
	for _, p := range pols {
		if !applies(p) {
			continue
		}
		switch selects(p.selector, labels) {
		case yes:
			confirmed = append(confirmed, p)
		case maybe:
			undecided = append(undecided, p)
		}
	}
	sort.Slice(confirmed, func(i, j int) bool { return confirmed[i].name < confirmed[j].name })
	sort.Slice(undecided, func(i, j int) bool { return undecided[i].name < undecided[j].name })
	var r Result
	for _, p := range confirmed {
		r.Policies = append(r.Policies, p.name)
	}
	switch {
	case len(confirmed) > 0:
		r.Coverage = CoverSelected
	case len(undecided) > 0:
		r.Coverage = CoverUnknown
		r.Reason = undecidedReason(undecided, labels)
		return r
	default:
		r.Coverage = CoverNone
	}
	// A direction is restricted when a certain policy isolates it. It is "no policy" only when no
	// uncertain policy could isolate it either; otherwise it is not known (empty).
	direction := func(has func(*policy) bool) string {
		for _, p := range confirmed {
			if has(p) {
				return DirSelected
			}
		}
		for _, p := range undecided {
			if has(p) {
				return ""
			}
		}
		return DirNone
	}
	r.Ingress = direction(func(p *policy) bool { return p.isolatesIn })
	r.Egress = direction(func(p *policy) bool { return p.isolatesEg })
	in, eg := false, false
	for _, p := range confirmed {
		in, eg = in || p.deniesIn, eg || p.deniesEg
	}
	switch {
	case in && eg:
		r.DenyAll = "Ingress and egress"
	case in:
		r.DenyAll = "Ingress"
	case eg:
		r.DenyAll = "Egress"
	default:
		r.DenyAll = "None"
		for _, p := range undecided {
			if p.deniesIn || p.deniesEg {
				r.DenyAll = ""
			}
		}
	}
	if len(undecided) > 0 {
		r.Reason = undecidedReason(undecided, labels) + " What it would add to the direction cells is not known."
	}
	return r
}

func undecidedReason(undecided []*policy, labels PodLabels) string {
	var parts []string
	for _, p := range undecided {
		if keys := undecidedKeys(p.selector, labels); len(keys) > 0 {
			parts = append(parts, fmt.Sprintf("%s selects pods by %s", p.name, strings.Join(keys, ", ")))
		} else {
			parts = append(parts, p.name+" has a pod selector VirtLens cannot evaluate")
		}
	}
	return strings.Join(parts, "; ") + ". KubeVirt may put such a label on the launcher pod, VirtLens does not read the pod's labels and the VM does not carry it, so whether the policy selects the VM is not known."
}
