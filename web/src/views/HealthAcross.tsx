import { InlineLoading, InlineNotification, Table, TableBody, TableCell, TableHead, TableHeader, TableRow, Tag } from '@carbon/react';
import { useEffect, useState } from 'react';
import { api, type HealthAcross as HealthAcrossResult } from '../api/client';
import InventoryTable from '../components/InventoryTable';
import ClusterStateTag from '../components/ClusterStateTag';
import PageNotice from '../components/PageNotice';
import { NOT_KNOWN } from '../format';

const count = (n: number | undefined) => (n === undefined ? NOT_KNOWN : n.toLocaleString('en-US'));

/**
 * The health of every cluster the person is signed in to, side by side. Each cluster has its own
 * line, from its own findings; a cluster that did not answer shows its state and why, never a
 * count. The sums say which clusters they cover, and the findings themselves are the registry's
 * findings table for all clusters, so each row carries its cluster and the export follows.
 */
export default function HealthAcross({ version = 0, user = '', onSignIn }: { version?: number; user?: string; onSignIn?: (cluster: string) => void }) {
  const [result, setResult] = useState<HealthAcrossResult | null>(null);
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    const ctl = new AbortController();
    api
      .GET('/api/v1/clusters/health', { signal: ctl.signal })
      .then(({ data }) => {
        if (ctl.signal.aborted) return;
        setFailed(!data);
        if (data) setResult(data);
      })
      .catch(() => !ctl.signal.aborted && setFailed(true));
    return () => ctl.abort();
  }, [version]);

  if (failed) return <InlineNotification kind="error" lowContrast hideCloseButton role="alert" title="Could not read the findings" subtitle="Try again in a moment." />;
  if (!result) return <InlineLoading description="Reading the findings of every cluster…" />;

  return (
    <div className="vl-health vl-across">
      <InlineNotification
        kind={result.notAnswered > 0 ? 'warning' : 'info'}
        lowContrast
        hideCloseButton
        role="status"
        title={result.notAnswered > 0 ? `${result.notAnswered} of ${result.clustersTotal} clusters are not in this view` : 'Every cluster is in this view'}
        subtitle={result.covers}
      />
      <Table aria-label="Findings by cluster" size="md">
        <TableHead>
          <TableRow>
            <TableHeader>Cluster</TableHeader>
            <TableHeader>State</TableHeader>
            <TableHeader>Errors</TableHeader>
            <TableHeader>Warnings</TableHeader>
            <TableHeader>Info</TableHeader>
            <TableHeader>Findings</TableHeader>
            <TableHeader>Could not tell</TableHeader>
          </TableRow>
        </TableHead>
        <TableBody>
          {result.clusters.map((c) => (
            <TableRow key={c.name} data-testid={`health-${c.name}`}>
              <TableCell>{c.name}</TableCell>
              <TableCell>
                <ClusterStateTag state={c.state} message={c.message} />
              </TableCell>
              <TableCell>{count(c.health?.counts.error)}</TableCell>
              <TableCell>{count(c.health?.counts.warning)}</TableCell>
              <TableCell>{count(c.health?.counts.info)}</TableCell>
              <TableCell>{count(c.health?.total)}</TableCell>
              <TableCell>{count(c.health?.notices.length)}</TableCell>
            </TableRow>
          ))}
          <TableRow data-testid="health-sum">
            <TableCell>
              <strong>{`The ${result.answered} ${result.answered === 1 ? 'cluster' : 'clusters'} that answered`}</strong>
            </TableCell>
            <TableCell>
              <Tag type="outline" size="md">{`${result.answered} of ${result.clustersTotal}`}</Tag>
            </TableCell>
            <TableCell>{count(result.counts?.error)}</TableCell>
            <TableCell>{count(result.counts?.warning)}</TableCell>
            <TableCell>{count(result.counts?.info)}</TableCell>
            <TableCell>{count(result.findings ?? undefined)}</TableCell>
            <TableCell>{count(result.noticeCount ?? undefined)}</TableCell>
          </TableRow>
        </TableBody>
      </Table>
      {result.findings !== null && result.noticeCount !== null && (
        <p className="cds--type-body-02" data-testid="health-rests-on">
          {`${result.findings.toLocaleString('en-US')} findings from the checks that could run; ${result.noticeCount.toLocaleString('en-US')} things the checks could not tell on these clusters.`}
        </p>
      )}
      {result.clusters.some((c) => c.health && c.health.notices.length > 0) && (
        <PageNotice
          title="Some checks could not tell"
          summary={`${result.noticeCount ?? 0} things were not checked in full on these clusters.`}
          details={result.clusters.flatMap((c) => (c.health ? c.health.notices.map((n) => `${c.name}: ${n}`) : []))}
          testId="health-notices"
        />
      )}
      <InventoryTable key="findings" tableId="findings" version={version} user={user} onSignIn={onSignIn} />
    </div>
  );
}
