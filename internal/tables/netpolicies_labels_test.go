package tables_test

import (
	"strings"
	"testing"
	"time"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

func policyVM(name, state string, vmLabels, tplLabels map[string]any, secondary string) (vm snapshot.Object) {
	meta := map[string]any{"name": name, "namespace": "prod"}
	if vmLabels != nil {
		meta["labels"] = vmLabels
	}
	tplMeta := map[string]any{}
	if tplLabels != nil {
		tplMeta["labels"] = tplLabels
	}
	spec := map[string]any{"networks": []any{map[string]any{"name": "default", "pod": map[string]any{}}}, "domain": map[string]any{"devices": map[string]any{"interfaces": []any{map[string]any{"name": "default", "masquerade": map[string]any{}}}}}}
	if secondary != "" {
		spec["networks"] = []any{map[string]any{"name": "vlan", "multus": map[string]any{"networkName": secondary}}}
		spec["domain"] = map[string]any{"devices": map[string]any{"autoattachPodInterface": false, "interfaces": []any{map[string]any{"name": "vlan", "bridge": map[string]any{}}}}}
	}
	return snapshot.Object{"metadata": meta, "spec": map[string]any{"template": map[string]any{"metadata": tplMeta, "spec": spec}}, "status": map[string]any{"printableStatus": state}}
}

func policyVMI(name string, labels map[string]any) snapshot.Object {
	return snapshot.Object{"metadata": map[string]any{"name": name, "namespace": "prod", "labels": labels}, "status": map[string]any{"nodeName": "n1"}}
}

// Which labels a launcher pod will carry: the running instance's, else the template's; never the VM object's own.
func TestTheLabelsAPolicyIsMatchedAgainstAreTheInstancesElseTheTemplatesAndNeverTheVMObjects(t *testing.T) {
	web, other := map[string]any{"app": "web"}, map[string]any{"app": "other"}
	s := &snapshot.Snapshot{TakenAt: time.Now(), Scope: snapshot.Scope{FullRead: true}, Objects: map[string][]snapshot.Object{
		snapshot.ResVMs: {
			policyVM("stopped", "Stopped", nil, web, ""),
			policyVM("running-new", "Running", nil, other, ""),
			policyVM("running-old", "Running", nil, web, ""),
			policyVM("object-only", "Stopped", web, nil, ""),
		},
		snapshot.ResVMIs: {policyVMI("running-new", web), policyVMI("running-old", other)},
		snapshot.ResNetworkPolicies: {{"metadata": map[string]any{"name": "web", "namespace": "prod"},
			"spec": map[string]any{"podSelector": map[string]any{"matchLabels": map[string]any{"app": "web"}}, "policyTypes": []any{"Ingress"}}}},
	}}
	got := policyRows(t, s)
	for id, want := range map[string]string{
		"prod/stopped/default":     covSelected, // the template's labels
		"prod/running-new/default": covSelected, // the instance says web, the template says other
		"prod/running-old/default": covNone,     // the instance says other, the template says web
		"prod/object-only/default": covNone,     // the VM object's labels do not reach the pod
	} {
		if c := str(got[id]["coverage"]); c != want {
			t.Errorf("%s: %q, want %q", id, c, want)
		}
	}
}

func TestASecondaryNetworkWhoseDefinitionIsNotJSONIsNotKnown(t *testing.T) {
	nad := func(name, config string) snapshot.Object {
		return snapshot.Object{"metadata": map[string]any{"name": name, "namespace": "prod"}, "spec": map[string]any{"config": config}}
	}
	s := &snapshot.Snapshot{TakenAt: time.Now(), Scope: snapshot.Scope{FullRead: true}, Objects: map[string][]snapshot.Object{
		snapshot.ResVMs:                  {policyVM("broken", "Running", nil, nil, "broken-net"), policyVM("fine", "Running", nil, nil, "fine-net")},
		snapshot.ResNADs:                 {nad("broken-net", "not json"), nad("fine-net", `{"type":"ovn-k8s-cni-overlay","topology":"layer2","role":"secondary"}`)},
		snapshot.ResNetworkPolicies:      {{"metadata": map[string]any{"name": "x", "namespace": "other"}, "spec": map[string]any{}}},
		snapshot.ResMultiNetworkPolicies: {{"metadata": map[string]any{"name": "m", "namespace": "other"}, "spec": map[string]any{}}},
		snapshot.ResNetworkConfig:        {{"metadata": map[string]any{"name": "cluster"}, "spec": map[string]any{"useMultiNetworkPolicy": true}}},
	}}
	got := policyRows(t, s)
	if c := got["prod/broken/vlan"]; str(c["coverage"]) != covUnknown || !strings.Contains(str(c["reason"]), "prod/broken-net") {
		t.Errorf("a network definition that is not JSON: %v", c)
	}
	if c := got["prod/fine/vlan"]; str(c["coverage"]) != covNone {
		t.Errorf("a readable one: %v", c)
	}
}
