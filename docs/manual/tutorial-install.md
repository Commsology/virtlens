# Install VirtLens on an OpenShift cluster with Helm

Install VirtLens with its Helm chart, check that its pod runs, and read the address to open in a browser. Allow about 20 minutes.

![Install VirtLens on an OpenShift cluster: a diagram of You, Image registry, Helm release virtlens, Route and sign-in proxy, drawn inside Your workstation, OpenShift cluster.](images/tutorial-install.drawio.svg)

[Download the diagram](images/tutorial-install.drawio.svg) to open and edit it in draw.io.

Bold labels show what you create in the cluster. Grey frames show the surrounding context.

1. Image registry holds the VirtLens image.
2. Helm release starts the pod.
3. Route lets people reach the sign-in proxy.

## Terms used in this page

- **Helm chart**: a package of Kubernetes object templates. `helm install` fills the templates with values and creates the objects.
- **Dry run**: a `helm install` that prints what it would create and creates nothing. With `--dry-run=client` it does not contact the cluster.
- **Route**: an OpenShift object that gives a service a web address outside the cluster.
- **Pod**: the smallest unit that runs on the cluster. VirtLens runs as one pod with two containers: `virtlens`, and `oauth-proxy`, which signs people in.

## Goal

At the end, VirtLens runs in the project `virtlens` on your cluster and has a route. People sign in to the route with their cluster account.

## Before you start

- A cluster administrator account. The chart creates an `OAuthClient`, which is a cluster-wide object, when you turn the route on.
- OpenShift with OpenShift Virtualization, signed in with `oc`. Helm 3 or later is installed.
- A clone of the VirtLens repository, which holds the chart in `deploy/helm/virtlens`. [Start VirtLens and sign in to a cluster or the demo](getting-started.md#before-you-begin) shows how to get the source and clone it. You run every command from its top folder.
- `make`, `podman`, Go and Node.js, which Step 2 uses to build the image from the checkout. The versions are in `go.mod` and `web/package.json`.
- A registry that you can push to and that the cluster can pull from. In the commands, `<your-registry>/virtlens` stands for it.

The numbers, names and ages in the output on your cluster differ from the ones described here.

## Step 1: Check that you are signed in

Run:

```
oc whoami
```

The command prints your user name. Check that the output is one line with the name of your account. If it prints an error, sign in with `oc login` first.

## Step 2: Build and push the image

The pod pulls the VirtLens image from your registry, so build it and push it once for each version:

```
make image VERSION=0.1.0 IMAGE=<your-registry>/virtlens
podman manifest push --all <your-registry>/virtlens:0.1.0 docker://<your-registry>/virtlens:0.1.0
```

Check that the second command prints the digests it pushed and ends with no error. If your cluster has no registry that you can push to, use the cluster's own: build the image on any machine with `podman`, then, in a second terminal, run `oc -n openshift-image-registry port-forward svc/image-registry 5001:5000`, push to `localhost:5001/virtlens/virtlens:0.1.0` with `podman push --tls-verify=false --creds <service account>:<token>` (a service account in the `virtlens` project with the `registry-editor` role; create the project first, as in Step 4), and use `image-registry.openshift-image-registry.svc:5000/virtlens/virtlens` as `<your-registry>/virtlens` in Steps 3 and 4. If the registry is private, create a pull secret in the project and name it in `imagePullSecrets`. [Install, upgrade and remove VirtLens with Helm](install-with-helm.md) says how.

## Step 3: Preview the install

Run a dry run first. It reads the chart and your values, prints what the chart would create, and creates nothing. The `route.host` value is set here because a dry run cannot read the cluster's ingress domain:

```
helm install virtlens deploy/helm/virtlens -n virtlens --dry-run=client \
  --set image.repository=<your-registry>/virtlens \
  --set route.enabled=true --set route.host=virtlens-virtlens.apps.example.com \
  --set consoleLink.enabled=true
```

The dry run prints, abridged: the line `LAST DEPLOYED:` with the time of the run follows `NAME:`, the line `TEST SUITE: None` follows `DESCRIPTION:`, and then come the manifest of every object and the notes. These lines are shown:

```
NAME: virtlens
NAMESPACE: virtlens
STATUS: pending-install
REVISION: 1
DESCRIPTION: Dry run complete
```

The chart creates one each of ClusterRoleBinding, ConsoleLink, Deployment, OAuthClient, Route, Service and ServiceAccount, and two Secrets.

## Step 4: Create the project and install

Create the project, then install. The `image.repository` value tells the pod where to pull from. The `route.enabled` value creates the Route and puts the sign-in proxy in the pod. The `consoleLink.enabled` value adds VirtLens to the console's application menu:

```
oc new-project virtlens
helm install virtlens deploy/helm/virtlens -n virtlens \
  --set image.repository=<your-registry>/virtlens \
  --set route.enabled=true --set consoleLink.enabled=true
```

Check that the output has the same header as the dry run with `STATUS: deployed`, then the notes, which start with `VirtLens 0.1.0 is installed in virtlens.`

## Step 5: Check the pod

Run:

```
oc -n virtlens get pods
```

Check that the output lists one pod whose name starts with `virtlens-`, with `READY` showing `2/2` and `STATUS` showing `Running`. The two containers are `virtlens` and `oauth-proxy`.

## Step 6: Read the route's address

Run:

```
oc -n virtlens get route virtlens -o jsonpath='{.spec.host}'
```

Check that the output is one host name that starts with `virtlens-virtlens.` and ends with your cluster's apps domain. Open `https://` and that name in a browser.

## Check that it worked

The pod shows `2/2` and `Running`, and the route's address opens a page with one button, "Log in with OpenShift" (a request that is not from a browser gets HTTP 403 and the same page). The button leads to the cluster's own sign-in. Continue with [Sign in to VirtLens for the first time and look around](tutorial-first-sign-in.md).

## If something else appears

- The pod shows `ImagePullBackOff`, `Pending` or `1/2`: see [Why does the VirtLens pod not start or not become ready?](troubleshooting.md#why-does-the-virtlens-pod-not-start-or-not-become-ready)
- The install stops with an error about a missing value or a host: see [Install, upgrade and remove VirtLens with Helm](install-with-helm.md).
- Sign-in fails: see [Why does sign-in fail?](troubleshooting.md#why-does-sign-in-fail)

## Next steps

- To remove VirtLens again, follow "Remove VirtLens" in [Install, upgrade and remove VirtLens with Helm](install-with-helm.md).
- [Sign in to VirtLens for the first time and look around](tutorial-first-sign-in.md)
- [Choose how people sign in to VirtLens on your cluster](sign-in-methods.md)
