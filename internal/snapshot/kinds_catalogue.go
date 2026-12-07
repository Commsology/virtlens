package snapshot

import (
	"slices"
	"sort"
	"strings"
	"time"
)

// Kind ids of the kinds the catalogue tables read: templates and instance types,
// quotas and limit ranges, events, live migrations, MTV and the platform's operators.
const (
	ResTemplates          = "templates.template.openshift.io"
	ResPreferences        = "virtualmachinepreferences.instancetype.kubevirt.io"
	ResClusterPreferences = "virtualmachineclusterpreferences.instancetype.kubevirt.io"
	ResQuotas             = "resourcequotas"
	ResLimitRanges        = "limitranges"
	ResEvents             = "events"
	ResVMIMs              = "virtualmachineinstancemigrations.kubevirt.io"
	ResProviders          = "providers.forklift.konveyor.io"
	ResCSVs               = "clusterserviceversions.operators.coreos.com"
)

// The operator objects. Each is the one object that says whether an operator's
// component is installed and healthy.
const (
	ResCDI         = "cdis.cdi.kubevirt.io"
	ResSSP         = "ssps.ssp.kubevirt.io"
	ResNAC         = "networkaddonsconfigs.networkaddonsoperator.network.kubevirt.io"
	ResHPP         = "hostpathprovisioners.hostpathprovisioner.kubevirt.io"
	ResForklift    = "forkliftcontrollers.forklift.konveyor.io"
	ResDPA         = "dataprotectionapplications.oadp.openshift.io"
	ResNMState     = "nmstates.nmstate.io"
	ResDescheduler = "kubedeschedulers.operator.openshift.io"
)

// MaxEvents is the most events a snapshot keeps.
const MaxEvents = 5000

// EventWindow is how far back an event is kept.
const EventWindow = 24 * time.Hour

// Like every registered kind, each of these is part of the full-read check: a
// user who may not list one reads a snapshot of their own, and the table that
// needs it shows it as refused.
//
// A kind is registered once. The instance types are the VMs table's; the
// HyperConverged and KubeVirt objects are the CPU and Memory tables' (kinds_disks.go,
// read in openshift-cnv); the MTV plans and runs are the storage tables' (kinds_storage.go).
// Each of those projects what its tables read and what the Operators and MTV tables
// read: projectOperator, projectPlan and projectPlanMigration are the shared parts.
//
// Templates are listed by the label every VM template carries, and the CSVs
// OLM copies into every namespace for a global operator are left out by their
// own label, so the list holds one CSV per installed operator.
func init() {
	Register(Kind{Group: "template.openshift.io", Version: "v1", Resource: "templates", Namespaced: true,
		LabelSelector: "template.kubevirt.io/type", Project: projectTemplate})
	Register(Kind{Group: "instancetype.kubevirt.io", Version: "v1beta1", Resource: "virtualmachinepreferences", Namespaced: true, Project: projectPreference})
	Register(Kind{Group: "instancetype.kubevirt.io", Version: "v1beta1", Resource: "virtualmachineclusterpreferences", Project: projectPreference})
	Register(Kind{Version: "v1", Resource: "resourcequotas", Namespaced: true})
	Register(Kind{Version: "v1", Resource: "limitranges", Namespaced: true})
	Register(Kind{Version: "v1", Resource: "events", Namespaced: true, Project: projectEvent, Select: selectEvents, Filter: eventKept})
	Register(Kind{Group: "kubevirt.io", Version: "v1", Resource: "virtualmachineinstancemigrations", Namespaced: true, Project: projectVMIM})

	Register(Kind{Group: "forklift.konveyor.io", Version: "v1beta1", Resource: "providers", Namespaced: true, Project: projectProvider})

	Register(Kind{Group: "cdi.kubevirt.io", Version: "v1beta1", Resource: "cdis", Project: projectOperator})
	Register(Kind{Group: "ssp.kubevirt.io", Version: "v1beta2", Resource: "ssps", Namespaced: true, Project: projectOperator})
	Register(Kind{Group: "networkaddonsoperator.network.kubevirt.io", Version: "v1", Resource: "networkaddonsconfigs", Project: projectOperator})
	Register(Kind{Group: "hostpathprovisioner.kubevirt.io", Version: "v1beta1", Resource: "hostpathprovisioners", Project: projectOperator})
	Register(Kind{Group: "forklift.konveyor.io", Version: "v1beta1", Resource: "forkliftcontrollers", Namespaced: true, Project: projectOperator})
	Register(Kind{Group: "oadp.openshift.io", Version: "v1alpha1", Resource: "dataprotectionapplications", Namespaced: true, Project: projectOperator})
	Register(Kind{Group: "nmstate.io", Version: "v1", Resource: "nmstates", Project: projectOperator})
	Register(Kind{Group: "operator.openshift.io", Version: "v1", Resource: "kubedeschedulers", Namespaced: true, Project: projectOperator})
	Register(Kind{Group: "operators.coreos.com", Version: "v1alpha1", Resource: "clusterserviceversions", Namespaced: true,
		LabelSelector: "!olm.copiedFrom", Project: projectCSV})
}

// ---- helpers ----------------------------------------------------------------

// keepKeys copies the listed keys of src that are present into dst.
func keepKeys(dst map[string]any, src Object, keys ...string) {
	for _, k := range keys {
		if v, ok := src[k]; ok && v != nil {
			dst[k] = v
		}
	}
}

// metaOf is the name, namespace and creation time of an object.
func metaOf(o Object) map[string]any {
	meta := map[string]any{}
	keepKeys(meta, o.Map("metadata"), "name", "namespace", "creationTimestamp")
	return meta
}

// keepWithPrefix copies the entries of the map at path whose key starts with a
// prefix, or is named exactly.
func keepWithPrefix(o Object, prefixes, exact []string, path ...string) map[string]any {
	out := map[string]any{}
	for k, v := range o.Map(path...) {
		if slices.Contains(exact, k) {
			out[k] = v
			continue
		}
		for _, p := range prefixes {
			if strings.HasPrefix(k, p) {
				out[k] = v
			}
		}
	}
	return out
}

func conditionList(list []Object, keys ...string) []any {
	var out []any
	for _, c := range list {
		kept := map[string]any{}
		keepKeys(kept, c, keys...)
		out = append(out, kept)
	}
	return out
}

// ---- templates and preferences ---------------------------------------------

var templateLabelPrefixes = []string{"os.template.kubevirt.io/", "workload.template.kubevirt.io/", "flavor.template.kubevirt.io/", "template.kubevirt.io/"}

// projectTemplate keeps the labels that say a template's OS, workload and
// flavour, whether it is deprecated, its parameters, and the CPU and memory of
// its VM. The rest of the VM (disks, networks, cloud-init) is not read by any table.
func projectTemplate(o Object) Object {
	meta := metaOf(o)
	if l := keepWithPrefix(o, templateLabelPrefixes, nil, "metadata", "labels"); len(l) > 0 {
		meta["labels"] = l
	}
	if a := keepWithPrefix(o, []string{"name.os.template.kubevirt.io/"}, []string{"template.kubevirt.io/deprecated"}, "metadata", "annotations"); len(a) > 0 {
		meta["annotations"] = a
	}
	out := Object{"metadata": meta}
	var params []any
	for _, p := range o.List("parameters") {
		kept := map[string]any{}
		keepKeys(kept, p, "name", "value")
		params = append(params, kept)
	}
	if params != nil {
		out["parameters"] = params
	}
	for _, obj := range o.List("objects") {
		if obj.Str("kind") != "VirtualMachine" {
			continue
		}
		domain := map[string]any{}
		keepKeys(domain, obj.Map("spec", "template", "spec", "domain"), "cpu", "memory", "resources")
		out["objects"] = []any{map[string]any{"kind": "VirtualMachine", "spec": map[string]any{
			"template": map[string]any{"spec": map[string]any{"domain": domain}}}}}
		break
	}
	return out
}

// projectPreference keeps a preference's name and the labels the table reads.
func projectPreference(o Object) Object {
	meta := metaOf(o)
	if l := keepWithPrefix(o, []string{"instancetype.kubevirt.io/"}, nil, "metadata", "labels"); len(l) > 0 {
		meta["labels"] = l
	}
	if a := keepWithPrefix(o, nil, []string{"instancetype.kubevirt.io/deprecated"}, "metadata", "annotations"); len(a) > 0 {
		meta["annotations"] = a
	}
	return Object{"metadata": meta}
}

// ---- events ------------------------------------------------------------------

// projectEvent keeps what the events table shows.
func projectEvent(o Object) Object {
	out := Object{"metadata": metaOf(o)}
	keepKeys(out, o, "type", "reason", "message", "count", "firstTimestamp", "lastTimestamp", "eventTime")
	if io := o.Map("involvedObject"); io != nil {
		kept := map[string]any{}
		keepKeys(kept, io, "kind", "name", "namespace")
		out["involvedObject"] = kept
	}
	if src := o.Map("source"); src != nil {
		kept := map[string]any{}
		keepKeys(kept, src, "component", "host")
		out["source"] = kept
	}
	if s := o.Map("series"); s != nil {
		kept := map[string]any{}
		keepKeys(kept, s, "count", "lastObservedTime")
		out["series"] = kept
	}
	return out
}

// EventTime is when the event last happened: the end of its series, else its
// last timestamp, else its event time, else its first timestamp, else the time
// the object was created. ok is false when none of them is a time.
func EventTime(o Object) (time.Time, bool) {
	for _, path := range [][]string{{"series", "lastObservedTime"}, {"lastTimestamp"}, {"eventTime"}, {"firstTimestamp"}, {"metadata", "creationTimestamp"}} {
		if t, err := time.Parse(time.RFC3339Nano, o.Str(path...)); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// launcherPrefix starts the name of every virt-launcher pod, the pod a VM's
// instance runs in.
const launcherPrefix = "virt-launcher-"

// EventShown says whether the events table shows events about the object: a VM,
// instance, live migration, DataVolume or PVC, or a virt-launcher pod.
func EventShown(o Object) bool {
	switch kind := o.Str("involvedObject", "kind"); kind {
	case "VirtualMachine", "VirtualMachineInstance", "VirtualMachineInstanceMigration", "DataVolume", "PersistentVolumeClaim":
		return true
	case "Pod":
		return strings.HasPrefix(o.Str("involvedObject", "name"), launcherPrefix)
	}
	return false
}

// eventKept says whether one event is about a shown kind and inside the window. An event with no time at all cannot be
// placed in the window and is kept.
func eventKept(o Object, now time.Time) bool {
	if !EventShown(o) {
		return false
	}
	at, ok := EventTime(o)
	return !ok || !at.Before(now.Add(-EventWindow))
}

// selectEvents keeps the events about objects the table shows that happened in
// the last EventWindow, newest first, and at most MaxEvents of them. An event
// with no time at all cannot be placed in the window: it is kept, after the rest.
func selectEvents(objs []Object, now time.Time) []Object {
	type timed struct {
		o  Object
		at time.Time
		ok bool
	}
	var kept []timed
	for _, o := range objs {
		if !eventKept(o, now) {
			continue
		}
		at, ok := EventTime(o)
		kept = append(kept, timed{o, at, ok})
	}
	sort.SliceStable(kept, func(i, j int) bool {
		a, b := kept[i], kept[j]
		if a.ok != b.ok {
			return a.ok
		}
		return a.at.After(b.at)
	})
	if len(kept) > MaxEvents {
		kept = kept[:MaxEvents]
	}
	out := make([]Object, len(kept))
	for i, k := range kept {
		out[i] = k.o
	}
	return out
}

// ---- live migrations ---------------------------------------------------------

// The annotations that say why KubeVirt started a migration.
var migrationReasonAnnotations = []string{"kubevirt.io/evacuationMigration", "kubevirt.io/workloadUpdateMigration"}

// projectVMIM keeps a migration's VM, phase, the source and target node, the
// times and the failure. A cross-cluster migration is marked by the presence of
// sendTo or receive, kept without the address in it.
func projectVMIM(o Object) Object {
	meta := metaOf(o)
	if a := keepWithPrefix(o, nil, migrationReasonAnnotations, "metadata", "annotations"); len(a) > 0 {
		meta["annotations"] = a
	}
	spec := map[string]any{}
	keepKeys(spec, o.Map("spec"), "vmiName")
	for _, k := range []string{"sendTo", "receive"} {
		if o.Has("spec", k) {
			spec[k] = map[string]any{}
		}
	}
	status := map[string]any{}
	keepKeys(status, o.Map("status"), "phase")
	if c := conditionList(o.List("status", "conditions"), "type", "status", "reason", "message", "lastTransitionTime"); c != nil {
		status["conditions"] = c
	}
	if p := conditionList(o.List("status", "phaseTransitionTimestamps"), "phase", "phaseTransitionTimestamp"); p != nil {
		status["phaseTransitionTimestamps"] = p
	}
	if st := o.Map("status", "migrationState"); st != nil {
		kept := map[string]any{}
		keepKeys(kept, st, "sourceNode", "targetNode", "startTimestamp", "endTimestamp", "failed", "completed", "failureReason", "mode")
		status["migrationState"] = kept
	}
	return Object{"metadata": meta, "spec": spec, "status": status}
}

// ---- MTV ---------------------------------------------------------------------

// MTV conditions keep the type, status, category, reason code and time, never the
// message: it quotes VMware VM, datastore and host names that no sanitiser rule can find.
var mtvConditionKeys = []string{"type", "status", "category", "reason", "lastTransitionTime"}

// mtvVMs keeps each VM's phase, times, outcome conditions and, for one that failed, the
// phase it failed in and how many reasons it gave, and nothing that names it or quotes
// the source: a reason names VMware VMs, datastores and hosts.
func mtvVMs(list []Object) []any {
	var out []any
	for _, vm := range list {
		kept := map[string]any{}
		keepKeys(kept, vm, "phase", "started", "completed")
		if e := vm.Map("error"); e != nil {
			ek := map[string]any{}
			keepKeys(ek, e, "phase")
			raw, _ := e["reasons"].([]any)
			ek["reasonCount"] = len(raw)
			kept["error"] = ek
		}
		if c := conditionList(vm.List("conditions"), "type", "status", "category", "lastTransitionTime"); c != nil {
			kept["conditions"] = c
		}
		out = append(out, kept)
	}
	return out
}

func objectRef(o Object, path ...string) map[string]any {
	ref := map[string]any{}
	keepKeys(ref, o.Map(path...), "name", "namespace")
	return ref
}

// projectPlan keeps a plan's uid and whether it is archived (the storage tables), its providers, whether it is warm, how many VMs it
// names (not which), its conditions and each VM's outcome. The VM names, the
// mappings and the target namespace are the customer's.
func projectPlan(o Object) Object {
	spec := map[string]any{}
	keepKeys(spec, o.Map("spec"), "warm", "archived")
	spec["provider"] = map[string]any{"source": objectRef(o, "spec", "provider", "source"), "destination": objectRef(o, "spec", "provider", "destination")}
	vms := make([]any, len(o.List("spec", "vms")))
	for i := range vms {
		vms[i] = map[string]any{}
	}
	spec["vms"] = vms
	status := map[string]any{}
	if c := conditionList(o.List("status", "conditions"), mtvConditionKeys...); c != nil {
		status["conditions"] = c
	}
	if m := o.Map("status", "migration"); m != nil {
		mig := map[string]any{}
		keepKeys(mig, m, "started", "completed")
		if v := mtvVMs(m.List("vms")); v != nil {
			mig["vms"] = v
		}
		status["migration"] = mig
	}
	meta := metaOf(o)
	keepKeys(meta, o.Map("metadata"), "uid") // a PVC's plan label names the plan by it
	return Object{"metadata": meta, "spec": spec, "status": status}
}

// projectPlanMigration keeps a run of a plan: which plan, when, and each VM's outcome.
func projectPlanMigration(o Object) Object {
	status := map[string]any{}
	keepKeys(status, o.Map("status"), "started", "completed")
	if c := conditionList(o.List("status", "conditions"), mtvConditionKeys...); c != nil {
		status["conditions"] = c
	}
	if v := mtvVMs(o.List("status", "vms")); v != nil {
		status["vms"] = v
	}
	meta := metaOf(o)
	keepKeys(meta, o.Map("metadata"), "uid")
	plan := objectRef(o, "spec", "plan")
	keepKeys(plan, o.Map("spec", "plan"), "uid")
	return Object{"metadata": meta, "spec": map[string]any{"plan": plan}, "status": status}
}

// projectProvider keeps a provider's type and phase. Its address, credentials
// secret and settings are not read: the address is the customer's.
func projectProvider(o Object) Object {
	spec := map[string]any{}
	keepKeys(spec, o.Map("spec"), "type")
	status := map[string]any{}
	keepKeys(status, o.Map("status"), "phase")
	if c := conditionList(o.List("status", "conditions"), mtvConditionKeys...); c != nil {
		status["conditions"] = c
	}
	return Object{"metadata": metaOf(o), "spec": spec, "status": status}
}

// ---- operators ---------------------------------------------------------------

// projectOperator keeps an operator object's phase, the versions it reports and
// its conditions. Its spec is the operator's configuration and no table reads it.
func projectOperator(o Object) Object {
	status := map[string]any{}
	keepKeys(status, o.Map("status"), "phase", "observedVersion", "observedKubeVirtVersion", "operatorVersion", "targetVersion")
	if v := conditionList(o.List("status", "versions"), "name", "version"); v != nil {
		status["versions"] = v
	}
	if c := conditionList(o.List("status", "conditions"), "type", "status", "reason", "message", "lastTransitionTime"); c != nil {
		status["conditions"] = c
	}
	out := Object{"metadata": metaOf(o)}
	if len(status) > 0 {
		out["status"] = status
	}
	return out
}

// projectCSV keeps an operator's name, version, phase and the history of phases
// OLM recorded. The CSV's install strategy, description and CRD list are large
// and no table reads them.
func projectCSV(o Object) Object {
	spec := map[string]any{}
	keepKeys(spec, o.Map("spec"), "displayName", "version")
	status := map[string]any{}
	keepKeys(status, o.Map("status"), "phase", "reason", "message")
	if c := conditionList(o.List("status", "conditions"), "phase", "reason", "message", "lastTransitionTime"); c != nil {
		status["conditions"] = c
	}
	return Object{"metadata": metaOf(o), "spec": spec, "status": status}
}
