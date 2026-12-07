package fixtures_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/objectgraph"
)

// A graph as KubeVirt's source builds it (not seen on a cluster), for the VM and
// objects seededBundle holds, plus objects the lists do not hold: a network
// attachment definition and a revision a customer named.
const payrollGraph = `{
 "objectReference":{"apiGroup":"kubevirt.io","kind":"VirtualMachine","name":"payroll-db-01","namespace":"payroll-prod"},
 "labels":{"kubevirt.io/dependency-type":"Compute"},
 "children":[
  {"objectReference":{"apiGroup":"kubevirt.io","kind":"VirtualMachineInstance","name":"payroll-db-01","namespace":"payroll-prod"},
   "labels":{"kubevirt.io/dependency-type":"Compute"},
   "children":[{"objectReference":{"apiGroup":"","kind":"Pod","name":"virt-launcher-payroll-db-01-x7k2p","namespace":"payroll-prod"},"labels":{"kubevirt.io/dependency-type":"Compute"}}]},
  {"objectReference":{"apiGroup":"instancetype.kubevirt.io","kind":"VirtualMachineClusterInstancetype","name":"u1.medium","namespace":""},"optional":true},
  {"objectReference":{"apiGroup":"apps","kind":"ControllerRevision","name":"payroll-db-01-u1.medium-rev1","namespace":"payroll-prod"}},
  {"objectReference":{"apiGroup":"cdi.kubevirt.io","kind":"DataVolume","name":"payroll-db-01-rootdisk","namespace":"payroll-prod"},
   "children":[{"objectReference":{"kind":"PersistentVolumeClaim","name":"payroll-db-01-rootdisk","namespace":"payroll-prod"}}]},
  {"objectReference":{"apiGroup":"","kind":"Secret","name":"payroll-db-credentials","namespace":"payroll-prod"}},
  {"objectReference":{"apiGroup":"k8s.cni.cncf.io","kind":"NetworkAttachmentDefinition","name":"acme-payroll-vlan","namespace":"payroll-prod"},"optional":true}
 ]}`

func TestAnObjectGraphKeepsNoCustomerNameAndStillNamesTheObjectsTheListsName(t *testing.T) {
	in := seededBundle()
	in.Subresources["payroll-prod/payroll-db-01/objectgraph"] = json.RawMessage(payrollGraph)
	out, err := fixtures.Sanitise(in, identity())
	if err != nil {
		t.Fatal(err)
	}
	names, content := written(t, out)
	for _, leak := range []string{"payroll", "acme", "jsmith"} {
		if strings.Contains(names, leak) || strings.Contains(content, leak) {
			t.Errorf("%q survives in the sanitised bundle", leak)
		}
	}
	var key string
	for k := range out.Subresources {
		if strings.HasSuffix(k, "/objectgraph") {
			key = k
		}
	}
	if key == "" {
		t.Fatalf("the graph is gone: %v", out.Subresources)
	}
	root, err := objectgraph.Parse(out.Subresources[key])
	if err != nil {
		t.Fatalf("the sanitised graph cannot be read: %v", err)
	}
	// The graph names the same VM, namespace, data volume, claim and secret as the lists do, so the view can match them.
	vm := out.Lists[listIndex(t, out, "virtualmachines")].Items[0]
	for _, o := range out.Lists {
		if o.Resource == "virtualmachines" {
			for _, v := range o.Items {
				if v.Str("metadata", "name") == strings.Split(key, "/")[1] {
					vm = v
				}
			}
		}
	}
	if root.Name != vm.Str("metadata", "name") || root.Namespace != vm.Str("metadata", "namespace") || key != root.Namespace+"/"+root.Name+"/objectgraph" {
		t.Errorf("root %s/%s, key %s, VM %s/%s", root.Namespace, root.Name, key, vm.Str("metadata", "namespace"), vm.Str("metadata", "name"))
	}
	byKind := map[string]objectgraph.Object{}
	var walk func(o objectgraph.Object)
	walk = func(o objectgraph.Object) {
		byKind[o.Kind] = o
		for _, c := range o.Children {
			walk(c)
		}
	}
	walk(*root)
	if p := byKind["Pod"]; !strings.HasPrefix(p.Name, "virt-launcher-"+root.Name+"-") {
		t.Errorf("the launcher pod is %q, want virt-launcher-%s-<suffix>", p.Name, root.Name)
	}
	if byKind["VirtualMachineInstance"].Name != root.Name {
		t.Errorf("the instance is %q, the VM %q", byKind["VirtualMachineInstance"].Name, root.Name)
	}
	listed := map[string]bool{}
	for _, l := range out.Lists {
		for _, o := range l.Items {
			listed[l.Resource+"/"+o.Str("metadata", "namespace")+"/"+o.Str("metadata", "name")] = true
		}
	}
	if o := byKind["DataVolume"]; !listed["datavolumes/"+o.Namespace+"/"+o.Name] {
		t.Errorf("the graph's data volume %s/%s is no object of the lists under the same name", o.Namespace, o.Name)
	}
	// Secrets are dropped from a bundle, so the VM's own volume is what names the secret.
	var secretNames []string
	for _, v := range vm.Map("spec", "template", "spec").List("volumes") {
		if v.Has("secret") {
			secretNames = append(secretNames, v.Str("secret", "secretName"))
		}
	}
	if len(secretNames) != 1 || byKind["Secret"].Name != secretNames[0] {
		t.Errorf("the graph's secret is %q, the VM mounts %v", byKind["Secret"].Name, secretNames)
	}
	if byKind["PersistentVolumeClaim"].Name != byKind["DataVolume"].Name {
		t.Errorf("a data volume and its claim share a name: %q and %q", byKind["DataVolume"].Name, byKind["PersistentVolumeClaim"].Name)
	}
	if byKind["VirtualMachineClusterInstancetype"].Name != "u1.medium" {
		t.Errorf("a platform instance type was renamed: %q", byKind["VirtualMachineClusterInstancetype"].Name)
	}
}

func listIndex(t *testing.T, b *fixtures.Bundle, resource string) int {
	t.Helper()
	for i, l := range b.Lists {
		if l.Resource == resource {
			return i
		}
	}
	t.Fatalf("no %s list", resource)
	return 0
}
