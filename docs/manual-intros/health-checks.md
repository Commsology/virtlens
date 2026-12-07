The health checks read the same snapshot of the cluster as the tables and return findings. A check never reads the cluster itself, and it never answers "healthy" for what it could not read. When an input is missing, the check leaves that object out and says so in a notice at the top of the Health page.

Each finding has a message, an impact and a fix, and one of three severities. Findings are listed worst first: error, then warning, then info. A finding links to a page of the KubeVirt, Ceph, Kubernetes or Red Hat documentation that explains the condition.

This page lists the checks that are built in. A site can add rules of its own in a rules file; those rules are loaded when the server starts and are not listed here.

Every check names the resources it needs. When the cluster does not serve one of them, or your own rights do not allow listing it, the check does not run, and the result names the check and the reason. The findings of all checks are also a table, [Findings](table-findings.md).
