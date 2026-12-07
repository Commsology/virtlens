package demo

import (
	"encoding/json"
	"fmt"
	"sort"

	"github.com/neil1taylor/virtlens/internal/fixtures"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// catEdge is one hand-written case of the catalogue tables: JSON objects by
// kind, and the kinds the cluster does not serve.
type catEdge struct {
	lists   []catList
	missing []string
}

type catList struct {
	group, version, resource string
	items                    []string
}

func catalogueEdgeBundles() map[string]*fixtures.Bundle {
	out := map[string]*fixtures.Bundle{}
	for name, e := range catalogueEdgeCases {
		out[name] = e.bundle(name)
	}
	return out
}

func (e catEdge) bundle(name string) *fixtures.Bundle {
	b := &fixtures.Bundle{Meta: fixtures.Meta{
		BundleVersion: fixtures.BundleVersion, SanitisationVersion: fixtures.SanitisationVersion,
		ClusterName: "edge-" + name, ClusterVersion: "v1.34.2", CapturedAt: base, VirtLensVersion: "edge", FullRead: true, Missing: e.missing,
	}}
	for _, cl := range e.lists {
		l := fixtures.List{Group: cl.group, Version: cl.version, Resource: cl.resource}
		for _, s := range cl.items {
			var o snapshot.Object
			if err := json.Unmarshal([]byte(s), &o); err != nil {
				panic(fmt.Sprintf("edge bundle %s: %v", name, err)) // a literal in this file is not valid JSON
			}
			l.Items = append(l.Items, o)
		}
		sort.SliceStable(l.Items, func(i, j int) bool {
			return l.Items[i].Str("metadata", "namespace")+"/"+l.Items[i].Str("metadata", "name") <
				l.Items[j].Str("metadata", "namespace")+"/"+l.Items[j].Str("metadata", "name")
		})
		b.Lists = append(b.Lists, l)
	}
	sort.Slice(b.Lists, func(i, j int) bool { return b.Lists[i].ID() < b.Lists[j].ID() })
	return b
}

func cvm(ns, name, labels, spec string) string {
	return `{"metadata":{"name":"` + name + `","namespace":"` + ns + `","labels":{` + labels + `}},"spec":{` + spec + `}}`
}

func ctpl(name, ns string) string {
	return `"vm.kubevirt.io/template":"` + name + `","vm.kubevirt.io/template.namespace":"` + ns + `"`
}

func cvmim(ns, name, vmi, meta, status string) string {
	return `{"metadata":{"name":"` + name + `","namespace":"` + ns + `","creationTimestamp":"2026-11-19T07:59:00Z"` + meta + `},"spec":{"vmiName":"` + vmi + `"},"status":` + status + `}`
}

func cevent(name, ns, kind, obj, last, extra string) string {
	return `{"metadata":{"name":"` + name + `","namespace":"` + ns + `"},"involvedObject":{"kind":"` + kind + `","name":"` + obj + `"},"lastTimestamp":"` + last + `"` + extra + `}`
}

func cplan(name, warm, vms, conds, migration string) string {
	return `{"metadata":{"name":"` + name + `","namespace":"openshift-mtv","creationTimestamp":"2026-11-01T10:00:00Z"},
	  "spec":{"warm":` + warm + `,"provider":{"source":{"name":"vcenter","namespace":"openshift-mtv"},"destination":{"name":"host","namespace":"openshift-mtv"}},"vms":[` + vms + `]},
	  "status":{"conditions":[` + conds + `]` + migration + `}}`
}

func ccond(typ string) string {
	return `{"type":"` + typ + `","status":"True","category":"Advisory","message":"` + typ + ` message","lastTransitionTime":"2026-11-02T10:00:00Z"}`
}

func ccsv(name, ns, version, phase string) string {
	return `{"metadata":{"name":"` + name + `","namespace":"` + ns + `"},"spec":{"displayName":"x","version":"` + version + `"},
	  "status":{"phase":"` + phase + `","reason":"R","message":"the message","conditions":[{"phase":"Installing","reason":"InstallWaiting","message":"waiting"},{"phase":"` + phase + `","reason":"InstallSucceeded","message":"the message"}]}}`
}

const (
	mtvDone  = `{"phase":"Completed","conditions":[{"type":"Succeeded","status":"True"}]}`
	mtvFail  = `{"phase":"DiskTransfer","error":{"phase":"DiskTransfer","reasons":["transfer to 10.9.8.7 failed"]},"conditions":[{"type":"Failed","status":"True"}]}`
	mtvRun   = `{"phase":"DiskTransfer","conditions":[{"type":"Running","status":"True"}]}`
	nodeFail = `{"phase":"Failed","migrationState":{"failed":true,"failureReason":"migration timed out after 150 seconds per GiB of data","startTimestamp":"2026-11-19T08:00:00Z","endTimestamp":"2026-11-19T08:05:00Z"}}`
)

var catalogueEdgeCases = map[string]catEdge{
	// Templates, instance types and preferences, and the VMs that name them. By hand:
	// rhel9-server-small is 1 x 2 x 1 = 2 vCPUs with 4Gi (the MEMORY parameter's default),
	// used by b and c = 2; payroll-base in prod by a (the one in dev by d is another
	// template) = 1; u1.medium by a and b = 2; dev's small-custom by c = 1, and data's
	// by nobody (e names small-custom with no kind, which means a cluster-wide one) = 0;
	// the cluster preference rhel.9 by a = 1, dev's rhel.9 preference by c = 1.
	"template-usage": {lists: []catList{
		{"template.openshift.io", "v1", "templates", []string{
			`{"metadata":{"name":"rhel9-server-small","namespace":"openshift","creationTimestamp":"2026-10-01T10:00:00Z",
			  "labels":{"os.template.kubevirt.io/rhel9.6":"true","workload.template.kubevirt.io/server":"true","flavor.template.kubevirt.io/small":"true","template.kubevirt.io/type":"base"},
			  "annotations":{"name.os.template.kubevirt.io/rhel9.6":"Red Hat Enterprise Linux 9.0 or higher"}},
			 "parameters":[{"name":"NAME"},{"name":"MEMORY","value":"4Gi"}],
			 "objects":[{"kind":"VirtualMachine","spec":{"template":{"spec":{"domain":{"cpu":{"sockets":1,"cores":2,"threads":1},"memory":{"guest":"${MEMORY}"}}}}}}]}`,
			`{"metadata":{"name":"centos7-server-tiny","namespace":"openshift","labels":{"os.template.kubevirt.io/centos7.0":"true","template.kubevirt.io/type":"base"},
			  "annotations":{"template.kubevirt.io/deprecated":"true"}},
			 "objects":[{"kind":"VirtualMachine","spec":{"template":{"spec":{"domain":{"cpu":{"cores":1},"memory":{"guest":"2Gi"}}}}}}]}`,
			`{"metadata":{"name":"payroll-base","namespace":"prod","labels":{"template.kubevirt.io/type":"vm"}},"objects":[]}`}},
		{"instancetype.kubevirt.io", "v1beta1", "virtualmachineclusterinstancetypes", []string{
			`{"metadata":{"name":"u1.medium","labels":{"instancetype.kubevirt.io/class":"general.purpose","instancetype.kubevirt.io/size":"medium"}},"spec":{"cpu":{"guest":1},"memory":{"guest":"4Gi"}}}`,
			`{"metadata":{"name":"old.small","annotations":{"instancetype.kubevirt.io/deprecated":"true"}},"spec":{"cpu":{"guest":2},"memory":{"guest":"2Gi"}}}`}},
		{"instancetype.kubevirt.io", "v1beta1", "virtualmachineinstancetypes", []string{
			`{"metadata":{"name":"small-custom","namespace":"dev"},"spec":{"cpu":{"guest":2},"memory":{"guest":"2Gi"}}}`,
			`{"metadata":{"name":"small-custom","namespace":"data"},"spec":{"cpu":{"guest":2},"memory":{"guest":"2Gi"}}}`}},
		{"instancetype.kubevirt.io", "v1beta1", "virtualmachineclusterpreferences", []string{
			`{"metadata":{"name":"rhel.9"}}`, `{"metadata":{"name":"windows.2k22","labels":{"instancetype.kubevirt.io/os-type":"windows"}}}`}},
		{"instancetype.kubevirt.io", "v1beta1", "virtualmachinepreferences", []string{`{"metadata":{"name":"rhel.9","namespace":"dev"}}`}},
		{"kubevirt.io", "v1", "virtualmachines", []string{
			cvm("prod", "a", ctpl("payroll-base", "prod"), `"instancetype":{"name":"u1.medium"},"preference":{"name":"rhel.9"}`),
			cvm("prod", "b", ctpl("rhel9-server-small", "openshift"), `"instancetype":{"name":"u1.medium","kind":"VirtualMachineClusterInstancetype"}`),
			cvm("dev", "c", ctpl("rhel9-server-small", "openshift"), `"instancetype":{"name":"small-custom","kind":"VirtualMachineInstancetype"},"preference":{"name":"rhel.9","kind":"VirtualMachinePreference"}`),
			cvm("dev", "d", ctpl("payroll-base", "dev"), ``),
			cvm("dev", "e", ``, `"instancetype":{"name":"small-custom"}`)}},
	}},
	// Quotas and limit ranges. By hand: cpu 2500m of 10 is 25 per cent (2500 hundredths);
	// 25 pods of 20 is 125 per cent; 3 of 10 is 30; a hard limit of 0 has no percentage;
	// a quota the controller has not filled in has no use; one with no resources is one row.
	"quota-states": {lists: []catList{
		{"", "v1", "resourcequotas", []string{
			`{"metadata":{"name":"compute","namespace":"prod"},"spec":{"hard":{"cpu":"20"},"scopes":["NotTerminating"]},
			  "status":{"hard":{"cpu":"10","memory":"64Gi","pods":"20","count/virtualmachines.kubevirt.io":"10","requests.storage":"0"},
			            "used":{"cpu":"2500m","memory":"16Gi","pods":"25","count/virtualmachines.kubevirt.io":"3","requests.storage":"0"}}}`,
			`{"metadata":{"name":"new","namespace":"dev"},"spec":{"hard":{"cpu":"4","memory":"8Gi"}}}`,
			`{"metadata":{"name":"half","namespace":"dev"},"status":{"hard":{"cpu":"4","memory":"8Gi"},"used":{"cpu":"1"}}}`,
			`{"metadata":{"name":"empty","namespace":"dev"}}`}},
		{"", "v1", "limitranges", []string{
			`{"metadata":{"name":"defaults","namespace":"prod"},"spec":{"limits":[
			  {"type":"Container","default":{"cpu":"500m","memory":"512Mi"},"defaultRequest":{"cpu":"100m","memory":"128Mi"},"max":{"cpu":"2","memory":"2Gi"},"min":{"cpu":"50m"},"maxLimitRequestRatio":{"cpu":"10"}},
			  {"type":"PersistentVolumeClaim","max":{"storage":"500Gi"},"min":{"storage":"1Gi"}}]}}`,
			`{"metadata":{"name":"none","namespace":"dev"},"spec":{"limits":[]}}`}},
	}},
	// Events about every kind the table shows, inside and outside the 24 hours before the
	// snapshot (09:00 on 19 November). By hand: five rows, newest first: new (08:59), mid
	// (01:00), edge (09:00 the day before, exactly 24 hours, which is kept), the VMIM event
	// (series: 08:45 beats its last timestamp, so it is second) and no-time (last). The
	// node event, the other pod's and the 08:59:59 event of the day before are not shown.
	"event-window": {lists: []catList{
		{"", "v1", "events", []string{
			cevent("old", "prod", "VirtualMachine", "a", "2026-11-18T08:59:59Z", ""),
			cevent("edge", "prod", "VirtualMachine", "a", "2026-11-18T09:00:00Z", ""),
			cevent("mid", "prod", "VirtualMachine", "a", "2026-11-19T01:00:00Z", `,"type":"Normal","reason":"Started"`),
			cevent("new", "prod", "VirtualMachineInstance", "a", "2026-11-19T08:59:00Z", `,"type":"Warning","reason":"FailedScheduling","message":"0/6 nodes are available","count":3,"source":{"component":"virt-controller"}`),
			cevent("pod", "prod", "Pod", "virt-launcher-my-vm-with-dashes-x7k2p", "2026-11-19T07:00:00Z", `,"type":"Warning","reason":"Unhealthy","message":"dial tcp 10.1.2.3:8443: connect: connection refused","source":{"component":"kubelet","host":"node-1"}`),
			cevent("migration", "prod", "VirtualMachineInstanceMigration", "kubevirt-migrate-vm-abc", "2026-11-19T07:00:00Z", `,"type":"Normal","reason":"Created","series":{"count":9,"lastObservedTime":"2026-11-19T08:45:00.000000Z"}`),
			`{"metadata":{"name":"no-time","namespace":"prod"},"involvedObject":{"kind":"VirtualMachine","name":"a"}}`,
			cevent("node", "prod", "Node", "node-1", "2026-11-19T08:00:00Z", ""),
			cevent("other-pod", "prod", "Pod", "web-1", "2026-11-19T08:00:00Z", "")}},
		{"kubevirt.io", "v1", "virtualmachineinstancemigrations", []string{`{"metadata":{"name":"kubevirt-migrate-vm-abc","namespace":"prod"},"spec":{"vmiName":"a"}}`}},
	}},
	// Live migrations. By hand: a succeeded evacuation lasting 40 s; one still running (no
	// end, no duration); a failure that never reached a node (start and end from its phase
	// changes, 180 s); db-01 has three migrations, two failed (one by the failed flag
	// alone, one by the phase alone), so every one of its rows says 2 failures and 3
	// attempts; the same VM name in edge has 1 and 1; a cross-cluster one.
	"migration-failures": {lists: []catList{
		{"kubevirt.io", "v1", "virtualmachineinstancemigrations", []string{
			cvmim("prod", "kubevirt-evacuation-a1", "web-01", `,"annotations":{"kubevirt.io/evacuationMigration":"node-1"}`,
				`{"phase":"Succeeded","migrationState":{"sourceNode":"node-1","targetNode":"node-2","startTimestamp":"2026-11-19T08:00:00Z","endTimestamp":"2026-11-19T08:00:40Z","completed":true,"mode":"PreCopy"}}`),
			cvmim("prod", "kubevirt-migrate-vm-b2", "web-02", "", `{"phase":"Running","migrationState":{"sourceNode":"node-2","targetNode":"node-3","startTimestamp":"2026-11-19T08:10:00Z","mode":"PostCopy"}}`),
			cvmim("prod", "kubevirt-workload-update-c3", "cache-01", "",
				`{"phase":"Failed","phaseTransitionTimestamps":[{"phase":"Pending","phaseTransitionTimestamp":"2026-11-19T08:00:00Z"},{"phase":"Failed","phaseTransitionTimestamp":"2026-11-19T08:03:00Z"}]}`),
			cvmim("prod", "m1", "db-01", "", nodeFail),
			cvmim("prod", "m2", "db-01", "", `{"phase":"Running","migrationState":{"failed":true,"failureReason":"dial tcp 10.9.8.7:49152: i/o timeout"}}`),
			cvmim("prod", "m3", "db-01", "", `{"phase":"Failed"}`),
			cvmim("edge", "m4", "db-01", "", nodeFail),
			`{"metadata":{"name":"kubevirt-migrate-vm-x1","namespace":"prod","creationTimestamp":"2026-11-19T07:59:00Z"},"spec":{"vmiName":"api-01","sendTo":{}},"status":{"phase":"Running"}}`}},
	}},
	// MTV. By hand: wave-1 is warm with three VMs, two succeeded and one failed (its reason
	// shown with the address replaced), and two runs; wave-2 never ran (no counts); wave-3
	// is running with one VM; wave-4 failed; wave-5 was cancelled; wave-6 has only a critical
	// condition, so it is not ready; the run wave-1-abc failed with 1 of 2 VMs succeeded.
	"mtv-states": {lists: []catList{
		{"forklift.konveyor.io", "v1beta1", "providers", []string{
			`{"metadata":{"name":"vcenter","namespace":"openshift-mtv"},"spec":{"type":"vsphere"},"status":{"phase":"Ready","conditions":[{"type":"ConnectionTestSucceeded","status":"True","category":"Required","message":"Connection test, succeeded."}]}}`,
			`{"metadata":{"name":"host","namespace":"openshift-mtv"},"spec":{"type":"openshift"},"status":{"phase":"Ready"}}`,
			`{"metadata":{"name":"broken","namespace":"openshift-mtv"},"spec":{"type":"ovirt"},"status":{"phase":"ConnectionFailed","conditions":[{"type":"ConnectionFailed","status":"True","category":"Critical","message":"dial tcp 10.1.1.1:443: refused"}]}}`}},
		{"forklift.konveyor.io", "v1beta1", "plans", []string{
			cplan("wave-1", "true", `{},{},{}`, ccond("Succeeded"), `,"migration":{"started":"2026-11-02T10:00:00Z","completed":"2026-11-02T11:00:00Z","vms":[`+mtvDone+`,`+mtvDone+`,`+mtvFail+`]}`),
			cplan("wave-2", "false", `{},{}`, ccond("Ready"), ""),
			cplan("wave-3", "false", `{}`, ccond("Executing"), `,"migration":{"started":"2026-11-03T10:00:00Z","vms":[`+mtvRun+`]}`),
			cplan("wave-4", "false", `{}`, ccond("Failed"), `,"migration":{"started":"2026-11-04T10:00:00Z","completed":"2026-11-04T10:30:00Z","vms":[`+mtvFail+`]}`),
			cplan("wave-5", "false", `{}`, ccond("Canceled"), ""),
			cplan("wave-6", "false", `{}`, `{"type":"VMNotFound","status":"True","category":"Critical","message":"VM vm-1 not found"}`, "")}},
		{"forklift.konveyor.io", "v1beta1", "migrations", []string{
			`{"metadata":{"name":"wave-1-abc","namespace":"openshift-mtv","creationTimestamp":"2026-11-02T09:59:00Z"},"spec":{"plan":{"name":"wave-1","namespace":"openshift-mtv"}},
			  "status":{"started":"2026-11-02T10:00:00Z","completed":"2026-11-02T11:00:00Z","conditions":[` + ccond("Failed") + `],"vms":[` + mtvDone + `,` + mtvFail + `]}}`,
			`{"metadata":{"name":"wave-1-def","namespace":"openshift-mtv"},"spec":{"plan":{"name":"wave-1","namespace":"openshift-mtv"}}}`}},
	}},
	// Operators. By hand: HyperConverged takes 4.21.17 from the CSV that has succeeded, not
	// the 4.21.16 one being replaced, and is Available; KubeVirt is Progressing with its
	// message; CDI is Degraded (Degraded beats Available being false); SSP is Unavailable;
	// ForkliftController has none of the three conditions, so no status. The kinds the
	// cluster does not serve (OADP, the descheduler) are Not installed, and the ones it serves
	// with no object are No instance. The odf CSV failed.
	"operator-states": {missing: []string{"dataprotectionapplications.oadp.openshift.io", "kubedeschedulers.operator.openshift.io"}, lists: []catList{
		{"hco.kubevirt.io", "v1beta1", "hyperconvergeds", []string{`{"metadata":{"name":"kubevirt-hyperconverged","namespace":"openshift-cnv"},"status":{"versions":[{"name":"operator","version":"4.21.16"}],
		  "conditions":[{"type":"Available","status":"True","message":"Reconcile completed successfully"},{"type":"Progressing","status":"False"},{"type":"Degraded","status":"False"},{"type":"Upgradeable","status":"True"}]}}`}},
		{"kubevirt.io", "v1", "kubevirts", []string{`{"metadata":{"name":"kubevirt-kubevirt-hyperconverged","namespace":"openshift-cnv"},"status":{"phase":"Deployed","observedKubeVirtVersion":"v1.7.0",
		  "conditions":[{"type":"Available","status":"True"},{"type":"Progressing","status":"True","message":"updating 10.1.2.3"},{"type":"Degraded","status":"False"}]}}`}},
		{"cdi.kubevirt.io", "v1beta1", "cdis", []string{`{"metadata":{"name":"cdi-kubevirt-hyperconverged"},"status":{"phase":"Deployed","observedVersion":"v1.64.0",
		  "conditions":[{"type":"Available","status":"False","message":"no replicas"},{"type":"Degraded","status":"True","message":"cdi-deployment is degraded"}]}}`}},
		{"ssp.kubevirt.io", "v1beta2", "ssps", []string{`{"metadata":{"name":"ssp-kubevirt-hyperconverged","namespace":"openshift-cnv"},"status":{"conditions":[{"type":"Available","status":"False"},{"type":"Progressing","status":"False"}]}}`}},
		{"forklift.konveyor.io", "v1beta1", "forkliftcontrollers", []string{`{"metadata":{"name":"forklift-controller","namespace":"openshift-mtv"},"status":{"conditions":[{"type":"Running","status":"True"},{"type":"Successful","status":"True"}]}}`}},
		{"networkaddonsoperator.network.kubevirt.io", "v1", "networkaddonsconfigs", nil},
		{"hostpathprovisioner.kubevirt.io", "v1beta1", "hostpathprovisioners", nil},
		{"nmstate.io", "v1", "nmstates", nil},
		{"operators.coreos.com", "v1alpha1", "clusterserviceversions", []string{
			ccsv("kubevirt-hyperconverged-operator.v4.21.17", "openshift-cnv", "4.21.17", "Succeeded"), ccsv("mtv-operator.v2.10.1", "openshift-mtv", "2.10.1", "Succeeded"),
			ccsv("kubevirt-hyperconverged-operator.v4.21.16", "openshift-cnv", "4.21.16", "Replacing"), ccsv("odf-operator.v4.21.0", "openshift-storage", "4.21.0", "Failed")}},
	}},
}
