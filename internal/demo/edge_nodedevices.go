package demo

import "fmt"

// The edge cases of the node interface, CD-ROM and device tables. The hand
// calculations are in internal/tables/nodedevices_golden_test.go.
func init() {
	state := func(node string, ifaces ...string) string {
		list := ""
		for i, f := range ifaces {
			if i > 0 {
				list += ","
			}
			list += f
		}
		return fmt.Sprintf(`{"metadata":{"name":%q},"status":{"lastSuccessfulUpdateTime":"2026-11-19T08:59:00Z","currentState":{"interfaces":[%s]}}}`, node, list)
	}
	edgeCases["node-nics"] = edge{
		nnss: []string{
			// A bond of two cards in an OVS bridge with an address, a VLAN on the bond, and a card that is down with no MTU or speed.
			state("node-a",
				`{"name":"eno1","type":"ethernet","state":"up","mtu":1500,"mac-address":"02:00:00:aa:00:01","ethernet":{"speed":10000},"ipv4":{"enabled":true,"address":[{"ip":"198.51.100.10","prefix-length":24}]}}`,
				`{"name":"eno2","type":"ethernet","state":"up","mtu":9000,"mac-address":"02:00:00:aa:00:02","controller":"bond0","ethernet":{"speed":25000}}`,
				`{"name":"eno3","type":"ethernet","state":"down"}`,
				`{"name":"bond0","type":"bond","state":"up","mtu":9000,"controller":"br-ex","link-aggregation":{"mode":"active-backup","port":["eno2","eno3"]}}`,
				`{"name":"bond0.205","type":"vlan","state":"up","vlan":{"base-iface":"bond0","id":205}}`,
				`{"name":"br-ex","type":"ovs-bridge","state":"up","bridge":{"port":[{"name":"bond0"}]},"ipv4":{"enabled":true,"address":[{"ip":"192.0.2.10","prefix-length":24}]}}`),
			// NMState could not read this node.
			`{"metadata":{"name":"node-b"},"status":{"lastSuccessfulUpdateTime":"2026-11-18T01:00:00Z"}}`,
			state("node-c", `{"name":"eno1","type":"ethernet","state":"up","mtu":1500,"ethernet":{"speed":10000}}`),
		},
	}
	edgeCases["node-devices"] = edge{
		kubevirts: []string{
			`{"metadata":{"name":"kubevirt-kubevirt-hyperconverged","namespace":"openshift-cnv"},"spec":{"configuration":{"permittedHostDevices":{
			   "mediatedDevices":[{"resourceName":"nvidia.com/GRID_T4-2Q"}],"usb":[{"resourceName":"kubevirt.io/peripherals"}]}}}}`,
		},
		nads: []string{
			`{"metadata":{"name":"sriov-fast","namespace":"hw","annotations":{"k8s.v1.cni.cncf.io/resourceName":"openshift.io/sriov_fast"}},"spec":{"config":"{\"cniVersion\":\"0.3.1\",\"name\":\"sriov-fast\",\"type\":\"sriov\"}"}}`,
		},
		datavolumes: []string{
			`{"metadata":{"name":"cd-iso-dv","namespace":"hw"},"spec":{"source":{"http":{}}},"status":{"phase":"Succeeded"}}`,
		},
		vms: []string{
			// A data volume whose address only the VM's template has (the collector keeps the kind), behind a drive whose tray is open.
			hwVM("cd-iso", `"disks":[{"name":"root","disk":{"bus":"virtio"}},{"name":"iso","cdrom":{"bus":"sata","tray":"open"}}]`,
				`{"name":"root","persistentVolumeClaim":{"claimName":"cd-iso-root"}},{"name":"iso","dataVolume":{"name":"cd-iso-dv"}}`,
				`"dataVolumeTemplates":[{"metadata":{"name":"cd-iso-dv"},"spec":{"source":{"http":{"url":"https://images.example.test/fedora.iso"}}}}],`),
			// A drive with no disc.
			hwVM("cd-empty", `"disks":[{"name":"drive","cdrom":{"bus":"sata"}}]`, ``, ""),
			// A claim hot-plugged into a drive: where its image came from is not known.
			hwVM("cd-pvc", `"disks":[{"name":"media","cdrom":{"bus":"sata"}}]`, `{"name":"media","persistentVolumeClaim":{"claimName":"iso-library","hotpluggable":true}}`, ""),
			// A data volume that no longer exists: its source is in the VM's own template.
			hwVM("cd-tmpl", `"disks":[{"name":"boot","cdrom":{"bus":"sata"}}]`, `{"name":"boot","dataVolume":{"name":"cd-tmpl-boot"}}`,
				`"dataVolumeTemplates":[{"metadata":{"name":"cd-tmpl-boot"},"spec":{"source":{"registry":{"url":"docker://registry.example.test/os/boot:1"}}}}],`),
			// One GPU the cluster permits and one it does not.
			hwVM("gpu-vm", `"gpus":[{"name":"gpu1","deviceName":"nvidia.com/GRID_T4-2Q"},{"name":"gpu2","deviceName":"example.com/unlisted"}]`, ``, ""),
			// A host device that is permitted as a USB device.
			hwVM("hsm-vm", `"hostDevices":[{"name":"key0","deviceName":"kubevirt.io/peripherals"}]`, ``, ""),
			hwVM("usb-vm", `"clientPassthrough":{}`, ``, ""),
			`{"metadata":{"name":"sriov-vm","namespace":"hw"},"spec":{"runStrategy":"Halted","template":{"spec":{"networks":[{"name":"fast","multus":{"networkName":"sriov-fast"}}],
			   "domain":{"devices":{"interfaces":[{"name":"fast","sriov":{}}]}}}}},"status":{"printableStatus":"Stopped"}}`,
		},
	}
}

// hwVM is a stopped VM in namespace hw with the devices and volumes given.
func hwVM(name, devices, volumes, extra string) string {
	return fmt.Sprintf(`{"metadata":{"name":%q,"namespace":"hw"},"spec":{%s"runStrategy":"Halted","template":{"spec":{"domain":{"devices":{%s}},"volumes":[%s]}}},"status":{"printableStatus":"Stopped"}}`,
		name, extra, devices, volumes)
}
