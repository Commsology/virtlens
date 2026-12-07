# Installing VirtLens

## On OpenShift, with the Helm chart

Build and push the image (once per version):

```
make image VERSION=0.1.0
podman manifest push --all ghcr.io/neil1taylor/virtlens:0.1.0 docker://ghcr.io/neil1taylor/virtlens:0.1.0
make console-plugin-image VERSION=0.1.0   # only for the console plugin
podman manifest push --all ghcr.io/neil1taylor/virtlens-console-plugin:0.1.0 docker://ghcr.io/neil1taylor/virtlens-console-plugin:0.1.0
```

If the registry is private, create a pull secret in the project and pass `--set 'imagePullSecrets[0].name=<secret>'`.

Install with the standalone route, the sign-in proxy and a link in the console's application menu:

```
oc new-project virtlens
helm install virtlens deploy/helm/virtlens -n virtlens \
  --set route.enabled=true --set consoleLink.enabled=true
```

Without `route.enabled`, only a Service is created. It answers callers that send `Authorization: Bearer <token>`. Settings (refresh interval, API timeout, rate limits, memory) are in `deploy/helm/virtlens/values.yaml`.

What the install creates: a Deployment of one pod and a Service; with the route on, also a ServiceAccount bound only to the built-in `system:auth-delegator` ClusterRole, two Secrets generated at install (the proxy's cookie key and its OAuth client secret), a cluster-scoped `OAuthClient` (consent screen on first sign-in, redirect address pinned to the route), a Route and optionally a ConsoleLink. The route needs a host: the chart reads the cluster's ingress domain, or set `--set route.host=...`. Installing with the route needs cluster-admin because of the OAuthClient. Without the route the service account has no binding and no mounted token.

Metrics: VirtLens asks Prometheus (the Thanos querier) with each user's own token and never with the service account. A user bound to `cluster-monitoring-view` is answered for the whole cluster; any other user is answered for the namespaces where they have the `view` role. A user with neither sees dashes in the metric columns and the reason. The chart mounts the cluster's service CA (`openshift-service-ca.crt`) so the pod can verify the querier's certificate.

The VirtLens section in the OpenShift console: build the plugin image and add `--set consolePlugin.enabled=true` (see `deploy/helm/virtlens/README.md`, "The console plugin"). It is off by default.

Uninstall:

```
helm uninstall virtlens -n virtlens
oc delete project virtlens
```

`helm uninstall` removes every object the chart created, including the cluster-scoped ClusterRoleBinding, OAuthClient and ConsoleLink. OAuth access tokens and consent records made when people signed in belong to the OAuth server and may remain; the proving run lists and removes them (`tools/proving-run-t06.md`, step 6).

## On plain Kubernetes

```
kubectl create namespace virtlens
kubectl apply -n virtlens -f deploy/kubernetes/virtlens.yaml
```

First edit the manifest: set `--allowed-api-hosts` to your API server as `host:port`, without which VirtLens refuses to start, and set the image tag to the release you install. People sign in on VirtLens's own page. Put an HTTPS ingress in front: the sign-in cookie is Secure and is not kept over plain HTTP. Limit the pod's egress to your API server. Remove with `kubectl delete -n virtlens -f deploy/kubernetes/virtlens.yaml`.

## Scheduled export

An optional CronJob writes the workbook to a volume claim or an S3-compatible bucket on a schedule. It reads the cluster with its own service account, which holds no right until you bind a read role (`virtlens rbac` prints a least-privilege one). The settings, the Secret for the bucket keys and the role are described in `deploy/helm/virtlens/README.md`. The plain Kubernetes manifests do not include it.

## Checks that run without a cluster

`go test ./internal/chart` runs `helm lint` and `helm template` and checks the rendered objects: the service account's only binding is `system:auth-delegator`, nothing grants impersonation, the cookie secret differs on every install, every container is non-root with a read-only root file system, the OAuth client is pinned to the route, and the images are pinned. For the scheduled export it checks that the CronJob names a Secret and holds no credential, and that the read role holds only get, list and watch on the kinds in the registry. It needs `helm` on the path.
