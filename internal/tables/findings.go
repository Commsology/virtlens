package tables

import (
	"strings"

	"github.com/neil1taylor/virtlens/internal/health"
	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// HealthOf is the health result for the snapshot, computed once for it.
func HealthOf(s *snapshot.Snapshot) health.Result {
	return s.Memo("health", func() any { return health.Run(s) }).(health.Result)
}

func refLabel(r health.ObjectRef) string {
	if r.Namespace == "" {
		return r.Name
	}
	return r.Namespace + "/" + r.Name
}

// findingsTable is "findings": one row per health finding, worst first. The
// RVTools layout writes it as vHealth.
func findingsTable() Table {
	return Table{
		ID:      "findings",
		Title:   "Health findings",
		About:   "One row per health finding that VirtLens's checks raise about the cluster, worst first. It says what is wrong or at risk, what it costs and what to do about it.",
		RVSheet: "vHealth",
		Columns: []Column{
			{Key: "severity", Label: "Severity", RVToolsName: "Message type", Type: TypeBadge, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "error, warning or info. An error means something does not work or will not start; a warning, something at risk; info, something to tune.",
				Source:  "Set by the check that raised the finding.",
				Unknown: "Never. Every check gives its finding a severity."},
			{Key: "check", Label: "Check", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "The ID of the rule that found it, such as VM004.",
				Source:  "The ID of the check that raised the finding.",
				Unknown: "Never. Every finding comes from a check."},
			{Key: "kind", Label: "Type", Type: TypeBadge, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "What the finding is about: vm, node, storage, network, snapshot or platform.",
				Source:  "Set by the check that raised the finding.",
				Unknown: "Never. Every check says what kind of object it is about."},
			{Key: "namespace", Label: "Namespace", RVToolsName: "", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "The namespace of the object. Empty for a finding about a set of objects, which lists them under Related.",
				Source:  "The namespace of the object the check names.",
				Unknown: "Not known for a finding about a set of objects, and for an object that is not in a namespace."},
			{Key: "object", Label: "Object", RVToolsName: "Name", Type: TypeLink, Default: true, Filter: FilterText, Sort: true, LinkKindColumn: "objectKind",
				Help:    "The object the finding is about. Opens it in its table, which depends on its kind: a VM opens its page, a node the Nodes table. Not a link when no table lists that kind (a firing alert). Empty for a finding about a set of objects.",
				Source:  "The name of the object the check names.",
				Unknown: "Not known for a finding about a set of objects."},
			{Key: "objectKind", Label: "Object kind", Type: TypeString, Filter: FilterEnum, Sort: true,
				Help:    "The Kubernetes kind of the object, such as VirtualMachine, Node or PersistentVolumeClaim.",
				Source:  "The Kubernetes kind of the object the check names.",
				Unknown: "Not known for a finding about a set of objects."},
			{Key: "message", Label: "What", RVToolsName: "Message", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "What is the matter.",
				Source:  "Written by the check that raised the finding.",
				Unknown: "Never. Every check writes what is the matter."},
			{Key: "impact", Label: "Impact", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "What it costs if it is left.",
				Source:  "Written by the check that raised the finding.",
				Unknown: "Never. Every check writes what it costs."},
			{Key: "fix", Label: "Fix", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "What to do about it.",
				Source:  "Written by the check that raised the finding.",
				Unknown: "Never. Every check writes what to do."},
			{Key: "related", Label: "Related", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "Other objects the finding concerns: the VMs of a fleet line, or the others in a conflict.",
				Source:  "The other objects the check names, as namespace/name, joined with commas.",
				Unknown: "Not known when the finding names no other object."},
			{Key: "docUrl", Label: "Documentation", Type: TypeURL, Filter: FilterNone, Sort: false,
				Help:    "The KubeVirt alert runbook or user guide page for the fix.",
				Source:  "The documentation address the check names.",
				Unknown: "Not known when the check names none."},
		},
		Rows: func(s *snapshot.Snapshot) []Row {
			res := HealthOf(s)
			rows := make([]Row, 0, len(res.Findings))
			for _, f := range res.Findings {
				var related []string
				for _, r := range f.Related {
					related = append(related, refLabel(r))
				}
				c := map[string]Cell{
					"severity": string(f.Severity), "check": f.CheckID, "kind": f.Kind,
					"namespace": nilIfEmpty(f.Object.Namespace), "object": nilIfEmpty(f.Object.Name), "objectKind": nilIfEmpty(f.Object.Kind),
					"message": f.Message, "impact": f.Impact, "fix": f.Fix,
					"related": nilIfEmpty(strings.Join(related, ", ")), "docUrl": nilIfEmpty(f.DocURL),
				}
				rows = append(rows, Row{ID: f.ID(), Cells: c})
			}
			return rows
		},
		// What could not be checked is said in the table's own note, so an empty
		// table is never read as a healthy cluster.
		Note: func(s *snapshot.Snapshot) string { return strings.Join(HealthOf(s).Notices, " ") },
	}
}
