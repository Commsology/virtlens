package checkups

import (
	"fmt"
	"strings"
)

// A run needs a ServiceAccount, Roles and RoleBindings in its namespace, and VirtLens never makes them: it would be
// granting rights its user may not hold. Everything below is cited from the checkups' own documentation (OpenShift 4.21
// "Latency checkups" and "Storage checkups"); the user, or an administrator, applies it.
const latencyPermissions = `apiVersion: v1
kind: ServiceAccount
metadata:
  name: vm-latency-checkup-sa
  namespace: %[1]s
---
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: kubevirt-vm-latency-checker
  namespace: %[1]s
rules:
- apiGroups: ["kubevirt.io"]
  resources: ["virtualmachineinstances"]
  verbs: ["get", "create", "delete"]
- apiGroups: ["subresources.kubevirt.io"]
  resources: ["virtualmachineinstances/console"]
  verbs: ["get"]
- apiGroups: ["k8s.cni.cncf.io"]
  resources: ["network-attachment-definitions"]
  verbs: ["get"]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: kubevirt-vm-latency-checker
  namespace: %[1]s
subjects:
- kind: ServiceAccount
  name: vm-latency-checkup-sa
  namespace: %[1]s
roleRef:
  kind: Role
  name: kubevirt-vm-latency-checker
  apiGroup: rbac.authorization.k8s.io
---
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: kiagnose-configmap-access
  namespace: %[1]s
rules:
- apiGroups: [""]
  resources: ["configmaps"]
  verbs: ["get", "update"]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: kiagnose-configmap-access
  namespace: %[1]s
subjects:
- kind: ServiceAccount
  name: vm-latency-checkup-sa
  namespace: %[1]s
roleRef:
  kind: Role
  name: kiagnose-configmap-access
  apiGroup: rbac.authorization.k8s.io
`

const storagePermissions = `# The storage checkup also reads the whole cluster. A cluster administrator must bind the ServiceAccount below to the
# cluster-reader ClusterRole with a ClusterRoleBinding (kubevirt-storage-checkup-clustereader); VirtLens cannot check or make that.
apiVersion: v1
kind: ServiceAccount
metadata:
  name: storage-checkup-sa
  namespace: %[1]s
---
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: storage-checkup-role
  namespace: %[1]s
rules:
- apiGroups: [""]
  resources: ["configmaps"]
  verbs: ["get", "update"]
- apiGroups: ["kubevirt.io"]
  resources: ["virtualmachines"]
  verbs: ["create", "delete"]
- apiGroups: ["kubevirt.io"]
  resources: ["virtualmachineinstances"]
  verbs: ["get"]
- apiGroups: ["subresources.kubevirt.io"]
  resources: ["virtualmachineinstances/addvolume", "virtualmachineinstances/removevolume"]
  verbs: ["update"]
- apiGroups: ["kubevirt.io"]
  resources: ["virtualmachineinstancemigrations"]
  verbs: ["create"]
- apiGroups: ["cdi.kubevirt.io"]
  resources: ["datavolumes"]
  verbs: ["create", "delete"]
- apiGroups: [""]
  resources: ["persistentvolumeclaims"]
  verbs: ["delete"]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: storage-checkup-role
  namespace: %[1]s
subjects:
- kind: ServiceAccount
  name: storage-checkup-sa
  namespace: %[1]s
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: Role
  name: storage-checkup-role
`

// PermissionsYAML is the ServiceAccount, Roles and RoleBindings a checkup needs in the namespace, to show a user who
// is missing them. The namespace has passed ValidateNamespace, so it holds nothing but a name.
func PermissionsYAML(kind Kind, namespace string) string {
	switch kind {
	case NetworkLatency:
		return fmt.Sprintf(latencyPermissions, namespace)
	case Storage:
		return fmt.Sprintf(storagePermissions, namespace)
	}
	return ""
}

type neededObject struct{ kind, resource, group, name string }

// needed are the objects a run's service account depends on, by the fixed names the documentation gives them.
func needed(k Kind) []neededObject {
	const rbac = "rbac.authorization.k8s.io"
	switch k {
	case NetworkLatency:
		return []neededObject{
			{"ServiceAccount", "serviceaccounts", "", "vm-latency-checkup-sa"},
			{"Role", "roles", rbac, "kubevirt-vm-latency-checker"}, {"Role", "roles", rbac, "kiagnose-configmap-access"},
			{"RoleBinding", "rolebindings", rbac, "kubevirt-vm-latency-checker"}, {"RoleBinding", "rolebindings", rbac, "kiagnose-configmap-access"},
		}
	case Storage:
		return []neededObject{
			{"ServiceAccount", "serviceaccounts", "", "storage-checkup-sa"},
			{"Role", "roles", rbac, "storage-checkup-role"}, {"RoleBinding", "rolebindings", rbac, "storage-checkup-role"},
		}
	}
	return nil
}

func missingNames(objs []PermissionObject) string {
	var out []string
	for _, o := range objs {
		if o.State == permMissing {
			out = append(out, o.Kind+" "+o.Name)
		}
	}
	return strings.Join(out, ", ")
}
