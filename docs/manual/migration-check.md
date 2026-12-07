# Check a VMware migration against the cluster in VirtLens

Upload the RVTools export of the old vCenter on the Migration check page. VirtLens matches each VMware VM to a VM on the cluster and shows what differs.

![Check a VMware migration against the cluster: a diagram of RVTools file, Migration check, Storage classes, Node capacity, drawn inside Your computer, VirtLens, OpenShift cluster.](images/migration-check.drawio.svg)

[Download the diagram](images/migration-check.drawio.svg) to open and edit it in draw.io.

Bold labels show what you upload and run. Grey frames show the surrounding context.

1. RVTools file lists the VMware VMs.
2. Migration check compares it with the cluster.

The cluster answers with storage classes and node capacity.

## Terms used in this page

- **RVTools export**: an `.xlsx` workbook that the RVTools program writes from a vCenter. It has one sheet for each kind of object, such as VMs, disks and networks.
- **Matched**: a VMware VM that VirtLens paired with exactly one VM on the cluster.
- **Ambiguous**: a VMware VM that more than one cluster VM fits, or that shares its cluster VM with another VMware VM. VirtLens lists every candidate and does not choose.
- **Forklift**: the open source project behind the Migration Toolkit for Virtualization. VirtLens takes its readiness rules from Forklift's VMware validation policies.
- **BIOS UUID**: the identifier of the VM's virtual firmware. Forklift writes it into the migrated VM.

## Before you start

- A signed-in VirtLens that reads the cluster the VMs were migrated to.
- The RVTools export of the old vCenter, as an `.xlsx` file of 50 MB at most.

## Upload the file

Open "Migration check" in the side navigation. Choose "Choose file" under "RVTools file" and pick the workbook. VirtLens reads it in memory. It saves nothing to disk. It keeps only the parsed rows, on your session, until you sign out, the session expires, you choose "Clear file", or the file has not been read on the page for 30 minutes.

Under the picker, a line gives the file name, when it was read and the sheets that were read.

A file over a limit is refused with a message that names the limit. The limits include 10 000 VMs and 100 000 rows on one sheet. One upload is read at a time, shared with the workbook comparison, so a second upload at the same moment is told to try again. [Set memory, session and rate limits](limits-and-sizing.md) gives the sizes.

## Read the summary

Six counts head the results: VMware VMs, Matched, Matched with differences, Ambiguous, Not on the cluster and On the cluster only. A note gives the number of templates left out, because templates are not migrated.

When your account may read only some namespaces, a banner says "Matched only against what you can read". A VM listed as not on the cluster may then be in a namespace you cannot read.

## How VirtLens matches

VirtLens tries three methods in this order. A VM matched by one method is not offered to the next:

1. **BIOS UUID.** The file's `SMBIOS UUID` or `VM UUID` against the firmware serial and UUID of the cluster VM and of its running instance. UUIDs are compared without regard to capital letters.
2. **MAC address.** Any MAC address of the VMware VM against the cluster VM's interface addresses.
3. **Name.** Equal without regard to capital letters, or equal to the name Forklift gives a VM whose name is not a valid DNS name. A name that Forklift gave a random suffix, because the name already existed, is not matched.

## Read the lists

- **Matched** has a row for each pair and says which method matched it. Open a row to see each difference with both values: vCPUs, sockets and cores, memory, disk count and sizes, network interface count, MAC addresses, IP addresses and operating system family. A fact that one side does not know, such as the addresses of a stopped VM, is named under "Not compared" and never counted as a difference. The operating system is flagged only when one side is Windows and the other Linux. Disk sizes are compared exactly, so a claim that is larger than the VMware disk shows as a difference.
- **Ambiguous** lists each VMware VM with its candidates and the reason VirtLens did not choose.
- **Not on the cluster** lists VMware VMs with no match, as a readiness report. Open a row to see the findings, the likely instance type, the disk bus and the network model.
- **On the cluster only** lists VMs on the cluster that no VMware VM matched.

Each readiness finding is a rule of Forklift's VMware validation policies and links to the policy file. **Critical** is what the policy says cannot be migrated. **Warning** migrates with a limitation. **Information** is a note.

The likely instance type is VirtLens's own rule, not Forklift's: among the `u1`, `o1`, `cx1` and `m1` instance types that are at least as large in CPU and memory, the one whose memory per CPU is nearest the VM's, then the smallest. Forklift writes `virtio` for the disk bus and network model, and `sata` and `e1000e` when the plan uses compatibility mode.

"What this cannot check" lists the rules whose data an RVTools file does not hold: TPM, passthrough devices, SR-IOV, CPU, NUMA and host affinity, file-system space inside the guest, and disks that are not on a datastore. A VM that those rules would flag is not flagged here.

Long lists show 50 rows at a time. The check has no CSV or workbook.

## Next steps

- [Compare two VirtLens workbooks to see what changed](tutorial-compare-workbooks.md)
- [Fix a VirtLens problem by its symptom](troubleshooting.md)
