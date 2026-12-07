import type { FunctionComponent } from 'react';
import { useTranslation } from 'react-i18next';
import { Card, CardBody, CardTitle, List, ListItem, Spinner } from '@patternfly/react-core';
import { listReports } from '../api/client';
import { useLoad } from '../useLoad';
import RouterLink from './RouterLink';

/**
 * The reports card of the VirtLens tab of the console's overview: a link to each report the back end lists. When the
 * list cannot be read the card is not drawn; the findings and estate cards say why VirtLens did not answer.
 */
const ReportsCard: FunctionComponent = () => {
  const { t } = useTranslation('plugin__virtlens');
  const load = useLoad(listReports, []);
  if (load.state === 'error') return null;
  return (
    <Card isCompact>
      <CardTitle component="h2">{t('Reports')}</CardTitle>
      <CardBody>
        {load.state === 'loading' ? (
          <Spinner size="lg" aria-label={t('Loading')} />
        ) : (
          <List isPlain aria-label={t('Reports')}>
            {load.value.map((r) => (
              <ListItem key={r.id}>
                <RouterLink to={`/virtlens-reports/${encodeURIComponent(r.id)}`}>{r.title}</RouterLink>
              </ListItem>
            ))}
          </List>
        )}
      </CardBody>
    </Card>
  );
};

export default ReportsCard;
