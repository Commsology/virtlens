# How do I fix a VirtLens problem by its symptom?

Find the symptom that matches what you see. Each entry says what is happening, why it happens and how to fix it, for VirtLens installs and sign-in.

![Fix a VirtLens problem by its symptom: a diagram of A symptom, Checks by symptom, Fix, drawn inside You, VirtLens.](images/troubleshooting.drawio.svg)

[Download the diagram](images/troubleshooting.drawio.svg) to open and edit it in draw.io.

Bold labels show how this page works. Grey frames show the surrounding context.

1. Start from what you see.
2. Run the checks for that symptom.
3. Apply the fix.

## Terms used in this page

- **Refusal**: a read that the cluster's API refused for your account. A banner names it and a role that would allow it.
- **Context-based restriction (CBR)**: an IBM Cloud rule that lets only listed network addresses reach a service, such as a cluster's API.
- **Pull secret**: the credential that a pod uses to pull an image from a private registry.

## Why do I see Not known or a dash?

### What you see with a Not known cell

A cell shows a dash or "Not known" in place of a number or a word.

### Why you see a Not known cell

VirtLens could not find out the value. It never shows zero or "healthy" for a value it does not know. The reason is in the banner at the top of the page, in the message that heads the table, or in the table's reason column.

### How to fix a Not known cell

1. Read the reason.
2. Look up its first words in [Find why VirtLens shows Not known or a dash in a cell](troubleshoot-not-known.md). That page gives the cause and the fix for each reason that VirtLens can show.
3. If the banner names a role, ask a cluster administrator for it. That is the cause for most reasons.

## Why can't VirtLens reach my cluster?

### What you see with an unreachable cluster

The sign-in page answers "VirtLens could not sign in to that address. Check the address and that the cluster's certificate is trusted." Or VirtLens starts and every read times out.

### Why you see an unreachable cluster

VirtLens gives this one message for every failure to reach or to trust the address: a wrong address, a certificate that is not trusted, a closed port, a slow host. It does not tell them apart, because a person could otherwise use VirtLens to find out what the server can reach. The server's own log says more.

A network restriction is a common cause that has nothing to do with credentials. A cluster's API can be behind a context-based restriction that lists the addresses allowed to reach it. A workstation whose public address is not on the list cannot reach the API, and `oc` hangs there too. The machine that matters is the one that runs VirtLens, because VirtLens makes the calls to the API, not the browser.

### How to fix an unreachable cluster

1. Read the VirtLens log. The line `sign-in refused` has a field `detail` with the reason, with the token removed.
2. Check the address. It must start with `https://` and name the cluster, for example `https://api.example.com:6443`.
3. If the certificate is not signed by a public authority, paste the cluster's CA certificate into the sign-in form's CA field.
4. From the machine that runs VirtLens, try the API address with `oc` or `curl`. If that hangs, ask an account administrator whether the cluster's API has a network restriction, and whether the address of that machine is in its list.
5. Inside the cluster, a network policy that blocks the pod's outbound traffic to the API server has the same effect.

## Why does sign-in fail?

### What you see with a failed sign-in

The sign-in page, or the sign-in proxy, refuses you, or sends you back to the sign-in page.

### Why you see a failed sign-in

The reasons are listed with their exact words in the sign-in section of [Find why VirtLens shows Not known or a dash in a cell](troubleshoot-not-known.md). The usual ones:

- The page says "Your sign-in ended. Sign in again." The sign-in proxy or the console no longer accepts your session. Use the button to sign in again. If everyone sees it right after an upgrade, the proxy's cookie key changed; see [Install, upgrade and remove VirtLens with Helm](install-with-helm.md).
- The token has expired, or the session behind it ended. Tokens from `oc whoami -t` stop working after you sign out of the cluster.
- The cluster refuses a SelfSubjectReview for the token, or is older than Kubernetes 1.28 and has none.
- The pasted kubeconfig holds a part that VirtLens refuses: an `exec` or `auth-provider` plugin, a file path, `insecure-skip-tls-verify`, `proxy-url`, `tls-server-name`, or `as`, `as-groups`, `as-uid` or `as-user-extra` (impersonation).
- Too many people are signed in. The answer is "VirtLens has too many people signed in right now. Try again in a few minutes." and a 429.
- Too many sign-in attempts from one address in a minute. The limit is 10 by default. The answer "Too many sign-in attempts have been made to VirtLens in the last minute" means the limit for all addresses together (60 by default) was reached.
- "That address is not one this VirtLens signs in to": the address is not in the list the person who runs VirtLens gave with `--allowed-api-hosts`. The same sign-in with a cluster in the clusters file works.
- VirtLens does not start and says `--login` on `--bind` would sign people in to any address: give `--clusters-file` or `--allowed-api-hosts`, or listen on `127.0.0.1`.
- In a pod, "every place was used in the last minute" and a 429: every token VirtLens holds was used in the last minute, so there is no room for a new person. The log line "token cache is full of people active in the last minute" says how many were turned away. Raise `maxUsers`.
- In a pod, "VirtLens is checking too many new sign-ins right now" and a 429: more tokens not seen before than `tokenLookupsPerAddress` or `tokenLookupsPerMinute` were checked in the last minute. It passes when the minute has passed. A flood of random tokens through the same proxy causes it for everyone on that path.
- Your session ended after 1 hour without use or 8 hours after sign-in.
- Behind the sign-in proxy, the cluster's OAuth consent screen was refused, or the OAuth client's redirect address does not match the route's host.

### How to fix a failed sign-in

1. Sign in again with a fresh token, from `oc whoami -t`.
2. For a kubeconfig, paste a context with a token or a client certificate held inline, for example the output of `oc config view --raw --minify`.
3. For the cap, raise `maxUsers`. For the attempt limit, raise `rejectedTokenRate`.
4. After a change to `route.host`, upgrade the release and sign in again.
5. A sign-in with a client certificate works for the tables, but not for metrics or the audit log. See "Why are the metric columns empty?".

## Why is a VirtLens table empty?

### What you see with an empty table

A table shows no rows, or fewer rows than `oc get` shows you.

### Why you see an empty table

One of these:

- **The cluster does not serve the kind.** The table says "not installed". The operator that provides it is not installed. For example, the Velero backup kinds, the node health check kinds and cert-manager's Certificates are not served when their operators are absent.
- **The cluster refused the read.** The banner names the kind and a role. A table is empty only when the cluster-wide read was refused or every one of your namespaces was. Otherwise it shows the rows you may read.
- **You see only your own projects.** An account that cannot read every kind gets a snapshot built from the namespaces it may read, as `oc get` would show it.
- **Nothing exists.** A cluster with no VM snapshots, VM restores, user-defined networks, live migrations, checkup results or Forklift plans has empty tables for them. The cluster keeps events for about an hour, so the Events table is short.
- **KubeVirt is not installed.** A banner says so.
- **On plain Kubernetes, VirtLens does not know your namespaces.** A user without cluster-wide rights is read only in the namespaces given with `--namespaces`.
- **The first read failed.** A first read that fails answers 502, never an empty table. "The inventory is not loaded yet" and "The inventory is not ready yet" are 503 answers, which VirtLens gives while its first read of the cluster is still running.

### How to fix an empty table

1. Read the banner and the message that heads the table.
2. For a refusal, ask for the role it names.
3. For "not installed", install the operator only if you want the table to fill.
4. On plain Kubernetes, start VirtLens with `--namespaces a,b`.
5. For a failed read, read the VirtLens log, and check that the API server answers.

## Why does the Backups report say no VM could be checked?

### What you see with a Backups report with no VM checked

The Backups report, or the headline of a health check, says "No VM could be checked for a recent backup", or says that some VMs are not known.

### Why you see a Backups report with no VM checked

VirtLens reads OADP's backups from the `backups.velero.io` kind. When OADP's DataProtectionApplication exists and is Degraded, and the cluster does not serve `backups.velero.io`, VirtLens cannot tell whether any VM has a backup, so it does not say that none has. The reason is in the Backups section of [Find why VirtLens shows Not known or a dash in a cell](troubleshoot-not-known.md).

### How to fix a Backups report with no VM checked

1. Run `oc get dataprotectionapplication -n openshift-adp -o yaml` and read its status.
2. Repair OADP so that its Velero kinds exist.
3. If you use another backup tool, VirtLens reads Kasten, Regional DR and IBM Cloud Backup and Recovery too, where they leave objects in the cluster.

## Why are the metric columns empty?

### What you see with empty metric columns

The usage columns, such as CPU use and disk reads and writes, show a dash. The message that heads the table says "Prometheus could not be read" or "Prometheus has no data to show".

### Why you see empty metric columns

One of these:

- **You signed in with a client certificate.** Prometheus accepts only a bearer token.
- **Your account has neither metric right.** You need `cluster-monitoring-view` for the whole cluster, or `view` in the namespaces you want.
- **VirtLens has no address for Prometheus.** Outside a pod, VirtLens finds it from the `thanos-querier` route. Set `prometheus.url`, and `prometheus.tenancyUrl` for a person on the one-namespace port.
- **Prometheus did not answer in time**, or refused your token.
- **The first reading has not arrived.** The columns say "metrics loading".
- **Prometheus lacks a series.** The status is No data.
- **Prometheus's history is shorter than the figure needs.** Right-sizing and a VM's availability then say how many days Prometheus holds.

### How to fix empty metric columns

1. Read the reason in the message that heads the table.
2. Sign in with a token if you used a certificate.
3. Ask for `cluster-monitoring-view`, or `view` in your namespaces.
4. Check that the Thanos querier pods run in `openshift-monitoring`.
5. For short history, give Prometheus persistent storage. [Connect VirtLens to Prometheus and check its history](metrics-history.md) explains it.

## Why is the VirtLens tab missing from the console?

### What you see with a missing console tab

The OpenShift console does not show the VirtLens section, or the VirtLens tab on a VM or node page.

### Why you see a missing console tab

One of these:

- **The plugin's name is not in the console's list.** By default the chart does not add it. The install notes print the command.
- **The plugin pod is not running.** The pod `virtlens-console-plugin` may be waiting on an image that it cannot pull.
- **The console has not reloaded.** It reloads on its own after the list changes.
- **You cannot read findings.** The tab and the findings card are shown only to a person who may read findings.
- **A registration Job failed**, with `consolePlugin.registerWithConsole=true`.

### How to fix a missing console tab

1. Check the list: run `oc get consoles.operator.openshift.io cluster -o jsonpath='{.spec.plugins}'`. If `virtlens` is not in it, add it with the command in [Add the VirtLens section to the OpenShift console](console-plugin.md).
2. Check the pod: run `oc -n virtlens get pods`, and `oc -n virtlens describe pod` on `virtlens-console-plugin`.
3. Check the plugin object: run `oc get consoleplugin virtlens`.
4. Sign out of the console and in again.
5. With `registerWithConsole=true`, run `oc -n virtlens get jobs` and read the log of the Job that failed.

## Why does my scheduled export fail?

### What you see with a failed scheduled export

The CronJob's Job shows as failed, or no new file appears on the volume or in the bucket.

### Why you see a failed scheduled export

One of these:

- **The pod cannot pull the image.** It stays in `ImagePullBackOff`. A private registry needs a pull secret.
- **No role is bound to the export's service account.** The export then reads nothing. It still writes a workbook, and the workbook's Issues sheet and the job's log say what the cluster refused.
- **The pod cannot write to the volume claim.** On plain Kubernetes this is a permission error until `scheduledExport.fsGroup` is set.
- **The bucket's Secret is wrong.** The Secret must hold the keys `access_key_id` and `secret_access_key`, and sit in the release's namespace.
- **The endpoint or the TLS certificate of the bucket is wrong.** The connection always checks the certificate.
- **The run took too long.** The export gives up after 10 minutes, and the Job after 15.
- **The pod ran out of memory.** The job's limit is 512 MiB. The memory a large cluster needs has not been measured, so check the Job's memory use if its pod is killed.

A failed run leaves no partial file and exits with an error, so the Job shows as failed.

### How to fix a failed scheduled export

1. Find the failed Job and read its log: run `oc -n virtlens get jobs`, then `oc -n virtlens logs job/<job name>`.
2. For `ImagePullBackOff`, create a pull secret and set `imagePullSecrets`.
3. Set `scheduledExport.createReadRole=true`, or bind a role of your own to the service account `virtlens-export`.
4. For a permission error on a claim, set `scheduledExport.fsGroup`.
5. For the bucket, check the Secret's name and keys, and `scheduledExport.s3.endpoint`.
6. For memory, raise `scheduledExport.resources.limits.memory` and keep `scheduledExport.goMemLimit` lower than it.

## Why does the VirtLens pod not start or not become ready?

### What you see with a pod that does not start

`helm install` fails, or the pod stays in `Pending`, `ImagePullBackOff` or `CrashLoopBackOff`.

### Why you see a pod that does not start

- **The image cannot be pulled.** The registry is private, or the tag was never pushed. An image in a private registry needs a pull secret on the service account.
- **The chart refuses the values.** It stops with a sentence that says why:
  - `route.enabled` needs a `route.host` when the cluster's ingress domain cannot be read.
  - `consoleLink.enabled` needs `route.enabled`.
  - `clusters` cannot be combined with `route.enabled`, `scheduledExport.enabled` or `consolePlugin.enabled`.
  - `scheduledExport` needs exactly one target.
- **The OAuthClient cannot be created.** Installing with the route needs cluster-admin rights.
- **The pod's memory limit is too small.** The kernel stops the pod when it passes the limit.

### How to fix a pod that does not start

1. Run `oc -n virtlens describe pod` and read the events.
2. Create a pull secret and name it in `imagePullSecrets`.
3. Change the values the chart names.
4. Install as a cluster administrator when you turn on `route.enabled`.
5. Raise `resources.limits.memory`, and keep `goMemLimit` below it. [Set memory, session and rate limits for VirtLens](limits-and-sizing.md) lists the figures.

## Next steps

- [Find why VirtLens shows Not known or a dash in a cell](troubleshoot-not-known.md)
- [Install, upgrade and remove VirtLens with Helm](install-with-helm.md)
