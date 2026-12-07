import { listReports, listTableGroups } from './api/client';
import type { ReportEntry, TableList } from './api/types';
import { chooserGroups } from './catalogue';
import type { ChooserGroup } from './catalogue';
import { useLoad } from './useLoad';
import type { Load } from './useLoad';

export interface Catalogue {
  /** The tables and their groups, as the API lists them. */
  tables: Load<TableList>;
  /** The reports the API lists. */
  reports: Load<ReportEntry[]>;
  /** The chooser's groups once the tables are read; a report list that failed only makes reports open as plain tables. */
  groups: ChooserGroup[] | null;
}

/** What the chooser lists, read once when a page opens: the tables with their groups, and the reports. */
export function useCatalogue(): Catalogue {
  const tables = useLoad(listTableGroups, []);
  const reports = useLoad(listReports, []);
  const groups =
    tables.state === 'ok' && reports.state !== 'loading' ? chooserGroups(tables.value.groups, tables.value.tables, reports.state === 'ok' ? reports.value : []) : null;
  return { tables, reports, groups };
}
