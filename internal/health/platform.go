package health

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/neil1taylor/virtlens/internal/backupcover"
	"github.com/neil1taylor/virtlens/internal/nodefailure"
	"github.com/neil1taylor/virtlens/internal/notknown"
	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/vmaccess"
)

func init() {
	register(Check{
		ID: "PL001", Title: "Virtualization operator degraded or not available", Kind: KindPlatform,
		Run:        checkPL001,
		What:       "Reads the Operators table for the five core objects of OpenShift Virtualization: HyperConverged, KubeVirt, CDI, SSP and NetworkAddonsConfig. It raises one finding per object whose status is Degraded or Unavailable, and includes the message the object gives. An object that is not installed, or a kind with no instance, is skipped.",
		Severities: []Severity{SevError},
		Unknown:    "An object that reports no status, or that you may not list, is not judged. The result carries a notice that names the kinds. If you may not read the Operators table, the check does not run and the result says so.",
		Fix:        "Read the object's conditions and the operator's pods in the openshift-cnv namespace. The Operators table shows the same status.",
	})
	register(Check{
		ID: "PL002", Title: "HyperConverged health status", Kind: KindPlatform,
		Run:        checkPL002,
		What:       "Reads the Prometheus metric kubevirt_hco_system_health_status, which the HyperConverged operator sets from the alerts it watches. A value of 0 raises nothing. A value of 1 is a warning and a value of 2 or more is an error. There is one finding for the cluster.",
		Severities: []Severity{SevError, SevWarning},
		Unknown:    "If the figure is not read (it needs the right to read cluster-wide metrics), Prometheus cannot be reached, or Prometheus holds no such series, the check cannot tell and the result carries a notice with the reason. If the cluster does not serve HyperConverged, the operator is not installed and the check says nothing.",
		Fix:        "See the firing alerts (PL003) and the operator status (PL001). The alert descriptions say what to do.",
	})
	register(Check{
		ID: "PL003", Title: "Virtualization alerts firing", Kind: KindPlatform,
		Run:        checkPL003,
		What:       "Reads the virtualization alerts that Alertmanager reports as firing, with your own token. An instance that a silence or an inhibition holds back is not firing: it is left out, and a finding says how many instances of the alert are held back. It raises one finding per alert name. The finding is an error when the alert's severity or its operator health impact is critical, a warning when either is warning, and information otherwise. The finding gives the number of instances of the alert.",
		Severities: []Severity{SevError, SevWarning, SevInfo},
		Unknown:    "If Alertmanager was not read (it needs the right to read cluster-wide metrics and the right to read Alertmanager, and an address for it), or cannot be reached, the check cannot tell and the result carries a notice with the reason. VirtLens then shows no alert as firing: without Alertmanager it cannot tell a silenced alert from one that is firing.",
		Fix:        "Open the alert in the Alerting page of the console and read its description and runbook.",
	})
	register(Check{
		ID: "PL004", Title: "No descheduler", Kind: KindPlatform,
		Needs:      []string{snapshot.ResNodes},
		Run:        checkPL004,
		What:       "Counts the worker nodes. When the cluster has more than 2 workers and no KubeDescheduler object exists, it raises one finding for the cluster. A cluster with 2 workers or fewer is not checked. A cluster that does not serve KubeDescheduler is treated as having none. The check does not read which profiles a descheduler runs.",
		Severities: []Severity{SevInfo},
		Unknown:    "If you may not list KubeDescheduler objects, the check cannot tell: it raises no finding and the result carries a notice. If you may not list nodes, the check does not run and the result says so.",
		Fix:        "Install the Kube Descheduler operator and a KubeDescheduler with a profile for virtualization.",
	})
	register(Check{
		ID: "PL005", Title: "Prometheus has no persistent storage", Kind: KindPlatform,
		Run:        checkPL005,
		What:       "Reads the cluster-monitoring-config ConfigMap in the openshift-monitoring namespace. It raises one finding for the cluster when the ConfigMap has no volumeClaimTemplate under prometheusK8s, or when the ConfigMap does not exist, so that OpenShift's defaults apply.",
		Severities: []Severity{SevInfo},
		Unknown:    "If the monitoring configuration cannot be read (you may not read it, it is not valid YAML, or the recording did not capture it), the check raises no finding and the result carries a notice that says it was not checked.",
		Fix:        "Add a volumeClaimTemplate under prometheusK8s in the cluster-monitoring-config ConfigMap, with a storage class and a size. If the ConfigMap does not exist, create it.",
	})
	register(Check{
		ID: "AC001", Title: "Broad access to every VM", Kind: KindPlatform,
		Needs:      []string{snapshot.ResClusterRoleBindings, snapshot.ResClusterRoles},
		Run:        checkAC001,
		What:       "Reads the cluster-wide role bindings and cluster roles. It raises one finding per user, group or service account that can delete VMs, open a console or VNC session, or hold a wildcard rule covering kubevirt.io, in every namespace. Platform system accounts are left out. The findings are one variant per subject kind. The check shows only what the bindings VirtLens can read allow. system:masters and other superusers are authorised without a binding, so no finding does not mean no one has access.",
		Severities: []Severity{SevInfo},
		Unknown:    "If the recording never listed cluster role bindings or cluster roles, the check does not run and the result says so. A binding whose role cannot be read is left out, without a notice. The members of a group are not known to the cluster.",
		Fix:        "Check that the access is meant. If it is not, bind the role in the namespaces that need it with a RoleBinding and remove the cluster-wide binding.",
	})
	register(Check{
		ID: "BK001", Title: "VM with no recent snapshot", Kind: KindSnapshot,
		Needs:      []string{snapshot.ResVMs, snapshot.ResVMIs, snapshot.ResVMSnapshots},
		Run:        checkBK001,
		What:       "Looks at each running VM for a ready KubeVirt VirtualMachineSnapshot made in the last 48 hours. When VirtLens can read Velero, it also counts a completed Velero backup made in the last 48 hours. It raises one finding for the cluster that lists all running VMs with neither. A VM that is not running is skipped. A backup tool that VirtLens does not read may still protect the VMs, so the finding is information only.",
		Severities: []Severity{SevInfo},
		Unknown:    "If the snapshot has no time, the age of a snapshot cannot be told, the check does not run and the result carries a notice. A running VM whose cover cannot be told (for example because of the namespaces you may read) is counted as not known. The notice gives the count and the reasons, and the finding says how many more VMs could not be checked.",
		Fix:        "Schedule snapshots or backups of these VMs, or confirm that your backup tool covers them. VirtLens sees KubeVirt snapshots and OADP or Velero backups. It does not see backups made by other tools.",
	})
}

// platformKinds are the components PL001 judges: the five that make up
// OpenShift Virtualization's core.
var platformKinds = map[string]bool{"HyperConverged": true, "KubeVirt": true, "CDI": true, "SSP": true, "NetworkAddonsConfig": true}

func checkPL001(in Input) (out Output) {
	rows, ok, notice := rowsOf(in, "operators", "PL001 (virtualization operators)")
	if notice != "" {
		out.Notices = append(out.Notices, notice)
	}
	if !ok {
		return out
	}
	var unknown []string
	for _, r := range rows {
		kind := cellStr(r, "kind")
		if !platformKinds[kind] {
			continue
		}
		switch cellStr(r, "installed") {
		case "Not installed", "No instance":
			continue
		case "":
			unknown = append(unknown, kind)
			continue
		}
		state := ""
		switch cellStr(r, "status") {
		case "Degraded":
			state = "degraded"
		case "Unavailable":
			state = "not available"
		case "":
			unknown = append(unknown, kind)
			continue
		default:
			continue
		}
		name := cellStr(r, "name")
		msg := fmt.Sprintf("%s %s is %s.", kind, name, state)
		if m := cellStr(r, "message"); m != "" {
			msg += " It says: " + m
		}
		out.Findings = append(out.Findings, Finding{CheckID: "PL001", Severity: SevError, Kind: KindPlatform, Object: ObjectRef{Kind: kind, Namespace: cellStr(r, "namespace"), Name: name},
			Message: msg,
			Impact:  "The virtualization platform is impaired: part of it (VM scheduling, disk import, templates or networking) may not work.",
			Fix:     "Read the object's conditions and the operator's pods in openshift-cnv; the Operators table shows the same status.",
			DocURL:  docURL("PL001")})
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		out.Notices = append(out.Notices, fmt.Sprintf("PL001 (virtualization operators) could not tell for %s: the object reports no status, or you may not list it.", joinAnd(unknown)))
	}
	return out
}

func checkPL002(in Input) (out Output) {
	status, known := in.Sample.HCOHealth()
	if !known {
		if in.Snap.IsMissing(snapshot.ResHyperConverged) {
			return out // the HyperConverged operator is not installed: it has no health to report
		}
		why := sampleProblem(in.Sample)
		switch {
		case why != "":
		case !in.Sample.Asked("m18-hco-health"):
			why = "the figure was not read (it is read only with the right to read cluster-wide metrics)"
		default:
			why = "Prometheus holds no kubevirt_hco_system_health_status"
		}
		out.Notices = append(out.Notices, "PL002 (HyperConverged health) could not tell: "+why+".")
		return out
	}
	if status == 0 {
		return out
	}
	sev, word := SevWarning, "warning"
	if status >= 2 {
		sev, word = SevError, "critical"
	}
	out.Findings = append(out.Findings, Finding{CheckID: "PL002", Severity: sev, Kind: KindPlatform, Object: ObjectRef{Kind: "HyperConverged"},
		Message: fmt.Sprintf("The HyperConverged operator reports its system health as %s (kubevirt_hco_system_health_status is %d).", word, status),
		Impact:  "The virtualization platform is impaired; the operator derives this from the alerts it watches.",
		Fix:     "See the firing alerts (PL003) and the operator status (PL001); the alert descriptions say what to do.",
		DocURL:  docURL("PL002")})
	return out
}

func checkPL003(in Input) (out Output) {
	if !in.Sample.AlertsRead() {
		why := in.Sample.AlertsProblem()
		if why == "" {
			why = sampleProblem(in.Sample)
		}
		if why == "" {
			why = "the alerts were not read (they are read from Alertmanager, only with the right to read cluster-wide metrics and the right to read Alertmanager)"
		}
		out.Notices = append(out.Notices, "PL003 (firing alerts) could not tell: "+strings.TrimSuffix(why, ".")+".")
		return out
	}
	for _, a := range in.Sample.FiringAlerts() {
		sev := SevInfo
		switch {
		case a.Severity == "critical" || a.HealthImpact == "critical":
			sev = SevError
		case a.Severity == "warning" || a.HealthImpact == "warning":
			sev = SevWarning
		}
		impact := ""
		if a.HealthImpact != "" {
			impact = ", operator health impact " + a.HealthImpact
		}
		held := ""
		if a.Suppressed > 0 {
			held = fmt.Sprintf(" %d more silenced or inhibited in Alertmanager, not counted.", a.Suppressed)
		}
		out.Findings = append(out.Findings, Finding{CheckID: "PL003", Severity: sev, Kind: KindPlatform, Object: ObjectRef{Kind: "Alert", Name: a.Name},
			Message: fmt.Sprintf("The alert %s is firing (%s, severity %s%s).%s", a.Name, plural(a.Count, "instance", "instances"), a.Severity, impact, held),
			Impact:  "As the alert says: it watches a condition of the virtualization platform that is wrong now.",
			Fix:     "Open the alert in the Alerting page of the console for its description and runbook. VirtLens reads firing state from Alertmanager and leaves out what a silence or an inhibition holds back.",
			DocURL:  docURL("PL003")})
	}
	return out
}

func checkPL004(in Input) (out Output) {
	workers := 0
	for _, n := range in.Snap.Nodes() {
		if nodefailure.IsWorker(n) {
			workers++
		}
	}
	if workers <= 2 {
		return out
	}
	readable, notice := optionalKind(in.Snap, snapshot.ResDescheduler, "PL004 (descheduler)", "KubeDescheduler objects")
	if notice != "" {
		out.Notices = append(out.Notices, notice)
		return out
	}
	if readable && len(in.Snap.Of(snapshot.ResDescheduler)) > 0 {
		return out
	}
	out.Findings = append(out.Findings, Finding{CheckID: "PL004", Severity: SevInfo, Kind: KindPlatform, Object: ObjectRef{Kind: "KubeDescheduler"},
		Message: fmt.Sprintf("The cluster has %d workers and no KubeDescheduler is configured. VirtLens does not read which profiles a descheduler runs.", workers),
		Impact:  "Nothing moves VMs off a node that becomes heavily used: the nodes become uneven over time.",
		Fix:     "Install the Kube Descheduler operator and a KubeDescheduler with a profile for virtualization.",
		DocURL:  docURL("PL004")})
	return out
}

// checkPL005 fires only when the monitoring configuration was read and gives prometheusK8s no volumeClaimTemplate.
// When it cannot be read (refused, absent, not valid YAML, not recorded) it says so in a notice and gives no finding.
func checkPL005(in Input) (out Output) {
	state, why := in.Snap.PrometheusStorage()
	switch state {
	case snapshot.StorageNotKnown:
		out.Notices = append(out.Notices, "PL005 (Prometheus persistent storage) was not checked: "+why)
	case snapshot.StorageNone, snapshot.StorageDefaults:
		msg := "The monitoring configuration has no volumeClaimTemplate for prometheusK8s, so Prometheus does not keep its data on persistent storage."
		fix := "Add a volumeClaimTemplate under prometheusK8s in the cluster-monitoring-config ConfigMap of openshift-monitoring, with a storage class and a size."
		if state == snapshot.StorageDefaults {
			msg = "There is no cluster-monitoring-config ConfigMap in openshift-monitoring, so OpenShift's defaults apply: no volumeClaimTemplate for prometheusK8s, and Prometheus does not keep its data on persistent storage."
			fix = "Create the cluster-monitoring-config ConfigMap in openshift-monitoring with a volumeClaimTemplate under prometheusK8s, with a storage class and a size."
		}
		out.Findings = append(out.Findings, Finding{CheckID: "PL005", Severity: SevInfo, Kind: KindPlatform,
			Object:  ObjectRef{Kind: "ConfigMap", Namespace: snapshot.MonitoringConfigNamespace, Name: snapshot.MonitoringConfigName},
			Message: msg,
			Impact:  "Prometheus loses its history each time its pod restarts, so availability over 30 days and right-sizing over 7 days read \"not known\" until enough history builds up again.",
			Fix:     fix,
			DocURL:  docURL("PL005")})
	}
	return out
}

func checkBK001(in Input) (out Output) {
	if in.Snap.TakenAt.IsZero() {
		out.Notices = append(out.Notices, "BK001 (VM with no recent snapshot) was not checked: the snapshot has no time, so the age of a snapshot cannot be told.")
		return out
	}
	cover := backupcover.Assess(in.Snap)
	hours := int(backupcover.Window.Hours())
	var bare []vmFacts
	unknown := 0
	reasons := map[string]bool{}
	for _, v := range vmsOf(in.Snap) {
		if !v.running() {
			continue // a VM that does not run changes nothing to lose
		}
		res := cover.Of(v.vm)
		switch res.Coverage {
		case backupcover.CoverNone:
			bare = append(bare, v)
		case backupcover.CoverUnknown:
			unknown++
			reasons[res.Reason] = true
		}
	}
	seen := "no ready KubeVirt snapshot"
	if cover.Velero == backupcover.Read {
		seen = "no ready KubeVirt snapshot and no completed Velero backup"
	}
	if len(bare) > 0 {
		// One line for the cluster: whether a backup tool VirtLens does not read protects
		// the VMs is not known, so it is a prompt to look, not a finding for each VM.
		out.Findings = append(out.Findings, Finding{CheckID: "BK001", Severity: SevInfo, Kind: KindSnapshot, Object: ObjectRef{Kind: "VirtualMachines"}, Related: refs(bare),
			Message: fmt.Sprintf("%s %s in the last %d hours: %s. A backup tool VirtLens does not read may protect %s.", plural(len(bare), "running VM has", "running VMs have"), seen, hours, names(bare), map[bool]string{true: "it", false: "them"}[len(bare) == 1]) + notknown.Also(unknown, runningVMNoun),
			Impact:  fmt.Sprintf("If nothing else backs them up, a failure now loses the changes of more than %d hours.", hours),
			Fix:     "Schedule snapshots or backups of these VMs, or confirm that your backup tool covers them. VirtLens sees KubeVirt snapshots and OADP/Velero backups; backups made by other tools (Veeam, Cohesity, Kasten, IBM Cloud Backup and Recovery) are not seen. " + backupcover.DisksCaveat,
			DocURL:  docURL("BK001")})
	}
	if unknown > 0 {
		var why []string
		for r := range reasons {
			why = append(why, r)
		}
		sort.Strings(why)
		out.Notices = append(out.Notices, fmt.Sprintf("BK001 (VM with no recent snapshot) could not tell for %s: %s", plural(unknown, "running VM", "running VMs"), strings.Join(why, " ")))
	}
	return out
}

func checkAC001(in Input) (out Output) {
	for _, id := range []string{snapshot.ResClusterRoleBindings, snapshot.ResClusterRoles} {
		if in.Snap.IsUnread(id) {
			out.Notices = append(out.Notices, fmt.Sprintf("AC001 (broad access to every VM) was not checked: the recording this inventory comes from never listed %s.", id))
			return out
		}
	}
	type holder struct {
		entry         vmaccess.Entry
		rights, roles []string
		wildcard      bool
	}
	held := map[string]*holder{}
	var order []string
	for _, e := range vmaccess.Assess(in.Snap).Entries {
		if !e.ClusterWide || !e.Known || vmaccess.PlatformSubject(e) {
			continue
		}
		var rights []string
		if e.Rights["delete"] == vmaccess.Yes {
			rights = append(rights, "delete VMs")
		}
		if e.Rights["console"] == vmaccess.Yes || e.Rights["vnc"] == vmaccess.Yes {
			rights = append(rights, "open a console")
		}
		if len(rights) == 0 && !e.Wildcard {
			continue
		}
		key := e.SubjectKind + "/" + e.SubjectNamespace + "/" + e.Subject
		h := held[key]
		if h == nil {
			h = &holder{entry: e}
			held[key] = h
			order = append(order, key)
		}
		for _, r := range rights {
			if !slices.Contains(h.rights, r) {
				h.rights = append(h.rights, r)
			}
		}
		h.wildcard = h.wildcard || e.Wildcard
		if !slices.Contains(h.roles, e.Role) {
			h.roles = append(h.roles, e.Role)
		}
	}
	sort.Strings(order)
	for _, key := range order {
		h := held[key]
		e := h.entry
		who := e.SubjectKind + " " + e.Subject
		if e.SubjectNamespace != "" {
			who += " of " + e.SubjectNamespace
		}
		if f := vmaccess.SubjectFlags(e.SubjectKind, e.Subject); len(f) > 0 {
			who += " (" + strings.Join(f, ", ") + ")"
		}
		var parts []string
		if len(h.rights) > 0 {
			parts = append(parts, "can "+strings.Join(h.rights, " and "))
		}
		if h.wildcard {
			parts = append(parts, "holds a wildcard rule covering kubevirt.io")
		}
		what := strings.Join(parts, ", and ")
		sort.Strings(h.roles)
		tail := " This is what the cluster-wide role bindings VirtLens could read allow. system:masters and other superusers are authorised without a binding, so no row does not mean no one."
		if e.SubjectKind == "Group" {
			tail += " A group's members are not known to the cluster."
		}
		out.Findings = append(out.Findings, Finding{CheckID: "AC001", Variant: strings.ToLower(e.SubjectKind), Severity: SevInfo, Kind: KindPlatform,
			Object:  ObjectRef{Kind: e.SubjectKind, Namespace: e.SubjectNamespace, Name: e.Subject},
			Message: fmt.Sprintf("%s %s in every namespace, through %s.%s", who, what, strings.Join(h.roles, ", "), tail),
			Impact:  "The subject can reach every VM in the cluster, including those of other teams.",
			Fix:     "Check that the access is meant. If it is not, bind the role in the namespaces that need it with a RoleBinding, and remove the cluster-wide binding.",
			DocURL:  docURL("AC001")})
	}
	return out
}
