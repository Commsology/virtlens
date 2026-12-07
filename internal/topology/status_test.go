package topology

import "testing"

func TestAnUnrecognisedStatusRanksAsNotKnownNeverAsOK(t *testing.T) {
	if got := worse(StatusOK, "mystery"); got != StatusUnknown {
		t.Fatalf("ok and a status nobody defined give %q", got)
	}
	if got := worse("mystery", StatusOff); got != StatusUnknown {
		t.Fatalf("a status nobody defined and off give %q", got)
	}
}

func TestAnEmptyStatusIsNotKnownForEveryKindOfObject(t *testing.T) {
	for name, got := range map[string]string{"vm": vmStatus(""), "node": nodeStatus(""), "claim": pvcStatus(""), "data volume": dataVolumeStatus("")} {
		if got != StatusUnknown {
			t.Errorf("%s with no status is drawn %q", name, got)
		}
	}
}

func TestAGroupSaysHowManyOfItsMembersAreNotKnown(t *testing.T) {
	h := &hub{node: Node{ID: "node:n", Label: "n"}, key: "n"}
	for i, st := range []string{StatusOK, StatusOK, StatusUnknown, StatusUnknown, StatusUnknown} {
		h.units = append(h.units, unit{group: "prod", nodes: []Node{{ID: string(rune('a' + i)), Status: st}}})
	}
	tr := &tree{view: ByNode, noun: "VMs",
		groupLink: func(*hub, string) *Link { return nil }, allLink: func(*hub, string) *Link { return nil }}
	items := tr.grouped(h)
	if len(items) != 1 || items[0].nodes[0].Detail != "5 VMs, 3 not known" || items[0].nodes[0].Status != StatusUnknown {
		t.Fatalf("%+v", items)
	}
	h.units = h.units[:2]
	if d := tr.grouped(h)[0].nodes[0].Detail; d != "2 VMs" {
		t.Fatalf("a group of known members says %q", d)
	}
}
