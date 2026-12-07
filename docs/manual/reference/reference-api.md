# Find a VirtLens API route and what it returns

Each route of the VirtLens API is listed with what it does and whether it needs a signed-in user, read from the API contract.

![Call a VirtLens API route and read its answer: a diagram of API client, Request with a token, API server, API route, Answer limited to your rights, drawn inside Your client, VirtLens, OpenShift cluster.](images/reference-api.drawio.svg)

[Download the diagram](images/reference-api.drawio.svg) to open and edit it in draw.io.

Bold labels show what an API page describes. Grey frames show the surrounding context.

1. A signed-in client sends a token.
2. A route does one thing.
3. The answer holds only what the token may read.

This page is made from VirtLens's own registries, so it always matches the version that you run.

## Terms used in this page

- **Route**: one operation of the API: an HTTP method and a path under `/api/v1`.
- **API contract**: the file `api/openapi.yaml`, which lists every route. The tests check every answer against it.
- **Signed-in user**: a person who signed in to VirtLens. A route that needs one answers 401 to a request with no sign-in.

VirtLens serves a JSON API under `/api/v1`. The web interface and the console plugin use it, and so can a script. No route changes an object in the cluster, except the three checkup routes, which exist only on a server started with `--enable-checkups`. Some routes take a request body for another reason: signing in, uploading a file to the migration check or the workbook comparison, or sending one message to the MCP server.

The table of routes is made from the API contract, the file `api/openapi.yaml`, which the tests check every answer against. A route whose sign-in is "signed-in user" answers 401 to a request with no sign-in. A route's answer is always limited to what that user's own token may read on the cluster: a table lists the rights it needs on its [table page](reference-tables.md).

## Routes: POST /api/v1/checkups/delete to GET /api/v1/topology/{view}

| Route | What it does | Sign-in |
| --- | --- | --- |
| `POST /api/v1/checkups/delete` | Delete a run VirtLens started | signed-in user. |
| `POST /api/v1/checkups/preflight` | Check a checkup before it runs, and get the confirmation that lets it run | signed-in user. |
| `POST /api/v1/checkups/run` | Run a checkup, with the caller's own token, after the caller confirmed it | signed-in user. |
| `GET /api/v1/clusters/health` | The health findings of every cluster the caller is signed in to, side by side | signed-in user. |
| `GET /api/v1/clusters/reports/{id}` | One report of every cluster the caller is signed in to, side by side | signed-in user. |
| `GET /api/v1/dashboard` | The cards and chart series of the dashboard, computed from the caller's own snapshot | signed-in user. |
| `GET /api/v1/export` | A chosen set of tables and virtual machines as one HTML, JSON, Ansible or PDF file | signed-in user. |
| `GET /api/v1/export.xlsx` | Every table the caller may read as one XLSX workbook | signed-in user. |
| `GET /api/v1/health` | The health findings the caller may see, worst first, with counts and what could not be checked | signed-in user. |
| `GET /api/v1/help` | The manual page of every page of the web interface and the console plugin | none. |
| `GET /api/v1/login` | Start a sign-in. Gives the login page its CSRF token | none. |
| `POST /api/v1/login` | Sign in with an API address and token, or with a pasted kubeconfig | none. |
| `POST /api/v1/login/contexts` | List the contexts of a pasted kubeconfig, marking any that VirtLens refuses | none. |
| `POST /api/v1/logout` | Sign out and drop the user's token from memory | none. |
| `GET /api/v1/migration-check` | The RVTools file this session uploaded, matched to the VMs on the cluster now | signed-in user. |
| `POST /api/v1/migration-check` | Upload an RVTools workbook (.xlsx) to match against the cluster | signed-in user. |
| `POST /api/v1/migration-check/clear` | Forget the uploaded file | signed-in user. |
| `GET /api/v1/nodes/{name}/diagnostics` | A diagnostics bundle (`tar.gz`) for one node | signed-in user. |
| `GET /api/v1/nodes/{name}/findings` | The health findings that concern one node | signed-in user. |
| `POST /api/v1/refresh` | Read the cluster again now, or join a read already running, and answer when the new data is ready | signed-in user. |
| `GET /api/v1/reports` | Every report there is, in the order to show them | signed-in user. |
| `GET /api/v1/reports/{id}` | The summary of a report, shown with its report table, computed from the caller's own snapshot | signed-in user. |
| `GET /api/v1/search` | Search every table's name, address, MAC, node, namespace and label columns | signed-in user. |
| `GET /api/v1/session` | Who is signed in and which cluster they are looking at | signed-in user. |
| `GET /api/v1/status` | How fresh the user's data is, what it covers, what could not be read, and what VirtLens costs | signed-in user. |
| `GET /api/v1/storageclasses/{name}/findings` | The health findings that concern one storage class | signed-in user. |
| `GET /api/v1/tables` | Every table in the table registry, with its columns | signed-in user. |
| `GET /api/v1/tables/{id}` | One page of a table's rows, with the counts and facets a view needs | signed-in user. |
| `GET /api/v1/tables/{id}.csv` | The same rows as CSV, every page, for the same search, filters and sort | signed-in user. |
| `GET /api/v1/topology/{view}` | One topology view, grouped so that it never holds more than 300 nodes | signed-in user. |

## Routes: GET /api/v1/views/check to GET /readyz

| Route | What it does | Sign-in |
| --- | --- | --- |
| `GET /api/v1/views/check` | Whether a saved view or a shared address still fits the tables of this version | signed-in user. |
| `GET /api/v1/vms/{ns}/{name}` | One VM for the side drawer, with every column of its row, its disks, its NICs and notes | signed-in user. |
| `GET /api/v1/vms/{ns}/{name}/activity` | What happened to one VM, newest first | signed-in user. |
| `GET /api/v1/vms/{ns}/{name}/diagnostics` | A diagnostics bundle (`tar.gz`) for one VM | signed-in user. |
| `GET /api/v1/vms/{ns}/{name}/findings` | The health findings that concern one VM, and those of its node | signed-in user. |
| `GET /api/v1/vms/{ns}/{name}/guest` | What the VM's guest agent reports about file systems, logged-in users and the operating system | signed-in user. |
| `GET /api/v1/vms/{ns}/{name}/metrics` | The dials and short series of one VM's page, and its availability | signed-in user. |
| `GET /api/v1/workbook-diff` | The value to send in X-CSRF-Token with a workbook comparison | signed-in user. |
| `POST /api/v1/workbook-diff` | Compare two VirtLens workbooks (.xlsx) and list the VMs added, removed and changed | signed-in user. |
| `GET /healthz` | Liveness probe | none. |
| `POST /mcp` | The read-only MCP server (streamable HTTP), one JSON-RPC message per request | signed-in user. |
| `GET /readyz` | Readiness probe | none. |

## POST /api/v1/checkups/delete

- **What it does:** Delete a run VirtLens started.
- **Sign-in:** needs a signed-in user. What it returns is limited to what that user's own token may read on the cluster.

Exists only when the server was started with --enable-checkups. Deletes the ConfigMap and the Job of one run, and only objects that carry the managed-by label and the run id, each with its uid as a precondition. A run that is still going is refused (409). A checkup VirtLens did not start cannot be deleted here.

## POST /api/v1/checkups/preflight

- **What it does:** Check a checkup before it runs, and get the confirmation that lets it run.
- **Sign-in:** needs a signed-in user. What it returns is limited to what that user's own token may read on the cluster.

Exists only when the server was started with --enable-checkups (spec D11); otherwise nothing answers here. Creates nothing. The body is a CheckupRequest and no other field is accepted. It is checked against the namespaces, nodes, storage classes and network attachment definitions the caller can read. The answer says what a run would make, the image it would run, whether the service account, roles and role bindings are in the namespace (with the YAML to apply when they are not: VirtLens never makes them), and a confirmation that belongs to this caller and this request, lasts five minutes and works once.

## POST /api/v1/checkups/run

- **What it does:** Run a checkup, with the caller's own token, after the caller confirmed it.
- **Sign-in:** needs a signed-in user. What it returns is limited to what that user's own token may read on the cluster.

Exists only when the server was started with --enable-checkups. The only route that creates anything in a cluster. Makes one ConfigMap and one Job in the namespace, labelled `app.kubernetes.io/managed-by`=virtlens-checkup and with a run id. The body is a CheckupRequest plus confirmNamespace (the namespace typed again, exactly) and confirmToken (from the preflight of the same request). Nothing is made when any check fails.

## GET /api/v1/clusters/health

- **What it does:** The health findings of every cluster the caller is signed in to, side by side.
- **Sign-in:** needs a signed-in user. What it returns is limited to what that user's own token may read on the cluster.

Only on a server of several clusters. Each cluster's findings are computed from the caller's own session on that cluster, so they are the findings about objects the caller may read there, and they are listed under the cluster's name, never merged into one list. A cluster the caller is not signed in to, or that did not answer in time, or could not be reached, has a state and a reason and health null: it is not an empty list and not a healthy cluster. counts and findings add up only the clusters that answered, and are null when none did; covers says in a sentence how many clusters that is of how many and names each one left out. A cluster is read with the caller's token for that cluster only. The filters severity, kind and ns are those of /api/v1/health and apply to each cluster. 401 when the caller is signed in to no cluster; 400 when a cluster is named. For the findings as rows with a Cluster column, and their CSV and workbook, read /api/v1/tables/findings with cluster=all.

## GET /api/v1/clusters/reports/{id}

- **What it does:** One report of every cluster the caller is signed in to, side by side.
- **Sign-in:** needs a signed-in user. What it returns is limited to what that user's own token may read on the cluster.

Only on a server of several clusters. Each cluster's report is built from the caller's own session on that cluster, with the same showback rates (X-VirtLens-Rates), and listed under the cluster's name. A cluster that did not answer has a state, a reason and report null. There is no sum across clusters: the cards of a report are not all counts (a largest, a share, a time), so adding them would make numbers that mean nothing. covers says how many clusters answered and names each one left out. The report's rows are its table, read through /api/v1/tables/{id} with cluster=all. 401 when the caller is signed in to no cluster; 400 when a cluster is named.

## GET /api/v1/dashboard

- **What it does:** The cards and chart series of the dashboard, computed from the caller's own snapshot.
- **Sign-in:** needs a signed-in user. What it returns is limited to what that user's own token may read on the cluster.

Every number is a count of rows of a table, and every card and bar carries the address of that table with the filter that selects those rows. A figure that is not known has a null value (a card) or state "unknown" and no points (a chart), with the reason; it is never 0.

## GET /api/v1/export

- **What it does:** A chosen set of tables and virtual machines as one HTML, JSON, Ansible or PDF file.
- **Sign-in:** needs a signed-in user. What it returns is limited to what that user's own token may read on the cluster.

Built from the caller's own snapshot, so a limited user exports only what they can read. Every format holds the same rows for the same selection. section picks tables (every table when absent) and namespace, node and label pick virtual machines (every VM when absent): a VM is chosen when its namespace is one of those named, its node one of those named, and it has every label named. A table that has a VM column and a namespace column keeps only the rows of the chosen VMs; the others are not narrowed. Each parameter may be repeated or hold comma-separated values, at most 100 values each. Every format carries an Issues section that names what could not be read, and the cluster name and UID on every row. A value that is not known is null in JSON, a dash with the words "not known" in HTML, and never 0. html is one file with no script, image or link to anywhere else. json holds one entry per table, with rows and rowCount null for a table that could not be read, and notKnown naming why a column has unknown cells. ansible is a YAML inventory of the chosen VMs grouped by namespace, label and OS, with only the VM's own facts as variables, never a credential, user name or annotation; a VM with no address has no `ansible_host` and is in the group `virtlens_address_not_known`. pdf is a one-page summary. The file is named virtlens-CLUSTER-YYYYMMDD-HHMM with .html, .json, -`inventory.yml` or -`summary.pdf` (UTC). A file larger than the server's limit (64 MiB by default) is a 413, never a cut file. At most two exports are built at once; another is a 429 with Retry-After. A selection that matches no VM says so (a note, vmsMatched 0), and a table the selection does not narrow says it is the whole cluster (wholeCluster).

## GET /api/v1/export.xlsx

- **What it does:** Every table the caller may read as one XLSX workbook.
- **Sign-in:** needs a signed-in user. What it returns is limited to what that user's own token may read on the cluster.

Sheets in order: Summary, Cluster, one per table in the table registry's order, and Issues, which lists what could not be read (refused reads, kinds the cluster does not serve, tables shown in part). Every table sheet holds every column, the ones shown by default first, and ends with Cluster and Cluster UID on each row. Numbers are numbers; bytes stay bytes, as in the CSV; times are Excel dates in UTC; a value that is not known is an empty cell, never 0. A text cell that starts with = + - @, a tab or a carriage return is prefixed with an apostrophe. The file is named `virtlens-CLUSTER-YYYYMMDD-HHMM.xlsx` (UTC). A session that has ended answers a JSON 401, never a file. It is built whole in memory, takes a place from the same set as /export (at most two at once, otherwise a 429 with Retry-After) and is refused with a 413 when larger than the export cap (64 MiB by default), never cut.

## GET /api/v1/health

- **What it does:** The health findings the caller may see, worst first, with counts and what could not be checked.
- **Sign-in:** needs a signed-in user. What it returns is limited to what that user's own token may read on the cluster.

Findings are computed from the caller's own snapshot, so a limited user gets only findings about objects they can read, and a finding about a set of VMs (Windows without Hyper-V enlightenments) counts only their VMs. An empty list is not "healthy" unless notices is empty too: each notice says a check could not tell, and why. severity, kind and ns may repeat; a finding passes a filter when it matches any value given for it. ns matches the namespace of the finding's object or of any object it relates to.

## GET /api/v1/help

- **What it does:** The manual page of every page of the web interface and the console plugin.
- **Sign-in:** none.

Where each Help link goes. Each entry is the address of a manual page, relative to this program's own address (a client reaching the program through a proxy puts the proxy's prefix before it), and the page's title. A page the manual does not explain yet is given the manual's contents, so that no link goes nowhere. It holds no cluster data, is the same for everyone and needs no sign-in: the sign-in page has a Help link. It answers 404 when the program carries no manual.

## GET /api/v1/login

- **What it does:** Start a sign-in. Gives the login page its CSRF token.
- **Sign-in:** none.

Only when VirtLens asks people to sign in (--login); in demo and single-user mode this is 404. The token is also set in an HttpOnly cookie, and POST login must send the same value in X-CSRF-Token.

## POST /api/v1/login

- **What it does:** Sign in with an API address and token, or with a pasted kubeconfig.
- **Sign-in:** none.

Give apiUrl and token (and caCertificate when the cluster's certificate is not signed by a public authority), or kubeconfig and context. The cluster tells VirtLens who the user is (SelfSubjectReview); every later call to the cluster uses the user's own token. A kubeconfig with an exec or auth-provider plugin, a file path on the server, or insecure-skip-tls-verify is refused with a plain message. The token is never returned or logged.

## POST /api/v1/login/contexts

- **What it does:** List the contexts of a pasted kubeconfig, marking any that VirtLens refuses.
- **Sign-in:** none.

Parsed in memory and not stored. Nothing is sent to any cluster.

## POST /api/v1/logout

- **What it does:** Sign out and drop the user's token from memory.
- **Sign-in:** none.

On a server of several clusters, cluster=\<name\> signs out of that cluster only and needs that cluster's CSRF token; cluster=all signs out of every cluster this browser is signed in to.

## GET /api/v1/migration-check

- **What it does:** The RVTools file this session uploaded, matched to the VMs on the cluster now.
- **Sign-in:** needs a signed-in user. What it returns is limited to what that user's own token may read on the cluster.

loaded is false until a file is uploaded. The matching is done again on every read, against the snapshot the caller may read, so a limited user is matched only against their own namespaces. csrfToken is the value to send in X-CSRF-Token on the two POST routes; in demo mode, which has no session, it is a value for the whole process. The report is made once for the file and the snapshot, and each of its lists is sent one page at a time; the summary counts the whole.

## POST /api/v1/migration-check

- **What it does:** Upload an RVTools workbook (.xlsx) to match against the cluster.
- **Sign-in:** needs a signed-in user. What it returns is limited to what that user's own token may read on the cluster.

Multipart form with the workbook in a part named file, at most 50 MB. The file is read in memory, never written to disk, and only the parsed rows are kept, on the session, until it ends, the file is cleared or another is uploaded. Needs X-CSRF-Token.

## POST /api/v1/migration-check/clear

- **What it does:** Forget the uploaded file.
- **Sign-in:** needs a signed-in user. What it returns is limited to what that user's own token may read on the cluster.

## GET /api/v1/nodes/{name}/diagnostics

- **What it does:** A diagnostics bundle (`tar.gz`) for one node.
- **Sign-in:** needs a signed-in user. What it returns is limited to what that user's own token may read on the cluster.

The node (without its list of cached images), the virt-handler pods and every pod on it, the instances running on it, the live migrations that name it, its conditions, the events the node raised or that are about a launcher pod on it, the health findings about it, and the last 1 000 lines of the virt-handler log when the caller's own token may read it. The events part is always partial: VirtLens reads only events about VMs, instances, migrations, data volumes, claims and launcher pods, so events about the node itself are not known. The rules of the VM bundle apply: the caller's own snapshot and token, no secrets, a manifest that lists every part that is missing and why, clean names and capped sizes. A node the caller may not list answers 404 exactly as a node that does not exist does.

## GET /api/v1/nodes/{name}/findings

- **What it does:** The health findings that concern one node.
- **Sign-in:** needs a signed-in user. What it returns is limited to what that user's own token may read on the cluster.

The findings the nodes table counts for this node: those about the node and those that list it among their related objects (for example VM006, which is about a VM and names the node it has more vCPUs than). Findings are in the Health view's order and form. The list is always present, and an empty one means the checks that could run found nothing, not that all could run: notices say what could not be checked. A node the caller cannot list answers 404, exactly as a node that does not exist does, and the answer names nothing.

## POST /api/v1/refresh

- **What it does:** Read the cluster again now, or join a read already running, and answer when the new data is ready.
- **Sign-in:** needs a signed-in user. What it returns is limited to what that user's own token may read on the cluster.

A new state-changing route, protected like logout: the session's csrfToken goes in X-CSRF-Token. Only on a server that reads a cluster; demo mode answers 405. A session may press it a few times a minute (--refresh-rate). A failed read leaves the last data in place.

## GET /api/v1/reports

- **What it does:** Every report there is, in the order to show them.
- **Sign-in:** needs a signed-in user. What it returns is limited to what that user's own token may read on the cluster.

The ids and titles of the reports that /api/v1/reports/{id} answers. A client that cannot name the reports (the console plugin) reads this to offer each one. It holds no cluster data, so it is the same for every signed-in user and does not wait for the inventory. A report's rows are the table with the same id.

## GET /api/v1/reports/{id}

- **What it does:** The summary of a report, shown with its report table, computed from the caller's own snapshot.
- **Sign-in:** needs a signed-in user. What it returns is limited to what that user's own token may read on the cluster.

The report's rows are its table, read through /api/v1/tables/{id} (the ids rightsize, licence, showback, capacity, drain, backups, netPolicies, drStatus and access), so filters, CSV and the workbook work on them. The drain report also names a second table, drainVMs, in related. The backups report counts a VM nothing was found for as having no recent backup VirtLens can see, never as not backed up, and its notes name the tools VirtLens reads and does not read. The netPolicies report counts a VM interface no policy was found for as having no policy VirtLens can see, never as unprotected or open, says that a NetworkPolicy does not police a secondary network, and names the policy kinds VirtLens reads and does not read; an interface whose policies could not be read is counted as not known. The drStatus report does the same for Regional DR, Kasten and IBM Cloud Backup and Recovery: a VM nothing was found for reads no DR or backup VirtLens can see, a kind the cluster does not serve is not installed, one that could not be read is not known, and a replication object is never presented as proof that a VM can be recovered. The access report says which subjects (users, groups and service accounts) the role bindings and roles the caller may read give which rights over VMs; a role or binding the caller may not read makes the rights, and any count resting on them, not known (null with a reason), never none, and its note names what the answer does not look at. A limited user's report covers only their namespaces and says so in scope. A usage figure over days is read in the background: until it arrives the report says it is being read. Showback rates are given in the X-VirtLens-Rates header; amounts are an estimate, not a bill.

## GET /api/v1/search

- **What it does:** Search every table's name, address, MAC, node, namespace and label columns.
- **Sign-in:** needs a signed-in user. What it returns is limited to what that user's own token may read on the cluster.

The columns searched are the ones the table registry flags searchable. A name or label matches anywhere in the value, case-insensitively; an IP address from its start (or as the same address written another way, such as IPv6 in expanded form); a MAC address by its hex digits whatever separates them, from four digits. Results are grouped by table, best match first, at most 5 per table and 40 in all; `total` counts every hit found and `truncated` says some were left out. Each hit's `href` is the table filtered to the rows that share it, written with the filter escape rule; `vm` ("namespace/name") is set when the hit is about one VM. Only what the caller may read is searched. A session may search 120 times a minute. The answer does not repeat the query.

## GET /api/v1/session

- **What it does:** Who is signed in and which cluster they are looking at.
- **Sign-in:** needs a signed-in user. What it returns is limited to what that user's own token may read on the cluster.

A server of several clusters always answers 200 with every cluster listed (multiCluster true), whether or not anyone is signed in to any, so the sign-in page can offer them. Demo mode answers without sign-in. Otherwise a live session is needed: 401 means the person is not signed in or the session has ended, and the front end shows the login page.

## GET /api/v1/status

- **What it does:** How fresh the user's data is, what it covers, what could not be read, and what VirtLens costs.
- **Sign-in:** needs a signed-in user. What it returns is limited to what that user's own token may read on the cluster.

About the snapshot this user reads: the one shared with other full-read users, or their own. refusals lists every read the cluster refused them, each with the narrowest role that would allow it, and missing the kinds the cluster does not serve. Both feed the banners. A limited user's answer holds only their own namespaces. footprint counts the whole server's work, not one user's.

## GET /api/v1/storageclasses/{name}/findings

- **What it does:** The health findings that concern one storage class.
- **Sign-in:** needs a signed-in user. What it returns is limited to what that user's own token may read on the cluster.

The findings about this class and those that list it among their related objects (for example ST008 for a Ceph pool shared by several classes). Findings are in the Health view's order and form. The list is always present, and an empty one means the checks that could run found nothing, not that all could run: notices say what could not be checked. A class the caller cannot list answers 404, exactly as a class that does not exist does, and the answer names nothing.

## GET /api/v1/tables

- **What it does:** Every table in the table registry, with its columns.
- **Sign-in:** needs a signed-in user. What it returns is limited to what that user's own token may read on the cluster.

## GET /api/v1/tables/{id}

- **What it does:** One page of a table's rows, with the counts and facets a view needs.
- **Sign-in:** needs a signed-in user. What it returns is limited to what that user's own token may read on the cluster.

A request is refused with 400 when its query string is longer than 8 KiB, has more than 20 filters, has a filter value over 256 characters, lists a column twice in columns (the CSV), or has a search text over 512 characters or with more than 20 parts. At most 50 filters and 100 columns are examined.

## GET /api/v1/tables/{id}.csv

- **What it does:** The same rows as CSV, every page, for the same search, filters and sort.
- **Sign-in:** needs a signed-in user. What it returns is limited to what that user's own token may read on the cluster.

A text cell that starts with = + - @, a tab or a carriage return is prefixed with an apostrophe so a spreadsheet does not read it as a formula. A value that is not known is an empty field, never 0. Bytes are written as bytes. Every row ends with two more columns, Cluster and Cluster UID, so files from several clusters stay separable. With cluster=all the rows of every cluster the caller is signed in to are in one file, and the header X-Clusters-Missing lists the clusters that are not in it as name:state pairs.

## GET /api/v1/topology/{view}

- **What it does:** One topology view, grouped so that it never holds more than 300 nodes.
- **Sign-in:** needs a signed-in user. What it returns is limited to what that user's own token may read on the cluster.

The graph of one view, built from the rows of the caller's own snapshot, so a limited user's graph holds only what their rights let a table show. Views are overview (namespaces, nodes, storage classes and networks, with a line from a namespace to what its VMs and claims use), node (nodes and the VMs on them), storage (storage classes, their claims and the VMs that use them), namespace (namespaces and their VMs, grouped by status), network (networks and their VMs) and vm (what one VM depends on; focus is required and is namespace/name). focus names one hub of the view (a node, storage class, namespace or network). group opens one group inside a focus: the namespace under a node, storage class or network, the status under a namespace; it needs a focus. No view returns more than 300 nodes: when a view has more, the objects under a hub become one node per group, and what still does not fit becomes one "more" node that says how many it stands for and links to the table that lists them. An object the caller cannot read, or that does not exist, answers 404. A view whose table cannot be read answers 200 with state refused or `not_installed`, no nodes and the reason, so it is never mistaken for an empty cluster.

## GET /api/v1/views/check

- **What it does:** Whether a saved view or a shared address still fits the tables of this version.
- **Sign-in:** needs a signed-in user. What it returns is limited to what that user's own token may read on the cluster.

Takes the parts of a view as the table endpoint does (q, filter, sort, columns, pageSize; a page is ignored) and the table's id, and lists every problem: an unknown table, column, operator, sort direction or search key, a value or search text that is too long, more than 20 filters, a column listed twice, a page size outside 1 to 500. It reads the table definitions only, never the cluster, so its answer does not depend on what the caller may read. A query string over 8 KiB is a 400. At most 50 filters and 100 columns are examined and at most 50 problems are listed, the last saying how many more there were. A problem never leaves a part out silently: the page that applies a view shows the problems instead of applying it.

## GET /api/v1/vms/{ns}/{name}

- **What it does:** One VM for the side drawer, with every column of its row, its disks, its NICs and notes.
- **Sign-in:** needs a signed-in user. What it returns is limited to what that user's own token may read on the cluster.

A VM the caller may not read answers 404, exactly as a VM that does not exist does, and the answer names nothing.

## GET /api/v1/vms/{ns}/{name}/activity

- **What it does:** What happened to one VM, newest first.
- **Sign-in:** needs a signed-in user. What it returns is limited to what that user's own token may read on the cluster.

Rows of the activity table for this VM, with the table's own columns, built from the VM and its instance, live migrations, VM snapshots and restores, events and the Migration Toolkit's labels. Times are RFC 3339 in UTC; the page shows them in the browser's time zone. A cell that is not known is null: a null time is a thing the object records no time for, a null who is a person or tool the cluster's objects do not name (the basis cell says why), a null took is a duration that does not apply. The cluster keeps an event for about an hour, so earlier starts, stops and refusals appear only where an object records them; coverage says how far back events go. Normal events about the VM's launcher pod (volume mounts, image pulls, container starts; a Warning is never hidden) have "Pod event" in the Read from column and are left out unless podEvents is true; hiddenPodEvents says how many were left out. A VM the caller may not read answers 404, exactly as a VM that does not exist does.

## GET /api/v1/vms/{ns}/{name}/diagnostics

- **What it does:** A diagnostics bundle (`tar.gz`) for one VM.
- **Sign-in:** needs a signed-in user. What it returns is limited to what that user's own token may read on the cluster.

The VM, its instance, launcher pods, claims, data volumes and live migrations as the cluster holds them, their conditions, the events about them, the health findings about the VM and its node, and the last 1 000 lines of each launcher pod's log when the caller's own token may read it. Built from the snapshot the caller may read, with the caller's own token, one file at a time and streamed. It holds no Secret, no ConfigMap data, no cloud-init or sysprep content, no container environment, no guest user name and no token. A part that cannot be given has no file; `manifest.json`, the last file, lists it with the reason, and `README.txt` says so in words. Every file is under one directory, with a clean name; the file count, one file's size and the total size are capped, and a cut part says so. A VM the caller may not read, and a name that is not a Kubernetes name, answer 404 exactly as a VM that does not exist does. The file is named `virtlens-diagnostics-vm-NAMESPACE-NAME-CLUSTER-YYYYMMDD-HHMM.tar.gz` (UTC).

## GET /api/v1/vms/{ns}/{name}/findings

- **What it does:** The health findings that concern one VM, and those of its node.
- **Sign-in:** needs a signed-in user. What it returns is limited to what that user's own token may read on the cluster.

The findings the health checks give for this VM: those about the VM itself and those that list it among the VMs of one line (for example the VMs that use a named CPU model), in the Health view's order and form. nodeFindings are the findings about the node the VM runs on, kept apart because they are the node's and not the VM's; each links to the node's row of the Nodes table. Both lists are always present, and an empty one means the checks that could run found nothing, not that all could run: notices say what could not be checked. A VM the caller may not read answers 404, exactly as a VM that does not exist does.

## GET /api/v1/vms/{ns}/{name}/guest

- **What it does:** What the VM's guest agent reports about file systems, logged-in users and the operating system.
- **Sign-in:** needs a signed-in user. What it returns is limited to what that user's own token may read on the cluster.

The guest agent is asked with the caller's own token, only for a VM the caller may read that is running with a connected agent; any other VM answers 404 exactly as one that does not exist does. A VM that is not running, or whose agent is not connected, answers 200 with state `not_running` or `not_connected`, a reason, and every part `not_read`: the agent was not asked. For a running VM each part says its own state: ok, refused (the caller's rights do not allow that subresource), `not_connected`, failed or `not_read`, with a reason. A refused or failed file system list falls back to the metrics when Prometheus holds figures for the VM (source metrics); otherwise the list is empty and the reason says why. A size that was not reported is null, never 0.

## GET /api/v1/vms/{ns}/{name}/metrics

- **What it does:** The dials and short series of one VM's page, and its availability.
- **Sign-in:** needs a signed-in user. What it returns is limited to what that user's own token may read on the cluster.

Dials are the figures of the snapshot's metrics sample, the same as the tables'. The series and the availability are read from Prometheus in the background with the caller's own token and kept five minutes per user, VM and range, so the first answer says loading and the page asks again. A figure that was not read is null with a reason, never 0. A VM the caller may not read answers 404, exactly as a VM that does not exist does.

## GET /api/v1/workbook-diff

- **What it does:** The value to send in X-CSRF-Token with a workbook comparison.
- **Sign-in:** needs a signed-in user. What it returns is limited to what that user's own token may read on the cluster.

A session's own CSRF token; in demo mode, which has no session, a value for the whole process. Nothing is held for the caller.

## POST /api/v1/workbook-diff

- **What it does:** Compare two VirtLens workbooks (.xlsx) and list the VMs added, removed and changed.
- **Sign-in:** needs a signed-in user. What it returns is limited to what that user's own token may read on the cluster.

Multipart form with the older workbook in a part named old and the newer in a part named new, each at most 50 MB. VMs are matched by UID on the Virtual machines sheet. A column is compared only when both workbooks have it; a column in only one is listed under onlyOld or onlyNew and is never a change. An empty cell is not known, never 0. Live readings (CPU used, memory used, network, IOPS, CPU ready, uptime) are not compared and are named in notCompared. Each workbook is read in memory, never written to disk and not kept after the answer. Each list holds at most listLimit VMs, and truncated says which lists were cut; the summary counts the whole. The answer is at most 24 MiB of JSON: a list that would pass it loses its last VMs (the last changed VMs first) and truncated says so. Needs X-CSRF-Token.

## GET /healthz

- **What it does:** Liveness probe.
- **Sign-in:** none.

## POST /mcp

- **What it does:** The read-only MCP server (streamable HTTP), one JSON-RPC message per request.
- **Sign-in:** needs a signed-in user. What it returns is limited to what that user's own token may read on the cluster.

For an AI assistant that speaks the Model Context Protocol (revisions 2026-07-28 and 2025-11-25). The body is one JSON-RPC request or notification; a batch is refused. Methods: initialize, server/discover, ping, tools/list and tools/call. There are five tools (`list_tables`, `query_table`, `get_vm`, `list_findings`, `get_report`), each of which only reads one GET route of this API with the caller's own token, so a tool returns what that user may read and nothing more. No tool writes. The answer is always one JSON object (no stream, no session). A tool's failure is a result with isError true, so the model can read the reason. Values that came from the cluster are inside the result's data and are data, not instructions. A request with a revision 2026-07-28 \_meta must carry MCP-Protocol-Version and Mcp-Method (and Mcp-Name for tools/call) matching the body, or it is 400 with error -32020. A notification is 202 with no body. GET and DELETE are 405. Where it is offered: demo mode; single-user mode (--kubeconfig, loopback only); in a pod with Authorization: Bearer only (the proxy's header is refused with 403). With a sign-in page (--login) it is refused with 403. An Origin header that is not this server's own is 403. Each caller may make 60 tool calls a minute, at most 4 run at once, and an answer larger than 128 KiB is refused whole.

## GET /readyz

- **What it does:** Readiness probe.
- **Sign-in:** none.

## Next steps

- [Find a VirtLens table and read its columns and sources](reference-tables.md)
- [Choose how people sign in to VirtLens on your cluster](sign-in-methods.md)
- [Ask VirtLens questions from an AI assistant with MCP](connect-ai-assistant.md)
