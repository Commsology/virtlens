package tables_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

const idNNSs = "nodenetworkstates.nmstate.io"

func stateSnapshot(t *testing.T, states ...string) *snapshot.Snapshot {
	t.Helper()
	return &snapshot.Snapshot{Scope: snapshot.Scope{FullRead: true}, Objects: map[string][]snapshot.Object{idNNSs: objs(t, states...)}}
}

// node-1 has a management card with a routable and a link-local IPv6 address, two
// cards in an LACP bond that sits in an OVS bridge, a VLAN on the bond, and a
// card that is down and has no MTU or speed reported.
const nodeOneState = `{"metadata":{"name":"node-1"},"status":{"lastSuccessfulUpdateTime":"2026-11-19T08:59:00Z","currentState":{"interfaces":[
 {"name":"eno1","type":"ethernet","state":"up","mtu":1500,"mac-address":"AA:BB:CC:00:00:01","ethernet":{"speed":25000},
  "ipv4":{"enabled":true,"dhcp":false,"address":[{"ip":"10.240.0.4","prefix-length":24}]},
  "ipv6":{"enabled":true,"address":[{"ip":"fd00::4","prefix-length":64},{"ip":"fe80::a8bb:ccff:fe00:1","prefix-length":64}]}},
 {"name":"eno2","type":"ethernet","state":"up","mtu":9000,"mac-address":"AA:BB:CC:00:00:02","controller":"bond0","ethernet":{"speed":25000}},
 {"name":"eno3","type":"ethernet","state":"up","mtu":9000,"mac-address":"AA:BB:CC:00:00:03","controller":"bond0","ethernet":{"speed":25000}},
 {"name":"eno4","type":"ethernet","state":"down","mac-address":"AA:BB:CC:00:00:04"},
 {"name":"bond0","type":"bond","state":"up","mtu":9000,"mac-address":"AA:BB:CC:00:00:02","controller":"br-vm","link-aggregation":{"mode":"802.3ad","port":["eno2","eno3"]}},
 {"name":"br-vm","type":"ovs-bridge","state":"up","mtu":9000,"mac-address":"AA:BB:CC:00:00:02","bridge":{"port":[{"name":"bond0"},{"name":"bond0.205"}]}},
 {"name":"bond0.205","type":"vlan","state":"up","mtu":9000,"vlan":{"base-iface":"bond0","id":205}},
 {"name":"lo","type":"loopback","state":"up","mtu":65536,"ipv4":{"enabled":true,"address":[{"ip":"127.0.0.1","prefix-length":8}]}}]}}}`

func TestEveryInterfaceOfANodeIsARowWithWhatNMStateReportsForIt(t *testing.T) {
	rows := cellsOf(t, "nodeNics", stateSnapshot(t, nodeOneState))
	if len(rows) != 8 {
		t.Fatalf("%d rows: %v", len(rows), keys(rows))
	}
	for id, want := range map[string]map[string]tables.Cell{
		"node-1/eno1": {"node": "node-1", "name": "eno1", "type": "ethernet", "state": "up", "mac": "aa:bb:cc:00:00:01", "mtu": int64(1500), "speed": int64(25000),
			"ipv4": "10.240.0.4/24", "ipv6": "fd00::4/64", "controller": nil, "bondMode": nil, "ports": nil},
		"node-1/eno2":      {"controller": "bond0", "mtu": int64(9000), "ipv4": nil, "ipv6": nil},
		"node-1/eno4":      {"state": "down", "mtu": nil, "speed": nil, "mac": "aa:bb:cc:00:00:04"},
		"node-1/bond0":     {"type": "bond", "bondMode": "802.3ad", "ports": "eno2, eno3", "controller": "br-vm", "speed": nil},
		"node-1/br-vm":     {"type": "ovs-bridge", "ports": "bond0, bond0.205", "bondMode": nil},
		"node-1/bond0.205": {"type": "vlan", "vlanId": int64(205), "baseInterface": "bond0", "mac": nil},
		"node-1/lo":        {"type": "loopback", "ipv4": "127.0.0.1/8", "mtu": int64(65536)},
	} {
		got, ok := rows[id]
		if !ok {
			t.Errorf("no row %s", id)
			continue
		}
		for k, w := range want {
			if got[k] != w {
				t.Errorf("%s %s = %#v, want %#v", id, k, got[k], w)
			}
		}
		if got["updated"] != "2026-11-19T08:59:00Z" {
			t.Errorf("%s updated %v", id, got["updated"])
		}
	}
}

func TestALinuxBridgeAndAnOVSBridgeBothListTheirPorts(t *testing.T) {
	rows := cellsOf(t, "nodeNics", stateSnapshot(t, `{"metadata":{"name":"node-2"},"status":{"currentState":{"interfaces":[
	 {"name":"br0","type":"linux-bridge","state":"up","bridge":{"port":[{"name":"eno1"}]}},{"name":"br1","type":"ovs-bridge","state":"up","bridge":{"port":[{"name":"eno2"},{"name":"eno3"}]}}]}}}`))
	if rows["node-2/br0"]["ports"] != "eno1" || rows["node-2/br1"]["ports"] != "eno2, eno3" {
		t.Errorf("%v %v", rows["node-2/br0"], rows["node-2/br1"])
	}
}

func TestTheRowsAreInNodeThenInterfaceOrderAndNeverMergeTwoNodes(t *testing.T) {
	two := `{"metadata":{"name":"node-2"},"status":{"currentState":{"interfaces":[{"name":"eno1","type":"ethernet","state":"up"}]}}}`
	var ids []string
	for _, r := range netTable(t, "nodeNics").Rows(stateSnapshot(t, two, nodeOneState)) {
		ids = append(ids, r.ID)
	}
	if got := strings.Join(ids, " "); !strings.HasPrefix(got, "node-1/bond0 node-1/bond0.205 ") || !strings.HasSuffix(got, " node-1/lo node-2/eno1") {
		t.Errorf("order %s", got)
	}
}

func TestANodeWhoseStateHasNoInterfacesIsOneRowWithEverythingElseNotKnown(t *testing.T) {
	rows := cellsOf(t, "nodeNics", stateSnapshot(t, `{"metadata":{"name":"node-3"},"status":{"lastSuccessfulUpdateTime":"2026-11-19T08:00:00Z"}}`))
	got, ok := rows["node-3"]
	if !ok || len(rows) != 1 {
		t.Fatalf("rows %v", rows)
	}
	for _, k := range []string{"name", "type", "state", "mac", "mtu", "speed", "ipv4", "ipv6"} {
		if got[k] != nil {
			t.Errorf("%s = %#v, want not known", k, got[k])
		}
	}
	if got["node"] != "node-3" || got["updated"] != "2026-11-19T08:00:00Z" {
		t.Errorf("%v", got)
	}
}

func TestWithoutNMStateTheNodeInterfaceTableSaysNotInstalled(t *testing.T) {
	tbl := netTable(t, "nodeNics")
	st := tbl.State(&snapshot.Snapshot{Scope: snapshot.Scope{FullRead: true}, Missing: []string{idNNSs}})
	if st.Kind != tables.StateNotInstalled || !strings.Contains(st.Message, "not installed") || !strings.Contains(st.Message, idNNSs) {
		t.Errorf("state %+v", st)
	}
	if rows := tbl.Rows(&snapshot.Snapshot{Missing: []string{idNNSs}}); len(rows) != 0 {
		t.Errorf("%d rows without NMState", len(rows))
	}
}

func TestAUserWhoMayNotListNodeNetworkStatesIsRefusedNotTold(t *testing.T) {
	s := &snapshot.Snapshot{Scope: snapshot.Scope{Refusals: []snapshot.Refusal{{Resource: idNNSs, Role: "view-cluster"}}}}
	if st := netTable(t, "nodeNics").State(s); st.Kind != tables.StateRefused {
		t.Errorf("state %+v", st)
	}
}

func TestTheNodeInterfaceColumnsAreDefinedOnceInTheRegistry(t *testing.T) {
	tbl := netTable(t, "nodeNics")
	if tbl.Needs != idNNSs || tbl.Title == "" {
		t.Errorf("needs %q title %q", tbl.Needs, tbl.Title)
	}
	node, ok := tbl.Column("node")
	if !ok || node.Type != tables.TypeLink || node.LinkTable != "nodes" || node.LinkColumn != "name" {
		t.Errorf("node column %+v", node)
	}
	for _, k := range []string{"node", "name", "type", "state", "mac", "mtu", "ipv4"} {
		if c, ok := tbl.Column(k); !ok || !c.Default {
			t.Errorf("column %s is missing or not shown by default", k)
		}
	}
	if _, ok := tbl.Column("driver"); ok {
		t.Error("a driver column would always be empty: NMState does not report one")
	}
}

func TestASpeedThatIsZeroOrNegativeIsNotKnownNeverZero(t *testing.T) {
	rows := cellsOf(t, "nodeNics", stateSnapshot(t, `{"metadata":{"name":"node-4"},"status":{"currentState":{"interfaces":[
	 {"name":"a","type":"ethernet","state":"down","ethernet":{"speed":0}},{"name":"b","type":"ethernet","state":"down","ethernet":{"speed":-1}},{"name":"c","type":"ethernet","state":"up","ethernet":{"speed":1000}}]}}}`))
	if rows["node-4/a"]["speed"] != nil || rows["node-4/b"]["speed"] != nil || rows["node-4/c"]["speed"] != int64(1000) {
		t.Errorf("%v %v %v", rows["node-4/a"]["speed"], rows["node-4/b"]["speed"], rows["node-4/c"]["speed"])
	}
	if c, _ := netTable(t, "nodeNics").Column("speed"); !strings.Contains(c.Help, "ethernet block") {
		t.Errorf("speed help %q should say which interfaces have a speed", c.Help)
	}
}
