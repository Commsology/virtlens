# Schedule a VirtLens export to IBM Cloud Object Storage

Make the chart run `virtlens export` every week and store the workbook in an IBM Cloud Object Storage bucket. Allow about 20 minutes.

![Schedule a VirtLens export to Object Storage: a diagram of CronJob, Export Job, Secret cos-hmac, Object Storage bucket, drawn inside OpenShift cluster, IBM Cloud.](images/tutorial-schedule-export.drawio.svg)

[Download the diagram](images/tutorial-schedule-export.drawio.svg) to open and edit it in draw.io.

Bold labels show what you create. Grey frames show the surrounding context.

1. CronJob starts a run on the schedule.
2. Job runs virtlens export.
3. Object Storage bucket holds the workbook.
4. Secret holds the access keys.

## Terms used in this page

- **CronJob**: a Kubernetes object that starts a Job on a schedule. Each Job runs one pod.
- **Bucket**: a container for files in object storage. IBM Cloud Object Storage speaks the S3 protocol, so VirtLens treats it as an S3-compatible bucket.
- **HMAC keys**: an access key and a secret key for an S3-compatible service. They are not the same as an IBM Cloud API key.
- **Read role**: the Kubernetes role that lets the export's service account read the cluster. The chart gives that account no right to read anything until you choose a role.

## Goal

At the end, a CronJob named `virtlens-export` runs at 02:00 on Sundays, reads the cluster with its own service account, and stores the newest 12 workbooks in your bucket.

## Before you start

- VirtLens installed with Helm. [Install VirtLens on an OpenShift cluster with Helm](tutorial-install.md) shows how.
- A cluster administrator account. The read role is a cluster-wide object.
- An Object Storage bucket, and HMAC keys that may write to it. To make them:
  1. Create the bucket. [Getting started with IBM Cloud Object Storage](https://cloud.ibm.com/docs/cloud-object-storage?topic=cloud-object-storage-getting-started-cloud-object-storage) shows how to order an instance and create a bucket in the console.
  2. Create a service credential for the instance with the role Writer and "Include HMAC Credential" set to On. [Using HMAC credentials](https://cloud.ibm.com/docs/cloud-object-storage?topic=cloud-object-storage-uhc-hmac-credentials-main) shows the console steps and the `ibmcloud` command. The keys are the `access_key_id` and `secret_access_key` in the `cos_hmac_keys` part of the credential.
  3. Read the endpoint for the bucket's location from the bucket's configuration. In the commands below, `https://s3.example.com` stands for it.

The output described after a command is the shape of what it prints; names and ages on your cluster differ.

## Step 1: Store the HMAC keys in a Secret

The export reads the keys from a Secret that it mounts as files. The chart takes the Secret's name and never its contents. Do not type a key as part of a command: a key on a command line stays in your shell history and shows in the list of running programs. This block, for bash, reads each key without showing it, writes each to a file in a new private folder that `mktemp -d` makes outside the repository, creates the Secret from the two files, and deletes the folder:

```
keys=$(mktemp -d)
read -rs -p "HMAC access key: " ak; printf '%s' "$ak" > "$keys/access_key_id"; echo
read -rs -p "HMAC secret key: " sk; printf '%s' "$sk" > "$keys/secret_access_key"; echo
chmod 600 "$keys"/access_key_id "$keys"/secret_access_key
kubectl create secret generic cos-hmac -n virtlens --from-file="$keys/access_key_id" --from-file="$keys/secret_access_key"
rm -r "$keys"; unset ak sk
```

The Secret gets one key for each file name, `access_key_id` and `secret_access_key`, which are the names the export reads. Check that the output is `secret/cos-hmac created`. The folder with the two files is gone after the last line.

## Step 2: Preview what the chart creates

`helm template` fills in the chart and prints the objects with no cluster involved. Pipe it to `grep` to read only the lines that matter:

```
helm template virtlens deploy/helm/virtlens -n virtlens \
  --set image.repository=<your-registry>/virtlens \
  --set scheduledExport.enabled=true \
  --set scheduledExport.createReadRole=true \
  --set scheduledExport.s3.url=s3://my-bucket/virtlens \
  --set scheduledExport.s3.endpoint=https://s3.example.com \
  --set scheduledExport.s3.region=eu-de \
  --set scheduledExport.s3.existingSecret=cos-hmac \
  | grep -E '^kind: CronJob|^  schedule:|serviceAccountName: virtlens-export|--layout|--keep|--s3-|secretName'
```

The dry run prints:

```
kind: CronJob
  schedule: "0 2 * * 0"
          serviceAccountName: virtlens-export
                - "--layout=native"
                - "--keep=12"
                - "--s3-url=s3://my-bucket/virtlens"
                - "--s3-endpoint=https://s3.example.com"
                - "--s3-region=eu-de"
                - --s3-credentials-dir=/etc/virtlens/s3
                secretName: "cos-hmac"
```

The CronJob runs as the service account `virtlens-export`, writes the `native` layout, keeps 12 files and uploads to your bucket. The chart refuses to render with no target or with two. The Secret is mounted as files in the folder `/etc/virtlens/s3`, so the keys are not flags and not environment variables.

## Step 3: Install it

Run the same command with `helm upgrade --install` in place of `helm template`, and without the `grep`:

```
helm upgrade --install virtlens deploy/helm/virtlens -n virtlens \
  --set image.repository=<your-registry>/virtlens \
  --set scheduledExport.enabled=true \
  --set scheduledExport.createReadRole=true \
  --set scheduledExport.s3.url=s3://my-bucket/virtlens \
  --set scheduledExport.s3.endpoint=https://s3.example.com \
  --set scheduledExport.s3.region=eu-de \
  --set scheduledExport.s3.existingSecret=cos-hmac
```

Add the `--set` options of your first install, such as `route.enabled=true`, so the upgrade does not remove them. Use a new image tag for each build, for example `--set image.tag=0.1.1`. When you push a new image under a tag that the nodes already hold, the nodes keep running the old image, and the pod can fail on a flag that the old image does not know. Check that the output shows `STATUS: deployed` and a higher `REVISION`.

## Step 4: Run it once now

You do not need to wait for Sunday. Start a Job from the CronJob and read its log:

```
oc -n virtlens create job export-now --from=cronjob/virtlens-export
oc -n virtlens logs job/export-now
```

Check that the first command prints `job.batch/export-now created`. The log names the file that the Job stored, which starts with `virtlens-` and ends with `.xlsx`. The log can also say that some kinds of object were not served; the Issues sheet lists them.

## Check that it worked

The bucket holds a file under the prefix `virtlens/` whose name is `virtlens-<cluster>-<yyyymmdd-hhmm>.xlsx`, where `<cluster>` is the cluster's name, or its id when no name is set. Download it and open it as the previous tutorial shows. Delete the test Job with `oc -n virtlens delete job export-now`.

## If something else appears

- The Job fails or the bucket stays empty: see [Why does my scheduled export fail?](troubleshooting.md#why-does-my-scheduled-export-fail)
- The Helm command stops with an error about a target: see [Export the VirtLens inventory to a file on a schedule](scheduled-export.md).
- The workbook lacks tables: see [See what the VirtLens chart can read and change in a cluster](chart-permissions.md).

## Next steps

Clean up first. To stop the schedule, run the command of Step 3 again with `--set scheduledExport.enabled=false` in place of the other `scheduledExport` options, which removes the CronJob. Delete the Secret of the keys with `kubectl delete secret cos-hmac -n virtlens`. The workbooks already in the bucket stay there until you delete them with your object storage tools.

Then continue:

- [Compare two VirtLens workbooks to see what changed](tutorial-compare-workbooks.md)
- [Export the VirtLens inventory to a file on a schedule](scheduled-export.md), for the volume target and private certificate authorities
