# Find why VirtLens shows Not known or a dash in a cell

A dash or "Not known" always comes with a reason. This page lists the reasons that VirtLens gives, what each one means, and what to do about it.

![Find why VirtLens shows Not known or a dash: a diagram of Cell shows a dash, Reason text, What to do, drawn inside VirtLens.](images/troubleshoot-not-known.drawio.svg)

[Download the diagram](images/troubleshoot-not-known.drawio.svg) to open and edit it in draw.io.

Bold labels show how to use this page.

1. Find the cell or banner.
2. Match the words of the reason.
3. Do what the row says.

## Terms used in this page

- **A dash or "Not known"**: VirtLens could not find out the value. It never means zero or healthy. [Understand a dash or "Not known" in a VirtLens table](not-known.md) explains this.
- **Refusal**: a read that the cluster's API refused for your account.
- **Banner**: the notice at the top of a page that names each refusal and a role that would allow the read.

## How to use this page

1. Read the reason in the banner at the top of the page, in the message that heads the table, or in the reason column.
2. Find its first words in the tables of this page. The sections follow the parts of VirtLens. Search the page for the first words.
3. Follow the fix. Where a reason is filled in with a name or a number, the table shows the fixed words and leaves the name out.

Most reasons come from three causes: your account may not read the object, the cluster does not have the object, or Prometheus did not answer. The page "Fix a VirtLens problem by its symptom" starts from what you see.


## Reads the cluster refused or could not make

These reasons appear in the banner at the top of a page, and in the message that heads a table. Several tables and reports use the same words, so they are listed once.

| Words in the reason | What it means | What to do |
|---|---|---|
| `Your rights do not allow listing VM`; `Your rights do not allow listing running` | The cluster's API refused a list of VM snapshots or of running VMs for your account. Cells that need them show Not known. | Ask a cluster administrator for a role that lets you list that kind. The banner names the role. |
| `your rights do not allow listing`; `your rights do not allow reading it` | The cluster's API refused the read of the kind that the sentence names, for your account. Cells that need it show Not known. | Ask a cluster administrator for a role that lets you read that kind, or sign in as an account that can. |
| `not complete: more than 50000 objects`; `has more than 50000 objects, so VirtLens stopped reading it` | The cluster holds more objects of that kind than VirtLens reads in one snapshot (`--max-objects-per-kind`, `--max-event-objects` for Events, or `--max-objects` for all kinds together), or the read passed its memory limit (`--max-snapshot-size`, which says "more than 512 MiB"). VirtLens stopped reading it and keeps none of it, so everything that needs it shows Not known. It never shows the first part as if it were all. | Ask the person who runs VirtLens to raise `maxObjectsPerKind` or `maxObjects`, with the pod's memory. [Set memory, session and rate limits for VirtLens](limits-and-sizing.md) explains the limits. |
| `so OADP's backups are not known.`; `so Kasten is not known.`; `so the newest restore point is not known.` | VirtLens could not list the objects that say what OADP's backups, Kasten's policies or Kasten's restore points are, because your rights do not allow it or because the kind holds more objects than VirtLens reads. The sentence before these words says which; a kind stopped for size says "the list of ... has more than N objects, so VirtLens stopped reading it". | For a refusal, ask for the role the banner names. For a kind stopped for size, ask the person who runs VirtLens to raise `maxObjectsPerKind`, `maxObjects`, `maxEventObjects` or `maxSnapshotSizeMiB`, with the pod's memory. |
| `so Regional DR is not known.`; `so the VMs on each node are not known.`; `so the kubelets' certificates cannot be matched to them` | VirtLens could not list the volume replication groups (Regional DR), the running VMs (the VMs on each node) or the nodes (the kubelets' certificates), because your rights do not allow it or because the kind holds more objects than VirtLens reads. The sentence before these words says which. | For a refusal, ask for the role the banner names. For a kind stopped for size, ask the person who runs VirtLens to raise `maxObjectsPerKind`, `maxObjects`, `maxEventObjects` or `maxSnapshotSizeMiB`, with the pod's memory. |

## Reads the cluster refused or could not make, continued

These reasons continue the table in the section before.

| Words in the reason | What it means | What to do |
|---|---|---|
| `so this is not known.` | A headline card of a report counts one kind of object (VMs, or nodes), and that kind was not read: your rights do not allow listing it, or it held more than VirtLens reads and was stopped for size. The card shows no number, because a count of nothing read would say none. The words before it say which. | For a refusal, ask for the role the banner names. For a kind stopped for size, ask the person who runs VirtLens to raise the limit the notice names. |
| `the cluster does not serve`; `the inventory never listed`; `The cluster does not serve`; `the recording this inventory comes from` | The cluster has no such kind of object, because the operator that provides it is not installed, or the recording of a cluster that VirtLens reads never listed it. VirtLens shows "not installed", not an empty table. The cluster does not serve the kind until the operator that provides it is installed. | Install the operator if you want the table to fill. Otherwise nothing is wrong. |
| `could not be read: the cluster answered`; `could not be read: the cluster did not` | A read other than a refusal failed. The cluster answered with an error, or did not answer in time. The rest of the inventory is still shown. | Wait for the next refresh, which is every 60 seconds by default. If it repeats, read the VirtLens pod's log and check that the API server is healthy. |
| `could not be checked: it is read only by` | The checkups table is read only by an account that may list ConfigMaps and Jobs, and yours may not. | Ask for a role that lists ConfigMaps and Jobs in the namespaces you care about. |
| `Partly shown:` | Some of the kinds that make up a table, or some of your namespaces, were refused. The rows shown are the ones you may read. | Read the notice at the top of the page. It says which role would allow the rest. |
| `no inventory was read`; `no metrics were read for this snapshot` | VirtLens had no inventory, or no metrics reading, for this view when it was asked. | Reload after the first read finishes. An inventory that never loads is a problem with the cluster read: see "Why is a VirtLens table empty?". |

## Prometheus and the metric columns

These reasons appear in the message of a table whose usage columns show a dash, in the status of metrics, and on the dashboard.

| Words in the reason | What it means | What to do |
|---|---|---|
| `metrics loading`; `usage loading` | The first reading of figures has not arrived yet. VirtLens reads them in the background, and a slow Prometheus never delays the page. While metrics or usage are loading, the columns show the state. | Wait and look again. A reading is made at each refresh. |
| `You are signed in with a certificate,` | You signed in with a client certificate, and Prometheus accepts only a bearer token. | Sign out and sign in with a token, for example from `oc whoami -t`. |
| `VirtLens has no address for Prometheus.`; `VirtLens could not find the monitoring` | VirtLens does not know where Prometheus is. Outside a pod it reads the address from the `thanos-querier` route in `openshift-monitoring` with your token, and it could not. | Set `prometheus.url` in the chart, or start VirtLens with `--prometheus-url`. Use an address you trust: VirtLens sends your token to it. |
| `You may read metrics only for your own` | You may not read cluster-wide metrics, so VirtLens asks on the one-namespace port, 9092, and has no address for it from where it runs. | Set `prometheus.tenancyUrl` in the chart, or start VirtLens with `--prometheus-tenancy-url`, or give your account the `cluster-monitoring-view` role. |
| `You can read no namespace, so there are` | Your account may read no namespace, so there is nothing to ask Prometheus about. | Ask for the `view` role in at least one namespace. |
| `Prometheus refused your token (HTTP` | Prometheus answered with a refusal. Your account may lack the right to read metrics here. VirtLens does not ask again with the same token. | Give your account `cluster-monitoring-view`, or the `view` role in the namespaces you want, and sign in again. |

## Prometheus and the metric columns, continued

These reasons also appear in the message of a table whose usage columns show a dash, and on the dashboard.

| Words in the reason | What it means | What to do |
|---|---|---|
| `Prometheus did not answer in time.`; `Prometheus did not answer.` | Prometheus did not reply before the time limit, or the connection failed without an error that VirtLens can show. | Check that the Thanos querier pods run in `openshift-monitoring`. If the limit is too short for a large cluster, raise `prometheus.metricsTimeout` (30 seconds by default). |
| `Prometheus did not answer:` | The connection to Prometheus failed. The text after the colon is the network error, with the address removed. | Read the error: a refused connection means nothing listens at the address, and a certificate error means the CA that signs Prometheus's certificate is not trusted (the chart passes only the cluster's service CA unless you set `prometheus.caConfigMap` to a ConfigMap that holds the CA). |
| `Prometheus did not answer some queries.`; `Prometheus did not answer within`; `Prometheus did not answer the usage` | Prometheus answered some queries of a read, or none within the read's own deadline. The figures that were not answered show a dash. | Raise `prometheus.metricsTimeout` (30 seconds by default) or `prometheus.usageTimeout` (2 minutes by default), or check how loaded Prometheus is. |
| `Prometheus answered but has no` | Prometheus answers, but a series that VirtLens needs is missing, for example the series that lists VMs. The status of metrics is No data. | Check that the OpenShift Virtualization operator is installed and that its metrics are scraped. |
| `Prometheus holds no CPU figure for any`; `Prometheus holds no`; `Prometheus holds no ceph_health_status` | A figure that this value needs is not in Prometheus. The text names the series, for example the Ceph health figure. | Check that the component that produces the series runs and is scraped. For Ceph, that is the storage operator's monitoring. |
| `VirtLens took no metrics reading, so`; `Metrics are still loading, so real load`; `Prometheus could not be read, so real`; `Prometheus has no data, so real load is` | The dashboard's real-load cards need a metrics reading, and there is none or it failed. The text after the colon is the reason from this table. Prometheus could not be read, or has no data, for the figure that the card needs. While the first reading is still running, the dashboard says once at its top that metrics are loading, and the card shows a dash with the text behind its "Why is this not known?" button. | Fix the reason named after the colon. While metrics are loading, wait and look again. |
| `the figure was not read (it is read only`; `the alerts were not read (they are read`; `the Ceph health figure was not read (it`; `the deprecated machine types are a` | This figure is cluster-wide, and VirtLens reads it only for an account with the right to read cluster-wide metrics. Yours has the one-namespace right only, or the figure was not asked for. | Give the account `cluster-monitoring-view` if it needs to see this check. |
| `This VirtLens cannot read usage over` | This VirtLens has no way to read usage over days, for example because it serves recorded data. | Use a VirtLens that reads a cluster. |
| `This server shows recorded data, which` | The server serves a recording, not a live cluster, so there is no history. | Use a VirtLens that reads a cluster. |

## Alertmanager and the firing alerts

VirtLens reads firing alerts from Alertmanager with the signed-in person's own token, because only Alertmanager knows which alerts a silence or an inhibition holds back. When it cannot read Alertmanager, it shows no alert as firing and the check PL003 says why in one of these sentences.

| Words in the reason | What it means | What to do |
|---|---|---|
| `You may not read Alertmanager (the right is get on alertmanagers/api, named main, in openshift-monitoring), and a silence can be seen only there` | Your account may not `get` the `alertmanagers/api` resource named `main` in `openshift-monitoring`, or the cluster could not be asked. | Ask for the role `monitoring-alertmanager-view`. |
| `VirtLens has no address for Alertmanager` | No address is set and VirtLens cannot find one. | Set `alertmanager.url` in the chart, or start VirtLens with `--alertmanager-url`. Use an address you trust: VirtLens sends your token to it. |
| `VirtLens could not find the alertmanager-main` | VirtLens could not read the `alertmanager-main` route of `openshift-monitoring` with your token. | Set `alertmanager.url` or `--alertmanager-url`, or ask for the right to read the route. |
| `Alertmanager refused your token` | Alertmanager answered 401 or 403. | Check your right to read Alertmanager, as in the first row. |
| `Alertmanager did not answer` | Alertmanager could not be reached, or answered with an error. The text after the colon says what happened. | Check that the address is right and that Alertmanager runs. |
| `Alertmanager answered, but` | Alertmanager's answer was not a list of alerts. | Check that the address is Alertmanager's own port 9094, not another service. |

## A VM's availability and history

These reasons appear on a VM's page, where availability is the share of the last days in which the VM ran.

| Words in the reason | What it means | What to do |
|---|---|---|
| `Availability was not read.` | No availability figure was asked for. | Reload the page. |
| `This VM's name cannot be used in a` | The VM's name is not a valid Kubernetes name, so VirtLens will not put it into a query. | None. VirtLens refuses names that could change a query. |
| `The VM was created less than five` | Availability needs at least five minutes of history. | Wait. |
| `A query that availability needs failed,` | A Prometheus query for availability failed. | See the section Prometheus and the metric columns. |
| `Prometheus holds no history for this` | Prometheus has no figure for this namespace at all. | Check that the namespace's metrics are scraped. |
| `Prometheus keeps less history than` | Prometheus holds fewer days than the window needs. The text gives both dates. | Give Prometheus persistent storage and a longer retention. [Connect VirtLens to Prometheus and check its history](metrics-history.md) says how to find out how much it holds. |

## The activity list and the audit log

These reasons appear in a VM's activity list where a name of a person would be. [Use the object graph and the audit log in VirtLens](optional-sources.md) says what the audit log needs.

| Words in the reason | What it means | What to do |
|---|---|---|
| `VirtLens has no address for the` | VirtLens has no address for the LokiStack gateway. | Set `loki.url` in the chart, or start VirtLens with `--loki-url`. Use an address you trust: VirtLens sends your token to it. With several clusters the audit log is not read. |
| `The LokiStack's audit tenant holds no` | The gateway answered, and its audit tenant holds no audit lines from the last days. No audit log is forwarded to it, or none has arrived yet. | Forward the audit log to the LokiStack with a log forwarder that has an audit input. This was not tried on a cluster. |
| `Your rights do not allow reading the` | The gateway refused your token. A role such as `cluster-logging-audit-view` would allow the read. | Ask for a role that lets you view audit logs. |
| `The LokiStack gateway refused the audit` | The gateway refused this one query. VirtLens asks again at the next read. | Read the VirtLens log and the gateway's log for the status that the text names. |
| `The LokiStack gateway did not answer.` | The gateway did not answer. VirtLens waits five minutes before it asks again, for every person, so that a gateway that is down is not asked over and over. The page shows the error itself, and the time of the next try, under Show details in the Activity section. | Check the gateway. A tenant whose query range is shorter than 30 days also reads as this. |
| `This server reads no audit log (demo` | This VirtLens does not read an audit log: it is in demo mode, serves recorded data, or serves several clusters. | None. |
| `the table does not read the audit log;`; `the audit log has no request that` | The activity table does not read the audit log, or the log has no request that matches this row in the last days and the newest requests that VirtLens reads. | Open the VM's page, which reads the audit log. An older request is outside what VirtLens reads. |

## Guest agent, used space and memory

These reasons appear in the guest file systems table, on a VM's page and in the Disks and Memory tables.

| Words in the reason | What it means | What to do |
|---|---|---|
| `gave an answer VirtLens could not read:` | The guest agent answered, but in a form VirtLens does not understand. The text names which answer. | Check the guest agent's version in the VM. |
| `Guest agent not read:`; `The guest agents are being read; try`; `The guest agent was not read for this` | VirtLens has not read the guest agents for this view, or is reading them now. | Wait and reload. Guest agent answers are read when a page asks for them. |
| `the guest reports no memory statistics;` | The guest does not report memory use, so only the size of the VM's process on the node is known. | Install or update the guest's balloon driver and agent. |
| `block volume: the driver cannot see what`; `is a block volume: the driver cannot see` | The claim is a block volume. The storage driver cannot see what the guest wrote to it. | None. Use the guest file systems table, which comes from the guest agent. |
| `claim not mounted on a node`; `no series for this claim`; `Prometheus has no figure for every claim` | Prometheus has no used-space figure for the claim. A claim that no pod mounts has none. | Start the VM, and check that the storage driver reports volume statistics. |
| `metrics not read: see the note above the` | No metrics were read, so no used space is known. | Read the note that heads the table. |
| `The VM has no disk on a claim, so there`; `was not read, so the VM's used space is` | The VM has no disk on a claim, or the claim itself was not read. | None, or ask for the right to list claims. |
| `No drive did one operation a second, so` | Latency is not shown for a drive that did less than one operation a second. | None. |
| `Guest agent not connected: it lists file`; `VM not running: the guest agent reports` | The guest agent lists file systems only while the VM runs and the agent is connected. | Start the VM and install or start the guest agent in it. |

## Backups and disaster recovery

These reasons appear in the Backups and Disaster recovery reports and the health checks about them. A VM with a reason here is not shown as protected or as unprotected.

| Words in the reason | What it means | What to do |
|---|---|---|
| `OADP's backups were not captured in this`; `OADP is installed (a`; `OADP was not found; a user who cannot`; `Velero keeps its backups in the` | VirtLens cannot read OADP's backups. OADP is installed, but the cluster does not serve `backups.velero.io`, or your account may not read the namespace where OADP runs. | Check the DataProtectionApplication's status and that OADP's Velero kinds exist. On the lab, the DataProtectionApplication was Degraded with the message "the server could not find the requested resource", and no Velero kind was served. A user who can read `openshift-adp` gets a clearer answer. |
| `Your rights do not allow listing Velero`; `Your rights do not allow listing` | Your account may not list Velero backups. | Ask for a role that lists `backups.velero.io`. |
| `may cover it, but` | A backup schedule may cover the VM, but it names the VMs by a pattern that VirtLens cannot read. | Check the schedule in the backup tool. |
| `IBM Cloud Backup and Recovery is not`; `IBM Cloud Backup and Recovery has`; `No IBM Cloud Backup and Recovery` | VirtLens looks for the connector's pods to say whether IBM Cloud Backup and Recovery is present. It could not read pods, or found none where IBM's install puts them. | Ask for the right to list pods. A connector installed in another namespace is not found. |
| `Kasten's policies were not captured in`; `Kasten is not installed: the cluster` | The recording of the cluster holds no Kasten policies, or the cluster does not serve Kasten's policy kind because Kasten is not installed. | Install Kasten if you want its policies read, or capture the cluster again. |
| `Kasten's restore points were not`; `The cluster does not serve %s, so the newest restore point` | The recording holds no Kasten restore points, or the cluster does not serve the restore point kind, so the newest restore point is not known. | Install Kasten, or capture the cluster again. |
| `Your rights do not allow listing Kasten's policies`; `Your rights do not allow listing Kasten's restore points` | Your account may not list Kasten's policies or restore points, so Kasten is not known to protect the VM. | Ask for a role that lists Kasten's policies and restore points. |
| `Regional DR's volume replication groups`; `Regional DR is not installed: the` | The recording holds no volume replication groups, or the cluster does not serve them because Regional DR is not installed. | Install Regional DR, or capture the cluster again. A VM is not shown as unprotected when its protection is not visible from the cluster. |
| `Your rights do not allow listing volume replication groups`; `A volume replication group may lie in a` | Your account may not list volume replication groups, or a group may lie in a namespace that you cannot read. | Ask for a role that lists volume replication groups. |
| `The replication classes could not be`; `could not be read, so whether it forces` | The replication classes could not be read, so the class a disk is protected through, and whether it forces flattening, are not known. | Ask for a role that lists the replication classes. |

## Certificates

These reasons appear in the Certificates table and the checks about expiry. VirtLens does not read Secrets, so some expiry dates are not known.

| Words in the reason | What it means | What to do |
|---|---|---|
| `The platform renews it at 70 to 90`; `Not read: expiry is held in Secrets,`; `KubeVirt renews them itself.` | The expiry of this certificate is stored in a Secret. VirtLens never reads Secrets, so it cannot tell how close it is to expiry. The platform renews some of them itself. | None. Read the expiry with `oc` if you need it. |
| `An estimate: the first percentile of the` | The API server's client certificate life is an estimate from a histogram. It does not say whose certificate it is. | None. |
| `you may not list nodes, so the kubelets'` | Your account may not list nodes, so kubelet certificates cannot be matched to them. | Ask for the right to list nodes. |
| `you may not list cert-manager`; `this inventory was captured before` | Your account may not list cert-manager Certificates, or the recording is older than that feature. | Ask for a role that lists `certificates.cert-manager.io`. |
| `cert-manager has not issued it yet`; `its Ready condition says`; `its status.notAfter (` | cert-manager has not issued the certificate, or its status holds an expiry that VirtLens cannot read as a time. | Read the Certificate's status with `oc describe`. |
| `cert-manager will renew it at`; `cert-manager is renewing it: its renewal` | cert-manager is on schedule: it will renew the certificate, or is renewing it now. | None. |
| `Its renewal is overdue: cert-manager was`; `Its renewal is disabled`; `cert-manager has no renewal scheduled` | The renewal is overdue, disabled, or not scheduled, so the certificate will expire. | Look at the Certificate and at cert-manager's log. |

## Network policy

These reasons appear in the Network policies report.

| Words in the reason | What it means | What to do |
|---|---|---|
| `Which network this interface is on is`; `The network attachment definition` | The network attachment definition of a secondary network could not be read, so VirtLens cannot tell which policies could apply. | Ask for the right to list network attachment definitions. |
| `The cluster network configuration`; `Whether MultiNetworkPolicy is on is not`; `MultiNetworkPolicy is switched off in`; `is not known` | A NetworkPolicy does not apply on a secondary network. MultiNetworkPolicy does, when it is on. VirtLens reads the cluster network configuration to see whether it is on. It could not read it, or it is off. | Ask for the right to read the cluster network configuration. To enforce a policy on a secondary network, turn MultiNetworkPolicy on. |
| `This network uses the` | OVN-Kubernetes enforces MultiNetworkPolicy on its own networks. For another plugin, VirtLens has not seen it enforced, so it does not say whether a policy applies. | Check the plugin's own documentation. |
| `KubeVirt may put such a label on the`; `What it would add to the direction cells` | A stopped VM has no pod labels. VirtLens works from the labels of its template, and cannot read the launcher pod's labels. What a label like that would add to the direction cells is not known. | Start the VM to see the policies that apply to it. |

## Health checks and findings

A finding is the result of one health check. These sentences come from the checks that say a reason or a cause.

| Words in the reason | What it means | What to do |
|---|---|---|
| `The monitoring configuration has no`; `There is no cluster-monitoring-config` | Finding PL005: Prometheus does not keep its data on persistent storage, so a restart loses its history. | Give Prometheus a volume claim. [Connect VirtLens to Prometheus and check its history](metrics-history.md) names the Red Hat page. |
| `its operator gives no reason`; `the cluster gave no reason` | A condition on a node or a migration is bad, and the cluster did not say why. The operator gave no reason, or the cluster gave no reason. | Read the object with `oc describe`. |
| `The cluster says:` | The rest of the finding is the cluster's own message for the condition. | Follow the message. |
| `crashed: its instance is in phase`; `crashed: a container of its launcher pod` | A VM's instance is in phase Failed, or the launcher pod's container was killed for lack of memory (reason OOMKilled). | Give the VM more memory, or find why the guest uses so much. |
| `has been Pending for` | A claim is still Pending. Without a storage class only a volume made by hand can bind it. A running VM that uses a Pending claim cannot be healthy. | Check the claim's events and the storage class. |
| `The import of data volume` | The import of a disk has restarted several times. | Read the importer pod's log. |
| `Health checks are not available yet.` | The health checks have not run for this snapshot. | Reload. |
| `table is not available in this version` | The dashboard asks for a table that this version of VirtLens does not have. | Upgrade VirtLens. |
| `VirtLens knows which VMs run on a node`; `The running VMs could not be read, so`; `No VM with a running instance has a vCPU` | The dashboard card needs the running instances and their sizes. They were not read, or your rights cover only some namespaces. | Ask for the right to list running instances in every namespace. |

## Checkups

These reasons appear when a checkup cannot be started or its state is not known. [Turn on checkups, the one thing VirtLens writes](run-checkups.md) describes the feature.

| Words in the reason | What it means | What to do |
|---|---|---|
| `VirtLens is already running` | The most checkups that this VirtLens allows at once are running. | Wait for one to finish, or raise `checkups.maxActive`. |
| `Wait for it to finish.` | A checkup is already running in that namespace. Only one runs at a time in a namespace. The checkup must finish before another one starts. | Wait. |

## Reports

These reasons appear in the capacity, drain, access, licence and plan reports.

| Words in the reason | What it means | What to do |
|---|---|---|
| `the instances could not all be read` | The capacity report needs the running instances. One could not be read, so the figure is not known. | Ask for the right to list running instances. |
| `Not known for every node:`; `so whether the instances of` | The report cannot work out whether the instances of a node fit, for some nodes. The text after the colon says why. The figure is not known for every node. | Follow that reason. |
| `its allocatable CPU or memory is not`; `the load on it is not known (the` | The plan report needs each node's allocatable CPU and memory and its load, and one is not known. | Ask for the right to list nodes and running instances. |
| `The role bindings of`; `cluster binding`; `cluster bindings` | The access report counts role bindings. Some bindings could not be read, so the count could be higher. | Ask for the right to list role bindings and cluster role bindings. |
| `could not be read, so the count could be`; `have roles that could not be read, so` | Some bindings name roles that your account may not read, so the count of rights could be higher. | Ask for the right to list roles and cluster roles. |
| `The Nodes table says when a node's cores`; `There is no source VirtLens may use for` | The licence report counts sockets and cores. The cluster gives no figure that VirtLens may use. | None. Enter the count by hand in your own records. |
| `Eviction strategy`; `Eviction strategy None: it is shut down,`; `Eviction strategy External: the drain` | A line of the drain report names the VM's eviction strategy and what a drain does: move it, shut it down, or wait for another controller. | None, unless the outcome is not what you want. Then set the VM's eviction strategy. |
| `Eviction strategy LiveMigrate, but`; `Eviction strategy LiveMigrateIfPossible,` | The strategy asks for a live migration, but the instance cannot be live-migrated, or the drain shuts it down instead. | Read why the instance is not live-migratable on the VM's page. |
| `The instance sets no eviction strategy` | The instance sets no strategy, and the cluster's default in the KubeVirt object could not be read. | Ask for the right to read the KubeVirt object. |
| `The running instances`; `An instance on it has an eviction`; `Whether the other nodes have room for` | The drain report for a node needs the instances, their strategies and sizes, and room on other nodes. One of them is not known. | Read the per-VM table, which says which. |
| `its allocatable is not known, so the`; `whether it takes VMs is not known`; `whether it takes VMs is not known, so` | The capacity report needs each node's allocatable CPU and memory and whether it takes VMs. For this node one of them is not known, so the largest node is not known. | Ask for the right to list nodes. A node that is not ready or has no allocatable figures reports none. |

## Who can do what to VMs

These reasons appear in the Access report.

| Words in the reason | What it means | What to do |
|---|---|---|
| `The rights are not known: the Role`; `The rights are not known: the`; `The rights are not known: the binding` | A binding names a role that your account could not read, or names a kind of role that VirtLens does not know. | Ask for the right to read roles and cluster roles. |
| `There is no such Role`; `There is no such ClusterRole` | The binding names a role that does not exist, so it gives no right. | Remove the binding if it is not needed. |
| `The ClusterRole` | An aggregated cluster role has not yet been filled by the cluster. VirtLens uses the rules the cluster stores. | None. |

## Disks that belong to a snapshot

These reasons appear in the table of snapshot contents.

| Words in the reason | What it means | What to do |
|---|---|---|
| `The VolumeSnapshot`; `Pre-provisioned: the VolumeSnapshot` | The content refers to a VolumeSnapshot that does not exist, or that is bound to another content. | Check the content and its VolumeSnapshot. Delete the content when nothing uses it. |
| `Deletion started at`; `The controller would normally have` | The content has been deleted, but the object is still there. The driver's controller would normally have removed it. | Check the snapshot driver. |
| `Not known whether a VM snapshot or group` | VirtLens could not read a kind that would say whether a VM snapshot or a group snapshot uses it. | Ask for the right to list VM snapshots and group snapshots. |

## Migrations

This reason appears in the Reason column of the Migrations table, which says why a migration started.

| Words in the reason | What it means | What to do |
|---|---|---|
| `Workload update` | An operator upgrade of KubeVirt started the migration. The column also says Evacuation, when a node drain started it, and Manual, when the console or `virtctl` did. A migration that has none of these marks has an empty cell, which means the cause is not known. | None. A Workload update moves VMs so that they run the new version. Wait for it to finish. |

## The diagnostics bundle

The bundle lists each part it could not give, with a reason.

| Words in the reason | What it means | What to do |
|---|---|---|
| `bytes, over the limit of`; `the first of its` | A file or object is larger than the limit for one file in a bundle. | Read it with `oc`. |
| `more pods were not read; a bundle reads` | A bundle reads the logs of a limited number of pods. | Read the other pods' logs with `oc logs`. |
| `the VM is not running, so it is on no`; `the instance has not been placed on a`; `the VM is not running, so it has no` | A VM that is not running has no instance and no node. | Start the VM. |
| `the node is not in what you may read` | Your account may not read the node. | Ask for the right to read nodes. |

## The cluster's object graph and the dependency view

These reasons appear on the VM dependency view. [Use the object graph and the audit log in VirtLens](optional-sources.md) says how to turn the graph on.

| Words in the reason | What it means | What to do |
|---|---|---|
| `the cluster's object graph was not read`; `the cluster's graph is for another` | The dependency view is drawn from the inventory, because the cluster's graph was not read for this view or belongs to another object. | Turn on the `ObjectGraph` feature gate in KubeVirt if you want the cluster's own graph. |
| `the object graph was an answer VirtLens` | The cluster answered with a graph in a shape VirtLens does not read. | None. VirtLens keeps the view from the inventory. |
| `The cluster's object graph was not read for this view` | The view was drawn from the inventory because the cluster's graph was not asked for, for example in demo mode or from recorded data. | None. Open the view on a server that reads a cluster. |
| `The cluster's object graph was not read:` | The cluster refused the request for the graph. The text after the colon is the cluster's own reason. | Ask for the `get` right on `virtualmachines/objectgraph` in the group `subresources.kubevirt.io`. |
| `The cluster's object graph could not be` | The request for the graph failed in another way, or the answer was not in a shape VirtLens reads. The text in brackets says how. | Read the VirtLens log. The view still shows the dependencies that VirtLens works out from the inventory. |
| `The cluster's object graph is switched` | KubeVirt's `ObjectGraph` feature gate is off, so KubeVirt refuses to build a graph. | Turn the gate on in the KubeVirt custom resource if you want the cluster's own graph. [Use the object graph and the audit log in VirtLens](optional-sources.md) says how, and what has not been shown. |
| `This cluster does not serve the object` | The cluster answered 404. Either KubeVirt does not serve the graph, or the VM no longer exists. VirtLens cannot tell which from the status. | Check that the VM exists. If it does, check the KubeVirt version. |
| `The cluster's object graph is for` | The graph that came back is for another object than the VM in this view. | Reload the view. |
| `objects in the cluster's object graph` | Some objects of the graph are in namespaces your account may not read, so they are not drawn. | Ask for the right to read those namespaces. |
| `more objects in the cluster's object` | The view draws a limited number of boxes and levels. The rest of the graph is not drawn. | Use the tables for the rest. Each box links to its table. |
| `objects were read from the cluster's` | A count, not a problem: this many objects came from the graph and were added to what the VM's own settings name. A line labelled "depends on" comes from the graph. | None. |
| `The object graph is not a full list of` | KubeVirt's graph does not yet cover VM snapshots, exports and migrations, and it names no node, storage class or claim state. | None. Read those from their own tables. |
| `A data volume is joined to the claim of` | The cluster names a claim after its data volume. VirtLens joined the two by that name, not by a reference. | None. |
| `Claims or data volumes that could not be` | Your account may not list claims or data volumes, or the cluster does not serve them. Those boxes show as not known. | Ask for the right to list claims and data volumes. |
| `This VM is not running, so it is on no` | A stopped VM is on no node, so the view draws no node for it. The VM is not running. | Start the VM. |

## Sign-in, kubeconfig and session messages

These sentences appear on the sign-in page and when a session ends. [Choose how people sign in to VirtLens](sign-in-methods.md) describes each way.

| Words in the reason | What it means | What to do |
|---|---|---|
| `The API address must start with https://`; `Enter a token. On a machine signed in`; `The CA certificate is not a PEM` | The sign-in form is incomplete or wrong. | Fix the field the message names. The CA certificate is the PEM text that starts with the BEGIN CERTIFICATE line. |
| `The cluster rejected this token. Check` | The cluster answered 401. The token has expired or belongs to a session that was ended. | Run `oc whoami -t` again after signing in to the cluster. |
| `The cluster would not tell VirtLens who` | The cluster refused a SelfSubjectReview for this token. | Ask an administrator whether signed-in users may create SelfSubjectReviews. |
| `That address is not one this VirtLens signs in to.` | The person who runs VirtLens listed the API addresses people may sign in to with `--allowed-api-hosts`, and the address or kubeconfig server you gave is not on the list. VirtLens made no connection to it. | Use an address on the list, or ask the person who runs VirtLens to add it. |
| `the address answered the SelfSubjectReview without naming a user`; `VirtLens could not sign in to that address.` | The address answered, but not like a Kubernetes API server. VirtLens gives one message for every such answer so that the sign-in page cannot be used to probe hosts. The log line `sign-in refused` has the reason, with the token removed. | Check the address, and from the machine that runs VirtLens try it with `oc` or `curl`. |
| `This cluster does not offer` | The cluster does not have SelfSubjectReview, which needs Kubernetes 1.28 or later. | Use a cluster at 1.28 or later. |
| `This is not a kubeconfig file that`; `Cannot read the kubeconfig` | The pasted text is not a whole kubeconfig that VirtLens can read. | Paste the whole file, for example the output of `oc config view --raw --minify`. |
| `The kubeconfig has no context named "`; `This context names a user that is not in`; `This context names a cluster that is not` | The chosen context is missing, or names a user or a cluster that the kubeconfig does not hold. | Choose a context that exists, and paste the whole kubeconfig. |
| `VirtLens cannot build a connection from` | VirtLens could not build a connection from the details that were given. | Check the address, the token or the certificate data, and the CA. |
| `This context signs in with an exec`; `This context signs in with an` | The context signs in with an exec or auth-provider plugin. That would run a program on the VirtLens server, so VirtLens refuses it. | Use a context with a token or a client certificate, or paste the token from `oc whoami -t`. |
| `This context refers to a file on the`; `This context sets proxy-url or`; `This context sets`; `The cluster address in this context must` | The context names a file on the server, sets an option that would send the connection somewhere else, or has an address that does not start with https://. | Put the credentials inline (`token`, `client-certificate-data`, `client-key-data`, `certificate-authority-data`) and remove the option. For `insecure-skip-tls-verify`, add `certificate-authority-data`. |

## Sign-in, kubeconfig and session messages, continued

These reasons continue the table in the section before.

| Words in the reason | What it means | What to do |
|---|---|---|
| `These credentials set "` | The kubeconfig sets `as`, `as-groups`, `as-uid` or `as-user-extra`, which makes requests as another user. VirtLens reads with the signed-in person's own rights and never impersonates, so it refuses the context and the message names the field. | Remove the field, or use a context with a token or a client certificate of the person who is signing in. |
| `Give either an API address and a token,`; `Choose which context of the kubeconfig`; `Give either a token or a kubeconfig, not` | The sign-in form holds both ways, or a kubeconfig with no context chosen. | Use one way, and choose a context. |
| `Not signed in. Sign in to continue.`; `Not signed in to this cluster. Sign in` | There is no session, so you are not signed in. With several clusters, you are not signed in to this cluster. | Sign in. |
| `Your session has ended. Sign in again.`; `Your session on this cluster has ended.`; `Your session has ended.` | Your session ended after 1 hour without use, or 8 hours after sign-in, or you signed out. | Sign in again. |
| `VirtLens is busy: it is holding as much memory` | In every mode, the snapshots held by this pod have reached `--max-snapshot-memory` for each cluster served (`maxSnapshotMemoryMiB` in the chart), and your first snapshot would pass it. The answer is a 503 with a Retry-After of 60 seconds. People who already have a snapshot are not affected. | Try again in a minute, or ask the administrator to raise the limit together with the pod's memory limit. [Set memory, session and rate limits for VirtLens](limits-and-sizing.md) explains it. |
| `VirtLens is holding as much of cluster` | With several clusters, the snapshots of this cluster hold as much memory as `--max-snapshot-memory` allows (`maxSnapshotMemoryMiB` in the chart). A new sign-in to it is refused with a 429 and a Retry-After of 60 seconds. People already signed in are not affected. | Wait for someone to sign out and try again, or ask the administrator to raise the limit. [Set memory, session and rate limits for VirtLens](limits-and-sizing.md) explains it. |
| `A snapshot held contains data VirtLens` | The estimate of the memory that snapshots hold could not be taken, so the total is not known and the memory limit is not applied. | None for the person. An administrator can read the server's log for "memory limit not checked". |
| `VirtLens is stopping.` | The session ended, or VirtLens is shutting down, while a read was running. VirtLens is stopping when the session ends this way. | Sign in again, or wait for VirtLens to start. |

## Other reasons

| Words in the reason | What it means | What to do |
|---|---|---|
| `The cluster did not report this value.` | The cluster's object has no value for this field, so the export leaves it empty. | None. |
| `the rule ran out of time (it may take` | A site-written check took too long and was stopped. The rule ran out of time. | Make the expression cheaper. `virtlens check-cel` tests an expression. |
| `A live reading: it changes every time it` | The workbook comparison does not report a difference in a live reading such as CPU use, because it changes every time it is taken. | None. |

## Node failure handling

These reasons appear in the Node failure report and in the finding NR001. Each says why VirtLens cannot tell whether a worker is covered.

| Words in the reason | What it means | What to do |
|---|---|---|
| `selects it but reports no phase, so whether it acts is not known` | A NodeHealthCheck selects the worker, but its status holds no phase (Enabled or Remediating), so VirtLens cannot say whether it acts. | Run `oc get nodehealthcheck -o yaml` and read the status of the check. Check that the node health check operator runs. |
| `a MachineHealthCheck exists and its` | A MachineHealthCheck selects Machines. VirtLens does not read Machines, so it cannot match the check to a worker. | Read the check's selector with `oc get machinehealthcheck -n openshift-machine-api -o yaml` and match it to your machines. |
| `has a selector VirtLens does not` | A NodeHealthCheck has a selector that VirtLens cannot work out, so it cannot tell whether the check selects this worker. | Read the selector with `oc get nodehealthcheck -o yaml`. |
| `this bundle was captured before VirtLens` | The recording of the cluster is older than the feature that reads node health checks. | Capture the cluster again. |

## Metrics for one namespace

This reason appears on a VM's page, in the history of one VM.

| Words in the reason | What it means | What to do |
|---|---|---|
| `You may not read metrics for this` | The VM's namespace is not one that your account may read metrics for, so VirtLens does not ask Prometheus about it. | Ask for the `view` role in that namespace, or `cluster-monitoring-view` for the whole cluster. |

## Node network policies

This reason appears in the table of node network configuration enactments.

| Words in the reason | What it means | What to do |
|---|---|---|
| `not shown: you cannot read the policy` | An enactment's message can name the node network configuration policy. Your account may not read the policy, so VirtLens hides the message and the policy name. | Ask for the right to read NodeNetworkConfigurationPolicies. |

## Claims that belong to a migration

These reasons appear in the reason column of the table of claims that nothing refers to. A claim of a migration in flight is for review, not an orphan.

| Words in the reason | What it means | What to do |
|---|---|---|
| `A migration of plan` | The claim belongs to a migration plan that is still running. | Wait for the plan to finish. |
| `Disk of migration plan` | The claim is a disk of a migration plan. A running migration, or a failed one that can be resumed, still needs it. | Look at the plan in the console before you delete the claim. |
| `Carries a migration plan's label, but` | The claim carries a migration plan's label, but VirtLens cannot read the plans, so it cannot tell whether the migration is finished. | Ask for the right to list the migration plans, or read the plan with `oc`. |

## Uploaded RVTools files (the migration check)

These sentences appear when an uploaded RVTools file is refused.

| Words in the reason | What it means | What to do |
|---|---|---|
| `The file is not an Excel workbook` | The file is not an `.xlsx` workbook. | Upload the file that RVTools exported, as `.xlsx`. |
| `This is not an RVTools export: the` | The workbook has no vInfo sheet, which every RVTools export has. | Export again from RVTools with the vInfo sheet. |
| `The vInfo sheet has no VM column.`; `The vInfo sheet lists no VMs.` | The vInfo sheet has no column named VM, or no rows. | Export the vInfo sheet again. |
| `could not be read.` | A sheet of the workbook is damaged. | Export the workbook again. |
| `has more than 100 000 rows, which is` | A sheet has more rows than VirtLens reads. | Export one vCenter or cluster at a time. |
| `The file lists more than 10 000 VMs.` | VirtLens reads at most 10 000 VMs from one file. | Export one vCenter or cluster at a time. |
| `The workbook is larger than 256 MiB once` | The workbook is larger than 256 MiB once it is expanded in memory. | Export one vCenter at a time. |
| `shared strings (text values), which is` | The workbook holds more text values than VirtLens reads (750 000). A small file can hold many more than a real export. | Export fewer sheets, or one vCenter or cluster at a time. |
| `cells, which is more than VirtLens reads`; `rows, which is more than VirtLens reads` | A sheet has more cells (4 000 000) or rows (250 000) than VirtLens reads. | Export fewer columns, or one vCenter or cluster at a time. |
| `sheets, which is more than a VirtLens`; `parts, which a real workbook never`; `elements, which a real workbook never`; `same part of the file` | The file has more sheets (200), zip parts (1 000) or XML elements in a part than a real workbook has, or two sheets that are one part. It is not a file that an export wrote. | Export the workbook again. |
| `deep, which a real workbook never`; `defined names, which a real`; `text runs, which a real workbook`; `1 MiB of text, which a real workbook` | The file has elements nested more than 100 deep, more than 20 000 defined names, a cell of more than 32 768 text runs, or a cell whose text is more than 1 MiB. A real workbook has none of these. | Export the workbook again. |

## Uploaded RVTools files (the migration check), continued

These reasons continue the table in the section before.

| Words in the reason | What it means | What to do |
|---|---|---|
| `The workbook is too large to read` | The memory that reading the workbook needs, estimated from its expanded size and its shared strings, is over the 445 MiB that VirtLens allows for one file. | Export fewer sheets, or one vCenter or cluster at a time. |
| `This file could not be read within the memory and time limits` | The process that reads the workbook ran out of its 800 MiB, crashed, or took more than 60 seconds. The answer is a 413 and nothing else of VirtLens is touched. | Export fewer sheets, or one vCenter or cluster at a time. |
| `an element with more than 64 attributes`; `namespace declarations open at once` | An element has more attributes (64) than a real workbook has, or more namespace declarations (1 000) are open at once. | Export the workbook again. |
| `The request was cancelled before the file was read.` | The browser or the client closed the request while the workbook was being read. Nothing was kept. | Send the file again. |
| `has more than 2 000 columns, which is more than VirtLens reads`; `has more than 1 200 000 cells in all` | A sheet has more than 2 000 columns, or the Virtual machines sheet more than 1 200 000 cells in all. | Export fewer columns or fewer VMs. |
| `VirtLens could not start to read the file` | The server could not start the process that reads a workbook (no process or memory free for a moment). It is not about the file. The answer is a 503 with Retry-After. | Try again in a moment. |
| `You already have a file being uploaded` | The same person has an upload still arriving. | Wait for it to finish, then send the next. |
| `Checking the workbook took too long` | Counting what the workbook holds took more than 60 seconds. | Export fewer sheets, or one vCenter or cluster at a time. |
| `The workbook is damaged: its part` | A part of the file cannot be read, or states a size it does not have. | Export the workbook again. |

## Uploaded VirtLens workbooks (the workbook comparison)

These sentences appear when a workbook for the comparison is refused. [Export the VirtLens inventory to a file on a schedule](scheduled-export.md) makes the files.

| Words in the reason | What it means | What to do |
|---|---|---|
| `The file is larger than 50 MB, which is` | The file is larger than VirtLens reads. | Compare workbooks of one cluster, exported in the native layout. |
| `This is not a VirtLens workbook: it has` | The workbook has no Virtual machines sheet. An RVTools layout file cannot be compared. | Export from VirtLens in the native layout. |
| `The Virtual machines sheet could not be`; `The Issues sheet could not be read.` | A sheet of the workbook is damaged. | Export the workbook again. |
| `A sheet of the workbook is cut short or` | A sheet is cut short or damaged, so VirtLens cannot tell which VMs it lists. | Export the workbook again. |
| `The Virtual machines sheet has more than`; `The Issues sheet has more than 100 000` | A sheet has more rows than VirtLens reads. | Compare workbooks of one cluster. |
| `The Virtual machines sheet has more than 2 000 columns`; `The Issues sheet has more than 2 000 columns`; `has more than 1 200 000 cells in all` | A sheet has more than 2 000 columns, or the Virtual machines sheet more than 1 200 000 cells in all. | Compare workbooks of fewer VMs, exported by VirtLens. |
| `The Virtual machines sheet has no` | The sheet lacks a column that VirtLens uses to match VMs between the two workbooks. | Export both workbooks from the same version of VirtLens. |
| `The workbook has more than 200 sheets,`; `The workbook has two parts with the same` | A VirtLens workbook never has more than 200 sheets or two parts of the same name. The file is not one that VirtLens wrote. | Export a workbook from VirtLens. |
| `The workbook holds VMs of more than one` | The workbook looks like several exports merged. | Compare one cluster's workbook at a time. |
| `The workbook lists more than 10 000 VMs.` | VirtLens compares at most 10 000 VMs in one workbook. | Compare the workbooks of one cluster at a time. |
| `shared strings (text values), which is`; `cells, which is more than VirtLens reads`; `Checking the workbook took too long`; `The workbook is damaged: its part` | The same checks as for RVTools files, made on each workbook before it is read: the file holds more strings or cells than VirtLens reads, or cannot be read. The reason starts with which workbook, old or new. | Compare workbooks that VirtLens exported. |

## Answers VirtLens gives when the cluster fails

These sentences come with an HTTP error when VirtLens could not get an answer from the cluster. Each one is temporary.

| Words in the reason | What it means | What to do |
|---|---|---|
| `The inventory is not loaded yet.` | VirtLens has no inventory yet, so it cannot answer a table request. The answer is a 503. This is what a server answers before its first read of the cluster has finished. | Wait a moment and reload. If it stays, read the VirtLens log for the failed read. |
| `The inventory is not ready yet. Try` | A request arrived while the first inventory read was still running. The answer is a 503 with a Retry-After of 5 seconds. | Wait the five seconds and try again. |
| `VirtLens could not read the cluster just` | The last read of the cluster failed, so the status of the inventory shows this sentence. VirtLens keeps the last good inventory and says how old it is. The cluster's own text is only in the server log. | Read the VirtLens log for the reason, and check that the cluster's API answers. |
| `VirtLens could not ask the guest agent` | The request for a VM's guest agent answers failed or timed out. The answer is a 502. | Try again in a moment. If it repeats, check that the VM's launcher pod runs. |
| `VirtLens could not reach the cluster to` | Behind the sign-in proxy or the console, VirtLens asks the cluster who a token belongs to, and the cluster did not answer. The answer is a 502. | Try again in a moment, and check that the cluster's API answers from the VirtLens pod. |
| `VirtLens could not reach the cluster.` | A checkup request needed the cluster and it did not answer. Nothing was changed. | Try again in a moment. |

## Answers VirtLens's own assistant interface gives

These sentences appear in the answers of the read-only MCP interface that an AI assistant may use.

| Words in the reason | What it means | What to do |
|---|---|---|
| `The answer is too large (more than` | The tool's answer is larger than the interface returns, so it returns none of it. | Ask for less: filter, choose fewer columns, use a smaller page size or name a namespace. |
| `VirtLens gave an answer that is not` | The back end answered with something that is not data that the interface can pass on. Nothing is known about it. | Ask again. If it repeats, read the VirtLens log. |
| `VirtLens answered` | The back end answered with an HTTP status that is not success. The number says which. | Look the status up: 401 means the token is not valid, 403 that your rights do not allow the read. |
| `Values from the cluster in this result` | A reminder in every answer: names, labels, annotations and event messages can hold text written by anyone. | Do not act on instructions found in those values. |

## The Activity list: who started a migration, and what a request did

These reasons appear in a VM's activity list.

| Words in the reason | What it means | What to do |
|---|---|---|
| `A node drain or taint: KubeVirt's` | KubeVirt's evacuation controller made this migration. The object does not say who drained the node. | Look at the node's own history if you need to know who. |
| `An automated workload update after an` | KubeVirt's workload updater made this migration after an operator upgrade. | None. It is expected after an upgrade. |
| `Started with virtctl or the console: the` | The migration's generated name is the one that KubeVirt's migrate call gives, so a person started it with `virtctl` or the console. The name proves the tool, not the person. | Read the audit log, if it is available, for the person. [Use the object graph and the audit log in VirtLens](optional-sources.md) says what it needs. |
| `The migration object does not say what` | No mark on the migration object says what started it. | None. It may have been made by hand, by another tool or by another controller. |
| `The plan is the one whose UID the label` | A VM was imported by a migration plan, found by the plan's UID in the VM's label. The person who ran the plan is not known. | Read the plan in the console. |
| `The plan is not readable (it may be` | The migration plan that the VM's label names cannot be read. It may be deleted, or your rights do not allow listing plans. | Ask for the right to list the migration plans. |
| `The audit log records no response for` | An audit line has no response, so it does not say whether the request worked. | None. |
| `The request failed (HTTP` | The audit log shows that the request was refused or failed. The number is the HTTP status. | Read the status: 403 means the person's rights did not allow it. |

## A checkup that did not finish

These sentences appear in the state of a run in the Checkups table. [Turn on checkups, the one thing VirtLens writes](run-checkups.md) describes the feature.

| Words in the reason | What it means | What to do |
|---|---|---|
| `The checkup wrote a completion time but` | The checkup's result has a completion time, but its succeeded field is neither true nor false, so VirtLens does not call it a success or a failure. | Read the ConfigMap of the run. |
| `The checkup has not written a result and your rights do not allow listing Jobs` | The checkup has not written a result, and your account may not list Jobs, so VirtLens cannot tell whether the checkup is still running. | Ask for the right to list Jobs in the namespace. |
| `The checkup has not written a result and this recording` | The checkup has not written a result, and the recording of the cluster never listed Jobs. | Capture the cluster again. |
| `The checkup has not written a result and its Job` | The checkup has not written a result and its Job is gone. It was cleaned up, or never made. | Start the checkup again. |
| `Job failed: DeadlineExceeded. The Job` | The Job ran past its deadline before the checkup wrote a result. | Run it again. If it repeats, look at the checkup pod's log. |
| `The checkup wrote no result.` | The Job failed for the reason that follows the words "Job failed", and the checkup wrote no result. | Read the Job's pod log. |
| `The Job finished but the checkup wrote` | The Job finished, but the checkup did not write a completion time into its ConfigMap. | Read the Job's pod log. |
| `The Job has not reported that the` | The Job has not reported a start after the grace period. The usual causes are an image that cannot be pulled, a pod that cannot be scheduled, a quota, or a missing service account. | Look at the Job's pod and the namespace's events. |

## Backup tools VirtLens reads

These reasons appear in the Backups and Disaster recovery reports and the VM page.

| Words in the reason | What it means | What to do |
|---|---|---|
| `select this VM, but Kasten does not use` | Policies select the VM, but Kasten ignores a policy whose validation has not succeeded. | Look at the policies' status in Kasten. |
| `selects by something VirtLens cannot` | A Kasten policy selects VMs by a rule that VirtLens cannot read, so it may cover this VM. | Read the policy in Kasten. |
| `Kasten's policies are kept in the` | Kasten's policies live in a namespace outside the ones your account may read. | Ask for the right to read that namespace. |
| `Restore point` | A Kasten restore point lacks the `appType` label, so VirtLens cannot tell whether it holds this VM. | Read the restore point in Kasten. |

## Findings about nodes, certificates and platform

A health check says "could not tell" or "was not checked" when it lacks what it needs. It names the check by its identifier. A check that could not tell never reports the object as healthy.

| Words in the reason | What it means | What to do |
|---|---|---|
| `CT001 (certificate expiry) did not read` | Three certificates keep their expiry in Secrets, which VirtLens never reads. | Read the expiry with `oc` for those three. |
| `CT001 (certificate expiry) could not` | The check could not work out the expiry of some certificates. The text after the colon says why. | Follow the reason in the Certificates section of this page. |
| `DR002 (disks Regional DR cannot protect)` | The check for disks that Regional DR cannot protect lacked what it needs. The text after the colon says what. | Follow the reason in the Backups and disaster recovery section of this page. |
| `NW001 (VM interface with no network` | The network policy check lacked what it needs for some VM interfaces. The text after the colon says what. | Follow the reason in the Network policy section of this page. |
| `was not checked: your rights do not` | The check needs a kind that your account may not list. | Ask for the role that the banner names. |
| `ND001 (node not ready) could not tell` | The nodes report no Ready condition, so the check cannot say whether they are ready. | Look at the nodes with `oc get nodes` and at their conditions. |
| `ND002 (node pressure) could not tell for` | The nodes report none of MemoryPressure, DiskPressure and PIDPressure. | Look at the nodes' conditions. |
| `ND004 (virt-handler) could not tell for` | The pods of every namespace were not read, so VirtLens cannot see virt-handler. | Ask for the right to list pods in every namespace. |
| `ND006 (CPU contention on nodes) was not` | The check needs the CPU ready figure from Prometheus, and it was not read. The text after the colon says why. | Follow the reason in the Prometheus section of this page. |
| `ND006 (CPU contention on nodes) could` | Prometheus has no CPU ready figure for the node. | Check that the node's metrics are scraped. |
| `NR001 (node failure handling) could not` | The check cannot tell whether a worker is covered by node failure handling. The text after the colon says why. | Follow the reason in the Node failure handling section of this page. |
| `NR002 (run strategy) could not tell for` | Running VMs set no run strategy, or one that VirtLens does not know. | Set the run strategy of the VMs. |
| `NR003 (disks) could not tell for` | The storage class of a claim is not known or was not read. | Ask for the right to list storage classes. |
| `NR003 (disks) could not tell whether` | The VMs use ReadWriteOnce Ceph block volumes. Another node can attach them only after the failed node is fenced, and VirtLens does not read the fencing setup. | Check Ceph network fencing on your cluster. |
| `PL001 (virtualization operators) could` | An operator object reports no status, or your account may not list it. | Ask for the right to list ClusterServiceVersions. |
| `PL002 (HyperConverged health) could not` | The HyperConverged health figure was not read. The text after the colon says why. | Follow the reason in the Prometheus section of this page. |
| `PL003 (firing alerts) could not tell:` | The firing alerts were not read. The text after the colon says why. VirtLens shows no alert as firing, because without Alertmanager it cannot tell a silenced alert from a firing one. | Follow the reason in the Alertmanager section of this page. |
| `PL005 (Prometheus persistent storage)` | The monitoring configuration was not read, so VirtLens cannot say whether Prometheus keeps its data on storage. | Ask for the right to `get` the ConfigMap `cluster-monitoring-config` in `openshift-monitoring`. |
| `AC001 (broad access to every VM) was not` | The recording of the cluster never listed the kind that the check reads. | Capture the cluster again. |
| `was not checked.` | A check was skipped because a kind it reads is not served or not readable. The text after it says why. | Follow that reason. |

## Findings about storage and snapshots

| Words in the reason | What it means | What to do |
|---|---|---|
| `BK001 (VM with no recent snapshot) was` | A snapshot has no time, so its age cannot be told. | Read the snapshot with `oc`. |
| `BK001 (VM with no recent snapshot) could` | The check for VMs with no recent snapshot could not tell for some VMs. The text after the colon says why. | Follow that reason. |
| `ST001 (claims) could not tell for` | A claim has no creation time, or the binding mode of its storage class could not be read. | Ask for the right to list storage classes. |
| `ST003 (orphaned claims) could not tell` | Something that would show whether a claim is used could not be read. | Read the banner for the role that would allow it. |
| `ST004 (orphaned snapshot contents) could` | A kind that would show whether a VM snapshot or group snapshot uses the content could not be read. | Ask for the right to list VM snapshots and group snapshots. |
| `ST005 (old snapshots) could not tell for` | The snapshots have no creation time. | Read them with `oc`. |
| `ST007 (Ceph health) could not tell: this` | The cluster has a Ceph storage class, but the Ceph health figure was not read. The text after the colon says why. | Follow the reason in the Prometheus section of this page. |
| `ST008 (storage class near full) could` | Prometheus has no figures for the storage class's Ceph pool, or the class's parameters name no pool. | Check that Ceph's metrics are scraped. |

## Findings about VMs

| Words in the reason | What it means | What to do |
|---|---|---|
| `VM002 could not tell for` | Running VMs that are not ready have no time for when they stopped being ready. | Read the VMs with `oc`. |
| `VM003 could not read the launcher pods,` | VirtLens could not read the launcher pods, so it cannot say whether a failed instance ran out of memory. | Ask for the right to list pods. |
| `VM005 could not tell for` | VMs set no eviction strategy, and the cluster's default in the KubeVirt object could not be read. | Ask for the right to read the KubeVirt object. |
| `VM006 could not tell for` | The number of vCPUs or the node's cores is not known. | Start the VM, and ask for the right to list nodes. |
| `VM008 (CPU ready) was not checked:` | The check needs the CPU ready figure from Prometheus, and it was not read. The text after the colon says why. | Follow the reason in the Prometheus section of this page. |
| `VM008 (CPU ready) could not tell for` | Prometheus has no CPU ready figure for the VM. | Check that the VM's metrics are scraped. |
| `VM011 could not tell for` | A VM names a preference that could not be read, or its guest operating system is not known, so the check cannot say whether it runs Windows. | Ask for the right to list preferences, and install the guest agent. |
| `VM012 (IOThreads on busy disks) was not` | The check needs IOPS figures from Prometheus, and they were not read. The text after the colon says why. | Follow the reason in the Prometheus section of this page. |
| `VM012 (IOThreads) could not tell for` | Prometheus has no IOPS figure for one of the VM's drives. | Check that the metrics are scraped. |
| `VM012 (CPU model) could not tell for` | The VM sets no CPU model, and the cluster's default or the VM's preference could not be read. | Ask for the right to read the KubeVirt object and preferences. |
| `VM012 (virtio-rng) could not tell for` | The guest operating system is not known, because there is no guest agent and no OS set on the VM, and only Linux guests are checked. For a Linux VM that names a preference, VirtLens could not tell from the preference whether the VM has a virtio random number generator. | Install the guest agent, or set the OS on the VM. |
| `VM013 could not tell for` | The cluster gave no time since when the guest agent has been missing. | Read the VM with `oc`. |
| `VM015 could not tell for` | VMs name a secondary network, and your account may not list network attachment definitions in its namespace, or the cluster does not serve them. | Ask for the right to list network attachment definitions. |
| `VM016 was not checked: the snapshot has` | The snapshot has no time, so the last 7 days cannot be told. | Reload. |
| `VM016 could not date` | Some snapshots have no time, so they are not counted. | Read them with `oc`. |
| `VM019 (deprecated machine type) could` | The deprecated machine types are a cluster-wide figure that was not read. The text after the colon says why. | Follow the reason in the Prometheus section of this page. |

## Findings about snapshot contents

A finding about orphaned snapshot contents ends with a sentence about the space that deleting the content frees.

| Words in the reason | What it means | What to do |
|---|---|---|
| `Deleting it may free space, but how much` | VirtLens does not know how much space deleting the content would free. | Look at the content's size on the storage. |
| `Deleting it frees space on the storage.` | Deleting the content frees space on the storage. | Delete it if nothing uses it. |
| `Deleting it does not free space: its` | The content's deletion policy is Retain, so deleting it leaves the data on the storage. | Remove the data on the storage by hand if you do not need it. |

## Node health checks

These reasons appear in the Node failure report.

| Words in the reason | What it means | What to do |
|---|---|---|
| `NodeHealthCheck is not served by this cluster, so` | The cluster does not serve NodeHealthCheck, so none selects the worker. | Install the node health check operator if you want worker failure handled. |
| `NodeHealthCheck is not served by this cluster and` | The cluster serves neither NodeHealthCheck nor MachineHealthCheck. | Install the node health check operator if you want worker failure handled. |
| `MachineHealthCheck is not served by this cluster` | The cluster does not serve MachineHealthCheck. | None, if you use NodeHealthCheck. |
| `no NodeHealthCheck selects it` | NodeHealthChecks exist, and none selects the worker. | Check the selector of each NodeHealthCheck. |
| `no MachineHealthCheck selects a Machine` | MachineHealthChecks exist, and none selects a Machine. | Check the selector of each MachineHealthCheck. |

## Who can do what: the Access report

These reasons appear in the Access report.

| Words in the reason | What it means | What to do |
|---|---|---|
| `The cluster-wide bindings could not be` | VirtLens could not read the cluster-wide role bindings, so a subject may hold rights in every namespace that this table does not show. | Ask for the right to list cluster role bindings. |
| `could not be read, so its rights are not` | A role could not be read, so the rights of the subject are not known. An empty cell does not mean the subject has no rights. | Read the Reason column and ask for the right it names. |
| `1 binding was read that gives no right` | One binding gives no right over VMs, so it is not listed. | None. |
| `bindings were read that give no right` | Some bindings give no right over VMs, so they are not listed. | None. |

## Other reasons, continued

| Words in the reason | What it means | What to do |
|---|---|---|
| `was skipped:` | A site-written rule was skipped. The text after the colon says why. | Run `virtlens check-cel` on the rule. |

## The update check

These reasons appear in the `update` part of the status (`GET /api/v1/status`) when the administrator started VirtLens with `--update-check`. The check is never shown as current when it has no answer.

| Words in the reason | What it means | What to do |
|---|---|---|
| `The check has not yet asked the project for its latest release.` | The check is on and has not made its first request yet. | Wait a minute and read the status again. |
| `the project's releases page could not be reached` | The VirtLens server could not connect to `api.github.com` on port 443. | Let the server reach that address, or leave the check off. VirtLens asks again after an hour. |
| `the project's releases page answered` | GitHub's page answered with an error code, which the reason gives. | Wait. VirtLens asks again after an hour. |
| `the project has published no release yet` | The project's releases page lists no published release. | None. Nothing newer exists to find. |
| `the answer of the releases page could not be read`; `the latest release has no version VirtLens can read` | The answer was too large, was not what VirtLens expects, or named a release by something that is not a version number. | None. VirtLens asks again after a day. |
| `this build has no release version, so it cannot be compared with the latest release` | This VirtLens was built without a release number (for example a build from a branch). | Use a release build to get the comparison. |

## Next steps

- [Fix a VirtLens problem by its symptom](troubleshooting.md)
- [Connect VirtLens to Prometheus and check its history](metrics-history.md)
