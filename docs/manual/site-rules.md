# Add your own health checks to VirtLens with site rules

Write your own check as a CEL expression over the rows of one table. VirtLens shows its findings with the built-in ones, each with a `SITE-` check ID.

![Add your own health checks with site rules: a diagram of Site rules file, Rule evaluator, SITE- finding, drawn inside Your file, VirtLens.](images/site-rules.drawio.svg)

[Download the diagram](images/site-rules.drawio.svg) to open and edit it in draw.io.

Bold labels show how a rule becomes a finding. Grey frames show the surrounding context.

1. Your rules file lists the checks.
2. VirtLens evaluates each rule on the table rows.
3. A failed rule gives a SITE- finding.

## Terms used in this page

- **Site rule**: one check that you write in a rules file.
- **CEL**: the Common Expression Language, which Kubernetes also uses for validation. An expression can read the row it is given and answer true or false. It cannot read a file, call the network or the cluster, or loop without bound.
- **Row**: one line of a table, with its cells by column key. A rule reads the row as `row`.
- **Rules file**: a YAML file with a `rules:` list.

## Where site findings appear

A site finding appears in the Health view, in the findings table, in the exports and in the dashboard count. Its check ID is `SITE-` and the rule's id in capitals. The rule with the id `owner-label` is `SITE-OWNER-LABEL`, so a site finding is never mistaken for a built-in one.

## Write a rule

```yaml
rules:
  - id: owner-label
    table: vms
    when: "!(has(row.labels) && row.labels.matches('(^|, )owner=[^,]'))"
    severity: warning
    message: "VM {name} in {namespace} has no owner label."
    impact: Nobody can be asked about the VM.
    fix: Add the label owner=<team>.
    docUrl: https://wiki.example.com/owner-label
```

| Field | Required | What it holds |
| --- | --- | --- |
| `id` | yes | Lower case letters, digits and hyphens. It makes the check ID. |
| `table` | yes | A table id of the registry that has a name column, except the findings table. `GET /api/v1/tables` lists the table ids and each table's column keys. |
| `when` | yes | A CEL expression that is true when the row has the problem. |
| `severity` | yes | `error`, `warning` or `info`. |
| `message` | yes | The finding's text. A word in braces, such as `{name}`, is replaced by the row's value in that column. |
| `impact` | no | What the problem causes. Words in braces work here too. |
| `fix` | no | What to do. Words in braces work here too. |
| `docUrl` | no | A link to your own page. It must start with `https` and hold no user name or password. |

A file of three rules: a required owner label, a connected guest agent and a naming pattern. Save it as `site-rules.yaml`; the next step uses it:

```yaml
# A rule is a finding about every row of one table for which `when` is true.
# `row` holds the row's known cells by column key (the keys are the table's
# column keys). A cell that is not known is absent: reading it without testing
# it first with has() makes the row "not known" for the rule, which is counted in
# a notice and is never taken as healthy.
rules:
  # Every VM carries an owner label, so a person can be asked about it.
  - id: owner-label
    table: vms
    when: "!(has(row.labels) && row.labels.matches('(^|, )owner=[^,]'))"
    severity: warning
    message: "VM {name} in {namespace} has no owner label."
    impact: Nobody can be asked whether the VM is still needed or who to tell before maintenance.
    fix: Add the label owner=<team> to the VM.

  # A running VM must report a connected guest agent. A running VM whose agent
  # state is not known is not judged, and a notice says so.
  - id: guest-agent-required
    table: vms
    when: "row.status == 'Running' && row.agent != 'Connected'"
    severity: warning
    message: "VM {name} in {namespace} is running and its guest agent is not connected."
    impact: The guest's addresses, file systems and clean shutdown are not available.
    fix: Install and start the QEMU guest agent in the guest.

  # VM names are lower case words joined by hyphens, such as billing-db-01.
  - id: vm-naming
    table: vms
    when: "!row.name.matches('^[a-z]+(-[a-z0-9]+)+$')"
    severity: info
    message: "VM {name} in {namespace} does not follow the naming pattern."
    impact: Reports and searches that group VMs by name miss it.
    fix: Rename the VM to lower case words joined by hyphens, such as billing-db-01.
```

## Test the rules without a cluster

`virtlens check-cel` evaluates rules against the demo cluster, or against a fixture bundle, and prints each rule's findings. It exits with an error when a rule cannot be used:

```
virtlens check-cel --rules site-rules.yaml
virtlens check-cel --table vms --expr "row.status == 'Stopped'"
virtlens check-cel --rules site-rules.yaml --fixture <fixture bundle>
```

Each rule prints a line with its check ID and the number of findings, then one line for each finding: the severity, the namespace and name of the VM, and the message. The second command, which tests one expression, prints its findings under the id `SITE-EXPR`. `<fixture bundle>` is a bundle that `virtlens capture` wrote; leave the flag out to use the demo cluster.

## Give VirtLens the rules

Start `virtlens serve` or `virtlens export` with `--rules-file <path>`. VirtLens reads the file once, at start. To change a rule, change the file and restart.

In a pod, put the rules file in a ConfigMap and set `siteRules.configMap` to its name in the chart's values. The key that holds the file is `siteRules.key`, which is `rules.yaml` by default. The chart mounts the ConfigMap as a file and passes `--rules-file` for you. The render fails when `siteRules.configMap` is set and `siteRules.key` is empty.

```
kubectl create configmap site-rules -n virtlens --from-file=rules.yaml=site-rules.yaml
helm upgrade --install virtlens deploy/helm/virtlens -n virtlens --set siteRules.configMap=site-rules
```

Add the `--set` options of your first install to the second command, as [Install, upgrade and remove VirtLens with Helm](install-with-helm.md) says. After the pod restarts, a site finding appears in the Health view with a check ID that starts with `SITE-`.

When the file cannot be read at all, because it is missing, larger than 256 KiB, not YAML, or has no `rules:` list, VirtLens does not start. A mistyped path therefore cannot turn the checks off without notice. A single rule that is wrong does not stop VirtLens: that rule is skipped and the Health view lists it in its notices with the rule's id and the error. A rule is skipped when it does not compile, names a column that its table lacks, gives something other than true or false, has a bad severity, id, link or message word, or repeats an earlier id.

## When a cell is not known

A cell that VirtLens does not know, such as a running fact of a stopped VM or a metric that was not read, is missing from `row`. When `when` reads a missing cell, the expression fails for that row. VirtLens then gives no finding for the row, counts the row in a notice such as "SITE-X could not judge 2 of 50 rows", and does not show those rows as healthy.

To make a missing cell the problem itself, test it first with `has(row.labels)`, as the owner rule in the example does.

## Limits

| Limit | Value | What happens |
| --- | --- | --- |
| Rules in a file | 100 | The rest are reported and skipped. |
| Characters in an expression | 1 024 | The rule is reported and skipped. |
| CEL cost for one row | 10 000 | The row is not known. |
| Time for one rule over all rows | 2 seconds | The rows not reached are not known. |
| Time for all rules in one evaluation | 10 seconds | A rule reached with no time left is not run, and a notice says how many were not evaluated. |
| Findings listed for one rule | 500 | A notice gives the count of the rest. |
| Characters of a message, impact or fix | 500 | The rule is reported and skipped. |
| Characters of a `docUrl` | 2 048 | The rule is reported and skipped. |

VirtLens evaluates the rules once for each snapshot of the cluster. Every user and request that reads that snapshot shares the result.

## What a rule can see

A rule sees only the rows that the signed-in person's own account may read. A person who may not read a table gets a notice for the rules on it, not an empty result. A message is plain text: a value that holds markup or a word in braces is shown as it is and is not expanded again. No rule can write to the cluster or call it, because the language has no such function.

## Clean up

Remove a rule by deleting it from the file and restarting VirtLens. To stop all site rules, remove `--rules-file`, or unset `siteRules.configMap` in the chart. The checks run on a copy of the snapshot in memory and write nothing.

## Next steps

- [Look up a VirtLens health check and how to fix it](reference-health-checks.md)
- [Fix a VirtLens problem by its symptom](troubleshooting.md)
