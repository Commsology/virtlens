import { Button, InlineNotification, Table, TableBody, TableCell, TableHead, TableHeader, TableRow, Tag } from '@carbon/react';
import { useCallback, useEffect, useRef, useState } from 'react';
import { fetchSession, type Session } from '../api/session';

type Clusters = NonNullable<Session['clusters']>;

/** Why a cluster is not in the total. A cluster nobody opens stays "not read yet", so that note says what to do. */
function why(c: Clusters[number]): string {
  if (!c.signedIn) return 'not signed in';
  if (c.vmsNote === 'not read yet') return `not read yet; open ${c.name} to read it`;
  return c.vmsNote ?? 'not known';
}

/** The sentence under the notice: the total the server gives, the clusters it covers, and each cluster left out with the reason. */
function totalText(vms: NonNullable<Session['summary']>['vms'], clusters: Clusters): string {
  const left = clusters
    .filter((c) => !c.signedIn || c.vms === undefined)
    .map((c) => `${c.name} (${why(c)})`)
    .join(', ');
  if (vms.known === null) return `The VM total is not known: none of the ${vms.clustersTotal} clusters has been read. Not counted: ${left}.`;
  if (vms.clustersCounted === vms.clustersTotal) return `${vms.known.toLocaleString('en-US')} VMs, from all ${vms.clustersTotal} clusters.`;
  return `${vms.known.toLocaleString('en-US')} VMs so far, from ${vms.clustersCounted} of ${vms.clustersTotal} clusters. Not counted: ${left}.`;
}

const POLL_MS = 5000;

type Fresh = { of: Session; session: Session } | null;

/** Read the session again; an answer is kept with the session it replaces. A failed read leaves what is shown. */
async function askAgain(of: Session, signal: AbortSignal, keep: (f: Fresh) => void): Promise<void> {
  try {
    const next = await fetchSession(signal);
    if (!signal.aborted) keep({ of, session: next });
  } catch {
    // the page keeps what it shows; the next tick asks again
  }
}

/**
 * The page for every cluster at once when the page needs one: each cluster, whether the
 * person is signed in to it, and a VM total that adds up only the clusters that were read.
 */
export default function ClusterOverview({ session, onOpen }: { session: Session; onOpen: (cluster: string) => void }) {
  // The session the page was given may be older than the clusters' reads: ask again when the
  // page opens, and keep asking while a signed-in cluster has not been read.
  const [fresh, setFresh] = useState<Fresh>(null);
  const shown = fresh?.of === session ? fresh.session : session;
  const clusters = shown.clusters ?? [];
  const vms = shown.summary?.vms;
  const waiting = clusters.some((c) => c.signedIn && c.vms === undefined && c.vmsNote === 'not read yet');
  // The request now on its way: a tick does not send another while it has not answered.
  const inFlight = useRef<{ signal: AbortSignal; done: boolean } | null>(null);
  const ask = useCallback(
    (signal: AbortSignal) => {
      const now = inFlight.current;
      if (now && !now.done && !now.signal.aborted) return;
      const mine = { signal, done: false };
      inFlight.current = mine;
      void askAgain(session, signal, setFresh).finally(() => {
        mine.done = true;
      });
    },
    [session],
  );
  useEffect(() => {
    const ctl = new AbortController();
    ask(ctl.signal);
    return () => ctl.abort();
  }, [ask]);
  useEffect(() => {
    if (!waiting) return;
    const ctl = new AbortController();
    const timer = setInterval(() => ask(ctl.signal), POLL_MS);
    return () => {
      clearInterval(timer);
      ctl.abort();
    };
  }, [ask, waiting]);
  return (
    <div className="vl-overview">
      <InlineNotification
        kind="info"
        lowContrast
        hideCloseButton
        title="This page shows one cluster at a time"
        subtitle="Choose a cluster to open it. The tables can show all clusters together."
      />
      {vms && <p className="vl-overview-total">{totalText(vms, clusters)}</p>}
      <Table aria-label="Clusters" size="md">
        <TableHead>
          <TableRow>
            <TableHeader>Cluster</TableHeader>
            <TableHeader>Signed in</TableHeader>
            <TableHeader>Signed in as</TableHeader>
            <TableHeader>
              <span className="cds--visually-hidden">Action</span>
            </TableHeader>
          </TableRow>
        </TableHead>
        <TableBody>
          {clusters.map((c) => (
            <TableRow key={c.name}>
              <TableCell>{c.name}</TableCell>
              <TableCell>
                <Tag type={c.signedIn ? 'green' : 'gray'} size="md">
                  {c.signedIn ? 'Signed in' : 'Not signed in'}
                </Tag>
              </TableCell>
              <TableCell>{c.user?.name ?? 'Not known'}</TableCell>
              <TableCell>
                <Button kind="ghost" size="sm" onClick={() => onOpen(c.name)}>
                  {c.signedIn ? `Open ${c.name}` : `Sign in to ${c.name}`}
                </Button>
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
  );
}
