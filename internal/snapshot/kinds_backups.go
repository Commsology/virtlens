package snapshot

// Kind ids of the Velero objects OADP keeps: the backups it made and the schedules
// that make them. The backup coverage report reads them.
const (
	ResVeleroBackups   = "backups.velero.io"
	ResVeleroSchedules = "schedules.velero.io"
)

// Velero keeps its objects in one namespace, the one OADP runs in, so a user who is
// not full-read reads none of them (the report says so). Like every registered
// kind these are part of the full-read check: a user who may not list them reads a
// snapshot of their own.
//
// Field names are cited from Velero's API types (pkg/apis/velero/v1, BackupSpec and
// ScheduleSpec), not seen on a cluster.
func init() {
	Register(Kind{Group: "velero.io", Version: "v1", Resource: "backups", Namespaced: true, Project: projectVeleroBackup})
	Register(Kind{Group: "velero.io", Version: "v1", Resource: "schedules", Namespaced: true, Project: projectVeleroSchedule})
}

// veleroSelection are the fields of a backup's spec that say what it selects, and
// where it was put. Hooks, volume locations, timeouts and the rest are not read.
var veleroSelection = []string{"storageLocation", "includedNamespaces", "excludedNamespaces", "includedResources", "excludedResources",
	"includedNamespaceScopedResources", "excludedNamespaceScopedResources", "labelSelector", "orLabelSelectors"}

// projectVeleroBackup keeps what a backup selects, its phase and times, its schedule and its
// storage location. It drops the free text (failure reason, errors), hooks, annotations and
// every other label.
func projectVeleroBackup(o Object) Object {
	out := map[string]any{}
	keepMeta(out, o, "name", "namespace", "creationTimestamp")
	keep(out, o, "metadata", "labels", "velero.io/schedule-name")
	keep(out, o, "metadata", "labels", "velero.io/storage-location")
	for _, k := range veleroSelection {
		keep(out, o, "spec", k)
	}
	for _, k := range []string{"phase", "startTimestamp", "completionTimestamp"} {
		keep(out, o, "status", k)
	}
	return Object(out)
}

// projectVeleroSchedule keeps the cron line, whether it is paused, what its template selects
// and the schedule's phase.
func projectVeleroSchedule(o Object) Object {
	out := map[string]any{}
	keepMeta(out, o, "name", "namespace", "creationTimestamp")
	keep(out, o, "spec", "schedule")
	keep(out, o, "spec", "paused")
	for _, k := range veleroSelection {
		keep(out, o, "spec", "template", k)
	}
	for _, k := range []string{"phase", "lastBackup"} {
		keep(out, o, "status", k)
	}
	return Object(out)
}
