# Choose how people sign in to VirtLens on your cluster

VirtLens signs people in four ways. Each one hands VirtLens the person's own token, and VirtLens reads the cluster with that token only.

![Choose how people sign in to VirtLens: a diagram of Sign-in proxy, Console plugin, VirtLens's own page, One kubeconfig, OAuth server, API server, drawn inside VirtLens, OpenShift cluster.](images/sign-in-methods.drawio.svg)

[Download the diagram](images/sign-in-methods.drawio.svg) to open and edit it in draw.io.

Bold labels show the four ways to sign in. Grey frames show the surrounding context.

1. Sign-in proxy (route.enabled=true): people sign in with their cluster account through the cluster's OAuth server.
2. Console plugin (consolePlugin.enabled=true): people are already signed in to the console, which sends their token.
3. VirtLens's own page (virtlens serve --login): people paste an API token or a kubeconfig.
4. One kubeconfig (virtlens serve --kubeconfig): nobody signs in, VirtLens uses the kubeconfig's user.

## Terms used in this page

- **Session**: VirtLens's memory of one signed-in browser. It holds the person's token and lasts at most 8 hours.
- **Bearer token**: a token that a caller sends in the `Authorization: Bearer` header of a request. Whoever holds it acts as its owner.
- **Client certificate**: a certificate that a kubeconfig can hold instead of a token. The cluster accepts it as a sign-in. Prometheus and the log store do not.
- **Context**: one entry of a kubeconfig. It names a cluster and a user.

## Compare the four ways

| Way | Started by | Who signs in, and how |
|---|---|---|
| Sign-in proxy | `route.enabled=true` | People sign in with their cluster account through the cluster's OAuth server. VirtLens listens only inside the pod, unless the console plugin is on, and the proxy in front of it passes each person's token on. |
| Console plugin | `consolePlugin.enabled=true` | People are already signed in to the console. The console's proxy sends each person's token with every call. |
| VirtLens's own page | `virtlens serve --login` | People paste an API token, or a kubeconfig, on a page that VirtLens serves. |
| One kubeconfig | `virtlens serve --kubeconfig <file>` | Nobody signs in. VirtLens uses the kubeconfig's user. It listens on your own computer only. |

The sign-in proxy needs OpenShift's OAuth server. VirtLens's own page works on plain Kubernetes, on a laptop, and for one VirtLens that serves several clusters.

## Sign in through the sign-in proxy

The proxy asks the cluster's OAuth server to sign the person in. The chart creates a cluster-wide `OAuthClient` for the proxy. A service account cannot be the client, because OpenShift does not give a service account the `user:full` scope, and VirtLens reads with the person's own token. The proxy passes the person's token to VirtLens. VirtLens reads that token only from a request that comes from the pod's own loopback address, which is the proxy, and ignores it from any other address.

VirtLens takes the person's name from the token, not from the proxy's `X-Forwarded-User` header. The proxy shortens an IBM Cloud IAM name at the `@` sign, so the header does not match the token's owner.

To check a sign-in, sign in and read the name in the header: it is your own. A service account whose rights stop at one empty project lists 0 VMs, as `oc get vm` does for it. The consent screen appears the first time a person signs in.

## Know where each way keeps the token

| Way of signing in | Where the person's token is kept | What a cookie holds |
|---|---|---|
| VirtLens's own page (`virtlens serve --login`) | In VirtLens's memory, for the session (1 hour idle, 8 hours at most). | VirtLens's cookie `virtlens_session` holds a random 256-bit session number and no token. |
| Behind the sign-in proxy (`route.enabled=true`) | In the proxy's cookie, and in VirtLens's memory while VirtLens serves the person's requests. | The proxy's cookie holds the person's token, which has the scope `user:full`. VirtLens sets no cookie in this mode. |
| Console plugin (`consolePlugin.enabled=true`) | In VirtLens's memory only. The console's proxy sends it with each call. | VirtLens sets no cookie in this mode and the plugin's web server clears cookies before it forwards a call. The console's own cookies are the console's. |
| One kubeconfig (`virtlens serve --kubeconfig <file>`) | In the kubeconfig file on your own computer, and in VirtLens's memory. | VirtLens puts no token in a cookie. |

With the sign-in proxy, the `oauth-proxy` container in the VirtLens pod (the image is `ose-oauth-proxy`) signs the person in with the cluster's OAuth server. The chart starts it with `--pass-access-token` and `--scope=user:full`, so the token it obtains has the person's full rights. The proxy keeps each person's token inside its own session cookie in the person's browser.

The key of that cookie is the cookie secret, which the chart generates at the first install and keeps on upgrade, in the Secret `virtlens-proxy-cookie`. The chart's `proxy.cookieExpire` sets the cookie lifetime. It defaults to 8 hours, so the cookie lives 8 hours from sign-in; the proxy's own default is 168 hours. The token inside the cookie is valid only for the access-token lifetime of the cluster's OAuth server, which is 24 hours by default on a stock OpenShift cluster. The cluster's OAuth configuration changes it. After that the cookie holds a token that the cluster refuses. Anyone who obtains both a person's cookie and the cookie secret can read the token, because the proxy encrypts the cookie with the cookie secret. The cookie secret is readable by anyone who may read Secrets in the release's namespace, which is why that namespace must be dedicated and editable only by cluster administrators.

## What the proxy's documentation says

The chart starts the proxy with the arguments, the Secret name, the scope and the 8-hour default of `proxy.cookieExpire` that this page names. That `-cookie-expire` sets the lifetime, that its default is 168 hours, and the passing of the access token (`-pass-access-token`) are in the proxy's documentation, [github.com/openshift/oauth-proxy](https://github.com/openshift/oauth-proxy). The proxy does not refresh the cookie: its startup line in the log of the `oauth-proxy` container shows `refresh:disabled` and the cookie expiry in use. With the chart's default, check that the line shows `expiry:8h0m0s`. The proxy's example says that it encrypts the login cookie with the cookie secret. The documentation does not say what the cookie holds, so treat the cookie as a credential: with `--pass-access-token` the proxy passes the token on, and this page states that the token is in the cookie. The 24-hour access-token lifetime is the default of the OpenShift OAuth server.

## Sign in on VirtLens's own page

Start VirtLens with `--login`. The page offers an API token, or a kubeconfig. [Start VirtLens and sign in to a cluster or the demo](getting-started.md) shows both. VirtLens refuses these parts of a pasted kubeconfig, because each would make the VirtLens server run a program, read its own files, connect to another address or act as another user:

- an `exec` or `auth-provider` entry,
- `as`, `as-groups`, `as-uid` or `as-user-extra`, which make requests as another user (VirtLens refuses them in your own kubeconfig file too),
- a file path such as `tokenFile`, `client-certificate`, `client-key` or `certificate-authority`,
- `insecure-skip-tls-verify`, `proxy-url` and `tls-server-name`,
- a server address that does not start with `https://`.

Use `token`, `client-certificate-data`, `client-key-data` and `certificate-authority-data` instead. Each refusal gives the person a sentence that says which part was refused. [Fix a VirtLens problem by its symptom](troubleshooting.md) lists them.

### Where VirtLens may listen, and which addresses people may sign in to

A person who types an API address on this page makes the VirtLens server connect to it. So that nobody can use that to reach hosts the server can reach and they cannot, VirtLens listens beyond this machine (`--bind` other than `127.0.0.1`, `::1` or `localhost`) only in one of two ways, and refuses to start otherwise:

- `--clusters-file <file>` lists the clusters. People sign in only to those, and nobody types an address. See [Several clusters](#several-clusters).
- `--allowed-api-hosts host[:port],...` lists the API addresses people may type, or that a pasted kubeconfig may name. An entry with no port means port 443. A person who types another address is told that it is not one this VirtLens signs in to, and VirtLens makes no connection to it. For example: `--allowed-api-hosts api.east.example.com:6443,api.west.example.com:6443`.

On `127.0.0.1`, plain `--login` accepts any `https://` address, because the person at the keyboard is the person who started VirtLens.

Every reply to a sign-in that does not come from a Kubernetes API server gets one message: "VirtLens could not sign in to that address." That covers a closed port, a certificate that is not trusted, a timeout, a web server's 404 or 401 page, and JSON that is not a Kubernetes answer. The reason is in VirtLens's log, without the token. The specific messages ("The cluster rejected this token", and the others) appear only when the address answered with a Kubernetes error. A failed sign-in to an address that did not answer like Kubernetes takes at least one second, so a closed port does not answer faster than a slow host. A host that is slower than that can still be told apart from one that is not, and a Kubernetes API server on an address that VirtLens may reach says so by its specific messages. The address list in "Where VirtLens may listen, and which addresses people may sign in to" is what stops probing.

The limits on this page are set by flags, and the chart sets them with values:

| Value | Default | What it limits |
|---|---|---|
| `rejectedTokenRate` | `10` | Sign-in attempts a minute from one client address on VirtLens's own page, or times one rejected token may be tried a minute behind the proxy. The flag is `--login-rate`. |
| `loginRateTotal` | `60` | Sign-in attempts a minute from all client addresses together. The flag is `--login-rate-total`. Behind a reverse proxy every person has the proxy's address, so the per-address limit already counts them together. |
| `maxUsers` | `100` | Sessions or tokens alive at once. The flag is `--max-sessions`. With `--login` the next sign-in answers 429. In a pod a full cache lets go of a token idle for at least 60 seconds, or refuses the new token if none is. |
| `maxTokensPerUser` | `10` | In a pod, the most tokens of one user name held at once (not of a person who creates service accounts, which are different names). The flag is `--max-tokens-per-user`. |
| `tokenLookupsPerMinute`, `tokenLookupsPerAddress` | `300`, `120` | In a pod, how many tokens not seen before VirtLens checks with the cluster in a minute, in all and from one caller address. The flags are `--token-lookups-per-minute` and `--token-lookups-per-address`. Over the limit a request answers 429. |

A session ends after 1 hour without use, or 8 hours after sign-in, and when the person signs out. VirtLens holds sessions in memory. It sets the session cookie to `HttpOnly`, `SameSite=Strict` and `Secure`. The cookie is `Secure`, so a browser keeps it only over HTTPS, or over HTTP to the computer's own loopback address.

## Sign in with a client certificate

A kubeconfig with a client certificate signs in, and the tables work. Prometheus and the audit log's LokiStack gateway accept only a bearer token. A person who signed in with a certificate therefore sees dashes in every metric column and no names in the activity list. The reasons say so: [Find why VirtLens shows Not known or a dash in a cell](troubleshoot-not-known.md) lists them. Signing in with a token fixes both.

## Several clusters

With `--login --clusters-file <file>`, or the chart's `clusters` value, one VirtLens serves up to 16 clusters. The file holds each cluster's name, API address and CA certificate, and holds no credential. Each person signs in to each cluster with a token for that cluster, and the token goes to that cluster only. The values `maxUsersPerCluster` (default `50`), `maxSnapshotMemoryMiB` (default `256`) and `clusterTimeout` (default `20s`) cap the sessions of one cluster, the memory that its snapshots may hold, and the wait for one cluster in the all-clusters view. [Set memory, session and rate limits for VirtLens](limits-and-sizing.md) explains the memory limit.

The chart refuses to combine `clusters` with `route.enabled`, `scheduledExport.enabled` or `consolePlugin.enabled`. The proxy gives VirtLens one token for one cluster, the export reads only the local cluster, and the console's proxy, not VirtLens, sends the token to the plugin; [Add the VirtLens section to the OpenShift console](console-plugin.md) says how to check that. A request to a cluster that is not in the file is refused, and no request can name an address.

## Next steps

- [See what the VirtLens chart can read and change in a cluster](chart-permissions.md)
- [Set memory, session and rate limits for VirtLens](limits-and-sizing.md)
