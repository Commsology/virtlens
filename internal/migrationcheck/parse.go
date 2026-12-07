package migrationcheck

import (
	"bytes"
	"errors"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"

	"github.com/neil1taylor/virtlens/internal/xlsxguard"
)

// problem is an error whose text is written for the person who uploaded the file,
// so it is a sentence, with a capital letter and a full stop.
type problem string

func (p problem) Error() string { return string(p) }

// MaxVMs is the most VMs one file may list. maxSheetRows is the most rows read from
// any one sheet; a vDisk or vNetwork sheet has several rows for a VM.
const (
	MaxVMs       = 10000
	maxSheetRows = 100000
	// maxColumns is the most cells in one row of a sheet: an RVTools sheet has about a hundred columns.
	maxColumns = 2000
)

// maxUnzipped bounds what a workbook may expand to in memory, in all and in any
// one part: a small file can hold a million rows. It is also the per-part limit: excelize writes any worksheet or shared-strings part larger
// than that limit (16 MiB by default) to a temporary file, and nothing here may
// reach the disk.
const maxUnzipped = xlsxguard.MaxExpanded

// Parse reads an RVTools workbook held in memory: vInfo, vCPU, vMemory, vDisk and
// vNetwork, and vSnapshot and vUSB when the file has them. Columns are found by
// their heading, ignoring case, so a file from another RVTools version still
// reads. Nothing is written to disk.
func Parse(data []byte) (*File, error) {
	// The check comes first: the library holds an object for each string of the file
	// and reads every part whole, so it is never given a file the check refuses.
	if err := xlsxguard.Check(data); err != nil {
		if errors.Is(err, xlsxguard.ErrExpanded) {
			return nil, problem("The workbook is larger than 256 MiB once expanded, which is more than VirtLens reads. Export one vCenter at a time.")
		}
		return nil, problem(err.Error())
	}
	wb, err := excelize.OpenReader(bytes.NewReader(data), excelize.Options{UnzipSizeLimit: maxUnzipped, UnzipXMLSizeLimit: maxUnzipped})
	if err != nil {
		if strings.Contains(err.Error(), "unzip size") {
			return nil, problem("The workbook is larger than 256 MiB once expanded, which is more than VirtLens reads. Export one vCenter at a time.")
		}
		return nil, problem("The file is not an Excel workbook (.xlsx).")
	}
	defer func() { _ = wb.Close() }()

	sheets := map[string]string{} // lower-case sheet name -> name
	for _, n := range wb.GetSheetList() {
		sheets[strings.ToLower(n)] = n
	}
	info, ok := sheets["vinfo"]
	if !ok {
		return nil, problem("This is not an RVTools export: the workbook has no vInfo sheet.")
	}

	out := &File{}
	idx := newIndex()
	err = eachRow(wb, info, func(get getter) error {
		name := get("VM")
		if name == "" {
			return nil
		}
		if truthy(get("Template")) {
			out.Templates++
			return nil
		}
		if len(out.VMs) >= MaxVMs {
			return problem("The file lists more than 10 000 VMs. VirtLens reads at most 10 000 VMs from one file; export one vCenter or cluster at a time.")
		}
		v := VM{
			Name: name, PowerState: get("Powerstate"), BIOSUUID: get("SMBIOS UUID"), InstanceUUID: get("VM UUID"),
			OS: get("OS according to the configuration file"), OSTools: get("OS according to the VMware Tools"),
			PrimaryIP: get("Primary IP Address"),
			CPUs:      number(get("CPUs")), Sockets: Unknown, CoresPerSocket: Unknown, MemoryMiB: number(get("Memory")), DiskCount: number(get("Disks")),
			FTState: get("FT State"), ConsolidationNeeded: truthy(get("Consolidation Needed")), CBT: tristate(get("CBT")),
		}
		out.VMs = append(out.VMs, v)
		idx.add(len(out.VMs)-1, get)
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(out.VMs) == 0 && out.Templates == 0 {
		return nil, problem("The vInfo sheet lists no VMs.")
	}
	out.Sheets = append(out.Sheets, info)

	read := func(sheet string, fn func(v *VM, get getter)) error {
		name, ok := sheets[strings.ToLower(sheet)]
		if !ok {
			return nil
		}
		out.Sheets = append(out.Sheets, name)
		return eachRow(wb, name, func(get getter) error {
			if i, ok := idx.find(get); ok {
				fn(&out.VMs[i], get)
			}
			return nil
		})
	}
	steps := []struct {
		sheet string
		fn    func(v *VM, get getter)
	}{
		{"vCPU", func(v *VM, get getter) {
			if n := number(get("CPUs")); n != Unknown {
				v.CPUs = n
			}
			v.Sockets, v.CoresPerSocket = number(get("Sockets")), number(get("Cores p/s"))
			v.CPUHotAdd, v.CPUHotRemove = truthy(get("Hot Add")), truthy(get("Hot Remove"))
		}},
		{"vMemory", func(v *VM, get getter) {
			if n := number(get("Size MiB")); n != Unknown {
				v.MemoryMiB = n
			}
			v.MemoryHotAdd = truthy(get("Hot Add"))
		}},
		{"vDisk", func(v *VM, get getter) {
			v.Disks = append(v.Disks, Disk{Label: get("Disk"), CapacityMiB: number(get("Capacity MiB")), Raw: truthy(get("Raw")),
				Mode: get("Disk Mode"), Sharing: get("Sharing mode")})
		}},
		{"vNetwork", func(v *VM, get getter) {
			n := NIC{Label: get("NIC label"), Adapter: get("Adapter"), Network: get("Network"), MAC: get("Mac Address")}
			n.IPs = append(n.IPs, splitList(get("IPv4 Address")+","+get("IPv6 Address"))...)
			v.NICs = append(v.NICs, n)
		}},
		{"vSnapshot", func(v *VM, _ getter) { v.Snapshots++ }},
		{"vUSB", func(v *VM, _ getter) { v.USB++ }},
	}
	for _, s := range steps {
		if err := read(s.sheet, s.fn); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// getter returns the cell under a heading, trimmed, or "" when the sheet has no such column.
type getter func(heading string) string

// eachRow calls fn for every data row of a sheet, reading the sheet as a stream,
// and stops at the first error fn gives or at maxSheetRows rows.
func eachRow(wb *excelize.File, sheet string, fn func(get getter) error) error {
	rows, err := wb.Rows(sheet)
	if err != nil {
		return problem("The sheet " + sheet + " could not be read.")
	}
	defer func() { _ = rows.Close() }()
	var cols map[string]int
	n := 0
	for rows.Next() {
		if n++; n > maxSheetRows+1 {
			return problem("The sheet " + sheet + " has more than 100 000 rows, which is more than VirtLens reads.")
		}
		cells, err := rows.Columns(excelize.Options{RawCellValue: true})
		if err != nil {
			return problem("The sheet " + sheet + " could not be read.")
		}
		if len(cells) > maxColumns {
			return problem("The sheet " + sheet + " has more than 2 000 columns, which is more than VirtLens reads.")
		}
		if cols == nil {
			cols = map[string]int{}
			for i, h := range cells {
				if h = strings.ToLower(strings.TrimSpace(h)); h != "" {
					if _, dup := cols[h]; !dup {
						cols[h] = i
					}
				}
			}
			if sheetName := strings.ToLower(sheet); sheetName == "vinfo" {
				if _, ok := cols["vm"]; !ok {
					return problem("The vInfo sheet has no VM column.")
				}
			}
			continue
		}
		err = fn(func(h string) string {
			i, ok := cols[strings.ToLower(h)]
			if !ok || i >= len(cells) {
				return ""
			}
			return strings.TrimSpace(cells[i])
		})
		if err != nil {
			return err
		}
	}
	return rows.Error()
}

// index finds the VM a row of another sheet belongs to. RVTools repeats the
// VM's name, ID and UUID on every sheet. A name is a key only when it is unique,
// because two VMs may share one.
type index struct {
	byID, byUUID, byName map[string]int
	dupName              map[string]bool
}

func newIndex() *index {
	return &index{byID: map[string]int{}, byUUID: map[string]int{}, byName: map[string]int{}, dupName: map[string]bool{}}
}

func idKey(get getter) string {
	if id := get("VM ID"); id != "" {
		return get("VI SDK UUID") + "|" + id
	}
	return ""
}

func (x *index) add(i int, get getter) {
	if k := idKey(get); k != "" {
		x.byID[k] = i
	}
	if u := strings.ToLower(get("VM UUID")); u != "" {
		x.byUUID[get("VI SDK UUID")+"|"+u] = i
	}
	n := strings.ToLower(get("VM"))
	if _, seen := x.byName[n]; seen {
		x.dupName[n] = true
	}
	x.byName[n] = i
}

func (x *index) find(get getter) (int, bool) {
	if k := idKey(get); k != "" {
		if i, ok := x.byID[k]; ok {
			return i, true
		}
	}
	if u := strings.ToLower(get("VM UUID")); u != "" {
		if i, ok := x.byUUID[get("VI SDK UUID")+"|"+u]; ok {
			return i, true
		}
	}
	n := strings.ToLower(get("VM"))
	if i, ok := x.byName[n]; ok && !x.dupName[n] {
		return i, true
	}
	return 0, false
}

func truthy(s string) bool {
	switch strings.ToLower(s) {
	case "true", "1", "yes":
		return true
	}
	return false
}

// tristate is "True" or "False" for a cell that says so, and "" for a cell that does not.
func tristate(s string) string {
	switch strings.ToLower(s) {
	case "true", "1", "yes":
		return "True"
	case "false", "0", "no":
		return "False"
	}
	return ""
}

// number reads a whole number, or Unknown for an empty or unreadable cell.
func number(s string) int64 {
	s = strings.ReplaceAll(strings.TrimSpace(s), ",", "")
	if s == "" {
		return Unknown
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		return n
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return int64(f + 0.5)
	}
	return Unknown
}
