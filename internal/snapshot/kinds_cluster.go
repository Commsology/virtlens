package snapshot

// Kind ids of the two objects that name the cluster: the Infrastructure object
// (its name and API address) and the ClusterVersion object (its cluster ID and
// OpenShift version). The export's Summary and Cluster sheets, and the cluster
// name on every exported row, read them.
const (
	ResInfrastructures = "infrastructures.config.openshift.io"
	ResClusterVersions = "clusterversions.config.openshift.io"
)

// Like every registered kind, each is part of the full-read check: a user who
// may not list one reads a snapshot of their own, and the export names the
// cluster from the console address instead.
func init() {
	Register(Kind{Group: "config.openshift.io", Version: "v1", Resource: "infrastructures", Project: projectInfrastructure})
	Register(Kind{Group: "config.openshift.io", Version: "v1", Resource: "clusterversions", Project: projectClusterVersion})
}

// projectInfrastructure keeps the object's name and the three status fields the
// export reads: the infrastructure name, the API address and the platform.
func projectInfrastructure(o Object) Object {
	out := map[string]any{}
	copyPath(out, o, "metadata", "name")
	copyPath(out, o, "status", "infrastructureName")
	copyPath(out, o, "status", "apiServerURL")
	copyPath(out, o, "status", "platformStatus", "type")
	return Object(out)
}

// projectClusterVersion keeps the cluster ID and the version the cluster is
// moving to or has reached.
func projectClusterVersion(o Object) Object {
	out := map[string]any{}
	copyPath(out, o, "metadata", "name")
	copyPath(out, o, "spec", "clusterID")
	copyPath(out, o, "status", "desired", "version")
	var history []any
	for _, h := range o.List("status", "history") {
		e := map[string]any{}
		for _, k := range []string{"state", "version"} {
			if v, ok := h[k]; ok {
				e[k] = v
			}
		}
		history = append(history, e)
	}
	if history != nil {
		setPath(out, history, "status", "history")
	}
	return Object(out)
}
