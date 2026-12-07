package demo

import (
	"fmt"
	"math/rand/v2"
	"time"
)

// nodeDevices adds what the node interface, CD-ROM and device tables show. It
// draws from a generator of its own, so adding or changing it never moves a number
// the other parts of the bundle drew.
//
//	every node  a NodeNetworkState: the management card eth0, and the loopback
//	nodes 1-5   eth1 in the OVS bridge br-eth1 that policy br-eth1-localnet builds
//	nodes 1-4   an LACP bond of eth2 and eth3 with VLAN 205 on it
//	node-6      no eth1, which is why that policy fails on it
//	dev-03      an install ISO in a CD-ROM drive, tray open, from a data volume
//	etl-01, etl-02  a GPU each, permitted by the KubeVirt object
//	legacy-app  a host device the KubeVirt object does not permit
//	dev-02      USB client passthrough
//
// The KubeVirt object that extraDisks adds gets the permitted devices.
func (g *gen) nodeDevices(seed int64) {
	r := rand.New(rand.NewPCG(uint64(seed), 0x6e6f6465))
	mac := func() string {
		return fmt.Sprintf("02:00:00:%02x:%02x:%02x", r.IntN(256), r.IntN(256), r.IntN(256))
	}
	for i := 1; i <= nodeCount; i++ {
		node := fmt.Sprintf("node-%d", i)
		eth := func(name string, mtu int, state, controller string) map[string]any {
			m := map[string]any{"name": name, "type": "ethernet", "state": state, "mtu": mtu, "mac-address": mac(), "ethernet": map[string]any{"speed": 25000}}
			if controller != "" {
				m["controller"] = controller
			}
			return m
		}
		mgmt := eth("eth0", 1500, "up", "")
		mgmt["ipv4"] = map[string]any{"enabled": true, "dhcp": true, "address": []any{map[string]any{"ip": fmt.Sprintf("10.240.0.%d", 3+i), "prefix-length": 24}}}
		mgmt["ipv6"] = map[string]any{"enabled": true, "address": []any{
			map[string]any{"ip": fmt.Sprintf("fd00:240::%x", 3+i), "prefix-length": 64}, map[string]any{"ip": fmt.Sprintf("fe80::ff:fe00:%x", 3+i), "prefix-length": 64}}}
		ifaces := []any{
			map[string]any{"name": "lo", "type": "loopback", "state": "up", "mtu": 65536,
				"ipv4": map[string]any{"enabled": true, "address": []any{map[string]any{"ip": "127.0.0.1", "prefix-length": 8}}}},
			mgmt,
		}
		if i <= 5 {
			ifaces = append(ifaces, eth("eth1", 9000, "up", "br-eth1"),
				map[string]any{"name": "br-eth1", "type": "ovs-bridge", "state": "up", "mtu": 9000, "mac-address": mac(),
					"bridge": map[string]any{"port": []any{map[string]any{"name": "eth1"}}}})
		}
		switch {
		case i <= 4:
			ifaces = append(ifaces, eth("eth2", 9000, "up", "bond0"), eth("eth3", 9000, "up", "bond0"),
				map[string]any{"name": "bond0", "type": "bond", "state": "up", "mtu": 9000, "mac-address": mac(),
					"link-aggregation": map[string]any{"mode": "802.3ad", "port": []any{"eth2", "eth3"}}},
				map[string]any{"name": "bond0.205", "type": "vlan", "state": "up", "mtu": 9000, "vlan": map[string]any{"base-iface": "bond0", "id": 205}})
		case i == 5:
			ifaces = append(ifaces, eth("eth2", 9000, "down", ""))
		}
		g.add("nmstate.io", "v1beta1", "nodenetworkstates", map[string]any{
			"metadata": map[string]any{"name": node},
			"status": map[string]any{
				"lastSuccessfulUpdateTime": base.Add(-time.Duration(1+r.IntN(50)) * time.Second).Format(time.RFC3339),
				"currentState":             map[string]any{"interfaces": ifaces},
			},
		})
	}

	const (
		kv    = "kubevirt.io"
		class = "ocs-storagecluster-ceph-rbd-virtualization"
	)
	devices := func(ns, name string) map[string]any {
		return sub(g.find(kv, "virtualmachines", ns, name), "spec", "template", "spec", "domain", "devices")
	}
	devices("data", "etl-01")["gpus"] = []any{map[string]any{"name": "gpu1", "deviceName": "nvidia.com/GRID_T4-2Q"}}
	devices("data", "etl-02")["gpus"] = []any{map[string]any{"name": "gpu1", "deviceName": "nvidia.com/TU104GL_Tesla_T4"}}
	devices("prod", "legacy-app")["hostDevices"] = []any{map[string]any{"name": "hsm0", "deviceName": "vendor.example/hsm"}}
	devices("dev", "dev-02")["clientPassthrough"] = map[string]any{}

	cd := g.find(kv, "virtualmachines", "dev", "dev-03")
	ctpl := sub(cd, "spec", "template", "spec")
	cdev := sub(ctpl, "domain", "devices")
	cdev["disks"] = append(cdev["disks"].([]any), map[string]any{"name": "iso", "cdrom": map[string]any{"bus": "sata", "tray": "open"}})
	ctpl["volumes"] = append(ctpl["volumes"].([]any), map[string]any{"name": "iso", "dataVolume": map[string]any{"name": "dev-03-iso"}})
	isoSpec := func() map[string]any {
		return map[string]any{
			"source":  map[string]any{"http": map[string]any{"url": "https://releases.ubuntu.com/24.04/ubuntu-24.04.2-live-server-amd64.iso"}},
			"storage": map[string]any{"storageClassName": class, "volumeMode": "Filesystem", "accessModes": []any{"ReadWriteMany"}, "resources": map[string]any{"requests": map[string]any{"storage": "4Gi"}}},
		}
	}
	templates, _ := sub(cd, "spec")["dataVolumeTemplates"].([]any)
	sub(cd, "spec")["dataVolumeTemplates"] = append(templates, map[string]any{"metadata": map[string]any{"name": "dev-03-iso"}, "spec": isoSpec()})
	// The collector keeps only the kind of a data volume's source, so the demo's has no address; the VM's template has it.
	liveSpec := isoSpec()
	liveSpec["source"] = map[string]any{"http": map[string]any{}}
	g.add("cdi.kubevirt.io", "v1beta1", "datavolumes", map[string]any{
		"metadata": map[string]any{"name": "dev-03-iso", "namespace": "dev"}, "spec": liveSpec, "status": map[string]any{"phase": "Succeeded"},
	})
	// g.claim draws from the shared source, which would move every number drawn after it.
	g.add("", "v1", "persistentvolumeclaims", map[string]any{
		"metadata": map[string]any{"name": "dev-03-iso", "namespace": "dev", "uid": fmt.Sprintf("%08x-%04x-4%03x-8%03x-%012x", r.Uint32(), r.Uint32()&0xffff, r.Uint32()&0xfff, r.Uint32()&0xfff, r.Uint64()&0xffffffffffff),
			"creationTimestamp": base.Add(-48 * time.Hour).Format(time.RFC3339)},
		"spec": map[string]any{"accessModes": []any{"ReadWriteMany"}, "storageClassName": class, "volumeMode": "Filesystem",
			"volumeName": fmt.Sprintf("pvc-%08x", r.Uint32()), "resources": map[string]any{"requests": map[string]any{"storage": "4Gi"}}},
		"status": map[string]any{"phase": "Bound", "capacity": map[string]any{"storage": "4Gi"}},
	})

	cfg := sub(g.find("kubevirt.io", "kubevirts", "openshift-cnv", "kubevirt-kubevirt-hyperconverged"), "spec", "configuration")
	cfg["permittedHostDevices"] = map[string]any{
		"pciHostDevices":  []any{map[string]any{"pciDeviceSelector": "10DE:1EB8", "resourceName": "nvidia.com/TU104GL_Tesla_T4"}},
		"mediatedDevices": []any{map[string]any{"mdevNameSelector": "GRID T4-2Q", "resourceName": "nvidia.com/GRID_T4-2Q"}},
		"usb":             []any{map[string]any{"resourceName": "kubevirt.io/peripherals", "selectors": []any{map[string]any{"vendor": "046d", "product": "c52b"}}}},
	}
}
