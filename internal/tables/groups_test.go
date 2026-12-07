package tables_test

import (
	"slices"
	"testing"

	_ "github.com/neil1taylor/virtlens/internal/activity"
	_ "github.com/neil1taylor/virtlens/internal/reports"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// groupOf is the heading each table is listed under in the console plugin's table chooser (#343). A table that
// is not here fails the test, so a new table cannot be added without deciding where it is listed.
var groupOf = map[string]string{
	"vms": "Inventory", "nodes": "Inventory", "cpu": "Inventory", "memory": "Inventory", "cdroms": "Inventory",
	"devices": "Inventory", "templates": "Inventory", "migrations": "Inventory", "mtv": "Inventory",
	"events": "Inventory", "activity": "Inventory",
	"disks": "Storage", "partitions": "Storage", "storageClasses": "Storage", "pvcs": "Storage",
	"dataVolumes": "Storage", "images": "Storage", "snapshots": "Storage", "snapshotContents": "Storage",
	"nics": "Network", "networks": "Network", "nodeNetwork": "Network", "nodeNics": "Network",
	"quotas": "Platform", "limits": "Platform", "operators": "Platform", "certificates": "Platform",
	"nodeRemediation": "Platform", "checkups": "Platform", "findings": "Platform",
	"rightsize": "Reports", "licence": "Reports", "showback": "Reports", "capacity": "Reports", "drain": "Reports",
	"drainVMs": "Reports", "backups": "Reports", "netPolicies": "Reports", "drStatus": "Reports", "access": "Reports",
}

func TestTheGroupsAreTheFiveHeadingsInOrder(t *testing.T) {
	if want := []string{"Inventory", "Storage", "Network", "Platform", "Reports"}; !slices.Equal(tables.Groups, want) {
		t.Fatalf("groups %v, want %v", tables.Groups, want)
	}
}

func TestEveryTableIsListedUnderOneOfTheGroups(t *testing.T) {
	seen := map[string]bool{}
	for _, tbl := range tables.All() {
		seen[tbl.ID] = true
		want, known := groupOf[tbl.ID]
		if !known {
			t.Errorf("table %s: decide which group it is listed under and add it to groupOf", tbl.ID)
			continue
		}
		if tbl.Group != want {
			t.Errorf("table %s is in group %q, want %q", tbl.ID, tbl.Group, want)
		}
		if !slices.Contains(tables.Groups, tbl.Group) {
			t.Errorf("table %s: group %q is not one of %v", tbl.ID, tbl.Group, tables.Groups)
		}
	}
	for id := range groupOf {
		if !seen[id] {
			t.Errorf("groupOf names %s, which is not a table", id)
		}
	}
}
