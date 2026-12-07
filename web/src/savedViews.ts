import { parseTableState, serializeTableState, type TableState } from './tableUrl';

export const MAX_VIEWS = 50;
export const MAX_NAME = 60;
export const MAX_LINK = 4096;
const MAX_FILTERS = 20;
const MAX_FIELD = 512;
const MAX_PAGE_SIZE = 500;
const TABLE_ID = /^[A-Za-z][A-Za-z0-9_-]{0,63}$/;

/**
 * A saved view is a table and how it is shown: never rows, never a credential. The server decides
 * whether the table and every column in it still exist (GET /api/v1/views/check); this module only
 * keeps the views and turns them into links and back.
 */
export interface SavedView {
  name: string;
  table: string;
  q: string;
  filters: string[];
  sort: string;
  columns: string[] | null;
  pageSize: number;
}

export type Result = { ok: true } | { ok: false; reason: string };

const KEY = 'virtlens.views';
/** Views are kept per signed-in user: a browser may be used by more than one. */
const keyFor = (user: string) => `${KEY}.${user}`;

const isStrings = (x: unknown, max: number): x is string[] => Array.isArray(x) && x.length <= max && x.every((s) => typeof s === 'string' && s.length <= MAX_FIELD);

function isView(x: unknown): x is SavedView {
  if (!x || typeof x !== 'object') return false;
  const v = x as Record<string, unknown>;
  return (
    typeof v.name === 'string' &&
    v.name.trim() !== '' &&
    v.name.length <= MAX_NAME &&
    typeof v.table === 'string' &&
    TABLE_ID.test(v.table) &&
    typeof v.q === 'string' &&
    v.q.length <= MAX_FIELD &&
    isStrings(v.filters, MAX_FILTERS) &&
    typeof v.sort === 'string' &&
    v.sort.length <= MAX_FIELD &&
    (v.columns === null || isStrings(v.columns, 200)) &&
    typeof v.pageSize === 'number' &&
    Number.isInteger(v.pageSize) &&
    v.pageSize >= 1 &&
    v.pageSize <= MAX_PAGE_SIZE
  );
}

/** Whether views are kept in browser storage. With no signed-in user there is nobody to key them to, so they last for the page session only. */
export function persistsViews(user: string): boolean {
  return user !== '';
}

let sessionViews: SavedView[] = [];

/** The views kept for the user, and how many stored entries could not be read. */
export function loadViews(user: string): { views: SavedView[]; unreadable: number } {
  if (!persistsViews(user)) return { views: sessionViews, unreadable: 0 };
  try {
    const raw: unknown = JSON.parse(localStorage.getItem(keyFor(user)) ?? '[]');
    if (!Array.isArray(raw)) return { views: [], unreadable: 0 };
    const views = raw.filter(isView).slice(0, MAX_VIEWS);
    return { views, unreadable: raw.length - views.length };
  } catch {
    return { views: [], unreadable: 0 };
  }
}

function keep(user: string, views: SavedView[]): Result {
  if (!persistsViews(user)) {
    sessionViews = views;
    return { ok: true };
  }
  try {
    localStorage.setItem(keyFor(user), JSON.stringify(views));
    return { ok: true };
  } catch {
    return { ok: false, reason: 'This browser would not keep the view (its storage is blocked or full).' };
  }
}

const sameName = (a: string, b: string) => a.trim().toLowerCase() === b.trim().toLowerCase();

export function addView(user: string, view: SavedView): Result {
  const name = view.name.trim();
  if (name === '') return { ok: false, reason: 'Give the view a name.' };
  if (name.length > MAX_NAME) return { ok: false, reason: `A name can have at most ${MAX_NAME} characters.` };
  const { views } = loadViews(user);
  if (views.some((v) => v.table === view.table && sameName(v.name, name))) return { ok: false, reason: `A view called "${name}" already exists for this table.` };
  if (views.length >= MAX_VIEWS) return { ok: false, reason: `You can keep at most ${MAX_VIEWS} views. Delete one first.` };
  return keep(user, [...views, { ...view, name }]);
}

export function removeView(user: string, table: string, name: string): void {
  const { views } = loadViews(user);
  keep(user, views.filter((v) => !(v.table === table && v.name === name)));
}

type Settings = Omit<SavedView, 'name'>;
const stateOf = (v: Settings): TableState => ({ q: v.q, filters: v.filters, sort: v.sort, page: 1, pageSize: v.pageSize, columns: v.columns });

/** The query string of a view, without the leading "?". It never has a page. */
export function viewSearch(view: Settings): string {
  return serializeTableState(stateOf(view));
}

/** An address that opens the view: the table is the path and the settings are the query. */
export function viewLink(origin: string, view: Settings): string {
  const qs = viewSearch(view);
  return `${origin}/${view.table}${qs ? `?${qs}` : ''}`;
}

/** A view of this table state. The columns are the ones shown now; the page is not part of a view. */
export function viewFromState(name: string, table: string, state: TableState, visible: string[]): SavedView {
  return { name, table, q: state.q, filters: state.filters, sort: state.sort, columns: visible, pageSize: state.pageSize };
}

function decoded(segment: string): string {
  try {
    return decodeURIComponent(segment);
  } catch {
    return '';
  }
}

/**
 * Reads a link or an address (path and query) into a view's settings. Only the table and the settings
 * a view has are read: the host, a page, an open VM and any other parameter are ignored, so nothing else
 * in a pasted address is kept. Whether the columns and filters are real is for the server to say.
 */
export function viewFromLink(text: string): { ok: true; view: Settings } | { ok: false; reason: string } {
  const trimmed = text.trim();
  if (trimmed === '') return { ok: false, reason: 'Paste a link.' };
  if (trimmed.length > MAX_LINK) return { ok: false, reason: `The link is too long (more than ${MAX_LINK} characters).` };
  let url: URL;
  try {
    url = new URL(trimmed, 'http://virtlens.invalid');
  } catch {
    return { ok: false, reason: 'That is not a link. It should start with the address of a table, such as /vms.' };
  }
  const segments = url.pathname.split('/').filter(Boolean);
  if (segments.length > 1) return { ok: false, reason: 'A view is of one table. This link goes to a page inside a table; use the link of the table itself.' };
  const table = decoded(segments[0] ?? '');
  if (!TABLE_ID.test(table)) return { ok: false, reason: 'The link does not name a table. It should start with the address of a table, such as /vms.' };
  const s = parseTableState(url.search);
  return {
    ok: true,
    view: { table, q: s.q, filters: s.filters, sort: s.sort, columns: s.columns, pageSize: s.pageSize },
  };
}
