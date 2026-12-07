# Read the certificates table in VirtLens: columns and sources

This page describes the Certificates table of VirtLens: what a row is, where the rows come from, and where each column gets its value.

![Read a VirtLens table page: rows, columns and sources: a diagram of Table page, One table per kind of object, Column: source and dash rule, API server, Same columns in CSV and workbook, drawn inside Your browser, VirtLens, OpenShift cluster.](images/reference-tables.drawio.svg)

[Download the diagram](images/reference-tables.drawio.svg) to open and edit it in draw.io.

Bold labels show what a table page describes. Grey frames show the surrounding context.

1. A table lists one kind of object.
2. Each column states where its value comes from.
3. The screen, the CSV file and the workbook use the same columns.

This page is made from VirtLens's own registries, so it always matches the version that you run.

## Terms used in this page

- **Row**: one line of the table. The first section of this page says what a row is.
- **Key**: the short name of a column, such as `status`. A filter and a search token use it.
- **Dash**: how an empty cell looks (`–`). It means that the value is not known, or that there is nothing to show. It is never 0.
- **not known**: VirtLens could not find out the value, for example because your rights do not allow it to read the object. The cell or the table says why.
- **None**: there is nothing to show, for example a VM that has no backup.

One row per certificate VirtLens can say something about: cert-manager Certificates, the kubelet certificates of each node, the client certificates shown to the API server, and platform certificates whose expiry VirtLens cannot read. It shows when each one expires and whether that is a problem.

## Where the rows come from

- **Rows:** made from results over several kinds of object, not from one list. Each column gives its own source.

## When the table is not known

A dash (`–`) is how an empty cell looks. It means one of two things: VirtLens could not find out the value (not known), or there is nothing to show (none). It is empty in a CSV file and a workbook, and it is never 0. Each column section says when its cell is a dash and which of the two it means. See [what a dash means](not-known.md). The whole table can also be not known, and then it shows one of these sentences:

- **Not built from one resource:** the table has no single resource that can be missing. Its note, when it has one, says what could not be read.

With several clusters, a table read across them has a first column, **Cluster**: The cluster the row was read from: the name in the clusters file.

## Columns (part 1 of 3)

### Name

The certificate: a cert-manager Certificate's name, or what the row is about (a kubelet's certificate and its node, the API server's client certificates, KubeVirt's own).

- **Key:** `name`
- **Where the value comes from:** For a cert-manager Certificate, `metadata.name`. For the other rows, a fixed text that names the certificate, with the node's name added for a kubelet certificate.
- **When the cell is a dash:** Never. Every row has a name.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** searched as text, anywhere in the cell, ignoring case.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Name`.

### Kind

What sort of certificate the row is.

- **Key:** `kind`
- **Where the value comes from:** A fixed word for each sort of row: cert-manager Certificate, Kubelet client certificate, Kubelet serving certificate, API server client certificates, and three platform kinds whose expiry is not read.
- **When the cell is a dash:** Never. Every row is one of those kinds.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Kind`.

### Namespace

A cert-manager Certificate's namespace. Empty for the platform's certificates.

- **Key:** `namespace`
- **Where the value comes from:** cert-manager Certificate `metadata.namespace`.
- **When the cell is a dash:** Always for rows that are not a cert-manager Certificate.
- **Type:** text.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** searched as text, anywhere in the cell, ignoring case.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Namespace`.

### Issuer

The issuer a cert-manager Certificate names, as kind/name. Empty where VirtLens does not read one.

- **Key:** `issuer`
- **Where the value comes from:** cert-manager Certificate `spec.issuerRef`, as kind/name. The kind is Issuer when the Certificate gives none.
- **When the cell is a dash:** For every row that is not a cert-manager Certificate, and for a Certificate whose issuerRef has no name.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Issuer`.

### Not after

When the certificate expires, in UTC. For a kubelet's certificate it is worked out from the seconds Prometheus says are left, at the time the metrics were read. Empty when VirtLens could not tell.

- **Key:** `notAfter`
- **Where the value comes from:** For a cert-manager Certificate, `status.notAfter`. For a kubelet certificate, the time the metrics were read plus the seconds left that Prometheus gives (query templates m20-kubelet-client-cert and m21-kubelet-serving-cert, series `kubelet_certificate_manager_client_ttl_seconds` and `kubelet_certificate_manager_server_ttl_seconds` for the node).
- **When the cell is a dash:** When the date cannot be read: the certificate is not issued yet, `status.notAfter` is not a time, the metric has no series for the node, or the expiry is held only in a Secret, which VirtLens never reads. Always for the API server's client certificates, for which only an estimate of the days left exists.
- **Type:** date and time.
- **Filter:** none.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Not after`.


## Columns (part 2 of 3)

### Days left

Whole days until it expires, rounded down; negative once it has. For the API server's client certificates it is an estimate (see the reason). Empty when VirtLens could not tell: never 0.

- **Key:** `daysLeft`
- **Where the value comes from:** The time to the expiry in whole days, rounded down. For a cert-manager Certificate, `status.notAfter` minus the time the snapshot was taken. For a kubelet certificate, the seconds left that Prometheus gives. For the API server's client certificates, the first percentile of `apiserver_client_certificate_expiration_seconds` (query template m22-apiserver-client-cert), which is an estimate.
- **When the cell is a dash:** When the date cannot be read, for the same reasons as Not after. The cell is never 0 for a missing figure.
- **Type:** whole number.
- **Filter:** equals, at least, or at most.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Days left (days)`.

### Source

Where the figure was read: a cert-manager Certificate's status, or a Prometheus metric. Never a Secret: VirtLens does not read them.

- **Key:** `source`
- **Where the value comes from:** A fixed text for each sort of row: the cert-manager Certificate status, the name of the Prometheus metric, or the words that say the expiry is held in Secrets that are not read.
- **When the cell is a dash:** Never. Every row says where its figure is read, or that it is not read.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** no.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Source`.

### Renews itself

Yes when cert-manager has a renewal scheduled (and the policy does not disable it), or the kubelet or KubeVirt renews its own certificate. No when cert-manager has none. Not known when VirtLens cannot tell.

- **Key:** `autoRenews`
- **Where the value comes from:** For a cert-manager Certificate, a rule: Yes when `status.renewalTime` is a valid time and `spec.renewal.policy` is not Disabled, and No otherwise; Not known when it has not been issued, or its notAfter cannot be read. Kubelet certificates and KubeVirt's own certificates are fixed as Yes, because the platform renews them. The other platform rows are fixed as Not known.
- **When the cell is a dash:** The cell is never empty. When VirtLens cannot tell, it shows the words Not known: the certificate has not been issued, its notAfter time cannot be read, or the row is a platform certificate whose renewal is not known.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Renews itself`.


## Columns (part 3 of 3)

### Status

A cert-manager certificate with no renewal due: Expires within 30 days when fewer than 30 days remain, Expires within 7 days when fewer than 7 remain, Expired at its expiry. One that cert-manager will renew by its renewal time is Renewal scheduled, not a problem; one past that time is judged by the rules for a certificate with no renewal due. A kubelet's or the API server's client certificate is renewed by the platform at 70 to 90 percent of its life and VirtLens does not read its lifetime, so it is only ever information: Expires within 3 days when fewer than 3 days remain, Expired at its end. The API server's figure is an estimate and its status says so. Not known when the date could not be read: that is never Valid.

- **Key:** `status`
- **Where the value comes from:** A judgement VirtLens makes from the days left, the renewal time and the renewal policy, with the thresholds named in the Help text. The Health view check CT001 uses the same judgement.
- **When the cell is a dash:** The cell is never empty. When the expiry date cannot be read, it shows the words Not known.
- **Type:** label with a fixed set of values, shown as a coloured tag.
- **Filter:** equals, or is one of. The filter panel shows a count for each value.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Status`.

### Reason

Why the status is what it is when that is not obvious: why the date is not known, an overdue or disabled renewal, or that the figure is an estimate.

- **Key:** `reason`
- **Where the value comes from:** A sentence VirtLens writes: why the date is not known, that a renewal is scheduled, overdue or disabled, or that the figure is an estimate.
- **When the cell is a dash:** When the status needs no explanation, for example a valid certificate with no renewal time to report.
- **Type:** text.
- **Filter:** equals, is one of, or contains.
- **Sort:** yes.
- **Shown by default:** yes.
- **Global search:** not searched.
- **Export:** a CSV file and a workbook sheet hold it under the heading `Reason`.

### Console

Link to the Certificate in the OpenShift web console. Empty when the console address could not be read.

- **Key:** `console`
- **Where the value comes from:** The web console address (Console `status.consoleURL`, an http or https address only) joined to the kind, namespace and name of the Certificate.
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
