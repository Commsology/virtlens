package tables

import (
	"sort"
	"strings"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// operatorsTable is "operators" in data-model.md: the platform's operator
// objects and the ClusterServiceVersions OLM installed them from.
func operatorsTable() Table {
	return Table{
		ID:    "operators",
		Title: "Platform operators",
		About: "One row for each platform operator component VirtLens knows (the OpenShift Virtualization objects, the Migration Toolkit for Virtualization, OADP, NMState, the descheduler and the node failure operators), and one row for each ClusterServiceVersion that OLM installed. It shows whether each is installed and healthy.",
		Columns: []Column{
			{Key: "operator", Label: "Operator", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "The operator that owns the component: OpenShift Virtualization, the Migration Toolkit for Virtualization, OADP, NMState, the descheduler, or one of the node failure operators (Node Health Check, Self Node Remediation, Fence Agents Remediation, Node Maintenance). Empty for a ClusterServiceVersion of an operator VirtLens does not know.",
				Source:  "A fixed product name for each component in the code. For a ClusterServiceVersion, the product whose name prefix matches the start of its metadata.name.",
				Unknown: "For a ClusterServiceVersion of an operator VirtLens does not know."},
			{Key: "kind", Label: "Kind", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "The kind of the object that says whether the component runs, or ClusterServiceVersion for an installed operator.",
				Source:  "A fixed kind for each component (for example HyperConverged or NodeHealthCheck), or ClusterServiceVersion for an installed operator.",
				Unknown: "Never. Every row has a kind."},
			{Key: "name", Search: SearchText, Label: "Name", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The name of the object the row is about.",
				Source:  "metadata.name of the object, or of the ClusterServiceVersion.",
				Unknown: "For a row that has no object: the kind is not installed, you may not list it, the bundle never listed it, or no instance exists."},
			{Key: "namespace", Search: SearchText, Label: "Namespace", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "The namespace of the object the row is about.",
				Source:  "metadata.namespace of the object, or of the ClusterServiceVersion.",
				Unknown: "For a row that has no object: the kind is not installed, you may not list it, the bundle never listed it, or no instance exists. Also for an object that is not in a namespace."},
			{Key: "installed", Label: "Installed", Type: TypeBadge, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "Installed; Not installed when the cluster does not serve the kind; No instance when the kind is there but nothing was created from it. Empty when you may not list it.",
				Source:  "A rule. Not installed when the cluster does not serve the kind. No instance when the kind is served but nothing was created from it. Installed when at least one object exists. A ClusterServiceVersion row is always Installed.",
				Unknown: "When you may not list the kind, or a recorded bundle never listed it."},
			{Key: "version", Label: "Version", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "From the operator's ClusterServiceVersion; when that could not be read, the version the object itself reports.",
				Source:  "spec.version of the ClusterServiceVersion whose name starts with the component's operator name; when none was read, the object's own figure: the status.versions entry named operator, else status.observedVersion, status.observedKubeVirtVersion or status.operatorVersion, the first that is present. A ClusterServiceVersion row shows its own spec.version.",
				Unknown: "When neither the ClusterServiceVersion nor the object gives a version, and when the row has no object."},
			{Key: "phase", Label: "Phase", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "The phase the object reports (Deployed, Succeeded, Failed...). Not every operator sets one.",
				Source:  "The object's status.phase, or the ClusterServiceVersion's status.phase.",
				Unknown: "When the object reports no phase (not every operator sets one), and when the row has no object."},
			{Key: "status", Label: "Status", Type: TypeBadge, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "Degraded when the Degraded condition is true; Unavailable when Available is false; Progressing when Progressing is true; Available when Available is true. Empty when the object has none of these conditions. A DataProtectionApplication has one condition, Reconciled: Degraded when it is false, Available when it is true. A NodeHealthCheck is Available while its phase is Enabled or Remediating and Degraded while it is Disabled or Paused, because it starts no remediation then. The templates and maintenance requests have no status; read the operator's ClusterServiceVersion row.",
				Source:  "A rule over status.conditions: Degraded when Degraded is True, else Unavailable when Available is False, else Progressing when Progressing is True, else Available when Available is True. A DataProtectionApplication uses its Reconciled condition. A NodeHealthCheck uses status.phase. A ClusterServiceVersion row maps status.phase: Succeeded is Available, Failed is Degraded, Pending, InstallReady, Installing, Replacing and Deleting are Progressing.",
				Unknown: "When the object has none of the conditions the rule reads. Always for ForkliftController, the descheduler, the remediation templates and NodeMaintenance, which have no summary condition VirtLens reads. Also when the row has no object."},
			{Key: "conditions", Label: "Conditions", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "The conditions the object reports, as type=status pairs.",
				Source:  "The object's status.conditions as type=status pairs. For a ClusterServiceVersion row, the phase and reason of the last entry of status.conditions.",
				Unknown: "When the object has no conditions, and when the row has no object."},
			{Key: "message", Label: "Message", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "What the operator said about the condition that decided Status, when it is not Available, with addresses replaced.",
				Source:  "The message of the condition that decided Status, with addresses replaced. For a ClusterServiceVersion row, status.message.",
				Unknown: "When Status is Available, when the deciding condition has no message, and when the row has no object."},
			{Key: "csv", Label: "ClusterServiceVersion", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "The installed operator's ClusterServiceVersion. When two exist (an upgrade in progress), the one that has succeeded.",
				Source:  "metadata.name of the ClusterServiceVersion whose name starts with the component's operator name. If several match, the one in phase Succeeded, otherwise the last one read.",
				Unknown: "When no matching ClusterServiceVersion was read (or they could not be read), when the row has no object, and always for a ClusterServiceVersion row."},
		},
		Rows: operatorRows,
	}
}

// operatorDef is one component the table has a row for. The CSV name starts with
// csv followed by a dot.
type operatorDef struct{ kind, resource, product, csv string }

// noStatus lists the components whose objects carry no summary condition the table may
// read. ForkliftController reports the Ansible operator's Running, Successful and
// Reconciled. KubeDescheduler's status is the generic operator status, and its operator
// sets TargetConfigControllerDegraded, not Degraded, Available or Progressing; no source
// shows it setting the three.
//
// The templates and maintenance requests of the remediation operators are objects the operators
// act on, not a summary of the operator, so they have none either; the operator's own health is on
// its ClusterServiceVersion row.
var noStatus = map[string]bool{"ForkliftController": true, "Descheduler": true,
	"SelfNodeRemediationTemplate": true, "FenceAgentsRemediationTemplate": true, "NodeMaintenance": true}

// reconciledStatus sums up a DataProtectionApplication. OADP's operator sets one
// condition, Reconciled: True with reason Complete, or False with reason Error and
// the error as the message (openshift/oadp-operator, internal/controller/
// dataprotectionapplication_controller.go). False is Degraded; True is Available;
// an object without the condition has no status, which is not healthy.
func reconciledStatus(o snapshot.Object) (status, message Cell) {
	for _, c := range o.List("status", "conditions") {
		if c.Str("type") != "Reconciled" {
			continue
		}
		switch c.Str("status") {
		case "True":
			return "Available", nil
		case "False":
			return "Degraded", messageCell(c.Str("message"))
		}
	}
	return nil, nil
}

var operatorDefs = []operatorDef{
	{"HyperConverged", snapshot.ResHyperConverged, "OpenShift Virtualization", "kubevirt-hyperconverged-operator"},
	{"KubeVirt", snapshot.ResKubeVirt, "OpenShift Virtualization", "kubevirt-hyperconverged-operator"},
	{"CDI", snapshot.ResCDI, "OpenShift Virtualization", "kubevirt-hyperconverged-operator"},
	{"SSP", snapshot.ResSSP, "OpenShift Virtualization", "kubevirt-hyperconverged-operator"},
	{"NetworkAddonsConfig", snapshot.ResNAC, "OpenShift Virtualization", "kubevirt-hyperconverged-operator"},
	{"HostPathProvisioner", snapshot.ResHPP, "OpenShift Virtualization", "kubevirt-hyperconverged-operator"},
	{"ForkliftController", snapshot.ResForklift, "Migration Toolkit for Virtualization", "mtv-operator"},
	{"DataProtectionApplication", snapshot.ResDPA, "OADP", "redhat-oadp-operator"},
	{"NMState", snapshot.ResNMState, "NMState", "kubernetes-nmstate-operator"},
	{"Descheduler", snapshot.ResDescheduler, "Kube Descheduler", "clusterkubedescheduleroperator"},
	// The four operators that decide what happens to VMs when a node fails or is taken out for
	// maintenance (T50). None has one object that stands for the operator: a NodeHealthCheck and the
	// templates are made by the operator or the administrator, and a NodeMaintenance exists while a node
	// is in maintenance. The row of the first object, or "No instance", is what the kind has.
	{"NodeHealthCheck", snapshot.ResNodeHealthChecks, "Node Health Check", "node-healthcheck-operator"},
	{"SelfNodeRemediationTemplate", snapshot.ResSNRTemplates, "Self Node Remediation", "self-node-remediation"},
	{"FenceAgentsRemediationTemplate", snapshot.ResFARTemplates, "Fence Agents Remediation", "fence-agents-remediation"},
	{"NodeMaintenance", snapshot.ResNodeMaintenances, "Node Maintenance", "node-maintenance-operator"},
}

// nhcStatus sums up a NodeHealthCheck from the phase its operator reports. A check acts while it is
// Enabled or Remediating; a Disabled one (its template is missing or invalid, or a MachineHealthCheck
// conflicts) and a Paused one start no remediation, so they are Degraded with the operator's words.
// A check that reports no phase has no status, which is not healthy.
func nhcStatus(o snapshot.Object) (status, message Cell) {
	switch o.Str("status", "phase") {
	case "Enabled", "Remediating":
		return "Available", nil
	case "Disabled":
		for _, c := range o.List("status", "conditions") {
			if c.Str("type") == "Disabled" && c.Str("status") == "True" && c.Str("message") != "" {
				return "Degraded", messageCell(c.Str("message"))
			}
		}
		return "Degraded", messageCell(o.Str("status", "reason"))
	case "Paused":
		return "Degraded", messageCell(o.Str("status", "reason"))
	}
	return nil, nil
}

func operatorOfCSV(name string) string {
	for _, d := range operatorDefs {
		if strings.HasPrefix(name, d.csv+".") {
			return d.product
		}
	}
	return ""
}

// objectStatus sums up an operator object's health from the conditions every
// operator of the platform shares. Degraded wins, then Available false, then
// Progressing; the message is the deciding condition's. An object with none of
// them has no status, which is not healthy.
func objectStatus(o snapshot.Object) (status, message Cell) {
	conds := map[string]snapshot.Object{}
	for _, c := range o.List("status", "conditions") {
		conds[c.Str("type")] = c
	}
	is := func(typ, want string) bool { c, ok := conds[typ]; return ok && c.Str("status") == want }
	switch {
	case is("Degraded", "True"):
		return "Degraded", messageCell(conds["Degraded"].Str("message"))
	case is("Available", "False"):
		return "Unavailable", messageCell(conds["Available"].Str("message"))
	case is("Progressing", "True"):
		return "Progressing", messageCell(conds["Progressing"].Str("message"))
	case is("Available", "True"):
		return "Available", nil
	}
	return nil, nil
}

// reportedVersion is the version an operator object says it runs.
func reportedVersion(o snapshot.Object) Cell {
	for _, v := range o.List("status", "versions") {
		if v.Str("name") == "operator" && v.Str("version") != "" {
			return v.Str("version")
		}
	}
	for _, k := range []string{"observedVersion", "observedKubeVirtVersion", "operatorVersion"} {
		if v := o.Str("status", k); v != "" {
			return v
		}
	}
	return nil
}

// csvStatus maps OLM's phase to the table's Status.
func csvStatus(phase string) Cell {
	switch phase {
	case "Succeeded":
		return "Available"
	case "Failed":
		return "Degraded"
	case "Pending", "InstallReady", "Installing", "Replacing", "Deleting":
		return "Progressing"
	}
	return nil
}

// matchCSV finds the CSV an operator was installed from: the one that has
// succeeded, else the last by name.
func matchCSV(csvs []snapshot.Object, prefix string) snapshot.Object {
	var best snapshot.Object
	for _, c := range csvs {
		if !strings.HasPrefix(c.Str("metadata", "name"), prefix+".") {
			continue
		}
		if best == nil || c.Str("status", "phase") == "Succeeded" || best.Str("status", "phase") != "Succeeded" {
			best = c
		}
	}
	return best
}

func operatorRows(s *snapshot.Snapshot) []Row {
	if s == nil {
		return nil
	}
	csvsRead := !s.IsMissing(snapshot.ResCSVs) && !s.Refused(snapshot.ResCSVs)
	var csvs []snapshot.Object
	if csvsRead {
		csvs = s.Of(snapshot.ResCSVs)
	}
	var rows []Row
	for _, d := range operatorDefs {
		blank := map[string]Cell{"operator": d.product, "kind": d.kind, "name": nil, "namespace": nil, "installed": nil, "version": nil,
			"phase": nil, "status": nil, "conditions": nil, "message": nil, "csv": nil}
		switch {
		case s.IsMissing(d.resource):
			blank["installed"] = "Not installed"
			rows = append(rows, Row{ID: "Operator/" + d.kind, Cells: blank})
			continue
		case s.Refused(d.resource), s.IsUnread(d.resource):
			// Refused, or a recorded bundle that never listed the kind: its empty list says nothing.
			rows = append(rows, Row{ID: "Operator/" + d.kind, Cells: blank})
			continue
		case len(s.Of(d.resource)) == 0:
			blank["installed"] = "No instance"
			rows = append(rows, Row{ID: "Operator/" + d.kind, Cells: blank})
			continue
		}
		csv := matchCSV(csvs, d.csv)
		for _, o := range s.Of(d.resource) {
			c := copyCells(blank)
			ns, name := o.Str("metadata", "namespace"), o.Str("metadata", "name")
			c["name"], c["namespace"], c["installed"] = name, nilIfEmpty(ns), "Installed"
			c["phase"], c["conditions"] = nilIfEmpty(o.Str("status", "phase")), conditionText(o)
			switch {
			case d.kind == "DataProtectionApplication":
				c["status"], c["message"] = reconciledStatus(o)
			case d.kind == "NodeHealthCheck":
				c["status"], c["message"] = nhcStatus(o)
			case !noStatus[d.kind]:
				c["status"], c["message"] = objectStatus(o)
			}
			c["version"] = reportedVersion(o)
			if csv != nil {
				c["csv"] = csv.Str("metadata", "name")
				if v := csv.Str("spec", "version"); v != "" {
					c["version"] = v
				}
			}
			id := "Operator/" + d.kind + "/"
			if ns != "" {
				id += ns + "/"
			}
			rows = append(rows, Row{ID: id + name, Cells: c})
		}
	}
	for _, csv := range csvs {
		ns, name := csv.Str("metadata", "namespace"), csv.Str("metadata", "name")
		c := map[string]Cell{
			"operator": nilIfEmpty(operatorOfCSV(name)), "kind": "ClusterServiceVersion", "name": name, "namespace": nilIfEmpty(ns), "installed": "Installed",
			"version": nilIfEmpty(csv.Str("spec", "version")), "phase": nilIfEmpty(csv.Str("status", "phase")), "status": csvStatus(csv.Str("status", "phase")),
			"message": messageCell(csv.Str("status", "message")), "csv": nil, "conditions": nil,
		}
		if hist := csv.List("status", "conditions"); len(hist) > 0 {
			last := hist[len(hist)-1]
			if last.Str("phase") != "" {
				c["conditions"] = last.Str("phase") + " (" + last.Str("reason") + ")"
			}
		}
		rows = append(rows, Row{ID: "CSV/" + ns + "/" + name, Cells: c})
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := strings.HasPrefix(rows[i].ID, "CSV/"), strings.HasPrefix(rows[j].ID, "CSV/")
		if a != b {
			return b
		}
		return false
	})
	return rows
}
