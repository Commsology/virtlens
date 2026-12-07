package tables_test

import (
	"strings"
	"testing"

	_ "github.com/neil1taylor/virtlens/internal/activity"
	"github.com/neil1taylor/virtlens/internal/fixtures"
	_ "github.com/neil1taylor/virtlens/internal/reports"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// consoleTables says, for every table in the registry, whether its rows link to an OpenShift console page.
// A table that is not here fails the test, so a new table cannot be added without a decision.
var consoleTables = map[string]bool{
	// A row is one object that has a console page.
	"vms": true, "nodes": true, "storageClasses": true, "pvcs": true, "dataVolumes": true, "images": true,
	"snapshots": true, "snapshotContents": true, "templates": true, "quotas": true, "limits": true,
	"migrations": true, "mtv": true, "networks": true, "nodeNetwork": true, "operators": true,
	"certificates": true, "nodeRemediation": true, "checkups": true, "access": true,
	// A row is one VM, one node or one namespace, and so is the object that has the page.
	"cpu": true, "memory": true, "rightsize": true, "backups": true, "drStatus": true, "drainVMs": true,
	"licence": true, "capacity": true, "drain": true, "showback": true,
	// A row is a result about an object; the link is to that object.
	"findings": true,
	// A row is a part of an object, or a record, that has no page of its own.
	"disks": false, "nics": false, "netPolicies": false, "nodeNics": false, "cdroms": false, "devices": false,
	"partitions": false, "events": false, "activity": false,
}

func TestEveryTableLinksToTheConsoleOrSaysWhyItCannot(t *testing.T) {
	seen := map[string]bool{}
	for _, tbl := range tables.All() {
		seen[tbl.ID] = true
		links, known := consoleTables[tbl.ID]
		if !known {
			t.Errorf("table %s: decide whether it links to the console and add it to consoleTables", tbl.ID)
			continue
		}
		key := "console"
		if tbl.ID == "access" { // its console column is the right to open a VM's console
			key = "consoleLink"
		}
		col, has := tbl.Column(key)
		switch {
		case links && !has:
			t.Errorf("table %s: has no console column", tbl.ID)
		case links && (col.Type != tables.TypeURL || col.Filter != tables.FilterNone || col.Help == "" || col.Source == "" || col.Unknown == ""):
			t.Errorf("table %s: console column is %+v", tbl.ID, col)
		case links && tbl.NoConsole != "":
			t.Errorf("table %s: has a console column and also a reason it has none", tbl.ID)
		case !links && has:
			t.Errorf("table %s: should have no console column", tbl.ID)
		case !links && tbl.NoConsole == "":
			t.Errorf("table %s: has no console column and gives no reason", tbl.ID)
		}
	}
	for id := range consoleTables {
		if !seen[id] {
			t.Errorf("consoleTables names %s, which is not a table", id)
		}
	}
}

func TestEveryConsoleLinkOfTheLabBundleIsOnTheConsoleAddress(t *testing.T) {
	b, err := fixtures.ReadFile("../../fixtures/lab-2026-11-21.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	s := b.Snapshot()
	vms, _ := tables.Get("vms")
	var base string
	for _, r := range vms.Rows(s) {
		if l, ok := r.Cells["console"].(string); ok {
			base = l[:strings.Index(l, "/k8s/")]
			break
		}
	}
	if base == "" {
		t.Fatal("the lab bundle gives the VMs no console link")
	}
	for id, links := range consoleTables {
		if !links {
			continue
		}
		tbl, _ := tables.Get(id)
		n := 0
		for _, r := range tbl.Rows(s) {
			key := "console"
			if id == "access" {
				key = "consoleLink"
			}
			switch l := r.Cells[key].(type) {
			case nil:
			case string:
				n++
				if !strings.HasPrefix(l, base+"/k8s/") || strings.Contains(l, "//k8s") || strings.Contains(l, " ") {
					t.Errorf("%s row %s: %q", id, r.ID, l)
				}
			default:
				t.Errorf("%s row %s: console is %T", id, r.ID, l)
			}
		}
		// The lab has no cert-manager Certificate, the only certificate row that is an object.
		if total := len(tbl.Rows(s)); total > 0 && n == 0 && id != "certificates" {
			t.Errorf("%s: none of %d rows links", id, total)
		}
	}
}
