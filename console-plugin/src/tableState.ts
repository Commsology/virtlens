export const DEFAULT_PAGE_SIZE = 25;

/** Everything that makes one view of a table, as it appears in the address. */
export interface TableState {
  q: string;
  filters: string[]; // column:operator:value
  sort: string; // "" or column or column:asc|desc
  page: number;
  pageSize: number;
  columns: string[] | null; // visible columns in order; null means the API's defaults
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

/** The query string of a request for a page: the view without its columns, and always the page size. */
export function rowsQuery(s: TableState): string {
  const rest = serializeTableState({ ...s, columns: null, pageSize: DEFAULT_PAGE_SIZE });
  return `${rest}${rest ? '&' : ''}pageSize=${s.pageSize}`;
}

// In the value part of a filter a backslash escapes the next character: \, is a comma and \\ is a
// backslash. The back end reads the same rule (api/openapi.yaml, the filter parameter).
export const escapeValue = (v: string) => v.replace(/[\\,]/g, '\\$&');

/** Splits the value part of a filter on its unescaped commas, undoing the escapes. */
export function splitValue(raw: string, several: boolean): string[] {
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

export interface ParsedFilter {
  column: string;
  op: string;
  values: string[];
}

export function parseFilter(filter: string): ParsedFilter {
  const [column, op, ...rest] = filter.split(':');
  return { column, op, values: splitValue(rest.join(':'), op === 'in') };
}

/** The values selected for an enum column. */
export function enumSelection(filters: string[], column: string): string[] {
  for (const f of filters) {
    const p = parseFilter(f);
    if (p.column === column && (p.op === 'eq' || p.op === 'in')) return p.values;
  }
  return [];
}

/** The filters with this enum column's selection replaced; an empty selection removes it. */
export function withEnumFilter(filters: string[], column: string, values: string[]): string[] {
  const others = filters.filter((f) => f.split(':')[0] !== column);
  return values.length ? [...others, `${column}:in:${values.map(escapeValue).join(',')}`] : others;
}

/** The filters with one operator of one column replaced; an empty value removes it. */
export function withOperatorFilter(filters: string[], column: string, op: string, value: string): string[] {
  const others = filters.filter((f) => {
    const p = parseFilter(f);
    return !(p.column === column && p.op === op);
  });
  return value === '' ? others : [...others, `${column}:${op}:${escapeValue(value)}`];
}

/** The table named in the address of the plugin's page (/virtlens/<table id>), or null when it names none. */
export function tableIdOf(pathname: string): string | null {
  const base = '/virtlens';
  const rest = pathname.startsWith(base) ? pathname.slice(base.length).replace(/^\/+/, '') : '';
  if (rest === '') return null;
  const first = rest.split('/')[0];
  try {
    return decodeURIComponent(first);
  } catch {
    // Not a valid percent sequence: no table has such a name, and the page says so.
    return first;
  }
}
