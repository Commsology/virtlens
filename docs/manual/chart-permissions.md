# See what the VirtLens chart can read and change in a cluster

The chart gives VirtLens almost no rights of its own. Each person's token reads the cluster. This page lists what the chart creates and what VirtLens reads.

![What the VirtLens chart can read and change: a diagram of VirtLens pod, Service account, system: auth-delegator, API server, drawn inside VirtLens, OpenShift cluster.](images/chart-permissions.drawio.svg)

[Download the diagram](images/chart-permissions.drawio.svg) to open and edit it in draw.io.

Bold labels show the one binding. Grey frames show the surrounding context.

1. The pod runs as the service account.
2. The service account has one binding.
3. The API server checks tokens, not impersonation.

## Terms used in this page

- **ClusterRole**: a set of rights that applies in every namespace.
- **ClusterRoleBinding**: the object that gives a ClusterRole to a user, a group or a service account.
- **Service account**: an identity that a pod uses. It is not a person.
- **Verbs**: the actions a right allows. VirtLens uses `get`, `list` and `watch`, which read objects.

## The service account has one right, and VirtLens does not use it

With `route.enabled=true`, the chart creates the service account `virtlens` and one ClusterRoleBinding. It binds that account to the built-in ClusterRole `system:auth-delegator`. The sign-in proxy uses that role to ask the cluster whether a token is valid. The ClusterRoleBinding is named `virtlens-<project>-auth-delegator`.

VirtLens never reads the cluster with the service account's token. It reads with the token of the person who asked. Without `route.enabled`, the chart creates the service account with no binding and does not mount its token into the pod.

To check the account after an install with the route on, run these commands. Each of the three `oc auth can-i` commands answers `no`, and the two listings name only `system:auth-delegator` for the account:

```
oc auth can-i impersonate users --as=system:serviceaccount:virtlens:virtlens
oc auth can-i list virtualmachines.kubevirt.io -A --as=system:serviceaccount:virtlens:virtlens
oc auth can-i list secrets -A --as=system:serviceaccount:virtlens:virtlens
oc get clusterrolebinding -o json | jq -r '.items[] | select(.subjects[]? | .kind=="ServiceAccount" and .name=="virtlens" and .namespace=="virtlens") | .metadata.name + " -> " + .roleRef.name'
oc get rolebinding -A -o json | jq -r '.items[] | select(.subjects[]? | .kind=="ServiceAccount" and .name=="virtlens" and .namespace=="virtlens") | .metadata.namespace + "/" + .metadata.name'
```

The second listing prints nothing: the account has no role binding in any namespace.

## Keep the release namespace to cluster administrators

The release's namespace must be a dedicated namespace that is editable only by cluster administrators. A person with the `edit` or `admin` role there (`view` does not allow this) can exec into the pod and read the tokens of the people who are signed in, or replace the image with one that records them, and so obtain the token of every person who signs in, cluster administrators included. The same people can read the Secrets `virtlens-proxy-cookie`, which holds the key of the proxy's cookie, and `virtlens-oauth-client`. Do not install VirtLens in a namespace that other people or other applications use, and do not bind `edit` or `admin` there to anyone who is not a cluster administrator.

## Every object the chart can create

| Chart value | Objects created |
|---|---|
| none (always) | A `Deployment` named `virtlens` with one pod, a `Service` named `virtlens` and the `ServiceAccount` `virtlens`. |
| `route.enabled` | A `Route`, the `Secret` objects `virtlens-oauth-client` and `virtlens-proxy-cookie` (generated values), a cluster-wide `OAuthClient` named `<release>-<project>` and the `ClusterRoleBinding` for `system:auth-delegator`. The `OAuthClient` asks for the scope `user:full` and shows a consent screen the first time a person signs in. The cluster's service CA also makes the `Secret` `virtlens-tls` for the pod. |
| `consoleLink.enabled` | A `ConsoleLink` in the application menu. |
| `clusters` | A `ConfigMap` named `virtlens-clusters` that lists the clusters. It holds no credential. |
| `consolePlugin.enabled` | The `ConsolePlugin` named `virtlens`, a `Deployment` and a `Service` named `virtlens-console-plugin`, a `ConfigMap` named `virtlens-console-plugin` that holds the plugin's nginx configuration, and a `Service` named `virtlens-console-api`. The cluster's service CA, not the chart, then creates the `Secret` `virtlens-console-plugin-cert` for the plugin's `Service`, because the chart's `Service` asks for it. |
| `consolePlugin.networkPolicy.enabled` (default `true`, with `consolePlugin.enabled`) | A `NetworkPolicy` named `virtlens-console-api` that admits port 8080 of the back end only from the plugin pod, and with `route.enabled` port 8443 only from the router. |
| `consolePlugin.registerWithConsole` | A `NetworkPolicy` and two hook `Job` objects, and three more hook objects that Helm creates before a Job and deletes when it succeeds: a `ServiceAccount`, a `ClusterRole` that may only `get` and `patch` the one Console object named `cluster`, and its `ClusterRoleBinding`. After a Job succeeds those three do not exist. If a Job fails, they stay until the next install, upgrade or uninstall replaces them or you delete them. |
| `scheduledExport.enabled` | The `ServiceAccount` `<release>-export` and a `CronJob`. |
| `scheduledExport.createReadRole` | A `ClusterRole` named `<release>-<project>-report` and a `ClusterRoleBinding` that gives it to the export service account. |

`checkups.enabled` creates no object. [Turn on checkups, the one thing VirtLens writes](run-checkups.md) explains why.

## What VirtLens can read

A person's own token reads the cluster, so each person can read what the cluster lets that person read. This section says which reads the chart's role covers and which it does not.

### The reads that the report role covers

A full-read user may list every kind in the list of this section. Any other user gets the same tables, built from the namespaces and kinds that user may read, and a banner names each refusal with a role that would allow it.

`virtlens rbac` prints a ClusterRole that grants `get`, `list` and `watch` on exactly these kinds. The command builds the list from the same registry that the collector reads, so the role cannot fall behind the program:

```
virtlens rbac
virtlens rbac --name my-report
```

The role is named `virtlens-report` unless you pass `--name`. It grants these kinds, by API group:

- `core`: `events`, `limitranges`, `nodes`, `persistentvolumeclaims`, `persistentvolumes`, `pods`, `resourcequotas`
- `apps`: `controllerrevisions`
- `apps.kio.kasten.io`: `restorepoints`
- `cdi.kubevirt.io`: `cdis`, `dataimportcrons`, `datasources`, `datavolumes`, `storageprofiles`
- `cert-manager.io`: `certificates`
- `config.kio.kasten.io`: `policies`
- `config.openshift.io`: `clusterversions`, `consoles`, `infrastructures`
- `export.kubevirt.io`: `virtualmachineexports`
- `fence-agents-remediation.medik8s.io`: `fenceagentsremediationtemplates`
- `forklift.konveyor.io`: `forkliftcontrollers`, `migrations`, `plans`, `providers`
- `groupsnapshot.storage.k8s.io`: `volumegroupsnapshotcontents`, `volumegroupsnapshots`
- `groupsnapshot.storage.openshift.io`: `volumegroupsnapshotcontents`, `volumegroupsnapshots`
- `hco.kubevirt.io`: `hyperconvergeds`
- `hostpathprovisioner.kubevirt.io`: `hostpathprovisioners`
- `instancetype.kubevirt.io`: `virtualmachineclusterinstancetypes`, `virtualmachineclusterpreferences`, `virtualmachineinstancetypes`, `virtualmachinepreferences`
- `k8s.cni.cncf.io`: `multi-networkpolicies`, `network-attachment-definitions`
- `k8s.ovn.org`: `clusteruserdefinednetworks`, `userdefinednetworks`
- `kubevirt.io`: `kubevirts`, `virtualmachineinstancemigrations`, `virtualmachineinstances`, `virtualmachines`
- `machine.openshift.io`: `machinehealthchecks`
- `networkaddonsoperator.network.kubevirt.io`: `networkaddonsconfigs`
- `networking.k8s.io`: `networkpolicies`
- `nmstate.io`: `nmstates`, `nodenetworkconfigurationenactments`, `nodenetworkconfigurationpolicies`, `nodenetworkstates`
- `nodemaintenance.medik8s.io`: `nodemaintenances`
- `oadp.openshift.io`: `dataprotectionapplications`
- `operator.openshift.io`: `kubedeschedulers`, `networks`
- `operators.coreos.com`: `clusterserviceversions`
- `ramendr.openshift.io`: `volumereplicationgroups`
- `rbac.authorization.k8s.io`: `clusterrolebindings`, `clusterroles`, `rolebindings`, `roles`
- `remediation.medik8s.io`: `nodehealthchecks`
- `replication.storage.openshift.io`: `volumegroupreplicationclasses`, `volumegroupreplications`, `volumereplicationclasses`, `volumereplications`
- `self-node-remediation.medik8s.io`: `selfnoderemediationtemplates`
- `snapshot.kubevirt.io`: `virtualmachinerestores`, `virtualmachinesnapshotcontents`, `virtualmachinesnapshots`
- `snapshot.storage.k8s.io`: `volumesnapshotclasses`, `volumesnapshotcontents`, `volumesnapshots`
- `ssp.kubevirt.io`: `ssps`
- `storage.k8s.io`: `storageclasses`
- `template.openshift.io`: `templates`
- `velero.io`: `backups`, `schedules`

The role holds no right on Secrets, and no verb other than `get`, `list` and `watch`. The group `core` is the cluster's core API group. VirtLens does not read a Secret anywhere: expiry dates for certificates that live in Secrets show as not known instead.

### The reads and writes that the role does not cover

The chart role is bound only to the scheduled export's service account, when you ask for it. It does not cover the calls in the next table. VirtLens makes each of them with the signed-in person's own token, so the person needs the right, and the chart gives nobody that right.

| What VirtLens does | Used for | The person needs |
|---|---|---|
| Creates a `SelfSubjectReview` | Learning who a token belongs to when someone signs in | The right to create `selfsubjectreviews`. Most signed-in users have it. |
| Creates `SelfSubjectAccessReview` objects | The full-read check, and the check for the right to read cluster metrics. Nothing is stored. | The right to create `selfsubjectaccessreviews`. Most signed-in users have it. |
| Lists `projects` (OpenShift) or `namespaces` (plain Kubernetes) | Finding the namespaces of a person who is not a full-read user | The right to list them. A person sees only their own projects. |
| Reads `virtualmachineinstances/guestosinfo`, `filesystemlist` and `userlist` | The guest agent's answers | The right to `get` these subresources of `virtualmachineinstances` |
| Reads `virtualmachines/objectgraph` | The cluster's own dependency graph, when the cluster serves it | The right to `get` it in the group `subresources.kubevirt.io` |
| Reads `pods/log` | The logs in a diagnostics bundle | The right to `get` `pods/log` in the VM's namespace |
| Reads the `thanos-querier` `Route` in `openshift-monitoring` | Finding Prometheus when VirtLens runs outside a pod | The right to `get` routes in that namespace |
| Reads the API's discovery documents, `/api/<version>` and `/apis/<group>/<version>` | Finding which kinds the cluster serves | Nothing extra. Most signed-in users have it through the `system:discovery` role. |
| Reads the `ConfigMap` `cluster-monitoring-config` in `openshift-monitoring` | Saying whether Prometheus keeps its data on storage | The right to `get` that one object |
| Asks the Thanos querier, with a check of `prometheuses/api` | Metrics | `cluster-monitoring-view` for the whole cluster, or `view` in the namespaces |
| Asks the LokiStack gateway | Who did what, in the activity list | A role that lets the person read the audit log |
| Reads `serviceaccounts`, `roles` and `rolebindings` in the namespace of a checkup | Telling the person what a checkup needs, before it runs | The right to read them. When the person cannot, the answer is not known and the run goes on. |
| Creates and deletes a `ConfigMap` and a `Job` in one namespace | A checkup. Only with `checkups.enabled`. | The right to create and delete them there |
| Reads `configmaps` and `jobs` | The Checkups table | The right to list them. `virtlens rbac --include-checkups` adds them to the report role. |

Each call in this table uses the person's token and the person's rights, not the report role.

## Bind the role to the people who need a full read

A user who may list every kind in that list shares one inventory snapshot with the other full-read users, so the cluster is read once and not once per person. Any other user gets a snapshot of their own, which costs several times as many calls to the API. To make a group of administrators full-read users, apply the output of `virtlens rbac` and bind the role to the group. That the role makes a user full-read follows from the role listing every kind the check asks about. It was not tried on a cluster.

## Next steps

- [Choose how people sign in to VirtLens on your cluster](sign-in-methods.md)
- [Export the VirtLens inventory to a file on a schedule](scheduled-export.md)
