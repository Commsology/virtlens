# Export the VirtLens inventory to a file on a schedule

A CronJob runs `virtlens export` on a schedule and stores the workbook on a volume or in a bucket. It reads the cluster with its own service account.

![Export the VirtLens inventory on a schedule: a diagram of CronJob, Export Job, Bucket or folder, drawn inside VirtLens, Storage.](images/scheduled-export.drawio.svg)

[Download the diagram](images/scheduled-export.drawio.svg) to open and edit it in draw.io.

Bold labels show the scheduled export. Grey frames show the surrounding context.

1. CronJob starts a run.
2. Job writes a workbook.
3. The workbook lands in a bucket or folder.

## Terms used in this page

- **CronJob**: a Kubernetes object that starts a Job on a schedule. Each Job runs one pod.
- **Workbook**: one `.xlsx` file with a sheet for each table. The `native` layout uses VirtLens's own sheets. The `rvtools` layout uses the sheets and column names that tools built for RVTools read.
- **PVC**: a PersistentVolumeClaim, a request for storage that a pod can mount as a folder.
- **S3-compatible bucket**: object storage that speaks the S3 protocol. IBM Cloud Object Storage does.
- **HMAC keys**: an access key and a secret key for an S3-compatible service.

## Why the export uses its own account

A scheduled run has no signed-in person, so it cannot use a person's token. This is the one place where VirtLens does not read with a person's own token. The export reads with the service account `<release>-export`, which is `virtlens-export` for a release named `virtlens`.

**The chart gives that account no right to read anything.** You choose the role and bind it. The export changes nothing in the cluster.

## Step 1: Choose a role for the account

Either let the chart create the read role, or bind a role of your own:

- Set `scheduledExport.createReadRole=true`. The chart creates a ClusterRole named `<release>-<project>-report` with the rules that `virtlens rbac` prints, and binds it to the export service account. The default is `false`.
- Run `virtlens rbac`, apply its output and bind the role yourself. [See what the VirtLens chart can read and change in a cluster](chart-permissions.md) lists every kind.

The role reads every VM, node, pod, claim and event in the cluster. A narrower role still runs: the export writes what the account may read, and the workbook's Issues sheet and a warning in the job's log name what the cluster refused.

The role does not read ConfigMaps or Jobs, because that would let it read every ConfigMap. The Checkups table in the export then shows as not readable. Set `scheduledExport.includeCheckups=true` to add them. The chart also adds them when `checkups.enabled` is true. The export reads no metrics, so the workbook's health notes say that metrics were not read.

## Step 2: Choose one target

Set exactly one target. The chart refuses to render with none or with both.

A volume claim that already exists, in the release's namespace:

```
helm upgrade --install virtlens deploy/helm/virtlens -n virtlens \
  --set scheduledExport.enabled=true \
  --set scheduledExport.createReadRole=true \
  --set scheduledExport.pvc.claimName=virtlens-reports
```

The job's pod must be able to write to the claim. On OpenShift the project's security constraint gives the pod a group ID that owns the volume, so leave `scheduledExport.fsGroup` empty. On plain Kubernetes, set `scheduledExport.fsGroup` to a group ID that may write to the claim. Without it the job fails with a permission error and writes nothing.

An S3-compatible bucket. Create a Secret with the HMAC keys first. The chart takes the Secret's name and never its contents. A key typed on a command line stays in your shell history, so this bash block reads each key without showing it, writes it to a file in a new private folder that `mktemp -d` makes outside the repository, creates the Secret from the files, and deletes the folder:

```
keys=$(mktemp -d)
read -rs -p "HMAC access key: " ak; printf '%s' "$ak" > "$keys/access_key_id"; echo
read -rs -p "HMAC secret key: " sk; printf '%s' "$sk" > "$keys/secret_access_key"
chmod 600 "$keys"/access_key_id "$keys"/secret_access_key
kubectl create secret generic cos-hmac -n virtlens \
  --from-file="$keys/access_key_id" --from-file="$keys/secret_access_key"
rm -r "$keys"; unset ak sk

helm upgrade --install virtlens deploy/helm/virtlens -n virtlens \
  --set scheduledExport.enabled=true \
  --set scheduledExport.createReadRole=true \
  --set scheduledExport.s3.url=s3://my-bucket/virtlens \
  --set scheduledExport.s3.endpoint=https://s3.example.com \
  --set scheduledExport.s3.region=eu-de \
  --set scheduledExport.s3.existingSecret=cos-hmac
```

The Secret is mounted read-only in the pod and read as files. The keys are not flags, not environment variables in the manifest and not chart values. The connection to the bucket always uses TLS with the certificate checked. If the endpoint's certificate is signed by a private certificate authority, put the CA certificates (PEM) in a ConfigMap in the same project and set `scheduledExport.s3.caConfigMap` to its name, and `scheduledExport.s3.caKey` to the key that holds them (default `ca.crt`). The chart mounts it read-only in the pod and passes it as `--s3-ca-file`; the export adds it to the system's authorities, and nothing turns the check off. The render fails if the ConfigMap is named without a key, or with a volume claim as the target. Use the endpoint of your object storage service instead of the example address.

## Settings

| Value | Default | What it does |
|---|---|---|
| `scheduledExport.schedule` | `0 2 * * 0` | When to run, in the cluster's time zone. The default is 02:00 on Sundays. |
| `scheduledExport.layout` | `native` | `native` or `rvtools`. |
| `scheduledExport.keep` | `12` | Newest files kept for each cluster and layout. |
| `scheduledExport.goMemLimit` | `400MiB` | Go's soft memory limit for the job. It is set to less than the job's memory limit of 512 MiB. |

The job's pod asks for 256 MiB of memory and may use 512 MiB. A Job gives up after 15 minutes, and the export itself gives up after 10.

## What a run writes

The file name is `virtlens-<cluster>-<yyyymmdd-hhmm>.xlsx`, or `virtlens-<cluster>-<yyyymmdd-hhmm>-rvtools.xlsx` for the `rvtools` layout. The job writes the file under a temporary name and moves it into place when it is whole. A failed run leaves no partial file and ends with a non-zero exit, which the Job shows as failed.

After each successful run the job keeps the newest `scheduledExport.keep` files for the cluster and layout, and deletes older ones. It deletes only names in the VirtLens pattern, so other files in the folder or bucket prefix stay. The job never deletes the file it just wrote.

On a bucket with versioning on, a delete adds a delete marker and keeps the old version. The old files leave the listing but still use space until a lifecycle rule on the bucket removes old versions. Retention reads at most 10 000 objects under the prefix. With more, the run stores the new file, deletes nothing and logs a warning.

To check a run, open the workbook and compare the row count of its VM sheet with the number of VMs that `oc get vm -A --no-headers | wc -l` prints for an account that may read them all. To check the retention, run the export more times than `scheduledExport.keep` allows: the folder or the bucket prefix then holds that many files, and the job's log names each file it removed. A run with the `rvtools` layout writes the RVTools sheets.

## Run an export by hand

The same command works outside the cluster, with a kubeconfig, to write one file:

```
virtlens export --kubeconfig <kubeconfig> -o report.xlsx
```

Add `--layout rvtools` for the RVTools layout. The command writes the file `report.xlsx` in the folder where you ran it, and prints a warning for each kind of object that the cluster did not serve or that your account may not read.

## Stop the schedule

Run the `helm upgrade --install` command of Step 2 again with `--set scheduledExport.enabled=false` in place of the other `scheduledExport` options. The chart then renders no CronJob, and Helm removes it. A Secret that you made for the keys stays until you delete it (`kubectl delete secret cos-hmac -n virtlens`), and so do the files already in the volume or the bucket.

## Next steps

- [Fix a VirtLens problem by its symptom](troubleshooting.md), the entry "Why does my scheduled export fail?"
- [Schedule a VirtLens export to IBM Cloud Object Storage](tutorial-schedule-export.md), a worked example with a bucket
- [Set memory, session and rate limits for VirtLens](limits-and-sizing.md)
