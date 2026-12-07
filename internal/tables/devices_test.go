package tables_test

import (
	"strings"
	"testing"

	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

const idKubeVirts = "kubevirts.kubevirt.io"

type devSnap struct {
	vms, vmis, kubevirts, nads []string
	refused                    []string
}

func (d devSnap) snapshot(t *testing.T) *snapshot.Snapshot {
	t.Helper()
	sc := snapshot.Scope{FullRead: true}
	for _, r := range d.refused {
		sc.Refusals = append(sc.Refusals, snapshot.Refusal{Resource: r, Role: "view"})
	}
	return &snapshot.Snapshot{Scope: sc, Objects: map[string][]snapshot.Object{
		idVMs: objs(t, d.vms...), idVMIs: objs(t, d.vmis...), idKubeVirts: objs(t, d.kubevirts...), idNADs: objs(t, d.nads...)}}
}

func (d devSnap) rows(t *testing.T) map[string]map[string]tables.Cell {
	t.Helper()
	return cellsOf(t, "devices", d.snapshot(t))
}

const permitting = `{"metadata":{"name":"kv","namespace":"openshift-cnv"},"spec":{"configuration":{"permittedHostDevices":{
 "pciHostDevices":[{"resourceName":"nvidia.com/T4"}],"mediatedDevices":[{"resourceName":"nvidia.com/GRID_T4-2Q"}],"usb":[{"resourceName":"kubevirt.io/peripherals"}]}}}}`

func devVM(name, devices, networks string) string {
	return `{"metadata":{"name":"` + name + `","namespace":"team"},"spec":{"template":{"spec":{"networks":[` + networks + `],"domain":{"devices":{` + devices + `}}}}}}`
}

func TestEveryKindOfPassedThroughDeviceIsARowWithItsResourceAndWhetherTheClusterPermitsIt(t *testing.T) {
	vm := devVM("v1", `"gpus":[{"name":"gpu1","deviceName":"nvidia.com/GRID_T4-2Q"},{"name":"gpu2","deviceName":"nvidia.com/T4"},{"name":"gpu3","deviceName":"example.com/unlisted"}],
	  "hostDevices":[{"name":"usb1","deviceName":"kubevirt.io/peripherals"},{"name":"hsm","deviceName":"vendor.example/hsm"}],
	  "clientPassthrough":{},
	  "interfaces":[{"name":"default","masquerade":{}},{"name":"fabric","sriov":{}}]`,
		`{"name":"default","pod":{}},{"name":"fabric","multus":{"networkName":"sriov-fabric"}}`)
	nad := `{"metadata":{"name":"sriov-fabric","namespace":"team","annotations":{"k8s.v1.cni.cncf.io/resourceName":"openshift.io/sriov_fabric"}}}`
	vmi := `{"metadata":{"name":"v1","namespace":"team"},"status":{"nodeName":"node-4"}}`
	rows := devSnap{vms: []string{vm}, vmis: []string{vmi}, kubevirts: []string{permitting}, nads: []string{nad}}.rows(t)
	if len(rows) != 7 {
		t.Fatalf("%d rows: %v (the masquerade interface is not a passed-through device)", len(rows), keys(rows))
	}
	for id, want := range map[string]map[string]tables.Cell{
		"team/v1/gpu/gpu1":        {"vm": "v1", "namespace": "team", "kind": "GPU", "name": "gpu1", "resource": "nvidia.com/GRID_T4-2Q", "permitted": "Yes", "node": "node-4", "network": nil},
		"team/v1/gpu/gpu2":        {"kind": "GPU", "resource": "nvidia.com/T4", "permitted": "Yes"},
		"team/v1/gpu/gpu3":        {"resource": "example.com/unlisted", "permitted": "No"},
		"team/v1/hostDevice/usb1": {"kind": "Host device", "resource": "kubevirt.io/peripherals", "permitted": "Yes"},
		"team/v1/hostDevice/hsm":  {"kind": "Host device", "resource": "vendor.example/hsm", "permitted": "No"},
		"team/v1/usb":             {"kind": "USB client passthrough", "name": "clientPassthrough", "resource": nil, "permitted": "Not required"},
		"team/v1/sriov/fabric":    {"kind": "SR-IOV", "name": "fabric", "resource": "openshift.io/sriov_fabric", "network": "team/sriov-fabric", "permitted": "Not required"},
	} {
		got, ok := rows[id]
		if !ok {
			t.Errorf("no row %s", id)
			continue
		}
		for k, w := range want {
			if got[k] != w {
				t.Errorf("%s %s = %#v, want %#v", id, k, got[k], w)
			}
		}
	}
}

func TestPermittedIsNotKnownWhenTheKubeVirtObjectCannotBeRead(t *testing.T) {
	vm := devVM("v1", `"gpus":[{"name":"gpu1","deviceName":"nvidia.com/T4"}],"clientPassthrough":{}`, "")
	for name, d := range map[string]devSnap{
		"refused":    {vms: []string{vm}, refused: []string{idKubeVirts}},
		"no object":  {vms: []string{vm}},
		"no devices": {vms: []string{vm}, kubevirts: []string{`{"metadata":{"name":"kv","namespace":"openshift-cnv"},"spec":{}}`}},
	} {
		got := d.rows(t)
		want := tables.Cell(nil)
		if name == "no devices" {
			want = "No" // the object is read and permits nothing
		}
		if got["team/v1/gpu/gpu1"]["permitted"] != want {
			t.Errorf("%s: permitted %#v, want %#v", name, got["team/v1/gpu/gpu1"]["permitted"], want)
		}
		if got["team/v1/usb"]["permitted"] != "Not required" {
			t.Errorf("%s: a USB client does not need permission, got %#v", name, got["team/v1/usb"]["permitted"])
		}
	}
	tbl := netTable(t, "devices")
	if st := tbl.State(devSnap{vms: []string{vm}, refused: []string{idKubeVirts}}.snapshot(t)); st.Kind != tables.StatePartial || !strings.Contains(st.Message, idKubeVirts) {
		t.Errorf("state %+v", st)
	}
}

func TestAnSRIOVInterfaceWhoseAttachmentCannotBeReadHasNoResourceNotAWrongOne(t *testing.T) {
	vm := devVM("v1", `"interfaces":[{"name":"fabric","sriov":{}}]`, `{"name":"fabric","multus":{"networkName":"other/sriov-fabric"}}`)
	got := devSnap{vms: []string{vm}, kubevirts: []string{permitting}}.rows(t)["team/v1/sriov/fabric"]
	if got == nil || got["resource"] != nil || got["network"] != "other/sriov-fabric" {
		t.Errorf("%v", got)
	}
}

func TestDevicesTheRunningInstanceHasThatTheVMDoesNotAreStillListed(t *testing.T) {
	vm := devVM("v1", `"disks":[]`, "")
	vmi := `{"metadata":{"name":"v1","namespace":"team"},"spec":{"domain":{"devices":{"gpus":[{"name":"gpu1","deviceName":"nvidia.com/T4"}]}}},"status":{"nodeName":"node-1"}}`
	got := devSnap{vms: []string{vm}, vmis: []string{vmi}, kubevirts: []string{permitting}}.rows(t)
	if got["team/v1/gpu/gpu1"]["permitted"] != "Yes" || got["team/v1/gpu/gpu1"]["node"] != "node-1" {
		t.Errorf("%v", got)
	}
}

func TestAVMWithNoPassedThroughDeviceHasNoRow(t *testing.T) {
	if got := (devSnap{vms: []string{devVM("v1", `"disks":[],"interfaces":[{"name":"default","masquerade":{}}]`, "")}}).rows(t); len(got) != 0 {
		t.Errorf("%v", got)
	}
}

func TestTheDevicesTableIsNotInstalledWithoutVMs(t *testing.T) {
	tbl := netTable(t, "devices")
	if st := tbl.State(&snapshot.Snapshot{Missing: []string{idVMs, idVMIs}}); st.Kind != tables.StateNotInstalled || tbl.Needs != idVMs {
		t.Errorf("state %+v needs %q", st, tbl.Needs)
	}
	if c, ok := tbl.Column("network"); !ok || c.Type != tables.TypeLink || c.LinkTable != "networks" || c.LinkColumn != "ref" {
		t.Errorf("network column %+v", c)
	}
}

func TestAGPUOrHostDeviceThatNamesNoResourceIsNotKnownToBePermittedNeverNo(t *testing.T) {
	vm := devVM("v1", `"gpus":[{"name":"gpu1"}],"hostDevices":[{"name":"h1","deviceName":""}]`, "")
	got := devSnap{vms: []string{vm}, kubevirts: []string{permitting}}.rows(t)
	if got["team/v1/gpu/gpu1"]["permitted"] != nil || got["team/v1/hostDevice/h1"]["permitted"] != nil {
		t.Errorf("%v %v", got["team/v1/gpu/gpu1"], got["team/v1/hostDevice/h1"])
	}
}
