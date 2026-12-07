# Download a diagnostics bundle for a VM or node in VirtLens

A diagnostics bundle is a `.tar.gz` file of the objects, conditions, events, migrations, findings and recent logs of one VM or one node.

![Download a diagnostics bundle for a VM or node: a diagram of VM or node page, Diagnostics bundle, Logs and events, drawn inside VirtLens, OpenShift cluster.](images/diagnostics-bundle.drawio.svg)

[Download the diagram](images/diagnostics-bundle.drawio.svg) to open and edit it in draw.io.

Bold labels show what you use. Grey frames show the surrounding context.

1. The page of one VM or node.
2. The bundle holds its logs and events.

Read the bundle before you send it on.

## Terms used in this page

- **Bundle**: the `.tar.gz` file that VirtLens builds for one VM or one node.
- **Manifest**: the file `manifest.json` in the bundle. It lists every part of the bundle and says whether each part was included, partly included or not known, with the reason.
- **Launcher pod**: the pod that runs one VM's instance. Its `compute` container holds the log of the VM's QEMU process.
- **virt-handler**: the KubeVirt agent that runs on each node. Its log is the node's part of the bundle.

## Download a bundle

For a VM, open the VM's page and choose "Download diagnostics". For a node, open the Nodes table and choose the download button in the node's name cell. The file is named `virtlens-diagnostics-vm-<namespace>-<name>.tar.gz` or `virtlens-diagnostics-node-<name>.tar.gz`. A bundle is built as it is sent. If a build fails part way, the archive ends without its manifest.

The page warns "Logs and events can hold sensitive data. Read the bundle before you send it on." Open the files and check them before you share the bundle.

## What a VM bundle holds

| File | What it holds |
| --- | --- |
| `objects/virtualmachine.json` | The VM, without cloud-init or sysprep content. |
| `objects/virtualmachineinstance.json` | The running instance. |
| `objects/launcher-pods.json` | The launcher pods, reduced to name, node, phase and readiness. |
| `objects/persistentvolumeclaims.json` | The claims the VM mounts. |
| `objects/datavolumes.json` | The data volumes the VM mounts or creates. |
| `objects/migrations.json` | The live migrations of the VM that the cluster still holds. |
| `objects/node.json` | The node the VM runs on. |
| `conditions.json` | The conditions of the VM and of its instance. |
| `events.json` | Events about the VM, its instance, its migrations, its launcher pods and its claims, from the last 24 hours that the cluster still held. |
| `findings.json` | The health findings about the VM and its node. |
| `logs/` | The end of the launcher pod's `compute` log. |

## What a node bundle holds

| File | What it holds |
| --- | --- |
| `objects/node.json` | The node. |
| `objects/virt-handler-pods.json` | The virt-handler pods on the node, reduced to name, phase and readiness. |
| `objects/pods.json` | Every pod on the node that you may read, reduced to name, phase and readiness. |
| `objects/virtualmachineinstances.json` | The instances that run on the node, without cloud-init or sysprep content. |
| `objects/migrations.json` | The live migrations that name the node as source or target. |
| `conditions.json` | The conditions of the node. |
| `events.json` | Events about the node. |
| `findings.json` | The health findings about the node. |
| `logs/` | The end of the virt-handler log. |

## What a bundle never holds

A bundle never holds a Secret, the data of a ConfigMap, cloud-init or sysprep content, the environment of a pod, or the user names of a guest.

## What you may see

VirtLens builds the bundle from the snapshot that your own account may read, and reads logs with your own token. Your account needs the right to `get` `pods/log` in the VM's namespace for the logs. Without it, the bundle is built without them, and the manifest says that the part is not known and why. An object that you may not read gives the same answer as an object that does not exist, "No such VM." or "No such node."

A log keeps its last 1 000 lines, within the limit for one file. A line longer than 64 KiB is cut, and the manifest notes either cut. A bundle reads the logs of at most four pods. A bundle holds at most 100 files, 4 MiB for one file and 32 MiB in all before compression.

A server that runs on demo or recorded data has no cluster to read logs from, so its bundles have no logs, and the manifest says so.

Two bundles are built at the same time at most. A third request is told "Other diagnostics bundles are being built. Try again in a few seconds." A bundle takes at most two minutes to build and send.

## Read why a part is missing

The manifest gives a reason for each part that is not in the bundle. [Find why VirtLens shows Not known or a dash in a cell](troubleshoot-not-known.md#the-diagnostics-bundle) explains each reason and what to do.

## Next steps

- [See what the VirtLens chart can read and change in a cluster](chart-permissions.md)
- [Fix a VirtLens problem by its symptom](troubleshooting.md)
