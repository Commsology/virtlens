package httpapi_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/testcluster"
)

// The network kinds, served by the fake cluster the way a ROVS cluster serves them.
func (e *invEnv) serveNetworkKinds() {
	e.cluster.Define("k8s.cni.cncf.io", "v1", "network-attachment-definitions", "NetworkAttachmentDefinition", true)
	e.cluster.Define("k8s.ovn.org", "v1", "userdefinednetworks", "UserDefinedNetwork", true)
	e.cluster.Define("k8s.ovn.org", "v1", "clusteruserdefinednetworks", "ClusterUserDefinedNetwork", false)
	e.cluster.Define("nmstate.io", "v1", "nodenetworkconfigurationpolicies", "NodeNetworkConfigurationPolicy", false)
	e.cluster.Define("nmstate.io", "v1beta1", "nodenetworkconfigurationenactments", "NodeNetworkConfigurationEnactment", false)
	nad := func(ns, name, cidr string) map[string]any {
		return map[string]any{"spec": map[string]any{"config": `{"type":"cnv-bridge","bridge":"br-vm","vlan":205,"ipam":{"type":"whereabouts","range":"` + cidr + `"}}`}}
	}
	e.cluster.Add("network-attachment-definitions", "team-a", "nad-a", nad("team-a", "nad-a", "10.1.0.0/24"))
	e.cluster.Add("network-attachment-definitions", "team-b", "nad-b-secret", nad("team-b", "nad-b-secret", "10.99.7.0/24"))
	e.cluster.Add("userdefinednetworks", "team-b", "udn-b-secret", map[string]any{"spec": map[string]any{"topology": "Layer2", "layer2": map[string]any{"role": "Secondary"}}})
	e.cluster.Add("clusteruserdefinednetworks", "", "cudn-secret", map[string]any{"spec": map[string]any{"network": map[string]any{"topology": "Localnet", "localnet": map[string]any{"role": "Secondary"}}}})
	e.cluster.Add("nodenetworkconfigurationpolicies", "", "nncp-secret", map[string]any{"spec": map[string]any{"desiredState": map[string]any{}},
		"status": map[string]any{"conditions": []any{map[string]any{"type": "Available", "status": "True", "message": "policy-message-secret"}}}})
	e.cluster.Add("nodenetworkconfigurationenactments", "", "node-b.nncp-secret", map[string]any{
		"metadata": map[string]any{"labels": map[string]any{"nmstate.io/node": "node-b", "nmstate.io/policy": "nncp-secret"}},
		"status":   map[string]any{"conditions": []any{map[string]any{"type": "Available", "status": "True"}}}})
}

var networkSecrets = []string{"nad-b-secret", "udn-b-secret", "cudn-secret", "nncp-secret", "10.99.7", "team-b"}

func TestALimitedUserNeverReceivesAnotherNamespacesNetworksOrAClusterScopedNetworkObject(t *testing.T) {
	for _, order := range []string{"admin loads the shared snapshot first", "alice goes first"} {
		t.Run(order, func(t *testing.T) {
			e := newInvEnv(t, nil)
			e.serveNetworkKinds()
			if strings.HasPrefix(order, "admin") {
				admin, _ := e.signIn(t, "tok-admin")
				if got := rowNames(t, e.get(t, "/api/v1/tables/networks", admin)); len(got) < 4 {
					t.Fatalf("the full-read user sees %v", got)
				}
			}
			alice, _ := e.signIn(t, "tok-alice")
			for _, p := range []string{
				"/api/v1/tables/networks", "/api/v1/tables/networks?pageSize=500", "/api/v1/tables/networks?q=secret", "/api/v1/tables/networks?filter=kind:eq:CUDN",
				"/api/v1/tables/networks.csv", "/api/v1/tables/nodeNetwork", "/api/v1/tables/nodeNetwork?q=nncp", "/api/v1/tables/nodeNetwork.csv",
				"/api/v1/tables/nics", "/api/v1/tables/nics?q=team-b", "/api/v1/tables/nics.csv", "/api/v1/status",
			} {
				r := e.get(t, p, alice)
				if r.StatusCode != 200 {
					t.Errorf("%s: %d %s", p, r.StatusCode, r.Body)
				}
				for _, secret := range networkSecrets {
					if strings.Contains(string(r.Body), secret) {
						t.Errorf("%s: %q reached a limited user: %.300s", p, secret, r.Body)
					}
				}
			}
			got := rowNames(t, e.get(t, "/api/v1/tables/networks", alice))
			if len(got) != 1 || got[0] != "NAD/team-a/nad-a" {
				t.Errorf("alice sees %v, want only NAD/team-a/nad-a", got)
			}
		})
	}
}

func TestTheClusterScopedNetworkTablesAreRefusedToAUserWhoCannotListThem(t *testing.T) {
	e := newInvEnv(t, nil)
	e.serveNetworkKinds()
	alice, _ := e.signIn(t, "tok-alice")
	var nn struct {
		State, StateMessage string
	}
	if err := json.Unmarshal(e.get(t, "/api/v1/tables/nodeNetwork", alice).Body, &nn); err != nil {
		t.Fatal(err)
	}
	if nn.State != "refused" || !strings.Contains(nn.StateMessage, "nodenetworkconfigurationpolicies.nmstate.io") {
		t.Errorf("node network policies for a limited user: %+v", nn)
	}
	var nets struct {
		State, StateMessage string
	}
	if err := json.Unmarshal(e.get(t, "/api/v1/tables/networks", alice).Body, &nets); err != nil {
		t.Fatal(err)
	}
	if nets.State != "ok" || !strings.Contains(nets.StateMessage, "clusteruserdefinednetworks.k8s.ovn.org") || strings.Contains(nets.StateMessage, "network-attachment-definitions") {
		t.Errorf("networks for a limited user: %+v; the rows of the kinds she can read are shown, with a note naming the one she cannot", nets)
	}
}

// A user who may list every VM and node but not the node network policies is
// not a full-read user, so the snapshot a cluster admin read, which holds them,
// is not shared with that user. Enactments are a kind of their own: a user who
// may list them keeps those rows.
func TestAUserWhoCannotListPoliciesIsNotHandedTheSharedSnapshotThatHoldsThem(t *testing.T) {
	for name, forbidden := range map[string][]string{
		"policies only":           {"nodenetworkconfigurationpolicies"},
		"policies and enactments": {"nodenetworkconfigurationpolicies", "nodenetworkconfigurationenactments"},
		"enactments only":         {"nodenetworkconfigurationenactments"},
	} {
		t.Run(name, func(t *testing.T) {
			e := newInvEnv(t, nil)
			e.serveNetworkKinds()
			e.cluster.AddUser("tok-limited", testcluster.User{Name: "nora", All: true, Forbidden: forbidden})
			admin, _ := e.signIn(t, "tok-admin")
			if got := rowNames(t, e.get(t, "/api/v1/tables/nodeNetwork", admin)); len(got) != 1 {
				t.Fatalf("the full-read user sees %v", got)
			}
			u, _ := e.signIn(t, "tok-limited")
			r := e.get(t, "/api/v1/tables/nodeNetwork", u)
			body := string(r.Body)
			var out struct{ State string }
			_ = json.Unmarshal(r.Body, &out)
			for _, f := range forbidden {
				if f == "nodenetworkconfigurationpolicies" {
					var rows struct {
						Rows []struct{ Cells map[string]any }
					}
					_ = json.Unmarshal(r.Body, &rows)
					for _, row := range rows.Rows {
						if row.Cells["policyStatus"] != nil {
							t.Errorf("a policy's status reached a user who may not list policies: %v", row.Cells)
						}
					}
				}
				if f == "nodenetworkconfigurationpolicies" && len(forbidden) == 1 && strings.Contains(body, "nncp-secret") {
					t.Errorf("a refused policy's name reached a user who reads its enactments: %.300s", body)
				}
				if f == "nodenetworkconfigurationenactments" && strings.Contains(body, "node-b.nncp-secret") {
					t.Errorf("an enactment reached a user who may not list enactments: %.300s", body)
				}
			}
			if len(forbidden) == 2 && out.State != "refused" {
				t.Errorf("state %q, want refused", out.State)
			}
		})
	}
}
