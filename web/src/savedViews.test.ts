import { beforeEach, describe, expect, it } from 'vitest';
import { parseTableState } from './tableUrl';
import { addView, loadViews, persistsViews, removeView, viewFromLink, viewFromState, viewLink, viewSearch, MAX_LINK, MAX_NAME, MAX_VIEWS, type SavedView } from './savedViews';

const view = (name: string, extra: Partial<SavedView> = {}): SavedView => ({
  name,
  table: 'vms',
  q: 'status:running -ns:dev',
  filters: ['vcpus:gte:2'],
  sort: 'memory:desc',
  columns: ['name', 'memory'],
  pageSize: 50,
  ...extra,
});

beforeEach(() => window.localStorage.clear());

describe('saved views in browser storage', () => {
  it('keeps each user their own views', () => {
    expect(addView('alice', view('Running'))).toEqual({ ok: true });
    expect(loadViews('alice').views.map((v) => v.name)).toEqual(['Running']);
    expect(loadViews('bob').views).toEqual([]);
    expect(loadViews('').views).toEqual([]);
  });

  it('stores only the table, search, filters, sort, columns and page size', () => {
    addView('alice', view('Running'));
    const kept = Object.entries(window.localStorage).filter(([k]) => k.startsWith('virtlens.views'));
    expect(kept).toHaveLength(1);
    const [stored] = JSON.parse(kept[0][1]) as Record<string, unknown>[];
    expect(Object.keys(stored).sort()).toEqual(['columns', 'filters', 'name', 'pageSize', 'q', 'sort', 'table']);
  });

  it('refuses an empty name, a long name, a name already used for the table and a fifty-first view', () => {
    expect(addView('alice', view('  '))).toMatchObject({ ok: false });
    expect(addView('alice', view('x'.repeat(MAX_NAME + 1)))).toMatchObject({ ok: false });
    expect(addView('alice', view('Running'))).toEqual({ ok: true });
    expect(addView('alice', view('running'))).toMatchObject({ ok: false, reason: expect.stringMatching(/already/) });
    expect(addView('alice', view('Running', { table: 'nodes' }))).toEqual({ ok: true });
    for (let i = loadViews('alice').views.length; i < MAX_VIEWS; i++) addView('alice', view(`v${i}`));
    expect(loadViews('alice').views).toHaveLength(MAX_VIEWS);
    expect(addView('alice', view('one more'))).toMatchObject({ ok: false, reason: expect.stringMatching(/50/) });
  });

  it('removes one view and no other', () => {
    addView('alice', view('A'));
    addView('alice', view('B'));
    addView('alice', view('A', { table: 'nodes' }));
    removeView('alice', 'vms', 'A');
    expect(loadViews('alice').views.map((v) => `${v.table}/${v.name}`)).toEqual(['vms/B', 'nodes/A']);
  });

  it('says how many stored views it could not read instead of dropping them without a word', () => {
    window.localStorage.setItem(
      'virtlens.views.alice',
      JSON.stringify([view('Fine'), { name: 'No table' }, view('Bad size', { pageSize: 9000 }), 'text', view('Bad filter', { filters: [3 as unknown as string] })]),
    );
    const stored = loadViews('alice');
    expect(stored.views.map((v) => v.name)).toEqual(['Fine']);
    expect(stored.unreadable).toBe(4);
    window.localStorage.setItem('virtlens.views.alice', '{not json');
    expect(loadViews('alice')).toEqual({ views: [], unreadable: 0 });
  });

  it('says so when storage is blocked and the view could not be kept', () => {
    const real = Storage.prototype.setItem;
    Storage.prototype.setItem = () => {
      throw new Error('blocked');
    };
    try {
      expect(addView('alice', view('A'))).toMatchObject({ ok: false, reason: expect.stringMatching(/browser/) });
    } finally {
      Storage.prototype.setItem = real;
    }
  });
});

describe('views for nobody in particular', () => {
  it('are kept for the page session only and never written to browser storage', () => {
    expect(persistsViews('alice')).toBe(true);
    expect(persistsViews('')).toBe(false);
    expect(addView('', view('Session'))).toEqual({ ok: true });
    expect(loadViews('').views.map((v) => v.name)).toEqual(['Session']);
    expect(Object.keys(window.localStorage).filter((k) => k.startsWith('virtlens.views'))).toEqual([]);
    expect(loadViews('alice').views).toEqual([]);
    removeView('', 'vms', 'Session');
    expect(loadViews('').views).toEqual([]);
  });
});

describe('a view as a link', () => {
  it('writes the table as the path and the settings as the query, never a page', () => {
    const v = view('Running');
    expect(viewSearch(v)).toBe('q=status:running+-ns:dev&filter=vcpus:gte:2&sort=memory:desc&pageSize=50&columns=name,memory'.replace(/\+/g, '%20'));
    expect(viewLink('https://virtlens.example.test', v)).toBe(`https://virtlens.example.test/vms?${viewSearch(v)}`);
    expect(viewLink('https://virtlens.example.test', view('Plain', { q: '', filters: [], sort: '', columns: null, pageSize: 25 }))).toBe('https://virtlens.example.test/vms');
  });

  it('reads a link back into the same view and leaves out everything that is not a setting', () => {
    const v = view('Running');
    const read = viewFromLink(viewLink('https://elsewhere.example.test', v) + '&page=4&vm=prod/web-01&token=secret&access_token=x#frag');
    expect(read).toEqual({ ok: true, view: { table: 'vms', q: v.q, filters: v.filters, sort: v.sort, columns: v.columns, pageSize: v.pageSize } });
    expect(JSON.stringify(read)).not.toMatch(/secret|access_token|prod\/web-01/);
  });

  it('accepts a path and query on their own', () => {
    expect(viewFromLink('/nodes?sort=name')).toMatchObject({ ok: true, view: { table: 'nodes', sort: 'name' } });
  });

  it.each([
    ['an empty link', '', /link/],
    ['text that is not a link', 'not a link at all', /table/],
    ['an address with no table', 'https://x.example.test/', /table/],
    ['a page inside a table', 'https://x.example.test/vms/prod/web-01', /one table/],
    ['a table name with a space', 'https://x.example.test/vm s', /table/],
    ['a table name of 65 characters', 'https://x.example.test/' + 'a'.repeat(65), /table/],
    ['a link over the length limit', 'https://x.example.test/vms?x=' + 'a'.repeat(MAX_LINK), /long/],
  ])('refuses %s', (_what, text, why) => {
    const r = viewFromLink(text);
    expect(r).toMatchObject({ ok: false });
    expect((r as { reason: string }).reason).toMatch(why);
  });

  it('makes a view from the table state with the visible columns and without the page', () => {
    const state = parseTableState('q=web&filter=status:in:Running&sort=name&page=3&pageSize=10');
    expect(viewFromState('Web', 'vms', state, ['name', 'status'])).toEqual({
      name: 'Web',
      table: 'vms',
      q: 'web',
      filters: ['status:in:Running'],
      sort: 'name',
      columns: ['name', 'status'],
      pageSize: 10,
    });
  });
});
