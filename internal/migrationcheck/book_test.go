package migrationcheck_test

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"

	"github.com/xuri/excelize/v2"
)

// rvVM is one VMware VM as a test writes it into an RVTools workbook. Keys are
// RVTools' own column headings, so a mistake in a heading shows as a missing value.
type rvVM struct {
	info  map[string]string
	cpu   map[string]string
	mem   map[string]string
	disks []map[string]string
	nics  []map[string]string
	snaps int
	usb   int
}

// headings are read from the file the RVTools workbook export is checked against,
// so the test workbook has RVTools' real heading rows.
func headings(t testing.TB) map[string][]string {
	t.Helper()
	raw, err := os.ReadFile("../export/testdata/rvtools-headings.json")
	if err != nil {
		t.Fatal(err)
	}
	var h struct {
		Sheets map[string][]string `json:"sheets"`
	}
	if err := json.Unmarshal(raw, &h); err != nil {
		t.Fatal(err)
	}
	return h.Sheets
}

func vm(name string, kv ...string) *rvVM {
	v := &rvVM{info: map[string]string{"VM": name, "Powerstate": "poweredOn", "Template": "False", "VM ID": "vm-" + name},
		cpu: map[string]string{}, mem: map[string]string{}}
	for i := 0; i+1 < len(kv); i += 2 {
		v.info[kv[i]] = kv[i+1]
	}
	return v
}

func (v *rvVM) disk(label, mib string, kv ...string) *rvVM {
	d := map[string]string{"Disk": label, "Capacity MiB": mib, "Raw": "False", "Disk Mode": "persistent", "Sharing mode": "sharingNone"}
	for i := 0; i+1 < len(kv); i += 2 {
		d[kv[i]] = kv[i+1]
	}
	v.disks = append(v.disks, d)
	return v
}

func (v *rvVM) nic(mac string, ips ...string) *rvVM {
	n := map[string]string{"NIC label": "Network adapter 1", "Adapter": "Vmxnet3", "Network": "VM Network", "Mac Address": mac}
	if len(ips) > 0 {
		n["IPv4 Address"] = ips[0]
	}
	v.nics = append(v.nics, n)
	return v
}

func (v *rvVM) with(sheet string, kv ...string) *rvVM {
	m := v.cpu
	if sheet == "vMemory" {
		m = v.mem
	}
	for i := 0; i+1 < len(kv); i += 2 {
		m[kv[i]] = kv[i+1]
	}
	return v
}

// workbook writes the VMs as an RVTools workbook with every sheet RVTools has.
func workbook(t testing.TB, vms ...*rvVM) []byte {
	t.Helper()
	heads := headings(t)
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	rows := map[string][]map[string]string{}
	for _, v := range vms {
		key := map[string]string{"VM": v.info["VM"], "VM ID": v.info["VM ID"], "VM UUID": v.info["VM UUID"], "VI SDK UUID": "vc-1"}
		join := func(m map[string]string) map[string]string {
			out := map[string]string{}
			for k, x := range key {
				out[k] = x
			}
			for k, x := range m {
				out[k] = x
			}
			return out
		}
		info := join(v.info)
		rows["vInfo"] = append(rows["vInfo"], info)
		rows["vCPU"] = append(rows["vCPU"], join(v.cpu))
		rows["vMemory"] = append(rows["vMemory"], join(v.mem))
		for _, d := range v.disks {
			rows["vDisk"] = append(rows["vDisk"], join(d))
		}
		for _, n := range v.nics {
			rows["vNetwork"] = append(rows["vNetwork"], join(n))
		}
		for i := 0; i < v.snaps; i++ {
			rows["vSnapshot"] = append(rows["vSnapshot"], join(map[string]string{"Name": "snap"}))
		}
		for i := 0; i < v.usb; i++ {
			rows["vUSB"] = append(rows["vUSB"], join(map[string]string{"Device Type": "USB"}))
		}
	}
	first := true
	for _, sheet := range []string{"vInfo", "vCPU", "vMemory", "vDisk", "vNetwork", "vSnapshot", "vUSB"} {
		if first {
			_ = f.SetSheetName("Sheet1", sheet)
			first = false
		} else if _, err := f.NewSheet(sheet); err != nil {
			t.Fatal(err)
		}
		cols := heads[sheet]
		for c, h := range cols {
			cell, _ := excelize.CoordinatesToCellName(c+1, 1)
			_ = f.SetCellStr(sheet, cell, h)
		}
		for r, row := range rows[sheet] {
			for c, h := range cols {
				if v, ok := row[h]; ok {
					cell, _ := excelize.CoordinatesToCellName(c+1, r+2)
					_ = f.SetCellStr(sheet, cell, v)
				}
			}
		}
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
