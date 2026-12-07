import type { Column, Health, Report, ReportEntry, Row, TableDef, TableRows } from './api/types';
import tablesAnswer from './testdata/tables-demo.json';
import rowsAnswer from './testdata/rows-demo.json';
import reportsAnswer from './testdata/reports-demo.json';
import healthAnswer from './testdata/health-demo.json';

/** The recorded answer of GET /api/v1/tables from `virtlens serve --demo`. */
export const recordedTables = (tablesAnswer as { tables: TableDef[] }).tables;

/** The groups of that answer, in the order the chooser lists them. */
export const recordedTableGroups = (tablesAnswer as { groups: string[] }).groups;

/** The recorded answers of GET /api/v1/tables/{id}?pageSize=5, by table id. */
export const recordedRows = rowsAnswer as unknown as Record<string, TableRows>;

/** The first recorded table with a column that meets the condition, and that column. */
export function tableWith(test: (c: Column) => boolean): { table: TableDef; column: Column } {
  for (const table of recordedTables) {
    const column = table.columns.find(test);
    if (column && recordedRows[table.id]?.rows.length) return { table, column };
  }
  throw new Error('the recorded demo answer has no such column');
}

/** An answer for a table, built from the recorded one with the given changes. */
export function answer(table: TableDef, change: Partial<TableRows> = {}): TableRows {
  return { ...recordedRows[table.id], ...change };
}

export function row(id: string, cells: Row['cells']): Row {
  return { id, cells };
}

const reportsRecorded = reportsAnswer as unknown as { list: { reports: ReportEntry[] }; reports: Record<string, Report>; withRates: Record<string, Report> };

/** The recorded answer of GET /api/v1/reports from `virtlens serve --demo`. */
export const recordedReportList = reportsRecorded.list.reports;

/** The recorded answers of GET /api/v1/reports/{id}, by report id. */
export const recordedReports = reportsRecorded.reports;

/** The recorded answers of a report that takes rates, asked with rates, by report id. */
export const recordedReportsWithRates = reportsRecorded.withRates;

/** The recorded answer of GET /api/v1/health from `virtlens serve --demo`. */
export const recordedHealth = healthAnswer as unknown as Health;

/** Makes the window narrower than 1024 px (true) or wider (false) for the pages' media queries. */
export function narrow(on: boolean): void {
  window.matchMedia = ((query: string) => ({
    matches: on && query.includes('max-width'),
    media: query,
    onchange: null,
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
    addListener: () => undefined,
    removeListener: () => undefined,
    dispatchEvent: () => false,
  })) as unknown as typeof window.matchMedia;
}
