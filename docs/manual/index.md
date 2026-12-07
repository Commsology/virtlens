# What VirtLens is and what it shows about your cluster

VirtLens lists the VMs, nodes, disks and networks of an OpenShift Virtualization cluster, shows what is wrong and exports it. Only optional checkups write.

![What VirtLens shows about your cluster: a diagram of API server, Inventory tables, Health findings, Reports, Exports, drawn inside OpenShift cluster, VirtLens.](images/index.drawio.svg)

[Download the diagram](images/index.drawio.svg) to open and edit it in draw.io.

Bold labels show what VirtLens shows. Grey frames show the surrounding context.

1. Inventory tables: VMs, nodes, disks, networks.
2. Health findings: what is wrong.
3. Reports: capacity, right-sizing, showback.
4. Exports: workbook and CSV files.

## Terms used in this page

- **OpenShift Virtualization**: the part of OpenShift that runs virtual machines. It is built on KubeVirt.
- **VM**: a virtual machine, which is a KubeVirt `VirtualMachine` object. It exists whether or not the machine is running.
- **Node**: an OpenShift worker or control-plane machine that runs VMs.
- **Finding**: the result of one health check about one or more objects. A finding has a severity of error, warning or information.

## What VirtLens shows

VirtLens reads your cluster and shows:

- **Inventory**: VMs, nodes, disks, network interfaces, networks, snapshots, storage, quotas, templates and migrations, each in a table that you can filter, sort, search and export.
- **Health**: checks that say what is wrong, which objects it affects, and where to read about the fix.
- **Topology**: drawings of how VMs, nodes, storage and networks connect.
- **Reports**: capacity headroom, node drain readiness, right-sizing, backup coverage and others, for the questions that VMware administrators ask when they move to OpenShift.
- **Export**: a spreadsheet of any table, or of the whole estate, in a layout that tools built for RVTools can read.

VirtLens does not create, change or delete anything in the cluster. The one exception is the optional checkups feature, which an administrator must turn on with `--enable-checkups`. A checkup creates objects in a namespace that you name and confirm. [How VirtLens reads your cluster with your own token](read-only.md) explains it.

## Where VirtLens runs

VirtLens is one program with one back end and two front ends:

- **The standalone web interface** runs on your laptop against any cluster, or inside the cluster with its own address. It is the only front end that covers several clusters at once.
- **The OpenShift console plugin** adds VirtLens pages to the console, for administrators. It shows the same data, because it calls the same back end.

Both front ends use the data that your own account may read. [How VirtLens reads your cluster with your own token](read-only.md) explains this.

## Try it without a cluster

Demo mode serves a made-up cluster, so you can look at every page before you connect a real one. [Start VirtLens and sign in to a cluster or the demo](getting-started.md) shows how.

## Next steps

- [Start VirtLens and sign in to a cluster or the demo](getting-started.md)
- [How VirtLens reads your cluster with your own token](read-only.md)
- [Understand a dash or "Not known" in a VirtLens table](not-known.md)
- [Install VirtLens on an OpenShift cluster with Helm](tutorial-install.md), the first of eight step-by-step tutorials
- [Install, upgrade and remove VirtLens with Helm](install-with-helm.md), the start of the administrator's guide
- [Fix a VirtLens problem by its symptom](troubleshooting.md)
