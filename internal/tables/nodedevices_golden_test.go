package tables_test

import (
	"sort"
	"testing"
)

func TestTheNodeInterfaceCDROMAndDeviceTablesMatchTheirGoldenFilesOnTheDemoLabAndEveryEdgeBundle(t *testing.T) {
	paths := bundlePaths(t)
	var names []string
	for n := range paths {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, id := range []string{"nodeNics", "cdroms", "devices"} {
		for _, n := range names {
			goldenTable(t, id, n, loadSnap(t, paths[n]))
		}
	}
}

// The lab cluster runs NMState and its three NodeNetworkStates list 28, 11 and
// 45 interfaces (counted in the raw nodenetworkstates file of the 20 November
// 2026 recapture): 84 rows. Its real VMs have a root disk and cloud-init only,
// so no CD-ROM or passed-through device row is made up for them.
func TestTheLabBundleHas84NodeInterfacesAndNoCDROMsOrDevices(t *testing.T) {
	s := loadSnap(t, labBundle)
	for id, want := range map[string]int{"nodeNics": 84, "cdroms": 0, "devices": 0} {
		if rows := tableOf(t, id).Rows(s); len(rows) != want {
			t.Errorf("%s has %d rows on the lab bundle, want %d", id, len(rows), want)
		}
		if st := tableOf(t, id).State(s); st.Kind == "refused" {
			t.Errorf("%s state %+v", id, st)
		}
	}
	perNode := map[string]int{}
	for _, r := range tableOf(t, "nodeNics").Rows(s) {
		perNode[r.Cells["node"].(string)]++
	}
	if perNode["ibm-worker-001"] != 45 || perNode["ibm-worker-002"] != 28 || perNode["ibm-worker-003"] != 11 || len(perNode) != 3 {
		t.Errorf("interfaces per node %v, want 45, 28 and 11", perNode)
	}
}

// Worked out from the JSON in internal/demo/edge_nodedevices.go, not from the code.
func TestTheNodeNicsEdgeBundleMatchesTheHandCalculation(t *testing.T) {
	s := netEdge(t, "node-nics").Snapshot()
	rows := cellsOf(t, "nodeNics", s)
	// node-a: eno1, eno2, eno3, bond0, bond0.205, br-ex = 6; node-b: no interfaces = 1; node-c: eno1 = 1.
	if len(rows) != 8 {
		t.Fatalf("%d rows: %v", len(rows), keys(rows))
	}
	for id, want := range map[string]map[string]any{
		"node-a/bond0":     {"bondMode": "active-backup", "ports": "eno2, eno3", "controller": "br-ex"},
		"node-a/br-ex":     {"type": "ovs-bridge", "ports": "bond0", "ipv4": "192.0.2.10/24"},
		"node-a/eno3":      {"state": "down", "mtu": nil, "speed": nil, "controller": nil},
		"node-a/bond0.205": {"vlanId": int64(205), "baseInterface": "bond0"},
		"node-b":           {"name": nil, "state": nil},
		"node-c/eno1":      {"speed": int64(10000), "mtu": int64(1500)},
	} {
		for k, w := range want {
			if got := rows[id][k]; got != w {
				t.Errorf("%s %s = %#v, want %#v", id, k, got, w)
			}
		}
	}
	if st := tableOf(t, "nodeNics").State(s); st.Kind != "ok" {
		t.Errorf("state %+v", st)
	}
}

func TestTheNodeDevicesEdgeBundleMatchesTheHandCalculation(t *testing.T) {
	s := netEdge(t, "node-devices").Snapshot()
	cd := cellsOf(t, "cdroms", s)
	// cd-iso: iso (data volume, http source, tray open); cd-empty: drive (no volume); cd-pvc: media (claim); cd-tmpl: boot (source only in the VM's template).
	if len(cd) != 4 {
		t.Fatalf("%d CD-ROMs: %v", len(cd), keys(cd))
	}
	for id, want := range map[string]map[string]any{
		"hw/cd-iso/iso":     {"image": "https://images.example.test/fedora.iso", "tray": "open", "bus": "sata", "volumeType": "dataVolume", "volume": "cd-iso-dv"},
		"hw/cd-empty/drive": {"volumeType": nil, "image": nil, "tray": "closed"},
		"hw/cd-pvc/media":   {"volumeType": "persistentVolumeClaim", "volume": "iso-library", "image": nil, "hotplug": "Yes"},
		"hw/cd-tmpl/boot":   {"image": "docker://registry.example.test/os/boot:1"},
	} {
		for k, w := range want {
			if got := cd[id][k]; got != w {
				t.Errorf("%s %s = %#v, want %#v", id, k, got, w)
			}
		}
	}
	dev := cellsOf(t, "devices", s)
	// gpu-vm: gpu1 permitted, gpu2 not; hsm-vm: one host device, permitted as a USB device; usb-vm: client passthrough; sriov-vm: one SR-IOV interface.
	if len(dev) != 5 {
		t.Fatalf("%d devices: %v", len(dev), keys(dev))
	}
	for id, want := range map[string]map[string]any{
		"hw/gpu-vm/gpu/gpu1":        {"permitted": "Yes"},
		"hw/gpu-vm/gpu/gpu2":        {"permitted": "No"},
		"hw/hsm-vm/hostDevice/key0": {"permitted": "Yes", "kind": "Host device"},
		"hw/usb-vm/usb":             {"permitted": "Not required"},
		"hw/sriov-vm/sriov/fast":    {"resource": "openshift.io/sriov_fast", "network": "hw/sriov-fast"},
	} {
		for k, w := range want {
			if got := dev[id][k]; got != w {
				t.Errorf("%s %s = %#v, want %#v", id, k, got, w)
			}
		}
	}
}
