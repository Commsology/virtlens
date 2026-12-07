package tables

import (
	"sort"

	"github.com/neil1taylor/virtlens/internal/snapshot"
)

// Device kinds as the table shows them.
const (
	kindGPU        = "GPU"
	kindHostDevice = "Host device"
	kindUSBClient  = "USB client passthrough"
	kindSRIOV      = "SR-IOV"
)

// devicesTable is "devices" in data-model.md: what each VM is given from the
// hardware of its node. One row per GPU, host device, USB client passthrough and
// SR-IOV interface of a VM.
func devicesTable() Table {
	return Table{
		ID:      "devices",
		Title:   "Passed-through devices",
		About:   "One row per GPU, host device, USB client passthrough and SR-IOV interface that a VM is given from the hardware of its node. It shows whether KubeVirt permits each device.",
		RVSheet: "vUSB",
		Columns: []Column{
			{Key: "vm", Label: "VM", Type: TypeLink, Default: true, Filter: FilterText, Sort: true, LinkTable: "vms", LinkColumn: "name",
				Help:    "The VM the device is given to. Opens the VM's page.",
				Source:  "VirtualMachine metadata.name.",
				Unknown: "Never. Every VM has a name."},
			{Key: "namespace", Label: "Namespace", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "The namespace the VM is in.",
				Source:  "VirtualMachine metadata.namespace.",
				Unknown: "Never. Every VM is in a namespace."},
			{Key: "kind", Label: "Kind", Type: TypeString, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "GPU, host device, USB client passthrough (a USB device of the person looking at the VM's console) or SR-IOV (a network interface that is a function of a physical card).",
				Source:  "Set by the rule that makes the row: an entry in domain.devices.gpus is a GPU; one in hostDevices is a Host device; a clientPassthrough entry is USB client passthrough; an interface with sriov is SR-IOV. The VM's template is read first, else the running instance.",
				Unknown: "Never. Every row is made for one of the four kinds."},
			{Key: "name", Label: "Name", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The device's name in the VM's spec, or the interface's for SR-IOV.",
				Source:  "The name of the entry in domain.devices.gpus or hostDevices; for SR-IOV the name of the interface; for USB client passthrough the fixed text clientPassthrough.",
				Unknown: "When the entry has no name."},
			{Key: "resource", Label: "Resource", Type: TypeString, Default: true, Filter: FilterText, Sort: true,
				Help:    "The resource name the device is asked for by. For SR-IOV, the one the network attachment definition names. Empty for USB client passthrough, and for SR-IOV when the attachment definition cannot be read or names none.",
				Source:  "For a GPU or host device, its deviceName. For SR-IOV, the annotation k8s.v1.cni.cncf.io/resourceName of the NetworkAttachmentDefinition the interface names. USB client passthrough has none.",
				Unknown: "For USB client passthrough; when a GPU or host device names no deviceName; and for SR-IOV when the attachment definition cannot be read, is not a multus network, or has no such annotation."},
			{Key: "network", Label: "Network attachment", Type: TypeLink, Filter: FilterText, Sort: true, LinkTable: "networks", LinkColumn: "ref",
				Help:    "For SR-IOV: the network attachment definition the interface uses, as namespace/name. Opens it in the Networks table.",
				Source:  "For SR-IOV, the multus networkName of the interface's network, written as namespace/name.",
				Unknown: "For a GPU, host device or USB client passthrough row, and for an SR-IOV interface whose network is not a multus network."},
			{Key: "node", Label: "Node", Type: TypeLink, Default: true, Filter: FilterEnum, Sort: true, LinkTable: "nodes", LinkColumn: "name",
				Help:    "The node the VM runs on, which is the node whose device it has. Empty when the VM is not running.",
				Source:  "VirtualMachineInstance status.nodeName.",
				Unknown: "When the VM has no running instance, or the instance has no node name yet. A stopped VM has no node."},
			{Key: "permitted", Label: "Permitted", Type: TypeBadge, Default: true, Filter: FilterEnum, Sort: true,
				Help:    "For a GPU or host device: whether its resource name is in the KubeVirt object's permittedHostDevices. No means KubeVirt will not start a VM that asks for it. Not required for USB client passthrough and SR-IOV, which are not listed there. Empty when the KubeVirt object cannot be read.",
				Source:  "For a GPU or host device, whether its deviceName is a resourceName in KubeVirt spec.configuration.permittedHostDevices (pciHostDevices, mediatedDevices or usb): Yes or No. USB client passthrough and SR-IOV show Not required.",
				Unknown: "When no KubeVirt object was read, or a GPU or host device names no deviceName."},
		},
		Needs: snapshot.ResVMs,
		Optional: []Optional{
			{snapshot.ResKubeVirt, "whether a GPU or host device is permitted is not known"},
			{snapshot.ResNADs, "the resource of an SR-IOV interface is not known"},
		},
		Rows: deviceRows,
	}
}

func deviceRows(s *snapshot.Snapshot) []Row {
	if s == nil {
		return nil
	}
	look := newLookup(s)
	permitted, permittedKnown := permittedHostDevices(s)
	nads := map[string]snapshot.Object{}
	for _, n := range s.Of(snapshot.ResNADs) {
		nads[n.Str("metadata", "namespace")+"/"+n.Str("metadata", "name")] = n
	}
	var rows []Row
	for _, vm := range sortedVMs(s) {
		v := look.view(vm)
		node := nilIfEmpty(v.vmi.Str("status", "nodeName"))
		add := func(id, kind, name string, resource, network, allowed Cell) {
			rows = append(rows, Row{ID: v.ns + "/" + v.name + "/" + id, Cells: map[string]Cell{
				"vm": v.name, "namespace": v.ns, "kind": kind, "name": nilIfEmpty(name),
				"resource": resource, "network": network, "node": node, "permitted": allowed}})
		}
		allow := func(resource string) Cell {
			if !permittedKnown || resource == "" {
				return nil
			}
			return map[bool]string{true: "Yes", false: "No"}[permitted[resource]]
		}
		for _, g := range v.deviceList("gpus") {
			add("gpu/"+g.Str("name"), kindGPU, g.Str("name"), nilIfEmpty(g.Str("deviceName")), nil, allow(g.Str("deviceName")))
		}
		for _, h := range v.deviceList("hostDevices") {
			add("hostDevice/"+h.Str("name"), kindHostDevice, h.Str("name"), nilIfEmpty(h.Str("deviceName")), nil, allow(h.Str("deviceName")))
		}
		if v.tpl.Map("domain", "devices").Has("clientPassthrough") || v.vmi.Has("spec", "domain", "devices", "clientPassthrough") {
			add("usb", kindUSBClient, "clientPassthrough", nil, nil, "Not required")
		}
		for _, r := range v.nicRecords() {
			if !r.spec.Has("sriov") {
				continue
			}
			var resource, network Cell
			if r.net.Has("multus") {
				ref := nadRef(r.net.Str("multus", "networkName"), v.ns)
				network = ref
				resource = nilIfEmpty(nads[ref].Str("metadata", "annotations", "k8s.v1.cni.cncf.io/resourceName"))
			}
			add("sriov/"+r.name, kindSRIOV, r.name, resource, network, "Not required")
		}
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
	return rows
}

// deviceList is a list of the VM's devices (gpus, hostDevices) from its template,
// else from the running instance.
func (v vmView) deviceList(key string) []snapshot.Object {
	if l := v.tpl.List("domain", "devices", key); len(l) > 0 {
		return l
	}
	return v.vmi.List("spec", "domain", "devices", key)
}

// permittedHostDevices are the resource names the KubeVirt object permits, and
// whether it could be read: with no such object, not known.
func permittedHostDevices(s *snapshot.Snapshot) (map[string]bool, bool) {
	objs := s.Of(snapshot.ResKubeVirt)
	if len(objs) == 0 {
		return nil, false
	}
	out := map[string]bool{}
	for _, kind := range []string{"pciHostDevices", "mediatedDevices", "usb"} {
		for _, d := range objs[0].List("spec", "configuration", "permittedHostDevices", kind) {
			if n := d.Str("resourceName"); n != "" {
				out[n] = true
			}
		}
	}
	return out, true
}
