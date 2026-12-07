package fixtures

import "strings"

// RBAC objects name the customer's people, groups, service accounts, roles and VMs (a rule's resourceNames).
// Namespaced ones (a Role, a RoleBinding) are named like any object of a customer namespace. A cluster-scoped one (a
// ClusterRole, a ClusterRoleBinding) is kept by the general rule that cluster-scoped objects are not the customer's,
// which is wrong here: an administrator names a role "acme-vm-operators". So the names of a cluster role and a cluster
// binding, of the role a binding names, of a subject and of a resourceName are collected, and replaced everywhere
// they appear. What the report reads stays: names that start with "system:", names of a well-known API domain
// followed by a colon (kubevirt.io:edit), the roles Kubernetes and OpenShift install, and the service accounts every
// namespace has.
const rbacGroup = "rbac.authorization.k8s.io"

// installedRoles are the ClusterRoles Kubernetes and OpenShift install, which say nothing of the customer.
var installedRoles = map[string]bool{
	"cluster-admin": true, "admin": true, "edit": true, "view": true, "basic-user": true, "self-provisioner": true, "cluster-reader": true,
	"cluster-status": true, "cluster-debugger": true, "sudoer": true, "registry-admin": true, "registry-editor": true, "registry-viewer": true,
	"console-extensions-reader": true, "cluster-monitoring-view": true, "shared-resource-viewer": true, "self-access-reviewer": true,
}

// installedServiceAccounts are the service accounts OpenShift makes in every namespace.
var installedServiceAccounts = map[string]bool{"default": true, "builder": true, "deployer": true, "pipeline": true}

// platformRoleSuffixes are the names after the colon of the roles KubeVirt, CDI and the migration operators install
// (kubevirt.io:admin, cdi.kubevirt.io:config-reader, migrations.kubevirt.io:storagemigrate), as the demo and lab bundles
// hold them. A role under a platform domain with any other name (kubevirt.io:team-payroll) was made by an
// administrator and is hidden like any role.
var platformRoleSuffixes = map[string]bool{"admin": true, "edit": true, "view": true, "default": true, "migrate": true,
	"storagemigrate": true, "storagemigrate-multins": true, "clone-sourcer": true, "config-reader": true}

// rbacPlatformName reports a role, binding, group or user name the platform gives, kept as it is.
func rbacPlatformName(name string) bool {
	if installedRoles[name] || name == "kube:admin" || strings.HasPrefix(name, "system:") {
		return true
	}
	if domain, role, ok := strings.Cut(name, ":"); ok && keptDomain(domain) && platformRoleSuffixes[role] {
		return true
	}
	return false
}

// collectSubject finds the name a binding's subject gives. A service account's namespace is found like any namespace
// (the key "namespace").
func (s *sanitiser) collectSubject(subject map[string]any) {
	kind, _ := subject["kind"].(string)
	name, _ := subject["name"].(string)
	ns, _ := subject["namespace"].(string)
	switch {
	case rbacPlatformName(name):
	case kind == "User":
		add(&s.users, name)
	case kind == "ServiceAccount" && (installedServiceAccounts[name] || (ns != "" && systemNamespace(ns))):
	default:
		add(&s.objs, name)
	}
}
