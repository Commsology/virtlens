# Install, upgrade and remove VirtLens with Helm

Install VirtLens on an OpenShift cluster with its Helm chart, choose the values that matter, and later upgrade or remove it. VirtLens runs as one pod.

![Install, upgrade and remove VirtLens with Helm: a diagram of Helm, Release virtlens, Service account, Route, drawn inside Your workstation, OpenShift cluster.](images/install-with-helm.drawio.svg)

[Download the diagram](images/install-with-helm.drawio.svg) to open and edit it in draw.io.

Bold labels show what the chart creates. Grey frames show the surrounding context.

1. Release virtlens runs the VirtLens pod.
2. Service account.
3. Route.

## Terms used in this page

- **Helm chart**: a package of Kubernetes object templates. `helm install` fills the templates with values and creates the objects.
- **Release**: one installation of a chart under a name. This page uses the release name `virtlens` in the project `virtlens`.
- **Sign-in proxy**: the `ose-oauth-proxy` container that runs next to VirtLens in the same pod. It signs people in through the cluster's own OAuth server and passes each person's token to VirtLens.
- **Route**: an OpenShift object that gives a service a web address outside the cluster.
- **Full-read user**: a user who may list every kind of object that VirtLens reads. Full-read users share one inventory snapshot. [How VirtLens reads your cluster with your own token](read-only.md) explains this.

## What you need

- An OpenShift cluster with OpenShift Virtualization, or a Kubernetes cluster at version 1.28 or later. The chart sets `kubeVersion` to 1.28 or later.
- Helm 3 and a clone of the VirtLens repository, which holds the chart in `deploy/helm/virtlens`. [Start VirtLens and sign in to a cluster or the demo](getting-started.md#before-you-begin) shows how to get the source and clone it.
- A cluster administrator for the install, when you turn on `route.enabled`. The chart then creates an `OAuthClient`, which is a cluster-wide object.
- The VirtLens image in a registry that the cluster can pull from. The chart pulls the repository named in `image.repository` at the chart's own version, unless you set `image.tag`.

## Step 1: Build and push the image

The repository holds the commands that build the image and push it. Push it to a registry of your own, where `<your-registry>/virtlens` stands for the repository you can push to. Run the commands once for each version:

```
make image VERSION=0.1.0 IMAGE=<your-registry>/virtlens
podman manifest push --all <your-registry>/virtlens:0.1.0 docker://<your-registry>/virtlens:0.1.0
```

If the registry is private, create a pull secret in the project and name it in `imagePullSecrets`. Without it the pod stays in `ImagePullBackOff`. The same value covers the console plugin, the export job and the console registration jobs.

## Step 2: Install with the sign-in proxy

The release's namespace must be a dedicated namespace that is editable only by cluster administrators. A person with the `edit` or `admin` role there (`view` does not allow this) can exec into the pod and read the tokens of the people who are signed in, or replace the image with one that records them, and so obtain the token of every person who signs in, cluster administrators included. The same people can read the Secrets `virtlens-proxy-cookie`, which holds the key of the proxy's cookie, and `virtlens-oauth-client`. Do not install VirtLens in a namespace that other people or other applications use, and do not bind `edit` or `admin` there to anyone who is not a cluster administrator. The project that Step 2 creates is that namespace.

Create the project and install the chart with the route on:

```
oc new-project virtlens
helm install virtlens deploy/helm/virtlens -n virtlens \
  --set image.repository=<your-registry>/virtlens \
  --set route.enabled=true --set consoleLink.enabled=true
```

The `image.repository` value tells the pod to pull from the registry you pushed to. With `route.enabled=true` the chart creates a Route and puts the sign-in proxy in the pod. People open the route, sign in with their cluster account and see what that account may read. The `consoleLink.enabled` value adds a VirtLens entry to the console's application menu.

The Route needs a host. The chart reads the cluster's ingress domain and uses `virtlens-<project>.<apps domain>`. When the chart cannot read the domain, for example with `helm template`, set `route.host`. The sign-in client's redirect address is fixed to that host, so a changed host needs an upgrade.

Without `route.enabled`, the chart creates only a Service. That Service answers callers that send `Authorization: Bearer <token>`. [Choose how people sign in to VirtLens on your cluster](sign-in-methods.md) lists the other ways.

## Values that matter

The values are in `deploy/helm/virtlens/values.yaml`. These are the ones most installs look at. Every default is the value in that file.

| Value | Default | What it does |
|---|---|---|
| `image.repository` | the chart's image repository | Where the pod pulls VirtLens from. |
| `image.tag` | empty | Empty means the chart's `appVersion`. |
| `imagePullSecrets` | none | Pull secrets for a private registry. |
| `route.enabled` | `false` | Creates the Route and the sign-in proxy. Needs OpenShift. |
| `route.host` | empty | The Route's host. Empty reads the cluster's ingress domain. |
| `consoleLink.enabled` | `false` | Adds an entry to the console's application menu. Needs `route.enabled`. |
| `refreshInterval` | `60s` | How often a snapshot that people are using is read again. |
| `apiTimeout` | `60s` | How long one read of the cluster may take. |
| `goMemLimit` | `1100MiB` | Go's soft memory limit. It is set to less than the pod's memory limit so that the garbage collector works harder before the kernel stops the pod. |
| `consoleLink.text` | `VirtLens` | The text of the application menu entry. |
| `consoleLink.section` | `Virtualization` | The menu section the entry goes in. |
| `proxy.scope` | `user:full` | The OAuth scope the sign-in proxy asks for. VirtLens reads with the person's token, so it needs the person's full rights. A service account cannot be given this scope, which is why the chart creates a cluster-wide `OAuthClient`. |
| `proxy.cookieExpire` | `8h` | How long the sign-in cookie lasts from sign-in, as a duration such as `8h`. The proxy's own default is 168 hours. The token inside is valid only for the access-token lifetime of the cluster's OAuth server, so a longer cookie life gives no longer sign-in. |
| `proxy.cookieSecret` | empty | The key of the sign-in cookie. Leave it empty and the chart makes one at the first install and keeps it on every upgrade. Set it only to choose your own, of 16, 24 or 32 characters; it then overrides the kept one, and changing it signs everyone out once. Pass it from a secret store, not from a file in a repository. |
| `proxy.image.tag` | `v4.21` | The sign-in proxy image's tag. `proxy.image.digest` pins the image by its digest as well. |
| `service.port` | `8080` | The port of the Service. |
| `nodeSelector` | none | Node labels that the pod must match. |
| `tolerations` | none | Taints that the pod tolerates. |
| `clusters` | none | Several clusters in one VirtLens. [Choose how people sign in to VirtLens on your cluster](sign-in-methods.md) describes it. |

The limits on people and memory have their own page: [Set memory, session and rate limits for VirtLens](limits-and-sizing.md).

Why one replica: each pod holds its own inventory snapshots in memory and derives its CSRF tokens from a secret that only that pod knows. The chart sets the Deployment to one replica with the `Recreate` strategy, so an upgrade stops the old pod before it starts the new one.

## Step 3: Check the install

1. Look at the pod: run `oc -n virtlens get pods`. With the route on, the pod shows two containers, `virtlens` and `oauth-proxy`, both ready.
2. Open the route. Run `oc -n virtlens get route virtlens` to read its host.
3. Sign in. The first sign-in shows the cluster's consent screen for the VirtLens client.

An install with the route and the console link started one pod with both containers running. A person who signed in through the browser saw the same VMs that `oc get vm -A` listed for them.

## Other values

The chart also passes these settings to VirtLens. Each is described on the page that uses it:

- `prometheus.url`, `prometheus.tenancyUrl`, `prometheus.metricsTimeout`, `prometheus.metricsNamespaces`, `prometheus.usageTtl` and `prometheus.usageTimeout` set where and how VirtLens reads metrics. [Connect VirtLens to Prometheus and check its history](metrics-history.md) explains them.
- `loki.url` sets where VirtLens reads the audit log. [Use the object graph and the audit log in VirtLens](optional-sources.md) explains it.
- `migrationCheckMemoryMiB` caps the memory of uploaded RVTools files.
- `rightSizing.cpuPercent`, `rightSizing.memoryPercent`, `rightSizing.stoppedDays`, `rightSizing.windowDays` and `rightSizing.minDataDays` set the thresholds of the right-sizing report.
- `capacity.cpuRatio`, `capacity.vcpus` and `capacity.memoryGiB` set the capacity report's counting.
- `showback.currency`, `showback.vcpuRate`, `showback.memoryRate` and `showback.storageRate` set the default rates of the showback report.
- `siteRules.configMap` and `siteRules.key` name an existing ConfigMap that holds site-written health checks.

## Install on plain Kubernetes

Plain Kubernetes has no Route, no OAuth server and no console. Apply the manifest from the repository and put an HTTPS ingress in front of the Service:

```
kubectl create namespace virtlens
kubectl apply -n virtlens -f deploy/kubernetes/virtlens.yaml
```

First edit the manifest: set `--allowed-api-hosts` to your API server as `host:port` (VirtLens refuses to start on the pod network without it) and set the image tag to the release you install, for example `v1.0.0`. People sign in on VirtLens's own page. The sign-in cookie is marked Secure, so a browser does not keep it over plain HTTP. The plain manifests do not include the scheduled export or the console plugin. Check it with `kubectl -n virtlens get pods`: the pod `virtlens-` followed by a suffix has `STATUS` `Running`.

## Upgrade

Run `helm upgrade` with the new chart, the new image tag and the same `--set` options as the install:

```
helm upgrade virtlens deploy/helm/virtlens -n virtlens \
  --set image.repository=<your-registry>/virtlens \
  --set route.enabled=true --set consoleLink.enabled=true
```

To check the upgrade, run `oc -n virtlens rollout status deploy/virtlens`. It returns when the new pod is ready, and `oc -n virtlens get pods` then lists one pod with every container ready.

An upgrade keeps the two generated secrets, the proxy's cookie key and the OAuth client secret. The chart reads them from the cluster and writes them back unchanged. VirtLens keeps sessions and inventory snapshots only in memory, so an upgrade ends every sign-in made on VirtLens's own page, and the next page load reads the cluster again.

What people see after an upgrade depends on how they signed in. Behind the sign-in proxy, the proxy's cookie stays valid because its key is kept, so people stay signed in. If the key is lost or changed (a reinstall, `helm template` piped to `oc apply`, or a new `proxy.cookieSecret`), the proxy refuses every open cookie. The page then shows "Your sign-in ended. Sign in again." with a button that goes to sign-in. The console plugin shows the same sentence and button when the console's sign-in ends. Nobody sees "HTTP 403".

Two upgrades need a step first:

- Before you turn `consolePlugin.enabled` off, remove the plugin from the console's list. [Add the VirtLens section to the OpenShift console](console-plugin.md) shows how.
- After you change `route.host`, sign in again. The OAuth client's redirect address changes with it.

## Remove VirtLens

Remove the release and the project:

```
helm uninstall virtlens -n virtlens
oc delete project virtlens
```

`helm uninstall` removes every object that the chart created, including the cluster-wide `ClusterRoleBinding`, `OAuthClient` and `ConsoleLink`. To check, run `oc get oauthclient virtlens-virtlens`: the cluster answers that it was not found. The project is gone when `oc get project virtlens` answers the same.

### Sign-in tokens that stay behind

The cluster's OAuth server, not the chart, creates the sign-in tokens and consent records that people's sign-ins made, so `helm uninstall` leaves them. It leaves the access tokens and consent records of those sign-ins. They belong to the `OAuthClient` that the chart made. That client is named `<release name>-<project name>`, which is `virtlens-virtlens` for the install in this page. The first command lists them. The second command deletes what the first command lists:

```
oc get oauthaccesstokens,oauthclientauthorizations -o json | jq -r '.items[] | select(.clientName=="virtlens-virtlens") | .kind + "/" + .metadata.name'
oc get oauthaccesstokens,oauthclientauthorizations -o json | jq -r '.items[] | select(.clientName=="virtlens-virtlens") | .kind + "/" + .metadata.name' | xargs -r oc delete
```

Both commands ask the cluster for every access token and consent record, and keep the ones whose `clientName` is `virtlens-virtlens`. The `jq` tool does the filtering, and `oc delete` removes each name that the filter prints.

### The console plugin's entry

The uninstall treats the console plugin's entry in the console's plugin list differently in each case:

- With `consolePlugin.registerWithConsole` set to `true`, the uninstall runs a Job that removes the entry. If that Job fails, the uninstall stops with an error and leaves the release. [Add the VirtLens section to the OpenShift console](console-plugin.md) says how to get out.
- With `consolePlugin.registerWithConsole` set to `false`, the uninstall does not touch the list. You remove the entry yourself with the command in that page, before or after the uninstall. Until you do, the console lists a plugin that is gone.

## Next steps

- [See what the VirtLens chart can read and change in a cluster](chart-permissions.md)
- [Choose how people sign in to VirtLens on your cluster](sign-in-methods.md)
- [Fix a VirtLens problem by its symptom](troubleshooting.md)
