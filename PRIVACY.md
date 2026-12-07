# See what data VirtLens keeps and what it sends

This page says what VirtLens keeps and what it sends, and to whom: tokens, inventory, uploaded files, cookies, logs and the audit log. You run VirtLens.

![What data VirtLens keeps and sends: a diagram of You, Your token, Memory only, API server, drawn inside Your browser, VirtLens, OpenShift cluster.](docs/diagrams/PRIVACY.drawio.svg)

[Download the diagram](docs/diagrams/PRIVACY.drawio.svg) to open and edit it in draw.io.

Bold labels show where your data goes. Grey frames show the surrounding context.

1. Your token is held in memory.
2. VirtLens writes no file by itself.
3. Only the cluster you chose receives the token.

## Terms used in this page

- **Token**: a secret string that proves who you are to the cluster. VirtLens sends it with each request it makes for you.
- **Session**: VirtLens's memory of one signed-in browser. It ends after 1 hour idle or 8 hours.
- **Snapshot**: the inventory that VirtLens reads from the cluster and keeps in memory so that pages answer quickly.
- **Sign-in proxy**: the `oauth-proxy` container that runs next to VirtLens in the same pod and signs people in through the cluster's OAuth server.
- **Audit log**: the record that the cluster's API server keeps of requests: who made each one, when, and with which tool.

VirtLens is a program you run yourself, in your own cluster or on your own computer. Its authors run no server that it talks to. It sends no data to the authors, to any analytics service, or to any other place you did not set up.

## What VirtLens contacts

- **The cluster's API server.** Every read of the cluster is made with the signed-in person's own token and carries nothing else of theirs. VirtLens does not act as another user. It creates, updates and deletes no object there: the only requests that are not GET are the two review requests (SelfSubjectReview and SelfSubjectAccessReview), which ask the cluster who the person is and what they may read and store nothing.
- **Monitoring and the audit log, only when set up.** If the administrator points VirtLens at a Prometheus or Thanos address, or at Alertmanager, or at the log store that holds the audit log, VirtLens sends the signed-in person's token to that address, so the administrator must trust it. (The chart values `prometheus.url`, `prometheus.tenancyUrl`, `alertmanager.url` and `loki.url`.)
- **Object storage, only for the scheduled export.** The scheduled export writes a workbook to a volume you name, or to an S3-compatible bucket you name, with the access keys you put in a Secret. It reads the cluster with its own service account, which has no right until you bind a role to it.
- **The project's releases page, only when you turn the update check on.** The update check is off unless the administrator starts VirtLens with `--update-check` (chart value `updateCheck.enabled`). When on, VirtLens makes one GET request a day to `https://api.github.com/repos/neil1taylor/virtlens/releases/latest`, the project's public list of releases, and reads the version in the answer. The request carries no cookie, token, user name, cluster name or VirtLens version. It has a fixed `User-Agent` (`virtlens-update-check`) and an `Accept` header. As with any request, GitHub sees the address of the computer that sends it (the VirtLens server, not the person's browser). The status says whether the check is off, current, has found a newer release or could not get an answer. A failed request is shown as "not known" and never as current.
- **Nothing else.** VirtLens has no usage report and no call to a third-party service. The web interface and the manual are part of the program and load nothing from another site.

## What VirtLens keeps

- **VirtLens holds tokens and pasted kubeconfigs in memory only.** A token or kubeconfig is held in the memory of the VirtLens process for the life of the session (1 hour idle, 8 hours at most). VirtLens never writes one to a disk, never puts one in a cookie, never puts one in an export and never logs one. At sign-out and expiry VirtLens drops its references and zeroes the key bytes it can; the Go language cannot promise that every copy of a token string leaves memory at once. This is about VirtLens. Behind the sign-in proxy the proxy keeps the token in a cookie of its own, described next.
- **VirtLens's own cookie holds a random number.** VirtLens's sign-in cookie holds a random 256-bit session number, not a credential. The manual at `/docs` sets no cookie.
- **Behind the sign-in proxy, the proxy's cookie holds the person's token.** The `oauth-proxy` container in the VirtLens pod signs the person in with the cluster's OAuth server and keeps each person's token inside its own session cookie, in the person's browser. The chart starts it with `--pass-access-token` and `--scope=user:full`, so the token has the person's full rights.
- **That cookie lives 8 hours by default, and its key is in a Secret.** The key is the cookie secret that the chart generates at the first install and keeps on upgrade, in the Secret `virtlens-proxy-cookie`. The chart's `proxy.cookieExpire` sets the cookie lifetime and defaults to 8 hours (the proxy's own default is 168 hours). The token inside the cookie is valid only for the access-token lifetime of the cluster's OAuth server, which is 24 hours by default on a stock OpenShift cluster. After that the cookie holds a token that the cluster refuses. Anyone who obtains both a person's cookie and the cookie secret can read the token, because the proxy encrypts the cookie with the cookie secret. [The sign-in page of the manual](docs/manual/sign-in-methods.md) says what each statement rests on.
- **The cluster's inventory, in memory.** VirtLens reads VMs, nodes, volumes, networks and events and keeps the result in memory so that pages answer quickly. It is shared only between people whose token gives the same read rights, and it is dropped when the last session that uses it ends. VirtLens writes none of it to a disk.
- **Uploaded files, in memory.** An RVTools file uploaded for the migration check (at most 50 MiB) is parsed and only the parsed file and its report are kept, in the memory of the process and for the one session that uploaded them. They are customer data: VM names, addresses and sizes. They are freed when the session ends, when the person clears the file, or after 30 minutes unused. One session may hold at most 64 MiB and all sessions together at most the limit set by `--migration-check-memory` (chart value `migrationCheckMemoryMiB`, 256 MiB by default); a file that does not fit is refused. The uploaded bytes themselves are not kept: the file is read in a short-lived child process of the same program (it gets the file on its standard input and sends back the parsed rows, nothing is written to disk, it gets none of the server's environment, and it ends when the file is read). The two workbooks of a workbook comparison are read in memory while the request runs; the code keeps neither (this is read from the code and not tested).
- **The browser keeps your choices.** Your browser's local storage holds the columns you chose for each table, saved views (a table, a search, filters, a sort and a page size: never rows or a credential), the theme, which banners you dismissed, and, if you type them in the Showback report, the currency and rates, kept for your user name. Nothing of this is sent to the server except the rates, which go in a header of a report request.

## Where a token is kept, by way of signing in

| Way of signing in | Where the person's token is kept | What a cookie holds |
|---|---|---|
| VirtLens's own page (`virtlens serve --login`) | In VirtLens's memory, for the session (1 hour idle, 8 hours at most). | VirtLens's cookie `virtlens_session` holds a random 256-bit session number and no token. |
| Behind the sign-in proxy (`route.enabled=true`) | In the proxy's cookie, and in VirtLens's memory while VirtLens serves the person's requests. | The proxy's cookie holds the person's token, which has the scope `user:full`. VirtLens sets no cookie in this mode. |
| Console plugin (`consolePlugin.enabled=true`) | In VirtLens's memory only. The console's proxy sends it with each call. | VirtLens sets no cookie in this mode and the plugin's web server clears cookies before it forwards a call. The console's own cookies are the console's. |
| One kubeconfig (`virtlens serve --kubeconfig <file>`) | In the kubeconfig file on your own computer, and in VirtLens's memory. | VirtLens puts no token in a cookie. |


## What VirtLens writes, and where

`virtlens serve` writes no file. These commands write a file you name: `virtlens export` (the workbook, to a folder or bucket), `virtlens diff` (a comparison workbook) and `virtlens capture` (a recorded bundle). A recorded bundle is sanitised before it is written, and the sanitiser's tests refuse a real address, name or token. The workbook and the CSV exports hold the cluster's inventory: VM, node, namespace and volume names, labels, addresses the cluster reports, and the findings VirtLens derives. They hold no token. Treat them as you treat the cluster's own data.

## What the logs hold

The VirtLens log holds sign-in and sign-out lines with the user name and cluster name, the client address of a sign-in that was rate limited, the reason a sign-in was refused, and a line for each checkup that is started, refused or deleted, with the user name, the namespace and a run number. It holds no token, no kubeconfig and no checkup confirmation text.

The optional console plugin's web server writes an access log to its standard output with the request path and query, which can hold a VM or namespace name, and the client address. The token travels in a header, which that log does not record. This is how the web server's default log format works; it is not tested here.

## The audit log

When the audit log is read for the VM page, VirtLens asks the log store for events about one VM in the last 30 days, with the signed-in person's own token, and shows the user name, user agent, verb and response code the cluster recorded. It stores none of it beyond the answer to that request.

## Questions

To report a privacy problem that is also a security problem, follow [SECURITY.md](SECURITY.md).

## Next steps

- [How VirtLens reads your cluster with your own token](read-only.md)
- [Choose how people sign in to VirtLens on your cluster](sign-in-methods.md)
- [Report a security problem in VirtLens and read its policy](SECURITY.md)
