import type { FunctionComponent } from 'react';
import { useTranslation } from 'react-i18next';
import { useLocation } from 'react-router-dom';
import { EmptyState, EmptyStateBody } from '@patternfly/react-core';
import SearchIcon from '@patternfly/react-icons/dist/js/icons/search-icon';
import { tableIdOf } from '../tableState';
import { itemPath } from '../catalogue';
import { useCatalogue } from '../useCatalogue';
import PageFrame from './PageFrame';
import TableSkeleton from './TableSkeleton';
import TableView, { csvOffer } from './TableView';

/** The VirtLens page: every table the API lists, one at a time, chosen beside it. */
const VirtLensPage: FunctionComponent = () => {
  const { t } = useTranslation('plugin__virtlens');
  const location = useLocation();
  const catalogue = useCatalogue();
  const { tables } = catalogue;

  const wanted = tableIdOf(location.pathname);
  const list = tables.state === 'ok' ? tables.value.tables : [];
  const table = wanted === null ? list[0] : list.find((x) => x.id === wanted);
  const isReport = catalogue.reports.state === 'ok' && !!table && catalogue.reports.value.some((r) => r.id === table.id);

  return (
    <PageFrame
      help={{ page: 'virtlens', table: table?.id }}
      csv={table ? csvOffer(table, location.search) : null}
      groups={catalogue.groups}
      groupsError={tables.state === 'error' ? tables.error.message : undefined}
      current={table ? itemPath(table.id, isReport) : null}
      title={table?.title}
    >
      {tables.state === 'loading' && <TableSkeleton />}
      {tables.state === 'ok' &&
        (table ? (
          <TableView key={table.id} table={table} />
        ) : (
          <EmptyState titleText={t('No such table')} headingLevel="h2" icon={SearchIcon}>
            <EmptyStateBody>{t('There is no table called {{name}}.', { name: wanted })}</EmptyStateBody>
          </EmptyState>
        ))}
    </PageFrame>
  );
};

export default VirtLensPage;
