// Package checkups reads the results of KubeVirt checkups (the kiagnose framework's network latency and storage
// checkups) and, only when the server is started with --enable-checkups, runs them. It is the one place VirtLens
// writes to a cluster (spec D11): the reading half imports nothing that can reach one.
package checkups

import "github.com/neil1taylor/virtlens/internal/snapshot"

// Kind names a checkup VirtLens can run.
type Kind string

// The checkups that can be run.
const (
	NetworkLatency Kind = "network-latency"
	Storage        Kind = "storage"
)

// The labels and note on every object a run makes. A run's objects are deleted only when they carry the managed-by
// value and the run's own id.
const (
	TypeLabel        = snapshot.CheckupTypeLabel
	ManagedByLabel   = snapshot.CheckupManagedByLabel
	ManagedByValue   = snapshot.CheckupManagedByValue
	RunLabel         = snapshot.CheckupRunLabel
	ImageAnnotation  = snapshot.CheckupImageAnnotation
	typeLabelLatency = "kubevirt-vm-latency"
	typeLabelStorage = "kubevirt-storage"
	titleLatency     = "Network latency"
	titleStorage     = "Storage"
)

// info is what is fixed about one kind of checkup, cited from its documentation (research/2026-11-21-t32-checkup-sources.md).
type info struct {
	kind           Kind
	title          string
	typeLabel      string // the value of kiagnose/checkup-type
	short          string // in the names of the objects a run makes
	serviceAccount string
	container      string
}

var kinds = []info{
	{NetworkLatency, titleLatency, typeLabelLatency, "latency", "vm-latency-checkup-sa", "vm-latency-checkup"},
	{Storage, titleStorage, typeLabelStorage, "storage", "storage-checkup-sa", "storage-checkup"},
}

func infoFor(k Kind) (info, bool) {
	for _, i := range kinds {
		if i.kind == k {
			return i, true
		}
	}
	return info{}, false
}

func infoForLabel(label string) (info, bool) {
	for _, i := range kinds {
		if i.typeLabel == label {
			return i, true
		}
	}
	return info{}, false
}
