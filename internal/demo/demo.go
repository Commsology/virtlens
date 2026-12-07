// Package demo generates the seeded sample cluster used by demo mode.
package demo

// ClusterInfo identifies the cluster a Snapshot was read from.
type ClusterInfo struct {
	Name string
}

// Cluster returns the demo cluster's identity. It never changes between calls.
func Cluster() ClusterInfo {
	return ClusterInfo{Name: "demo-cluster"}
}
