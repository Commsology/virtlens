package netpolcover

import (
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// The kind ids are written out, so a test does not depend on the constants it tests.
const (
	idNP     = "networkpolicies.networking.k8s.io"
	idMNP    = "multi-networkpolicies.k8s.cni.cncf.io"
	idConfig = "networks.operator.openshift.io"
)

type M = map[string]any
type L = []any

func np(ns, name string, spec M) snapshot.Object {
	return snapshot.Object{"metadata": M{"namespace": ns, "name": name}, "spec": spec}
}

func mnp(ns, name, policyFor string, spec M) snapshot.Object {
	o := np(ns, name, spec)
	if policyFor != "" {
		o["metadata"] = M{"namespace": ns, "name": name, "annotations": M{"k8s.v1.cni.cncf.io/policy-for": policyFor}}
	}
	return o
}

func config(on any) snapshot.Object {
	spec := M{}
	if on != nil {
		spec["useMultiNetworkPolicy"] = on
	}
	return snapshot.Object{"metadata": M{"name": "cluster"}, "spec": spec}
}

// cluster is a snapshot of a full-read user's cluster with the three kinds read.
func cluster(objs map[string][]snapshot.Object) *snapshot.Snapshot {
	s := &snapshot.Snapshot{TakenAt: time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC), Scope: snapshot.Scope{FullRead: true}, Objects: map[string][]snapshot.Object{}}
	for k, v := range objs {
		s.Objects[k] = v
	}
	return s
}

var web = LauncherLabels(map[string]string{"app": "web"})

func pod(labels PodLabels) Interface {
	return Interface{Namespace: "prod", Labels: labels, Running: true, Network: NetPrimary}
}

func secondary(plugin, topology string) Interface {
	return Interface{Namespace: "prod", Labels: web, Running: true, Network: NetSecondary, NAD: "prod/vlan-205", NADFound: true, NADPlugin: plugin, NADTopology: topology}
}

const ovn = "ovn-k8s-cni-overlay"

func TestAPolicyOfTheVMsNamespaceThatSelectsItsPodSelectsTheInterfaceAndOthersDoNot(t *testing.T) {
	selecting := M{"podSelector": M{"matchLabels": M{"app": "web"}}, "policyTypes": L{"Ingress"}, "ingress": L{M{}}}
	for _, c := range []struct {
		name string
		nps  []snapshot.Object
		want string
		pols []string
	}{
		{"no policy at all", nil, CoverNone, nil},
		{"a policy that selects the pod", []snapshot.Object{np("prod", "allow-web", selecting)}, CoverSelected, []string{"allow-web"}},
		{"a policy of another namespace does not apply", []snapshot.Object{np("dev", "allow-web", selecting)}, CoverNone, nil},
		{"a policy for other pods does not select it", []snapshot.Object{np("prod", "db-only", M{"podSelector": M{"matchLabels": M{"app": "db"}}})}, CoverNone, nil},
		{"an empty pod selector selects every pod of the namespace", []snapshot.Object{np("prod", "all", M{"podSelector": M{}})}, CoverSelected, []string{"all"}},
		{"a policy with no pod selector field is read as the empty selector", []snapshot.Object{np("prod", "bare", M{})}, CoverSelected, []string{"bare"}},
		{"policies are listed in name order", []snapshot.Object{np("prod", "b", M{"podSelector": M{}}), np("prod", "a", M{"podSelector": M{}})}, CoverSelected, []string{"a", "b"}},
		{"a matchExpressions selector", []snapshot.Object{np("prod", "expr", M{"podSelector": M{"matchExpressions": L{M{"key": "app", "operator": "In", "values": L{"web"}}}}})}, CoverSelected, []string{"expr"}},
	} {
		s := cluster(map[string][]snapshot.Object{idNP: c.nps})
		r := Assess(s).Of(pod(web))
		if r.Coverage != c.want || strings.Join(r.Policies, ",") != strings.Join(c.pols, ",") {
			t.Errorf("%s: %q %v, want %q %v (%s)", c.name, r.Coverage, r.Policies, c.want, c.pols, r.Reason)
		}
	}
}

// policyTypes defaulting (the API server's rule): a policy with no policyTypes isolates ingress, and
// egress too only when it has egress rules. A policy isolates a direction when its types name it; a
// policy that names a direction and has no rules for it allows nothing that way.
func TestWhatAPolicyRestrictsFollowsItsPolicyTypesAndItsRules(t *testing.T) {
	all := M{"podSelector": M{}}
	with := func(extra M) M {
		out := M{"podSelector": M{}}
		for k, v := range extra {
			out[k] = v
		}
		return out
	}
	for _, c := range []struct {
		name                     string
		spec                     M
		ingress, egress, denyAll string
	}{
		{"no types and no rules: ingress is isolated, and nothing is allowed in", all, DirSelected, DirNone, "Ingress"},
		{"no types and an ingress rule: isolated, with something allowed in", with(M{"ingress": L{M{}}}), DirSelected, DirNone, "None"},
		{"no types and an egress rule: both directions are isolated, and nothing is allowed in", with(M{"egress": L{M{}}}), DirSelected, DirSelected, "Ingress"},
		{"no types and an empty egress list: egress is not isolated", with(M{"egress": L{}}), DirSelected, DirNone, "Ingress"},
		{"Egress only: ingress stays open, egress allows nothing", with(M{"policyTypes": L{"Egress"}}), DirNone, DirSelected, "Egress"},
		{"Egress only with a rule", with(M{"policyTypes": L{"Egress"}, "egress": L{M{}}}), DirNone, DirSelected, "None"},
		{"Ingress only", with(M{"policyTypes": L{"Ingress"}}), DirSelected, DirNone, "Ingress"},
		{"both types and no rules is the default deny of both", with(M{"policyTypes": L{"Ingress", "Egress"}}), DirSelected, DirSelected, "Ingress and egress"},
		{"both types, ingress rules only", with(M{"policyTypes": L{"Ingress", "Egress"}, "ingress": L{M{}}}), DirSelected, DirSelected, "Egress"},
		{"types win over rules: Ingress listed with egress rules present", with(M{"policyTypes": L{"Ingress"}, "egress": L{M{}}}), DirSelected, DirNone, "Ingress"},
	} {
		s := cluster(map[string][]snapshot.Object{idNP: {np("prod", "p", c.spec)}})
		r := Assess(s).Of(pod(web))
		if r.Coverage != CoverSelected || r.Ingress != c.ingress || r.Egress != c.egress || r.DenyAll != c.denyAll {
			t.Errorf("%s: coverage %q ingress %q egress %q deny-all %q; want ingress %q egress %q deny-all %q", c.name, r.Coverage, r.Ingress, r.Egress, r.DenyAll, c.ingress, c.egress, c.denyAll)
		}
	}
}

func TestSeveralPoliciesAddUpTheirRestrictions(t *testing.T) {
	s := cluster(map[string][]snapshot.Object{idNP: {
		np("prod", "deny-in", M{"podSelector": M{}, "policyTypes": L{"Ingress"}}),
		np("prod", "deny-out", M{"podSelector": M{"matchLabels": M{"app": "web"}}, "policyTypes": L{"Egress"}}),
		np("prod", "allow-in", M{"podSelector": M{}, "policyTypes": L{"Ingress"}, "ingress": L{M{}}}),
	}})
	r := Assess(s).Of(pod(web))
	if r.Ingress != DirSelected || r.Egress != DirSelected || r.DenyAll != "Ingress and egress" || len(r.Policies) != 3 {
		t.Errorf("%+v", r)
	}
}

func TestAPolicyAllowingEverythingStillCountsAsSelectingTheVMButNotAsDenyAll(t *testing.T) {
	s := cluster(map[string][]snapshot.Object{idNP: {np("prod", "allow-all", M{"podSelector": M{}, "ingress": L{M{}}})}})
	r := Assess(s).Of(pod(web))
	if r.Coverage != CoverSelected || r.DenyAll != "None" {
		t.Errorf("%+v", r)
	}
}

func TestNoPolicyIsNeverReportedAsUnprotectedOrOpen(t *testing.T) {
	r := Assess(cluster(nil)).Of(pod(web))
	if r.Coverage != CoverNone {
		t.Fatalf("%+v", r)
	}
	for _, text := range []string{r.Coverage, r.Reason, Tools} {
		for _, bad := range []string{"unprotected", "open to", "not protected", "no firewall"} {
			if strings.Contains(strings.ToLower(text), bad) {
				t.Errorf("%q says %q", text, bad)
			}
		}
	}
	if r.Ingress != DirNone || r.Egress != DirNone || r.DenyAll != "None" {
		t.Errorf("the direction cells say %q, %q, %q", r.Ingress, r.Egress, r.DenyAll)
	}
	for _, kind := range []string{"NetworkPolicy", "MultiNetworkPolicy", "AdminNetworkPolicy", "BaselineAdminNetworkPolicy", "EgressFirewall", "security group"} {
		if !strings.Contains(Tools, kind) {
			t.Errorf("the statement of what is read and what is not does not name %s", kind)
		}
	}
}

// A policy kind VirtLens could not read is not known for the VMs it would apply to. It is never "no policy".
func TestAKindThatCannotBeReadMakesTheInterfaceNotKnownNotUncovered(t *testing.T) {
	for _, c := range []struct {
		name  string
		edit  func(*snapshot.Snapshot)
		iface Interface
		why   string
	}{
		{"NetworkPolicies were never captured by the bundle", func(s *snapshot.Snapshot) { s.Unread = []string{idNP} }, pod(web), "not captured"},
		{"the cluster does not serve NetworkPolicy", func(s *snapshot.Snapshot) { s.Missing = []string{idNP} }, pod(web), "does not serve"},
		{"the user may not list NetworkPolicies", func(s *snapshot.Snapshot) {
			s.Scope.Refusals = []snapshot.Refusal{{Resource: idNP, Verb: "list"}}
		}, pod(web), "rights do not allow"},
		{"a limited user is refused every namespace of theirs", func(s *snapshot.Snapshot) {
			s.Scope = snapshot.Scope{Namespaces: []string{"prod"}, Refusals: []snapshot.Refusal{{Resource: idNP, Namespace: "prod", Verb: "list"}}}
		}, pod(web), "rights do not allow"},
		{"a limited user is refused the VM's namespace and not another", func(s *snapshot.Snapshot) {
			s.Scope = snapshot.Scope{Namespaces: []string{"prod", "dev"}, Refusals: []snapshot.Refusal{{Resource: idNP, Namespace: "prod", Verb: "list"}}}
		}, pod(web), "prod"},
		{"the network the interface is on is not known", func(s *snapshot.Snapshot) {}, Interface{Namespace: "prod", Labels: web}, "network"},
	} {
		s := cluster(map[string][]snapshot.Object{idNP: {np("prod", "p", M{"podSelector": M{}})}})
		c.edit(s)
		r := Assess(s).Of(c.iface)
		if r.Coverage != CoverUnknown || !strings.Contains(r.Reason, c.why) || len(r.Policies) != 0 || r.Ingress != "" || r.Egress != "" || r.DenyAll != "" {
			t.Errorf("%s: %+v", c.name, r)
		}
	}
}

func TestARefusalInAnotherNamespaceOfALimitedUserDoesNotMakeThisOneNotKnown(t *testing.T) {
	s := cluster(map[string][]snapshot.Object{idNP: {np("prod", "p", M{"podSelector": M{}})}})
	s.Scope = snapshot.Scope{Namespaces: []string{"prod", "dev"}, Refusals: []snapshot.Refusal{{Resource: idNP, Namespace: "dev", Verb: "list"}}}
	if r := Assess(s).Of(pod(web)); r.Coverage != CoverSelected {
		t.Errorf("%+v", r)
	}
}

func TestAPolicyThatNamesALabelOnlyKubeVirtMayHaveAddedLeavesTheInterfaceNotKnownUnlessAnotherPolicyDecidesIt(t *testing.T) {
	byName := np("prod", "by-name", M{"podSelector": M{"matchLabels": M{"vm.kubevirt.io/name": "web-1"}}, "policyTypes": L{"Ingress"}})
	r := Assess(cluster(map[string][]snapshot.Object{idNP: {byName}})).Of(pod(web))
	if r.Coverage != CoverUnknown || !strings.Contains(r.Reason, "by-name") || !strings.Contains(r.Reason, "vm.kubevirt.io/name") || r.Ingress != "" {
		t.Errorf("%+v", r)
	}
	// A policy that certainly selects it makes the coverage known; what the undecided policy might add is not.
	all := np("prod", "all", M{"podSelector": M{}, "policyTypes": L{"Egress"}})
	r = Assess(cluster(map[string][]snapshot.Object{idNP: {byName, all}})).Of(pod(web))
	if r.Coverage != CoverSelected || r.Egress != DirSelected || r.Ingress != "" || r.DenyAll != "Egress" {
		t.Errorf("%+v", r)
	}
	// A policy that certainly does not select it is no reason for doubt.
	other := np("prod", "db", M{"podSelector": M{"matchLabels": M{"app": "db"}}})
	if r := Assess(cluster(map[string][]snapshot.Object{idNP: {other}})).Of(pod(web)); r.Coverage != CoverNone {
		t.Errorf("%+v", r)
	}
}

// A secondary network is not policed by a NetworkPolicy (measured on ROVS, see the ledger): a policy that
// selects the VM's pod covers its pod network and nothing else.
func TestANetworkPolicyNeverCoversASecondaryInterface(t *testing.T) {
	everything := np("prod", "deny-all", M{"podSelector": M{}, "policyTypes": L{"Ingress", "Egress"}})
	for _, c := range []struct {
		name string
		objs map[string][]snapshot.Object
	}{
		{"MultiNetworkPolicy is off", map[string][]snapshot.Object{idNP: {everything}, idConfig: {config(false)}}},
		{"MultiNetworkPolicy is on and nothing names the network", map[string][]snapshot.Object{idNP: {everything}, idConfig: {config(true)}, idMNP: {}}},
		{"MultiNetworkPolicy is on", map[string][]snapshot.Object{idNP: {everything}, idConfig: {config(true)}, idMNP: {mnp("prod", "m", "prod/vlan-205", M{"podSelector": M{}})}}},
	} {
		r := Assess(cluster(c.objs)).Of(secondary(ovn, "layer2"))
		for _, p := range r.Policies {
			if p == "deny-all" {
				t.Errorf("%s: the NetworkPolicy is listed for a secondary interface: %+v", c.name, r)
			}
		}
		if r.DenyAll == "Ingress and egress" && c.name != "MultiNetworkPolicy is on" {
			t.Errorf("%s: %+v", c.name, r)
		}
		if !strings.Contains(r.Reason, "NetworkPolicy does not") {
			t.Errorf("%s: the reason does not say a NetworkPolicy does not police a secondary network: %q", c.name, r.Reason)
		}
	}
}

func TestASecondaryInterfaceWithMultiNetworkPolicyOffIsNotEnforceableHere(t *testing.T) {
	for _, off := range []any{false, nil} {
		s := cluster(map[string][]snapshot.Object{idNP: {np("prod", "p", M{"podSelector": M{}})}, idConfig: {config(off)}})
		r := Assess(s).Of(secondary(ovn, "layer2"))
		if r.Coverage != CoverNotEnforceable || len(r.Policies) != 0 || r.Ingress != "" || r.Egress != "" || r.DenyAll != "" || !strings.Contains(r.Reason, "MultiNetworkPolicy") {
			t.Errorf("useMultiNetworkPolicy %v: %+v", off, r)
		}
	}
	// A switch that is off holds even when the multi-network policy kind is still served and has objects.
	s := cluster(map[string][]snapshot.Object{idConfig: {config(false)}, idMNP: {mnp("prod", "m", "prod/vlan-205", M{"podSelector": M{}})}})
	if r := Assess(s).Of(secondary(ovn, "layer2")); r.Coverage != CoverNotEnforceable {
		t.Errorf("%+v", r)
	}
}

func TestASecondaryInterfaceWithMultiNetworkPolicyOnIsSelectedOnlyByAPolicyThatNamesItsNetwork(t *testing.T) {
	on := func(m ...snapshot.Object) *snapshot.Snapshot {
		return cluster(map[string][]snapshot.Object{idConfig: {config(true)}, idMNP: m})
	}
	pols := M{"podSelector": M{}, "policyTypes": L{"Ingress"}}
	for _, c := range []struct {
		name string
		mnps []snapshot.Object
		want string
		pols []string
	}{
		{"nothing at all", nil, CoverNone, nil},
		{"a policy that names the network by namespace and name", []snapshot.Object{mnp("prod", "m", "prod/vlan-205", pols)}, CoverSelected, []string{"m"}},
		{"a name with no namespace is in the policy's own", []snapshot.Object{mnp("prod", "m", "vlan-205", pols)}, CoverSelected, []string{"m"}},
		{"one of several networks, with spaces", []snapshot.Object{mnp("prod", "m", "prod/other, vlan-205 ,x/y", pols)}, CoverSelected, []string{"m"}},
		{"a policy for another network", []snapshot.Object{mnp("prod", "m", "prod/vlan-300", pols)}, CoverNone, nil},
		{"the same name in another namespace is another network", []snapshot.Object{mnp("prod", "m", "dev/vlan-205", pols)}, CoverNone, nil},
		{"a policy that names no network applies to none", []snapshot.Object{mnp("prod", "m", "", pols)}, CoverNone, nil},
		{"a policy of another namespace", []snapshot.Object{mnp("dev", "m", "prod/vlan-205", pols)}, CoverNone, nil},
		{"a policy whose selector does not match", []snapshot.Object{mnp("prod", "m", "vlan-205", M{"podSelector": M{"matchLabels": M{"app": "db"}}})}, CoverNone, nil},
	} {
		r := Assess(on(c.mnps...)).Of(secondary(ovn, "layer2"))
		if r.Coverage != c.want || strings.Join(r.Policies, ",") != strings.Join(c.pols, ",") {
			t.Errorf("%s: %q %v (%s)", c.name, r.Coverage, r.Policies, r.Reason)
		}
	}
	r := Assess(on(mnp("prod", "m", "vlan-205", pols))).Of(secondary(ovn, "layer2"))
	if r.Ingress != DirSelected || r.Egress != DirNone || r.DenyAll != "Ingress" || !strings.Contains(r.Reason, "NetworkPolicy does not") {
		t.Errorf("%+v", r)
	}
}

func TestMultiNetworkPolicyOnALocalnetNetworkIsSaidToBeUnseen(t *testing.T) {
	s := cluster(map[string][]snapshot.Object{idConfig: {config(true)}, idMNP: {mnp("prod", "m", "vlan-205", M{"podSelector": M{}})}})
	r := Assess(s).Of(secondary(ovn, "localnet"))
	if r.Coverage != CoverSelected || !strings.Contains(r.Reason, "localnet") || !strings.Contains(r.Reason, "not been seen") {
		t.Errorf("%+v", r)
	}
}

// OVN-Kubernetes enforces MultiNetworkPolicy on its own networks. On other networks (a bridge, macvlan)
// the cluster network operator uses a separate component, and a VM's bridged traffic may never reach it:
// VirtLens has not seen it enforced for a VM, so it does not say either way.
func TestANetworkThatIsNotOVNKubernetesIsNotKnownToBeEnforcedWhenMultiNetworkPolicyIsOn(t *testing.T) {
	s := cluster(map[string][]snapshot.Object{idConfig: {config(true)}, idMNP: {mnp("prod", "m", "vlan-205", M{"podSelector": M{}})}})
	for _, plugin := range []string{"cnv-bridge", "bridge", "macvlan", "sriov", "ovs"} {
		r := Assess(s).Of(secondary(plugin, "bridge"))
		if r.Coverage != CoverUnknown || !strings.Contains(r.Reason, plugin) || !strings.Contains(r.Reason, "OVN-Kubernetes") || len(r.Policies) != 0 {
			t.Errorf("%s: %+v", plugin, r)
		}
	}
	off := cluster(map[string][]snapshot.Object{idConfig: {config(false)}})
	if r := Assess(off).Of(secondary("cnv-bridge", "bridge")); r.Coverage != CoverNotEnforceable {
		t.Errorf("with MultiNetworkPolicy off nothing is switched on to enforce it: %+v", r)
	}
}

func TestASecondaryInterfaceWhoseNetworkDefinitionWasNotReadIsNotKnown(t *testing.T) {
	s := cluster(map[string][]snapshot.Object{idConfig: {config(true)}, idMNP: {}})
	i := secondary(ovn, "layer2")
	i.NADFound = false
	if r := Assess(s).Of(i); r.Coverage != CoverUnknown || !strings.Contains(r.Reason, "prod/vlan-205") {
		t.Errorf("%+v", r)
	}
}

// Whether MultiNetworkPolicy is on comes from the cluster network configuration. When that cannot be read
// the MultiNetworkPolicy kind being served stands in for it (the ROVS notes: the CRD does not exist until it
// is switched on); never the other way round.
func TestWhetherMultiNetworkPolicyIsOnIsReadFromTheConfigurationElseInferredElseNotKnown(t *testing.T) {
	policy := mnp("prod", "m", "vlan-205", M{"podSelector": M{}})
	for _, c := range []struct {
		name string
		edit func(*snapshot.Snapshot)
		objs map[string][]snapshot.Object
		want string
		why  string
	}{
		{"the configuration cannot be listed but the kind is served: inferred on",
			func(s *snapshot.Snapshot) { s.Scope.Refusals = []snapshot.Refusal{{Resource: idConfig, Verb: "list"}} },
			map[string][]snapshot.Object{idMNP: {policy}}, CoverSelected, "inferred"},
		{"the configuration was not captured but the kind is served: inferred on",
			func(s *snapshot.Snapshot) { s.Unread = []string{idConfig} }, map[string][]snapshot.Object{idMNP: {policy}}, CoverSelected, "inferred"},
		{"the configuration cannot be listed and the kind is not served",
			func(s *snapshot.Snapshot) {
				s.Scope.Refusals = []snapshot.Refusal{{Resource: idConfig, Verb: "list"}}
				s.Missing = []string{idMNP}
			}, nil, CoverUnknown, "MultiNetworkPolicy is on"},
		{"the configuration says on and the kind is not served",
			func(s *snapshot.Snapshot) { s.Missing = []string{idMNP} }, map[string][]snapshot.Object{idConfig: {config(true)}}, CoverUnknown, "does not serve"},
		{"the configuration says on and the kind was not captured",
			func(s *snapshot.Snapshot) { s.Unread = []string{idMNP} }, map[string][]snapshot.Object{idConfig: {config(true)}}, CoverUnknown, "not captured"},
		{"the configuration says on and the user may not list the kind",
			func(s *snapshot.Snapshot) { s.Scope.Refusals = []snapshot.Refusal{{Resource: idMNP, Verb: "list"}} }, map[string][]snapshot.Object{idConfig: {config(true)}}, CoverUnknown, "rights do not allow"},
		{"the configuration says on and the user may not list the kind in this namespace",
			func(s *snapshot.Snapshot) {
				s.Scope = snapshot.Scope{Namespaces: []string{"prod", "dev"}, Refusals: []snapshot.Refusal{{Resource: idMNP, Namespace: "prod", Verb: "list"}}}
			}, map[string][]snapshot.Object{idConfig: {config(true)}}, CoverUnknown, "prod"},
		{"the configuration says off and the kind is not served",
			func(s *snapshot.Snapshot) { s.Missing = []string{idMNP} }, map[string][]snapshot.Object{idConfig: {config(false)}}, CoverNotEnforceable, "switched off"},
		{"the configuration object is not there at all",
			func(s *snapshot.Snapshot) {}, map[string][]snapshot.Object{idConfig: {}, idMNP: {policy}}, CoverSelected, "inferred"},
	} {
		s := cluster(c.objs)
		c.edit(s)
		r := Assess(s).Of(secondary(ovn, "layer2"))
		if r.Coverage != c.want || !strings.Contains(r.Reason, c.why) {
			t.Errorf("%s: %q (%s), want %q mentioning %q", c.name, r.Coverage, r.Reason, c.want, c.why)
		}
	}
}

func TestAStoppedVMIsJudgedByItsTemplateAndSaysSo(t *testing.T) {
	s := cluster(map[string][]snapshot.Object{idNP: {np("prod", "p", M{"podSelector": M{}})}})
	i := pod(web)
	i.Running = false
	r := Assess(s).Of(i)
	if r.Coverage != CoverSelected || !strings.Contains(r.Reason, "not running") {
		t.Errorf("%+v", r)
	}
	if r := Assess(s).Of(pod(web)); strings.Contains(r.Reason, "not running") {
		t.Errorf("a running VM is said to be stopped: %+v", r)
	}
}

func TestNotesNameWhatCouldNotBeRead(t *testing.T) {
	s := cluster(map[string][]snapshot.Object{idNP: {}})
	s.Unread = []string{idMNP}
	s.Scope.Refusals = []snapshot.Refusal{{Resource: idConfig, Verb: "list"}}
	notes := strings.Join(Assess(s).Notes(), " ")
	if !strings.Contains(notes, "MultiNetworkPolicy") || strings.Contains(notes, "NetworkPolicies were not") {
		t.Errorf("%q", notes)
	}
	s.Unread = []string{idNP}
	if notes := strings.Join(Assess(s).Notes(), " "); !strings.Contains(notes, "NetworkPolic") {
		t.Errorf("%q", notes)
	}
	if n := Assess(cluster(map[string][]snapshot.Object{idNP: {}, idConfig: {config(true)}, idMNP: {}})).Notes(); len(n) != 0 {
		t.Errorf("everything was read, but %v", n)
	}
}

// The rules of a policy are not read, so a policy that allows everything is "selected" like any other: the cell
// says a policy names the direction, never that the direction is restricted.
func TestADirectionIsSelectedByAPolicyThatAllowsEverythingAndTheWordsSayNoMoreThanThat(t *testing.T) {
	s := cluster(map[string][]snapshot.Object{idNP: {np("prod", "allow-all", M{"podSelector": M{}, "policyTypes": L{"Ingress", "Egress"}, "ingress": L{M{}}, "egress": L{M{}}})}})
	r := Assess(s).Of(pod(web))
	if r.Ingress != "Selected by a policy" || r.Egress != "Selected by a policy" || r.DenyAll != "None" {
		t.Errorf("%+v", r)
	}
	if strings.Contains(strings.ToLower(DirSelected+" "+DirNone), "restrict") {
		t.Errorf("the direction words claim a restriction: %q, %q", DirSelected, DirNone)
	}
}
