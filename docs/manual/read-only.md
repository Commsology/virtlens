# How VirtLens reads your cluster with your own token

VirtLens reads the cluster with the token of the person who is signed in, and only reads. Each person sees what they could see with `oc get`.

![How VirtLens reads your cluster with your token: a diagram of You, Your token, Read-only calls, API server, drawn inside Your browser, VirtLens, OpenShift cluster.](images/read-only.drawio.svg)

[Download the diagram](images/read-only.drawio.svg) to open and edit it in draw.io.

Bold labels show how a read works. Grey frames show the surrounding context.

1. You present your own token.
2. VirtLens makes only read calls with it.

The API server answers with what your token may read.

## Terms used in this page

- **Read-only**: VirtLens sends only requests that read objects. It sends no request that creates, updates or deletes one.
- **Full-read user**: a user who may list every kind of object that VirtLens reads, in every namespace.
- **Limited user**: any other user, for example a member of one application team.
- **Refusal**: a read that the cluster's API refused for this user. VirtLens lists each refusal in a banner, with a role that would allow the read.

## VirtLens uses your own token for every request

Each request that VirtLens sends to the cluster carries the token of the person who asked. VirtLens does not use a service account to read on a person's behalf, and it does not act as another user. The cluster therefore decides what each person sees, by the rights it has given that person.

A full-read user and a limited user see different tables from the same VirtLens. A limited user sees only the objects in the namespaces they may read.

## A banner says what you cannot see

When the cluster refuses a read, VirtLens does not hide the fact. A banner names each kind of object that you cannot read and the role that would allow it. A table that depends on a refused object shows "Not known" in the cells that need it. [Understand a dash or "Not known" in a VirtLens table](not-known.md) explains what that means.

## VirtLens never changes the cluster

The program creates, updates and deletes no object in the cluster. The tests check this: the fake cluster that they use fails the test on any request that is not a GET, except the two review requests (SelfSubjectReview and SelfSubjectAccessReview) that ask the cluster who you are and what you may read, which store nothing.

The one exception is the optional checkups feature, which is off unless the administrator starts VirtLens with `--enable-checkups`. A checkup creates objects, so it asks you to confirm the namespace first.

## What else VirtLens contacts

VirtLens sends requests to the cluster's API. When the administrator has set them up, it also asks the cluster's monitoring service for usage figures and the cluster's log store for the audit log. It sends no usage report to any other place. It makes no update check unless the administrator starts it with `--update-check`: then, once a day, it reads the project's public list of releases on GitHub and sends nothing about you or the cluster. [PRIVACY.md](https://github.com/neil1taylor/virtlens/blob/main/PRIVACY.md) has the detail.

This manual is part of the program. It works with no network, and its pages load nothing from any other place.
