package httpapi_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/testcluster"
)

// The catalogue kinds, served by the fake cluster. team-b's objects carry a word
// no limited user of team-a may see.
func (e *invEnv) serveCatalogueKinds() {
	e.cluster.Define("", "v1", "events", "Event", true)
	e.cluster.Define("", "v1", "resourcequotas", "ResourceQuota", true)
	e.cluster.Define("", "v1", "limitranges", "LimitRange", true)
	e.cluster.Define("kubevirt.io", "v1", "virtualmachineinstancemigrations", "VirtualMachineInstanceMigration", true)
	e.cluster.Define("template.openshift.io", "v1", "templates", "Template", true)
	e.cluster.Define("instancetype.kubevirt.io", "v1beta1", "virtualmachinepreferences", "VirtualMachinePreference", true)
	e.cluster.Define("instancetype.kubevirt.io", "v1beta1", "virtualmachineclusterpreferences", "VirtualMachineClusterPreference", false)
	e.cluster.Define("forklift.konveyor.io", "v1beta1", "plans", "Plan", true)
	e.cluster.Define("operators.coreos.com", "v1alpha1", "clusterserviceversions", "ClusterServiceVersion", true)
	e.cluster.Define("hco.kubevirt.io", "v1beta1", "hyperconvergeds", "HyperConverged", true)
	now := "2026-11-19T08:00:00Z"
	for _, ns := range []string{"team-a", "team-b"} {
		secret := ""
		if ns == "team-b" {
			secret = "-secret"
		}
		e.cluster.Add("events", ns, "ev"+secret, map[string]any{"message": "event-message" + secret, "lastTimestamp": now,
			"involvedObject": map[string]any{"kind": "VirtualMachine", "name": "vm" + secret}})
		e.cluster.Add("resourcequotas", ns, "quota"+secret, map[string]any{"status": map[string]any{"hard": map[string]any{"cpu": "10"}, "used": map[string]any{"cpu": "1"}}})
		e.cluster.Add("limitranges", ns, "limit"+secret, map[string]any{"spec": map[string]any{"limits": []any{map[string]any{"type": "Container", "max": map[string]any{"cpu": "2"}}}}})
		e.cluster.Add("virtualmachineinstancemigrations", ns, "mig"+secret, map[string]any{"spec": map[string]any{"vmiName": "vm" + secret}, "status": map[string]any{"phase": "Failed"}})
		e.cluster.Add("templates", ns, "tpl"+secret, map[string]any{"metadata": map[string]any{"labels": map[string]any{"template.kubevirt.io/type": "vm"}}})
		e.cluster.Add("plans", ns, "plan"+secret, map[string]any{"spec": map[string]any{"provider": map[string]any{"source": map[string]any{"name": "src" + secret}}}})
		e.cluster.Add("clusterserviceversions", ns, "csv"+secret, map[string]any{"spec": map[string]any{"version": "1.0"}, "status": map[string]any{"phase": "Succeeded", "message": "csv-message" + secret}})
	}
	e.cluster.Add("virtualmachineclusterpreferences", "", "pref-cluster-secret", map[string]any{})
	e.cluster.Add("hyperconvergeds", "team-b", "hco-secret", map[string]any{"status": map[string]any{"conditions": []any{map[string]any{"type": "Degraded", "status": "True", "message": "hco-message-secret"}}}})
}

var catalogueSecrets = []string{"-secret", "event-message-secret", "csv-message-secret", "hco-message-secret", "team-b"}

var catalogueTablePaths = []string{"events", "quotas", "limits", "migrations", "templates", "mtv", "operators"}

func TestALimitedUserNeverReceivesAnotherNamespacesEventsQuotasLimitsMigrationsTemplatesPlansOrOperators(t *testing.T) {
	for _, order := range []string{"admin loads the shared snapshot first", "alice goes first"} {
		t.Run(order, func(t *testing.T) {
			e := newInvEnv(t, nil)
			e.serveCatalogueKinds()
			if strings.HasPrefix(order, "admin") {
				admin, _ := e.signIn(t, "tok-admin")
				for _, id := range catalogueTablePaths {
					if got := rowNames(t, e.get(t, "/api/v1/tables/"+id, admin)); len(got) == 0 {
						t.Fatalf("the full-read user sees no %s", id)
					}
				}
			}
			alice, _ := e.signIn(t, "tok-alice")
			for _, id := range catalogueTablePaths {
				for _, p := range []string{"/api/v1/tables/" + id, "/api/v1/tables/" + id + "?pageSize=500", "/api/v1/tables/" + id + "?q=secret", "/api/v1/tables/" + id + ".csv"} {
					r := e.get(t, p, alice)
					if r.StatusCode != 200 {
						t.Errorf("%s: %d %s", p, r.StatusCode, r.Body)
					}
					for _, secret := range catalogueSecrets {
						if strings.Contains(string(r.Body), secret) {
							t.Errorf("%s: %q reached a limited user: %.300s", p, secret, r.Body)
						}
					}
				}
			}
			for _, id := range []string{"events", "quotas", "limits", "migrations", "templates"} {
				for _, name := range rowNames(t, e.get(t, "/api/v1/tables/"+id, alice)) {
					if strings.Contains(name, "team-b") {
						t.Errorf("%s: alice sees %s", id, name)
					}
				}
			}
			if got := rowNames(t, e.get(t, "/api/v1/tables/events", alice)); len(got) != 1 || !strings.HasPrefix(got[0], "team-a/") {
				t.Errorf("alice's events %v", got)
			}
		})
	}
}

func TestAClusterScopedPreferenceIsRefusedToAUserWhoCannotListItAndNamedInTheNote(t *testing.T) {
	e := newInvEnv(t, nil)
	e.serveCatalogueKinds()
	alice, _ := e.signIn(t, "tok-alice")
	var tpl struct {
		State, StateMessage string
	}
	if err := json.Unmarshal(e.get(t, "/api/v1/tables/templates", alice).Body, &tpl); err != nil {
		t.Fatal(err)
	}
	if tpl.State != "ok" || !strings.Contains(tpl.StateMessage, "virtualmachineclusterpreferences.instancetype.kubevirt.io") {
		t.Errorf("templates for a limited user: %+v; the rows of the kinds she can read, with a note naming the cluster preferences she cannot", tpl)
	}
}

// A user who may list everything but the events is not a full-read user, so the
// snapshot a cluster admin read, which holds every namespace's events, is not
// shared with that user. The same for each kind the catalogue registered.
func TestAUserWhoCannotListAKindIsNotHandedTheSharedSnapshotThatHoldsIt(t *testing.T) {
	for table, forbidden := range map[string]string{
		"events": "events", "quotas": "resourcequotas", "limits": "limitranges", "migrations": "virtualmachineinstancemigrations", "mtv": "plans", "operators": "clusterserviceversions",
	} {
		t.Run(forbidden, func(t *testing.T) {
			e := newInvEnv(t, nil)
			e.serveCatalogueKinds()
			e.cluster.AddUser("tok-limited", testcluster.User{Name: "nora", All: true, Forbidden: []string{forbidden}})
			admin, _ := e.signIn(t, "tok-admin")
			if got := rowNames(t, e.get(t, "/api/v1/tables/"+table, admin)); len(got) == 0 {
				t.Fatalf("the full-read user sees no %s", table)
			}
			u, _ := e.signIn(t, "tok-limited")
			r := e.get(t, "/api/v1/tables/"+table, u)
			for _, secret := range []string{"event-message-secret", "csv-message-secret", "plan-secret", "mig-secret"} {
				if strings.Contains(string(r.Body), secret) && (forbidden == "events" || forbidden == "clusterserviceversions" || forbidden == "plans" || forbidden == "virtualmachineinstancemigrations") {
					t.Errorf("%q reached a user who may not list %s: %.300s", secret, forbidden, r.Body)
				}
			}
			var out struct {
				State, StateMessage string
				Rows                []any
			}
			if err := json.Unmarshal(r.Body, &out); err != nil {
				t.Fatal(err)
			}
			switch table {
			case "operators":
				// Always shows its rows; the refused kind is a row with the installed state not known.
			case "mtv":
				if out.State != "refused" && !strings.Contains(out.StateMessage, "plans") {
					t.Errorf("mtv for a user who may not list plans: state %q %q", out.State, out.StateMessage)
				}
			default:
				if out.State != "refused" {
					t.Errorf("%s for a user who may not list %s: state %q %q", table, forbidden, out.State, out.StateMessage)
				}
			}
		})
	}
}

// A plan's VM errors and conditions quote the VMware VMs, datastores and hosts of the
// source, which no sanitiser rule can find. The collector keeps no free text of an MTV
// object, so nothing it quotes reaches the snapshot, the table, the CSV or a captured bundle.
func TestAnMTVPlansFreeTextNeverReachesTheTableOrTheCSV(t *testing.T) {
	e := newInvEnv(t, nil)
	e.cluster.Define("forklift.konveyor.io", "v1beta1", "plans", "Plan", true)
	e.cluster.Define("forklift.konveyor.io", "v1beta1", "providers", "Provider", true)
	e.cluster.Add("plans", "openshift-mtv", "wave", map[string]any{
		"spec": map[string]any{"vms": []any{map[string]any{"name": "acme-sap-prod"}}},
		"status": map[string]any{
			"conditions": []any{map[string]any{"type": "VMNotFound", "status": "True", "category": "Critical", "reason": "NotFound", "message": "VM acme-sap-prod not found on esx-secret-07"}},
			"migration": map[string]any{"vms": []any{map[string]any{"phase": "CopyDisks",
				"error": map[string]any{"phase": "CopyDisks", "reasons": []any{"datastore ds-secret-01 of acme-sap-prod is full"}}}}}},
	})
	e.cluster.Add("providers", "openshift-mtv", "vc", map[string]any{"spec": map[string]any{"type": "vsphere", "url": "https://vcenter-secret.acme.corp/sdk"},
		"status": map[string]any{"conditions": []any{map[string]any{"type": "ConnectionFailed", "status": "True", "category": "Critical", "message": "dial tcp vcenter-secret.acme.corp:443 refused"}}}})
	admin, _ := e.signIn(t, "tok-admin")
	for _, p := range []string{"/api/v1/tables/mtv", "/api/v1/tables/mtv?q=secret", "/api/v1/tables/mtv.csv", "/api/v1/status"} {
		r := e.get(t, p, admin)
		if r.StatusCode != 200 {
			t.Fatalf("%s: %d", p, r.StatusCode)
		}
		for _, secret := range []string{"acme-sap-prod", "ds-secret-01", "esx-secret-07", "vcenter-secret"} {
			if strings.Contains(string(r.Body), secret) {
				t.Errorf("%s: %q reached the API: %.300s", p, secret, r.Body)
			}
		}
	}
	if body := string(e.get(t, "/api/v1/tables/mtv", admin).Body); !strings.Contains(body, "see the MTV plan in the console for details") {
		t.Errorf("the table does not point at the console: %.300s", body)
	}
}
