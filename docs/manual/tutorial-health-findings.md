# Read the health findings of your cluster in VirtLens

Open the Health view, narrow the findings by severity, and read one finding's impact and fix. Allow about 10 minutes. The screenshots come from example data.

![Read the health findings of your cluster: a diagram of You, Health view, Finding, API server, Impact and fix, drawn inside Your browser, VirtLens, OpenShift cluster.](images/tutorial-health-findings.drawio.svg)

[Download the diagram](images/tutorial-health-findings.drawio.svg) to open and edit it in draw.io.

Bold labels show what you open. Grey frames show the surrounding context.

1. Health view counts findings by severity.
2. A finding names the object.
3. Impact and fix say what to do.

## Terms used in this page

- **Finding**: the result of one health check about one or more objects. It has a severity of error, warning or information.
- **Check**: one rule that VirtLens applies to what it reads, for example "a volume claim that stays Pending". Each check has a code such as `ST001`.
- **Impact** and **Fix**: the two lines of a finding that say what the problem causes and what to do about it.

## Goal

At the end, you know how many findings your cluster has at each severity, and you have read what one error means and how to fix it.

## Before you start

- A signed-in VirtLens. [Sign in to VirtLens for the first time and look around](tutorial-first-sign-in.md) shows how.
- Any account that may list VMs. A check can only judge what your account may read.

## Step 1: Open the Health view

In the side navigation, choose "Health". The view opens with a yellow box if some checks could not tell, then tabs that count the findings by severity. In the example data there were 112 findings: 1 error, 45 warnings and 66 of information:

![The Health view with the tabs All 112, Error 1, Warning 45 and Info 66, and a list of findings](images/health-view.png)

The yellow box "Some checks could not tell" names the checks that could not read something and why. A check that could not read its data does not report "healthy": it says so there.

## Step 2: Open the worst finding

The list shows the worst severity first. Choose the arrow at the left of the first row. The row opens and shows three lines. Impact says what the problem causes, Fix says what to do, and Read more links to the documentation and to the object:

![The first finding open: the claim kube-system/obj-1703 has been Pending for 14 days, with its Impact and Fix lines](images/health-finding-open.png)

## Step 3: Narrow the list

Choose the tab "Warning". The address in the browser now holds `severity=warning`, so you can send the view to a colleague. Use the lists Type and Namespace to narrow it further:

![The Health view on the Warning tab, with warnings about worker nodes and network policies](images/health-warnings.png)

A finding about a VM links to the VM, in the VMs table.

## Check that it worked

The tab counts add up: the All count is the sum of the Error, Warning and Info counts. The first finding names an object that you can open.

## If something else appears

- A finding says a check could not tell: see [Why do I see Not known or a dash?](troubleshooting.md#why-do-i-see-not-known-or-a-dash)
- You want to know what a code such as `ST001` checks: see [Health checks](reference-health-checks.md).
- The view is empty: see [Why is a VirtLens table empty?](troubleshooting.md#why-is-a-virtlens-table-empty)

## Next steps

Clean up first. VirtLens changed nothing in the cluster, so there is nothing to remove there. If the header has a "Sign out" button, choose it when you finish. If you started VirtLens on your computer with `virtlens serve`, press Ctrl+C in its terminal to stop it.

Then continue:

- [Run the VirtLens reports and read their cards](tutorial-reports.md)
- [Understand a dash or "Not known" in a VirtLens table](not-known.md)
