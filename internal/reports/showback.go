package reports

import (
	"math"
	"sort"
	"strings"

	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

func showbackTable() tables.Table {
	return tables.Table{
		ID:    Showback,
		Title: "Showback",
		About: "One row is one namespace. The table adds up the VMs, vCPUs, memory and provisioned storage of the namespace so that its allocation can be shared out to the team that owns it. It shows what is allocated, not what was used.",
		Columns: []tables.Column{
			{Key: "namespace", Label: "Namespace", Type: tables.TypeLink, Default: true, Filter: tables.FilterText, Sort: true,
				LinkTable: "vms", LinkColumn: "namespace", Help: "Opens the namespace's VMs in the VMs table.",
				Source: "The namespace column of the VMs table; VMs are grouped by it.", Unknown: "Never. Every VM has a namespace, and a row exists only for a namespace that has a VM."},
			{Key: "vms", Label: "VMs", Type: tables.TypeInt, Default: true, Filter: tables.FilterRange, Sort: true,
				Help:   "Every VM in the namespace, in any state.",
				Source: "Count of the rows of the VMs table in the namespace.", Unknown: "Never. It is a count of the VMs listed."},
			{Key: "vmsRunning", Label: "Running VMs", Type: tables.TypeInt, Default: true, Filter: tables.FilterRange, Sort: true,
				Help:   "VMs that are running, migrating or paused. Each holds its vCPUs and memory on a node.",
				Source: "Count of the VMs in the namespace whose status in the VMs table is Running, Migrating or Paused.", Unknown: "Never. It is a count, and a VM with no status is not counted."},
			{Key: "vcpus", Label: "vCPUs", Type: tables.TypeInt, Default: true, Filter: tables.FilterRange, Sort: true,
				Help:   "The vCPUs of the VMs that hold an instance. A stopped VM holds none. Empty when one of them has no known vCPUs: a total that left one out would read as the whole.",
				Source: "Sum of the vCPUs column of the VMs table over the VMs of the namespace that are Running, Migrating or Paused.", Unknown: "A dash when one of those VMs has no known vCPUs; a total that left one out would read as the whole."},
			{Key: "vcpusUnknownVMs", Label: "VMs with no vCPU figure", Type: tables.TypeInt, Default: true, Filter: tables.FilterRange, Sort: true,
				Help:   "How many VMs that hold an instance have no known vCPUs, which is why a namespace's vCPUs may be empty.",
				Source: "Count of the VMs of the namespace that are Running, Migrating or Paused and have no value in the vCPUs column of the VMs table.", Unknown: "Never. It is a count, and 0 means every such VM has a figure."},
			{Key: "memory", Label: "Memory", Type: tables.TypeBytes, Unit: "bytes", Default: true, Filter: tables.FilterRange, Sort: true,
				Help:   "The guest memory of the VMs that hold an instance. Empty when one of them has no known memory.",
				Source: "Sum of the memory column of the VMs table over the VMs of the namespace that are Running, Migrating or Paused.", Unknown: "A dash when one of those VMs has no known memory."},
			{Key: "storage", Label: "Provisioned storage", Type: tables.TypeBytes, Unit: "bytes", Default: true, Filter: tables.FilterRange, Sort: true,
				Help:   "The provisioned storage of every VM in the namespace, as the VMs table works it out. Empty when any VM's is not known: a total that left one out would read as the whole.",
				Source: "Sum of the provisioned storage column of the VMs table over every VM of the namespace.", Unknown: "A dash when any VM of the namespace has no known provisioned storage."},
			{Key: "storageUnknownVMs", Label: "VMs with no storage figure", Type: tables.TypeInt, Default: true, Filter: tables.FilterRange, Sort: true,
				Help:   "How many VMs' provisioned storage is not known, which is why a namespace's storage may be empty.",
				Source: "Count of the VMs of the namespace with no value in the provisioned storage column of the VMs table.", Unknown: "Never. It is a count, and 0 means every VM has a figure."},
		},
		Needs: snapshot.ResVMs,
		Rows:  showbackRows,
		Note:  func(s *snapshot.Snapshot) string { return scopeOf(s) },
	}
}

func showbackRows(s *snapshot.Snapshot) []tables.Row {
	if s == nil {
		return nil
	}
	type tally struct {
		vms, running, vcpus, memory, storage, noStorage, noVCPUs int64
		memoryKnown                                              bool
	}
	by := map[string]*tally{}
	var order []string
	for _, r := range vmRows(s) {
		ns := str(r.Cells["namespace"])
		t := by[ns]
		if t == nil {
			t = &tally{memoryKnown: true}
			by[ns] = t
			order = append(order, ns)
		}
		t.vms++
		if holdsInstance(str(r.Cells["status"])) {
			t.running++
			if vc, ok := num(r.Cells["vcpus"]); ok {
				t.vcpus += vc
			} else {
				t.noVCPUs++
			}
			if m, ok := num(r.Cells["memory"]); ok {
				t.memory += m
			} else {
				t.memoryKnown = false
			}
		}
		if st, ok := num(r.Cells["storage"]); ok {
			t.storage += st
		} else {
			t.noStorage++
		}
	}
	sort.Strings(order)
	rows := make([]tables.Row, 0, len(order))
	for _, ns := range order {
		t := by[ns]
		c := map[string]tables.Cell{"namespace": ns, "vms": t.vms, "vmsRunning": t.running, "vcpus": nil, "vcpusUnknownVMs": t.noVCPUs, "memory": nil, "storage": nil, "storageUnknownVMs": t.noStorage}
		if t.noVCPUs == 0 {
			c["vcpus"] = t.vcpus
		}
		if t.memoryKnown {
			c["memory"] = t.memory
		}
		if t.noStorage == 0 {
			c["storage"] = t.storage
		}
		rows = append(rows, tables.Row{ID: ns, Cells: c})
	}
	return rows
}

// Amounts is what the rates make of each namespace's current allocation.
type Amounts struct {
	Currency string   `json:"currency"`
	Rows     []Amount `json:"rows"`
	Total    *float64 `json:"total"`
	Note     string   `json:"note"`
}

// Amount is one namespace's. A part is nil when its rate was not given or its
// quantity is not known, and the total is nil when any part that has a rate is.
type Amount struct {
	Namespace string   `json:"namespace"`
	VCPU      *float64 `json:"vcpu"`
	Memory    *float64 `json:"memory"`
	Storage   *float64 `json:"storage"`
	Total     *float64 `json:"total"`
}

const amountsNote = "An estimate for one month at the allocation shown now, from the unit rates entered. It is not a bill: nothing here knows what was used or when."

func buildShowback(s *snapshot.Snapshot, given Rates) Report {
	rows := showbackRows(s)
	var vms, vcpus, noVCPUs, mem, storage, noStorage int64
	memKnown := true
	for _, r := range rows {
		n, _ := num(r.Cells["vms"])
		vms += n
		if n, ok := num(r.Cells["vcpus"]); ok {
			vcpus += n
		}
		n, _ = num(r.Cells["vcpusUnknownVMs"])
		noVCPUs += n
		if m, ok := num(r.Cells["memory"]); ok {
			mem += m
		} else {
			memKnown = false
		}
		if st, ok := num(r.Cells["storage"]); ok {
			storage += st
		}
		n, _ = num(r.Cells["storageUnknownVMs"])
		noStorage += n
	}
	scope := ""
	if scopeOf(s) != "" {
		scope = "In the namespaces you can read."
	}
	var cards []Card
	switch why := vmsUnreadable(s); {
	case why != "":
		cards = []Card{
			unknownCard("namespaces", "Namespaces with VMs", why),
			unknownCard("vms", "VMs", why),
			unknownCard("vcpus", "vCPUs of running VMs", why),
			unknownCard("memory", "Memory of running VMs", why),
			unknownCard("storage", "Provisioned storage", why),
		}
	default:
		cards = []Card{
			{ID: "namespaces", Label: "Namespaces with VMs", Value: known(len(rows)), Note: scope},
			{ID: "vms", Label: "VMs", Value: i64(vms), Note: scope},
		}
		if noVCPUs == 0 {
			cards = append(cards, Card{ID: "vcpus", Label: "vCPUs of running VMs", Value: i64(vcpus), Note: scope})
		} else {
			cards = append(cards, unknownCard("vcpus", "vCPUs of running VMs", plural(int(noVCPUs), "running VM has", "running VMs have")+" no known vCPUs, so no total is given."))
		}
		if memKnown {
			cards = append(cards, Card{ID: "memory", Label: "Memory of running VMs", Unit: "bytes", Value: i64(mem), Note: scope})
		} else {
			cards = append(cards, unknownCard("memory", "Memory of running VMs", "A running VM has no known memory."))
		}
		if noStorage == 0 {
			note := scope
			if n := leftOutVMs(s); n > 0 {
				note = strings.TrimSpace(note + " " + plural(n, "VM has", "VMs have") + " disks of a kind with no readable size (container disk, host disk), which are not in this total.")
			}
			cards = append(cards, Card{ID: "storage", Label: "Provisioned storage", Unit: "bytes", Value: i64(storage), Note: note})
		} else {
			cards = append(cards, unknownCard("storage", "Provisioned storage", plural(int(noStorage), "VM has", "VMs have")+" no known storage, so no total is given."))
		}
	}
	r := Report{Summary: Summary{Cards: cards, Lists: []List{}}}
	rates := effectiveRates(given)
	r.Rates = &RatesView{Currency: rates.Currency, VCPUMonth: rates.VCPUMonth, MemoryGiBMonth: rates.MemoryGiBMonth, StorageGiBMonth: rates.StorageGiBMonth, CurrencyRule: PublishedCurrencyRule()}
	if rates.VCPUMonth != nil || rates.MemoryGiBMonth != nil || rates.StorageGiBMonth != nil {
		r.Amounts = amountsOf(rows, rates)
		if n := leftOutVMs(s); n > 0 {
			r.Amounts.Note += " Storage amounts leave out " + plural(n, "VM's disk", "VMs' disks") + " of a kind with no readable size."
		}
	}
	return r
}

// leftOutVMs counts the VMs whose provisioned storage is known but leaves out a volume whose size cannot be read.
func leftOutVMs(s *snapshot.Snapshot) int {
	n := 0
	for _, r := range vmRows(s) {
		if _, ok := num(r.Cells["storage"]); ok && r.Cells["storageUncounted"] == "Yes" {
			n++
		}
	}
	return n
}

// effectiveRates takes the request's rates where it gives any, else the
// configured ones. A request that gives a currency but no rate keeps the
// configured rates under its currency.
func effectiveRates(given Rates) Rates {
	cfg := Current().Rates
	if given.VCPUMonth == nil && given.MemoryGiBMonth == nil && given.StorageGiBMonth == nil {
		if given.Currency != "" {
			cfg.Currency = given.Currency
		}
		return cfg
	}
	return given
}

func round2(v float64) *float64 { r := math.Round(v*100) / 100; return &r }

func amountsOf(rows []tables.Row, rates Rates) *Amounts {
	a := &Amounts{Currency: strings.TrimSpace(rates.Currency), Rows: []Amount{}, Note: amountsNote}
	var grand float64
	grandKnown := true
	for _, r := range rows {
		am := Amount{Namespace: str(r.Cells["namespace"])}
		var total float64
		totalKnown := true
		part := func(rate *float64, qty float64, haveQty bool) *float64 {
			if rate == nil {
				return nil
			}
			if !haveQty {
				totalKnown = false
				return nil
			}
			total += qty * *rate
			return round2(qty * *rate)
		}
		vc, vcOK := num(r.Cells["vcpus"])
		am.VCPU = part(rates.VCPUMonth, float64(vc), vcOK)
		m, mOK := num(r.Cells["memory"])
		am.Memory = part(rates.MemoryGiBMonth, float64(m)/float64(1<<30), mOK)
		st, sOK := num(r.Cells["storage"])
		am.Storage = part(rates.StorageGiBMonth, float64(st)/float64(1<<30), sOK)
		if totalKnown {
			am.Total = round2(total)
			grand += total
		} else {
			grandKnown = false
		}
		a.Rows = append(a.Rows, am)
	}
	if grandKnown {
		a.Total = round2(grand)
	}
	return a
}
