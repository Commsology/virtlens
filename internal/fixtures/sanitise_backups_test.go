package fixtures_test

import (
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// A Velero backup and schedule name the customer's namespaces, label values, storage location and
// a failure that quotes an address. The namespace a backup selects must stay the namespace of the
// VM it selects (the same fake), or a captured bundle would show every VM as not covered.
func TestAVeleroBackupAndScheduleAreSanitisedAndStillSelectTheSameNamespace(t *testing.T) {
	const ns, loc, loc2, addr = "acme-payroll", "acme-s3-eu", "acme-s3-us", "10.9.8.7"
	b := &fixtures.Bundle{
		Meta: fixtures.Meta{BundleVersion: fixtures.BundleVersion, ClusterName: "example-cluster", CapturedAt: time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC), FullRead: true},
		Lists: []fixtures.List{
			{Group: "kubevirt.io", Version: "v1", Resource: "virtualmachines", Items: []snapshot.Object{{
				"apiVersion": "kubevirt.io/v1", "kind": "VirtualMachine", "metadata": map[string]any{"name": "payroll-db-01", "namespace": ns},
			}}},
			{Group: "velero.io", Version: "v1", Resource: "backups", Items: []snapshot.Object{{
				"apiVersion": "velero.io/v1", "kind": "Backup",
				"metadata": map[string]any{"name": "nightly-20261119", "namespace": "openshift-adp", "labels": map[string]any{"velero.io/storage-location": loc}},
				"spec":     map[string]any{"includedNamespaces": []any{ns, "acme-archive"}, "excludedNamespaces": []any{"acme-scratch", "acme-tmp-*", "*"}},
				"status":   map[string]any{"phase": "Failed", "startTimestamp": "2026-11-19T02:00:00Z", "failureReason": "dial tcp " + addr + ":443: refused by " + loc},
			}}},
			{Group: "velero.io", Version: "v1", Resource: "schedules", Items: []snapshot.Object{{
				"apiVersion": "velero.io/v1", "kind": "Schedule", "metadata": map[string]any{"name": "nightly", "namespace": "openshift-adp"},
				"spec": map[string]any{"schedule": "0 2 * * *", "template": map[string]any{"includedNamespaces": []any{ns}, "storageLocation": loc2}},
			}}},
		},
	}
	out, err := fixtures.Sanitise(b, fixtures.Identity{ClusterName: "example-cluster", APIHost: "api.example-cluster.example.com:6443"})
	if err != nil {
		t.Fatal(err)
	}
	names, content := written(t, out)
	all := strings.ToLower(names + content)
	for _, s := range []string{ns, loc, loc2, addr, "acme", "payroll", "archive", "scratch"} {
		if strings.Contains(all, s) {
			t.Errorf("%q survived", s)
		}
	}
	var vmNS, selected string
	for _, l := range out.Lists {
		for _, o := range l.Items {
			switch l.Resource {
			case "virtualmachines":
				vmNS = o.Str("metadata", "namespace")
			case "backups":
				if v, _ := o.Map("spec")["includedNamespaces"].([]any); len(v) == 2 {
					selected, _ = v[0].(string)
				}
			}
		}
	}
	if vmNS == "" || selected != vmNS {
		t.Errorf("the backup selects %q but the VM is in %q", selected, vmNS)
	}
}
