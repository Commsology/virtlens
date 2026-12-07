package migrationcheck

import (
	"fmt"
	"regexp"
	"strings"
)

// forkliftCommit is the kubev2v/forklift commit every rule below was read at.
const forkliftCommit = "a368b0b1a13fa3920a8bf1043e8cf652adb0f61f"

func policy(file string) string {
	return "https://github.com/kubev2v/forklift/blob/" + forkliftCommit + "/validation/policies/io/konveyor/forklift/vmware/" + file + ".rego"
}

// Categories are Forklift's own, from each policy's "category".
const (
	critical = "Critical"
	warning  = "Warning"
	info     = "Information"
)

// rules are the checks of Forklift's VMware validation policies that an RVTools
// file holds the data for. The category and the meaning come from the policy;
// Reading says which RVTools cell stands in for the value the policy reads.
var rules = []Rule{
	{"vmware.disk.rdm.detected", warning, "Raw device mapped disk", policy("rdm_disk"),
		"vDisk Raw is True. Forklift: not supported with VDDK transfer; remove the disk before the migration, or use copy-offload."},
	{"vmware.disk.shared.detected", warning, "Shared disk", policy("shared_disk"),
		"vDisk Sharing mode is anything but sharingNone, which includes sharingMultiWriter (Forklift's inventory sets shared the same way: pkg/controller/provider/container/vsphere/model.go)."},
	{"vmware.disk_mode.independent", warning, "Independent disk", policy("disk_mode"),
		"vDisk Disk Mode is independent_persistent or independent_nonpersistent. Forklift: not transferable with VDDK; change the disk to dependent mode first, or use copy-offload."},
	{"vmware.snapshot.detected", info, "Snapshot present", policy("snapshot"),
		"The VM has a row in vSnapshot. Forklift: online snapshots are not supported by OpenShift Virtualization; the VM is migrated with its current state."},
	{"vmware.consolidation_needed", warning, "Snapshot consolidation needed", policy("consolidation_needed"),
		"vInfo Consolidation Needed is True. Forklift: may cause delays between precopies."},
	{"vmware.cpu_memory.hotplug.enabled", warning, "CPU or memory hot add enabled", policy("cpu_memory_hotplug"),
		"vCPU Hot Add or Hot Remove, or vMemory Hot Add, is True. Forklift: not supported by MTV; reconfigure after the migration."},
	{"vmware.usb_controller.detected", warning, "USB device present", policy("usb_controller"),
		"The VM has a row in vUSB; a USB device implies a USB controller, which is what the policy looks for. Forklift: the devices on it are not migrated."},
	{"vmware.os.unsupported", warning, "Guest OS not in the supported list", policy("vm_os"),
		"The OS names in vInfo are compared with the policy's list of supported names, by its own rules. The policy also checks the guest ID, which RVTools does not export, so a VM it accepts by guest ID alone may be flagged here."},
	{"vmware.fault_tolerance.enabled", info, "Fault tolerance", policy("fault_tolerance"),
		"vInfo FT State is set and is not notConfigured. Forklift: the VM migrates without the feature."},
	{"vmware.disk.count.exceeds.limit", warning, "More disks than the target allows", policy("disk_count"),
		fmt.Sprintf("The VM has more than %d disks (vDisk rows, else vInfo Disks).", maxDisks)},
	{"vmware.disk.capacity.invalid", critical, "Disk with no capacity", policy("disk_size"),
		"vDisk Capacity MiB is zero or negative. Forklift: capacity must be greater than zero."},
	{"vmware.vm.name.invalid", warning, "Name is not a valid DNS name", policy("name"),
		"The VM name does not match the policy's pattern or is 64 characters or longer. Forklift renames it (ChangeVmName, pkg/controller/plan/util/utils.go)."},
	{"vmware.changed_block_tracking.disabled", warning, "Changed block tracking is off", policy("changed_block_tracking"),
		"vInfo CBT is False. Forklift: needed for warm migration only."},
	{"vmware.vm_missing_ip.detected", warning, "No IP address", policy("ip_state"),
		"No address in vInfo or vNetwork. Forklift: keeping static IPs needs the VM powered on and running VMware Tools."},
}

// maxDisks is the policy's limit: "CNV limits the number of disks per VM to 165".
const maxDisks = 165

// notChecked are rules of the same policies that an RVTools file holds no data for.
// Encrypted VMs are not here: Forklift's VMware policies have no rule for them.
var notChecked = []string{
	"TPM present (" + policy("tpm_enabled") + ")",
	"PCI or SCSI passthrough device, which Forklift treats as Critical (" + policy("passthrough_device") + ")",
	"SR-IOV adapter (" + policy("sriov_device") + ")",
	"CPU affinity (" + policy("cpu_affinity") + ")",
	"NUMA node affinity (" + policy("numa_affinity") + ")",
	"VM-host affinity (" + policy("host_affinity") + ")",
	"Free space in the guest file systems, which Forklift treats as Critical (" + policy("filesystem_size") + ")",
	"Disk not on a datastore, which Forklift treats as Critical (" + policy("datastore") + ")",
}

func ruleByID(id string) Rule {
	for _, r := range rules {
		if r.ID == id {
			return r
		}
	}
	return Rule{ID: id}
}

func finding(id, detail string) Finding {
	r := ruleByID(id)
	return Finding{ID: id, Category: r.Category, Label: r.Label, Detail: detail}
}

// findings applies every rule to one VM.
func findings(v *VM) []Finding {
	var out []Finding
	add := func(id, detail string) { out = append(out, finding(id, detail)) }

	var rdm, shared, independent, noCapacity []string
	for _, d := range v.Disks {
		if d.Raw {
			rdm = append(rdm, d.Label)
		}
		if d.Sharing != "" && !strings.EqualFold(d.Sharing, "sharingNone") {
			shared = append(shared, d.Label+" ("+d.Sharing+")")
		}
		if m := strings.ToLower(d.Mode); m == "independent_persistent" || m == "independent_nonpersistent" {
			independent = append(independent, d.Label+" ("+d.Mode+")")
		}
		if d.CapacityMiB != Unknown && d.CapacityMiB <= 0 {
			noCapacity = append(noCapacity, d.Label)
		}
	}
	if len(rdm) > 0 {
		add("vmware.disk.rdm.detected", "Disk: "+strings.Join(rdm, ", "))
	}
	if len(shared) > 0 {
		add("vmware.disk.shared.detected", "Disk: "+strings.Join(shared, ", "))
	}
	if len(independent) > 0 {
		add("vmware.disk_mode.independent", "Disk: "+strings.Join(independent, ", "))
	}
	if v.Snapshots > 0 {
		add("vmware.snapshot.detected", fmt.Sprintf("%d snapshot%s in vSnapshot.", v.Snapshots, plural(v.Snapshots)))
	}
	if v.ConsolidationNeeded {
		add("vmware.consolidation_needed", "vInfo says consolidation is needed.")
	}
	var hot []string
	if v.CPUHotAdd {
		hot = append(hot, "CPU hot add")
	}
	if v.CPUHotRemove {
		hot = append(hot, "CPU hot remove")
	}
	if v.MemoryHotAdd {
		hot = append(hot, "memory hot add")
	}
	if len(hot) > 0 {
		add("vmware.cpu_memory.hotplug.enabled", strings.Join(hot, ", ")+" is on.")
	}
	if v.USB > 0 {
		add("vmware.usb_controller.detected", fmt.Sprintf("%d USB device%s in vUSB.", v.USB, plural(v.USB)))
	}
	if unsupportedOS(v.OS, v.OSTools) {
		add("vmware.os.unsupported", "OS in the configuration: "+orNone(v.OS)+"; from VMware Tools: "+orNone(v.OSTools)+".")
	}
	if ft := strings.TrimSpace(v.FTState); ft != "" && !strings.EqualFold(ft, "notConfigured") {
		add("vmware.fault_tolerance.enabled", "FT State is "+ft+".")
	}
	count := int64(len(v.Disks))
	if count == 0 {
		count = v.DiskCount
	}
	if count > maxDisks {
		add("vmware.disk.count.exceeds.limit", fmt.Sprintf("The VM has %d disks; the limit is %d.", count, maxDisks))
	}
	if len(noCapacity) > 0 {
		add("vmware.disk.capacity.invalid", "Disk: "+strings.Join(noCapacity, ", ")+" has no capacity.")
	}
	if !validName.MatchString(v.Name) || len(v.Name) >= 64 {
		add("vmware.vm.name.invalid", "Forklift renames it to "+ChangeVmName(v.Name)+".")
	}
	if v.CBT == "False" {
		add("vmware.changed_block_tracking.disabled", "Warm migration needs it on.")
	}
	if !hasIP(v) {
		add("vmware.vm_missing_ip.detected", "The file lists no address for this VM.")
	}
	return out
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}

func hasIP(v *VM) bool {
	if v.PrimaryIP != "" {
		return true
	}
	for _, n := range v.NICs {
		if len(n.IPs) > 0 {
			return true
		}
	}
	return false
}

// validName is valid_vm_name in the policy name.rego (the length test is made apart).
var validName = regexp.MustCompile(`^(([A-Za-z0-9][-A-Za-z0-9.]*)?[A-Za-z0-9])?$`)

// supportedOSNames are supported_os_name_substrings in vm_os.rego.
var supportedOSNames = []string{
	"red hat enterprise linux 7", "red hat enterprise linux 8", "red hat enterprise linux 9", "red hat enterprise linux 10",
	"windows 10", "windows 11", "windows server 2016", "windows server 2019", "windows server 2022", "windows server 2025",
}

func supportedName(name string) bool {
	l := strings.ToLower(name)
	for _, s := range supportedOSNames {
		if strings.Contains(l, s) {
			return true
		}
	}
	return false
}

// unsupportedOS applies the name branches of vm_os.rego. config is the OS name
// from the configuration file (guestName), tools the one from VMware Tools
// (guestNameFromVmwareTools). With neither there is nothing to judge.
//
// The policy accepts a tools name that holds a supported name; failing that, it
// accepts a configuration name that holds one when the tools name is absent or
// empty. A tools name that is given and holds none is unsupported whatever the
// configuration name says.
func unsupportedOS(config, tools string) bool {
	switch {
	case tools != "":
		return !supportedName(tools)
	case config != "":
		return !supportedName(config)
	}
	return false
}
