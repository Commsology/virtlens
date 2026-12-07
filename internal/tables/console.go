package tables

import (
	"net/url"
	"strings"

	"github.com/neil1taylor/virtlens/internal/certcheck"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// consoleResources maps the Kubernetes kind of an object that has a page in the OpenShift web console to the
// resource the snapshot reads it under. The group, the version and whether the kind is namespaced come from the
// kind registry in the snapshot package, so a version is written in one place only. A kind not named here has no
// link.
var consoleResources = map[string]string{
	"VirtualMachine":                    snapshot.ResVMs,
	"Node":                              snapshot.ResNodes,
	"PersistentVolumeClaim":             snapshot.ResPVCs,
	"StorageClass":                      snapshot.ResStorageClasses,
	"DataVolume":                        snapshot.ResDataVolumes,
	"DataSource":                        snapshot.ResDataSources,
	"VolumeSnapshot":                    snapshot.ResVolumeSnapshots,
	"VolumeSnapshotContent":             snapshot.ResVolumeSnapshotContents,
	"VirtualMachineSnapshot":            snapshot.ResVMSnapshots,
	"ResourceQuota":                     snapshot.ResQuotas,
	"LimitRange":                        snapshot.ResLimitRanges,
	"VirtualMachineInstanceMigration":   snapshot.ResVMIMs,
	"NetworkAttachmentDefinition":       snapshot.ResNADs,
	"UserDefinedNetwork":                snapshot.ResUDNs,
	"ClusterUserDefinedNetwork":         snapshot.ResCUDNs,
	"NodeNetworkConfigurationPolicy":    snapshot.ResNNCPs,
	"NodeNetworkConfigurationEnactment": snapshot.ResNNCEs,
	"Template":                          snapshot.ResTemplates,
	"VirtualMachineInstancetype":        snapshot.ResInstancetypes,
	"VirtualMachineClusterInstancetype": snapshot.ResClusterInstancetypes,
	"VirtualMachinePreference":          snapshot.ResPreferences,
	"VirtualMachineClusterPreference":   snapshot.ResClusterPreferences,
	"Plan":                              snapshot.ResMTVPlans,
	"Migration":                         snapshot.ResMTVMigrations,
	"Provider":                          snapshot.ResProviders,
	"ClusterServiceVersion":             snapshot.ResCSVs,
	"HyperConverged":                    snapshot.ResHyperConverged,
	"KubeVirt":                          snapshot.ResKubeVirt,
	"CDI":                               snapshot.ResCDI,
	"SSP":                               snapshot.ResSSP,
	"NetworkAddonsConfig":               snapshot.ResNAC,
	"HostPathProvisioner":               snapshot.ResHPP,
	"ForkliftController":                snapshot.ResForklift,
	"DataProtectionApplication":         snapshot.ResDPA,
	"NMState":                           snapshot.ResNMState,
	"KubeDescheduler":                   snapshot.ResDescheduler,
	"NodeHealthCheck":                   snapshot.ResNodeHealthChecks,
	"MachineHealthCheck":                snapshot.ResMachineHealthChecks,
	"SelfNodeRemediationTemplate":       snapshot.ResSNRTemplates,
	"FenceAgentsRemediationTemplate":    snapshot.ResFARTemplates,
	"NodeMaintenance":                   snapshot.ResNodeMaintenances,
	"Certificate":                       snapshot.ResCertificates,
	"ConfigMap":                         snapshot.ResConfigMaps,
	"RoleBinding":                       snapshot.ResRoleBindings,
	"ClusterRoleBinding":                snapshot.ResClusterRoleBindings,
}

// consoleBase is the web console's address without a trailing slash, or "" when
// there is none or it is not an http or https address: the link is built from
// it and must never become a script address.
func consoleBase(consoles []snapshot.Object) string {
	for _, c := range consoles {
		raw := strings.TrimSpace(c.Str("status", "consoleURL"))
		u, err := url.Parse(raw)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			continue
		}
		return strings.TrimRight(raw, "/")
	}
	return ""
}

// consoleLinker builds the console addresses of objects from the console's base address.
type consoleLinker struct {
	base  string
	kinds map[string]snapshot.Kind // by resource id
}

func newConsoleLinker(base string) consoleLinker {
	l := consoleLinker{base: base, kinds: map[string]snapshot.Kind{}}
	for _, k := range snapshot.Kinds() {
		l.kinds[k.ID()] = k
	}
	return l
}

// link is the console address of the object, or nil when there is no console address, the kind has no page, or the
// object has no name, or is namespaced and has no namespace. A namespace has its own page.
func (l consoleLinker) link(kind, ns, name string) Cell {
	if l.base == "" || name == "" {
		return nil
	}
	if kind == "Namespace" {
		return l.base + "/k8s/cluster/namespaces/" + url.PathEscape(name)
	}
	k, ok := l.kinds[consoleResources[kind]]
	if !ok {
		return nil
	}
	seg := k.Resource
	if k.Group != "" {
		seg = k.Group + "~" + k.Version + "~" + kind
	}
	if !k.Namespaced {
		return l.base + "/k8s/cluster/" + seg + "/" + url.PathEscape(name)
	}
	if ns == "" {
		return nil
	}
	return l.base + "/k8s/ns/" + url.PathEscape(ns) + "/" + seg + "/" + url.PathEscape(name)
}

// ConsoleObject says which object a row stands for: its Kubernetes kind and its namespace and name. An empty kind,
// or an empty name, means the row has no page of its own.
type ConsoleObject func(r Row) (kind, namespace, name string)

// ConsoleOf is the ConsoleObject of a table whose rows are all of one kind, with the namespace in the cell nsKey
// ("" for a cluster-scoped kind) and the name in the cell nameKey.
func ConsoleOf(kind, nsKey, nameKey string) ConsoleObject {
	return func(r Row) (string, string, string) { return kind, CellString(r, nsKey), CellString(r, nameKey) }
}

// ConsoleByKind is the ConsoleObject of a table whose rows are of several kinds: the Kubernetes kind is in the cell
// kindKey.
func ConsoleByKind(kindKey, nsKey, nameKey string) ConsoleObject {
	return func(r Row) (string, string, string) {
		return CellString(r, kindKey), CellString(r, nsKey), CellString(r, nameKey)
	}
}

// CellString is the row's cell as a string: "" for a cell that is missing, nil or not a string.
func CellString(r Row, key string) string {
	s, _ := r.Cells[key].(string)
	return s
}

// WithConsole adds the console column to the table and fills it for every row with the page of the object the row
// stands for. opens says what the link opens, in words for the column's help ("the VM"). It is the only place a
// console link is made, so every table links the same way and the column is documented once.
func WithConsole(t Table, opens string, object ConsoleObject) Table {
	return WithConsoleAs(t, "console", "Console", opens, object)
}

// WithConsoleAs is WithConsole for a table that already has a column called console: the access table's is the
// right to open a VM's console.
func WithConsoleAs(t Table, key, label, opens string, object ConsoleObject) Table {
	t.Columns = append(append([]Column(nil), t.Columns...), Column{
		Key: key, Label: label, Type: TypeURL, Filter: FilterNone,
		Help:    "Link to " + opens + " in the OpenShift web console. Empty when the console address could not be read.",
		Source:  "The web console address (Console status.consoleURL, an http or https address only) joined to the kind, namespace and name of " + opens + ".",
		Unknown: "When the console address cannot be read or is not an http or https address, or when the row stands for something that has no page in the console.",
	})
	rows := t.Rows
	t.Rows = func(s *snapshot.Snapshot) []Row {
		out := rows(s)
		if s == nil {
			return out
		}
		l := newConsoleLinker(consoleBase(s.Of(snapshot.ResConsoles)))
		for _, r := range out {
			kind, ns, name := object(r)
			r.Cells[key] = l.link(kind, ns, name)
		}
		return out
	}
	return t
}

// The ConsoleObjects of tables whose cells name the kind in words other than the Kubernetes kind, or whose rows need
// more than a kind cell to say which object they are.

func networkObject(r Row) (string, string, string) {
	switch CellString(r, "kind") {
	case "NAD":
		return "NetworkAttachmentDefinition", CellString(r, "namespaces"), CellString(r, "name")
	case "UDN":
		return "UserDefinedNetwork", CellString(r, "namespaces"), CellString(r, "name")
	case "CUDN":
		return "ClusterUserDefinedNetwork", "", CellString(r, "name")
	}
	return "", "", ""
}

// nodeNetworkObject: a row of a policy no enactment was read for is the policy; a row of an enactment is the
// enactment, named by the row's id. An enactment of a policy the user may not read has an id that is a hash, not the
// enactment's name, so it has no link.
func nodeNetworkObject(r Row) (string, string, string) {
	if name, ok := strings.CutPrefix(r.ID, "policy/"); ok {
		return "NodeNetworkConfigurationPolicy", "", name
	}
	if strings.Contains(r.ID, "/") {
		return "", "", ""
	}
	return "NodeNetworkConfigurationEnactment", "", r.ID
}

func snapshotObject(r Row) (string, string, string) {
	kind := "VolumeSnapshot"
	if CellString(r, "kind") == kindVMSnapshot {
		kind = "VirtualMachineSnapshot"
	}
	return kind, CellString(r, "namespace"), CellString(r, "name")
}

func templateObject(r Row) (string, string, string) {
	kinds := map[string]string{"Template": "Template", "Cluster instance type": "VirtualMachineClusterInstancetype",
		"Instance type": "VirtualMachineInstancetype", "Cluster preference": "VirtualMachineClusterPreference", "Preference": "VirtualMachinePreference"}
	return kinds[CellString(r, "kind")], CellString(r, "namespace"), CellString(r, "name")
}

func operatorObject(r Row) (string, string, string) {
	kind := CellString(r, "kind")
	if kind == "Descheduler" { // the table says Descheduler; the object is a KubeDescheduler
		kind = "KubeDescheduler"
	}
	return kind, CellString(r, "namespace"), CellString(r, "name")
}

// certificateObject: only a cert-manager Certificate is an object; the other rows are read from metrics or are
// platform certificates that VirtLens does not read.
func certificateObject(r Row) (string, string, string) {
	if CellString(r, "kind") != certcheck.KindCertManager {
		return "", "", ""
	}
	return "Certificate", CellString(r, "namespace"), CellString(r, "name")
}
