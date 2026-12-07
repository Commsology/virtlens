`virtlens` is one program with several commands. Run `virtlens <command> -h` to see the flags of a command.

- `serve` starts the web interface and the API. It needs one mode: a demo cluster, a sign-in page, a kubeconfig, a fixture bundle or a pod that receives each user's token.
- `mcp` runs the read-only MCP server on standard input and output, for an assistant that starts it as a child process.
- `capture` reads a cluster with the credentials of a kubeconfig, sanitises what it read and writes a fixture bundle.
- `export` reads the cluster once, builds one workbook and stores it, for a schedule.
- `diff` compares two workbooks by VM UID and prints what was added, removed and changed.
- `rbac` prints the cluster role a report account needs.
- `check-cel` tests site rules without a cluster.
- `healthcheck` asks a running VirtLens whether it is ready; the container image uses it for its probe.
- `version` prints the version, the commit and the build date.

No command changes an object in the cluster. The one exception is the checkup feature of `serve`, which is off unless `--enable-checkups` is given.
