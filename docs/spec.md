# VirtLens — spec

Status: **approved by the owner, 19 November 2026.**
Plan: [`plan.md`](plan.md). Architecture: [`architecture.md`](architecture.md). Every table and column: [`data-model.md`](data-model.md). Tests: [`testing.md`](testing.md). Words: [`../CONTEXT.md`](../CONTEXT.md).

## Problem statement

A team that moved its virtual machines from VMware to OpenShift Virtualization loses RVTools: one place to list every VM, host, disk, network and snapshot, spot what is wrong, and hand a spreadsheet to someone else. The data is still in the cluster, but reading it means `oc`, YAML and scripts, spread over a dozen resource kinds and Prometheus.

OVTools (see `../research/2026-11-19-ovtools-analysis.md`) fills that gap, but its source is not public, its in-cluster install gives its service account the right to act as any user, it sends an update check to GitHub by default, and its screen and its export are built separately. We want our own tool with the same reach, built openly, safe to install on a customer's cluster, and with the extra reports a migrated estate needs.

## Solution

VirtLens is a single Go binary with an embedded web interface built with IBM's Carbon Design System. It reads an OpenShift Virtualization (or KubeVirt) cluster with **the signed-in user's own credentials** and shows:

- an inventory of VMs, nodes, disks, networks, snapshots, storage, quotas, templates and migrations, in tables a user can filter, sort, search, choose columns for and export;
- a dashboard and a per-VM view with live usage, availability and an activity history;
- health checks that say what is wrong, what it costs, and where to read about the fix;
- topology drawings of how VMs, nodes, storage and networks connect;
- reports a VMware administrator expects: an RVTools-compatible workbook, capacity headroom, node-drain readiness, right-sizing, backup coverage, licence counts and change since last time.

It never changes the cluster. One back end serves two front ends:

- **In the OpenShift console, for administrators**: a console plugin built with PatternFly (the console's own design system), adding VirtLens pages to the console and a VirtLens tab to each VM and node. Installed with a Helm chart, like our file pool and VPC network tools.
- **Standalone, for migration leads and consultants**: the Carbon web interface, run from a laptop against any cluster with no install, or in the cluster with its own address. Only this one covers several clusters at once and the RVTools file match.

The same back end also runs as a headless command that writes a report on a schedule.

## Users

- **Platform administrator** — runs the cluster, can read everything.
- **Application team member** — can read only their own namespaces.
- **Migration lead** — moving VMs from VMware with MTV, needs readiness and progress.
- **Manager or auditor** — gets the spreadsheet, never signs in.

## User stories

Inventory
1. As a platform administrator, I want every VM in one table with its status, vCPUs, memory, storage, node, IPs, OS and guest agent state, so that I can answer "what do we have" in seconds.
2. As a platform administrator, I want to filter by namespace, node, status, OS, guest agent, label and storage class, and search by name, IP or MAC, so that I can find a VM without knowing where it lives.
3. As any user, I want to choose which columns I see and have that remembered, so that wide tables stay readable.
4. As any user, I want sort, filter, search, page and visible columns to be in the URL, so that I can send a colleague the exact view I am looking at.
5. As a platform administrator, I want a nodes table with capacity, allocatable, VM count, CPU and memory overcommit, contention, taints, schedulability, kubelet and OS version and uptime, so that I can see each host as I saw ESXi hosts.
6. As a platform administrator, I want tables for disks, NICs, CPU, memory, guest file systems, snapshots, storage classes, PVCs, DataVolumes, golden images, templates and instance types, quotas and limit ranges, so that each RVTools tab has an equivalent.
7. As a platform administrator, I want network tables for NetworkAttachmentDefinitions, UserDefinedNetworks, ClusterUserDefinedNetworks and node network policies (NNCP) with their state per node, so that I can see what each VM is wired to.
8. As a migration lead, I want to see which VMs came in through MTV, from which plan and provider, and the state of every plan and migration, so that I know what is left.
9. As any user, I want to click a VM name anywhere and land on that VM, and click a node or storage class name and land on that, so that tables connect to each other.
10. As any user, I want a link from each object to the same object in the OpenShift console, so that I can act on what I found.

Per-VM view
11. As a platform administrator, I want a VM detail view with hardware, configuration, disks, NICs, snapshots, guest OS details, labels and annotations, so that one page answers every question about one VM.
12. As a platform administrator, I want dials for CPU, memory, storage, network, IOPS, storage latency and CPU ready, and 30-day availability, so that I can tell at a glance if a VM is healthy.
13. As a platform administrator, I want an activity table per VM — created, started (with time to running), stopped, restarted, migrated (with duration and how far a failed one got), snapshotted, reconfigured — and who did it when the cluster's audit log is available, so that I can answer "what happened to this VM".
14. As a platform administrator, I want activity the cluster did on its own (eviction during drain, restart after a crash) labelled as such, so that I do not chase a person who does not exist.
15. As a platform administrator, I want to browse VMs as a tree by namespace or by node, so that I can work the way I did in the vSphere inventory tree.

Health
16. As a platform administrator, I want health checks on VMs, nodes, storage, networks, snapshots and the virtualization operators, each with severity, the affected objects, the consequence and a link to the fix, so that I know what to do first.
17. As a platform administrator, I want health findings shown on the VM and node they concern, so that I see them without opening the Health tab.
18. As a platform administrator, I want to run the KubeVirt checkups (network latency, storage, DPDK where installed) from a report and see their last results, so that I can prove the platform works. *(Read-only rule: running a checkup creates objects; see decision D11.)*
19. As a platform administrator, I want firing alerts about virtualization from Alertmanager listed beside the health checks, so that the tool and the cluster's alerting agree.

Capacity and planning
20. As a platform administrator, I want headroom per node and per cluster — how many more VMs of a chosen size fit — with and without the largest node failed (N+1), so that I know when to add hardware.
21. As a platform administrator, I want a node-drain readiness report: for each node, which VMs would migrate, which would shut down, which would block the drain, and whether the rest of the cluster has room, so that maintenance does not surprise me.
22. As a platform administrator, I want right-sizing suggestions from 7 and 30 days of usage — over-sized, idle, powered off for over N days — so that I can reclaim capacity.
23. As a platform administrator, I want a licence view: physical cores and sockets per worker, Windows VMs per node, guest OS counts, so that I can work out OpenShift and Windows Server licensing.
24. As a manager, I want allocation per namespace (vCPU, memory, storage, VM count) with optional unit rates, so that I can show each team what it uses.

Protection
25. As a platform administrator, I want backup coverage per VM — the newest VM snapshot and the newest OADP/Velero backup that includes it — and the VMs with neither in the last N hours, so that I can find unprotected VMs.
26. As a platform administrator, I want orphaned PVCs, snapshot contents and DataVolumes, with whether deleting them frees space and how much, so that I can reclaim storage safely.

Topology
27. As a platform administrator, I want topology views (node → VMs, storage class → PVC → VM, namespace → VM, network → VMs, VM → everything it depends on), drawn so that a large cluster stays readable, with click to open the object, so that I can see relationships.

Export and reporting
28. As a manager, I want an XLSX workbook with a summary sheet and one sheet per table, and a CSV of any table as filtered, so that I can use the data in my own reports.
29. As a migration lead, I want an RVTools-compatible workbook (same sheet names and the column names those tools read), so that tools built for RVTools files accept our data.
30. As a platform administrator, I want a headless command that writes the workbook, so that a CronJob can produce a weekly report into a PVC or object storage.
31. As a platform administrator, I want to compare two saved reports and see VMs added, removed and changed, so that I can see drift between audits.
32. As a manager, I want a printable one-page summary, so that I can attach it to a status report.

Access and trust
33. As an application team member, I want to sign in with my OpenShift login and see only my namespaces, with a clear note on what I cannot see and which permission would show it, so that partial numbers are never mistaken for the whole cluster.
34. As a security reviewer, I want the in-cluster install to grant the tool nothing beyond what the login proxy needs, so that installing it adds no new way to escalate privilege.
35. As a security reviewer, I want the tool to make no outbound calls except to the cluster's API, monitoring and log store, so that it is safe in an air-gapped or regulated site.
36. As a platform administrator, I want the tool to show its own footprint — refresh interval, cache hit rate, API calls per minute, memory — so that I can trust it is light on the cluster.
37. As any user, I want the data to refresh on its own every 60 seconds without losing my place, and a Refresh button that waits for new data, so that what I see is current.
38. As any user, I want light and dark themes that follow my operating system, keyboard access and screen-reader labels, so that the tool is usable by everyone.
39. As an evaluator, I want a demo mode with realistic sample data and no cluster, so that I can see the tool before installing it.
40. As a platform administrator with several clusters, I want to add more than one cluster and see them side by side or together, so that one tool covers my estate.

Added after the similar-tools research (`../research/2026-11-19-similar-tools.md`)
41. As a migration lead, I want to load the RVTools file from the old vCenter and see each VMware VM matched to its OpenShift VM (by name, BIOS UUID or MAC), with CPU, memory, disk, NIC and IP differences, so that I can prove the move kept what it should. *(No tool found does this.)*
42. As a migration lead, I want the same RVTools file read as a readiness report — each VM's likely KubeVirt shape and its known blockers — so that I can plan waves before moving anything.
43. As a platform administrator, I want to write my own checks (naming, required labels, required guest agent) as simple expressions over table rows, so that site rules appear beside the built-in checks.
44. As a manager, I want the report as an offline HTML page, a PDF summary and JSON, so that people without Excel and scripts can both use it.
45. As a platform administrator, I want an export to name what it could not read on an Issues sheet, and every row to carry the cluster name, so that a partial or merged file never looks complete.
46. As a platform administrator, I want to choose which sections and which VMs (by namespace, label, node) go into an export, so that I can hand a team only their VMs.
47. As a platform administrator, I want saved views and search tokens with negation (`status:running node:worker-1 -ns:dev`), so that I can filter as fast as in vCenter search.
48. As a platform administrator, I want physical NICs and bridges per node (from NMState), CD-ROMs and passed-through devices per VM, so that the vNIC, vSwitch, vCD and vUSB tabs have equivalents.
49. As a platform administrator, I want a one-click diagnostics bundle for one VM or node (objects, events, conditions, launcher logs I can read), so that I can hand support what they ask for.
50. As a platform administrator, I want a read-only MCP server so an AI assistant can query the inventory ("which VMs have snapshots older than 30 days"), with my rights and nothing more.
51. As a platform administrator, I want an Ansible inventory export, so that my playbooks can target VMs by namespace, label and OS as they did with the vCenter inventory.
52. As a platform administrator, I want each finding linked to the KubeVirt alert runbook where one exists, so that the fix is one click away.

Added after the VMware tool map (`../research/2026-11-19-vmware-to-openshift-virt-tool-map.md`)
53. As a platform administrator, I want to see which VMs and networks have a network policy and which have none, including VMs on secondary networks where a NetworkPolicy does not apply, so that I know which VMs have no firewall.
54. As a platform administrator, I want warnings for certificates close to expiry — API server, ingress, kubelet, KubeVirt's own, and cert-manager certificates — so that an expiry does not take the platform down (RVTools warns about this).
55. As a security reviewer, I want a report of who can do what to VMs — which users, groups and service accounts can create, change, delete, migrate or open the console of VMs in each namespace — so that access can be reviewed as vCenter roles were.
56. As a platform administrator, I want disaster-recovery status per VM beyond OADP — Regional DR protection and last sync, Kasten policies and restore points, IBM Cloud Backup and Recovery where it leaves records in the cluster — so that the protection report is complete.
57. As a platform administrator, I want to know whether node failure handling is in place — Node Health Check and a remediation operator installed, healthy and covering the worker nodes — because without it a VM on a failed node is not restarted elsewhere (the vSphere HA question).

## Implementation decisions

Detail lives in `architecture.md` and `data-model.md`. The decisions that shape everything:

- **One Go binary** serves the API and the standalone web interface. The standalone interface is a React and TypeScript single-page app using `@carbon/react` (v11 components) and `@carbon/charts-react`, built with Vite and embedded with `go:embed`. Topology uses React Flow (`@xyflow/react`) with the ELK layout engine (`elkjs`).
- **The console plugin** is a separate OpenShift dynamic plugin (`@openshift-console/dynamic-plugin-sdk`, PatternFly 5/6 to match the console version) served by its own small nginx pod. It holds no logic: it calls the same back-end API through the console proxy declared in the `ConsolePlugin` resource with `authorization: UserToken`, so every call carries the signed-in person's own token. This is the pattern already proven in our file pool driver (PoolBench pages) and VPC network tool.
- **All logic lives in the back end.** Both front ends render what the API returns, including column definitions, so a table, check or report added once appears in both. Carbon is used only in the standalone interface; PatternFly only in the plugin.
- **The table registry is the single source of truth.** Each table is defined once in Go: its columns (key, label, type, unit, default visibility, filterable, RVTools name), how to build its rows from the snapshot, and its filters. The API, the generic Carbon table, CSV, XLSX and the RVTools workbook all read the registry. The UI has one generic table component, not one component per tab.
- **Snapshot model.** The collector reads everything a session may read into an immutable *inventory snapshot*. Tables, health checks, topology and exports are pure functions of a snapshot (plus a metrics sample). This makes them testable from fixture files with no cluster.
- **Credentials.** Every Kubernetes, Prometheus and Loki call is made with the user's own token. In-cluster, `ose-oauth-proxy` signs the user in and passes the token on (`--pass-access-token`). No impersonation. The service account holds only `system:auth-delegator`. The one exception to "the user's own token" is the scheduled export (story 30): no one is signed in, so it reads with its own service account, `virtlens-export`, which holds no right until the operator binds a read role to it (decision ledger, T26).
- **Caching.** A snapshot is refreshed in the background every 60 s while any session uses it, stale-while-revalidate, concurrent refreshes joined. Users who pass the *full-read check* (SelfSubjectAccessReview says they can list every resource the collector reads, in all namespaces) share one cluster snapshot, which keeps a 50-administrator cluster from making 50 times the API calls. Every other user gets a snapshot of their own, built only from their own reads. A limited user never reads a shared snapshot.
- **Metrics.** Thanos querier port 9091 when the user can read cluster metrics, otherwise port 9092 per namespace. Queries are fixed PromQL templates in one file (listed in `data-model.md`), never built from user text.
- **Activity from the audit log** is optional: used when a LokiStack holds audit logs and the user can read them; otherwise the activity table falls back to what the cluster objects record and says why names are missing.
- **Persistence.** None by default. Report history (story 31) is a set of exported workbooks; the comparison reads two files. In-cluster scheduled reports write to a PVC or S3-compatible bucket the operator names.
- **Multi-cluster** (story 40, T33): the server holds one session per cluster per user and one snapshot cache per cluster; a switcher picks the cluster, and the tables, their CSV and the workbook can show every cluster signed in to with a Cluster column. See `architecture.md`, Several clusters. Red Hat ACM integration is out of scope for v1.
- **Packaging.** Two container images (back end; console plugin), UBI 9 minimal, multi-arch (amd64, arm64). **One Helm chart** installs the back end, and optionally the console plugin and the standalone interface's route with `ose-oauth-proxy`. Plain Kubernetes manifests for clusters without the console. Binaries for macOS, Linux, Windows. Signed with cosign; SBOM attached.

## Testing decisions

See `testing.md`. In short: test behaviour at the highest seam — **snapshot in, table rows / health findings / workbook out** — using fixture bundles captured from real clusters and sanitised. HTTP handlers are tested through the API with a fake cluster. The UI is tested with Vitest and Testing Library against the API contract, and end to end with Playwright against demo mode, including an accessibility scan. A proving run on the lab cluster `example-cluster` closes each milestone.

## Security and failure modes

- **Trust boundaries.** Browser → VirtLens (session cookie, CSRF token on every state-changing request; there are almost none). VirtLens → API server, Thanos, Loki (user's token, TLS verified against the cluster CA). Pasted kubeconfigs are parsed in memory only; exec-plugin and auth-provider entries are **refused**, because they run programs on the server, and so are file paths on the server `insecure-skip-tls-verify`, `proxy-url` and `tls-server-name`.
- **Abuse cases.** (1) A limited user tries to read another namespace by editing a URL or filter — every read uses their own token, so the API refuses; the snapshot shared between users with the same rights cannot leak. (2) A user injects PromQL through a filter — queries are templates with label values escaped and validated as Kubernetes names. (3) Stored XSS through a VM name, label or annotation — React escapes; CSV/XLSX cells starting `= + - @` are prefixed to stop formula injection. (4) A token is stolen from the server — tokens live in memory only, sessions expire after 1 hour idle and 8 hours absolute, logout drops them (the session's references; the language cannot promise the bytes are gone). (5) Denial of service by many sessions — snapshot sharing, per-session rate limit, and a cap on concurrent refreshes.
- **Failure modes.** API slow: show the last snapshot with its age and a warning; refresh times out at 60 s. Thanos down or empty: metric columns show "–" with the reason, three-state indicator (connected / no data / unreachable), never zero. Loki down: activity falls back to object data and says so; a failed Loki query is not retried for 5 minutes. KubeVirt not installed: a banner says so and VM tabs are empty with that reason.
- **Secrets.** User tokens and kubeconfigs: memory only, never logged, never in a cookie of VirtLens's own (its cookie holds a random session ID); behind the sign-in proxy the proxy keeps each person's token inside its own session cookie (`PRIVACY.md` says which way of signing in keeps what), never in an export. The proxy cookie secret is generated at install time, not committed.
- **Assumptions.** Where a check could flag every VM because a cluster-wide default could not be read, it stays silent and the banner says it could not check (OVTools hit this).

## Out of scope

- Any action on the cluster: start, stop, migrate, delete, edit. Links to the console instead. (Exception D11.)
- In the console plugin: topology (the console has its own), multi-cluster, the RVTools file match, workbook comparison. These stay standalone-only.
- Storing history in a database.
- Cost in real currency from IBM Cloud billing (rates are entered by the user).
- Red Hat ACM fleet views, Hosted Control Plane management.

## Feature parity with OVTools

Every OVTools capability listed in the analysis note is in scope. Each ticket names the OVTools features it covers; `plan.md` holds the matrix.

## Features OVTools does not have

Stories 4, 7, 8, 18 (checkups), 19, 20, 21, 22, 23, 24, 25, 29, 30, 31, 32, 34, 35, 40, 41–57, plus: guest file systems (RVTools vPartition) from the guest agent; golden images and DataImportCrons; VM dependency view from the cluster's own `objectgraph`; instance type and preference inventory; storage migration plans; IP address conflicts as well as MAC conflicts; global search (Ctrl-K) across every object; printable summary. The full list of ideas from other tools, and which were left out, is in `../research/2026-11-19-similar-tools.md` section 3 and decision D20.

## Decisions I made for you

- **D1. Name: VirtLens.** Short, not tied to "OV" or RVTools trademarks. Rename is cheap now.
- **D2. Read-only.** The tool never changes the cluster; it links to the console to act. Safer to install, simpler to approve.
- **D3. User's own token, no impersonation.** The service account cannot act as anyone. The scheduled export is read as the export's own account, never as a user (see T26 in the ledger). Cost: a user who signs in sees only what they could see with `oc`.
- **D4. Two front ends on one back end.** Standalone: React + Carbon, embedded in the Go binary. In the console: a PatternFly plugin that calls the same API through the console proxy with the user's token. Carbon is never used inside the console, because a plugin must look like the console.
- **D5. One column registry feeds screen, API, CSV and XLSX.** They cannot disagree.
- **D6. Only users who can read everything share a snapshot;** everyone else has their own. Lighter on the API without any chance of leaking.
- **D7. No database.** History is saved workbooks. Keeps install to one pod.
- **D8. No call home.** The update check is off unless turned on.
- **D9. Audit-log activity is optional.** Works without LokiStack, better with it.
- **D10. Multi-cluster after single-cluster is proven.** Milestone M6, not v1.
- **D11. Checkups are the one exception to read-only**: running one creates a checkup Job in a namespace the user chooses, using the user's rights, behind an explicit button. Off unless enabled with a flag. If you want strict read-only, we drop story 18. *(Built by T32: the three routes exist only with the flag, with the caller's own token, and VirtLens never makes a service account, role or binding; see the decision ledger.)*
- **D12. Targets: OpenShift 4.18+ with OpenShift Virtualization; plain Kubernetes with KubeVirt 1.4+ works with reduced features.** Tested first on ROVS (`example-cluster`, 4.21).
- **D13. Licence: Apache-2.0.** Same as most of the Kubernetes ecosystem.
- **D14. CPU ready thresholds: 5 % warning, 10 % critical per vCPU**, the common VMware guidance (to be cited in the ticket).
- **D15. Availability = share of 5-minute samples in the window where the VM had a running VMI**, from Prometheus; "not known" when retention is shorter than the window.
- **D16. User-written checks use CEL expressions** over a table's row (the language Kubernetes itself uses for validation), loaded from a ConfigMap or file. Not Rego: CEL is smaller, sandboxed and already in client-go's world.
- **D17. The RVTools import is read in the browser session only**, never stored, and matched to live VMs by BIOS UUID first (MTV keeps it), then MAC, then name. *Amended by T35: MTV keeps the BIOS UUID in `domain.firmware.serial`, not in `firmware.uuid`, so both fields are read; "the browser session" is the server-side session, which holds the parsed rows in memory only. See `docs/migration-check.md`.*
- **D18. The MCP server is a separate subcommand** (`virtlens mcp`), read-only tools only, using the caller's kubeconfig or token. No write tool will ever be added. *Amended by T41: also streamable HTTP, as `POST /mcp` on `serve` (not offered with `--login`); stdio reads as the person who started it, from a kubeconfig or from `VIRTLENS_API_URL` and `VIRTLENS_TOKEN`. See `docs/mcp.md`.*
- **D19. Diagnostics bundle contains no Secrets, no ConfigMap data, no cloud-init or sysprep**, the same sanitising rules as fixtures but without renaming.
- **D21. The plugin is thin and comes after parity.** It is built once the back end's tables, health and reports exist (milestone M8), so the back end is designed for both front ends from the start but only the standalone interface is built first. The plugin has: a VirtLens section (tables, health, reports, exports), a VirtLens tab on the console's VM and node pages, and a findings card (in 4.21 on a VirtLens tab of the console's Home overview, not on the Virtualization overview, which takes no third-party card). Cost: about four extra tickets.
- **D22. The back end accepts the user's token in two ways**: a session cookie (standalone) and an `Authorization: Bearer` header (console proxy). A bearer token is only ever used as the caller's own credential, never stored.
- **D23. Certificate expiry is read from metrics and certificate objects, never from Secrets.** Reading Secrets would give the tool access to private keys. Where a certificate's expiry is only in a Secret, the check says it cannot tell.
- **D24. The access report uses only what the person viewing it may read** (role bindings in their namespaces; cluster bindings if they may list them). It explains rights; it never tests them by acting.
- **D25. DR products are detected by the objects they leave in the cluster.** A product that keeps its state only outside the cluster (for example in IBM Cloud) shows as "not visible from the cluster", not as unprotected.
- **D20. Not included from the research:** compliance mappings (CIS/STIG) — needs a cited source per rule, later; time-boxed capture (Prometheus already keeps history); network diagram as a file (topology screen is enough for v1). Say if you want any of them.
- **D26. A node and a storage class each have a page** (`/nodes/<name>`, `/storageClasses/<name>`): the object's row, the objects that name it and the findings about it. A name anywhere opens it, as a VM name opens the VM. This replaces the earlier ruling that the name opens a filtered table (decision ledger, #233).
