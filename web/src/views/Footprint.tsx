import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@carbon/react';
import type { Status } from '../api/status';
import { formatBytes, NOT_KNOWN } from '../format';

interface Measure {
  name: string;
  value: string;
  note: string;
}

const NO_STATUS = 'The server has not said. The status has not been read yet, or this server does not report it.';

const known = (name: string, value: string, note = ''): Measure => ({ name, value, note });
const unknown = (name: string, note: string): Measure => ({ name, value: NOT_KNOWN, note });

function measures(status: Status | null): Measure[] {
  const names = ['Refresh interval', 'Cache hit rate', 'API calls per minute', 'Process memory', 'Snapshots held', 'Snapshot memory estimate'];
  if (!status) return names.map((n) => unknown(n, NO_STATUS));
  const f = status.footprint;
  const reads = f.cacheHits + f.cacheMisses;
  const snap = status.snapshotMemory;
  return [
    known('Refresh interval', `${status.refreshIntervalSeconds} seconds`),
    reads > 0
      ? known('Cache hit rate', `${Math.round((f.cacheHits / reads) * 100)}%`, `${f.cacheHits} of ${reads} reads came from the cache.`)
      : unknown('Cache hit rate', 'No read has been made yet, so there is no rate.'),
    known('API calls per minute', String(f.apiCallsPerMinute), 'Calls to the cluster in the last minute, for the whole server.'),
    known('Process memory', formatBytes(f.memoryBytes), 'Heap of the whole server, not one user.'),
    known('Snapshots held', String(f.snapshots)),
    !snap
      ? unknown('Snapshot memory estimate', 'The server did not report it.')
      : snap.estimatedBytes === null
        ? unknown('Snapshot memory estimate', snap.reason ?? 'The server could not size a snapshot it holds.')
        : known(
            'Snapshot memory estimate',
            formatBytes(snap.estimatedBytes),
            `Within ${snap.errorPercent}% of the heap; ${snap.limitBytes === null ? 'no limit on new sign-ins' : `limit ${formatBytes(snap.limitBytes)} for new sign-ins`}.`,
          ),
  ];
}

/** What VirtLens itself costs: how often it reads, how much it calls the cluster, and what it holds in memory. */
export default function Footprint({ status }: { status: Status | null }) {
  return (
    <div className="vl-footprint">
      <Table size="sm" aria-label="Footprint of VirtLens">
        <TableHead>
          <TableRow>
            <TableHeader>Measure</TableHeader>
            <TableHeader>Value</TableHeader>
            <TableHeader>Note</TableHeader>
          </TableRow>
        </TableHead>
        <TableBody>
          {measures(status).map((m) => (
            <TableRow key={m.name}>
              <TableCell>{m.name}</TableCell>
              <TableCell>{m.value}</TableCell>
              <TableCell>{m.note}</TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
  );
}
