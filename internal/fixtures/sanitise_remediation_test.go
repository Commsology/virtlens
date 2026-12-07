package fixtures_test

import (
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// A NodeHealthCheck, a MachineHealthCheck and the remediation templates are named by the customer, name
// the template they use and the nodes under remediation, and may select nodes by a label the customer
// made up. The name of a node in a check must stay the name the Nodes table shows, or a captured bundle
// would show a worker under remediation that no node has.
func remediationBundle() *fixtures.Bundle {
	return &fixtures.Bundle{
		Meta: fixtures.Meta{BundleVersion: fixtures.BundleVersion, ClusterName: "zorblat-prod-eude", CapturedAt: time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC), FullRead: true},
		Lists: []fixtures.List{
			{Version: "v1", Resource: "nodes", Items: []snapshot.Object{
				{"apiVersion": "v1", "kind": "Node", "metadata": map[string]any{"name": "zorblat-worker-7", "labels": map[string]any{"zorblat-pool": "payroll"}}},
			}},
			{Group: "remediation.medik8s.io", Version: "v1alpha1", Resource: "nodehealthchecks", Items: []snapshot.Object{{
				"apiVersion": "remediation.medik8s.io/v1alpha1", "kind": "NodeHealthCheck",
				"metadata": map[string]any{"name": "zorblat-workers-nhc"},
				"spec": map[string]any{
					"selector":            map[string]any{"matchLabels": map[string]any{"zorblat-pool": "payroll"}, "matchExpressions": []any{map[string]any{"key": "node-role.kubernetes.io/worker", "operator": "Exists"}}},
					"remediationTemplate": map[string]any{"apiVersion": "self-node-remediation.medik8s.io/v1alpha1", "kind": "SelfNodeRemediationTemplate", "name": "zorblat-snr-template", "namespace": "zorblat-ha"},
				},
				"status": map[string]any{"phase": "Disabled", "reason": "RemediationTemplate zorblat-snr-template not found in zorblat-ha",
					"unhealthyNodes": []any{map[string]any{"name": "zorblat-worker-7"}}},
			}}},
			{Group: "machine.openshift.io", Version: "v1beta1", Resource: "machinehealthchecks", Items: []snapshot.Object{{
				"apiVersion": "machine.openshift.io/v1beta1", "kind": "MachineHealthCheck",
				"metadata": map[string]any{"name": "zorblat-mhc", "namespace": "openshift-machine-api"},
				"spec":     map[string]any{"selector": map[string]any{"matchLabels": map[string]any{"zorblat-pool": "payroll"}}},
			}}},
			{Group: "self-node-remediation.medik8s.io", Version: "v1alpha1", Resource: "selfnoderemediationtemplates", Items: []snapshot.Object{{
				"apiVersion": "self-node-remediation.medik8s.io/v1alpha1", "kind": "SelfNodeRemediationTemplate",
				"metadata": map[string]any{"name": "zorblat-snr-template", "namespace": "zorblat-ha"},
			}}},
			{Group: "fence-agents-remediation.medik8s.io", Version: "v1alpha1", Resource: "fenceagentsremediationtemplates", Items: []snapshot.Object{{
				"apiVersion": "fence-agents-remediation.medik8s.io/v1alpha1", "kind": "FenceAgentsRemediationTemplate",
				"metadata": map[string]any{"name": "zorblat-far", "namespace": "zorblat-ha"},
			}}},
			{Group: "nodemaintenance.medik8s.io", Version: "v1beta1", Resource: "nodemaintenances", Items: []snapshot.Object{{
				"apiVersion": "nodemaintenance.medik8s.io/v1beta1", "kind": "NodeMaintenance",
				"metadata": map[string]any{"name": "zorblat-maint-7"}, "spec": map[string]any{"nodeName": "zorblat-worker-7"},
			}}},
		},
	}
}

func TestNoNameFromAHealthCheckATemplateOrAMaintenanceSurvives(t *testing.T) {
	out, err := fixtures.Sanitise(remediationBundle(), fixtures.Identity{ClusterName: "zorblat-prod-eude"})
	if err != nil {
		t.Fatal(err)
	}
	names, content := written(t, out)
	all := strings.ToLower(names + content)
	for _, s := range []string{"zorblat", "payroll"} {
		if strings.Contains(all, s) {
			i := strings.Index(all, s)
			t.Errorf("%q survived: ...%s...", s, all[max(0, i-60):min(len(all), i+80)])
		}
	}
}

func TestANodeUnderRemediationKeepsTheNameOfTheNodeAndTheLabelStillSelectsIt(t *testing.T) {
	out, err := fixtures.Sanitise(remediationBundle(), fixtures.Identity{ClusterName: "zorblat-prod-eude"})
	if err != nil {
		t.Fatal(err)
	}
	var node, label, selected, under, template, templateObj, templateNS, templateObjNS string
	for _, l := range out.Lists {
		for _, o := range l.Items {
			switch l.Resource {
			case "nodes":
				node = o.Str("metadata", "name")
				for k := range o.Map("metadata", "labels") {
					label = k
				}
			case "nodehealthchecks":
				for k := range o.Map("spec", "selector", "matchLabels") {
					selected = k
				}
				under = o.List("status", "unhealthyNodes")[0].Str("name")
				template, templateNS = o.Str("spec", "remediationTemplate", "name"), o.Str("spec", "remediationTemplate", "namespace")
			case "selfnoderemediationtemplates":
				templateObj, templateObjNS = o.Str("metadata", "name"), o.Str("metadata", "namespace")
			}
		}
	}
	if node == "" || under != node {
		t.Errorf("the check says %q is under remediation but the node is %q", under, node)
	}
	if label == "" || selected != label {
		t.Errorf("the check selects by %q but the node carries %q", selected, label)
	}
	if template == "" || template != templateObj || templateNS != templateObjNS {
		t.Errorf("the check names template %s/%s but the template is %s/%s", templateNS, template, templateObjNS, templateObj)
	}
	// The node names are kept apart: the node a maintenance names is the same fake.
	for _, l := range out.Lists {
		if l.Resource == "nodemaintenances" && l.Items[0].Str("spec", "nodeName") != node {
			t.Errorf("a maintenance names %q, the node is %q", l.Items[0].Str("spec", "nodeName"), node)
		}
	}
}

// A platform label has a domain in its key and its value is not the customer's: hiding "linux" would
// rename every guest operating system in the bundle.
func TestThePlatformLabelAHealthCheckSelectsByIsNotHidden(t *testing.T) {
	b := remediationBundle()
	for i, l := range b.Lists {
		if l.Resource == "nodehealthchecks" {
			l.Items[0]["spec"].(map[string]any)["selector"].(map[string]any)["matchLabels"].(map[string]any)["kubernetes.io/os"] = "linux"
			b.Lists[i] = l
		}
	}
	out, err := fixtures.Sanitise(b, fixtures.Identity{ClusterName: "zorblat-prod-eude"})
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range out.Lists {
		if l.Resource == "nodehealthchecks" {
			if got := l.Items[0].Str("spec", "selector", "matchLabels", "kubernetes.io/os"); got != "linux" {
				t.Errorf("kubernetes.io/os = %q", got)
			}
		}
	}
}

// A check names the template it uses and the node it remediates whether or not the bundle holds that
// template or node (a template may be in a namespace VirtLens did not read; a node may have been deleted).
func TestATemplateAndANodeOnlyACheckNamesAreHiddenToo(t *testing.T) {
	b := &fixtures.Bundle{
		Meta: fixtures.Meta{BundleVersion: fixtures.BundleVersion, ClusterName: "zorblat-prod-eude", CapturedAt: time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC), FullRead: true},
		Lists: []fixtures.List{{Group: "remediation.medik8s.io", Version: "v1alpha1", Resource: "nodehealthchecks", Items: []snapshot.Object{{
			"apiVersion": "remediation.medik8s.io/v1alpha1", "kind": "NodeHealthCheck", "metadata": map[string]any{"name": "workers"},
			"spec":   map[string]any{"remediationTemplate": map[string]any{"kind": "FenceAgentsRemediationTemplate", "name": "payrollfence", "namespace": "ha"}},
			"status": map[string]any{"unhealthyNodes": []any{map[string]any{"name": "gone-worker-9"}}, "reason": "template payrollfence not found; gone-worker-9 is unhealthy"},
		}}}},
	}
	out, err := fixtures.Sanitise(b, fixtures.Identity{ClusterName: "zorblat-prod-eude"})
	if err != nil {
		t.Fatal(err)
	}
	names, content := written(t, out)
	all := strings.ToLower(names + content)
	for _, s := range []string{"payrollfence", "gone-worker-9"} {
		if strings.Contains(all, s) {
			t.Errorf("%q survived", s)
		}
	}
}

// A label with a domain in its key is the platform's: its value is not a name of the customer's.
func TestTheValueOfAZoneLabelAHealthCheckSelectsByIsKept(t *testing.T) {
	b := remediationBundle()
	for i, l := range b.Lists {
		if l.Resource == "nodehealthchecks" {
			l.Items[0]["spec"].(map[string]any)["selector"].(map[string]any)["matchLabels"].(map[string]any)["topology.kubernetes.io/zone"] = "eu-de-2"
			b.Lists[i] = l
		}
	}
	out, err := fixtures.Sanitise(b, fixtures.Identity{ClusterName: "zorblat-prod-eude"})
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range out.Lists {
		if l.Resource == "nodehealthchecks" {
			if got := l.Items[0].Str("spec", "selector", "matchLabels", "topology.kubernetes.io/zone"); got != "eu-de-2" {
				t.Errorf("zone = %q", got)
			}
		}
	}
}

// A selector names customer labels three ways: a matchLabels value, a matchExpressions value, and a key
// under the customer's own domain. A node carries the same labels. None may survive, and the label on the
// node and the selector that picks it must still agree after the names are replaced.
func hostileSelectorBundle() *fixtures.Bundle {
	expr := func(key, op string, values ...any) map[string]any {
		e := map[string]any{"key": key, "operator": op}
		if values != nil {
			e["values"] = values
		}
		return e
	}
	return &fixtures.Bundle{
		Meta: fixtures.Meta{BundleVersion: fixtures.BundleVersion, ClusterName: "zorblat-prod-eude", CapturedAt: time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC), FullRead: true},
		Lists: []fixtures.List{
			{Version: "v1", Resource: "nodes", Items: []snapshot.Object{{"apiVersion": "v1", "kind": "Node", "metadata": map[string]any{"name": "ibm-worker-001", "labels": map[string]any{
				"acme-pool": "acme-hot", "acme.example/team": "acme-payments", "topology.kubernetes.io/zone": "eu-de-2", "node-role.kubernetes.io/worker": "", "ibm-cloud.kubernetes.io/zone": "eu-de-2"}}}}},
			{Group: "remediation.medik8s.io", Version: "v1alpha1", Resource: "nodehealthchecks", Items: []snapshot.Object{{
				"apiVersion": "remediation.medik8s.io/v1alpha1", "kind": "NodeHealthCheck", "metadata": map[string]any{"name": "workers"},
				"spec": map[string]any{"selector": map[string]any{
					"matchLabels": map[string]any{"acme.example/team": "acme-payments", "topology.kubernetes.io/zone": "eu-de-2"},
					"matchExpressions": []any{
						expr("acme-pool", "In", "acme-hot", "acme-cold"),
						expr("topology.kubernetes.io/zone", "In", "eu-de-2", "eu-de-3"),
						expr("ibm-cloud.kubernetes.io/zone", "NotIn", "eu-de-1"),
						expr("node-role.kubernetes.io/worker", "Exists"),
						expr("acme.example/team", "NotIn", "acme-legal"),
					}}},
			}}},
			{Group: "machine.openshift.io", Version: "v1beta1", Resource: "machinehealthchecks", Items: []snapshot.Object{{
				"apiVersion": "machine.openshift.io/v1beta1", "kind": "MachineHealthCheck", "metadata": map[string]any{"name": "mhc", "namespace": "openshift-machine-api"},
				"spec": map[string]any{"selector": map[string]any{"matchExpressions": []any{expr("acme-tier", "In", "acme-edge")}}},
			}}},
		},
	}
}

func TestACustomerLabelInASelectorIsHiddenWhereverItIsWrittenAndStillMatchesTheNode(t *testing.T) {
	out, err := fixtures.Sanitise(hostileSelectorBundle(), fixtures.Identity{ClusterName: "zorblat-prod-eude"})
	if err != nil {
		t.Fatal(err)
	}
	names, content := written(t, out)
	all := strings.ToLower(names + content)
	for _, s := range []string{"acme", "payments", "legal"} {
		if strings.Contains(all, s) {
			i := strings.Index(all, s)
			t.Errorf("%q survived: ...%s...", s, all[max(0, i-60):min(len(all), i+80)])
		}
	}
	var labels map[string]any
	var nhc snapshot.Object
	for _, l := range out.Lists {
		switch l.Resource {
		case "nodes":
			labels = l.Items[0].Map("metadata", "labels")
		case "nodehealthchecks":
			nhc = l.Items[0]
		}
	}
	// What the platform wrote is kept, so the zone selector still names the zone.
	if labels["topology.kubernetes.io/zone"] != "eu-de-2" || labels["ibm-cloud.kubernetes.io/zone"] != "eu-de-2" {
		t.Errorf("platform labels changed: %v", labels)
	}
	exprs := nhc.List("spec", "selector", "matchExpressions")
	if v, _ := exprs[1]["values"].([]any); len(v) != 2 || v[0] != "eu-de-2" || v[1] != "eu-de-3" {
		t.Errorf("the zone expression's values changed: %v", exprs[1])
	}
	// What the customer wrote is replaced the same way on the node and in the selector.
	key, val := exprs[0].Str("key"), ""
	if v, _ := exprs[0]["values"].([]any); len(v) == 2 {
		val, _ = v[0].(string)
	}
	if got, _ := labels[key].(string); key == "" || val == "" || got != val {
		t.Errorf("the node carries %s=%v but the selector asks for %s in (%s, ...)", key, labels[key], key, val)
	}
	for k, v := range nhc.Map("spec", "selector", "matchLabels") {
		if strings.HasPrefix(k, "topology") {
			continue
		}
		if got, _ := labels[k].(string); got != v {
			t.Errorf("the node carries %s=%v but matchLabels asks for %v", k, labels[k], v)
		}
	}
}

// The platform's domains are matched as domains, not as text: a customer domain that merely contains one is not
// the platform's, and its values are hidden.
func TestAKeyWhoseDomainOnlyContainsAPlatformDomainIsTheCustomersNotThePlatforms(t *testing.T) {
	b := hostileSelectorBundle()
	for i, l := range b.Lists {
		if l.Resource == "machinehealthchecks" {
			// A domain only an expression names.
			exprs := l.Items[0]["spec"].(map[string]any)["selector"].(map[string]any)["matchExpressions"].([]any)
			l.Items[0]["spec"].(map[string]any)["selector"].(map[string]any)["matchExpressions"] = append(exprs, map[string]any{"key": "globex.example/tier", "operator": "Exists"})
		}
		if l.Resource == "nodehealthchecks" {
			sel := l.Items[0]["spec"].(map[string]any)["selector"].(map[string]any)
			sel["matchLabels"].(map[string]any)["kubernetes.io.acme-corp.example/owner"] = "acme-finance"
			sel["matchLabels"].(map[string]any)["acmekubernetes.io/owner"] = "acme-ops"
			b.Lists[i] = l
		}
	}
	out, err := fixtures.Sanitise(b, fixtures.Identity{ClusterName: "zorblat-prod-eude"})
	if err != nil {
		t.Fatal(err)
	}
	names, content := written(t, out)
	all := strings.ToLower(names + content)
	for _, s := range []string{"acme", "finance", "globex"} {
		if strings.Contains(all, s) {
			i := strings.Index(all, s)
			t.Errorf("%q survived: ...%s...", s, all[max(0, i-60):min(len(all), i+80)])
		}
	}
}
