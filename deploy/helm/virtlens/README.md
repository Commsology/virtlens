# VirtLens Helm chart

The chart installs VirtLens on OpenShift (or plain Kubernetes). The main settings are in `values.yaml`; the root `deploy/README.md` shows the install commands. This page covers the optional console plugin and the optional scheduled export.

## Install

**Install into a dedicated namespace.** The release's namespace must be a dedicated namespace that is editable only by cluster administrators. A person with the `edit` or `admin` role there (`view` does not allow this) can exec into the pod and read the tokens of the people who are signed in, or replace the image with one that records them, and so obtain the token of every person who signs in, cluster administrators included. The same people can read the Secrets `virtlens-proxy-cookie`, which holds the key of the proxy's cookie, and `virtlens-oauth-client`. Do not install VirtLens in a namespace that other people or other applications use, and do not bind `edit` or `admin` there to anyone who is not a cluster administrator. `SECURITY.md` and the manual's install page say the same. The install commands are in the root `deploy/README.md`.

## Upgrading from a release without the network policy

Earlier releases did not create the back end's network policy with the console plugin; now `consolePlugin.networkPolicy.enabled` is `true`. After an upgrade with `consolePlugin.enabled=true`, port 8080 of the VirtLens pod accepts calls only from the plugin pod. Any other caller that worked before, such as another pod's calls to port 8080, is refused until you add a rule for it. The install notes say the same. To go back to the earlier behaviour, set `consolePlugin.networkPolicy.enabled=false`.

## The console plugin

`consolePlugin.enabled=true` adds a VirtLens section to the OpenShift console (Virtualization perspective, and the Administrator perspective after Workloads). It lists every table VirtLens has, as the standalone interface does, with search, filters, sorting, paging and a column chooser. The plugin holds no tables of its own: the tables and their columns come from the API.

```
make console-plugin-image VERSION=0.1.0     # then push it, see deploy/README.md
helm upgrade --install virtlens deploy/helm/virtlens -n virtlens --set consolePlugin.enabled=true
```

What it creates: the `ConsolePlugin` named `virtlens` (the cluster has one console, so install it from one release only), a Deployment and Service `virtlens-console-plugin` (nginx over TLS with a service-ca certificate), a Service `virtlens-console-api` to the back end, and, with `consolePlugin.registerWithConsole=true` (default false), a ServiceAccount, a ClusterRole that may only `get` and `patch` the Console object named `cluster`, its binding (all three are Helm hook objects that Helm deletes when the Job succeeds, and that a failed Job leaves, see "The registration account" below), a NetworkPolicy that lets the Jobs reach only DNS and the API server, and two hook Jobs that expire ten minutes after they finish. Unless `consolePlugin.networkPolicy.enabled=false`, the plugin also creates a NetworkPolicy that guards the back end (see "Who can call the back end").

How a call travels: the browser calls the console; the console's proxy sends the call to the plugin pod with the signed-in person's own token as `Authorization: Bearer`; the plugin pod's nginx forwards GET requests under `/api/v1/` to the back end, which asks the cluster who the token belongs to and reads with that token. The plugin has no service account of its own and never sees the token. A limited user sees only their projects, as in the standalone interface.

The back end then listens on the pod network (`--bind=0.0.0.0`) even with the standalone route on. It believes only `Authorization: Bearer` there and ignores the sign-in proxy's header from any address but loopback.

The console shows a plugin only when its name is in the console operator's plugin list, which is cluster-wide. **By default the chart does not touch that list.** The install notes print the command to run by hand:

```
oc patch consoles.operator.openshift.io cluster --type=json -p '[{"op":"add","path":"/spec/plugins/-","value":"virtlens"}]'
```

If `oc get consoles.operator.openshift.io cluster -o jsonpath='{.spec.plugins}'` prints nothing, use path `/spec/plugins` and value `["virtlens"]`. Remove the entry yourself before you uninstall (the command below).

With `--set consolePlugin.registerWithConsole=true` a Job after install and upgrade adds `virtlens` with a JSON patch of that one entry, and a Job before uninstall removes it (by hook too, so a failed uninstall hook leaves the entry). Neither touches another entry. The Jobs' image is `ose-cli-rhel9:v4.21`, pinned by digest.

**The registration account.** The Jobs patch the cluster's Console object, so the account they run as exists from just before a Job until the Job succeeds, and a failed Job leaves it (below). The ServiceAccount, ClusterRole and ClusterRoleBinding are Helm hook resources with the same hooks as the Jobs (post-install, post-upgrade and pre-delete), created before the Job (hook weight -5; the Jobs have 0). Helm deletes them when the Job succeeds (`hook-succeeded`), and deletes an old copy before it creates a new one (`before-hook-creation`). After a successful run no account with the right to patch the Console exists. That is how the chart renders; after a successful run, check that `oc get clusterrole <release>-<project>-console-plugin-register` reports that it is not found.

What the role allows, and what remains: the ClusterRole names only `get` and `patch` on `consoles` in `operator.openshift.io`, for the one object named `cluster` (`resourceNames`). The Jobs use a JSON patch of `spec.plugins` only, but Kubernetes RBAC cannot limit a patch to one field or one kind of patch, so while the account exists (a Job's deadline is five minutes, and a failed Job leaves the account longer) a pod created in the release's namespace with that service account could patch any field of the Console object. That is a second reason the namespace must be dedicated and editable only by cluster administrators.

Helm does not track hook resources in the release. **If a Job fails after its tries, the account, the role and the binding stay** (with the failed Job, for ten minutes) until the next install, upgrade or uninstall replaces them, or until you delete them. To delete them now, for the release `virtlens` in the namespace `virtlens` (the names are `<release>-<namespace>-console-plugin-register`):

```
oc -n virtlens delete job virtlens-console-plugin-register virtlens-console-plugin-unregister --ignore-not-found
oc -n virtlens delete serviceaccount virtlens-virtlens-console-plugin-register --ignore-not-found
oc delete clusterrolebinding,clusterrole virtlens-virtlens-console-plugin-register --ignore-not-found
```

**Turning the plugin off by upgrade** (`consolePlugin.enabled=false`) removes its objects but not its entry in the console's list, because no removal Job runs on an upgrade. Take the entry out first:

```
i=$(oc get consoles.operator.openshift.io cluster -o jsonpath='{range .spec.plugins[*]}{@}{"\n"}{end}' | grep -nx virtlens | cut -d: -f1)
oc patch consoles.operator.openshift.io cluster --type=json -p "[{\"op\":\"test\",\"path\":\"/spec/plugins/$((i-1))\",\"value\":\"virtlens\"},{\"op\":\"remove\",\"path\":\"/spec/plugins/$((i-1))\"}]"
```

With `registerWithConsole=true`, `helm uninstall` removes the entry itself, by a hook Job. **A failed hook blocks the uninstall** (the Job retries three times, then `helm uninstall` reports the error and leaves the release). To get out: remove the entry by hand with the command above, then run `helm uninstall virtlens -n virtlens --no-hooks`. `--no-hooks` skips the Job, so use it only after the entry is gone.

**Which routes the plugin pod forwards.** Only GET requests for `/api/v1/tables`, `/api/v1/tables/<id>`, `/api/v1/tables/<id>.csv`, `/status`, `/health`, `/dashboard`, `/reports`, `/reports/<id>`, `/export.xlsx` (the workbook), `/export` (the HTML, JSON, Ansible and PDF report), `/search`, `/views/check`, and a VM's page, `findings`, `activity`, `guest`, `metrics` and `diagnostics`, and a node's `findings` and `diagnostics`. The VM and node tabs on the console's VM and Node pages read only routes from this list: a VM's `findings`, `activity`, `guest` and `metrics`, the tables list and three tables filtered to a node, a node's findings and the drain report. Topology and the uploads are not forwarded; the list is one helper in the chart (`virtlens.pluginRoutes`), and a ticket that needs another route adds it there. Cookies, forwarded addresses and the sign-in proxy's token header are cleared on the way.

**Downloads from the console.** The plugin's CSV, workbook, report export and diagnostics buttons fetch the file through the console's proxy and save it in the browser, so the whole file is held in the browser's memory first and there is no progress bar. nginx waits at most 120 seconds for the back end (`proxy_read_timeout`); a workbook that takes longer ends as a 504, which the plugin shows as a sentence that says the file was not ready in time and points to the standalone page. The back end builds the workbook whole in memory, takes it from the same two places as the report export (a third at the same time is a 429 with a wait of five seconds), and refuses one over 64 MiB with a 413; a CSV has no limit. **A large cluster should use the standalone interface or the scheduled export for the workbook.** The console's own proxy has its own time limit, which was not checked here (it needs the lab): if it is shorter than nginx's, the plugin shows the same sentence.

**nginx finds the back end when it starts.** A changed nginx configuration restarts the plugin pod by itself (a checksum annotation). If the Service `virtlens-console-api` is deleted and created again with another address, restart the plugin pod: `oc -n virtlens rollout restart deployment/virtlens-console-plugin`. An upgrade does not recreate it.

**The call from the plugin pod to the back end is not encrypted.** The plugin's nginx forwards each call to the back end over plain HTTP on port 8080, and the caller's token travels in it, across the pod network. VirtLens does not serve TLS on that port and the chart does not add it. Protect the call with the cluster's network: a NetworkPolicy that admits port 8080 only from the plugin pod (the chart creates one with the plugin unless `consolePlugin.networkPolicy.enabled` is false, below), and, if you do not trust the network between nodes, an encrypted pod network such as IPsec. Without the plugin the back end listens on loopback and there is no such call.

**Who can call the back end.** With the plugin on, the back end listens on the pod network, so any pod in the cluster can call port 8080 with a token of its own (the token is the authority: it sees what that token may read), and each distinct bad token costs one call to the API server (the limit on rejected tokens counts per token, not per caller). The chart therefore creates a network policy with the plugin, on by default: it admits port 8080 of the VirtLens pod only from the plugin pod of the release, and with `route.enabled` it also admits port 8443, the sign-in proxy, only from the router. It limits ingress only; egress is not limited. It does not affect the pod's probes or the sign-in proxy's calls to the back end, which stay inside the pod. `--set consolePlugin.networkPolicy.enabled=false` leaves it out, for a cluster whose network plugin or monitoring does not fit it. Without the plugin there is no policy, because the back end then listens on loopback only. The chart's tests render the four combinations of plugin and route; a cluster's network plugin enforces the policy, so check its effect on your cluster:

```
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: virtlens-console-api
  namespace: virtlens
spec:
  podSelector:
    matchLabels: {app.kubernetes.io/name: virtlens, app.kubernetes.io/instance: virtlens}
  policyTypes: [Ingress]
  ingress:
    - from:
        - podSelector:
            matchLabels: {app.kubernetes.io/name: virtlens-console-plugin, app.kubernetes.io/instance: virtlens}
      ports: [{protocol: TCP, port: 8080}]
    - from:
        - namespaceSelector:
            matchLabels: {network.openshift.io/policy-group: ingress}
      ports: [{protocol: TCP, port: 8443}]   # only with route.enabled
```

The router rule admits the namespaces that carry the label `network.openshift.io/policy-group: ingress`. A cluster whose router namespace is labelled differently, or whose routers run on the host network, needs a rule of its own; check the labels of your router namespace with `oc get namespace <router namespace> --show-labels`. If another pod must call the back end on 8080, add a rule for its namespace. VirtLens serves no metrics route, so there is nothing for Prometheus to scrape.

## Several clusters: memory

`maxSnapshotMemoryMiB` (default `256`) is the most memory, in MiB, that the snapshots of **one cluster** may hold, as an estimate within 25% of the heap. In every mode the snapshots of the whole pod may hold this much for each cluster served: a person whose first snapshot would pass it gets a 503 "VirtLens is busy" answer with a Retry-After of 60 seconds, and people already served are not affected. With `clusters` set, a new sign-in to a cluster past its own limit is also refused with a plain message.

**Sizing rule:** the pod holds the snapshots of every cluster, so the pod's memory limit (`resources.limits.memory`, 2048Mi by default) must hold `maxSnapshotMemoryMiB` x the number of clusters, plus the held uploads (`migrationCheckMemoryMiB`, 256), 150 for the rest of the server, 440 for the places that receive upload bodies and books, and one child process that reads a workbook (420 MiB measured, 800 at its limit). Two sums must hold: with the 420 measured, at most 85% of the limit; with the 800 limit, at most the limit. With the defaults: 1 cluster needs 1522 and 1902 MiB, so 2048Mi holds it; 4 clusters need 2290 and 2670 MiB, so set 3072Mi; 16 clusters need 5362 and 5742 MiB, so set 6656Mi, or lower `maxSnapshotMemoryMiB`. Set `goMemLimit` to the container limit less 800 (the child) and 100 (slack), rounded down: `1100MiB` at 2048Mi, `2100MiB` at 3072Mi, `5700MiB` at 6656Mi. The upload figures were measured on Linux outside a pod, from generated files, not a real 10 000-VM RVTools export.

The 256 MiB default rests on 17 MiB for the lab capture and 41 MiB for 2 000 VMs of the demo's shape. It is unproven on a large real cluster. If the size of a snapshot cannot be taken, the limit is not applied (nobody is locked out), which leaves that cluster's memory unbounded while sizing fails; `GET /api/v1/status` then shows `estimatedBytes: null`.

## Where the monitoring and the audit log are, and the report thresholds

In a pod VirtLens reads metrics from the Thanos querier service of `openshift-monitoring` (port 9091 for the whole cluster, 9092 for one namespace) and the audit log from a LokiStack gateway service it assumes is named `logging-loki` in `openshift-logging`. The chart mounts the service CA for both, unless you give your own CA bundle (below). If your monitoring or logging is somewhere else, set the address:

```sh
helm upgrade --install virtlens deploy/helm/virtlens \
  --set prometheus.url=https://thanos-querier.monitoring.example.com:9091 \
  --set loki.url=https://my-loki-gateway.logging.svc:8080
```

**Set only an address you trust.** VirtLens sends the signed-in user's own token to `prometheus.url`, `prometheus.tenancyUrl` and `loki.url`, so whoever runs the service at that address receives it. By default the chart passes only the cluster's service CA. If the certificate of the monitoring or logging address is signed by a private certificate authority, put the CA certificates (PEM) in a ConfigMap in the release's namespace and name it:

```sh
helm upgrade --install virtlens deploy/helm/virtlens -n virtlens \
  --set prometheus.caConfigMap=corp-ca --set prometheus.caKey=ca.crt \
  --set loki.caConfigMap=corp-ca --set loki.caKey=ca.crt
```

The chart mounts the ConfigMap read-only at a fixed path (`/etc/virtlens/prometheus-ca/ca.crt` and `/etc/virtlens/loki-ca/ca.crt`) and passes it as `--prometheus-ca-file` or `--loki-ca-file` in place of the service CA, so include the service CA in the bundle if you also use the in-cluster service. VirtLens adds the bundle to the system's authorities; no value turns certificate checking off. The render fails when a ConfigMap is named with an empty key, or with `clusters` set (give each cluster entry its own `prometheusCaFile`). Nothing is rendered when they are unset. A run against a real private-CA endpoint has not been done; the render and a test server signed by a test CA are covered by tests.

Every value below is passed to the matching `virtlens serve` flag. An empty address or rate passes nothing, and the defaults equal the binary's own, so an install that sets none of them behaves as before. The values for one cluster (`prometheus.url`, `prometheus.tenancyUrl`, `loki.url`) fail the render when `clusters` is set: give each cluster entry its own `prometheusUrl`, and with several clusters the audit log is not read.

| Value | Flag | Default | What it does |
|---|---|---|---|
| `prometheus.url` | `--prometheus-url` | empty (the in-cluster service) | Querier address for the whole cluster |
| `prometheus.tenancyUrl` | `--prometheus-tenancy-url` | empty (the host of `prometheus.url` on port 9092) | Address for queries about one namespace |
| `prometheus.metricsTimeout` | `--metrics-timeout` | `30s` | Time allowed for one read of the metrics |
| `prometheus.metricsNamespaces` | `--metrics-namespaces` | `50` | Most namespaces one user's metrics read asks about |
| `prometheus.usageTtl` | `--usage-ttl` | `30m` | How long a user's usage over days is shown before it is read again |
| `prometheus.usageTimeout` | `--usage-timeout` | `2m` | Time allowed for one read of usage over days |
| `alertmanager.url` | `--alertmanager-url` | empty (the `alertmanager-main` service, port 9094) | Where firing alerts are read |
| `loki.url` | `--loki-url` | empty (the gateway service named above) | Where the audit log is read |
| `prometheus.caConfigMap`, `prometheus.caKey` | `--prometheus-ca-file` | empty (the service CA), `ca.crt` | A ConfigMap holding a private CA for the monitoring addresses |
| `loki.caConfigMap`, `loki.caKey` | `--loki-ca-file` | empty (the service CA), `ca.crt` | A ConfigMap holding a private CA for the audit log address |
| `updateCheck.enabled` | `--update-check` | `false` | Once a day, asks the project's public releases page whether a newer VirtLens exists. Off by default |
| `migrationCheckMemoryMiB` | `--migration-check-memory` | `256` | Memory, in MiB, that uploaded RVTools files and reports may hold across all users |
| `rightSizing.cpuPercent`, `memoryPercent`, `stoppedDays`, `windowDays`, `minDataDays` | `--rightsize-cpu-percent`, `-memory-percent`, `-stopped-days`, `-window-days`, `-min-days` | `20`, `40`, `30`, `7`, `7` | Thresholds of the right-sizing report |
| `capacity.cpuRatio`, `vcpus`, `memoryGiB` | `--capacity-cpu-ratio`, `-vcpus`, `-memory-gib` | `1`, `2`, `8` | vCPUs per core, and the custom VM size, of the capacity report |
| `showback.currency`, `vcpuRate`, `memoryRate`, `storageRate` | `--showback-currency`, `-vcpu-rate`, `-memory-rate`, `-storage-rate` | empty (no rate) | Default rates of the showback report; a rate of `0` is a rate |
| `siteRules.configMap`, `siteRules.key` | `--rules-file` | empty, `rules.yaml` | An existing ConfigMap in the namespace, and the key in it, that hold site-written health checks |

The other flags of `virtlens serve` are set by the chart itself (`--bind`, `--port`, `--in-cluster`, `--login`, `--clusters-file` and `--ca-file`) or are not exposed: `--demo`, `--fixture`, `--kubeconfig`, `--context` and `--all-contexts` are for a workstation, and `--namespaces` is for plain Kubernetes, and the chart's VirtLens pod mounts the service CA ConfigMap that only OpenShift makes. A test (`TestEveryServeFlagHasAChartValueOrIsListedAsNotExposed`) fails when a flag is added to `virtlens serve` and is in none of these groups.

## Scheduled export

`scheduledExport.enabled=true` adds a CronJob that runs `virtlens export` on a schedule. Each run reads the cluster once, builds the workbook (`native`, or `rvtools` for the RVTools layout) and stores it. It changes nothing in the cluster. It writes the file under a temporary name and moves it into place only when whole, so a failed run leaves no partial file and exits non-zero, which the Job shows as failed.

Pick exactly one target.

A volume claim you already have, in the release's namespace:

```
helm upgrade --install virtlens deploy/helm/virtlens -n virtlens \
  --set scheduledExport.enabled=true \
  --set scheduledExport.pvc.claimName=virtlens-reports
```

An S3-compatible bucket, such as IBM Cloud Object Storage. Create the Secret first with HMAC keys, then name it. The chart takes the Secret's name and never its contents. A key typed on a command line stays in your shell history, so this bash block reads each key without showing it, writes it to a file in a new private folder outside the repository, creates the Secret from the files, and deletes the folder:

```
keys=$(mktemp -d)
read -rs -p "HMAC access key: " ak; printf '%s' "$ak" > "$keys/access_key_id"; echo
read -rs -p "HMAC secret key: " sk; printf '%s' "$sk" > "$keys/secret_access_key"
chmod 600 "$keys"/access_key_id "$keys"/secret_access_key
kubectl create secret generic cos-hmac -n virtlens \
  --from-file="$keys/access_key_id" --from-file="$keys/secret_access_key"
rm -r "$keys"; unset ak sk

helm upgrade --install virtlens deploy/helm/virtlens -n virtlens \
  --set scheduledExport.enabled=true \
  --set scheduledExport.s3.url=s3://my-bucket/virtlens \
  --set scheduledExport.s3.endpoint=https://s3.eu-de.cloud-object-storage.appdomain.cloud \
  --set scheduledExport.s3.region=eu-de \
  --set scheduledExport.s3.existingSecret=cos-hmac
```

The Secret is mounted read-only in the pod and read as files; the keys are not flags, not environment variables in the manifest and not chart values. The connection to the bucket is always TLS with the certificate checked. For an endpoint whose certificate is signed by a private authority, set `scheduledExport.s3.caConfigMap` to a ConfigMap in the release's namespace that holds the CA certificates (PEM) at `scheduledExport.s3.caKey` (default `ca.crt`). The CronJob mounts it read-only at `/etc/virtlens/s3-ca/ca.crt` and passes `--s3-ca-file`; the export adds it to the system's authorities. The render fails if the key is empty or the target is a volume claim.

File names are `virtlens-<cluster>-<yyyymmdd-hhmm>.xlsx`, or `...-rvtools.xlsx`. After each successful run the job keeps the newest `scheduledExport.keep` files per cluster and layout and deletes older ones. It deletes only names in that pattern, so other files in the bucket prefix or on the volume are left alone.

### The read role

The export reads the cluster with the service account `<release>-export` (`virtlens-export` for a release named `virtlens`), not with a person's token, because no one is signed in when the job runs. **The chart gives that account no right to read anything.** You choose the role and bind it.

The role of least privilege for a report is read access to exactly the kinds VirtLens reads, and only the verbs get, list and watch. `virtlens rbac` prints that role, generated from the list of kinds the program reads, so it stays in step with the program:

```
virtlens rbac                      # a ClusterRole named virtlens-report, as YAML
virtlens rbac --name my-report     # with another name
```

Two ways to use it:

- Apply the output yourself and bind it to that account in the release's namespace, or bind a role of your own.
- Set `scheduledExport.createReadRole=true`. The chart then creates a ClusterRole named `<release>-<namespace>-report` with the same rules and a ClusterRoleBinding to the service account. The default is `false`, and nothing is bound unless you set it.

The role lists the kinds cluster-wide, so the account can read every VM, node, pod (name, node and claims only are kept), claim and event the report covers. If you bind a narrower role, the export still runs and writes what the account may read; the workbook's Issues sheet and a warning in the job's log say what was refused.

### Where the file goes

For a volume claim, the job's pod must be able to write to it. On OpenShift the project's security constraint gives the pod a group ID that owns the volume, so leave `scheduledExport.fsGroup` empty. On plain Kubernetes, set `scheduledExport.fsGroup` to a group ID that may write to the claim, or the job fails with a permission error and writes nothing.

For a bucket with versioning on, deleting an old export by `--keep` adds a delete marker and keeps the old version. The files disappear from the listing but still use space until a lifecycle rule on the bucket removes old versions. A bucket without versioning frees the space at once. Retention reads at most 10000 objects under the prefix; with more, the run stores the new file, deletes nothing and logs a warning.

## Running checkups from VirtLens

`checkups.enabled=true` lets signed-in users run the KubeVirt network latency and storage checkups from the Checkups page. It is **off by default**, and it is the one thing VirtLens does that writes to the cluster: with the user's own token it makes one ConfigMap and one Job in a namespace the user names, and it deletes only the runs it started. Without the value, VirtLens has no route that can create anything.

```
helm upgrade --install virtlens deploy/helm/virtlens -n virtlens \
  --set route.enabled=true \
  --set checkups.enabled=true \
  --set checkups.images.networkLatency=<the network latency checkup image your OpenShift Virtualization ships> \
  --set checkups.images.storage=<the storage checkup image>
```

- The chart makes **no** ServiceAccount, Role or RoleBinding for checkups, and VirtLens never does. A namespace needs the checkup's service account and roles first: the Run dialog shows the YAML to apply when they are missing, and the storage checkup also needs a cluster administrator to bind its service account to `cluster-reader`.
- The user needs the right to create and delete ConfigMaps and Jobs in the namespace; the cluster answers if not.
- Leave the images empty to use VirtLens's defaults (OpenShift Virtualization 4.21 for network latency, 4.19 for storage). A cluster on another version should set the images its operator ships.
- `checkups.maxActive` and `checkups.startsPerMinute` cap runs across the server and per user.
- The reading side, the Checkups table, works with or without the value.

- The scheduled export's read role (`scheduledExport.createReadRole`) does **not** read ConfigMaps or Jobs unless `checkups.enabled` or `scheduledExport.includeCheckups` is true, because that would let it read every ConfigMap of the cluster. Without them the scheduled export shows the Checkups table as not readable. People who read through VirtLens use their own token and need nothing from the chart.
- `checkups.namespaces`, when set, is the only namespaces a checkup may run in.
