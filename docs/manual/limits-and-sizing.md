# Set memory, session and rate limits for VirtLens

VirtLens keeps its state in memory and caps what each person asks of it and of the cluster. This page lists each limit, its default and how to change it.

![Set memory, session and rate limits for VirtLens: a diagram of People, Sessions, Snapshots, Pod memory, drawn inside People, VirtLens.](images/limits-and-sizing.drawio.svg)

[Download the diagram](images/limits-and-sizing.drawio.svg) to open and edit it in draw.io.

Bold labels show what the limits bound. Grey frames show the surrounding context.

1. People hold sessions.
2. Sessions hold snapshots.
3. Snapshots and uploads use the pod's memory.

## Terms used in this page

- **Inventory snapshot**: everything one person could read from the cluster at one moment, held in the VirtLens pod's memory.
- **Refresh**: reading the cluster again to replace a snapshot. VirtLens refreshes a snapshot in the background while someone uses it.
- **Rate limit**: the most requests allowed in a minute. VirtLens answers 429 when a limit is passed.
- **Go soft memory limit**: a setting (`goMemLimit`) that makes Go's garbage collector work harder as memory use nears the value.

## The pod's memory

The chart asks for 256 MiB of memory and 100 millicores of CPU, and limits the pod to 2048 MiB and one CPU. The Go soft memory limit is `goMemLimit`, `1100MiB` by default. It is set to less than the pod's limit so that the garbage collector works harder before the kernel stops the pod.

| Value | Default | What it sets |
|---|---|---|
| `resources.requests.memory` | `256Mi` | The memory that the pod is guaranteed. |
| `resources.limits.memory` | `2048Mi` | The most memory the pod may use. |
| `goMemLimit` | `1100MiB` | Go's soft memory limit. |
| `proxy.resources.limits.memory` | `128Mi` | The most memory the sign-in proxy may use. |



## How snapshots use memory

Memory use grows with people and with the size of the cluster.

A full-read user shares one snapshot of the cluster. Every other person has a snapshot of their own, built from their own reads. With the default of 100 signed-in people, up to 100 snapshots and one shared snapshot could be asked for; the pod-wide limit in "The pod-wide snapshot limit" decides how many are held.

VirtLens estimates the memory that the snapshots hold. With several clusters it refuses a new sign-in to a cluster when it would pass `maxSnapshotMemoryMiB` for that cluster. People who are already signed in are not affected. The estimate is close to the real memory, not equal to it: it stays within a quarter of the memory measured for the test estates. The default of 256 MiB rests on an estimate of 15 MiB for a captured cluster of 44 VMs and 96 MiB for five people reading a made-up cluster of 10 000 VMs (see "What people hold in common"). On a large real cluster, check the pod's memory use before you rely on it.

If VirtLens cannot work out the size of a snapshot, it lets people sign in anyway, so that nobody is locked out. The memory of that cluster is then not limited until the size can be worked out again. The status of the server, `GET /api/v1/status`, shows `estimatedBytes` as null when this happens. If you see null, look in the VirtLens log for the line "memory limit not checked".

## The pod-wide snapshot limit

One pod-wide limit applies in every mode. The snapshots VirtLens holds, all clusters together, may use `maxSnapshotMemoryMiB` for each cluster served, as an estimate: 256 MiB with one cluster (a pod behind the sign-in proxy, or `--login` with one cluster), 1024 MiB with four. The pod limit is 2048 MiB, so the one-cluster limit is an eighth of it. When a person's first snapshot would take the total past that limit, their request is refused with a 503, a `Retry-After` of 60 seconds and the message "VirtLens is busy ... Try again in a minute"; it is never an empty table or a zero. People who already have a snapshot keep it and keep being refreshed, and a person who has no snapshot yet gets one when someone else signs out or their token expires. Memory is let go as soon as the last session of a snapshot ends. One person is always served, even when the snapshot of the cluster is larger than the limit, because a pod that holds nothing always has room. The check is made when a snapshot has been read and before it is kept, so a read that is refused is dropped and the memory is not held; reads in progress together (at most four) can pass the limit by their own size. The limit is an estimate within 25% of the heap, so 256 MiB of estimate can be 320 MiB of heap; the sizing rule in "Size the pod" has room for that (1586 MiB against 1740 with the measure, 1966 against 2048 with the limit). A made-up estate of 10 000 VMs is served to five people at once inside the default 256 MiB, because the people hold most of it in common (see "What people hold in common"). An estate whose people read different parts holds more: raise `maxSnapshotMemoryMiB` and `resources.limits.memory` together by the rule in "Size the pod" if people are refused as busy.

## What people hold in common

Each person who is not a full-read user has a snapshot of their own, read with their own token. VirtLens compares what a new read returned with what it already holds: a map, a list or a piece of text is replaced by the copy already held only when every key and every value is equal. A person's snapshot therefore never gains a field or an object that their own read did not return, and never loses one; nothing is looked up by who read it. People who read the same objects hold them once, and VMs made from one template hold the template's spec once, inside one snapshot too. The estimate counts what is held in common once, so five people who read the same estate cost the pod about one snapshot. A person's own cost is then what they hold that nobody else holds. The sharing is done as each page of a read arrives (so one read never holds every copy of what its objects have in common) and again when the read is finished, against the snapshots of the other people; a person who signs in a minute after another shares with them at once, and everyone converges at the next refresh.

Measured on a Linux x86-64 build server, for a generated estate of 10 000 VMs (38 719 objects, from `demo.BundleWithVMs`; every VM is a copy of one template with its own name, uid and node, so it shares more than a real estate would): decoded with nothing shared, the objects hold 225 MiB of heap, or 298 MiB by the estimate. After sharing, five people who all read the whole estate hold 88 MiB of heap, 87 for the first person and under 1 MiB for each person after, and the estimate is 96 MiB, 9% over the heap. Five people signing in at once were all served; the whole test process (which also holds the generated estate as JSON) peaked at 1208 MiB resident. While a read runs it holds about 215 MiB more than it keeps (the decoded pages and the work of sharing them); at most four reads run at once, so four first reads of an estate this size at the same time take about 860 MiB for a short time. That memory is not in the sizing rule in "Size the pod": with 10 000 VMs, size `resources.limits.memory` with it in mind, and do not let people sign in to a pod that is also reading a large workbook. On a live cluster the figures differ: a real estate has more variety, so its first person costs more, and so does each person who reads other namespaces than the rest.

## How an uploaded workbook is read

One uploaded RVTools file or workbook is read at a time, in one slot shared by the migration check and the workbook comparison. The body of an upload is received before the slot is taken, in one of two places and within 60 seconds; a person may have one upload at a time; a received upload waits up to 30 seconds for the slot. A client that sends slowly therefore holds a place, never the slot. Anything over those limits gets a 429.

The file is read in a child process of VirtLens, not in the server. The server starts the same program again (its hidden `__parse-workbook` subcommand), gives it the file on its standard input and none of its own environment, and takes the parsed rows back as JSON. The child limits its own writable memory to 800 MiB (`RLIMIT_DATA`) before it reads a byte, asks the kernel to stop it first when memory runs out, closes itself to other processes of the same user (the server does too), and is killed after 60 seconds. A child that cannot be started at all (the system is out of processes), or that cannot limit its own memory, has not read the file: the person gets a 503 and "try again", not the sentence about memory and time. A file that needs more memory or time, or that crashes the child, costs the person a 413 with the sentence "This file could not be read within the memory and time limits", and costs the server nothing. The address space cannot be limited instead: a Go program reserves about 2 GiB of it before it runs a line. On a system that is not Linux (a developer's machine) the file is read in the server's own process, behind the counting check, and none of the sizing here applies.

Before the child reads a file, the counting check in the child refuses the obvious cases cheaply (see the table under "Files and exports"): it counts what the file holds without keeping it. It is a first line of defence and not the one that protects the pod: the child's limit is.

One person can still keep the slot busy by sending valid files one after another, each taking seconds to read. A pause between a person's uploads or a queue that serves people in turn would stop that. Neither is built. Two people who both send slowly can hold both places to receive for 60 seconds.

## What reading a workbook costs

Measured on a Linux x86-64 build server, as the maximum resident set size and the writable memory (`VmHWM` and `VmData`) of one child reading one file: the largest file the check accepts (750 000 shared strings, 66 MiB expanded) 407 MiB resident and 560 MiB writable at most; a VirtLens export of 10 000 VMs (159 MiB expanded) 272 and 409; an RVTools-layout export of 10 000 VMs (67 MiB expanded) 144 and 287; 185 MiB expanded with no strings 211 and 345. The child's limit of 800 MiB is 40% over the 560. Reading the 10 000-VM VirtLens export took about 14 to 18 seconds a file on a busy build server. For the server: idle 72 MiB; receiving one 49 MB body added 62 MiB; receiving the two 49 MB files of a comparison added 213 MiB; the comparison of two 10 000-VM exports added 124 MiB; the comparison of two books of the worst text (10 000 rows of 100 columns, 40 column names of 100 line separators, the first rows made of line separators up to the 32 MiB a reply may hold) added 253 MiB of resident memory, of which 143 MiB was live and the rest garbage the collector had not yet collected (the sizing sums live memory, and the soft memory limit bounds the garbage; with ASCII text 129 MiB was live). The measures were taken outside a pod, from generated files, not from a real 10 000-VM RVTools export.

The answer of a workbook comparison is bounded, and it says what it leaves out. It lists at most 500 VMs of each list, 50 changes of each changed VM (and says "more" for the rest of that VM's changes, and moreChanges for all of them), 200 characters of a value and 100 of a column name (a longer one is cut and says how long it was), and 500 ambiguous UIDs (moreAmbiguous counts the rest). A cluster name and a cluster ID are cut to 100 characters as well, in the two sides and in the warning, and are compared whole. The whole answer is held to 24 MiB of JSON, counted in the bytes as they are sent: "<", ">" and "&" are one byte each, and a character that JSON must escape (U+2028, a control character) counts as the six bytes it takes. When the lists would come to more, the last changed VMs, then the last removed and added VMs, are left out and `truncated` says so; the parts of the answer that are not lists of VMs (column names, issues, ambiguous UIDs) are each held by their own limit; none of them can be longer than 1 MiB, the most text one cell may hold. The comparison and its answer are made while the slot is held, and the books (150 MiB at most) and the answer (24 MiB, and the structure it is made from, 48 in all) are inside the place that holds the request. Before this limit, two books of 3 MB in which every cell changed made an answer of 1 GB and a server of 2.7 GiB; the test measures that shape with column names of 1 000, 255 and 100 characters, and the worst shapes for escaping (500 changed VMs of 50 changes whose names and values are all "<", ">", "&" or U+2028): 13 MiB for the first three, and 24 MiB for the last, which is cut to fit. `virtlens diff` on the command line lists every change.

## Size the pod

The pod holds the snapshots of every cluster, so the limits of all clusters together must fit the pod's memory limit with room for the rest of the process and for reading an uploaded workbook. The rule and the numbers for 1, 4 and 16 clusters are in "Size the pod": with the defaults, 1 cluster fits the 2048 MiB limit, 4 clusters need 3072 MiB and 16 need 6656 MiB. Or lower `maxSnapshotMemoryMiB`.

The server and a child count against the pod together, so the server's soft memory limit (`goMemLimit`, 1100MiB) is the pod's limit less the child's 800 MiB and 100 MiB of slack. A test computes it. The books a comparison gets back are bounded by 1 200 000 cells of 16 bytes and 32 MiB of JSON each: with the decoder's buffer, 132 MiB, of which the sizing allows 150. A test reads two books of the worst text, up to the reply limit, with the collector set to run often, and fails when the server and its client hold more than the 198 MiB the books and the answer are allowed.

The sizing rule has two sums, both from the chart's values and checked by a test. The pod holds: the server (150 MiB), the places that receive bodies (220 for the one receiving a full comparison, plus the larger of 220 and the 198 for the books (150) and the answer (48) of a comparison that is being made: 220 + 220 = 440), the held uploads (`migrationCheckMemoryMiB`, 256), the snapshots (`maxSnapshotMemoryMiB`, 256, times the number of clusters) and one child (420 MiB measured, 800 at its limit). With the measure the sum must be at most 85% of `resources.limits.memory`; with the limit in its place, at most the limit. At the defaults, for one cluster, that is 150 + 440 + 256 + 256 + 420 = 1522 MiB against 1740 (85% of 2048), and with the child at its limit 1902 MiB against 2048.

For several clusters the snapshots grow with their number. 4 clusters need 2290 MiB with the measure and 2670 with the limit, so set `resources.limits.memory` to `3072Mi`; 16 clusters need 5362 and 5742, so set `6656Mi`. Or lower `maxSnapshotMemoryMiB`. Set `goMemLimit` to the limit less 800 (the child) and 100 (slack), rounded down: `1100MiB` at 2048Mi, `2100MiB` at 3072Mi, `5700MiB` at 6656Mi. Both the server and a child count against the pod, so a soft limit near the container limit would let them pass it together.

## Sessions and people

| Value | Default | What it limits |
|---|---|---|
| `maxUsers` | `100` | Sessions or tokens alive at once. A sign-in over the limit answers 429. In a pod, when the cache of tokens is full, a new token gets in only by letting go of a token that has been idle for at least 60 seconds (the oldest idle one of the person who holds the most). If every token was used in the last 60 seconds, the new token is refused with 429. |
| `rejectedTokenRate` | `10` | With `--login`, sign-in attempts a minute from one client address. In a pod, times one rejected token may be tried a minute. It counts per token, not per address. |
| `maxTokensPerUser` | `10` | In a pod, the most tokens of one user name held at once. The flag is `--max-tokens-per-user`. A person who presents more under the same name has the least recently used of their own let go, with its snapshot. It does not cap a person who can create service accounts, because each service account is a different user name; such a person is held only by `maxUsers`. |
| `tokenLookupsPerMinute` | `300` | In a pod, how many times a minute, from all callers together, VirtLens checks with the cluster a token it has not seen before. The flag is `--token-lookups-per-minute`. A request over the limit answers 429 and tokens already known are not affected. |
| `tokenLookupsPerAddress` | `120` | In a pod, the same count from one caller address. The flag is `--token-lookups-per-address`. |
| `loginRateTotal` | `60` | With several clusters, sign-in attempts a minute from all client addresses together. The flag is `--login-rate-total`. |
| `refreshRate` | `6` | Presses of the Refresh button one person may make a minute. |
| `maxUsersPerCluster` | `50` | With several clusters, the most live sessions of one cluster. |
| `maxSnapshotMemoryMiB` | `256` | The most memory in MiB that the snapshots of one cluster may hold, as an estimate. In every mode the snapshots of the whole pod may hold this much for each cluster served, and a person whose first snapshot would pass it answers 503 (busy, try again). With several clusters a new sign-in to a cluster past its own limit also answers 429. The flag is `--max-snapshot-memory`. |
| `clusterTimeout` | `20s` | With several clusters, how long the all-clusters view waits for one cluster. |

In a pod, a person who makes many tokens under one user name cannot use up the cache: past `maxTokensPerUser` their oldest token is let go. When the cache is full, VirtLens lets go only of a token that has been idle for at least 60 seconds, the oldest idle one of whoever holds the most, so one person's idle tokens make room for a new person. If every token was used in the last 60 seconds, VirtLens refuses the new token with 429, a Retry-After header and a message that names `--max-sessions`, spends nothing on it, and writes one warning a minute to the log ("token cache is full of people active in the last minute") with the number refused. That warning means `maxUsers` is too small for the people using VirtLens: raise it, and the pod's memory with it. A namespace administrator who creates many service accounts is not held to `maxTokensPerUser`, because each service account is a different user name; only `maxUsers` and the lookup limits bound that person. Each token of a person who is not a full-read user has a snapshot of its own, so size the pod from `maxUsers`. The caller address of a request that comes through the sign-in proxy is the proxy on loopback, and of one that comes through the console plugin is the plugin's pod, so `tokenLookupsPerAddress` then counts every new token on that path. While random tokens from that path use up the limit, a new person on the same path also waits for the minute to pass, and VirtLens answers 429 with a Retry-After header. The pod's address cannot be told from the people behind it.

A session ends after 1 hour without use or 8 hours after sign-in. VirtLens holds sessions only in memory. A restart of the pod ends them all.

VirtLens limits searches to 120 a minute for one person. That limit has no value or flag.

## Calls to the cluster

| Value | Default | What it limits |
|---|---|---|
| `refreshInterval` | `60s` | How often a snapshot that people are using is read again. |
| `apiTimeout` | `60s` | How long one read of the cluster may take. |
| `concurrency` | `8` | Calls to the cluster in flight at once. |
| `qps` | `50` | Calls a second. |
| `burst` | `100` | The extra calls allowed in a short burst beyond `qps`. |

## Limits on the objects in one snapshot

| Value | Default | What it limits |
|---|---|---|
| `maxObjectsPerKind` | `50000` | The most objects of one kind that one snapshot may hold. The flag is `--max-objects-per-kind`. |
| `maxObjects` | `150000` | The most objects of all kinds together that one snapshot may hold. The flag is `--max-objects`. |
| `maxEventObjects` | `200000` | The most Events that one snapshot may hold, counted after the events the Events table would drop (about other kinds of object, or older than a day) are dropped. The flag is `--max-event-objects`. |
| `maxSnapshotSizeMiB` | `512` | The most memory, in MiB, that one read of a cluster may hold, as VirtLens estimates it from the objects read. The flag is `--max-snapshot-size`. |

A kind that goes over a limit is not kept. VirtLens stops reading it, drops what it read of it, and shows the kind as not known: the table says "not complete: more than N objects, so VirtLens stopped reading it" (or "more than N MiB"), and the notice at the top of the page names the flag that raises the limit. It does not show the first part of the kind, because a count or a health result over part of a kind would look complete. A person who is not a full-read user is counted over all the namespaces they read. The limits exist so that a cluster that answers with lists that never end, or with huge objects, cannot fill the pod's memory.

The limits in this section are per snapshot; the pod has its own limit on all snapshots together. Every snapshot that VirtLens holds can use up to `maxSnapshotSizeMiB`, and a person who is not a full-read user has a snapshot of their own. What bounds the pod is `maxSnapshotMemoryMiB` for each cluster served, as described in "The pod-wide snapshot limit": with the defaults, 256 MiB of snapshots with one cluster, not `maxUsers` times `maxSnapshotSizeMiB`. It stops new snapshots, not one read from growing: `maxSnapshotSizeMiB` does that, and one read can take up to 512 MiB while it runs. Lower `maxSnapshotSizeMiB` if the pod's memory is small.

A read stops one page after it passes a limit, so it can pass the limit by one page of objects, and while a page is being decoded it takes about three times its size in memory. A real cluster's page of 500 objects is a few megabytes. A server that sends pages of objects of tens of megabytes each is not bounded by that: in a test, pages of 10 MiB against a limit of 16 MiB grew the heap by about 65 MiB before the read stopped, and pages of 40 MiB against 64 MiB by about 260 MiB.

The defaults come from a demo estate of 10 000 VMs, which holds about 40 000 objects in about 305 MiB by VirtLens's own estimate (about 7.6 KiB an object); 512 MiB leaves 1.7 times room. Its largest kind, the 10 000 PersistentVolumeClaims, is a fifth of the per-kind limit. 150 000 objects at that size is about 1.1 GiB, so on an estate of ordinary objects the byte limit stops a read before the object total does. A real estate whose objects are larger holds fewer before it reaches a limit. Which kind is dropped when a total limit is passed depends on which lists finish first.

Events have their own, higher limit because a busy cluster commonly holds more than 50 000 of them. Only the events the table would keep count: events about other kinds of object, and events older than a day, are dropped as each page arrives and never count. A cluster with more than `maxEventObjects` recent events about VMs, their instances, migrations, data volumes, claims and launcher pods loses the Events table, the Activity table and the checks that read events (they show Not known with the reason) until the limit is raised.

At most four refreshes run at once across all snapshots. VirtLens lists each kind of object in pages of 500. A person who is not a full-read user costs several times as many calls as a full-read user, because VirtLens lists each kind once for each namespace that person may read. When a refresh fails, VirtLens keeps the last snapshot, says how old it is, and shows a warning. A first read that fails answers 502, never an empty table.

The inventory holds events from the last 24 hours, at most 5 000.

## Files and exports

These limits apply to uploaded files.


| Limit | Value | Where it applies |
|---|---|---|
| An uploaded RVTools file | 50 MiB | The migration check. |
| What one session holds in uploaded files and their reports | 64 MiB | The migration check. |
| What all sessions together hold | 256 MiB | The value `migrationCheckMemoryMiB`, which passes the flag `--migration-check-memory`. |
| Time before an unused uploaded file is freed | 30 minutes | The migration check. |

## Limits on downloads and the diff command

These limits apply to the workbooks and bundles that VirtLens builds, and to `virtlens diff`.

| Limit | Value | Where it applies |
|---|---|---|
| A workbook built for a download | 64 MiB | The back end refuses a larger one with a 413. |
| Workbooks built at once | 2 | A third gets a 429 and is told to wait five seconds. |
| Diagnostics bundles built at once | 2 | A third gets a 429. |
| A workbook compared with `virtlens diff` | 50 MB and 10 000 VMs | `virtlens diff` refuses larger files. |

## Limits on a workbook that VirtLens reads

The migration check and the workbook comparison read an uploaded workbook in a child process. These limits apply to that read.

| Limit | Value | Where it applies |
|---|---|---|
| A workbook, once expanded | 256 MiB | The migration check and the workbook comparison. Counted from the bytes read, not from the sizes the file states. |
| Memory estimated to read a workbook | 445 MiB | The same two: 2.4 times the expanded bytes plus 380 bytes for each shared string. A VirtLens export of 10 000 VMs is 159 MiB once expanded, so about 382 MiB; one that expands to more than about 185 MiB is refused. |
| Shared strings (text values) in a workbook | 750 000 | The same two, with the rich-text runs in them. An inline string is not counted: it costs what its cell costs. |
| Text runs in one cell | 32 768 | The same two. |
| Text in one cell or shared string (all its runs) | 1 MiB | The same two. Excel holds at most 32 767 characters in a cell. |
| Rows in a sheet | 250 000 | The same two. |
| Cells in a sheet | 4 000 000 | The same two. |
| Sheets in a workbook | 200 | The same two. Counted from the parts and from the workbook's relationships; two sheets that are one part are refused. |
| Parts in the workbook's zip | 1 000 | The same two. |
| Elements nested in one another | 100 | The same two, in every part. A sheet nests 7 deep. |
| Elements in a sheet, in the shared strings, in any other XML part | 12 000 000, 3 000 000, 500 000 | The same two. |
| Defined names in a workbook | 20 000 | The same two. |
| A run of text or an attribute with no element in it | 1 MiB | The same two, in every part. |
| Time to check a workbook | 60 seconds | The same two. The check reads the file once, in a stream, before the library does. |
| Memory of the child that reads a workbook | 800 MiB (Linux) | The migration check and the workbook comparison. Writable memory, counted by the kernel; the child is killed past it. |
| Time the child that reads a workbook may run | 60 seconds | The same two. The child is killed after it. A comparison reads its two files within one 60 seconds, so it holds the slot for no longer than one file does. |
| What a comparison lists | 500 VMs of each list, 50 changes of a VM, 200 characters of a value, 100 of a column name | The workbook comparison. The rest is counted and the answer says how many. |

## More limits on an uploaded workbook

These limits apply to the same read and to the arrival of the file.

| Limit | Value | Where it applies |
|---|---|---|
| Columns in a row, and cells in the VM sheet in all | 2 000; 1 200 000 | The migration check (2 000 columns in a row of any sheet) and the workbook comparison (both; the Virtual machines sheet may hold 1 200 000 cells). What the child sends back is decoded by the server, so it is bounded by what it holds and not only by its size. |
| Comments, document type declarations, processing instructions | none | The same two, in every part, but the XML declaration at the start. CDATA is read up to 1 MiB in a section. |
| One tag, with its attributes | 256 KiB; 64 attributes; 1 000 namespace declarations open at once | The same two, in every part. |
| The same part name twice in the file | refused | The same two. |
| Declared text encoding | UTF-8, ISO-8859-1, US-ASCII, windows-1252 | The same two. A part that declares another (UTF-16, for example) is refused as damaged. |
| Time for an upload body to arrive | 60 seconds | The migration check and the workbook comparison. |
| Uploads on their way in at once | 2, and one for each person | The same two. A third, or a second from one person, gets a 429. |
A file over one of these limits is refused with a 400 and a sentence that names the limit and says to export fewer sheets, or one vCenter or cluster at a time. The limits leave room: a file shaped like an RVTools export of 10 000 VMs has 430 000 strings and 990 000 cells. The counting check is a first line of defence; the child process and its memory limit are the safety net, and a pod with more memory may take larger files only after the files at the edge of the estimate are measured again in a child.

A CSV download has no size limit. For a large cluster, take the workbook from the scheduled export or from the standalone interface.

## Next steps

- [Install, upgrade and remove VirtLens with Helm](install-with-helm.md)
- [Fix a VirtLens problem by its symptom](troubleshooting.md)
