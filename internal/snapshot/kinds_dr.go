package snapshot

// Kind ids of what Regional DR and Kasten leave in a cluster. The DR status report and the checks DR001 and
// DR002 read them.
const (
	ResVolumeReplicationGroups       = "volumereplicationgroups.ramendr.openshift.io"
	ResVolumeReplications            = "volumereplications.replication.storage.openshift.io"
	ResVolumeReplicationClasses      = "volumereplicationclasses.replication.storage.openshift.io"
	ResVolumeGroupReplications       = "volumegroupreplications.replication.storage.openshift.io"
	ResVolumeGroupReplicationClasses = "volumegroupreplicationclasses.replication.storage.openshift.io"
	ResKastenPolicies                = "policies.config.kio.kasten.io"
	ResKastenRestorePoints           = "restorepoints.apps.kio.kasten.io"
)

// Field names are cited from Ramen (api/v1alpha1), csi-addons (api/replication.storage/v1alpha1), ceph-csi
// (flattenMode is a key of a class's parameters) and Kasten's documentation, not seen on a cluster
// (research/2026-11-20-t49-dr-and-backup-sources.md). Like every registered kind these are part of the
// full-read check: a user who may not list one reads a snapshot of their own.
func init() {
	const (
		ramen       = "ramendr.openshift.io"
		replication = "replication.storage.openshift.io"
	)
	Register(Kind{Group: ramen, Version: "v1alpha1", Resource: "volumereplicationgroups", Namespaced: true, Project: projectVRG})
	Register(Kind{Group: replication, Version: "v1alpha1", Resource: "volumereplications", Namespaced: true, Project: projectVolumeReplication})
	Register(Kind{Group: replication, Version: "v1alpha1", Resource: "volumereplicationclasses", Project: projectReplicationClass})
	Register(Kind{Group: replication, Version: "v1alpha1", Resource: "volumegroupreplications", Namespaced: true, Project: projectVolumeGroupReplication})
	Register(Kind{Group: replication, Version: "v1alpha1", Resource: "volumegroupreplicationclasses", Project: projectReplicationClass})
	Register(Kind{Group: "config.kio.kasten.io", Version: "v1alpha1", Resource: "policies", Namespaced: true, Project: projectKastenPolicy})
	Register(Kind{Group: "apps.kio.kasten.io", Version: "v1alpha1", Resource: "restorepoints", Namespaced: true, Project: projectKastenRestorePoint})
}

// conditionFields are what a condition keeps: its message is free text that may quote a name or an address.
var conditionFields = []string{"type", "status", "reason"}

// projectVRG keeps the group's desired role and schedule, the namespaces it protects, its role and sync
// times, its conditions and, for each claim it lists, the claim's sync time and conditions. It drops the S3
// profiles, the selectors, the peer and storage identifiers, free text and every label and annotation.
func projectVRG(o Object) Object {
	out := map[string]any{}
	keepMeta(out, o, "name", "namespace", "creationTimestamp")
	keep(out, o, "spec", "replicationState")
	keep(out, o, "spec", "async", "schedulingInterval")
	keep(out, o, "spec", "protectedNamespaces")
	keep(out, o, "status", "state")
	keep(out, o, "status", "lastGroupSyncTime")
	copyList(out, o, []string{"status", "conditions"}, conditionFields...)
	var claims []any
	for _, c := range o.List("status", "protectedPVCs") {
		kept := map[string]any{}
		for _, k := range []string{"namespace", "name", "storageClassName", "lastSyncTime"} {
			keep(kept, c, k)
		}
		copyList(kept, c, []string{"conditions"}, conditionFields...)
		claims = append(claims, kept)
	}
	if claims != nil {
		setPath(out, claims, "status", "protectedPVCs")
	}
	return Object(out)
}

// projectVolumeReplication keeps the claim a replication is for, its class, its desired and current state,
// the time of its last sync and its conditions.
func projectVolumeReplication(o Object) Object {
	out := map[string]any{}
	keepMeta(out, o, "name", "namespace", "creationTimestamp")
	keep(out, o, "spec", "volumeReplicationClass")
	keep(out, o, "spec", "replicationState")
	keep(out, o, "spec", "dataSource", "kind")
	keep(out, o, "spec", "dataSource", "name")
	keep(out, o, "status", "state")
	keep(out, o, "status", "lastSyncTime")
	copyList(out, o, []string{"status", "conditions"}, conditionFields...)
	return Object(out)
}

// replicationParameters are the parameters of a replication class that say how it replicates. The others name
// a secret, a namespace and a Ceph cluster.
var replicationParameters = []string{"flattenMode", "mirroringMode", "schedulingInterval"}

// projectReplicationClass keeps a class's provisioner and the parameters that say how it replicates.
func projectReplicationClass(o Object) Object {
	out := map[string]any{}
	keepMeta(out, o, "name", "creationTimestamp")
	keep(out, o, "spec", "provisioner")
	for _, k := range replicationParameters {
		keep(out, o, "spec", "parameters", k)
	}
	return Object(out)
}

// projectVolumeGroupReplication keeps a group replication's two classes, its state and the claims it names.
func projectVolumeGroupReplication(o Object) Object {
	out := map[string]any{}
	keepMeta(out, o, "name", "namespace", "creationTimestamp")
	keep(out, o, "spec", "volumeGroupReplicationClassName")
	keep(out, o, "spec", "volumeReplicationClassName")
	keep(out, o, "spec", "replicationState")
	keep(out, o, "status", "state")
	keep(out, o, "status", "lastSyncTime")
	copyList(out, o, []string{"status", "conditions"}, conditionFields...)
	copyList(out, o, []string{"status", "persistentVolumeClaimsRefList"}, "name")
	return Object(out)
}

// projectKastenPolicy keeps what a policy selects, whether it is paused, the kind of each action and the
// name of an export's profile, and whether Kasten validated it. It drops the comment and the names of who
// made it, the retention, filters and the rest of each action.
func projectKastenPolicy(o Object) Object {
	out := map[string]any{}
	keepMeta(out, o, "name", "namespace", "creationTimestamp")
	keep(out, o, "spec", "frequency")
	keep(out, o, "spec", "paused")
	keep(out, o, "spec", "selector", "matchLabels")
	copyList(out, o, []string{"spec", "selector", "matchExpressions"}, "key", "operator", "values")
	var actions []any
	for _, a := range o.List("spec", "actions") {
		kept := map[string]any{}
		keep(kept, a, "action")
		keep(kept, a, "exportParameters", "profile", "name")
		actions = append(actions, kept)
	}
	if actions != nil {
		setPath(out, actions, "spec", "actions")
	}
	keep(out, o, "status", "validation")
	return Object(out)
}

// kastenAppLabels are the labels that say which application a restore point holds.
var kastenAppLabels = []string{"k10.kasten.io/appName", "k10.kasten.io/appNamespace", "k10.kasten.io/appType"}

// projectKastenRestorePoint keeps the application a restore point holds, its state and its times.
func projectKastenRestorePoint(o Object) Object {
	out := map[string]any{}
	keepMeta(out, o, "name", "namespace", "creationTimestamp")
	for _, k := range kastenAppLabels {
		keep(out, o, "metadata", "labels", k)
	}
	for _, k := range []string{"state", "actionTime", "scheduledTime"} {
		keep(out, o, "status", k)
	}
	return Object(out)
}
