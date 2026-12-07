// Package migrationcheck reads an RVTools file from the old vCenter, matches
// each VMware VM to a VM on the cluster and reports what differs, and reads the
// VMs that have no match as a readiness report. The file is parsed in memory
// only; nothing here writes to disk.
package migrationcheck

// Unknown is the value of a number the file does not give.
const Unknown int64 = -1

// File is what was read from an RVTools workbook.
type File struct {
	VMs       []VM
	Templates int      // VM templates in vInfo, which are not migrated and are left out of VMs
	Sheets    []string // the sheets read, in the order read
}

// VM is one VMware VM with the rows of the other sheets that belong to it.
type VM struct {
	Name         string
	PowerState   string
	BIOSUUID     string // vInfo "SMBIOS UUID"
	InstanceUUID string // vInfo "VM UUID"
	OS           string // the OS according to the configuration file
	OSTools      string // the OS according to the VMware Tools
	PrimaryIP    string

	CPUs, Sockets, CoresPerSocket int64 // Unknown when the file does not say
	MemoryMiB                     int64
	DiskCount                     int64 // vInfo "Disks"

	CPUHotAdd, CPUHotRemove, MemoryHotAdd bool
	FTState                               string
	ConsolidationNeeded                   bool
	CBT                                   string // "True", "False" or ""

	Disks     []Disk
	NICs      []NIC
	Snapshots int // rows of vSnapshot
	USB       int // rows of vUSB
}

// Disk is one row of vDisk.
type Disk struct {
	Label       string
	CapacityMiB int64
	Raw         bool // a raw device mapping
	Mode        string
	Sharing     string
}

// NIC is one row of vNetwork.
type NIC struct {
	Label   string
	Adapter string
	Network string
	MAC     string
	IPs     []string
}

// ApproxBytes is roughly how much memory the file holds: the text of every cell
// kept plus a fixed amount for each record. It is used to cap what one session may hold.
func (f *File) ApproxBytes() int64 {
	const record = 160
	n := int64(len(f.Sheets)) * 32
	for i := range f.VMs {
		v := &f.VMs[i]
		n += record + int64(len(v.Name)+len(v.PowerState)+len(v.BIOSUUID)+len(v.InstanceUUID)+len(v.OS)+len(v.OSTools)+len(v.PrimaryIP)+len(v.FTState)+len(v.CBT))
		for _, d := range v.Disks {
			n += record + int64(len(d.Label)+len(d.Mode)+len(d.Sharing))
		}
		for _, nic := range v.NICs {
			n += record + int64(len(nic.Label)+len(nic.Adapter)+len(nic.Network)+len(nic.MAC))
			for _, ip := range nic.IPs {
				n += 16 + int64(len(ip))
			}
		}
	}
	return n
}
