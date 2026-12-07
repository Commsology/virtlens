export const DEFAULT_PAGE_SIZE = 25;

/** Everything that makes one view of a table, as it appears in the URL. */
export interface TableState {
  q: string;
  filters: string[]; // column:operator:value
  sort: string; // "" or column or column:asc|desc
  page: number;
  pageSize: number;
  columns: string[] | null; // visible columns in order; null means not chosen yet
}

function positiveInt(raw: string | null, fallback: number): number {
  const n = Number(raw);
  return raw !== null && Number.isInteger(n) && n >= 1 ? n : fallback;
}

export function parseTableState(search: string): TableState {
  const p = new URLSearchParams(search);
  const columns = p.get('columns');
  return {
    q: p.get('q') ?? '',
    filters: p.getAll('filter'),
    sort: p.get('sort') ?? '',
    page: positiveInt(p.get('page'), 1),
    pageSize: positiveInt(p.get('pageSize'), DEFAULT_PAGE_SIZE),
    columns: columns ? columns.split(',') : null,
  };
}

// Colons and commas separate parts of a value and are safe in a query string; keep them readable.
const enc = (s: string) => encodeURIComponent(s).replace(/%3A/gi, ':').replace(/%2C/gi, ',');

/** The query string for a state, without the leading "?". The default view gives "". */
export function serializeTableState(s: TableState): string {
  const parts: string[] = [];
  if (s.q) parts.push(`q=${enc(s.q)}`);
  for (const f of s.filters) parts.push(`filter=${enc(f)}`);
  if (s.sort) parts.push(`sort=${enc(s.sort)}`);
  if (s.page !== 1) parts.push(`page=${s.page}`);
  if (s.pageSize !== DEFAULT_PAGE_SIZE) parts.push(`pageSize=${s.pageSize}`);
  if (s.columns) parts.push(`columns=${s.columns.map(enc).join(',')}`);
  return parts.join('&');
}

// In the value part of a filter a backslash escapes the next character: \, is a comma and \\ is a
// backslash. The server (internal/tables/query.go) reads the same rule.
const escapeValue = (v: string) => v.replace(/[\\,]/g, '\\$&');

/** Splits the value part of a filter on its unescaped commas, undoing the escapes. */
function splitValue(raw: string, several: boolean): string[] {
  const out: string[] = [''];
  for (let i = 0; i < raw.length; i++) {
    if (raw[i] === '\\' && i + 1 < raw.length) out[out.length - 1] += raw[++i];
    else if (raw[i] === ',' && several) out.push('');
    else out[out.length - 1] += raw[i];
  }
  return out;
}

/** A filter on one value of a column. */
export function eqFilter(column: string, value: string): string {
  return `${column}:eq:${escapeValue(value)}`;
}

/** The values selected for an enum column. */
export function enumSelection(filters: string[], column: string): string[] {
  for (const f of filters) {
    const [col, op, ...rest] = f.split(':');
    if (col === column && (op === 'eq' || op === 'in')) return splitValue(rest.join(':'), op === 'in');
  }
  return [];
}

/** The filters with this enum column's selection replaced; an empty selection removes it. */
export function withEnumFilter(filters: string[], column: string, values: string[]): string[] {
  const others = filters.filter((f) => f.split(':')[0] !== column);
  return values.length ? [...others, `${column}:in:${values.map(escapeValue).join(',')}`] : others;
}

/** The VM whose drawer is open, as ns/name, or null. It is not part of the table's own state: changing the view closes the drawer. */
export function openVM(search: string): string | null {
  const id = new URLSearchParams(search).get('vm');
  return id && id.includes('/') ? id : null;
}

/** The query string for a state with one VM's drawer open, without the leading "?". */
export function withOpenVM(state: TableState, id: string | null): string {
  const base = serializeTableState(state);
  if (id === null) return base;
  const vm = `vm=${encodeURIComponent(id).replace(/%2F/gi, '/')}`;
  return base ? `${base}&${vm}` : vm;
}
