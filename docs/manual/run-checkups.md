# Turn on checkups, the one thing VirtLens writes

Checkups let signed-in people run KubeVirt's network latency and storage checkups from VirtLens. They are off by default and are the one feature that writes.

![Turn on checkups, the one thing VirtLens writes: a diagram of --enable- checkups, Checkup, Checkup result, drawn inside VirtLens, OpenShift cluster.](images/run-checkups.drawio.svg)

[Download the diagram](images/run-checkups.drawio.svg) to open and edit it in draw.io.

Bold labels show what checkups write. Grey frames show the surrounding context.

1. The flag turns checkups on.
2. A checkup runs in the cluster.
3. The result is the only object VirtLens writes.

## Terms used in this page

- **Checkup**: a test that KubeVirt ships as a container image. A checkup creates its own temporary VMs, measures something and writes the result.
- **Job**: a Kubernetes object that runs a pod until it finishes.
- **ConfigMap**: a Kubernetes object that holds small pieces of data. A checkup writes its result into one.
- **Run**: one start of a checkup. VirtLens gives each run an identifier.

## What a checkup creates

Without `--enable-checkups`, VirtLens accepts no request that can create anything. With it, a signed-in person can start a checkup from the Checkups page. VirtLens does this with that person's own token:

1. It creates one ConfigMap and one Job in the namespace the person names.
2. The Job runs a pod from the checkup image under a service account that the namespace must already hold. The checkup pod creates and removes its own VMs.
3. The result appears in the ConfigMap. VirtLens reads it into the Checkups table.

To check a run, list what it made with `oc -n <namespace> get configmap,job`, where `<namespace>` is the namespace you typed. The list holds one Job and one ConfigMap that VirtLens named.

VirtLens makes no ServiceAccount, Role or RoleBinding, and the chart makes none for it. Whoever may create roles applies the YAML instead. When a namespace lacks the service account or its roles, the Run dialog says which are missing, shows the YAML to apply, and creates nothing. The two service accounts are `vm-latency-checkup-sa` and `storage-checkup-sa`. The storage checkup also needs a cluster administrator to bind its service account to `cluster-reader`, which VirtLens cannot check.

The person needs the right to create and delete ConfigMaps and Jobs in the namespace. The cluster answers if the person does not have it.

## Turn it on

Set `checkups.enabled=true`. Set the two images to the ones your OpenShift Virtualization ships:

```
helm upgrade --install virtlens deploy/helm/virtlens -n virtlens \
  --set route.enabled=true \
  --set checkups.enabled=true \
  --set checkups.images.networkLatency=<network latency checkup image> \
  --set checkups.images.storage=<storage checkup image>
```

The person's token has to reach VirtLens through the sign-in proxy (`route.enabled`) or the console plugin. A VirtLens that serves several clusters does not offer checkups. The table lists the values:

| Value | Default | What it does |
|---|---|---|
| `checkups.enabled` | `false` | Turns the feature on. Without it VirtLens accepts no request that writes. |
| `checkups.images.networkLatency` | empty | The network latency checkup image. Empty uses VirtLens's default, which names an OpenShift Virtualization 4.21 image. |
| `checkups.images.storage` | empty | The storage checkup image. Empty uses a default that names a 4.19 image. |
| `checkups.namespaces` | none | When set, the only namespaces where a checkup may run. |
| `checkups.maxActive` | `4` | The most runs at once across all people. |
| `checkups.startsPerMinute` | `3` | The most runs one person may start in a minute. |

A cluster on another OpenShift Virtualization version needs both images set to its own. The ClusterServiceVersion of OpenShift Virtualization lists them as related images. Check the image names against that list before you start a checkup.

## The limits VirtLens keeps

- VirtLens refuses a namespace that is `default`, `openshift`, starts with `kube-` or `openshift-`, or that the person cannot read.
- One run at a time in a namespace.
- The image, the command and the service account come from VirtLens's own settings and code, never from the request.
- The person types the namespace to confirm. The server also checks a confirmation that it issued and accepts once.
- VirtLens writes a log line for each start, delete and refusal with the person's name, namespace, run identifier, kind and image, and never a token.
- The one code path that writes can create a ConfigMap and a Job, and delete only objects whose names VirtLens made, in the one namespace of the call. A test fails if any other source file can write.

## Clean up

The Job removes itself one day after it finishes, and it stops after its timeout plus five minutes. The checkup removes the VMs it made. The ConfigMap, which holds the result, stays until you delete the run. To delete one, choose "Delete a run" on the Checkups page. VirtLens deletes only the ConfigMap and Job that it made for that run, refuses a run that is still going, and cannot delete a checkup that someone else started. A checkup you started by hand, with `oc`, stays until you delete it by hand.

## Next steps

- [See what the VirtLens chart can read and change in a cluster](chart-permissions.md)
- [Fix a VirtLens problem by its symptom](troubleshooting.md)
