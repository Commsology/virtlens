# Add the VirtLens section to the OpenShift console

The console plugin adds a VirtLens section, and a tab on VM and node pages, to the OpenShift console. An administrator adds its name to a list to show it.

![Add the VirtLens section to the OpenShift console: a diagram of Console, VirtLens plugin, VirtLens back end, drawn inside OpenShift console, VirtLens.](images/console-plugin.drawio.svg)

[Download the diagram](images/console-plugin.drawio.svg) to open and edit it in draw.io.

Bold labels show the plugin path. Grey frames show the surrounding context.

1. The console loads the plugin.
2. The plugin shows the VirtLens section.
3. The plugin calls the VirtLens back end.

## Terms used in this page

- **Console plugin**: a set of pages that the OpenShift console loads from another pod. VirtLens's plugin is served by its own small nginx pod.
- **ConsolePlugin**: the cluster object that tells the console where a plugin is. The chart creates one named `virtlens`.
- **Plugin list**: the `spec.plugins` field of the console operator's `Console` object named `cluster`. The console shows a plugin only when the plugin's name is in this list. The list is for the whole cluster.
- **Console proxy**: the part of the console that forwards a call to the plugin pod with the signed-in person's token.

## What the plugin shows

The plugin adds a VirtLens section under Virtualization, and under the Administrator perspective after Workloads. It lists every table that VirtLens has, with search, filters, sorting, paging and a column chooser, plus health and reports. A chooser beside the table lists Health and the tables under five groups: Inventory, Storage, Network, Platform and Reports. A narrow window shows the chooser as a list before the table. The search box at the top of each page searches every table at once. Each table has a Saved views menu in its toolbar. One Export menu at the top of each page saves the workbook, the workbook in the RVTools layout, a report (HTML, JSON, Ansible or PDF) and the open table as CSV. It adds a VirtLens tab to the console's VM page and Node page, each with a button that saves the diagnostics bundle,, and a findings card on a VirtLens tab of Home, Overview. The plugin holds no tables of its own. The tables and their columns come from the back end.

The plugin does not show topology, several clusters, the RVTools file match or the workbook comparison. Those stay in the standalone interface. The chart refuses to combine `consolePlugin.enabled` with `clusters`.

## Step 1: Install the plugin

Build the plugin image and push it to your registry, as the install page shows for the main image, then turn the plugin on with `consolePlugin.image.repository` set to the repository you pushed to:

```
make console-plugin-image VERSION=0.1.0 PLUGIN_IMAGE=<your-registry>/virtlens-console-plugin
podman manifest push --all <your-registry>/virtlens-console-plugin:0.1.0 docker://<your-registry>/virtlens-console-plugin:0.1.0
helm upgrade --install virtlens deploy/helm/virtlens -n virtlens \
  --set consolePlugin.enabled=true \
  --set consolePlugin.image.repository=<your-registry>/virtlens-console-plugin
```

The chart then creates the `ConsolePlugin` named `virtlens`, a Deployment and Service named `virtlens-console-plugin` (nginx over TLS, with a certificate from the cluster's service CA), and a Service named `virtlens-console-api` that leads to the back end. A cluster has one console, so install the plugin from one release only.

How a call travels: the browser calls the console, and the console's proxy sends the call to the plugin pod with the signed-in person's own token as `Authorization: Bearer`. To check this, sign in to the console as a user who may read one project only and confirm that the plugin lists only that project. The plugin pod's nginx forwards GET requests under `/api/v1/` to the back end. The back end asks the cluster who owns the token and reads with that token. The plugin has no service account of its own and never keeps the token. A person who is limited to some projects sees only those projects, as in the standalone interface.

The call from the plugin pod's nginx to the back end is not encrypted. It is plain HTTP on port 8080, and the caller's token travels in it across the pod network. VirtLens does not serve TLS on that port, and the chart does not add it. Protect the call with the cluster's network: a NetworkPolicy that admits port 8080 only from the plugin pod (the chart creates one, next paragraph), and, if you do not trust the network between nodes, an encrypted pod network such as IPsec.

With the plugin on, the back end listens on the pod network, so any pod in the cluster can call port 8080 with a token of its own. The token is the authority: the caller sees what that token may read. Each different rejected token costs one call to the API server. The chart therefore creates a network policy with the plugin. It admits port 8080 only from the plugin pod and, when `route.enabled` is true, port 8443 of the sign-in proxy only from the router. It limits incoming calls only, not outgoing ones. Set `consolePlugin.networkPolicy.enabled=false` to leave it out, for example when it does not fit your network plugin. The router rule admits the namespaces that carry the label `network.openshift.io/policy-group: ingress`. A cluster whose router namespace is labelled differently, or whose routers run on the host network, needs a rule of its own. If another pod must call the back end on port 8080, add a rule for its namespace. VirtLens serves no metrics route, so there is nothing for Prometheus to scrape. An upgrade from a release without the policy turns it on, so add such a rule before you upgrade.

## Step 2: Add the plugin to the console's list

By default the chart does not change the plugin list, because the list is shared by the whole cluster. The install notes print this command. An administrator runs it:

```
oc patch consoles.operator.openshift.io cluster --type=json -p '[{"op":"add","path":"/spec/plugins/-","value":"virtlens"}]'
```

If `oc get consoles.operator.openshift.io cluster -o jsonpath='{.spec.plugins}'` prints nothing, the list does not exist yet. Use the path `/spec/plugins` and the value `["virtlens"]`.

To have the chart do it, set `consolePlugin.registerWithConsole=true`. A Job after install and after upgrade adds `virtlens` with a JSON patch of that one entry, and a Job before uninstall removes it. Neither touches another entry. The Jobs run with a service account that may only `get` and `patch` the one Console object, under a network policy that lets them reach only DNS and the API server. The service account, its role and its binding are Helm hook objects: Helm creates them before a Job and deletes them when the Job succeeds. The chart deletes a Job that succeeds at once. A Job that fails stays for ten minutes after it finishes, so that you can read its log, and its service account, role and binding stay until the next install, upgrade or uninstall replaces them or you delete them:

```
oc -n virtlens delete job virtlens-console-plugin-register virtlens-console-plugin-unregister --ignore-not-found
oc -n virtlens delete serviceaccount virtlens-virtlens-console-plugin-register --ignore-not-found
oc delete clusterrolebinding,clusterrole virtlens-virtlens-console-plugin-register --ignore-not-found
```

Those commands are for the release `virtlens` in the project `virtlens`; the names are `<release>-<project>-console-plugin-register`. Helm deletes the objects when a Job succeeds, as its hook documentation describes; after an install, check that `oc -n virtlens get job` lists no completed registration Job.

The console reloads on its own. Sign out and in again if the VirtLens section is not there.

## Settings

| Value | Default | What it does |
|---|---|---|
| `consolePlugin.enabled` | `false` | Installs the plugin. |
| `consolePlugin.registerWithConsole` | `false` | Lets the chart add and remove the plugin's name in the list. |
| `consolePlugin.networkPolicy.enabled` | `true` | Admits the back end's port 8080 only from the plugin pod, and with the route the sign-in proxy's port 8443 only from the router. Applies only when `consolePlugin.enabled` is true. |
| `consolePlugin.replicas` | `1` | Replicas of the plugin pod. |
| `consolePlugin.port` | `9443` | The port of the plugin pod. |

## Downloads from the console

The plugin offers a table as CSV, the whole workbook, a report as HTML, JSON, Ansible inventory or PDF (you choose the format, the namespaces, nodes and labels, and for HTML and JSON the tables), and the diagnostics bundle of one VM or node. The report export asks for the annotations warning to be read, because annotations can hold secrets. A diagnostics bundle can hold sensitive logs and events, so read it before you send it on. The console's proxy sends the file to the browser. The browser then holds all of it in memory, with no progress bar. nginx waits at most 120 seconds for the back end. A workbook or report that takes longer ends as a 504 error, and the plugin shows a sentence that says the file was not ready in time and points to the standalone page.

The back end builds the workbook in memory. It refuses one over 64 MiB with a 413, and builds at most two at once. A third at the same time gets a 429 and is told to wait five seconds. A CSV has no size limit. **For a large cluster, take the workbook from the standalone interface or the scheduled export.** The console's own proxy has a time limit of its own: check it with a large workbook before you rely on the console for one.

## Turn the plugin off or remove it

Turning the plugin off by upgrade (`consolePlugin.enabled=false`) removes its objects but not its name in the console's list, because the registration Job's service account goes with them. Remove the name first:

```
i=$(oc get consoles.operator.openshift.io cluster -o jsonpath='{range .spec.plugins[*]}{@}{"\n"}{end}' | grep -nx virtlens | cut -d: -f1)
oc patch consoles.operator.openshift.io cluster --type=json -p "[{\"op\":\"test\",\"path\":\"/spec/plugins/$((i-1))\",\"value\":\"virtlens\"},{\"op\":\"remove\",\"path\":\"/spec/plugins/$((i-1))\"}]"
```

With `registerWithConsole=true`, `helm uninstall` removes the name by a hook Job. With `registerWithConsole=false`, `helm uninstall` leaves the name in the list, and you remove it with the `oc patch` command that precedes this paragraph. **A failed hook blocks the uninstall.** The Job retries three times, then `helm uninstall` reports the error and leaves the release. To get out, remove the name by hand with the command in this section, then run `helm uninstall virtlens -n virtlens --no-hooks`. The `--no-hooks` option skips the Job, so use it only after the name is gone.

## Check the plugin in the console

Open the console as a user who may read one project only, then as a user who may read every project, and open the VirtLens section each time. The first user sees the VMs of that one project. The second sees the VMs of every project. If the first user sees another project's VMs, turn the plugin off, as the section "Turn the plugin off or remove it" says, and report it.

## Next steps

- [Fix a VirtLens problem by its symptom](troubleshooting.md), the entry "Why is the VirtLens tab missing from the console?"
- [Choose how people sign in to VirtLens on your cluster](sign-in-methods.md)
