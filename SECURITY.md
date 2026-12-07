# Report a security problem in VirtLens and read its policy

This page says how to report a vulnerability in VirtLens privately, which versions get fixes, and what VirtLens promises.

![Report a security problem in VirtLens: a diagram of Reporter, Private vulnerability report, Maintainers, drawn inside You, GitHub, VirtLens.](docs/diagrams/SECURITY.drawio.svg)

[Download the diagram](docs/diagrams/SECURITY.drawio.svg) to open and edit it in draw.io.

Bold labels show how to report. Grey frames show the surrounding context.

1. You open a private report on GitHub.
2. GitHub keeps the report private.
3. Only the maintainers see it and answer in the report.

## Terms used in this page

- **Vulnerability**: a flaw in VirtLens that lets someone do something that its rules or the cluster's rights do not allow.
- **Private vulnerability reporting**: a GitHub feature that lets you send a report that only the repository's maintainers can read.
- **Token**: a secret string that proves who you are to the cluster. VirtLens sends it with each request it makes for you.
- **SBOM**: a software bill of materials, the list of the packages inside a release image.

## Report a vulnerability

Use GitHub's private vulnerability reporting for this repository: open the repository's **Security** tab, choose **Report a vulnerability**, and describe what you found. Only the maintainers see the report. Do not open a public issue or pull request for a vulnerability, and do not put one in a discussion.

Please include the version (`virtlens version`), how you ran VirtLens (standalone, in a pod behind the sign-in proxy, or in the console plugin), the steps that show the problem, and what an attacker gains. Do not send a real token, kubeconfig or cluster address; a made-up one that shows the shape is enough.

The maintainers answer in the report itself. A confirmed vulnerability is fixed in a new release and the release notes say so.

## Supported versions

Only the newest release receives security fixes. There is no fix for an older release; upgrade to the newest one.

## What VirtLens promises

- **VirtLens only reads.** No object in a cluster is created, updated or deleted. A test enforces this: the fake cluster that the tests use fails on any request that is not a GET, except the two review requests (SelfSubjectReview and SelfSubjectAccessReview), which ask the cluster who the person is and what they may read and store nothing. The scheduled export reads too.
- **The single exception is checkups**, and it is off unless the administrator starts VirtLens with `--enable-checkups`. A checkup creates a Job in a namespace the person chooses, with that person's own rights, after they confirm. With the flag off, the routes do not exist.
- **Every call to the cluster is made with the signed-in person's own token.** VirtLens does not impersonate anyone and does not read on a person's behalf with a service account. The one place that has no signed-in person is the scheduled export, which uses its own service account with no right until the administrator binds a role.
- **VirtLens keeps tokens in memory.** VirtLens never writes a token to a disk, an export or the log, and never puts one in a cookie. **Behind the sign-in proxy (`route.enabled=true`) the proxy keeps each person's token inside its own session cookie**, with the scope `user:full` because the chart starts it with `--pass-access-token`. The key of that cookie is in the Secret `virtlens-proxy-cookie`. The chart's `proxy.cookieExpire` sets the cookie lifetime and defaults to 8 hours (the proxy's own default is 168 hours), and the token inside is valid only for the access-token lifetime of the cluster's OAuth server. The cookie holds the token, encrypted with the cookie secret. [docs/manual/sign-in-methods.md](docs/manual/sign-in-methods.md) has the table of the four ways of signing in and what each statement rests on.
- **The release namespace must be a dedicated namespace that is editable only by cluster administrators.** A person with the `edit` or `admin` role there (`view` does not allow this) can exec into the pod and read the tokens of the people who are signed in, or replace the image with one that records them, and so obtain the token of every person who signs in, cluster administrators included. The same people can read the Secrets `virtlens-proxy-cookie`, which holds the key of the proxy's cookie, and `virtlens-oauth-client`. Give VirtLens a namespace of its own, and bind `edit` or `admin` there to cluster administrators only.
- **Images and releases are signed.** Release images carry a signature and a software bill of materials, and release files carry SHA-256 checksums. The chart package and the checksums file are signed too, so the checksums can be trusted. Signing records the repository's owner and name in the public Sigstore transparency log. [docs/release.md](docs/release.md) says how to verify each.
- **`--fixture` and `--demo` on loopback answer only to the Host names `localhost`, `127.0.0.1` and `[::1]`,** which stops a web page on another site from reading the loaded bundle by pointing its own name at 127.0.0.1. A custom host name mapped to 127.0.0.1 gets a 403. A `--demo` bound to a non-loopback address answers any Host name.

## What VirtLens leaves to the cluster

- **The call from the console plugin's pod to VirtLens is not encrypted.** The plugin's nginx forwards each call to the back end over plain HTTP on port 8080, inside the cluster's pod network, and the caller's token travels in that call. VirtLens does not serve TLS on that port. The cluster's network must protect it: a NetworkPolicy that admits port 8080 only from the plugin pod (the chart creates one with the plugin unless `consolePlugin.networkPolicy.enabled` is false), and an encrypted pod network (for example IPsec between nodes, or OVN-Kubernetes with IPsec on) if you do not trust the network between nodes. Without the console plugin the back end listens on loopback and this call does not exist.

## What is in scope

- The VirtLens program, its web interface and its manual.
- The console plugin and its web server image.
- The Helm chart in `deploy/helm/virtlens`, including the rights it grants.
- The release images, binaries and the release workflow.
- The code that reads a token, a kubeconfig or a cluster address from a person: sign-in, sessions, the cookie and the cross-site request protection, and the checks on a pasted kubeconfig.
- Anything that lets one person read what their own token does not allow, writes to a cluster outside the checkups feature, runs a program on the VirtLens server, or leaks a credential.

## What is out of scope

- A cluster's own flaws, and what a person can do with a token the cluster gave them.
- A VirtLens that an administrator has pointed at an address they do not trust: the administrator chooses the monitoring and log addresses, and VirtLens sends the signed-in person's token to them. This is stated on the chart's pages.
- Findings in a third-party package that VirtLens does not call, unless you can show it is reachable. The release gate already stops a release with a HIGH or CRITICAL image finding that the owner has not accepted.
- Reports from automated scanners with no demonstration that the problem can be used.

## Next steps

- [See what data VirtLens keeps and what it sends](PRIVACY.md)
- [How VirtLens reads your cluster with your own token](read-only.md)
