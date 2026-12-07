package tables_test

import (
	"bytes"
	"encoding/csv"
	"net"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

func clusterSnap(t *testing.T, infra, version, console string) *snapshot.Snapshot {
	t.Helper()
	s := &snapshot.Snapshot{Objects: map[string][]snapshot.Object{}}
	if infra != "" {
		s.Objects[snapshot.ResInfrastructures] = objs(t, infra)
	}
	if version != "" {
		s.Objects[snapshot.ResClusterVersions] = objs(t, version)
	}
	if console != "" {
		s.Objects[snapshot.ResConsoles] = objs(t, console)
	}
	return s
}

const (
	infraJSON   = `{"metadata":{"name":"cluster"},"status":{"infrastructureName":"lab-x7k2p","apiServerURL":"https://api.lab.example.test:6443","platformStatus":{"type":"IBMCloud"}}}`
	versionJSON = `{"metadata":{"name":"version"},"spec":{"clusterID":"aaaa-bbbb"},"status":{"desired":{"version":"4.21.9"}}}`
	consoleJSON = `{"metadata":{"name":"cluster"},"status":{"consoleURL":"https://console-openshift-console.apps.lab.example.test/"}}`
)

func TestClusterNameComesFromTheInfrastructureObjectAndTheUIDFromTheClusterVersion(t *testing.T) {
	c := tables.ClusterOf(clusterSnap(t, infraJSON, versionJSON, consoleJSON))
	if c.Name != "lab-x7k2p" || c.UID != "aaaa-bbbb" || c.APIURL != "https://api.lab.example.test:6443" ||
		c.OpenShiftVersion != "4.21.9" || c.Platform != "IBMCloud" {
		t.Fatalf("%+v", c)
	}
}

func TestClusterNameFallsBackToTheConsoleHostAndNeverIsClusterOrAnAddress(t *testing.T) {
	for name, tc := range map[string]struct{ infra, console, want string }{
		"no infrastructure object":     {"", consoleJSON, "apps.lab.example.test"},
		"infrastructure named cluster": {`{"status":{"infrastructureName":"cluster"}}`, consoleJSON, "apps.lab.example.test"},
		"infrastructure named an IPv4": {`{"status":{"infrastructureName":"10.1.2.3"}}`, consoleJSON, "apps.lab.example.test"},
		"console host is an address":   {"", `{"status":{"consoleURL":"https://10.1.2.3:443/"}}`, ""},
		"nothing at all":               {"", "", ""},
		"in-cluster service name":      {`{"status":{"infrastructureName":"api.openshift-apiserver.svc"}}`, consoleJSON, "apps.lab.example.test"},
		"service name with a port":     {`{"status":{"infrastructureName":"kubernetes.default.svc:443"}}`, consoleJSON, "apps.lab.example.test"},
		"service full name":            {`{"status":{"infrastructureName":"a.b.svc.cluster.local"}}`, consoleJSON, "apps.lab.example.test"},
		"a URL":                        {`{"status":{"infrastructureName":"https://api.lab.example.test:6443"}}`, consoleJSON, "apps.lab.example.test"},
		"a path":                       {`{"status":{"infrastructureName":"lab/prod"}}`, consoleJSON, "apps.lab.example.test"},
		"localhost":                    {`{"status":{"infrastructureName":"localhost"}}`, consoleJSON, "apps.lab.example.test"},
	} {
		t.Run(name, func(t *testing.T) {
			got := tables.ClusterOf(clusterSnap(t, tc.infra, "", tc.console)).Name
			if got != tc.want {
				t.Fatalf("name %q, want %q", got, tc.want)
			}
			if got == "cluster" || net.ParseIP(got) != nil {
				t.Fatalf("name %q is a placeholder or an address", got)
			}
		})
	}
}

func TestClusterOfANilSnapshotIsEmpty(t *testing.T) {
	if got := tables.ClusterOf(nil); got != (tables.ClusterInfo{}) {
		t.Fatalf("a nil snapshot gives %+v", got)
	}
}

func TestClusterTableIsOneRowAndNotAScreenTable(t *testing.T) {
	ct := tables.ClusterTable()
	if _, ok := tables.Get(ct.ID); ok {
		t.Fatalf("%q must not be a side-navigation table", ct.ID)
	}
	rows := ct.Rows(clusterSnap(t, infraJSON, versionJSON, consoleJSON))
	if len(rows) != 1 || rows[0].Cells["apiUrl"] != "https://api.lab.example.test:6443" || rows[0].Cells["openshiftVersion"] != "4.21.9" {
		t.Fatalf("%+v", rows)
	}
}

func TestACSVRowCarriesTheClusterNameAndUIDLast(t *testing.T) {
	tbl, _ := tables.Get("vms")
	q, _ := parse(t, "columns=name,namespace")
	var buf bytes.Buffer
	c := tables.ClusterInfo{Name: "lab-x7k2p", UID: "aaaa-bbbb"}
	if err := tables.WriteCSVFor(&buf, tbl, tbl.Select(sample(t), q), q.Columns, c); err != nil {
		t.Fatal(err)
	}
	recs, err := csv.NewReader(&buf).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(recs[0], "|"); got != "VM|Namespace|Cluster|Cluster UID" {
		t.Fatalf("header %s", got)
	}
	for _, r := range recs[1:] {
		if r[2] != "lab-x7k2p" || r[3] != "aaaa-bbbb" {
			t.Fatalf("row %q", r)
		}
	}
}
