package export_test

import (
	"bytes"
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/demo"
	"github.com/neil1taylor/virtlens/internal/export"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// ---- host keys that look like numbers ------------------------------------------

// A YAML 1.1 reader takes 1.10 for the number 1.1; Ansible then refuses the whole
// inventory ("Host pattern 1.1 must be a string"), and two hosts would become one.
func TestAHostKeyThatLooksLikeANumberIsQuotedSoItStaysAStringAndTwoHostsStayTwo(t *testing.T) {
	snap := demo.Snapshot()
	for i, p := range [][2]string{{"1", "10"}, {"1", "1"}, {"2", "5"}} {
		meta := snap.VMs()[i]["metadata"].(map[string]any)
		meta["name"], meta["namespace"] = p[0], p[1]
	}
	inv, text := ansibleOf(t, report(t, snap, ""))
	if len(inv.All.Hosts) != 50 {
		t.Fatalf("%d hosts for 50 VMs: two keys read as one number", len(inv.All.Hosts))
	}
	for _, key := range []string{"1.10", "1.1", "2.5"} {
		if _, ok := inv.All.Hosts[key]; !ok {
			t.Errorf("no host %q", key)
		}
		if !strings.Contains(text, "\n    \""+key+"\":\n") {
			t.Errorf("host key %q is not a quoted scalar", key)
		}
		found := false
		for _, c := range inv.All.Children {
			if _, ok := c.Hosts[key]; ok {
				found = true
			}
		}
		if !found || !strings.Contains(text, "        \""+key+"\": {}") {
			t.Errorf("host %q is not listed, quoted, in a group", key)
		}
	}
}

// ---- addresses the guest agent can make up --------------------------------------

func addressRow(ip string) tables.Row {
	return tables.Row{ID: "ns/vm", Cells: map[string]tables.Cell{"name": "vm", "namespace": "ns", "ip": ip}}
}

func TestOnlyAPlainRoutableAddressBecomesAnsibleHost(t *testing.T) {
	for _, c := range []struct {
		ip   string
		want bool
	}{
		{"10.205.4.31", true}, {"192.168.1.5", true}, {"2001:db8::1", true}, {"fd00::5", true},
		{"2001:db8::1%ab cd", false}, {"2001:db8::1%eth0", false}, {"0.0.0.0", false}, {"::", false},
		{"224.0.0.1", false}, {"ff02::1", false}, {"127.0.0.1", false}, {"::1", false},
		{"169.254.1.1", false}, {"fe80::1", false}, {"::FFFF:1.2.3.4", false}, {"2001:DB8::1", false},
		{"2001:0db8:0:0:0:0:0:1", false}, {" 10.0.0.1", false}, {"10.0.0.1 ", false}, {"", false}, {"web-01", false},
	} {
		r := &export.Report{Info: info, VMs: []tables.Row{addressRow(c.ip)}}
		inv, text := ansibleOf(t, r)
		vars := inv.All.Hosts["vm.ns"]
		_, has := vars["ansible_host"]
		_, inGroup := inv.All.Children["virtlens_address_not_known"].Hosts["vm.ns"]
		if has != c.want || (vars["virtlens_address_known"] == true) != c.want || inGroup == c.want {
			t.Errorf("%q: ansible_host %v, known %v, in the no-address group %v, want usable=%v\n%s", c.ip, has, vars["virtlens_address_known"], inGroup, c.want, text)
		}
		if c.want && vars["ansible_host"] != c.ip {
			t.Errorf("%q became %v", c.ip, vars["ansible_host"])
		}
	}
}

// ---- the file is written in pieces, and stops when the writer says stop ---------

type stopWriter struct {
	max, total, accepted, afterStop int
	stopped                         bool
}

var errStop = errors.New("stop")

func (w *stopWriter) Write(p []byte) (int, error) {
	if w.stopped {
		w.afterStop++
		return 0, errStop
	}
	if w.total+len(p) > w.max {
		w.stopped = true
		return 0, errStop
	}
	w.total += len(p)
	w.accepted++
	return len(p), nil
}

func TestJSONAndTheInventoryAreStreamedAndStopAtTheFirstFailedWrite(t *testing.T) {
	r := report(t, demo.Snapshot(), "")
	for name, write := range map[string]func(*stopWriter) error{
		"json":    func(w *stopWriter) error { return r.WriteJSON(w) },
		"ansible": func(w *stopWriter) error { return r.WriteAnsible(w) },
		"html":    func(w *stopWriter) error { return r.WriteHTML(w) },
	} {
		w := &stopWriter{max: 20000}
		if err := write(w); !errors.Is(err, errStop) {
			t.Errorf("%s: error %v, want the writer's", name, err)
		}
		if w.accepted < 5 {
			t.Errorf("%s: %d writes before the stop: the file was built whole and written at once", name, w.accepted)
		}
		if w.afterStop != 0 {
			t.Errorf("%s: %d writes after the writer failed", name, w.afterStop)
		}
	}
}

// ---- the PDF says what it cannot show --------------------------------------------

func TestThePDFSaysOnThePageThatOtherCharactersShowAsAQuestionMark(t *testing.T) {
	doc := pdfOf(t, report(t, demo.Snapshot(), ""))
	if !strings.Contains(doc, "outside Western European text are shown as ?") {
		t.Error("the page does not say that some characters are shown as ?")
	}
}

func TestACutLineEndsWithThreeDotsNotAQuestionMark(t *testing.T) {
	long := strings.Repeat("abcdefghij ", 40)
	doc := pdfOf2(t, demo.Snapshot(), export.Info{User: long, Version: "v1", At: at, ClusterFallback: "x"})
	var line string
	for _, l := range strings.Split(doc, "\n") {
		if strings.HasPrefix(l, "(Exported by:") || strings.HasPrefix(l, "(  abc") {
			line = l
		}
	}
	if !regexp.MustCompile(`\.\.\.\) Tj`).MatchString(doc) {
		t.Errorf("no cut line ends with ...:\n%s", line)
	}
	for _, l := range strings.Split(doc, "\n") {
		if strings.Contains(l, "abcdefghij") && strings.Contains(l, "?") {
			t.Errorf("a cut line holds a ?: %q", l)
		}
	}
}

// ---- what the selection did not narrow, and a selection that matches nothing -----

func TestATableTheVMSelectionDoesNotNarrowSaysItIsTheWholeCluster(t *testing.T) {
	r := report(t, demo.Snapshot(), "namespace=prod&section=vms,nodes,disks")
	doc := htmlOf(t, r)
	nodes := doc[strings.Index(doc, `<section id="t-nodes"`):]
	nodes = nodes[:strings.Index(nodes, "</section>")]
	if !strings.Contains(strings.ToLower(nodes), "whole cluster") {
		t.Error("the HTML nodes section does not say it is not narrowed")
	}
	disks := doc[strings.Index(doc, `<section id="t-disks"`):]
	disks = disks[:strings.Index(disks, "</section>")]
	if strings.Contains(strings.ToLower(disks), "whole cluster") {
		t.Error("a narrowed section says it is the whole cluster")
	}
	d, _ := jsonOf(t, r)
	for _, jt := range d.Tables {
		if (jt.ID == "nodes") != (jt.WholeCluster) {
			t.Errorf("json table %s: wholeCluster %v", jt.ID, jt.WholeCluster)
		}
	}
	pdf := pdfOf(t, r)
	for _, label := range []string{"Nodes: ", "Findings: "} {
		if !regexp.MustCompile(`\(` + label + `[^\n]*whole cluster`).MatchString(pdf) {
			t.Errorf("the PDF line %q does not say whole cluster", label)
		}
	}
	if strings.Contains(strings.ToLower(htmlOf(t, report(t, demo.Snapshot(), "section=nodes"))), "whole cluster") {
		t.Error("with no selection nothing is 'not narrowed'")
	}
}

func TestASelectionThatMatchesNoVMSaysSoInEveryFormat(t *testing.T) {
	r := report(t, demo.Snapshot(), "namespace=prod&label=app=nothing")
	if doc := strings.ToLower(htmlOf(t, r)); !strings.Contains(doc, "no vm matched this selection") {
		t.Error("HTML")
	}
	d, raw := jsonOf(t, r)
	if !bytes.Contains(bytes.ToLower(raw), []byte("no vm matched this selection")) || d.VMsMatched == nil || *d.VMsMatched != 0 {
		t.Errorf("JSON: %v", d.VMsMatched)
	}
	if !strings.Contains(strings.ToLower(pdfOf(t, r)), "no vm matched this selection") {
		t.Error("PDF")
	}
	inv, text := ansibleOf(t, r)
	if inv.All.Vars["virtlens_vms_matched"] != float64(0) || !strings.Contains(strings.ToLower(text), "no vm matched this selection") {
		t.Errorf("inventory: %v", inv.All.Vars["virtlens_vms_matched"])
	}
	if doc := strings.ToLower(htmlOf(t, report(t, demo.Snapshot(), "namespace=prod"))); strings.Contains(doc, "no vm matched") {
		t.Error("a selection that matches says it matched nothing")
	}
}
