package tables_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

func refusing(ids ...string) snapshot.Scope {
	sc := snapshot.Scope{FullRead: true}
	for _, id := range ids {
		sc.Refusals = append(sc.Refusals, snapshot.Refusal{Resource: id, Verb: "list"})
	}
	return sc
}

func TestAPodNetworkIsNotKnownWhenTheNADsNeededToResolveItWereRefused(t *testing.T) {
	vm := vmWith("v", `{"name":"default","binding":{"name":"l2bridge"}}`, `{"name":"default","pod":{}}`)
	c := netSnap{vms: []string{vm}, scope: refusing(idNADs)}.rows(t, "nics")["team/v/default"]
	if c["network"] != nil || c["nad"] != nil {
		t.Errorf("network %v nad %v: with the NADs refused the pod network may be a primary UDN, so it is not known", c["network"], c["nad"])
	}
	udn := `{"metadata":{"name":"payroll","namespace":"team"},"spec":{"topology":"Layer2","layer2":{"role":"Primary"}}}`
	c = netSnap{vms: []string{vm}, udns: []string{udn}, scope: refusing(idNADs)}.rows(t, "nics")["team/v/default"]
	if c["network"] != "Primary UDN" {
		t.Errorf("a primary UDN that was read says what the pod network is: %v", c["network"])
	}
}

func TestThePrimaryIPAndThePrimaryInterfaceComeFromOneRule(t *testing.T) {
	// Secondary networks only: the first interface is the main one, but it has no
	// address, so the address comes from the second, and that interface is the primary one.
	vm := vmWith("v", `{"name":"a","bridge":{}},{"name":"b","bridge":{}}`, `{"name":"a","multus":{"networkName":"x"}},{"name":"b","multus":{"networkName":"y"}}`)
	vmi := vmiWith("v", `{"name":"a"},{"name":"b","ipAddress":"198.51.100.9"}`)
	s := netSnap{vms: []string{vm}, vmis: []string{vmi}}
	nics := s.rows(t, "nics")
	if nics["team/v/a"]["primary"] != "No" || nics["team/v/b"]["primary"] != "Yes" {
		t.Errorf("primary flags a=%v b=%v", nics["team/v/a"]["primary"], nics["team/v/b"]["primary"])
	}
	if got := s.rows(t, "vms")["team/v"]["ip"]; got != "198.51.100.9" {
		t.Errorf("primary IP %v", got)
	}
}

func TestEveryBundlesPrimaryInterfaceHoldsTheVMsPrimaryIP(t *testing.T) {
	for name, s := range map[string]*snapshot.Snapshot{
		"demo": demo.Generate(demo.DefaultSeed), "nic-states": netEdge(t, "nic-states").Snapshot(), "secondary-network-only": netEdge(t, "secondary-network-only").Snapshot(),
		"network-kinds": netEdge(t, "network-kinds").Snapshot(),
	} {
		vmIPs := map[string]tables.Cell{}
		for _, r := range netTable(t, "vms").Rows(s) {
			vmIPs[r.ID] = r.Cells["ip"]
		}
		primaries := map[string]int{}
		for _, r := range netTable(t, "nics").Rows(s) {
			if r.Cells["primary"] != "Yes" {
				continue
			}
			vm := r.Cells["namespace"].(string) + "/" + r.Cells["vm"].(string)
			primaries[vm]++
			if ip := vmIPs[vm]; ip != nil && ip != r.Cells["ipv4"] && ip != r.Cells["ipv6"] {
				t.Errorf("%s: %s: primary interface %s has %v/%v, the VM's primary IP is %v", name, vm, r.ID, r.Cells["ipv4"], r.Cells["ipv6"], ip)
			}
		}
		for vm, n := range primaries {
			if n != 1 {
				t.Errorf("%s: %s has %d primary interfaces", name, vm, n)
			}
		}
	}
}

func TestARefusedPolicysNameIsNotShownFromItsEnactments(t *testing.T) {
	e := nnce("node-1", "secret-policy", cond("Available", "True", "", "ok", "2026-11-19T09:05:00Z"))
	rows := netSnap{nnces: []string{e}, scope: refusing(idNNCPs)}.rows(t, "nodeNetwork")
	if len(rows) != 1 {
		t.Fatalf("rows %v", keys(rows))
	}
	for id, c := range rows {
		if strings.Contains(id, "secret-policy") {
			t.Errorf("the row id %q names the policy", id)
		}
		if c["policy"] != nil {
			t.Errorf("policy %v", c["policy"])
		}
		if c["node"] != "node-1" || c["status"] != "Available" {
			t.Errorf("the rest of the row is still shown: %v", c)
		}
	}
	// A policy that is merely not served keeps its name: nothing was refused.
	if got := (netSnap{nnces: []string{e}, missing: []string{idNNCPs}}).rows(t, "nodeNetwork")["node-1.secret-policy"]["policy"]; got != "secret-policy" {
		t.Errorf("policy %v", got)
	}
}

func TestAddressesInAConditionMessageAreRedactedInTheTable(t *testing.T) {
	msg := "failed on 10.243.64.5 (mac fa:16:3e:5a:6b:7c) via fd00:1::5 and 2001:db8::7/64: port eth1 not found"
	e := nnce("node-1", "br-vm", cond("Failing", "True", "FailedToConfigure", msg, "2026-11-19T09:05:00Z"))
	p := `{"metadata":{"name":"br-vm"},"status":{"conditions":[` + cond("Degraded", "True", "FailedToConfigure", "1 node failed: 192.0.2.7", "2026-11-19T09:05:00Z") + `]}}`
	for id, c := range (netSnap{nncps: []string{p}, nnces: []string{e}}).rows(t, "nodeNetwork") {
		got, _ := c["message"].(string)
		for _, leak := range []string{"10.243.64.5", "fa:16:3e", "fd00:1", "2001:db8", "192.0.2.7"} {
			if strings.Contains(got, leak) {
				t.Errorf("%s: %q survived in %q", id, leak, got)
			}
		}
		if !strings.Contains(got, "port eth1 not found") && !strings.Contains(got, "node failed") {
			t.Errorf("%s: the words were lost: %q", id, got)
		}
	}
	rows := netSnap{nncps: []string{p}}.rows(t, "nodeNetwork")
	if got := rows["policy/br-vm"]["message"]; got != "1 node failed: [address]" {
		t.Errorf("policy row message %v", got)
	}
}

func TestACUDNsNamespacesAreMarkedPartialWhenTheUserCannotListEveryNAD(t *testing.T) {
	owned := nad("team", "acme-localnet", localnetNA, "ClusterUserDefinedNetwork/acme-localnet")
	limited := snapshot.Scope{Namespaces: []string{"team"}}
	if got := (netSnap{cudns: []string{cudnLocalnet}, nads: []string{owned}, scope: limited}).rows(t, "networks")["CUDN/acme-localnet"]["namespaces"]; got != "team (and possibly others you cannot see)" {
		t.Errorf("limited user: %v", got)
	}
	if got := (netSnap{cudns: []string{cudnLocalnet}, scope: limited}).rows(t, "networks")["CUDN/acme-localnet"]["namespaces"]; got != "none you can see" {
		t.Errorf("limited user, none: %v", got)
	}
	if got := (netSnap{cudns: []string{cudnLocalnet}, nads: []string{owned}}).rows(t, "networks")["CUDN/acme-localnet"]["namespaces"]; got != "team" {
		t.Errorf("full-read user: %v", got)
	}
}

func TestAnEnactmentsMessageIsNotShownWhenThePoliciesWereRefused(t *testing.T) {
	e := nnce("node-1", "secret-policy", cond("Failing", "True", "FailedToConfigure", "policy secret-policy failed", "2026-11-19T09:05:00Z"))
	c := netSnap{nnces: []string{e}, scope: refusing(idNNCPs)}.rows(t, "nodeNetwork")
	for id, cells := range c {
		if cells["message"] != "not shown: you cannot read the policy" {
			t.Errorf("%s message %v", id, cells["message"])
		}
		if cells["status"] != "Failing" || cells["reason"] != "FailedToConfigure" {
			t.Errorf("the rest of the condition is still shown: %v", cells)
		}
	}
	// With nothing refused the message is shown.
	for _, cells := range (netSnap{nnces: []string{e}}).rows(t, "nodeNetwork") {
		if cells["message"] != "policy secret-policy failed" {
			t.Errorf("message %v", cells["message"])
		}
	}
	// A condition with no message has nothing to hide.
	quiet := nnce("node-2", "p", cond("Available", "True", "", "", "2026-11-19T09:05:00Z"))
	for _, cells := range (netSnap{nnces: []string{quiet}, scope: refusing(idNNCPs)}).rows(t, "nodeNetwork") {
		if cells["message"] != nil {
			t.Errorf("message %v", cells["message"])
		}
	}
}
