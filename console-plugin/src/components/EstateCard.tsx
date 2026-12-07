import type { FunctionComponent } from 'react';
import { useTranslation } from 'react-i18next';
import { Alert, Card, CardBody, CardTitle, Spinner, Stack } from '@patternfly/react-core';
import { ApiError, getDashboard } from '../api/client';
import type { DashboardCard } from '../api/types';
import { useLoad } from '../useLoad';
import FigureTile from './FigureTile';

// The dashboard's figures this card shows, by the dashboard's id for each.
const SHOWN = ['totalVMs', 'nodesReady', 'oldSnapshots'] as const;

const NOT_ALLOWED = [401, 403, 404];

/** A figure as it is read: a count, or a count of a whole (3 of 3). */
const written = (c: DashboardCard) => (c.value === null ? null : c.total === undefined ? String(c.value) : `${c.value} of ${c.total}`);

/**
 * The estate card of the VirtLens tab of the console's overview: the VMs, the nodes that are ready and the old
 * snapshots, each a link to the rows it counts. A figure the back end could not count is a dash with its reason.
 * Not drawn at all for a user the API refuses.
 */
const EstateCard: FunctionComponent = () => {
  const { t } = useTranslation('plugin__virtlens');
  const load = useLoad(getDashboard, []);
  const labels: Record<(typeof SHOWN)[number], string> = { totalVMs: t('VMs'), nodesReady: t('Nodes ready'), oldSnapshots: t('Old snapshots') };
  if (load.state === 'error' && load.error instanceof ApiError && NOT_ALLOWED.includes(load.error.status)) return null;
  return (
    <Card isCompact>
      <CardTitle component="h2">{t('Estate')}</CardTitle>
      <CardBody>
        {load.state === 'loading' && <Spinner size="lg" aria-label={t('Loading')} />}
        {load.state === 'error' && (
          <Alert variant="info" isInline isPlain component="h3" title={t('The estate is not known')}>
            {load.error.message}
          </Alert>
        )}
        {load.state === 'ok' && (
          <Stack hasGutter role="group" aria-label={t('Estate figures')}>
            {SHOWN.map((id) => {
              const c = load.value.cards?.find((x) => x.id === id);
              return (
                <FigureTile
                  key={id}
                  label={labels[id]}
                  value={c ? written(c) : null}
                  reason={c ? c.reason : t('VirtLens did not send this figure.')}
                  note={c?.value === null ? undefined : c?.note}
                  to={c?.value !== null && c?.href ? `/virtlens${c.href}` : undefined}
                />
              );
            })}
          </Stack>
        )}
      </CardBody>
    </Card>
  );
};

export default EstateCard;
