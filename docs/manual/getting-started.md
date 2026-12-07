# Start VirtLens and sign in to a cluster or the demo

Start VirtLens in demo mode to look around, or sign in to a real cluster with your own token or kubeconfig. This page shows each way to start.

![Start VirtLens and sign in: a diagram of You, virtlens serve, Sign-in page, API server, drawn inside Your computer, VirtLens, OpenShift cluster or demo data.](images/getting-started.drawio.svg)

[Download the diagram](images/getting-started.drawio.svg) to open and edit it in draw.io.

Bold labels show what you start. Grey frames show the surrounding context.

1. virtlens serve starts the web interface.
2. The sign-in page takes a token or a login.

## Terms used in this page

- **API token**: a secret string that proves who you are to the cluster. VirtLens sends it to the cluster with each request.
- **Kubeconfig**: a file that holds the address of a cluster and the credentials to use for it.
- **Demo mode**: VirtLens serves a made-up cluster and needs no connection to any real one.

## Before you begin

You need the `virtlens` program. VirtLens has no published release yet, so you build it from its source repository, `https://github.com/commsology/virtlens`. You also need Git, `make`, Go and Node.js. The versions are in `go.mod` and `web/package.json` in the repository.

Clone the repository and build the program in its top folder:

```
git clone https://github.com/commsology/virtlens.git
cd virtlens
make build
./virtlens version
```

The build writes the program `virtlens` in the top folder, and `make build` includes the web interface. The last command prints one line that starts with `virtlens` and the version. In the commands below, `virtlens` means this file: write `./virtlens` when you run it from the top folder.

## Step 1: Start VirtLens in demo mode

Demo mode needs no cluster and no sign-in. Run this command:

```
./virtlens serve --demo
```

Open `http://localhost:8080` in a browser. The page shows the demo cluster. Press Ctrl+C in the terminal to stop VirtLens. VirtLens listens on your own computer only, unless you choose another address with `--bind`. On your own computer, `--demo` and `--fixture` answer only to the Host names `localhost`, `127.0.0.1` and `[::1]`: a custom host name that you map to 127.0.0.1 gets a 403. A `--demo` bound to an address that is not loopback answers any Host name.

## Step 2: Start VirtLens with a sign-in page

To show a real cluster, start VirtLens with a sign-in page. Each person who opens the page signs in with their own credentials:

```
./virtlens serve --login
```

Open `http://localhost:8080`. The page "Sign in to VirtLens" asks you to choose how to sign in.

## Step 3: Sign in with an API token

1. Under "Sign in with", choose "API token".
2. In "API address", type the address of the cluster's API, for example `https://api.example.com:6443`.
3. In "Token", paste your token. On a machine where you are already signed in with `oc`, the command `oc whoami -t` prints it.
4. If the cluster's certificate is not signed by a public authority, paste the cluster's CA certificate into "Cluster CA certificate (optional)". VirtLens uses it to check that it is talking to your cluster.
5. Choose "Sign in".

VirtLens asks the cluster what your token may read. The page then shows the dashboard, and the tables show only what the cluster allows you to read. [How VirtLens reads your cluster with your own token](read-only.md) explains why.

## Step 4: Sign in with a kubeconfig

1. Under "Sign in with", choose "Kubeconfig".
2. Paste the contents of your kubeconfig file.
3. Choose the context to use.
4. Choose "Sign in".

VirtLens reads the pasted file in memory and does not save it. A context that signs in through a plugin is not accepted. Use a context that holds a token or a client certificate. After you sign in, the page shows the dashboard, as in step 3.

## Other ways to start VirtLens

- `./virtlens serve --kubeconfig <file>` uses one kubeconfig, shows no sign-in page, and listens on your own computer only. It suits a laptop.
- `./virtlens serve --in-cluster` is for VirtLens running in a pod behind the OpenShift login proxy. The proxy passes each request with the signed-in person's own token, so there is no sign-in page.
- `./virtlens serve --login --clusters-file <file>` serves several clusters. Each person signs in to each cluster with a token for that cluster.

## Next steps

To stop VirtLens, press Ctrl+C in the terminal where it runs. VirtLens holds a token or a pasted kubeconfig in memory only and writes no file, so nothing is left to remove.

- [Install VirtLens on an OpenShift cluster with Helm](tutorial-install.md), to run it for other people
- [Understand a dash or "Not known" in a VirtLens table](not-known.md)
- [How VirtLens reads your cluster with your own token](read-only.md)
