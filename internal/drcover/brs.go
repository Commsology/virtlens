package drcover

import (
	"strings"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// What IBM Cloud Backup and Recovery says of one VM.
const (
	BRSNotFound   = "No component found"
	BRSNotVisible = "Not visible from the cluster"
	BRSUnknown    = "Not known"
)

// Where IBM's install puts its components (research/2026-11-20-t49-dr-and-backup-sources.md, reported by the lab
// chapter): the connector in the namespace IBM's install command names, the agent in brs-backup-agent-<guid>.
const (
	brsConnectorNamespace = "ibm-brs-data-source-connector"
	brsAgentPrefix        = "brs-backup-agent-"
)

// The protection groups, schedules and recovery points are kept in IBM's service. No object in the cluster says
// which VM a protection group covers, so a component found is never a coverage.
const brsNotVisible = "IBM Cloud Backup and Recovery keeps its protection groups, schedules and recovery points in IBM's service, so which VMs it covers is not visible from the cluster."

func (a *Assessment) assessBRS(s *snapshot.Snapshot) {
	switch availability(s, snapshot.ResPods) {
	case neverListed:
		a.BRS = Product{State: ProdNotKnown, Why: "IBM Cloud Backup and Recovery is not known: pods were not captured in this bundle, so its components are not known."}
		return
	case refused, notServed:
		a.BRS = Product{State: ProdNotKnown, Why: "IBM Cloud Backup and Recovery is not known: " + s.NotListedBecause(snapshot.ResPods, "your rights do not allow listing pods") + ", so its components are not known."}
		return
	}
	var found []string
	for _, p := range s.Of(snapshot.ResPods) {
		if ns := p.Str("metadata", "namespace"); ns == brsConnectorNamespace || strings.HasPrefix(ns, brsAgentPrefix) && len(ns) > len(brsAgentPrefix) {
			found = append(found, ns)
		}
	}
	found = sortedUnique(found)
	switch {
	case len(found) > 0:
		a.BRS = Product{State: ProdFound, Found: found,
			Why: "IBM Cloud Backup and Recovery has components on this cluster (pods in " + joinNames(found) + "). " + brsNotVisible}
	case a.limited:
		a.BRS = Product{State: ProdNotKnown, Why: "IBM Cloud Backup and Recovery is not known: its components run in namespaces outside your namespaces, so it is not known whether they are installed."}
	default:
		a.BRS = Product{State: ProdNotInstalled, Why: "No IBM Cloud Backup and Recovery component was found: no pod runs in " + brsConnectorNamespace + " or in a namespace starting " + brsAgentPrefix +
			", where IBM's install puts its connector and agent. A connector installed in another namespace would not be found."}
	}
}

func (a *Assessment) brsOf() string {
	switch a.BRS.State {
	case ProdFound:
		return BRSNotVisible
	case ProdNotInstalled:
		return BRSNotFound
	}
	return BRSUnknown
}
