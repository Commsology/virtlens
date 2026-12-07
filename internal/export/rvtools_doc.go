package export

import (
	"fmt"
	"strings"
)

// RVToolsMappingMarkdown is docs/rvtools-mapping.md, written from the same
// mapping the workbook is built from, so the two cannot differ. A test compares
// the file with this text; UPDATE_GOLDEN=1 go test ./internal/export rewrites it.
//
// diagram is the diagram block that goes after the short description (manualgen.Diagram.Block), made by the caller so
// that this package does not import the manual generator.
func RVToolsMappingMarkdown(diagram string) string {
	var b strings.Builder
	b.WriteString(`# Map VirtLens columns to RVTools sheets and columns

This page lists each RVTools sheet and column that the VirtLens workbook writes, where each value comes from, and the sheets it leaves out.

` + diagram + `
## Terms used in this page

- **RVTools**: a program for VMware that reads a vCenter and writes every VM, host, disk and network into one Excel workbook. Many tools read its files.
- **Sheet**: one tab of a workbook. RVTools names its sheets, for example vInfo for VMs and vHost for hosts.
- **RVTools layout**: the workbook layout of VirtLens that uses RVTools' sheet names, column names and column order, so a tool built for RVTools files can read it.
- **Heading**: the name in the first row of a column.

This page is made from the code that writes the workbook, so it always matches the version that you run. ` + "`GET /api/v1/export.xlsx?layout=rvtools`" + ` returns a workbook with RVTools' sheet names and column headings, so tools that read RVTools files can read it. The headings are the ones in the heading row of each sheet of a genuine RVTools export. Only the names were kept, with no customer data.

## Rules

- A column is written only when the cluster has a value that means the same thing. A column with no KubeVirt meaning is left out; there are no placeholder columns, and no sibling parser needed one.
- A cell whose value is not known is empty, never 0.
- Memory and disk sizes are whole MiB (bytes ÷ 1 048 576, rounded to the nearest). Times are Excel dates in UTC.
- **Powerstate** is ` + "`poweredOn`, `poweredOff` or `suspended`" + `. Running and Migrating are poweredOn, Stopped is poweredOff, Paused is suspended. Any other status (starting, unschedulable, waiting for a volume) leaves it empty.
- **VM** is the VM's name. When the same name exists in more than one namespace it is written ` + "`name (namespace)`" + ` on every sheet, because tools join on the name. The namespace is also **Resource pool** on vInfo.
- **VI SDK Server** and **VI SDK UUID** hold the OpenShift cluster's name and unique ID on every row, as RVTools holds the vCenter's, so files from several clusters merge and stay separable. **Cluster** holds the cluster name too.
- The columns come in RVTools' order. The sheets come in RVTools' order, then a **README** sheet that lists the sheets not written and anything the user's rights did not let VirtLens read.
- RVTools 4.x also writes a vMetaData sheet (RVTools' version and the time of export). VirtLens does not write it, because it would state RVTools' version for a file RVTools did not make.
- ` + "`vTemplate`" + ` and ` + "`vMigration`" + ` (the registry's names for Templates and Migrations) are not RVTools sheets; they are in the native workbook only.

`)
	// The sheets are written in as many sections as keep each under maxSectionWords, so a section stays short.
	type sheet struct{ name, text string }
	var sheets []sheet
	for _, s := range rvMapping {
		var sb strings.Builder
		fmt.Fprintf(&sb, "### %s\n\nRows: one per row of the %s table", s.Name, s.Table)
		if s.Rule != "" {
			fmt.Fprintf(&sb, ". %s", s.Rule)
		}
		sb.WriteString(".\n\n| RVTools column | VirtLens source | Notes |\n|---|---|---|\n")
		for _, c := range s.Columns {
			fmt.Fprintf(&sb, "| %s | %s | %s |\n", c.Heading, sourceOf(s, c), noteOf(s, c))
		}
		sb.WriteString("\n")
		sheets = append(sheets, sheet{s.Name, sb.String()})
	}
	var groups [][]sheet
	words := 0
	for _, s := range sheets {
		w := len(strings.Fields(s.text))
		if len(groups) == 0 || words+w > sheetSectionWords {
			groups = append(groups, nil)
			words = 0
		}
		groups[len(groups)-1] = append(groups[len(groups)-1], s)
		words += w
	}
	for _, g := range groups {
		heading := "Sheets written"
		if len(groups) > 1 {
			heading += ": " + g[0].name + " to " + g[len(g)-1].name
		}
		b.WriteString("## " + heading + "\n\n")
		for _, s := range g {
			b.WriteString(s.text)
		}
	}
	b.WriteString("## Sheets not written\n\n| RVTools sheet | Why |\n|---|---|\n")
	for _, l := range rvLeftOut {
		fmt.Fprintf(&b, "| %s | %s |\n", l.Sheet, l.Reason)
	}
	b.WriteString("\n## Next steps\n\n- [Export the VirtLens inventory to an Excel workbook](tutorial-export-workbook.md), which saves the workbook in either layout\n- [Compare two VirtLens workbooks to see what changed](tutorial-compare-workbooks.md)\n- [Find a VirtLens table and read its columns and sources](reference-tables.md), where each column's page names its RVTools heading\n")
	return b.String()
}

// sheetSectionWords is the most words one "Sheets written" section holds, under the 800 that a section may hold.
const sheetSectionWords = 600

func sourceOf(s RVSheet, c RVColumn) string {
	switch c.kind {
	case rvClusterName:
		return "the cluster's name (Cluster sheet of the native workbook)"
	case rvClusterUID:
		return "the cluster's unique ID (ClusterVersion `clusterID`)"
	}
	src := c.SourceTable + "." + c.SourceColumn
	if c.SourceTable != s.Table && c.SourceTable != "" {
		return src + " (of the same VM)"
	}
	return src
}

func noteOf(s RVSheet, c RVColumn) string {
	switch c.kind {
	case rvVM:
		return "the VM's name; name (namespace) when the name is not unique"
	case rvPower:
		return "Running, Migrating: poweredOn; Stopped: poweredOff; Paused: suspended; else empty"
	case rvMiB:
		return "bytes as MiB"
	case rvFirmware:
		return "bios or efi; the secure-boot part is dropped"
	case rvTools:
		return "Connected: toolsOk; any other state is empty (not installed and not running cannot be told apart)"
	case rvClusterName, rvClusterUID:
		return "the same on every row"
	}
	notes := map[string]string{
		"vInfo/Total disk capacity MiB":                "the same sum as Provisioned MiB; KubeVirt has no thin or snapshot space to tell them apart",
		"vInfo/Provisioned MiB":                        "sum of the sizes of the VM's data volume, claim and empty-disk volumes (cloud-init, config map and secret volumes are not storage and add nothing); empty when one has no readable size or the only storage is a container or host disk; a VM that also has such a disk shows the sum without it",
		"vInfo/Resource pool":                          "the VM's namespace",
		"vInfo/HW version":                             "the machine type, for example pc-q35-rhel9.6.0",
		"vInfo/PowerOn":                                "when the VM last started running",
		"vInfo/OS according to the configuration file": "the OS named by the VM's template or preference",
		"vInfo/OS according to the VMware Tools":       "what the guest agent reports",
		"vCPU/Cores p/s":                               "cores per socket",
		"vTools/VM Version":                            "the machine type",
		"vHost/# Cores":                                "physical cores; empty on a node whose core count cannot be worked out",
		"vHost/# VMs":                                  "instances placed on the node",
		"vHost/# vCPUs":                                "vCPUs of the instances placed on the node",
		"vHost/vRAM":                                   "memory of the instances placed on the node",
		"vHost/# Memory":                               "the node's memory capacity",
		"vNIC/Speed":                                   "Mbit/s",
		"vDatastore/Type":                              "the storage class's provisioner; a storage class is the nearest thing to a datastore",
		"vSource/Version":                              "the OpenShift version",
		"vCluster/NumHosts":                            "nodes",
		"vNetwork/Network":                             "Pod network, Primary UDN, Primary CUDN or Secondary network",
		"vPartition/Disk":                              "the file system's mount point (a path, or a drive letter on Windows), as RVTools writes it",
		"vPartition/Free %":                            "a percentage, from the Free % column of the Guest file systems table",
		"vCD/Device Node":                              "the drive's name",
	}
	return notes[s.Name+"/"+c.Heading]
}
