import { InlineNotification, SkeletonText, Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@carbon/react';
import { useEffect, useState } from 'react';
import { fetchDashboard, type Dashboard, type DashboardCard, type DashboardChart, type DashboardPoint } from '../api/dashboard';
import { formatBytes, NOT_KNOWN } from '../format';

// The summary is one printed page, so a long list is cut to its largest rows and says how many it left out.
const MAX_ROWS = 8;

const TOTALS = ['totalVMs', 'runningVMs', 'stoppedVMs', 'vcpusAllocated', 'nodesReady', 'oldSnapshots'];

function cardValue(c: DashboardCard) {
  if (c.value === null || c.value === undefined) return `Not known. ${c.reason ?? ''}`.trim();
  return c.total !== undefined ? `${c.value} of ${c.total}` : String(c.value);
}

const chart = (d: Dashboard, id: string): DashboardChart | undefined => d.charts.find((c) => c.id === id);

const byValue = (points: DashboardPoint[]) => [...points].sort((a, b) => b.value - a.value || a.label.localeCompare(b.label));

function More({ left, noun }: { left: number; noun: string }) {
  return left > 0 ? <p className="vl-summary-note">{left} more {noun} are not listed.</p> : null;
}

function Unknown({ c }: { c?: DashboardChart }) {
  return <p className="vl-summary-note">Not known. {c?.reason ?? 'The server did not report it.'}</p>;
}

function CountTable({ c, heading, value, noun, titled }: { c: DashboardChart | undefined; heading: string; value: string; noun: string; titled?: boolean }) {
  if (!c || c.state !== 'ok') return <Unknown c={c} />;
  const sorted = byValue(c.points);
  return (
    <>
      {titled && <h3>{c.title}</h3>}
      <Table size="sm" aria-label={c.title}>
        <TableHead>
          <TableRow>
            <TableHeader>{heading}</TableHeader>
            <TableHeader>{value}</TableHeader>
          </TableRow>
        </TableHead>
        <TableBody>
          {sorted.slice(0, MAX_ROWS).map((p) => (
            <TableRow key={p.label}>
              <TableCell>{p.label}</TableCell>
              <TableCell>{p.value}</TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      <More left={sorted.length - MAX_ROWS} noun={noun} />
    </>
  );
}

function NodeTable({ d }: { d: Dashboard }) {
  const vms = chart(d, 'vmsPerNode');
  if (!vms || vms.state !== 'ok') return <Unknown c={vms} />;
  const known = (id: string) => {
    const c = chart(d, id);
    return c?.state === 'ok' ? new Map(c.points.map((p) => [p.label, p.value])) : new Map<string, number>();
  };
  const vcpus = known('vcpuPerNode');
  const memory = known('memoryPerNode');
  const sorted = byValue(vms.points);
  return (
    <>
      <Table size="sm" aria-label="Nodes with the most VMs">
        <TableHead>
          <TableRow>
            <TableHeader>Node</TableHeader>
            <TableHeader>VMs</TableHeader>
            <TableHeader>vCPUs allocated</TableHeader>
            <TableHeader>Memory allocated</TableHeader>
          </TableRow>
        </TableHead>
        <TableBody>
          {sorted.slice(0, MAX_ROWS).map((p) => (
            <TableRow key={p.label}>
              <TableCell>{p.label}</TableCell>
              <TableCell>{p.value}</TableCell>
              <TableCell>{vcpus.get(p.label) ?? NOT_KNOWN}</TableCell>
              <TableCell>{memory.has(p.label) ? formatBytes(memory.get(p.label)!) : NOT_KNOWN}</TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
      <More left={sorted.length - MAX_ROWS} noun="nodes" />
    </>
  );
}

/** A one-page summary of the estate for a status report. It prints with the browser's own Print: the app never opens the dialog. */
export default function Summary({ version, clusterName, clusterAddress, takenAt }: { version: number; clusterName: string; clusterAddress?: string; takenAt?: string }) {
  const [data, setData] = useState<Dashboard | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    const ctl = new AbortController();
    fetchDashboard(ctl.signal)
      .then((d) => {
        setData(d);
        setError(null);
      })
      .catch((err) => {
        if (!ctl.signal.aborted) setError(err instanceof Error ? err.message : 'The summary could not be read.');
      });
    return () => ctl.abort();
  }, [version]);

  if (error && !data) {
    return <InlineNotification kind="error" lowContrast hideCloseButton role="alert" title="Could not read the summary" subtitle={error} />;
  }
  if (!data) return <SkeletonText paragraph lineCount={3} />;

  const findings = data.cards.find((c) => c.id === 'findings');
  const severities = chart(data, 'findingsBySeverity');
  const notes = [...new Set(data.cards.filter((c) => TOTALS.includes(c.id) && c.note).map((c) => c.note!))];
  return (
    <article className="vl-summary" data-testid="summary">
      <header>
        <h1>Estate summary</h1>
        <p className="vl-summary-meta">
          <strong>{clusterName}</strong>
          {clusterAddress && <span className="vl-summary-address"> ({clusterAddress})</span>}
          {takenAt && ` · Data from ${new Date(takenAt).toLocaleString()}`}
        </p>
        <p className="vl-summary-hint">To print this page, use your browser&apos;s Print. It fits one sheet.</p>
      </header>
      <section aria-label="Totals">
        <h2>Totals</h2>
        <dl className="vl-summary-totals">
          {data.cards
            .filter((c) => TOTALS.includes(c.id))
            .map((c) => (
              <div key={c.id}>
                <dt>{c.label}</dt>
                <dd>{cardValue(c)}</dd>
              </div>
            ))}
        </dl>
        {notes.map((n) => (
          <p key={n} className="vl-summary-note">
            {n}
          </p>
        ))}
      </section>
      <section aria-label="Findings">
        <h2>Findings</h2>
        {findings && findings.value !== null && findings.value !== undefined && severities?.state === 'ok' ? (
          <CountTable c={severities} heading="Severity" value="Findings" noun="severities" />
        ) : (
          <p className="vl-summary-note">No findings are shown. {findings?.reason ?? severities?.reason ?? 'Health checks are not available yet.'}</p>
        )}
      </section>
      <section aria-label="Nodes">
        <h2>Nodes</h2>
        <NodeTable d={data} />
      </section>
      <section aria-label="Storage">
        <h2>Storage</h2>
        <div className="vl-summary-tables">
          <div>
            <CountTable c={chart(data, 'pvcsPerClass')} heading="Storage class" value="PVCs" noun="storage classes" titled />
          </div>
          <div>
            <CountTable c={chart(data, 'pvcStatus')} heading="PVC status" value="PVCs" noun="statuses" titled />
          </div>
        </div>
      </section>
    </article>
  );
}
