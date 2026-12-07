# VirtLens

VirtLens is a read-only inventory, health and reporting tool for OpenShift Virtualization. It does for a KubeVirt estate what RVTools does for vSphere. It lists every VM, node, disk, network and snapshot in tables that you can filter and export. It also shows a dashboard, health checks with fixes, topology drawings and the reports that a VMware administrator expects.

![The VirtLens dashboard, showing VM and node counts, a health warning and charts of VMs by status and by node.](docs/manual/images/first-sign-in-dashboard.png)

VirtLens is one Go program with one back end and two front ends. The standalone web interface uses the Carbon design system. It runs on a laptop or in the cluster and can cover several clusters. The console plugin adds VirtLens pages to the OpenShift web console for administrators.

VirtLens makes every request to the cluster with the signed-in person's own token. It never creates, changes or deletes a cluster object. The one exception is the optional checkups feature, which is off unless an administrator starts VirtLens with `--enable-checkups`.

VirtLens is not an IBM product. It is not supported by IBM or by Red Hat.

## Status

Feature-complete, not yet released. VirtLens reads a live cluster with the signed-in person's own token. It has been run against one lab cluster, which ran OpenShift 4.21 on IBM Cloud. These things are not yet shown: a 10,000-VM export, right-sizing and 30-day availability on a cluster that holds that much metric history, and a signed release. There are no published images or release files yet.

## Requirements

To build from source you need:

- Git and `make`.
- Go. The version is in `go.mod`.
- Node.js and npm, to build the web interface. The packages are in `web/package.json`.

To run VirtLens against a cluster you need an OpenShift Virtualization cluster or a Kubernetes cluster at version 1.28 or later, and an account on it that can read the objects you want to see.

To install with Helm you also need Helm 3, a tool to build container images (the commands use Podman), and a registry that the cluster can pull from.

## Build from source

```
git clone https://github.com/commsology/virtlens.git
cd virtlens
make build
./virtlens version
```

`make build` builds the web interface and then the `virtlens` program, which has the web interface inside it. The last command prints the version.

To run the tests, run `make test`.

## Run the demo

Demo mode serves a made-up cluster and needs no cluster and no sign-in:

```
./virtlens serve --demo
```

Open `http://localhost:8080` in a browser. Press Ctrl+C to stop. To see a real cluster, start with `./virtlens serve --login` and sign in with a token or a kubeconfig. The manual describes each sign-in method.

## Install with Helm

The chart is in `deploy/helm/virtlens`. No image is published, so you build one and push it to your own registry first:

```
make image VERSION=0.1.0 IMAGE=<your-registry>/virtlens
podman manifest push --all <your-registry>/virtlens:0.1.0 docker://<your-registry>/virtlens:0.1.0
```

Then install the chart with the sign-in proxy and a route:

```
oc new-project virtlens
helm install virtlens deploy/helm/virtlens -n virtlens \
  --set image.repository=<your-registry>/virtlens \
  --set route.enabled=true
```

Install into a dedicated namespace that only cluster administrators can edit. The manual page "Install, upgrade and remove VirtLens with Helm" lists every value, what the chart creates and how to upgrade or remove it.

## Manual

The user manual is at <https://www.commsology.com/tools/virtlens/>. Its source is in `docs/manual`.

## Security and privacy

`SECURITY.md` says how to report a vulnerability. `PRIVACY.md` says what VirtLens keeps and what it sends. Third-party licences are in `docs/manual/notices.md`.

## Licence

Apache License 2.0. See `LICENSE`.

## Contributions

This repository is published from a private source repository, and each publish replaces its files. Pull requests and issues are not accepted here. To contact the author, use the contact details on <https://www.commsology.com>.
