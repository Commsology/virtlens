export const MAX_VIEWS = 50;
export const MAX_NAME = 60;
const MAX_FILTERS = 20;
const MAX_FIELD = 512;
const MAX_COLUMNS = 200;
const MAX_PAGE_SIZE = 500;

/**
 * A saved view is a table and how it is shown: never rows, never a credential. Whether the table and
 * every column in it still exist is the back end's to say (GET /api/v1/views/check), before a view is
 * applied; this module only keeps the views in this browser, for one user.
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

/** Why a view was not kept; the page says each in its own words. */
export type Refusal = 'empty' | 'too_long' | 'duplicate' | 'limit' | 'storage';

export type Result = { ok: true } | { ok: false; reason: Refusal };

const KEY = 'virtlens.views';

/** The key one user's views are kept under: a browser may be used by more than one person. */
export const viewsKey = (user: string) => `${KEY}.${user}`;

const isStrings = (x: unknown, max: number): x is string[] => Array.isArray(x) && x.length <= max && x.every((s) => typeof s === 'string' && s.length <= MAX_FIELD);

function isView(x: unknown): x is SavedView {
  const v = x as Record<string, unknown> | null;
  return (
    !!v &&
    typeof v === 'object' &&
    typeof v.name === 'string' &&
    v.name.trim() !== '' &&
    v.name.length <= MAX_NAME &&
    typeof v.table === 'string' &&
    v.table !== '' &&
    v.table.length <= MAX_FIELD &&
    typeof v.q === 'string' &&
    v.q.length <= MAX_FIELD &&
    isStrings(v.filters, MAX_FILTERS) &&
    typeof v.sort === 'string' &&
    v.sort.length <= MAX_FIELD &&
    (v.columns === null || isStrings(v.columns, MAX_COLUMNS)) &&
    typeof v.pageSize === 'number' &&
    Number.isInteger(v.pageSize) &&
    v.pageSize >= 1 &&
    v.pageSize <= MAX_PAGE_SIZE
  );
}

/** Whether views are kept in browser storage. With no user there is nobody to key them to, so they last for the page visit only. */
export const persistsViews = (user: string | null): user is string => user !== null && user !== '';

let visitViews: SavedView[] = [];

/** The views kept for the user, and how many stored entries could not be read. */
export function loadViews(user: string | null): { views: SavedView[]; unreadable: number } {
  if (!persistsViews(user)) return { views: visitViews, unreadable: 0 };
  try {
    const raw: unknown = JSON.parse(localStorage.getItem(viewsKey(user)) ?? '[]');
    if (!Array.isArray(raw)) return { views: [], unreadable: 0 };
    const views = raw.filter(isView).slice(0, MAX_VIEWS);
    return { views, unreadable: raw.length - views.length };
  } catch {
    // Storage can be blocked or hold something else; the page works without it.
    return { views: [], unreadable: 0 };
  }
}

function keep(user: string | null, views: SavedView[]): Result {
  if (!persistsViews(user)) {
    visitViews = views;
    return { ok: true };
  }
  try {
    localStorage.setItem(viewsKey(user), JSON.stringify(views));
    return { ok: true };
  } catch {
    return { ok: false, reason: 'storage' };
  }
}

const sameName = (a: string, b: string) => a.trim().toLowerCase() === b.trim().toLowerCase();

export function addView(user: string | null, view: SavedView): Result {
  const name = view.name.trim();
  if (name === '') return { ok: false, reason: 'empty' };
  if (name.length > MAX_NAME) return { ok: false, reason: 'too_long' };
  const { views } = loadViews(user);
  if (views.some((v) => v.table === view.table && sameName(v.name, name))) return { ok: false, reason: 'duplicate' };
  if (views.length >= MAX_VIEWS) return { ok: false, reason: 'limit' };
  return keep(user, [...views, { ...view, name }]);
}

export function removeView(user: string | null, table: string, name: string): void {
  keep(
    user,
    loadViews(user).views.filter((v) => !(v.table === table && v.name === name)),
  );
}
