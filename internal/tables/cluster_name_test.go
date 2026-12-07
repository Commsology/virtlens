package tables_test

import (
	"testing"

	"github.com/neil1taylor/virtlens/internal/tables"
)

func TestAConfiguredClusterNameBeatsTheOneTheClusterGivesItself(t *testing.T) {
	s := clusterSnap(t, infraJSON, versionJSON, consoleJSON)
	s.ClusterName = "prod-east"
	c := tables.ClusterOf(s)
	if c.Name != "prod-east" {
		t.Errorf("name %q, want the configured prod-east", c.Name)
	}
	if c.UID != "aaaa-bbbb" {
		t.Errorf("uid %q, want the cluster's own", c.UID)
	}
}
