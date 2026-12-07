# Sign in to VirtLens for the first time and look around

Start VirtLens with its sign-in page, sign in with your own token, and read the Dashboard. Allow about 10 minutes. You see only what your account may read.

![Sign in to VirtLens for the first time: a diagram of You, Sign-in page, API server, Token form, Dashboard, drawn inside Your browser, VirtLens, OpenShift cluster.](images/tutorial-first-sign-in.drawio.svg)

[Download the diagram](images/tutorial-first-sign-in.drawio.svg) to open and edit it in draw.io.

Bold labels show what you open. Grey frames show the surrounding context.

1. Sign-in page.
2. Token form takes your token.
3. Dashboard shows the cluster.

## Terms used in this page

- **API token**: a secret string that proves who you are to the cluster. VirtLens sends it with each request it makes for you.
- **Dashboard**: the first page of VirtLens. It counts VMs, nodes and findings.
- **Finding**: the result of one health check about one or more objects.

## Goal

At the end, you are signed in to a cluster and have read the Dashboard.

## Before you start

- The `virtlens` program on your computer: [Start VirtLens and sign in to a cluster or the demo](getting-started.md#before-you-begin) shows how to get and build it. You also need `oc` signed in to the cluster. Any account that can read VMs works. VirtLens shows the account's own rights.
- The cluster's API address, for example `https://api.example.com:6443`.

Which sign-in page you see depends on how VirtLens runs:

- **Run on your computer with `virtlens serve --login`:** the page "Sign in to VirtLens" with an API token, which Steps 1 to 3 describe.
- **Installed in the cluster with a route (`route.enabled=true`):** the cluster's OpenShift sign-in. Open the route's address, choose "Log in with OpenShift" and sign in with your cluster account. A consent screen then asks you to allow the permission `user:full`, which lets VirtLens act with your token. Accept it. The Dashboard opens. Skip to Step 4. [Choose how people sign in to VirtLens](sign-in-methods.md) explains the methods.

The screenshots in this page come from example data and from the demo, so your numbers differ.

## Step 1: Start VirtLens with a sign-in page

Run:

```
./virtlens serve --login
```

VirtLens listens on your own computer only, on port 8080. Open `http://localhost:8080` in a browser. The page "Sign in to VirtLens" opens:

![The page Sign in to VirtLens with two choices, API token and Kubeconfig, and fields for the address and the token](images/first-sign-in-page.png)

## Step 2: Fill in the address

Under "Sign in with", choose "API token". In "API address", type the address of the cluster's API. The "Sign in" button stays dimmed until the address and the token are filled in:

![The sign-in form with API token chosen and an API address typed in](images/first-sign-in-token-form.png)

If the cluster's certificate is not signed by a public authority, paste the cluster's CA certificate into "Cluster CA certificate (optional)". VirtLens uses it to check that it talks to your cluster.

## Step 3: Get your token and sign in

On a computer where `oc` is signed in, run:

```
oc whoami -t
```

Check that the output is one line, which is your token. Treat it like a password. Paste it into "Token" and choose "Sign in". VirtLens asks the cluster what your token may read, and the cluster answers for your account only.

## Step 4: Read the Dashboard

The Dashboard opens. The header shows the cluster's name, whether metrics are connected, and the time of the data. Cards count the VMs, the running and stopped ones, the nodes that are ready and the findings:

![The Dashboard with cards for total VMs, running, stopped, vCPUs allocated, nodes ready, old snapshots and findings](images/first-sign-in-dashboard.png)

A card that VirtLens cannot fill shows a dash and the words "Not known" with the reason. A dash is not zero. [Understand a dash or "Not known" in a VirtLens table](not-known.md) explains it.

## Check that it worked

The Dashboard shows your cluster's name in the header and a number on the card "Total VMs". The count is the number of VMs that your account may list.

## If something else appears

- The sign-in page says the token or address was refused: see [Why does sign-in fail?](troubleshooting.md#why-does-sign-in-fail)
- The page cannot reach the cluster: see [Why can't VirtLens reach my cluster?](troubleshooting.md#why-cant-virtlens-reach-my-cluster)
- A table is empty: see [Why is a VirtLens table empty?](troubleshooting.md#why-is-a-virtlens-table-empty)

## Next steps

Clean up first. VirtLens changed nothing in the cluster, so there is nothing to remove there. If the header has a "Sign out" button, choose it when you finish. If you started VirtLens on your computer with `virtlens serve`, press Ctrl+C in its terminal to stop it.

Then continue:

- [Find a VM in VirtLens and read its details](tutorial-find-a-vm.md)
- [Start VirtLens and sign in to a cluster or the demo](getting-started.md), for the kubeconfig sign-in
