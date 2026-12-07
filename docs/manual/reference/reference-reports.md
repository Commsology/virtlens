# Find a VirtLens report and read its cards and lists

Each VirtLens report has a page that lists its cards, lists and thresholds, and says when a number is not known and why.

![Read a VirtLens report page: cards, lists and thresholds: a diagram of Report page, Card, List, Table, drawn inside Your browser, VirtLens.](images/reference-reports.drawio.svg)

[Download the diagram](images/reference-reports.drawio.svg) to open and edit it in draw.io.

Bold labels show what a report page describes. Grey frames show the surrounding context.

1. A card is one number.
2. A list is a short list of counts.
3. The rows are in a table with its own page.

This page is made from VirtLens's own registries, so it always matches the version that you run.

## Terms used in this page

- **Report**: a table with a short summary of its rows.
- **Card**: one number of a report's summary, such as how many VMs are covered by a backup.
- **List**: a short list of counts in a report's summary.
- **Threshold**: a line that a report draws, such as a percentage of memory in use. A flag of `virtlens serve` sets most of them.
- **not known**: VirtLens could not find out the value, for example because your rights do not allow it to read the object. The cell or the table says why.

A report is a table with a short summary of its rows. The summary is made from the rows of the table, so a number and the rows behind it cannot disagree. Each report has a page here, and its table has a page in the [table reference](reference-tables.md).

A report page lists the thresholds the report draws, then every card and every list it can show. For each card it says what it counts and when it is not known. A number that rests on things VirtLens could not check never stands alone as a count. When none of the things could be checked, the card is not known and gives the reason. When some could not, the card keeps its count and says how many are left out. [What a dash means](not-known.md) explains the rule.

A threshold has a default. It is set by a flag of `virtlens serve`, or, where the page says so, by a setting of the cluster. The [command line reference](command-serve.md) lists the flags.

## Reports: Right-sizing to Network policy coverage

| Report | What it is for |
| --- | --- |
| [Right-sizing](report-rightsize.md) | Shows which VMs have more vCPUs or memory than they used over a window of days, and which VMs have been stopped for a long time or never started. The usage figures come from Prometheus; the thresholds are VirtLens's own and are set by flags. A user who may read only some namespaces sees only the VMs of those namespaces, and the page says so. |
| [Licence counts](report-licence.md) | Counts the nodes, their physical cores, and the VMs whose guest is Windows or Red Hat Enterprise Linux, as the numbers a licence count starts from. It is a count only: it makes no statement about how many licences are needed, which depends on the terms of an agreement. A user who may read only some namespaces sees the VMs of those namespaces, and the cards say so. |
| [Showback](report-showback.md) | Adds up, for each namespace, the VMs, vCPUs, memory and provisioned storage allocated to it, so that the cost can be shared out to the team that owns it. It shows what is allocated now, not what was used. When unit rates are entered, it multiplies them out into an estimate for one month, which is not a bill. A user who may read only some namespaces sees the totals of those namespaces, and the cards say so. |
| [Capacity headroom](report-capacity.md) | Says how much room each node still has for new VMs, and how many VMs of three set sizes and one size you choose would fit on the nodes. It also gives the same count with the largest node taken away, after its VMs have been placed on the others (the N+1 figures). The room is arithmetic on cores and memory only; it does not check node selectors, affinity, devices or storage. A user who may read only some namespaces cannot see all the instances, so the load and the free room are not known. |
| [Node drain readiness](report-drain.md) | Says, for each node, what draining it would do to the VMs that run on it: which would be live-migrated, which would be shut down, and which would block the drain. It also checks that the other nodes have room for the VMs that would move, and gives each node a verdict. It is a check made from the cluster's objects; it does not drain anything. A user who may read only some namespaces cannot see all the instances, so the verdicts are not known. |
| [Backup coverage](report-backups.md) | Says, for each VM, whether a recent KubeVirt snapshot or a recent OADP/Velero backup that VirtLens can see covers it. Recent means at most 48 hours old when the inventory was taken. VirtLens does not read Veeam, Cohesity, Kasten, IBM Cloud Backup and Recovery or Regional DR here, so a VM with no recent backup VirtLens can see may still be protected by one of them. A user who may read only some namespaces cannot read Velero's backups, which are kept in the namespace OADP runs in, so the backup counts are not known. |
| [Network policy coverage](report-net-policies.md) | Says, for each network interface of each VM, whether a NetworkPolicy or a MultiNetworkPolicy that VirtLens can read selects it. A NetworkPolicy does not police a secondary network; only a MultiNetworkPolicy can, and only where it is switched on. VirtLens does not read admin network policies, EgressFirewall, or firewalls outside the cluster, so an interface with no policy VirtLens can see may still be restricted. |

## Reports: DR and backup status to Who can do what

| Report | What it is for |
| --- | --- |
| [DR and backup status](report-dr-status.md) | Gathers, for each VM, what VirtLens can read that covers it: Regional DR volume replication groups, Kasten policies and restore points, recent KubeVirt snapshots and recent OADP backups. A replication group that lists a VM's disk is not proof that the VM can be recovered, and the report never states a recovery point objective. IBM Cloud Backup and Recovery cannot be read from the cluster, so the report says only whether its components are present. A user who may read only some namespaces cannot read some of these objects, so the answer for those products is not known. |
| [Who can do what](report-access.md) | Says who may do what to VMs, from the role bindings and roles the cluster holds: view, change, delete, start, stop, migrate, open a console and more. It reads RBAC only. It does not look at admission, impersonation, other authorizers, SecurityContextConstraints, or the members of a group, so a subject with no row is not known to have no access. A user who may read only some namespaces sees the bindings of those namespaces, and the cards say the count could be higher. |

## Next steps

- [Run the VirtLens reports and read their cards](tutorial-reports.md)
- [Find a VirtLens table and read its columns and sources](reference-tables.md)
- [Understand a dash or "Not known" in a VirtLens table](not-known.md)
- [Find a VirtLens command and the flags it takes](reference-command-line.md)
