Hand-written bundle for the Nodes table. Four nodes, each a case:

- edge-a: 7.5 allocatable cores and 30 GiB. Three running instances of 4, 8 and 12 vCPUs
  and 2, 4 and 8 GiB, plus a finished and a failed one that must not count.
  24 / 7.5 = 3.2 CPU overcommit; 14 / 30 = 0.47 memory overcommit.
- edge-b: cordoned, not ready, disk pressure, three taints (one without a value, one with an
  empty value), 3 allocatable cores, one instance of 10 vCPUs: 10 / 3 = 3.33; no virt-handler.
- edge-c: nothing at all but a name. Every fact is not known.
- edge-d: three roles, a bare metal profile with hyper-threading (48 logical, 24 cores), status
  Unknown, virt-handler not ready, an instance whose running topology (4 vCPUs, 6 GiB) is
  smaller than its spec (8 vCPUs, 8 GiB): 4 / 40 = 0.1 and 6 / 15 = 0.4.
