// Package drcover says, for each VM, what VirtLens can read of its disaster recovery and
// backup state beyond OADP: Regional DR's volume replication groups, Kasten's policies and restore
// points, and the components of IBM Cloud Backup and Recovery. The DR status report and the checks
// DR001 and DR002 both use it, so the report and the Health view cannot disagree.
//
// A kind the cluster does not serve is "not installed"; one that was refused or never captured is "not
// known". An object that exists is not proof that a VM can be recovered: the package reports the state it
// reads, with "not known" for what is absent, and never a recovery point objective.
package drcover

import (
	"sort"
	"strings"
	"time"

	"github.com/neil1taylor/virtlens/internal/backupcover"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// How far a product could be read on this cluster.
const (
	ProdNotInstalled = "Not installed"
	ProdRead         = "Read"
	ProdFound        = "Found"
	ProdNotKnown     = "Not known"
)

// Tools is what VirtLens reads and does not read, as a sentence.
const Tools = "VirtLens reads Regional DR's volume replication groups and volume replications on this cluster, Kasten's policies and restore points, " +
	"KubeVirt snapshots and OADP/Velero backups and schedules. It does not read the DRPlacementControl and DRPolicy objects (they are on the hub cluster), " +
	"IBM Cloud Backup and Recovery's protection groups and recovery points (they are kept in IBM's service), or anything of Veeam, Cohesity, Trilio or RackWare, " +
	"so a VM shown as having nothing may still be protected by one of them."

// HotPlug says what the disks read are: a disk added to a running VM lives in the instance's status, which VirtLens does not read for this.
const HotPlug = "VirtLens reads a VM's disks from its definition (its volumes and data volume templates), not the volumes hot-plugged into it while it runs (status.volumeStatus), so a hot-plugged disk is not judged."

// Proof says what a replication object is not.
const Proof = "A replication group that lists a VM's disk is not proof that the VM can be recovered, and VirtLens never states a recovery point objective: it shows the schedule interval and the time of the last sync."

// Product is one product's state for the whole cluster.
type Product struct {
	State string
	Why   string
	// Found are the namespaces IBM Cloud Backup and Recovery's components run in.
	Found []string
}

// Assessment is what one snapshot says about every VM.
type Assessment struct {
	Regional, Kasten, BRS Product
	OADP                  *backupcover.Assessment

	now       time.Time
	timeKnown bool
	limited   bool
	regional  *regionalIndex
	kasten    *kastenIndex
	clones    *cloneIndex
}

// Result is everything one VM's row says.
type Result struct {
	Regional Regional
	Kasten   Kasten
	BRS      string
	Clones   []Clone
	OADP     backupcover.Result
}

// Assess reads the snapshot once. It does not memoise on the snapshot: a health check calls it while the
// snapshot's memo is held.
func Assess(s *snapshot.Snapshot) *Assessment {
	a := &Assessment{now: s.TakenAt, timeKnown: !s.TakenAt.IsZero(), limited: !s.Scope.FullRead && len(s.Scope.Namespaces) > 0}
	a.OADP = backupcover.Assess(s)
	a.assessRegional(s)
	a.assessKasten(s)
	a.assessBRS(s)
	return a
}

// Of works out the row of the VM.
func (a *Assessment) Of(vm snapshot.Object) Result {
	r := Result{OADP: a.OADP.Of(vm)}
	r.Regional, r.Clones = a.regionalOf(vm)
	r.Kasten = a.kastenOf(vm)
	r.BRS = a.brsOf()
	return r
}

// unavailable says why a kind cannot be read, in the order that matters: a bundle that never listed it, a
// cluster that does not serve it, a user who may not list it. "" means it was read.
type unavailable int

const (
	readable unavailable = iota
	neverListed
	notServed
	refused
)

func availability(s *snapshot.Snapshot, id string) unavailable {
	switch {
	case s.IsUnread(id):
		return neverListed
	case s.IsMissing(id):
		return notServed
	case s.Refused(id):
		return refused
	}
	return readable
}

// parseTime reads an RFC 3339 time.
func parseTime(s string) (time.Time, bool) {
	t, err := time.Parse(time.RFC3339, s)
	return t, err == nil
}

// vmClaims names the claims a VM's volumes use: a claim volume's claim, a data volume volume's data volume (CDI
// gives its claim the data volume's name), and the data volume templates, which make claims of their own names.
func vmClaims(vm snapshot.Object) []string {
	var out []string
	seen := map[string]bool{}
	add := func(n string) {
		if n != "" && !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	for _, v := range vm.List("spec", "template", "spec", "volumes") {
		add(v.Str("persistentVolumeClaim", "claimName"))
		add(v.Str("dataVolume", "name"))
	}
	for _, t := range vm.List("spec", "dataVolumeTemplates") {
		add(t.Str("metadata", "name"))
	}
	return out
}

func key(ns, name string) string { return ns + "/" + name }

func sortedUnique(in []string) []string {
	sort.Strings(in)
	out := in[:0]
	for i, v := range in {
		if i == 0 || v != in[i-1] {
			out = append(out, v)
		}
	}
	return out
}

func joinNames(names []string) string { return strings.Join(names, ", ") }
