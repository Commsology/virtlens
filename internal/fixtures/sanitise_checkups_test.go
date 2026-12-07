package fixtures_test

import (
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func checkupBundle() *fixtures.Bundle {
	const node = "worker-acme-01"
	return &fixtures.Bundle{
		Meta: fixtures.Meta{BundleVersion: fixtures.BundleVersion, ClusterName: "example-cluster", CapturedAt: time.Date(2026, 11, 19, 9, 0, 0, 0, time.UTC), FullRead: true},
		Lists: []fixtures.List{
			{Version: "v1", Resource: "nodes", Items: []snapshot.Object{{"apiVersion": "v1", "kind": "Node", "metadata": map[string]any{"name": node}}}},
			{Group: "kubevirt.io", Version: "v1", Resource: "virtualmachines", Items: []snapshot.Object{{"apiVersion": "kubevirt.io/v1", "kind": "VirtualMachine",
				"metadata": map[string]any{"name": "acme-payroll-db", "namespace": "acme-payroll"}}}},
			{Version: "v1", Resource: "configmaps", Items: []snapshot.Object{
				{"apiVersion": "v1", "kind": "ConfigMap",
					"metadata": map[string]any{"name": "acme-latency-config", "namespace": "acme-payroll", "labels": map[string]any{"kiagnose/checkup-type": "kubevirt-vm-latency"}},
					"data": map[string]any{
						"spec.timeout": "5m", "spec.param.sourceNode": node, "spec.param.networkAttachmentDefinitionName": "acme-blue",
						"spec.param.notAParameterOfAnyCheckup": "hunter2", "something.else": "hunter2",
						"status.succeeded": "false", "status.failureReason": "VM acme-payroll-db on " + node + " 10.20.30.40 could not be reached",
						"status.startTimestamp": "2026-11-19T08:00:00Z", "status.result.sourceNode": node, "status.result.maxLatencyNanoSec": "244000"}},
				{"apiVersion": "v1", "kind": "ConfigMap",
					"metadata": map[string]any{"name": "acme-app-settings", "namespace": "acme-payroll"},
					"data":     map[string]any{"password": "hunter2"}},
			}},
		},
	}
}

// A checkup result is the one ConfigMap whose data VirtLens keeps; the data names nodes, VMs, networks and
// storage classes of the customer, so every value goes through the same replacement as the objects' own names.
func TestACheckupResultKeepsItsDataWithTheCustomersNamesAndAddressesReplaced(t *testing.T) {
	out, err := fixtures.Sanitise(checkupBundle(), fixtures.Identity{ClusterName: "example-cluster", APIHost: "api.example-cluster.example.com:6443"})
	if err != nil {
		t.Fatal(err)
	}
	names, content := written(t, out)
	all := strings.ToLower(names + content)
	for _, s := range []string{"acme", "payroll", "worker-acme-01", "10.20.30.40", "hunter2"} {
		if strings.Contains(all, s) {
			t.Errorf("%q survived", s)
		}
	}
	var checkup, other snapshot.Object
	var nodeName string
	for _, l := range out.Lists {
		for _, o := range l.Items {
			switch {
			case l.Resource == "nodes":
				nodeName = o.Str("metadata", "name")
			case l.Resource == "configmaps" && o.Map("metadata", "labels")["kiagnose/checkup-type"] != nil:
				checkup = o
			case l.Resource == "configmaps":
				other = o
			}
		}
	}
	data := checkup.Map("data")
	for _, k := range []string{"spec.timeout", "status.succeeded", "status.startTimestamp", "status.result.maxLatencyNanoSec", "status.failureReason", "spec.param.sourceNode"} {
		if data[k] == nil || data[k] == "" {
			t.Errorf("the sanitiser removed %s: %v", k, data)
		}
	}
	if data["spec.param.sourceNode"] != nodeName || data["status.result.sourceNode"] != nodeName || nodeName == "" {
		t.Errorf("a node is one fake wherever it is named: %v, node %q", data, nodeName)
	}
	for _, k := range []string{"spec.param.notAParameterOfAnyCheckup", "something.else"} {
		if _, ok := data[k]; ok {
			t.Errorf("the sanitiser kept %s, which no checkup documents", k)
		}
	}
	if other.Map("data") != nil {
		t.Errorf("another ConfigMap's data was kept: %v", other)
	}
}

// Guard: a ConfigMap that is not a checkup result keeps no data, whatever its name. The monitoring configuration
// holds remote-write URLs and credentials in config.yaml; the bundle keeps only what the collector projected.
func TestTheMonitoringConfigMapNeverKeepsItsDataInABundle(t *testing.T) {
	b := &fixtures.Bundle{
		Meta: fixtures.Meta{BundleVersion: fixtures.BundleVersion, ClusterName: "example-cluster", CapturedAt: time.Date(2026, 11, 21, 9, 0, 0, 0, time.UTC), FullRead: true},
		Lists: []fixtures.List{{Version: "v1", Resource: "configmaps", Name: "cluster-monitoring-config", Items: []snapshot.Object{{"apiVersion": "v1", "kind": "ConfigMap",
			"metadata":   map[string]any{"name": "cluster-monitoring-config", "namespace": "openshift-monitoring"},
			"data":       map[string]any{"config.yaml": "prometheusK8s:\n  remoteWrite:\n  - url: https://metrics.acme.example/write\n    bearerToken: hunter2\n"},
			"binaryData": map[string]any{"x": "aHVudGVyMg=="}, "prometheusK8s": map[string]any{"volumeClaimTemplate": false}}}}},
	}
	out, err := fixtures.Sanitise(b, fixtures.Identity{ClusterName: "example-cluster", APIHost: "api.example-cluster.example.com:6443"})
	if err != nil {
		t.Fatal(err)
	}
	names, content := written(t, out)
	all := strings.ToLower(names + content)
	for _, s := range []string{"acme", "hunter2", "remotewrite", "config.yaml", "binarydata", "aHVudGVyMg"} {
		if strings.Contains(all, strings.ToLower(s)) {
			t.Errorf("%q survived: %s", s, content)
		}
	}
	if !strings.Contains(names, "configmaps__cluster-monitoring-config") || !strings.Contains(all, "volumeclaimtemplate") {
		t.Errorf("the list or its one fact is gone: %s", names)
	}
}
