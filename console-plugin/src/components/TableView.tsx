import { useEffect, useState } from 'react';
import type { FunctionComponent } from 'react';
import { useTranslation } from 'react-i18next';
import { useHistory, useLocation } from 'react-router-dom';
import { Alert } from '@patternfly/react-core';
import { getRows } from '../api/client';
import type { TableDef, TableRows } from '../api/types';
import { DEFAULT_PAGE_SIZE, parseTableState, rowsQuery, serializeTableState } from '../tableState';
import type { TableState } from '../tableState';
import { useUserKey } from '../user';
import type { CsvOffer } from './ExportMenu';
import GenericTable from './GenericTable';
import SavedViews from './SavedViews';
import TableSkeleton from './TableSkeleton';

export type Loaded<T> = { key: string; value?: T; error?: string };

/** The table as CSV: every page, for the search, filters, sort and columns of the view in the address. */
export function csvOffer(table: TableDef, search: string): CsvOffer {
  const query = serializeTableState({ ...parseTableState(search), page: 1, pageSize: DEFAULT_PAGE_SIZE });
  return { path: `/api/v1/tables/${encodeURIComponent(table.id)}.csv${query ? `?${query}` : ''}`, name: `${table.id}.csv` };
}

/**
 * One table of the API with the view the address holds: search, filters, sort, page and columns. The
 * address is the page's own, so the same view serves the inventory page and a report page.
 */
const TableView: FunctionComponent<{ table: TableDef }> = ({ table }) => {
  const { t } = useTranslation('plugin__virtlens');
  const history = useHistory();
  const location = useLocation();
  const state = parseTableState(location.search);
  const key = `${table.id}?${rowsQuery(state)}`;
  const user = useUserKey();
  const [result, setResult] = useState<Loaded<TableRows> | null>(null);

  useEffect(() => {
    let live = true;
    getRows(table.id, parseTableState(location.search)).then(
      (value) => live && setResult({ key, value }),
      (e: Error) => live && setResult({ key, error: e.message }),
    );
    return () => {
      live = false;
    };
    // The key says everything the request depends on.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key]);

  const onStateChange = (next: TableState) => {
    const query = serializeTableState(next);
    history.push(`${location.pathname}${query ? `?${query}` : ''}`);
  };
  const current = result?.key === key ? result : null;
  const shown = result?.value && result.value.table === table.id ? result.value : null;

  return (
    <>
      {current?.error && (
        <Alert component="h3" variant="danger" isInline title={t('Could not read this table')}>
          {current.error}
        </Alert>
      )}
      {!shown && !current?.error && <TableSkeleton />}
      {shown && (
        <GenericTable
          table={table}
          data={shown}
          state={state}
          onStateChange={onStateChange}
          onOpen={(path) => history.push(path)}
          toolbarItems={<SavedViews tableId={table.id} user={user} state={state} onApply={onStateChange} />}
        />
      )}
    </>
  );
};

export default TableView;
