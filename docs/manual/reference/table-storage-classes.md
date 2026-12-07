# Read the storage classes table in VirtLens: every column

One row is a StorageClass, the same idea as a datastore in RVTools. This page describes all 19 columns. Each column names its source.

![Read a VirtLens table page: rows, columns and sources: a diagram of Table page, One table per kind of object, Column: source and dash rule, API server, Same columns in CSV and workbook, drawn inside Your browser, VirtLens, OpenShift cluster.](images/reference-tables.drawio.svg)

[Download the diagram](images/reference-tables.drawio.svg) to open and edit it in draw.io.

Bold labels show what a table page describes. Grey frames show the surrounding context.

1. A table lists one kind of object.
2. Each column states where its value comes from.
3. The screen, the CSV file and the workbook use the same columns.

This page is made from VirtLens's own registries, so it always matches the version that you run.

## Terms used in this page

- **Row**: one line of the table. The first section of this page says what a row is.
- **Resource**: a kind of Kubernetes object, named by its plural name and API group, such as `storageclasses.storage.k8s.io`. VirtLens lists it with your own token.
- **Key**: the short name of a column, such as `status`. A filter and a search token use it.
- **Dash**: how an empty cell looks (`–`). It means that the value is not known, or that there is nothing to show. It is never 0.
- **not known**: VirtLens could not find out the value, for example because your rights do not allow it to read the object. The cell or the table says why.
- **None**: there is nothing to show, for example a VM that has no backup.
- **RVTools layout**: a workbook layout that tools built for RVTools can read. It is an export option, and the page names the RVTools sheet and heading of each value.

One row is a StorageClass, the same idea as a datastore in RVTools. Use the table to compare classes, see how many claims and how much requested space each holds, and, for Ceph, how full the pool is.

## Where the rows come from

- **Rows:** one per object listed from `storageclasses.storage.k8s.io`, read with your own token. You need the right to list it.
- **RVTools layout:** the rows are written to the RVTools sheet `vDatastore`.

## When the table is not known

A dash (`–`) is how an empty cell looks. It means one of two things: VirtLens could not find out the value (not known), or there is nothing to show (none). It is empty in a CSV file and a workbook, and it is never 0. Each column section says when its cell is a dash and which of the two it means. See [what a dash means](not-known.md). The whole table can also be not known, and then it shows one of these sentences:

- **The cluster does not serve it:** `storageclasses.storage.k8s.io` is not installed on this cluster (the cluster does not serve it), so there is nothing to list here.
- **Your rights do not allow listing it:** Not readable: your rights do not allow listing `storageclasses.storage.k8s.io`. The notice at the top of the page says which role would allow it.

With several clusters, a table read across them has a first column, **Cluster**: The cluster the row was read from: the name in the clusters file.

## Columns (part 1 of 5)

### Storage class

The name of the StorageClass.

- **Key:** `name`
- **Where the value comes from:** `metadata.name` of the StorageClass.
- **When the cell is a dash:** Never. Every class has a name.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** searched as text, anywhere in the cell, ignoring case.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Storage class`. The RVTools layout writes it as `Name`.

### Provisioner

The CSI driver that creates the volumes.

- **Key:** `provisioner`
- **Where the value comes from:** provisioner of the StorageClass.
- **When the cell is a dash:** Never. The field is required on a StorageClass.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Provisioner`. The RVTools layout writes it as `Type`.

### Default

Whether a claim that names no class gets this one.

- **Key:** `default`
- **Where the value comes from:** Yes when the StorageClass annotation `storageclass.kubernetes.io/is-default-class` (or the older beta one) is true, otherwise No.
- **When the cell is a dash:** Never. A class without the annotation shows No.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Default`.

### Virtualization default

Whether this is the class a VM disk gets when no class is named (`storageclass.kubevirt.io/is-default-virt-class`).

- **Key:** `virtDefault`
- **Where the value comes from:** Yes when the StorageClass annotation `storageclass.kubevirt.io/is-default-virt-class` is true, otherwise No.
- **When the cell is a dash:** Never. A class without the annotation shows No.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Virtualization default`.

### Reclaim policy

Delete removes the volume when its claim is deleted; Retain keeps it.

- **Key:** `reclaimPolicy`
- **Where the value comes from:** reclaimPolicy of the StorageClass.
- **When the cell is a dash:** A dash when the StorageClass object has no reclaimPolicy field.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Reclaim policy`.

### Binding mode

Immediate creates the volume at once; WaitForFirstConsumer waits until a VM or pod uses the claim.

- **Key:** `volumeBindingMode`
- **Where the value comes from:** volumeBindingMode of the StorageClass.
- **When the cell is a dash:** A dash when the StorageClass object has no volumeBindingMode field.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Binding mode`.


## Columns (part 2 of 5)

### Expansion allowed

Whether a claim of this class can be made larger.

- **Key:** `allowExpansion`
- **Where the value comes from:** allowVolumeExpansion of the StorageClass: Yes for true, No for false.
- **When the cell is a dash:** A dash when the field is not set on the StorageClass.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Expansion allowed`.

### PVCs

Claims that name this class. Not known unless you may read the claims of every namespace.

- **Key:** `pvcCount`
- **Where the value comes from:** Counted by VirtLens: the PersistentVolumeClaims whose `spec.storageClassName` is this class. It is 0 when no claim names it.
- **When the cell is a dash:** Empty unless your user read the claims of every namespace.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `PVCs`.

### Requested

The sum of the sizes the claims of this class ask for. Not known unless you may read the claims of every namespace.

- **Key:** `requested`
- **Where the value comes from:** Summed by VirtLens: `spec.resources.requests.storage` of every claim that names this class. It is 0 when no claim names it.
- **When the cell is a dash:** Empty unless your user read the claims of every namespace, and also when one claim of the class has no readable storage request, because the sum would be too low.
- **Type:** size in bytes. The screen shows it in KiB, MiB or GiB; a CSV file and a workbook hold the number of bytes.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Requested (bytes)`. The RVTools layout writes it as `Provisioned MiB`.

### Capacity

Ceph classes only: the pool's figures from Prometheus, which need the right to read cluster-wide metrics. Capacity is what the pool stores plus what it can still take. A CephFS class that names no data pool shows its file system's first data pool, named \<file system\>-data0 as Rook names it. Empty for any other storage and when Prometheus has no figure.

- **Key:** `capacity`
- **Where the value comes from:** Metrics, Ceph classes only: the sum of `ceph_pool_stored` and `ceph_pool_max_avail` (templates m15-ceph-stored and m15-ceph-max-avail) for the pool the Ceph pool column names.
- **When the cell is a dash:** A dash for a class that is not Ceph or names no pool, when Prometheus has no figure for the pool, and when metrics were not read.
- **Type:** size in bytes. The screen shows it in KiB, MiB or GiB; a CSV file and a workbook hold the number of bytes.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Capacity (bytes)`. The RVTools layout writes it as `Capacity MiB`.


## Columns (part 3 of 5)

### Used

Ceph classes only: the pool's figures from Prometheus, which need the right to read cluster-wide metrics. Capacity is what the pool stores plus what it can still take. A CephFS class that names no data pool shows its file system's first data pool, named \<file system\>-data0 as Rook names it. Empty for any other storage and when Prometheus has no figure.

- **Key:** `used`
- **Where the value comes from:** Metrics, Ceph classes only: `ceph_pool_stored` (template m15-ceph-stored) for the pool the Ceph pool column names.
- **When the cell is a dash:** A dash for a class that is not Ceph or names no pool, when Prometheus has no figure for the pool, and when metrics were not read.
- **Type:** size in bytes. The screen shows it in KiB, MiB or GiB; a CSV file and a workbook hold the number of bytes.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Used (bytes)`. The RVTools layout writes it as `In Use MiB`.

### Free

Ceph classes only: the pool's figures from Prometheus, which need the right to read cluster-wide metrics. Capacity is what the pool stores plus what it can still take. A CephFS class that names no data pool shows its file system's first data pool, named \<file system\>-data0 as Rook names it. Empty for any other storage and when Prometheus has no figure.

- **Key:** `free`
- **Where the value comes from:** Metrics, Ceph classes only: `ceph_pool_max_avail` (template m15-ceph-max-avail) for the pool the Ceph pool column names.
- **When the cell is a dash:** A dash for a class that is not Ceph or names no pool, when Prometheus has no figure for the pool, and when metrics were not read.
- **Type:** size in bytes. The screen shows it in KiB, MiB or GiB; a CSV file and a workbook hold the number of bytes.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Free (bytes)`. The RVTools layout writes it as `Free MiB`.

### Ceph pool

For a Ceph class, the cluster and pool (or file system) its parameters name. Not known for any other kind of storage, or when the class does not name one.

- **Key:** `pool`
- **Where the value comes from:** The parameters of the StorageClass. RBD class (provisioner ending `rbd.csi.ceph.com`): clusterID and pool. CephFS class (provisioner ending `cephfs.csi.ceph.com`): clusterID and fsName, and the pool parameter when there is one.
- **When the cell is a dash:** A dash for a class that is not RBD or CephFS, or whose parameters lack the cluster ID or the pool or file system name.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Ceph pool`.


## Columns (part 4 of 5)

### Shares pool with

Other classes on the same Ceph pool. They draw on one capacity, so the usage of the pool counts every class's data and the classes' percentages can add up to more than 100 %. none means no other class; not known means the class is not Ceph or names no pool.

- **Key:** `sharedPoolWith`
- **Where the value comes from:** Worked out by VirtLens: the other classes whose driver kind, Ceph cluster and pool (or file system and data pool) are the same as this class's. It reads none when there is no other.
- **When the cell is a dash:** A dash when the Ceph pool column is empty: the class is not Ceph or names no pool.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Shares pool with`.

### Pool note

Why usage over 100 % is not an error, when the class shares a pool.

- **Key:** `poolNote`
- **Where the value comes from:** Written by VirtLens when the class shares its Ceph pool with another class.
- **When the cell is a dash:** A dash when the class does not share a pool, including when it is not Ceph or names no pool.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Pool note`.

### Access modes

The access modes the class's storage profile allows, with the volume mode each goes with. Not known if the profile cannot be read.

- **Key:** `accessModes`
- **Where the value comes from:** The StorageProfile that has the same name as the class: the accessModes of `status.claimPropertySets`, else of `spec.claimPropertySets`, each with its volumeMode.
- **When the cell is a dash:** A dash when there is no StorageProfile of that name, when StorageProfiles could not be read or the cluster has none, or when the profile lists no access mode.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Access modes`.

### Volume mode

Block or Filesystem, from the class's storage profile.

- **Key:** `volumeMode`
- **Where the value comes from:** The StorageProfile that has the same name as the class: the distinct volumeMode values of `status.claimPropertySets`, else of `spec.claimPropertySets`.
- **When the cell is a dash:** A dash when there is no StorageProfile of that name, when StorageProfiles could not be read or the cluster has none, or when the profile names no volume mode.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Volume mode`.


## Columns (part 5 of 5)

### Clone strategy

How CDI copies a disk on this class: csi-clone, snapshot or copy. The profile's own setting, else the one CDI found.

- **Key:** `cloneStrategy`
- **Where the value comes from:** The StorageProfile that has the same name as the class: `spec.cloneStrategy`, else `status.cloneStrategy`.
- **When the cell is a dash:** A dash when there is no StorageProfile of that name, when StorageProfiles could not be read or the cluster has none, or when neither field is set.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Clone strategy`.

### Console

Link to the storage class in the OpenShift web console. Empty when the console address could not be read.

- **Key:** `console`
- **Where the value comes from:** The web console address (Console `status.consoleURL`, an http or https address only) joined to the kind, namespace and name of the storage class.
- **When the cell is a dash:** When the console address cannot be read or is not an http or https address, or when the row stands for something that has no page in the console.
- **Type:** web address.
- **Filter:** none.
- **Sort:** no.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Console`.


## Next steps

- [Find a VirtLens table and read its columns and sources](reference-tables.md)
- [Filter a VirtLens table with key:value search tokens](search-tokens.md)
- [Save, import and share a view of a VirtLens table](saved-views.md)
- [Find why VirtLens shows Not known or a dash in a cell](troubleshoot-not-known.md)
- [Export the VirtLens inventory to an Excel workbook](tutorial-export-workbook.md)
