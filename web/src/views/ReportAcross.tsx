import { InlineLoading, InlineNotification, Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@carbon/react';
import { useEffect, useState } from 'react';
import { api, type ReportAcross as ReportAcrossResult } from '../api/client';
import type { ReportCard } from '../api/reports';
import ClusterStateTag from '../components/ClusterStateTag';
import InventoryTable from '../components/InventoryTable';
import { formatBytes, NOT_KNOWN } from '../format';

function shown(card: ReportCard | undefined): string {
  if (!card || card.value === null || card.value === undefined) return NOT_KNOWN;
  return card.unit === 'bytes' ? formatBytes(card.value) : card.value.toLocaleString('en-US');
}

/**
 * One report of every cluster the person is signed in to, side by side: a row for each figure the
 * report draws and a column for each cluster. There is no total column, because the figures of a
 * report are not all counts. A cluster that did not answer is a column of its state, and a figure
 * a cluster could not work out is shown as not known with the reason, never as 0. The report's
 * rows below are its registry table for all clusters.
 */
export default function ReportAcross({ id, version = 0, user = '', onSignIn }: { id: string; version?: number; user?: string; onSignIn?: (cluster: string) => void }) {
  const [result, setResult] = useState<ReportAcrossResult | null>(null);
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    const ctl = new AbortController();
    api
      .GET('/api/v1/clusters/reports/{id}', { params: { path: { id } }, signal: ctl.signal })
      .then(({ data }) => {
        if (ctl.signal.aborted) return;
        setFailed(!data);
        if (data) setResult(data);
      })
      .catch(() => !ctl.signal.aborted && setFailed(true));
    return () => ctl.abort();
  }, [id, version]);

  if (failed) return <InlineNotification kind="error" lowContrast hideCloseButton role="alert" title="Could not read the report" subtitle="Try again in a moment." />;
  if (!result) return <InlineLoading description="Reading the report of every cluster…" />;

  const answered = result.clusters.flatMap((c) => (c.report ? [c.report] : []));
  const cards: { id: string; label: string }[] = [];
  for (const report of answered) {
    for (const card of report.summary.cards) {
      if (!cards.some((c) => c.id === card.id)) cards.push({ id: card.id, label: card.label });
    }
  }
  const cardOf = (cluster: ReportAcrossResult['clusters'][number], cardId: string) => cluster.report?.summary.cards.find((c) => c.id === cardId);

  return (
    <div className="vl-across">
      <InlineNotification
        kind={result.notAnswered > 0 ? 'warning' : 'info'}
        lowContrast
        hideCloseButton
        role="status"
        title={result.notAnswered > 0 ? `${result.notAnswered} of ${result.clustersTotal} clusters are not in this view` : 'Every cluster is in this view'}
        subtitle={result.covers}
      />
      <Table aria-label={`${result.title} by cluster`} size="md">
        <TableHead>
          <TableRow>
            <TableHeader>Figure</TableHeader>
            {result.clusters.map((c) => (
              <TableHeader key={c.name}>{c.name}</TableHeader>
            ))}
          </TableRow>
        </TableHead>
        <TableBody>
          <TableRow data-testid="report-states">
            <TableCell>State</TableCell>
            {result.clusters.map((c) => (
              <TableCell key={c.name}>
                <ClusterStateTag state={c.state} message={c.message} />
              </TableCell>
            ))}
          </TableRow>
          {cards.map((card) => (
            <TableRow key={card.id} data-testid={`across-${card.id}`}>
              <TableCell>{card.label}</TableCell>
              {result.clusters.map((c) => {
                const one = cardOf(c, card.id);
                return (
                  <TableCell key={c.name} title={one && one.value === null ? one.reason : undefined}>
                    {shown(one)}
                  </TableCell>
                );
              })}
            </TableRow>
          ))}
        </TableBody>
      </Table>
      <InventoryTable key={id} tableId={id} version={version} user={user} onSignIn={onSignIn} />
    </div>
  );
}
