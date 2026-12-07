import { useEffect, useState } from 'react';
import type { FunctionComponent } from 'react';
import { useTranslation } from 'react-i18next';
import { Card, CardBody, CardTitle, Content, Gallery, Stack, StackItem } from '@patternfly/react-core';
import { getVMMetrics } from '../api/client';
import type { Dial, VMMetrics } from '../api/types';
import { formatDial } from '../format';
import { useLoad } from '../useLoad';
import { NotKnown } from './CellView';
import ErrorState from './ErrorState';
import Loading from './Loading';
import TabSection from './TabSection';

const stillLoading = (m: VMMetrics) => m.series.state === 'loading' || m.availability.state === 'loading' || m.loading === true;

/** A figure with what it is read against: 1.5 of 4 cores, 2 GiB of 4 GiB. A percentage has no capacity. */
function figure(d: Dial & { value: number }): string {
  const cores = d.unit === 'cores' ? ' cores' : '';
  return d.max && d.unit !== 'percent' ? `${formatDial(d.unit, d.value)} of ${formatDial(d.unit, d.max)}${cores}` : `${formatDial(d.unit, d.value)}${cores}`;
}

interface DialCardProps {
  label: string;
  value: number | null;
  max: number | null;
  unit: string;
  reason?: string;
  note?: string;
}

const DialCard: FunctionComponent<DialCardProps> = ({ label, value, max, unit, reason, note }) => (
  <Card isCompact isFullHeight role="group" aria-label={label}>
    <CardTitle component="h3">{label}</CardTitle>
    <CardBody>
      <Stack hasGutter>
        <StackItem>
          <Content component="p" className="pf-v6-u-font-size-xl">
            {value === null ? <NotKnown /> : figure({ value, max, unit })}
          </Content>
        </StackItem>
        {value === null && reason && (
          <StackItem>
            <Content component="small">{reason}</Content>
          </StackItem>
        )}
        {note && (
          <StackItem>
            <Content component="small">{note}</Content>
          </StackItem>
        )}
      </Stack>
    </CardBody>
  </Card>
);

const VMDials: FunctionComponent<{ ns: string; name: string; pollMs: number }> = ({ ns, name, pollMs }) => {
  const { t } = useTranslation('plugin__virtlens');
  const [tick, setTick] = useState(0);
  const metrics = useLoad(() => getVMMetrics(ns, name), [ns, name, tick]);

  // While the back end is still reading Prometheus, ask again, as the standalone page does.
  useEffect(() => {
    if (metrics.state !== 'ok' || !stillLoading(metrics.value)) return undefined;
    const timer = setTimeout(() => setTick((n) => n + 1), pollMs);
    return () => clearTimeout(timer);
  }, [metrics, pollMs]);

  const labels: Record<string, string> = {
    cpu: t('CPU'),
    cpuReady: t('CPU ready'),
    memory: t('Memory'),
    storage: t('Storage'),
    netRx: t('Network in'),
    netTx: t('Network out'),
    iopsRead: t('Read IOPS'),
    iopsWrite: t('Write IOPS'),
    latencyRead: t('Read latency'),
    latencyWrite: t('Write latency'),
  };

  return (
    <TabSection title={t('Usage')}>
      {metrics.state === 'loading' && <Loading />}
      {metrics.state === 'error' && <ErrorState error={metrics.error} section={t('Usage')} unavailable={t('Metrics are not available')} />}
      {metrics.state === 'ok' && (
        <>
          {metrics.value.series.state === 'unavailable' && metrics.value.series.reason && (
            <Content component="p">{t('History: {{reason}}', { reason: metrics.value.series.reason })}</Content>
          )}
          <Gallery hasGutter minWidths={{ default: '14rem' }}>
            <DialCard
              label={t('Availability')}
              unit="percent"
              value={metrics.value.availability.state === 'known' ? metrics.value.availability.percent : null}
              max={null}
              reason={metrics.value.availability.state === 'loading' ? t('Reading Prometheus.') : metrics.value.availability.reason}
              note={
                metrics.value.availability.state !== 'known'
                  ? undefined
                  : metrics.value.availability.sinceCreated
                    ? t('Since the VM was created.')
                    : t('Over {{days}} days.', { days: Math.round((metrics.value.availability.windowSeconds ?? 0) / 86400) })
              }
            />
            {Object.entries(labels).flatMap(([id, label]) => {
              const d = metrics.value.dials[id];
              return d ? [<DialCard key={id} label={label} value={d.value} max={d.max} unit={d.unit} reason={d.reason} note={d.note} />] : [];
            })}
          </Gallery>
        </>
      )}
    </TabSection>
  );
};

export default VMDials;
