package tables

import "testing"

func TestTheConsolePathOfEachKind(t *testing.T) {
	const base = "https://console.example.test"
	for _, c := range []struct{ kind, ns, name, want string }{
		{"VirtualMachine", "a", "b", "/k8s/ns/a/kubevirt.io~v1~VirtualMachine/b"},
		{"Node", "", "n1", "/k8s/cluster/nodes/n1"},
		{"PersistentVolumeClaim", "a", "p", "/k8s/ns/a/persistentvolumeclaims/p"},
		{"StorageClass", "", "sc", "/k8s/cluster/storage.k8s.io~v1~StorageClass/sc"},
		{"DataVolume", "a", "d", "/k8s/ns/a/cdi.kubevirt.io~v1beta1~DataVolume/d"},
		{"DataSource", "a", "d", "/k8s/ns/a/cdi.kubevirt.io~v1beta1~DataSource/d"},
		{"VolumeSnapshot", "a", "s", "/k8s/ns/a/snapshot.storage.k8s.io~v1~VolumeSnapshot/s"},
		{"VolumeSnapshotContent", "", "c", "/k8s/cluster/snapshot.storage.k8s.io~v1~VolumeSnapshotContent/c"},
		{"VirtualMachineSnapshot", "a", "s", "/k8s/ns/a/snapshot.kubevirt.io~v1beta1~VirtualMachineSnapshot/s"},
		{"ResourceQuota", "a", "q", "/k8s/ns/a/resourcequotas/q"},
		{"LimitRange", "a", "l", "/k8s/ns/a/limitranges/l"},
		{"VirtualMachineInstanceMigration", "a", "m", "/k8s/ns/a/kubevirt.io~v1~VirtualMachineInstanceMigration/m"},
		{"NetworkAttachmentDefinition", "a", "n", "/k8s/ns/a/k8s.cni.cncf.io~v1~NetworkAttachmentDefinition/n"},
		{"UserDefinedNetwork", "a", "n", "/k8s/ns/a/k8s.ovn.org~v1~UserDefinedNetwork/n"},
		{"ClusterUserDefinedNetwork", "", "n", "/k8s/cluster/k8s.ovn.org~v1~ClusterUserDefinedNetwork/n"},
		{"NodeNetworkConfigurationPolicy", "", "p", "/k8s/cluster/nmstate.io~v1~NodeNetworkConfigurationPolicy/p"},
		{"NodeNetworkConfigurationEnactment", "", "e", "/k8s/cluster/nmstate.io~v1beta1~NodeNetworkConfigurationEnactment/e"},
		{"Plan", "a", "p", "/k8s/ns/a/forklift.konveyor.io~v1beta1~Plan/p"},
		{"ClusterServiceVersion", "a", "c", "/k8s/ns/a/operators.coreos.com~v1alpha1~ClusterServiceVersion/c"},
		{"ConfigMap", "a", "c", "/k8s/ns/a/configmaps/c"},
		{"RoleBinding", "a", "r", "/k8s/ns/a/rbac.authorization.k8s.io~v1~RoleBinding/r"},
		{"ClusterRoleBinding", "", "r", "/k8s/cluster/rbac.authorization.k8s.io~v1~ClusterRoleBinding/r"},
		{"Namespace", "", "a", "/k8s/cluster/namespaces/a"},
		{"VirtualMachine", "a b", "c/d", "/k8s/ns/a%20b/kubevirt.io~v1~VirtualMachine/c%2Fd"},
		// Nothing: a kind with no page, a namespaced kind without its namespace, or no name.
		{"Event", "a", "e", ""},
		{"VirtualMachine", "", "b", ""},
		{"VirtualMachine", "a", "", ""},
	} {
		var want Cell
		if c.want != "" {
			want = base + c.want
		}
		if got := newConsoleLinker(base).link(c.kind, c.ns, c.name); got != want {
			t.Errorf("%s %q %q: %v, want %v", c.kind, c.ns, c.name, got, want)
		}
	}
	if got := newConsoleLinker("").link("Node", "", "n1"); got != nil {
		t.Errorf("no console address gave %v", got)
	}
}
