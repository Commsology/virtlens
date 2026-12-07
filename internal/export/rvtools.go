package export

import (
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"

	"github.com/neil1taylor/virtlens/internal/snapshot"
	"github.com/neil1taylor/virtlens/internal/tables"
)

// This file writes the RVTools layout: the sheet names and column headings a
// genuine RVTools export carries (checked against the heading row of a real
// export in the tests), filled only with what the cluster really says. A column
// with no KubeVirt meaning is not written. Nothing is invented and nothing is
// written as an empty placeholder; no sibling parser needed one.

const readmeSheet = "README"

type rvKind int

const (
	rvText     rvKind = iota // the cell as the table has it
	rvVM                     // the VM's name, with its namespace when the name is not unique
	rvPower                  // poweredOn, poweredOff or suspended
	rvMiB                    // bytes as whole MiB
	rvFirmware               // bios or efi
	rvTools                  // toolsOk when the guest agent is connected
	rvPercent                // a ratio of whole hundredths of a percent, as a percentage
	rvClusterName
	rvClusterUID
)

// RVColumn is one column of an RVTools sheet and the VirtLens column it is read from.
type RVColumn struct {
	Heading      string
	SourceTable  string // "" for the cluster's own name or UID
	SourceColumn string
	Note         string
	kind         rvKind
}

// RVSheet is one RVTools sheet and the registry table its rows come from.
type RVSheet struct {
	Name    string
	Table   string
	Rule    string // which rows of the table, "" for all
	Columns []RVColumn
	include func(tables.Row) bool
}

// RVLeftOut is an RVTools sheet VirtLens does not write, and why.
type RVLeftOut struct{ Sheet, Reason string }

func text(heading, table, col string) RVColumn {
	return RVColumn{Heading: heading, SourceTable: table, SourceColumn: col}
}
func kind(k rvKind, heading, table, col string) RVColumn {
	return RVColumn{Heading: heading, SourceTable: table, SourceColumn: col, kind: k}
}

func cluster(heading string, k rvKind) RVColumn { return RVColumn{Heading: heading, kind: k} }

// vmTail is the three columns every VM sheet ends with, in RVTools' order.
func vmTail() []RVColumn {
	return []RVColumn{kind(rvText, "VM UUID", "vms", "uid"), cluster("VI SDK Server", rvClusterName), cluster("VI SDK UUID", rvClusterUID)}
}

func vmHead(table, vmCol string) []RVColumn {
	return []RVColumn{kind(rvVM, "VM", table, vmCol), kind(rvPower, "Powerstate", "vms", "status")}
}

func join(parts ...[]RVColumn) []RVColumn {
	var out []RVColumn
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

var configVolumes = map[string]bool{"cloudInitNoCloud": true, "cloudInitConfigDrive": true, "configMap": true, "secret": true, "serviceAccount": true, "sysprep": true, "downwardMetrics": true}

func isString(r tables.Row, key string, in ...string) bool {
	s, _ := r.Cells[key].(string)
	for _, v := range in {
		if s == v {
			return true
		}
	}
	return false
}

var rvMapping = []RVSheet{
	{Name: "vInfo", Table: "vms", Columns: join(
		[]RVColumn{
			kind(rvVM, "VM", "vms", "name"),
			kind(rvPower, "Powerstate", "vms", "status"),
			text("DNS Name", "vms", "hostname"),
			text("PowerOn", "vms", "started"),
			text("Creation date", "vms", "created"),
			text("CPUs", "vms", "vcpus"),
			kind(rvMiB, "Memory", "vms", "memory"),
			text("NICs", "vms", "nics"),
			text("Disks", "vms", "disks"),
			kind(rvMiB, "Total disk capacity MiB", "vms", "storage"),
			text("Primary IP Address", "vms", "ip"),
			text("Resource pool", "vms", "namespace"),
			kind(rvMiB, "Provisioned MiB", "vms", "storage"),
			kind(rvFirmware, "Firmware", "vms", "firmware"),
			text("HW version", "vms", "machineType"),
			cluster("Cluster", rvClusterName),
			text("Host", "vms", "node"),
			text("OS according to the configuration file", "vms", "osConfigured"),
			text("OS according to the VMware Tools", "vms", "os"),
		}, vmTail())},
	{Name: "vCPU", Table: "cpu", Columns: join(vmHead("cpu", "vm"), []RVColumn{
		text("CPUs", "cpu", "vcpus"), text("Sockets", "cpu", "sockets"), text("Cores p/s", "cpu", "cores"),
		cluster("Cluster", rvClusterName), text("Host", "cpu", "node")}, vmTail())},
	{Name: "vMemory", Table: "memory", Columns: join(vmHead("memory", "vm"), []RVColumn{
		kind(rvMiB, "Size MiB", "memory", "guest"), cluster("Cluster", rvClusterName), text("Host", "vms", "node")}, vmTail())},
	{Name: "vDisk", Table: "disks", Rule: "The volumes that are disks or LUNs. Configuration volumes (cloud-init, config map, secret, service account, sysprep) and CD-ROMs are not disks.",
		include: func(r tables.Row) bool {
			return isString(r, "device", "Disk", "LUN") && !isString(r, "volumeType", keys(configVolumes)...)
		},
		Columns: join(vmHead("disks", "vm"), []RVColumn{
			text("Disk", "disks", "disk"), kind(rvMiB, "Capacity MiB", "disks", "capacity"),
			cluster("Cluster", rvClusterName), text("Host", "disks", "node")}, vmTail())},
	{Name: "vPartition", Table: "partitions", Rule: "File systems only. A VM with none to show (not running, no connected agent, nothing read) has no row; the Guest file systems table says why.",
		include: func(r tables.Row) bool { return r.Cells["mountPoint"] != nil },
		Columns: join(vmHead("partitions", "vm"), []RVColumn{
			text("Disk", "partitions", "mountPoint"), kind(rvMiB, "Capacity MiB", "partitions", "capacity"), kind(rvMiB, "Consumed MiB", "partitions", "used"),
			kind(rvMiB, "Free MiB", "partitions", "free"), kind(rvPercent, "Free %", "partitions", "freePct"),
			cluster("Cluster", rvClusterName), text("Host", "vms", "node")}, vmTail())},
	{Name: "vNetwork", Table: "nics", Columns: join(vmHead("nics", "vm"), []RVColumn{
		text("NIC label", "nics", "name"), text("Adapter", "nics", "model"), text("Network", "nics", "network"),
		text("Mac Address", "nics", "mac"), text("IPv4 Address", "nics", "ipv4"), text("IPv6 Address", "nics", "ipv6"),
		cluster("Cluster", rvClusterName), text("Host", "nics", "node")}, vmTail())},
	{Name: "vCD", Table: "cdroms", Columns: join(vmHead("cdroms", "vm"), []RVColumn{
		text("Device Node", "cdroms", "disk"), cluster("Cluster", rvClusterName), text("Host", "cdroms", "node")}, vmTail())},
	{Name: "vSnapshot", Table: "snapshots", Rule: "VM snapshots only. A volume snapshot is a storage object, not a VM's snapshot, and the ones a VM snapshot manages are already part of it.",
		include: func(r tables.Row) bool { return isString(r, "kind", "VMSnapshot") },
		Columns: join(vmHead("snapshots", "vm"), []RVColumn{
			text("Name", "snapshots", "name"), text("Date / time", "snapshots", "created"),
			cluster("Cluster", rvClusterName), text("Host", "vms", "node")}, vmTail())},
	{Name: "vTools", Table: "vms", Columns: join(vmHead("vms", "name"), []RVColumn{
		text("VM Version", "vms", "machineType"), kind(rvTools, "Tools", "vms", "agent"),
		cluster("Cluster", rvClusterName), text("Host", "vms", "node")}, vmTail())},
	{Name: "vSource", Table: "cluster", Columns: []RVColumn{
		cluster("Name", rvClusterName), text("Version", "cluster", "openshiftVersion"),
		cluster("VI SDK Server", rvClusterName), cluster("VI SDK UUID", rvClusterUID)}},
	{Name: "vCluster", Table: "cluster", Columns: []RVColumn{
		cluster("Name", rvClusterName), text("NumHosts", "cluster", "nodes"),
		cluster("VI SDK Server", rvClusterName), cluster("VI SDK UUID", rvClusterUID)}},
	{Name: "vHost", Table: "nodes", Columns: []RVColumn{
		text("Host", "nodes", "name"), cluster("Cluster", rvClusterName), text("CPU Model", "nodes", "cpuModel"),
		text("# Cores", "nodes", "cores"), kind(rvMiB, "# Memory", "nodes", "memCapacity"), text("# VMs", "nodes", "vmCount"),
		text("# vCPUs", "nodes", "vcpuAllocated"), kind(rvMiB, "vRAM", "nodes", "memAllocated"),
		cluster("VI SDK Server", rvClusterName), cluster("VI SDK UUID", rvClusterUID)}},
	{Name: "vNIC", Table: "nodeNics", Rule: "Physical network cards: interfaces of type ethernet that NMState reports.",
		include: func(r tables.Row) bool { return isString(r, "type", "ethernet") },
		Columns: []RVColumn{
			text("Host", "nodeNics", "node"), cluster("Cluster", rvClusterName), text("Network Device", "nodeNics", "name"),
			text("Speed", "nodeNics", "speed"), text("MAC", "nodeNics", "mac"),
			cluster("VI SDK Server", rvClusterName), cluster("VI SDK UUID", rvClusterUID)}},
	{Name: "vSwitch", Table: "nodeNics", Rule: "Bridges on the node: interfaces of type ovs-bridge or linux-bridge that NMState reports.",
		include: func(r tables.Row) bool { return isString(r, "type", "ovs-bridge", "linux-bridge") },
		Columns: []RVColumn{
			text("Host", "nodeNics", "node"), cluster("Cluster", rvClusterName), text("Switch", "nodeNics", "name"),
			text("MTU", "nodeNics", "mtu"),
			cluster("VI SDK Server", rvClusterName), cluster("VI SDK UUID", rvClusterUID)}},
	{Name: "vDatastore", Table: "storageClasses", Columns: []RVColumn{
		text("Name", "storageClasses", "name"), text("Type", "storageClasses", "provisioner"),
		kind(rvMiB, "Capacity MiB", "storageClasses", "capacity"), kind(rvMiB, "Provisioned MiB", "storageClasses", "requested"),
		kind(rvMiB, "In Use MiB", "storageClasses", "used"), kind(rvMiB, "Free MiB", "storageClasses", "free"),
		cluster("VI SDK Server", rvClusterName), cluster("VI SDK UUID", rvClusterUID)}},
	{Name: "vHealth", Table: "findings", Rule: "Every health finding. Name is the object it is about, empty for a finding about a set of VMs, which the message lists. Message type is the severity: error, warning or info.", Columns: []RVColumn{
		text("Name", "findings", "object"), text("Message", "findings", "message"), text("Message type", "findings", "severity"),
		cluster("VI SDK Server", rvClusterName), cluster("VI SDK UUID", rvClusterUID)}},
}

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

var rvLeftOut = []RVLeftOut{
	{"vUSB", "VirtLens lists passed-through devices (USB client passthrough, GPUs, host devices). None of vUSB's columns (family, speed, bus, unit) has a KubeVirt value."},
	{"vRP", "The nearest thing to a resource pool is a namespace, but its limits are ResourceQuota objects, not CPU and memory shares and reservations. The namespace is written as Resource pool on vInfo."},
	{"vHBA", "Host bus adapters are not part of the Kubernetes API."},
	{"vPort", "Networks are network attachments and user-defined networks. They have no port group, VLAN policy or uplink to list per host; the Networks table keeps them."},
	{"dvSwitch", "OpenShift has no distributed switch. Networks are network attachments and user-defined networks; the Networks table keeps them."},
	{"dvPort", "OpenShift has no distributed port group. Networks are network attachments and user-defined networks; the Networks table keeps them."},
	{"vSC_VMK", "There are no VMkernel ports. Node addresses are in the Node interfaces table. Classic Analyser joins hosts to Classic servers on vmk0 of this sheet, so a VirtLens file never joins a host to a Classic server."},
	{"vMultiPath", "Multipathing is set up on the node, outside the Kubernetes API."},
	{"vLicense", "The cluster holds no licence object to read."},
	{"vFileInfo", "RVTools fills it only on request and it lists datastore files. VirtLens lists claims and data volumes in its own tables."},
}

// RVToolsMapping lists the sheets the RVTools layout writes, in RVTools' order.
func RVToolsMapping() []RVSheet { return rvMapping }

// RVToolsLeftOut lists the RVTools sheets the layout does not write.
func RVToolsLeftOut() []RVLeftOut { return rvLeftOut }

// RVToolsFileName is virtlens-<cluster>-<yyyymmdd-hhmm>-rvtools.xlsx.
func RVToolsFileName(cluster string, at time.Time) string {
	return strings.TrimSuffix(FileName(cluster, at), ".xlsx") + "-rvtools.xlsx"
}

func lookup(id string) (tables.Table, bool) {
	if id == "cluster" {
		return tables.ClusterTable(), true
	}
	return tables.Get(id)
}

// vmKey is the VM a row of a VM-level table belongs to: its namespace and name.
type vmKey struct{ ns, name string }

func keyOf(table string, r tables.Row) (vmKey, bool) {
	col := "vm"
	if table == "vms" {
		col = "name"
	}
	name, ok := r.Cells[col].(string)
	ns, _ := r.Cells["namespace"].(string)
	return vmKey{ns, name}, ok && name != ""
}

// rvContext holds what a row needs besides itself: the VMs by key, how many
// namespaces use each name, and the cluster.
type rvContext struct {
	vms     map[vmKey]tables.Row
	spread  map[string]int
	cluster tables.ClusterInfo
	st      styles
}

func (c *rvContext) label(k vmKey) string {
	if c.spread[k.name] > 1 {
		return k.name + " (" + k.ns + ")"
	}
	return k.name
}

var powerWords = map[string]string{"Running": "poweredOn", "Migrating": "poweredOn", "Stopped": "poweredOff", "Paused": "suspended"}

const mib = 1 << 20

// value is the cell for one column of one row, and how many characters a cut removed from it.
func (c *rvContext) value(sh RVSheet, col RVColumn, r tables.Row) (cell any, cut int) {
	switch col.kind {
	case rvClusterName:
		return cellOf(0, tables.Neutralise(c.cluster.Name)), 0
	case rvClusterUID:
		return cellOf(0, tables.Neutralise(c.cluster.UID)), 0
	}
	src := r
	if col.SourceTable != sh.Table {
		k, ok := keyOf(sh.Table, r)
		if !ok {
			return nil, 0
		}
		vm, found := c.vms[k]
		if !found {
			return nil, 0
		}
		src = vm
	}
	v := src.Cells[col.SourceColumn]
	switch col.kind {
	case rvVM:
		k, ok := keyOf(col.SourceTable, src)
		if !ok {
			return nil, 0
		}
		return cellOf(0, tables.Neutralise(c.label(k))), 0
	case rvPower:
		s, _ := v.(string)
		if w := powerWords[s]; w != "" {
			return cellOf(0, w), 0
		}
		return nil, 0
	case rvMiB:
		if b, ok := v.(int64); ok {
			return cellOf(0, (b+mib/2)/mib), 0
		}
		return nil, 0
	case rvPercent:
		if h, ok := v.(int64); ok {
			return cellOf(0, float64(h)/100), 0
		}
		return nil, 0
	case rvFirmware:
		if s, ok := v.(string); ok && s != "" {
			first, _, _ := strings.Cut(s, ",")
			return cellOf(0, strings.TrimSpace(first)), 0
		}
		return nil, 0
	case rvTools:
		if s, _ := v.(string); s == "Connected" {
			return cellOf(0, "toolsOk"), 0
		}
		return nil, 0
	}
	tb, _ := lookup(col.SourceTable)
	def, ok := tb.Column(col.SourceColumn)
	if !ok {
		return nil, 0
	}
	switch x := v.(type) {
	case string:
		if def.Type == tables.TypeTime {
			if t, err := time.Parse(time.RFC3339, x); err == nil {
				return excelize.Cell{StyleID: c.st.date, Value: t.UTC()}, 0
			}
		}
		x = tables.Neutralise(x)
		if r := []rune(x); len(r) > maxCellChars {
			marker := fmt.Sprintf("… [cut: %d characters]", len(r))
			return cellOf(0, string(r[:maxCellChars-len([]rune(marker))])+marker), len(r)
		}
		return cellOf(0, x), 0
	case int64:
		return cellOf(0, x), 0
	}
	return nil, 0
}

// RVToolsWorkbook writes the RVTools layout: the sheets VirtLens can fill, in
// RVTools' order, then a README that says what was left out and what could not
// be read.
func RVToolsWorkbook(w io.Writer, snap *snapshot.Snapshot, info Info) error {
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	st, err := newStyles(f)
	if err != nil {
		return err
	}
	ctx := &rvContext{vms: map[vmKey]tables.Row{}, spread: map[string]int{}, cluster: ClusterOf(snap, info.ClusterFallback), st: st}
	vmsTable, _ := tables.Get("vms")
	vmRows := vmsTable.Select(snap, tables.Query{})
	for _, r := range vmRows {
		if k, ok := keyOf("vms", r); ok {
			ctx.vms[k] = r
			ctx.spread[k.name]++
		}
	}

	for i, sh := range rvMapping {
		name := sh.Name
		if i == 0 {
			if err := f.SetSheetName(f.GetSheetName(0), name); err != nil {
				return err
			}
		} else if _, err := f.NewSheet(name); err != nil {
			return err
		}
	}
	if _, err := f.NewSheet(readmeSheet); err != nil {
		return err
	}

	var cuts []issue
	for _, sh := range rvMapping {
		c, err := writeRVSheet(f, ctx, sh, snap)
		if err != nil {
			return err
		}
		cuts = append(cuts, c...)
	}
	all := tables.All()
	problems := append(collectIssues(snap, all), summaryIssues(snap)...)
	if err := writeReadme(f, st, ctx.cluster, info, append(problems, cuts...)); err != nil {
		return err
	}
	f.SetActiveSheet(0)
	return f.Write(w)
}

func writeRVSheet(f *excelize.File, ctx *rvContext, sh RVSheet, snap *snapshot.Snapshot) ([]issue, error) {
	sw, err := f.NewStreamWriter(sh.Name)
	if err != nil {
		return nil, err
	}
	head := make([]any, len(sh.Columns))
	for i, c := range sh.Columns {
		head[i] = excelize.Cell{StyleID: ctx.st.header, Value: c.Heading}
	}
	if err := sw.SetColWidth(1, len(head), 18); err != nil {
		return nil, err
	}
	if err := sw.SetRow("A1", head); err != nil {
		return nil, err
	}
	tb, _ := lookup(sh.Table)
	var rows []tables.Row
	if s := tb.State(snap); s.Kind != tables.StateRefused && s.Kind != tables.StateNotInstalled {
		rows = tb.Select(snap, tables.Query{})
	}
	var cuts []issue
	line := make([]any, len(head))
	n := 0
	for _, r := range rows {
		if sh.include != nil && !sh.include(r) {
			continue
		}
		n++
		for j, c := range sh.Columns {
			cell, cut := ctx.value(sh, c, r)
			line[j] = cell
			if cut > 0 {
				cuts = append(cuts, issue{fmt.Sprintf("%s, row %d, column %q", sh.Name, n+1, c.Heading), "Cut",
					fmt.Sprintf("The value had %d characters; Excel holds at most %d in a cell, so it was cut and ends with a marker.", cut, maxCellChars)})
			}
		}
		ref, _ := excelize.CoordinatesToCellName(1, n+1)
		if err := sw.SetRow(ref, line); err != nil {
			return nil, err
		}
	}
	return cuts, sw.Flush()
}

func writeReadme(f *excelize.File, st styles, c tables.ClusterInfo, info Info, problems []issue) error {
	rows := [][]any{{cellOf(st.header, "Topic"), cellOf(st.header, "Detail")}}
	add := func(topic, detail string) {
		rows = append(rows, []any{cellOf(st.text, tables.Neutralise(topic)), cellOf(st.text, tables.Neutralise(detail))})
	}
	add("What this is", "An inventory of the OpenShift cluster "+c.Name+" laid out like an RVTools export, so tools that read RVTools files can read it. It was written by VirtLens "+info.Version+", not by RVTools, for "+info.User+" at "+info.At.UTC().Format("2006-01-02 15:04:05")+" UTC.")
	add("Only what exists", "A column appears only when the cluster has a value that means the same thing. There are no placeholder columns. A cell with no known value is empty, never 0.")
	add("Sheets", "Sheet names and column headings are RVTools'. Memory and disk sizes are MiB. Times are UTC. Powerstate is poweredOn, poweredOff or suspended; a VM in any other state (for example starting or unschedulable) has an empty Powerstate.")
	add("Cluster", "VI SDK Server and VI SDK UUID hold the OpenShift cluster's name and unique ID on every row, as RVTools holds the vCenter's, so files from several clusters can be merged and told apart. Cluster holds the cluster name too: an OpenShift cluster is the nearest thing to a vSphere cluster.")
	add("VM names", "The VM column is the VM's name. When the same name exists in more than one namespace, it is written as name (namespace) so that VMs stay one row each wherever a tool joins on name. The namespace is also Resource pool on vInfo.")
	for _, l := range rvLeftOut {
		add("Not written: "+l.Sheet, l.Reason)
	}
	for _, p := range problems {
		add("Not read: "+p.where, p.problem+". "+p.detail)
	}
	return writeRows(f, readmeSheet, rows, []float64{34, 140})
}
