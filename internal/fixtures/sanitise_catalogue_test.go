package fixtures_test

import (
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// Real-looking values of the catalogue objects: events and live migrations of a
// customer's VM, an MTV plan and provider, and operator conditions that quote an
// address. Every string in realCatalogueStrings must be gone from the sanitised
// bundle; the reasons, kinds and phases the tables read must stay.
const (
	catNS       = "acme-payroll"
	catVM       = "payroll-db-01"
	catNode     = "wrk-acme-01"
	catNodeFQDN = "wrk-acme-01.corp.acmecorp.com"
	catPlan     = "acme-wave-1"
	catProvider = "vcenter-acme"
	catVCenter  = "vcenter.acme.corp"
	catSecret   = "acme-vcenter-credentials"
	catAddr     = "10.9.8.7"
	catAddr2    = "10.243.64.5"
)

var realCatalogueStrings = []string{
	catNS, catVM, catNode, catNodeFQDN, catPlan, catProvider, catVCenter, catSecret, catAddr, catAddr2, "acmecorp", "acme", "payroll",
}

func event(name, kind, obj, reason, msg string, extra map[string]any) snapshot.Object {
	o := snapshot.Object{
		"apiVersion": "v1", "kind": "Event",
		"metadata":       map[string]any{"name": name, "namespace": catNS, "creationTimestamp": "2026-11-19T08:00:00Z"},
		"involvedObject": map[string]any{"kind": kind, "name": obj, "namespace": catNS},
		"type":           "Warning", "reason": reason, "message": msg, "count": float64(2), "lastTimestamp": "2026-11-19T08:00:00Z",
		"source": map[string]any{"component": "kubelet", "host": catNode},
	}
	for k, v := range extra {
		o[k] = v
	}
	return o
}

func catalogueBundle(withNode bool) *fixtures.Bundle {
	lists := []fixtures.List{
		{Version: "v1", Resource: "events", Items: []snapshot.Object{
			event("e1", "VirtualMachineInstance", catVM, "FailedAttachVolume", "AttachVolume.Attach failed for volume "+catVM+"-root on node "+catNodeFQDN+": dial tcp "+catAddr+":8443: i/o timeout; see "+catAddr2+" and fe80::1 mac fa:16:3e:5a:6b:7c", nil),
			event("e2", "Pod", "virt-launcher-"+catVM+"-abcde", "Failed", "Error: "+catNode+" cannot pull quay.io/acme/payroll-agent:1 for "+catVM, map[string]any{"reportingInstance": catNode, "reportingComponent": "kubelet"}),
			event("e3", "PersistentVolumeClaim", catVM+"-root", "ProvisioningFailed", "failed to provision volume with StorageClass: "+catNS+"/"+catVM+"-root", nil),
		}},
		{Group: "kubevirt.io", Version: "v1", Resource: "virtualmachines", Items: []snapshot.Object{{
			"apiVersion": "kubevirt.io/v1", "kind": "VirtualMachine", "metadata": map[string]any{"name": catVM, "namespace": catNS},
		}}},
		{Group: "kubevirt.io", Version: "v1", Resource: "virtualmachineinstancemigrations", Items: []snapshot.Object{{
			"apiVersion": "kubevirt.io/v1", "kind": "VirtualMachineInstanceMigration",
			"metadata": map[string]any{"name": "kubevirt-migrate-vm-x7k2p", "namespace": catNS, "creationTimestamp": "2026-11-19T07:59:00Z"},
			"spec":     map[string]any{"vmiName": catVM},
			"status": map[string]any{"phase": "Failed", "migrationState": map[string]any{"sourceNode": catNode, "targetNode": catNodeFQDN, "failed": true,
				"failureReason": "dial tcp " + catAddr + ":49152: connect: no route to " + catNodeFQDN}},
		}}},
		{Group: "forklift.konveyor.io", Version: "v1beta1", Resource: "providers", Items: []snapshot.Object{{
			"apiVersion": "forklift.konveyor.io/v1beta1", "kind": "Provider",
			"metadata": map[string]any{"name": catProvider, "namespace": "openshift-mtv", "creationTimestamp": "2026-10-01T10:00:00Z"},
			"spec": map[string]any{"type": "vsphere", "url": "https://" + catVCenter + "/sdk", "secret": map[string]any{"name": catSecret, "namespace": "openshift-mtv"},
				"settings": map[string]any{"vddkInitImage": "quay.io/acme/vddk:9"}},
			"status": map[string]any{"phase": "Ready", "conditions": []any{map[string]any{"type": "ConnectionFailed", "status": "True", "category": "Critical",
				"message": "Get \"https://" + catVCenter + ":443/sdk\": dial tcp " + catAddr + ":443: refused"}}},
		}}},
		{Group: "forklift.konveyor.io", Version: "v1beta1", Resource: "plans", Items: []snapshot.Object{{
			"apiVersion": "forklift.konveyor.io/v1beta1", "kind": "Plan",
			"metadata": map[string]any{"name": catPlan, "namespace": "openshift-mtv", "creationTimestamp": "2026-11-01T10:00:00Z"},
			"spec": map[string]any{"warm": true, "provider": map[string]any{"source": map[string]any{"name": catProvider, "namespace": "openshift-mtv"}, "destination": map[string]any{"name": "host", "namespace": "openshift-mtv"}},
				"vms": []any{map[string]any{}}},
			"status": map[string]any{"conditions": []any{map[string]any{"type": "Ready", "status": "True", "category": "Required", "message": "The migration plan " + catPlan + " is ready."}},
				"migration": map[string]any{"vms": []any{map[string]any{"phase": "Init", "error": map[string]any{"phase": "Init", "reasons": []any{"cannot reach " + catAddr + " for " + catVM}}}}}},
		}}},
		{Group: "forklift.konveyor.io", Version: "v1beta1", Resource: "migrations", Items: []snapshot.Object{{
			"apiVersion": "forklift.konveyor.io/v1beta1", "kind": "Migration",
			"metadata": map[string]any{"name": catPlan + "-run-1", "namespace": "openshift-mtv"},
			"spec":     map[string]any{"plan": map[string]any{"name": catPlan, "namespace": "openshift-mtv"}},
		}}},
		{Group: "hco.kubevirt.io", Version: "v1beta1", Resource: "hyperconvergeds", Items: []snapshot.Object{{
			"apiVersion": "hco.kubevirt.io/v1beta1", "kind": "HyperConverged", "metadata": map[string]any{"name": "kubevirt-hyperconverged", "namespace": "openshift-cnv"},
			"status": map[string]any{"conditions": []any{map[string]any{"type": "Degraded", "status": "True", "reason": "NodeNotReady", "message": "node " + catNode + " at " + catAddr2 + " is not ready"}}},
		}}},
		{Group: "operators.coreos.com", Version: "v1alpha1", Resource: "clusterserviceversions", Items: []snapshot.Object{{
			"apiVersion": "operators.coreos.com/v1alpha1", "kind": "ClusterServiceVersion",
			"metadata": map[string]any{"name": "kubevirt-hyperconverged-operator.v4.21.17", "namespace": "openshift-cnv"},
			"status":   map[string]any{"phase": "Failed", "reason": "ComponentUnhealthy", "message": "installing: deployment on " + catNode + " is not ready"},
		}}},
		{Version: "v1", Resource: "resourcequotas", Items: []snapshot.Object{{
			"apiVersion": "v1", "kind": "ResourceQuota", "metadata": map[string]any{"name": "payroll-quota", "namespace": catNS},
			"status": map[string]any{"hard": map[string]any{"cpu": "10"}, "used": map[string]any{"cpu": "2"}},
		}}},
	}
	if withNode {
		lists = append(lists, fixtures.List{Version: "v1", Resource: "nodes", Items: []snapshot.Object{{
			"apiVersion": "v1", "kind": "Node", "metadata": map[string]any{"name": catNode, "labels": map[string]any{"kubernetes.io/hostname": catNode}},
		}}})
	}
	return &fixtures.Bundle{
		Meta:  fixtures.Meta{BundleVersion: fixtures.BundleVersion, ClusterName: "example-cluster", CapturedAt: time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC), FullRead: true, Namespaces: []string{catNS}},
		Lists: lists,
	}
}

func sanitisedCatalogue(t *testing.T, withNode bool) (*fixtures.Bundle, string) {
	t.Helper()
	out, err := fixtures.Sanitise(catalogueBundle(withNode), fixtures.Identity{ClusterName: "example-cluster", APIHost: "api.example-cluster.example.com:6443"})
	if err != nil {
		t.Fatal(err)
	}
	names, content := written(t, out)
	return out, strings.ToLower(names + content)
}

func TestNoRealStringOfTheCatalogueObjectsSurvivesWithOrWithoutTheNodeList(t *testing.T) {
	for _, withNode := range []bool{true, false} {
		_, all := sanitisedCatalogue(t, withNode)
		for _, s := range realCatalogueStrings {
			if i := strings.Index(all, strings.ToLower(s)); i >= 0 {
				t.Errorf("node list %v: %q survived: ...%s...", withNode, s, all[max(0, i-60):min(len(all), i+80)])
			}
		}
	}
}

func TestWhatTheCatalogueTablesReadSurvivesSanitising(t *testing.T) {
	out, all := sanitisedCatalogue(t, true)
	for _, s := range []string{"failedattachvolume", "virtualmachineinstance", "persistentvolumeclaim", "kubevirt-migrate-vm-x7k2p", "vsphere", "connectionfailed", "critical",
		"nodenotready", "componentunhealthy", "[address]" /* absent: addresses become fakes */} {
		if s == "[address]" {
			continue
		}
		if !strings.Contains(all, s) {
			t.Errorf("%q was lost", s)
		}
	}
	s := out.Snapshot()
	vm := s.VMs()[0].Str("metadata", "name")
	node := s.Nodes()[0].Str("metadata", "name")
	ev := map[string]snapshot.Object{}
	for _, e := range s.Of("events") {
		ev[e.Str("reason")] = e
	}
	// The launcher pod keeps its prefix and its VM's fake name, so the table can still read the VM from it.
	pod := ev["FailedAttachVolume"].Str("involvedObject", "name")
	if pod != vm {
		t.Errorf("the instance's event names %q, the VM is %q", pod, vm)
	}
	launcher := ev["Failed"].Str("involvedObject", "name")
	if launcher != "virt-launcher-"+vm+"-abcde" {
		t.Errorf("launcher pod name %q, want virt-launcher-%s-abcde", launcher, vm)
	}
	// An event's host, its reporting instance and a migration's nodes are the node's fake, so they still match a node row.
	if got := ev["FailedAttachVolume"].Str("source", "host"); got != node {
		t.Errorf("event host %q, node %q", got, node)
	}
	if got := ev["Failed"].Str("reportingInstance"); got != node {
		t.Errorf("reporting instance %q, node %q", got, node)
	}
	m := s.Of("virtualmachineinstancemigrations.kubevirt.io")[0]
	if m.Str("status", "migrationState", "sourceNode") != node || m.Str("spec", "vmiName") != vm {
		t.Errorf("migration %v", m)
	}
	// A plan names the provider the provider's own object names, under the same fake.
	provider := s.Of("providers.forklift.konveyor.io")[0].Str("metadata", "name")
	plan := s.Of("plans.forklift.konveyor.io")[0]
	if plan.Str("spec", "provider", "source", "name") != provider || provider == catProvider {
		t.Errorf("plan names provider %q, provider is %q", plan.Str("spec", "provider", "source", "name"), provider)
	}
	run := s.Of("migrations.forklift.konveyor.io")[0]
	if run.Str("spec", "plan", "name") != plan.Str("metadata", "name") {
		t.Errorf("run names plan %q, plan is %q", run.Str("spec", "plan", "name"), plan.Str("metadata", "name"))
	}
	if strings.Contains(provider, "acme") || strings.Contains(plan.Str("metadata", "name"), "acme") {
		t.Errorf("names kept: %q %q", provider, plan.Str("metadata", "name"))
	}
}

// A plan's and a provider's names are the customer's own even in openshift-mtv,
// a system namespace, where no other name is hidden.
func TestAPlanAndProviderInASystemNamespaceAreRenamedEvenWhenNoOtherObjectNamesThem(t *testing.T) {
	b := &fixtures.Bundle{Meta: fixtures.Meta{BundleVersion: fixtures.BundleVersion, ClusterName: "c", CapturedAt: time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC), FullRead: true},
		Lists: []fixtures.List{
			{Group: "forklift.konveyor.io", Version: "v1beta1", Resource: "providers", Items: []snapshot.Object{{"metadata": map[string]any{"name": "globex-esxi-prod", "namespace": "openshift-mtv"}, "spec": map[string]any{"type": "vsphere"}}}},
			{Group: "forklift.konveyor.io", Version: "v1beta1", Resource: "plans", Items: []snapshot.Object{{"metadata": map[string]any{"name": "globex-cutover-3", "namespace": "openshift-mtv"}}}},
		}}
	out, err := fixtures.Sanitise(b, fixtures.Identity{ClusterName: "c"})
	if err != nil {
		t.Fatal(err)
	}
	names, content := written(t, out)
	if all := strings.ToLower(names + content); strings.Contains(all, "globex") {
		t.Errorf("a customer's name survived: %s", content)
	}
}

// An event names the node it came from in source.host and, in the newer form, in
// reportingInstance. With no node list and no migration to say it is a node, those
// two fields are all there is.
func TestAnEventsHostAndReportingInstanceAreHiddenEvenWhenNothingElseNamesTheNode(t *testing.T) {
	b := &fixtures.Bundle{Meta: fixtures.Meta{BundleVersion: fixtures.BundleVersion, ClusterName: "c", CapturedAt: time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC), FullRead: true},
		Lists: []fixtures.List{{Version: "v1", Resource: "events", Items: []snapshot.Object{
			{"metadata": map[string]any{"name": "e", "namespace": "default"}, "reason": "Started", "message": "started on wrk-globex-07",
				"involvedObject": map[string]any{"kind": "Pod", "name": "virt-launcher-x-abcde"}, "source": map[string]any{"component": "kubelet", "host": "wrk-globex-07"}},
			{"metadata": map[string]any{"name": "f", "namespace": "default"}, "reason": "Created", "reportingInstance": "wrk-globex-09",
				"involvedObject": map[string]any{"kind": "Pod", "name": "virt-launcher-y-abcde"}},
		}}}}
	out, err := fixtures.Sanitise(b, fixtures.Identity{ClusterName: "c"})
	if err != nil {
		t.Fatal(err)
	}
	names, content := written(t, out)
	if all := strings.ToLower(names + content); strings.Contains(all, "globex") {
		t.Errorf("a node name survived: %s", content)
	}
}

// KubeVirt's tools name a migration they start kubevirt-migrate-vm-<5 characters>,
// kubevirt-evacuation-<...> or kubevirt-workload-update-<...>. The name says why
// the migration was started and nothing about the customer, and the Live
// migrations table reads the reason from it.
func TestTheNamesKubeVirtGivesItsOwnMigrationsAreKept(t *testing.T) {
	b := &fixtures.Bundle{Meta: fixtures.Meta{BundleVersion: fixtures.BundleVersion, ClusterName: "c", CapturedAt: time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC), FullRead: true, Namespaces: []string{"acme"}},
		Lists: []fixtures.List{{Group: "kubevirt.io", Version: "v1", Resource: "virtualmachineinstancemigrations", Items: []snapshot.Object{
			{"metadata": map[string]any{"name": "kubevirt-migrate-vm-x7k2p", "namespace": "acme"}, "spec": map[string]any{"vmiName": "db"}},
			{"metadata": map[string]any{"name": "kubevirt-evacuation-q9w8e", "namespace": "acme"}, "spec": map[string]any{"vmiName": "db"}},
			{"metadata": map[string]any{"name": "kubevirt-workload-update-abcde", "namespace": "acme"}, "spec": map[string]any{"vmiName": "db"}},
			{"metadata": map[string]any{"name": "acme-own-migration", "namespace": "acme"}, "spec": map[string]any{"vmiName": "db"}},
		}}}}
	out, err := fixtures.Sanitise(b, fixtures.Identity{ClusterName: "c"})
	if err != nil {
		t.Fatal(err)
	}
	var kept []string
	for _, m := range out.Snapshot().Of("virtualmachineinstancemigrations.kubevirt.io") {
		kept = append(kept, m.Str("metadata", "name"))
	}
	all := strings.Join(kept, " ")
	for _, want := range []string{"kubevirt-migrate-vm-x7k2p", "kubevirt-evacuation-q9w8e", "kubevirt-workload-update-abcde"} {
		if !strings.Contains(all, want) {
			t.Errorf("%s was renamed: %v", want, kept)
		}
	}
	if strings.Contains(all, "acme") {
		t.Errorf("a customer's migration name survived: %v", kept)
	}
}
