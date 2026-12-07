import type { ReportEntry, TableDef } from './api/types';

export const TABLES_PAGE = '/virtlens';
export const REPORTS_PAGE = '/virtlens-reports';
export const HEALTH_PAGE = '/virtlens-health';

/** One entry of the table chooser: a table, or a report, which is a table with a summary above it. */
export interface ChooserItem {
  id: string;
  title: string;
  /** The plugin page that shows it. */
  path: string;
}

export interface ChooserGroup {
  /** The group's name as the API gives it; "" for tables the API gave none. */
  title: string;
  items: ChooserItem[];
}

/** Where an entry opens: a report on the reports page, any other table on the tables page. */
export const itemPath = (id: string, isReport: boolean): string => `${isReport ? REPORTS_PAGE : TABLES_PAGE}/${encodeURIComponent(id)}`;

/**
 * The chooser's groups: the API's groups in the API's order, each with its tables in the API's order. A table whose
 * group the API does not list (an older back end, or a new group) follows, under its own group, so no table is ever
 * left out. A report keeps the report's title and opens on the reports page.
 */
export function chooserGroups(groups: string[], tables: TableDef[], reports: ReportEntry[]): ChooserGroup[] {
  const order = [...groups];
  for (const t of tables) if (!order.includes(t.group ?? '')) order.push(t.group ?? '');
  return order
    .map((title) => ({
      title,
      items: tables
        .filter((t) => (t.group ?? '') === title)
        .map((t) => {
          const report = reports.find((r) => r.id === t.id);
          return { id: t.id, title: report?.title ?? t.title, path: itemPath(t.id, !!report) };
        }),
    }))
    .filter((g) => g.items.length > 0);
}
