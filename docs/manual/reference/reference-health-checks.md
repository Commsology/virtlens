# Look up a VirtLens health check and how to fix it

Each VirtLens health check has an entry that says what it looks at, how severe a finding is, when its result is not known and what to do.

![Look up a VirtLens health check and what to do about it: a diagram of Health view, Check, Finding with a severity, API server, What to do, drawn inside Your browser, VirtLens, OpenShift cluster.](images/reference-health-checks.drawio.svg)

[Download the diagram](images/reference-health-checks.drawio.svg) to open and edit it in draw.io.

Bold labels show what a check page describes. Grey frames show the surrounding context.

1. A check looks at objects your token may list.
2. A finding has the severity error, warning or info.
3. Each check says what to do.

This page is made from VirtLens's own registries, so it always matches the version that you run.

## Terms used in this page

- **Health check**: a rule that looks at the cluster snapshot and returns findings. VirtLens never answers healthy for what it could not read.
- **Finding**: the result of one check about one or more objects. It has a message, an impact and a fix.
- **Severity**: how serious a finding is: error, warning or info.
- **not known**: VirtLens could not find out the value, for example because your rights do not allow it to read the object. The cell or the table says why.

The health checks read the same snapshot of the cluster as the tables and return findings. A check never reads the cluster itself, and it never answers "healthy" for what it could not read. When an input is missing, the check leaves that object out and says so in a notice at the top of the Health page.

Each finding has a message, an impact and a fix, and one of three severities. Findings are listed worst first: error, then warning, then info. A finding links to a page of the KubeVirt, Ceph, Kubernetes or Red Hat documentation that explains the condition.

This page lists the checks that are built in. A site can add rules of its own in a rules file; those rules are loaded when the server starts and are not listed here.

Every check names the resources it needs. When the cluster does not serve one of them, or your own rights do not allow listing it, the check does not run, and the result names the check and the reason. The findings of all checks are also a table, [Findings](table-findings.md).

## Checks: AC001 to VM016

| Check | What it finds | Kind | Severity |
| --- | --- | --- | --- |
| [AC001](reference-health-checks.md#ac001) | Broad access to every VM | platform | info |
| [BK001](reference-health-checks.md#bk001) | VM with no recent snapshot | snapshot | info |
| [CT001](reference-health-checks.md#ct001) | Certificate close to expiry | platform | error, warning, info |
| [DR001](reference-health-checks.md#dr001) | VM in Regional DR whose data is not in sync or not synced recently | storage | warning |
| [DR002](reference-health-checks.md#dr002) | Disk made from a snapshot that Regional DR cannot protect | storage | warning |
| [ND001](reference-health-checks.md#nd001) | Node not ready | node | error |
| [ND002](reference-health-checks.md#nd002) | Node pressure | node | warning |
| [ND003](reference-health-checks.md#nd003) | Node cordoned | node | info |
| [ND004](reference-health-checks.md#nd004) | virt-handler missing or not ready | node | error |
| [ND005](reference-health-checks.md#nd005) | Node network policy failing | node | warning |
| [ND006](reference-health-checks.md#nd006) | CPU contention on a node | node | warning |
| [NR001](reference-health-checks.md#nr001) | Workers with VMs that no node health check covers | node | warning |
| [NR002](reference-health-checks.md#nr002) | VMs whose run strategy does not restart them elsewhere | vm | info |
| [NR003](reference-health-checks.md#nr003) | VMs with a disk that exists on one node only | vm | warning |
| [NW001](reference-health-checks.md#nw001) | VM interface with no network policy VirtLens can see | vm | warning, info |
| [PL001](reference-health-checks.md#pl001) | Virtualization operator degraded or not available | platform | error |
| [PL002](reference-health-checks.md#pl002) | HyperConverged health status | platform | error, warning |
| [PL003](reference-health-checks.md#pl003) | Virtualization alerts firing | platform | error, warning, info |
| [PL004](reference-health-checks.md#pl004) | No descheduler | platform | info |
| [PL005](reference-health-checks.md#pl005) | Prometheus has no persistent storage | platform | info |
| [ST001](reference-health-checks.md#st001) | Claim lost or stuck Pending | storage | error |
| [ST002](reference-health-checks.md#st002) | Data volume failed or restarting | storage | error |
| [ST003](reference-health-checks.md#st003) | Orphaned claim | storage | warning, info |
| [ST004](reference-health-checks.md#st004) | Orphaned snapshot content | snapshot | warning |
| [ST005](reference-health-checks.md#st005) | Old snapshot | snapshot | warning |
| [ST006](reference-health-checks.md#st006) | Volume attach or mount failures | storage | warning |
| [ST007](reference-health-checks.md#st007) | Ceph health | storage | error, warning |
| [ST008](reference-health-checks.md#st008) | Storage class near full | storage | error, warning |
| [ST009](reference-health-checks.md#st009) | No default virtualization storage class | storage | info |
| [VM001](reference-health-checks.md#vm001) | VM cannot run | vm | error |
| [VM002](reference-health-checks.md#vm002) | VM running but not ready | vm | error |
| [VM003](reference-health-checks.md#vm003) | VM crashed | vm | error |
| [VM004](reference-health-checks.md#vm004) | VM blocks node drain | vm | warning |
| [VM005](reference-health-checks.md#vm005) | VM shuts down during node maintenance | vm | warning |
| [VM006](reference-health-checks.md#vm006) | More vCPUs than the node has cores | vm | warning |
| [VM007](reference-health-checks.md#vm007) | vCPU change not applied | vm | warning |
| [VM008](reference-health-checks.md#vm008) | VM waits for a host CPU | vm | error, warning |
| [VM009](reference-health-checks.md#vm009) | Duplicate MAC address | vm | error, warning |
| [VM010](reference-health-checks.md#vm010) | Duplicate IP address on a network | vm | error |
| [VM011](reference-health-checks.md#vm011) | Windows without Hyper-V enlightenments | vm | warning |
| [VM012](reference-health-checks.md#vm012) | Tuning | vm | info |
| [VM013](reference-health-checks.md#vm013) | Guest agent not connected | vm | warning |
| [VM014](reference-health-checks.md#vm014) | VM waits for a restart | vm | warning |
| [VM015](reference-health-checks.md#vm015) | Network of the VM does not exist | vm | warning, info |
| [VM016](reference-health-checks.md#vm016) | Failed live migration | vm | warning |

## Checks: VM017 to VM019

| Check | What it finds | Kind | Severity |
| --- | --- | --- | --- |
| [VM017](reference-health-checks.md#vm017) | No resource limits | vm | info |
| [VM018](reference-health-checks.md#vm018) | VM on an old launcher | vm | warning |
| [VM019](reference-health-checks.md#vm019) | Deprecated machine type | vm | info |

## AC001

Broad access to every VM.

- **What it checks:** Reads the cluster-wide role bindings and cluster roles. It raises one finding per user, group or service account that can delete VMs, open a console or VNC session, or hold a wildcard rule covering `kubevirt.io`, in every namespace. Platform system accounts are left out. The findings are one variant per subject kind. The check shows only what the bindings VirtLens can read allow. system:masters and other superusers are authorised without a binding, so no finding does not mean no one has access.
- **Kind:** platform.
- **Severity:** info.
- **Needs:** `clusterrolebindings.rbac.authorization.k8s.io` and `clusterroles.rbac.authorization.k8s.io`. When the cluster does not serve one of them, or your rights do not allow listing it, the check does not run and the result says so.
- **When it is not known:** If the recording never listed cluster role bindings or cluster roles, the check does not run and the result says so. A binding whose role cannot be read is left out, without a notice. The members of a group are not known to the cluster.
- **What to do:** Check that the access is meant. If it is not, bind the role in the namespaces that need it with a RoleBinding and remove the cluster-wide binding.

## BK001

VM with no recent snapshot.

- **What it checks:** Looks at each running VM for a ready KubeVirt VirtualMachineSnapshot made in the last 48 hours. When VirtLens can read Velero, it also counts a completed Velero backup made in the last 48 hours. It raises one finding for the cluster that lists all running VMs with neither. A VM that is not running is skipped. A backup tool that VirtLens does not read may still protect the VMs, so the finding is information only.
- **Kind:** snapshot.
- **Severity:** info.
- **Needs:** `virtualmachines.kubevirt.io`, `virtualmachineinstances.kubevirt.io` and `virtualmachinesnapshots.snapshot.kubevirt.io`. When the cluster does not serve one of them, or your rights do not allow listing it, the check does not run and the result says so.
- **When it is not known:** If the snapshot has no time, the age of a snapshot cannot be told, the check does not run and the result carries a notice. A running VM whose cover cannot be told (for example because of the namespaces you may read) is counted as not known. The notice gives the count and the reasons, and the finding says how many more VMs could not be checked.
- **What to do:** Schedule snapshots or backups of these VMs, or confirm that your backup tool covers them. VirtLens sees KubeVirt snapshots and OADP or Velero backups. It does not see backups made by other tools.

## CT001

Certificate close to expiry.

- **What it checks:** Reads when each certificate expires. For cert-manager it reads `status.notAfter`, `status.renewalTime` and `spec.renewal.policy` of each Certificate. For each node's kubelet it reads the metrics `kubelet_certificate_manager_client_ttl_seconds` and `kubelet_certificate_manager_server_ttl_seconds`, and for the API server's client certificates it reads `apiserver_client_certificate_expiration_seconds`. A cert-manager Certificate with no renewal scheduled, with renewal disabled, or with renewal more than an hour overdue is a warning when under 30 days are left, and an error when under 7 days are left or it has expired. A Certificate whose renewal is scheduled and on time raises nothing. The kubelet and API server client certificates are renewed by the platform, so they raise an information finding only, when under 3 days are left or the certificate has expired. There is one finding per certificate.
- **Kind:** platform.
- **Severity:** error, warning, info.
- **Needs:** no resource is a condition for running. The check always runs; what it could not read is under When it is not known.
- **When it is not known:** A certificate whose date cannot be read is not judged. This happens when cert-manager has not issued it (no `status.notAfter`), when the date is not a valid time, when you may not list Certificates, when Prometheus holds no figure for a node, or when you may not list nodes. The result then carries a notice that names the certificates and gives the reason. On every cluster a standing notice also says that the API server serving certificate, the ingress default certificate and KubeVirt's own certificates are not checked, because their expiry is held in Secrets, which VirtLens does not read.
- **What to do:** For a cert-manager Certificate, describe the Certificate and its issuer to find why it is not renewed. For a kubelet certificate, list the pending CertificateSigningRequests and read the kubelet log on the node. For the API server client certificates, read the API server log and check the cluster's certificate rotation.

## DR001

VM in Regional DR whose data is not in sync or not synced recently.

- **What it checks:** Looks at each VM that a Regional DR volume replication group lists on this cluster. It raises one finding for a VM when the group's DataProtected condition is False, when the VM's newest sync is older than twice the group's schedule interval (Primary groups only), or when the group lists some of the VM's disks but not all of them. A group in the Secondary role is not judged. When the cluster does not serve the volume replication group resource, Regional DR is not installed and the check does nothing.
- **Kind:** storage.
- **Severity:** warning.
- **Needs:** no resource is a condition for running. The check always runs; what it could not read is under When it is not known.
- **When it is not known:** If the volume replication groups were not captured or you may not list them, the check does not run and the result carries a notice that says so. A VM that a group in a namespace you cannot read may list is counted as not known. The notice gives the count and the reason, and each finding says how many more VMs could not be checked. The check does not show whether the peer cluster can start the VM.
- **What to do:** Look at the volume replication group named in the finding on this cluster, and at the DRPlacementControl on the hub cluster. The check cannot show whether the peer can start the VM.

## DR002

Disk made from a snapshot that Regional DR cannot protect.

- **What it checks:** Looks at each VM's disks that were made from a snapshot in a namespace that Regional DR covers. It raises one finding per VM when the replication class does not set flattenMode to force, and the replication group does not report that disk as in sync. Ceph CSI cannot enable replication on such a disk unless its RBD parent is mirrored. When the cluster does not serve the volume replication group resource, the check does nothing.
- **Kind:** storage.
- **Severity:** warning.
- **Needs:** no resource is a condition for running. The check always runs; what it could not read is under When it is not known.
- **When it is not known:** If the volume replication groups were not captured or you may not list them, the check does not run and the result carries a notice that says so. A disk whose replication class cannot be read is counted as not known, with the reason in a notice, and each finding says how many more disks could not be checked. VirtLens cannot read an RBD image's parent. It reads only that the disk was made from a snapshot.
- **What to do:** Set flattenMode to force in the VolumeReplicationClass (and in the VolumeGroupReplicationClass, if one is used) that protects the disk, or flatten the disk.

## ND001

Node not ready.

- **What it checks:** Reads the Ready condition of each node. It raises one finding per node whose Ready is False, or Unknown because the kubelet has stopped reporting. The finding lists the VMs that run on the node.
- **Kind:** node.
- **Severity:** error.
- **Needs:** `nodes`. When the cluster does not serve one of them, or your rights do not allow listing it, the check does not run and the result says so.
- **When it is not known:** A node that reports no Ready condition is left out and counted. The result carries a notice with the count.
- **What to do:** Open the node in the console and read its conditions and events. Check the machine and its kubelet. If the node is lost, repair or remove it so that its VMs can restart elsewhere.

## ND002

Node pressure.

- **What it checks:** Reads the node conditions MemoryPressure, DiskPressure, PIDPressure and NetworkUnavailable. It raises one finding per node where any of them is True, and names them.
- **Kind:** node.
- **Severity:** warning.
- **Needs:** `nodes`. When the cluster does not serve one of them, or your rights do not allow listing it, the check does not run and the result says so.
- **When it is not known:** A node that reports none of MemoryPressure, DiskPressure and PIDPressure is counted as not known. The result carries a notice with the count.
- **What to do:** Find what uses the memory, disk or process slots on the node, or what the network plug-in reports. Free it or move VMs to another node.

## ND003

Node cordoned.

- **What it checks:** Reads `spec.unschedulable` of each node. It raises one finding per node that is cordoned, and lists the VMs that run on it. A node that does not set the field is treated as not cordoned.
- **Kind:** node.
- **Severity:** info.
- **Needs:** `nodes`. When the cluster does not serve one of them, or your rights do not allow listing it, the check does not run and the result says so.
- **When it is not known:** The check reads one field that a node either sets or does not, so it has no not-known case. If the cluster does not serve nodes or you may not list them, the check does not run and the result says so.
- **What to do:** If maintenance is over, uncordon the node. If maintenance is still going on, the finding is expected.

## ND004

virt-handler missing or not ready.

- **What it checks:** Reads the virt-handler column of the nodes table, which is built from the virt-handler pods in openshift-cnv. It raises one finding per node where the column is Missing (no virt-handler pod) or Not ready.
- **Kind:** node.
- **Severity:** error.
- **Needs:** no resource is a condition for running. The check always runs; what it could not read is under When it is not known.
- **When it is not known:** If the pods of every namespace were not read, a node's virt-handler state is not known. Those nodes are counted and the result carries a notice. If you may not read the nodes table, the check does not run and the result says so.
- **What to do:** Read the virt-handler pods in openshift-cnv. The daemon set may be rolling out, the node may be tainted so that the pod cannot run, or the pod may be failing.

## ND005

Node network policy failing.

- **What it checks:** Reads the NodeNetworkConfigurationEnactment objects. It raises one finding per enactment whose Failing condition is True, one for each node and node network policy, with the reason when it has one. An enactment without a node label is skipped.
- **Kind:** node.
- **Severity:** warning.
- **Needs:** no resource is a condition for running. The check always runs; what it could not read is under When it is not known.
- **When it is not known:** If the cluster does not serve enactments, NMState is not installed and the check says nothing. If you may not list them, the check raises no finding and the result carries a notice that says so.
- **What to do:** Read the failing enactment's message in the Node network policies table or the console, correct the policy, and let NMState apply it again.

## ND006

CPU contention on a node.

- **What it checks:** Reads the CPU ready figure of each running VM, which is derived from `kubevirt_vmi_vcpu_delay_seconds_total` over the last 5 minutes. A VM with dedicated CPUs, or whose instance is not in phase Running, is skipped. It raises one finding per node when 2 or more VMs on it wait for a host CPU more than 5 percent of the time per vCPU. One such VM alone is VM008's finding.
- **Kind:** node.
- **Severity:** warning.
- **Needs:** `virtualmachines.kubevirt.io` and `virtualmachineinstances.kubevirt.io`. When the cluster does not serve one of them, or your rights do not allow listing it, the check does not run and the result says so.
- **When it is not known:** If metrics were not read or Prometheus cannot be reached, the check does not run and the result carries a notice with the reason. A running VM for which Prometheus has no figure is counted and named in a notice. If you may not read VMs or VM instances, the check does not run and the result says so.
- **What to do:** Move VMs to other nodes, give some of them fewer vCPUs or dedicated CPUs, or add capacity.

## NR001

Workers with VMs that no node health check covers.

- **What it checks:** Reads the node failure configuration only. For each worker that runs at least one VM, it checks whether a NodeHealthCheck or MachineHealthCheck selects the worker, and raises a warning (variant uncovered) when none does. It also raises a warning (variants disabled and paused) for each NodeHealthCheck that is Disabled or Paused. It raises a warning (variant operator) for each Node Health Check, Self Node Remediation or Fence Agents Remediation operator whose ClusterServiceVersion is Degraded. The check cannot tell that a remediation will work.
- **Kind:** node.
- **Severity:** warning.
- **Needs:** `nodes`, `virtualmachines.kubevirt.io` and `virtualmachineinstances.kubevirt.io`. When the cluster does not serve one of them, or your rights do not allow listing it, the check does not run and the result says so.
- **When it is not known:** A worker whose coverage cannot be told is counted as not known. The result carries a notice with the count and the reasons, and each finding says how many more workers could not be checked. If you may not read the Operators table, the operator part does not run and the result says so. A tool that VirtLens does not read may handle node failure instead. If the cluster does not serve nodes, VMs or VM instances, the check does not run and the result says so.
- **What to do:** Create a NodeHealthCheck whose selector matches the worker and whose remediationTemplate names a Self Node Remediation or Fence Agents Remediation template. For a disabled or paused check, read its conditions. For a degraded operator, read its ClusterServiceVersion and its pods.

## NR002

VMs whose run strategy does not restart them elsewhere.

- **What it checks:** Looks at each VM whose instance is in phase Running and reads its run strategy (`spec.runStrategy`, else `spec.running`, else `status.runStrategy`). It raises one finding per strategy (variants Manual and Once), each for a set of VMs. The strategies Always, RerunOnFailure and Halted are not reported. The finding rests on KubeVirt's documentation of these run strategies.
- **Kind:** vm.
- **Severity:** info.
- **Needs:** `virtualmachines.kubevirt.io` and `virtualmachineinstances.kubevirt.io`. When the cluster does not serve one of them, or your rights do not allow listing it, the check does not run and the result says so.
- **When it is not known:** A running VM that sets no run strategy, or one VirtLens does not know, is counted as not known. The result carries a notice with the count, and each finding says how many more VMs could not be checked.
- **What to do:** To make the VM come back by itself, set runStrategy to Always, or to RerunOnFailure to restart it only after a crash or a node failure.

## NR003

VMs with a disk that exists on one node only.

- **What it checks:** Reads the Disks table. For each running VM it looks for a disk that exists on one node only: a host disk, or a claim on a storage class whose provisioner is `kubevirt.io.hostpath-provisioner` or `topolvm.io`. A claim on a class with no provisioner (`kubernetes.io/no-provisioner`) is listed apart as one that may exist on one node only. It raises one finding (variant local) for the set of VMs. VMs with ReadWriteOnce Ceph block volumes are not a finding, only a notice.
- **Kind:** vm.
- **Severity:** warning.
- **Needs:** `virtualmachines.kubevirt.io`, `virtualmachineinstances.kubevirt.io` and `storageclasses.storage.k8s.io`. When the cluster does not serve one of them, or your rights do not allow listing it, the check does not run and the result says so.
- **When it is not known:** A disk whose storage class is not known or was not read is counted as not known, and a Ceph block claim with no access modes also. The result carries a notice with the count, and the finding says how many more disks could not be checked. A second notice names the VMs that use ReadWriteOnce Ceph block volumes, because VirtLens does not read the fencing setup. If you may not read the Disks table, the check does not run and the result says so.
- **What to do:** Put the disks on storage that every node can reach (a replicated class such as ODF), or keep backups (see BK001) and plan the restore.

## NW001

VM interface with no network policy VirtLens can see.

- **What it checks:** Reads the network policy coverage table, which matches each VM interface against the NetworkPolicy and MultiNetworkPolicy objects VirtLens can read. It has three variants, each one finding for a set of VMs. Variant none (warning): the VM has an interface that no policy VirtLens can see selects. Variant not-enforceable (information): the interface is on a secondary network, where a NetworkPolicy does not apply and MultiNetworkPolicy is switched off. Variant one-direction (information): a policy selects the interface for ingress or egress but not for the other direction. The check never says an interface is open: a firewall or security group that VirtLens does not read may restrict it.
- **Kind:** vm.
- **Severity:** warning, info.
- **Needs:** `virtualmachines.kubevirt.io`. When the cluster does not serve one of them, or your rights do not allow listing it, the check does not run and the result says so.
- **When it is not known:** An interface whose coverage cannot be told is counted as not known. The result carries a notice with the count and the reasons, and each finding says how many more interfaces could not be checked. If you may not read the table, the check does not run and the result says so. A policy's rules are not read, so a direction that a policy selects may still allow everything.
- **What to do:** Add a NetworkPolicy (a default deny for the namespace, then rules for what each VM needs). For a secondary network, add a MultiNetworkPolicy that names the network. Or confirm that a firewall or security group outside VirtLens's view restricts the traffic. For the not-enforceable variant, restrict the network outside the cluster, move the VM to a primary user-defined network, or switch MultiNetworkPolicy on and add policies.

## PL001

Virtualization operator degraded or not available.

- **What it checks:** Reads the Operators table for the five core objects of OpenShift Virtualization: HyperConverged, KubeVirt, CDI, SSP and NetworkAddonsConfig. It raises one finding per object whose status is Degraded or Unavailable, and includes the message the object gives. An object that is not installed, or a kind with no instance, is skipped.
- **Kind:** platform.
- **Severity:** error.
- **Needs:** no resource is a condition for running. The check always runs; what it could not read is under When it is not known.
- **When it is not known:** An object that reports no status, or that you may not list, is not judged. The result carries a notice that names the kinds. If you may not read the Operators table, the check does not run and the result says so.
- **What to do:** Read the object's conditions and the operator's pods in the openshift-cnv namespace. The Operators table shows the same status.

## PL002

HyperConverged health status.

- **What it checks:** Reads the Prometheus metric `kubevirt_hco_system_health_status`, which the HyperConverged operator sets from the alerts it watches. A value of 0 raises nothing. A value of 1 is a warning and a value of 2 or more is an error. There is one finding for the cluster.
- **Kind:** platform.
- **Severity:** error, warning.
- **Needs:** no resource is a condition for running. The check always runs; what it could not read is under When it is not known.
- **When it is not known:** If the figure is not read (it needs the right to read cluster-wide metrics), Prometheus cannot be reached, or Prometheus holds no such series, the check cannot tell and the result carries a notice with the reason. If the cluster does not serve HyperConverged, the operator is not installed and the check says nothing.
- **What to do:** See the firing alerts (PL003) and the operator status (PL001). The alert descriptions say what to do.

## PL003

Virtualization alerts firing.

- **What it checks:** Reads the virtualization alerts that Alertmanager reports as firing, with your own token. An instance that a silence or an inhibition holds back is not firing: it is left out, and a finding says how many instances of the alert are held back. It raises one finding per alert name. The finding is an error when the alert's severity or its operator health impact is critical, a warning when either is warning, and information otherwise. The finding gives the number of instances of the alert.
- **Kind:** platform.
- **Severity:** error, warning, info.
- **Needs:** no resource is a condition for running. The check always runs; what it could not read is under When it is not known.
- **When it is not known:** If Alertmanager was not read (it needs the right to read cluster-wide metrics and the right to read Alertmanager, and an address for it), or cannot be reached, the check cannot tell and the result carries a notice with the reason. VirtLens then shows no alert as firing: without Alertmanager it cannot tell a silenced alert from one that is firing.
- **What to do:** Open the alert in the Alerting page of the console and read its description and runbook.

## PL004

No descheduler.

- **What it checks:** Counts the worker nodes. When the cluster has more than 2 workers and no KubeDescheduler object exists, it raises one finding for the cluster. A cluster with 2 workers or fewer is not checked. A cluster that does not serve KubeDescheduler is treated as having none. The check does not read which profiles a descheduler runs.
- **Kind:** platform.
- **Severity:** info.
- **Needs:** `nodes`. When the cluster does not serve one of them, or your rights do not allow listing it, the check does not run and the result says so.
- **When it is not known:** If you may not list KubeDescheduler objects, the check cannot tell: it raises no finding and the result carries a notice. If you may not list nodes, the check does not run and the result says so.
- **What to do:** Install the Kube Descheduler operator and a KubeDescheduler with a profile for virtualization.

## PL005

Prometheus has no persistent storage.

- **What it checks:** Reads the cluster-monitoring-config ConfigMap in the openshift-monitoring namespace. It raises one finding for the cluster when the ConfigMap has no volumeClaimTemplate under prometheusK8s, or when the ConfigMap does not exist, so that OpenShift's defaults apply.
- **Kind:** platform.
- **Severity:** info.
- **Needs:** no resource is a condition for running. The check always runs; what it could not read is under When it is not known.
- **When it is not known:** If the monitoring configuration cannot be read (you may not read it, it is not valid YAML, or the recording did not capture it), the check raises no finding and the result carries a notice that says it was not checked.
- **What to do:** Add a volumeClaimTemplate under prometheusK8s in the cluster-monitoring-config ConfigMap, with a storage class and a size. If the ConfigMap does not exist, create it.

## ST001

Claim lost or stuck Pending.

- **What it checks:** Reads the claims table. It raises an error for each claim whose status is Lost. It also raises an error for each claim that has been Pending longer than 10 minutes. For a claim on a class with the binding mode WaitForFirstConsumer, it raises a finding only when a running VM uses the claim, because Pending is normal until then.
- **Kind:** storage.
- **Severity:** error.
- **Needs:** no resource is a condition for running. The check always runs; what it could not read is under When it is not known.
- **When it is not known:** A Pending claim with no creation time, or whose storage class binding mode cannot be read, is counted as not known and left out. The result carries a notice with the count. If you may not read the claims table, the check does not run and the result says so.
- **What to do:** For a Lost claim, find out why the volume disappeared. If the data is still on the storage, restore the volume object. Otherwise restore the VM from a backup. For a Pending claim, read the claim's events: the storage class may not exist, may have no capacity, or its driver may be failing.

## ST002

Data volume failed or restarting.

- **What it checks:** Reads each DataVolume. It raises one finding per data volume whose `status.phase` is Failed, or whose `status.restartCount` is greater than 3 (the limit of the CDIDataVolumeUnusualRestartCount alert).
- **Kind:** storage.
- **Severity:** error.
- **Needs:** `datavolumes.cdi.kubevirt.io`. When the cluster does not serve one of them, or your rights do not allow listing it, the check does not run and the result says so.
- **When it is not known:** A data volume that reports no restart count is treated as never restarted. If the cluster does not serve DataVolumes or you may not list them, the check does not run and the result says so.
- **What to do:** Read the data volume's conditions and the importer pod's log. Fix the source address, the credentials or the storage class, then create the data volume again.

## ST003

Orphaned claim.

- **What it checks:** Reads the Orphan column of the claims table. It raises one warning per claim marked Yes. Claims marked Review (nothing VirtLens can see uses them now, but a migration, a workload scaled to zero or a restore may need them) are one information finding (variant review) for the whole set.
- **Kind:** storage.
- **Severity:** warning, info.
- **Needs:** no resource is a condition for running. The check always runs; what it could not read is under When it is not known.
- **When it is not known:** A claim whose orphan state cannot be told, because something that would show whether it is used could not be read, is counted as not known. The result carries a notice with the count. If you may not read the claims table, the check does not run and the result says so.
- **What to do:** Check the claim in the PVCs table (the Orphan reason column). Delete it only when you are sure nothing needs it. For the review set, filter the Orphan column to Review and read each claim's reason before deleting any.

## ST004

Orphaned snapshot content.

- **What it checks:** Reads the snapshot contents table. It raises one finding per VolumeSnapshotContent marked Orphan, which no snapshot refers to. The finding says whether deleting it frees space, from its deletion policy.
- **Kind:** snapshot.
- **Severity:** warning.
- **Needs:** no resource is a condition for running. The check always runs; what it could not read is under When it is not known.
- **When it is not known:** A content whose state is Not known, because a kind that could show whether a VM snapshot or group snapshot uses it could not be read, is counted. The result carries a notice with the count. If you may not read the table, the check does not run and the result says so.
- **What to do:** Check the content in the table of orphaned snapshot contents and delete it when nothing needs it. The snapshot driver may have failed to clean up.

## ST005

Old snapshot.

- **What it checks:** Reads the snapshots table. It raises one finding per VM snapshot or volume snapshot older than 30 days. A volume snapshot that a VM snapshot made is counted with that VM snapshot, and snapshots in the openshift-virtualization-os-images namespace are skipped, because the cluster manages them.
- **Kind:** snapshot.
- **Severity:** warning.
- **Needs:** no resource is a condition for running. The check always runs; what it could not read is under When it is not known.
- **When it is not known:** A snapshot with no creation time is counted and left out. The result carries a notice with the count. If you may not read the snapshots table, the check does not run and the result says so.
- **What to do:** Delete the snapshot if a newer one or a backup replaces it.

## ST006

Volume attach or mount failures.

- **What it checks:** Reads Events with the reason FailedAttachVolume or FailedMount that are not of type Normal, from the last 24 hours. It groups them per object, and maps a virt-launcher pod to its VM. It raises one finding per object that names the reasons, the number of events and the time of the latest.
- **Kind:** storage.
- **Severity:** warning.
- **Needs:** `events`. When the cluster does not serve one of them, or your rights do not allow listing it, the check does not run and the result says so.
- **When it is not known:** An event with no time is counted as inside the window. If the cluster does not serve Events or you may not list them, the check does not run and the result says so.
- **What to do:** Read the events in the Events table. The volume may still be attached to another node, the storage driver may be down, or the node may have lost its path to the storage.

## ST007

Ceph health.

- **What it checks:** Reads the Prometheus metrics `ceph_health_status` and `ceph_health_detail`. It raises one finding (variant health) for the Ceph cluster: a warning for `HEALTH_WARN` and an error for `HEALTH_ERR`. It also raises one finding per raised Ceph health check, an error when that check's severity is `HEALTH_ERR` and a warning otherwise.
- **Kind:** storage.
- **Severity:** error, warning.
- **Needs:** `storageclasses.storage.k8s.io`. When the cluster does not serve one of them, or your rights do not allow listing it, the check does not run and the result says so.
- **When it is not known:** If the cluster has no Ceph storage class (provisioner ending in `rbd.csi.ceph.com` or `cephfs.csi.ceph.com`), the check says nothing. If it has one and the Ceph health figure was not read (it needs the right to read cluster-wide metrics), Prometheus cannot be reached, or Prometheus holds no `ceph_health_status`, the check cannot tell and the result carries a notice. If you may not list storage classes, the check does not run and the result says so.
- **What to do:** Run ceph health detail in the Ceph tools pod, or read the raised checks, and fix the cause before another failure adds to it. Look each raised check up in the Ceph health checks page that the finding links to.

## ST008

Storage class near full.

- **What it checks:** Reads the storage classes table, which gives each Ceph class's pool with its used and total space (from `ceph_pool_stored` and `ceph_pool_max_avail`). It raises one finding per pool: a warning when the pool is more than 80 percent full and an error when it is more than 90 percent full. Classes that share a pool are one finding. The two limits are common defaults, not read from the cluster.
- **Kind:** storage.
- **Severity:** error, warning.
- **Needs:** no resource is a condition for running. The check always runs; what it could not read is under When it is not known.
- **When it is not known:** A class whose pool has no figures in Prometheus is counted, and so is a Ceph class whose parameters name no pool. The result carries a notice for each count. If you may not read the table, the check does not run and the result says so.
- **What to do:** Add storage to the Ceph cluster or free space (delete orphaned claims and old snapshots). A pool is full well before 100 percent, because Ceph stops writes at its full ratio.

## ST009

No default virtualization storage class.

- **What it checks:** Reads the annotations of the storage classes. When the cluster has at least one storage class and none carries `storageclass.kubevirt.io/is-default-virt-class` set to true, it raises one finding for the cluster. The finding says whether a cluster default class exists as the fallback.
- **Kind:** storage.
- **Severity:** info.
- **Needs:** `storageclasses.storage.k8s.io`. When the cluster does not serve one of them, or your rights do not allow listing it, the check does not run and the result says so.
- **When it is not known:** A cluster with no storage class gives no finding. The check reads one annotation that a class either carries or does not, so it has no other not-known case. If you may not list storage classes, the check does not run and the result says so.
- **What to do:** Mark the class that VMs use by default with the annotation `storageclass.kubevirt.io/is-default-virt-class`=true.

## VM001

VM cannot run.

- **What it checks:** Reads each VM's `status.printableStatus`. It raises one finding per VM whose status is ErrorUnschedulable, ErrImagePull, ImagePullBackOff, CrashLoopBackOff, DataVolumeError, ErrorPvcNotFound or ErrorVMStateInUse, and says what that status means.
- **Kind:** vm.
- **Severity:** error.
- **Needs:** `virtualmachines.kubevirt.io`. When the cluster does not serve one of them, or your rights do not allow listing it, the check does not run and the result says so.
- **When it is not known:** A VM that reports no printableStatus matches none of these and is left out. If you may not list VMs, the check does not run and the result says so.
- **What to do:** The fix depends on the status. For ErrorUnschedulable, free capacity or lower what the VM asks for. For the image errors, check the image address, tag and pull secret. For a data volume or claim error, fix the source, storage or claim name. For CrashLoopBackOff, read the virt-launcher pod log.

## VM002

VM running but not ready.

- **What it checks:** Looks at each VM whose printableStatus is Running. It reads the Ready condition from the VM instance, else from the VM. It raises one finding per VM whose Ready is False for more than 5 minutes.
- **Kind:** vm.
- **Severity:** error.
- **Needs:** `virtualmachines.kubevirt.io` and `virtualmachineinstances.kubevirt.io`. When the cluster does not serve one of them, or your rights do not allow listing it, the check does not run and the result says so.
- **When it is not known:** A VM that is not ready but whose condition has no change time is counted and left out. The result carries a notice with the count.
- **What to do:** Open the VM's console and check that the guest finished booting. Read the VM's conditions for the reason it is not ready.

## VM003

VM crashed.

- **What it checks:** Raises one finding per VM whose instance is in phase Failed, or whose virt-launcher pod has a container that ended with the reason OOMKilled (in its state or its last state). An out-of-memory finding says that the VM crashed because its memory was too low.
- **Kind:** vm.
- **Severity:** error.
- **Needs:** `virtualmachines.kubevirt.io` and `virtualmachineinstances.kubevirt.io`. When the cluster does not serve one of them, or your rights do not allow listing it, the check does not run and the result says so.
- **When it is not known:** If you may not list pods, or the cluster does not serve them, the check still reports failed instances but cannot say whether they ran out of memory, and cannot see a launcher killed for memory while the instance looks well. The result carries a notice that says so.
- **What to do:** Read the events of the VM and the log of its virt-launcher pod, then start it again. For an out-of-memory crash, raise the VM's memory (the guest's memory and its request) first.

## VM004

VM blocks node drain.

- **What it checks:** Looks at each VM with an instance whose LiveMigratable condition is False. The check raises one finding per VM when the eviction strategy that applies is LiveMigrate. That strategy is the instance's, else the VM template's, else the KubeVirt object's `spec.configuration.evictionStrategy`. The VM then blocks draining its node.
- **Kind:** vm.
- **Severity:** warning.
- **Needs:** `virtualmachines.kubevirt.io` and `virtualmachineinstances.kubevirt.io`. When the cluster does not serve one of them, or your rights do not allow listing it, the check does not run and the result says so.
- **When it is not known:** When the VM sets no eviction strategy and the cluster default cannot be read, the strategy is not known and the VM is left out, without a notice.
- **What to do:** Remove what stops the migration (a ReadWriteOnce disk, a passed-through device or a node-local resource). Or set the eviction strategy to LiveMigrateIfPossible or None if shutting the VM down is acceptable.

## VM005

VM shuts down during node maintenance.

- **What it checks:** Reads the eviction strategy that applies to each VM: the instance's, else the VM template's, else the KubeVirt object's default. It raises one finding per VM whose strategy is None, because the VM is shut down, not migrated, when its node is drained.
- **Kind:** vm.
- **Severity:** warning.
- **Needs:** `virtualmachines.kubevirt.io`. When the cluster does not serve one of them, or your rights do not allow listing it, the check does not run and the result says so.
- **When it is not known:** A VM that sets no eviction strategy, when the cluster default (the KubeVirt object) cannot be read, is counted and left out. The result carries a notice with the count.
- **What to do:** Set the VM's eviction strategy to LiveMigrate (or LiveMigrateIfPossible) if its disks and devices allow live migration.

## VM006

More vCPUs than the node has cores.

- **What it checks:** Compares the vCPU count of each running VM with the allocatable CPU of its node. The count is sockets times cores times threads, read from the instance's current topology, else the instance's spec, else the VM template, else the instance type's `cpu.guest`. It raises one finding per VM that has more vCPUs than the node has cores to give.
- **Kind:** vm.
- **Severity:** warning.
- **Needs:** `virtualmachines.kubevirt.io`, `virtualmachineinstances.kubevirt.io` and `nodes`. When the cluster does not serve one of them, or your rights do not allow listing it, the check does not run and the result says so.
- **When it is not known:** A running VM whose vCPU count is not known, or whose node's allocatable CPU is not known, is counted. The result carries a notice with the count, and each finding says how many more VMs could not be checked. A VM that is not yet on a node is skipped.
- **What to do:** Give the VM fewer vCPUs than the cores of the smallest node it can run on.

## VM007

vCPU change not applied.

- **What it checks:** Compares the vCPU count that a VM instance runs with (`status.currentCPUTopology`) with the count the VM asks for (the VM template's cpu topology, else the instance type's `cpu.guest`). It raises one finding per VM where they differ. When the VM asks for more sockets than its maxSockets allows, the finding says the change cannot be applied to a running VM.
- **Kind:** vm.
- **Severity:** warning.
- **Needs:** `virtualmachines.kubevirt.io` and `virtualmachineinstances.kubevirt.io`. When the cluster does not serve one of them, or your rights do not allow listing it, the check does not run and the result says so.
- **When it is not known:** A VM whose instance reports no current topology, or whose requested count is not known, is left out, without a notice.
- **What to do:** Wait for the change to reach the running VM, and restart the VM if it does not. If the VM asks for more sockets than maxSockets, restart it and raise maxSockets so that the next change can be made live.

## VM008

VM waits for a host CPU.

- **What it checks:** Reads the CPU ready figure of each VM, which is derived from `kubevirt_vmi_vcpu_delay_seconds_total` over the last 5 minutes, as a percentage of time per vCPU. It raises one finding per VM greater than 5 percent (warning) or greater than 10 percent (error). The limits are VirtLens's thresholds, based on common VMware guidance. A VM with dedicated CPUs, or whose instance is not in phase Running, is skipped.
- **Kind:** vm.
- **Severity:** error, warning.
- **Needs:** `virtualmachines.kubevirt.io` and `virtualmachineinstances.kubevirt.io`. When the cluster does not serve one of them, or your rights do not allow listing it, the check does not run and the result says so.
- **When it is not known:** If metrics were not read or Prometheus cannot be reached, the check does not run and the result carries a notice with the reason. A running VM for which Prometheus has no figure is counted in a notice.
- **What to do:** Move VMs off its node, give it fewer vCPUs, or give it dedicated CPUs.

## VM009

Duplicate MAC address.

- **What it checks:** Reads the MAC addresses of each VM: the running ones from the instance's `status.interfaces` and spec interfaces, and the pinned ones from the VM template's macAddress. It raises one finding per MAC address and network that 2 or more VMs hold. It is an error when at least one VM is running with the address, and a warning when the address is only pinned in specs. The variant is the address, with the network when it is a secondary network.
- **Kind:** vm.
- **Severity:** error, warning.
- **Needs:** `virtualmachines.kubevirt.io`. When the cluster does not serve one of them, or your rights do not allow listing it, the check does not run and the result says so.
- **When it is not known:** The check compares only the MAC addresses that are set. An interface with no address is not compared.
- **What to do:** Give each VM its own MAC address. Remove the pinned address from one VM so that KubeVirt assigns one, or change it, then restart the VM.

## VM010

Duplicate IP address on a network.

- **What it checks:** Reads the IP addresses in the instance `status.interfaces` of each VM in phase Running, on secondary (multus) networks only. It raises one finding per address and network that 2 or more VMs report. Empty, loopback and link-local addresses are ignored. The pod network is not checked, because its addresses are not unique across VMs.
- **Kind:** vm.
- **Severity:** error.
- **Needs:** `virtualmachines.kubevirt.io` and `virtualmachineinstances.kubevirt.io`. When the cluster does not serve one of them, or your rights do not allow listing it, the check does not run and the result says so.
- **When it is not known:** An interface that reports no usable address is not compared. A VM that is not running keeps no claim on an address.
- **What to do:** Give one of the VMs another address. Change its static address in the guest, or its DHCP reservation.

## VM011

Windows without Hyper-V enlightenments.

- **What it checks:** Looks for Windows VMs with no Hyper-V enlightenments. A guest counts as Windows from the guest agent's OS information, else from the `vm.kubevirt.io/os` annotation, else from the preference name. It raises one finding for the set of VMs that have no `spec.domain.features.hyperv` and, when they name a preference, whose preference does not set preferredHyperv.
- **Kind:** vm.
- **Severity:** warning.
- **Needs:** `virtualmachines.kubevirt.io`. When the cluster does not serve one of them, or your rights do not allow listing it, the check does not run and the result says so.
- **When it is not known:** A Windows VM that names a preference that cannot be read is counted. A VM whose guest OS is not known (no guest agent and no OS set on the VM) is counted too. The result carries a notice for each count.
- **What to do:** Turn on the Hyper-V features in the VM, or choose a Windows preference that sets them, and restart the VMs.

## VM012

Tuning.

- **What it checks:** Reports configuration that costs speed. Each variant is one finding for a set of VMs. Variant disk-bus: a disk on a bus other than virtio. Variant nic-model: a network card whose model is not virtio. Variant virtio-rng: a Linux VM with no rng device. Variant iothreads: a running VM with a disk greater than 1000 IOPS (read plus write over the last 5 minutes, from `kubevirt_vmi_storage_iops_read_total` and `kubevirt_vmi_storage_iops_write_total`) and no dedicated IOThread or ioThreadsPolicy. Variant cpu-model: a CPU model that is neither host-model nor host-passthrough, taken from the instance, else the VM, else the instance type, else the cluster default.
- **Kind:** vm.
- **Severity:** info.
- **Needs:** `virtualmachines.kubevirt.io`. When the cluster does not serve one of them, or your rights do not allow listing it, the check does not run and the result says so.
- **When it is not known:** For virtio-rng, a VM whose guest OS is not known, or a Linux VM that names a preference, is counted and left out. For cpu-model, a VM whose model cannot be told, because the cluster default or the preference could not be read, is counted. For iothreads, if metrics were not read the variant is not checked, and a running VM with no IOPS figure for a drive is counted. The result carries a notice for each case.
- **What to do:** For a disk, move it to bus virtio. For a network card, set the model to virtio. For the random number generator, add an rng device. For a busy disk, set dedicatedIOThread on it or ioThreadsPolicy on the VM. For the CPU model, use host-model, or host-passthrough where all nodes have the same CPU. The guest needs the virtio drivers for the first two.

## VM013

Guest agent not connected.

- **What it checks:** Looks at each VM whose instance is in phase Running and is not paused. It raises one finding per VM whose AgentConnected condition is not True for more than 10 minutes. A guest agent that never connected leaves no condition, and counts as not connected from the time the instance started.
- **Kind:** vm.
- **Severity:** warning.
- **Needs:** `virtualmachines.kubevirt.io` and `virtualmachineinstances.kubevirt.io`. When the cluster does not serve one of them, or your rights do not allow listing it, the check does not run and the result says so.
- **When it is not known:** A VM for which the cluster gives no time since when the agent has been missing is counted and left out. The result carries a notice with the count.
- **What to do:** Install and start qemu-guest-agent in the guest, and make sure the VM has the guest-agent channel.

## VM014

VM waits for a restart.

- **What it checks:** Reads the conditions of each VM. It raises one finding per VM whose RestartRequired condition is True, and includes the message the cluster gives. The running VM does not yet have the configuration that was asked for.
- **Kind:** vm.
- **Severity:** warning.
- **Needs:** `virtualmachines.kubevirt.io`. When the cluster does not serve one of them, or your rights do not allow listing it, the check does not run and the result says so.
- **When it is not known:** A VM that reports no RestartRequired condition raises nothing. The check reads that one condition and has no other not-known case. If you may not list VMs, the check does not run and the result says so.
- **What to do:** Restart the VM when it suits, so that it starts with the new configuration.

## VM015

Network of the VM does not exist.

- **What it checks:** Reads the secondary (multus) networks that each VM names and looks for a NetworkAttachmentDefinition of that name in the namespace. It raises one finding per VM that names a network with no such definition. It is a warning, and information when the VM is stopped (printableStatus Stopped) and has no instance.
- **Kind:** vm.
- **Severity:** warning, info.
- **Needs:** `virtualmachines.kubevirt.io`. When the cluster does not serve one of them, or your rights do not allow listing it, the check does not run and the result says so.
- **When it is not known:** If you may not list network attachment definitions in a network's namespace, or the cluster does not serve them, the VM is counted as not known and left out. The result carries a notice with the count.
- **What to do:** Create the network attachment definition (or the user-defined network that makes it), or correct the network name in the VM.

## VM016

Failed live migration.

- **What it checks:** Reads the VirtualMachineInstanceMigration objects. It raises one finding per VM that had one or more failed live migrations (phase Failed, or `migrationState.failed` true) that ended in the last 7 days. The finding gives the count, the latest time and the failure reason when there is one.
- **Kind:** vm.
- **Severity:** warning.
- **Needs:** `virtualmachineinstancemigrations.kubevirt.io`. When the cluster does not serve one of them, or your rights do not allow listing it, the check does not run and the result says so.
- **When it is not known:** If the snapshot has no time, the last 7 days cannot be told, the check does not run and the result carries a notice. A failed migration with no usable time is counted and left out, and the result carries a notice with the count. If the cluster does not serve migrations or you may not list them, the check does not run and the result says so.
- **What to do:** Read the failed migration's reason and the virt-launcher log on the source node, and fix it before the next drain.

## VM017

No resource limits.

- **What it checks:** Reads the resource limits of each VM (the instance's `spec.domain.resources.limits`, else the VM template's) and the LimitRanges. It raises one finding per namespace, listing the VMs in it that set no CPU limit and no memory limit, when the namespace has no LimitRange that sets a default CPU or memory limit.
- **Kind:** vm.
- **Severity:** info.
- **Needs:** `virtualmachines.kubevirt.io` and `limitranges`. When the cluster does not serve one of them, or your rights do not allow listing it, the check does not run and the result says so.
- **When it is not known:** If you may not list LimitRanges, or the cluster does not serve them, the check does not run and the result says so. The check reads only the limits that are set, so it has no other not-known case.
- **What to do:** Set a limit on the VM, or give the namespace a LimitRange with default limits.

## VM018

VM on an old launcher.

- **What it checks:** Reads the label `kubevirt.io/outdatedLauncherImage` on each VM instance. It raises one finding per VM whose instance has that label, which KubeVirt sets when the launcher pod is from before the last KubeVirt update.
- **Kind:** vm.
- **Severity:** warning.
- **Needs:** `virtualmachines.kubevirt.io` and `virtualmachineinstances.kubevirt.io`. When the cluster does not serve one of them, or your rights do not allow listing it, the check does not run and the result says so.
- **When it is not known:** A VM with no running instance is not looked at. The check reads only that label. If you may not list VMs or instances, the check does not run and the result says so.
- **What to do:** Live-migrate or restart the VM so that it gets a current launcher. Check the KubeVirt workload update strategy if VMs are not moved on their own.

## VM019

Deprecated machine type.

- **What it checks:** Reads each VM's machine type (the instance's `status.machine.type`, else the VM template's `domain.machine.type`) and asks Prometheus whether the libvirt on the VM's node marks that type as deprecated. It raises one finding per VM whose machine type is deprecated.
- **Kind:** vm.
- **Severity:** info.
- **Needs:** `virtualmachines.kubevirt.io`. When the cluster does not serve one of them, or your rights do not allow listing it, the check does not run and the result says so.
- **When it is not known:** The deprecated machine types are a cluster-wide figure. If it was not read (not asked, or you have only namespace metrics), or Prometheus cannot be reached, the VMs are counted as not known and left out. The result carries a notice with the count and the reason.
- **What to do:** Change the VM's machine type to a current one, or remove it so that KubeVirt picks the newest, and restart the VM.

## Next steps

- [Read the health findings of your cluster in VirtLens](tutorial-health-findings.md)
- [Add your own health checks to VirtLens with site rules](site-rules.md)
- [Find why VirtLens shows Not known or a dash in a cell](troubleshoot-not-known.md)
- [Read the health findings table in VirtLens](table-findings.md)
