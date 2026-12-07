package tables

import (
	"sort"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// mtvTable is "mtv" in data-model.md: the Migration Toolkit for Virtualization's
// plans, the runs of each plan and the providers they move VMs between.
func mtvTable() Table {
	return Table{
		ID:    "mtv",
		Title: "MTV plans",
		About: "One row per Migration Toolkit for Virtualization plan, migration run or provider. It shows what is set to move, how each run went and which platforms it moves between.",
		Columns: []Column{
			{Key: "name", Search: SearchText, Label: "Name", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The object's name.",
				Source:  "metadata.name of the plan, migration or provider.",
				Unknown: "Never. Every object has a name."},
			{Key: "kind", Label: "Kind", Type: TypeBadge, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "Plan (what to move), Migration (one run of a plan) or Provider (a source or target platform).",
				Source:  "Set by the resource the row is read from: Plan, Migration or Provider.",
				Unknown: "Never. Every row comes from one of those three."},
			{Key: "namespace", Search: SearchText, Label: "Namespace", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "The namespace of the object.",
				Source:  "metadata.namespace of the object.",
				Unknown: "Never. The objects are in a namespace."},
			{Key: "plan", Search: SearchText, Label: "Plan", Type: TypeLink, Default: true, Filter: FilterText, Sort: true, LinkTable: "mtv", LinkColumn: "name",
				Help:    "For a migration, the plan it runs.",
				Source:  "Migration row: spec.plan.name of the migration.",
				Unknown: "Always not known for a plan row and a provider row. For a migration, not known when it names no plan."},
			{Key: "source", Label: "Source provider", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "The provider the VMs are moved from.",
				Source:  "Plan row: spec.provider.source.name of the plan. Migration row: the same field of the plan it runs.",
				Unknown: "Not known for a provider row, for a migration whose plan is not found, and when the plan names no source."},
			{Key: "target", Label: "Target provider", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "The provider the VMs are moved to.",
				Source:  "Plan row: spec.provider.destination.name of the plan. Migration row: the same field of the plan it runs.",
				Unknown: "Not known for a provider row, for a migration whose plan is not found, and when the plan names no target."},
			{Key: "sourceType", Label: "Provider type", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "The source provider's type (vsphere, ovirt, openstack, ova, openshift...), or for a provider row its own. Empty when the provider could not be read.",
				Source:  "spec.type of the source Provider object, found by the name in the plan, in the namespace the plan gives or else the plan's own. A provider row shows its own spec.type.",
				Unknown: "Not known when the provider cannot be read or has no type, for a plan or migration that names no source, and for a migration whose plan is not found."},
			{Key: "vmCount", Label: "VMs", Type: TypeInt, Default: true, Filter: FilterRange, Sort: true,
				Help:    "VMs a plan names; VMs a migration has reached.",
				Source:  "Plan row: the number of entries in spec.vms. Migration row: the number of entries in status.vms.",
				Unknown: "Not known for a provider row, and for a migration that has no status.vms."},
			{Key: "phase", Label: "Phase", Type: TypeBadge, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "A plan or migration: Ready, Running, Succeeded, Failed, Canceled, or Not ready when a critical condition is true. A provider's own phase.",
				Source:  "Plan and migration: worked out from status.conditions that are True, in this order: Canceled, Failed, Succeeded, Executing (shown as Running), Ready; else Not ready when a true condition has the category Critical. Provider: status.phase.",
				Unknown: "Not known for a plan or migration when none of those conditions is true. Not known for a provider that has no phase."},
			{Key: "started", Label: "Started", Type: TypeTime, Default: true, Filter: FilterNone, Sort: true,
				Help:    "When the plan or the migration started.",
				Source:  "Plan row: status.migration.started. Migration row: status.started.",
				Unknown: "Not known for a provider row, and when the plan or migration has not started or the time cannot be read."},
			{Key: "completed", Label: "Completed", Type: TypeTime, Default: true, Filter: FilterNone, Sort: true,
				Help:    "When the plan or the migration finished.",
				Source:  "Plan row: status.migration.completed. Migration row: status.completed.",
				Unknown: "Not known for a provider row, and while it has not finished or the time cannot be read."},
			{Key: "warm", Label: "Warm", Type: TypeBadge, Filter: FilterEnum, Sort: true,
				Help:    "Yes when the plan copies the disks while the VM still runs and cuts over at the end.",
				Source:  "spec.warm of the plan, shown as Yes or No. A migration row uses the plan it runs.",
				Unknown: "Not known for a provider row and for a migration whose plan is not found."},
			{Key: "succeeded", Label: "VMs succeeded", Type: TypeInt, Default: true, Filter: FilterRange, Sort: true,
				Help:    "VMs that finished. Empty for a plan that has not been run, which is not the same as none.",
				Source:  "Counts the VM entries with a condition of type Succeeded that is True. Plan row: status.migration.vms. Migration row: status.vms.",
				Unknown: "Not known for a provider row and when the object has no VM entries."},
			{Key: "failed", Label: "VMs failed", Type: TypeInt, Default: true, Filter: FilterRange, Sort: true,
				Help:    "VMs that failed, or that have an error.",
				Source:  "Counts the VM entries that have an error field or a condition of type Failed that is True. Plan row: status.migration.vms. Migration row: status.vms.",
				Unknown: "Not known for a provider row and when the object has no VM entries."},
			{Key: "migrations", Label: "Runs", Type: TypeInt, Filter: FilterRange, Sort: true,
				Help:    "Migration objects the plan has.",
				Source:  "Worked out by VirtLens: the number of Migration objects whose spec.plan names the plan.",
				Unknown: "Not known for a migration row and a provider row. For a plan, not known when the Migration objects could not be read."},
			{Key: "message", Label: "Message", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "Says to see the plan in the console when a VM failed or a critical condition is true. The reasons themselves are not stored: they name VMware VMs, datastores and hosts.",
				Source:  "Fixed text that points to the plan in the console. It is shown when a VM entry has an error, or when a condition with the category Critical, Error or Warn is True.",
				Unknown: "Not known when there is no such VM error or condition."},
			{Key: "conditions", Label: "Conditions", Type: TypeString, Filter: FilterText, Sort: true,
				Help:    "The conditions of the object, as type=status.",
				Source:  "type and status of each entry of status.conditions, in order.",
				Unknown: "Not known when the object has no conditions."},
		},
		Needs: snapshot.ResMTVPlans,
		Also:  []string{snapshot.ResMTVMigrations, snapshot.ResProviders},
		Rows:  mtvRows,
	}
}

// mtvPhase is what a plan or migration is doing, from the conditions that are true.
func mtvPhase(o snapshot.Object) Cell {
	isTrue := map[string]bool{}
	critical := false
	for _, c := range o.List("status", "conditions") {
		if c.Str("status") != "True" {
			continue
		}
		isTrue[c.Str("type")] = true
		if c.Str("category") == "Critical" {
			critical = true
		}
	}
	switch {
	case isTrue["Canceled"]:
		return "Canceled"
	case isTrue["Failed"]:
		return "Failed"
	case isTrue["Succeeded"]:
		return "Succeeded"
	case isTrue["Executing"]:
		return "Running"
	case isTrue["Ready"]:
		return "Ready"
	case critical:
		return "Not ready"
	}
	return nil
}

// mtvDetails is the one message the table gives for a plan or run that has a problem. The
// collector does not store the reasons: they name VMware VMs, datastores and hosts.
const mtvDetails = "see the MTV plan in the console for details"

// mtvVMOutcome counts the VMs that succeeded and failed, and says whether any failed with
// an error. Both counts are not known when the object has no VM statuses.
func mtvVMOutcome(vms []snapshot.Object) (succeeded, failed Cell, errored bool) {
	if vms == nil {
		return nil, nil, false
	}
	ok, bad := int64(0), int64(0)
	for _, vm := range vms {
		isFailed := vm.Has("error")
		errored = errored || isFailed
		for _, c := range vm.List("conditions") {
			if c.Str("status") != "True" {
				continue
			}
			switch c.Str("type") {
			case "Succeeded":
				ok++
			case "Failed":
				isFailed = true
			}
		}
		if isFailed {
			bad++
		}
	}
	return ok, bad, errored
}

// mtvMessage points at the console when a VM failed with an error or a critical, error or
// warning condition is true; otherwise there is nothing to say.
func mtvMessage(o snapshot.Object, errored bool) Cell {
	for _, c := range o.List("status", "conditions") {
		switch c.Str("category") {
		case "Critical", "Error", "Warn":
			if c.Str("status") == "True" {
				errored = true
			}
		}
	}
	if errored {
		return mtvDetails
	}
	return nil
}

func mtvRows(s *snapshot.Snapshot) []Row {
	if s == nil {
		return nil
	}
	ref := func(ns, name string) string { return ns + "/" + name }
	providerType := map[string]string{}
	for _, p := range s.Of(snapshot.ResProviders) {
		providerType[ref(p.Str("metadata", "namespace"), p.Str("metadata", "name"))] = p.Str("spec", "type")
	}
	plans := map[string]snapshot.Object{}
	for _, p := range s.Of(snapshot.ResMTVPlans) {
		plans[ref(p.Str("metadata", "namespace"), p.Str("metadata", "name"))] = p
	}
	runs := map[string]int{}
	for _, m := range s.Of(snapshot.ResMTVMigrations) {
		runs[ref(firstNonEmpty(m.Str("spec", "plan", "namespace"), m.Str("metadata", "namespace")), m.Str("spec", "plan", "name"))]++
	}
	runsKnown := !s.IsMissing(snapshot.ResMTVMigrations) && !s.Refused(snapshot.ResMTVMigrations)
	blank := func() map[string]Cell {
		c := map[string]Cell{}
		for _, k := range []string{"plan", "source", "target", "sourceType", "vmCount", "phase", "started", "completed", "warm", "succeeded", "failed", "migrations", "message", "conditions"} {
			c[k] = nil
		}
		return c
	}
	// providerFields fills the source, target and provider type of a plan's row,
	// and of the rows of its runs.
	providerFields := func(c map[string]Cell, plan snapshot.Object) {
		src, dst := plan.Map("spec", "provider", "source"), plan.Map("spec", "provider", "destination")
		c["source"], c["target"] = nilIfEmpty(src.Str("name")), nilIfEmpty(dst.Str("name"))
		if t, ok := providerType[ref(firstNonEmpty(src.Str("namespace"), plan.Str("metadata", "namespace")), src.Str("name"))]; ok {
			c["sourceType"] = nilIfEmpty(t)
		}
		c["warm"] = yesOrNo(plan.Map("spec")["warm"] == true)
	}
	var planRows, runRows, providerRows []Row
	for _, p := range s.Of(snapshot.ResMTVPlans) {
		ns, name := p.Str("metadata", "namespace"), p.Str("metadata", "name")
		c := blank()
		c["name"], c["kind"], c["namespace"] = name, "Plan", ns
		providerFields(c, p)
		c["vmCount"] = int64(len(p.List("spec", "vms")))
		c["phase"], c["conditions"] = mtvPhase(p), conditionText(p)
		c["started"], c["completed"] = timeCell(p.Str("status", "migration", "started")), timeCell(p.Str("status", "migration", "completed"))
		succeeded, failed, errored := mtvVMOutcome(p.List("status", "migration", "vms"))
		c["succeeded"], c["failed"], c["message"] = succeeded, failed, mtvMessage(p, errored)
		if runsKnown {
			c["migrations"] = int64(runs[ref(ns, name)])
		}
		planRows = append(planRows, Row{ID: "Plan/" + ns + "/" + name, Cells: c})
	}
	for _, m := range s.Of(snapshot.ResMTVMigrations) {
		ns, name := m.Str("metadata", "namespace"), m.Str("metadata", "name")
		c := blank()
		c["name"], c["kind"], c["namespace"] = name, "Migration", ns
		planName := m.Str("spec", "plan", "name")
		c["plan"] = nilIfEmpty(planName)
		if p, ok := plans[ref(firstNonEmpty(m.Str("spec", "plan", "namespace"), ns), planName)]; ok {
			providerFields(c, p)
		}
		vms := m.List("status", "vms")
		if vms != nil {
			c["vmCount"] = int64(len(vms))
		}
		c["phase"], c["conditions"] = mtvPhase(m), conditionText(m)
		c["started"], c["completed"] = timeCell(m.Str("status", "started")), timeCell(m.Str("status", "completed"))
		succeeded, failed, errored := mtvVMOutcome(vms)
		c["succeeded"], c["failed"], c["message"] = succeeded, failed, mtvMessage(m, errored)
		runRows = append(runRows, Row{ID: "Migration/" + ns + "/" + name, Cells: c})
	}
	for _, p := range s.Of(snapshot.ResProviders) {
		ns, name := p.Str("metadata", "namespace"), p.Str("metadata", "name")
		c := blank()
		c["name"], c["kind"], c["namespace"] = name, "Provider", ns
		c["sourceType"], c["phase"] = nilIfEmpty(p.Str("spec", "type")), nilIfEmpty(p.Str("status", "phase"))
		c["conditions"], c["message"] = conditionText(p), mtvMessage(p, false)
		providerRows = append(providerRows, Row{ID: "Provider/" + ns + "/" + name, Cells: c})
	}
	var rows []Row
	for _, part := range [][]Row{planRows, runRows, providerRows} {
		sort.SliceStable(part, func(i, j int) bool { return part[i].ID < part[j].ID })
		rows = append(rows, part...)
	}
	return rows
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
