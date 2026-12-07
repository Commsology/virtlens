import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { fakeServer, type FakeServer } from '../test-server';
import type { SavedView } from '../savedViews';
import InventoryTable from './InventoryTable';

let server: FakeServer;
let problems: { field: string; message: string }[] = [];
let hints: string[] = [];

/** The fake back end, plus the two answers it lacks: a view check and the hints of a search. */
function install() {
  server = fakeServer();
  const inner = globalThis.fetch;
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: Request | string, init?: RequestInit) => {
      const url = new URL(typeof input === 'string' ? input : input.url, 'http://localhost');
      if (url.pathname === '/api/v1/views/check') {
        server.calls.push(url);
        return new Response(JSON.stringify({ table: url.searchParams.get('table'), valid: problems.length === 0, problems }), {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        });
      }
      const res = await inner(input, init);
      if (url.pathname === '/api/v1/tables/vms' && hints.length && url.searchParams.get('q')) {
        const body = await res.json();
        return new Response(JSON.stringify({ ...body, hints }), { status: 200, headers: { 'Content-Type': 'application/json' } });
      }
      return res;
    }),
  );
}

const checks = () => server.calls.filter((u) => u.pathname === '/api/v1/views/check');
const KEY = 'virtlens.views.alice';
const stored = (): SavedView[] => JSON.parse(window.localStorage.getItem(KEY) ?? '[]');
const keep = (...views: Partial<SavedView>[]) =>
  window.localStorage.setItem(KEY, JSON.stringify(views.map((v) => ({ table: 'vms', q: '', filters: [], sort: '', columns: null, pageSize: 25, ...v }))));

function open(url = '/vms') {
  window.history.replaceState(null, '', url);
  return render(<InventoryTable tableId="vms" user="alice" />);
}
const openMenu = async (user: ReturnType<typeof userEvent.setup>) => {
  await user.click(await screen.findByRole('button', { name: /^Views/ }));
};
const item = (name: RegExp | string) => screen.findByRole('menuitem', { name });

beforeEach(() => {
  problems = [];
  hints = [];
  window.localStorage.clear();
  install();
});
afterEach(() => vi.unstubAllGlobals());

describe('saved views on a table', () => {
  it('saves the current search, filters, sort, columns and page size under a name, for this user', async () => {
    const user = userEvent.setup();
    open('/vms?q=status:running&filter=namespace:in:prod&sort=name&page=2&pageSize=10');
    await openMenu(user);
    await user.click(await item(/Save current view/));
    const dialog = await screen.findByRole('dialog', { name: /Save view/ });
    await user.type(within(dialog).getByRole('textbox', { name: /Name/ }), 'Running in prod');
    await user.click(within(dialog).getByRole('button', { name: /^Save$/ }));
    await waitFor(() => expect(stored()).toHaveLength(1));
    expect(stored()[0]).toEqual({
      name: 'Running in prod',
      table: 'vms',
      q: 'status:running',
      filters: ['namespace:in:prod'],
      sort: 'name',
      columns: ['name', 'namespace', 'status', 'vcpus', 'memory', 'node', 'ip', 'os', 'agent'],
      pageSize: 10,
    });
    expect(window.localStorage.getItem('virtlens.views.bob')).toBeNull();
    await openMenu(user);
    expect(await item('Running in prod')).toBeInTheDocument();
  });

  it('refuses a second view with the same name and says why', async () => {
    const user = userEvent.setup();
    keep({ name: 'Mine' });
    open();
    await screen.findByText('web-01');
    await openMenu(user);
    await user.click(await item(/Save current view/));
    const dialog = await screen.findByRole('dialog', { name: /Save view/ });
    await user.type(within(dialog).getByRole('textbox', { name: /Name/ }), 'mine');
    await user.click(within(dialog).getByRole('button', { name: /^Save$/ }));
    expect(await within(dialog).findByText(/already/)).toBeInTheDocument();
    expect(stored()).toHaveLength(1);
  });

  it('applies a saved view after the server has checked it', async () => {
    const user = userEvent.setup();
    keep({ name: 'Stopped', filters: ['status:in:Stopped'], sort: 'name', columns: ['name', 'status'], pageSize: 50 });
    open('/vms?page=3');
    await openMenu(user);
    await user.click(await item('Stopped'));
    await waitFor(() => expect(window.location.pathname + window.location.search).toBe('/vms?filter=status:in:Stopped&sort=name&pageSize=50&columns=name,status'));
    const check = checks().at(-1)!;
    expect(check.searchParams.get('table')).toBe('vms');
    expect(check.searchParams.getAll('filter')).toEqual(['status:in:Stopped']);
    expect(check.searchParams.get('columns')).toBe('name,status');
    expect(check.searchParams.has('page')).toBe(false);
  });

  it('says what a saved view names that this version lacks and does not apply it', async () => {
    const user = userEvent.setup();
    problems = [
      { field: 'filter', message: 'unknown filter column "colour"; columns are name, namespace' },
      { field: 'columns', message: 'unknown column "hue"; columns are name, namespace' },
    ];
    keep({ name: 'Old', filters: ['colour:eq:red'], columns: ['name', 'hue'] });
    open('/vms?q=web');
    await screen.findByText('web-01');
    await openMenu(user);
    await user.click(await item('Old'));
    const alert = await screen.findByRole('alert');
    expect(alert).toHaveTextContent(/Old/);
    expect(alert).toHaveTextContent(/colour/);
    expect(alert).toHaveTextContent(/hue/);
    expect(window.location.search).toBe('?q=web');
  });

  it('imports a view from a link, keeps only its settings, and has the server check it first', async () => {
    const user = userEvent.setup();
    open();
    await screen.findByText('web-01');
    await openMenu(user);
    await user.click(await item(/Import a view/));
    const dialog = await screen.findByRole('dialog', { name: /Import a view/ });
    await user.type(within(dialog).getByRole('textbox', { name: /Link/ }), 'https://other.example.test/vms?filter=status:in:Stopped&page=3&token=secret&vm=prod/web-01');
    await user.type(within(dialog).getByRole('textbox', { name: /Name/ }), 'Stopped');
    await user.click(within(dialog).getByRole('button', { name: /^Import$/ }));
    await waitFor(() => expect(stored()).toHaveLength(1));
    expect(stored()[0]).toEqual({ name: 'Stopped', table: 'vms', q: '', filters: ['status:in:Stopped'], sort: '', columns: null, pageSize: 25 });
    expect(window.localStorage.getItem(KEY)).not.toMatch(/secret/);
    const check = checks().at(-1)!;
    expect([...check.searchParams.keys()].sort()).toEqual(['filter', 'table']);
  });

  it('does not save an imported view the server finds problems with, and shows them', async () => {
    const user = userEvent.setup();
    problems = [{ field: 'sort', message: 'unknown sort column "shade"' }];
    open();
    await screen.findByText('web-01');
    await openMenu(user);
    await user.click(await item(/Import a view/));
    const dialog = await screen.findByRole('dialog', { name: /Import a view/ });
    await user.type(within(dialog).getByRole('textbox', { name: /Link/ }), '/vms?sort=shade');
    await user.type(within(dialog).getByRole('textbox', { name: /Name/ }), 'Odd');
    await user.click(within(dialog).getByRole('button', { name: /^Import$/ }));
    const alerts = await within(dialog).findAllByRole('alert');
    expect(alerts.map((a) => a.textContent).join(' ')).toMatch(/shade/);
    expect(stored()).toEqual([]);
  });

  it('does not save an imported link that is not a link to one table', async () => {
    const user = userEvent.setup();
    open();
    await screen.findByText('web-01');
    await openMenu(user);
    await user.click(await item(/Import a view/));
    const dialog = await screen.findByRole('dialog', { name: /Import a view/ });
    await user.type(within(dialog).getByRole('textbox', { name: /Link/ }), 'https://x.example.test/vms/prod/web-01');
    await user.type(within(dialog).getByRole('textbox', { name: /Name/ }), 'Deep');
    await user.click(within(dialog).getByRole('button', { name: /^Import$/ }));
    expect(await within(dialog).findByText(/one table/)).toBeInTheDocument();
    expect(checks()).toHaveLength(0);
    expect(stored()).toEqual([]);
  });

  it('copies a view as a link and deletes a view from the manage dialog', async () => {
    const user = userEvent.setup();
    keep({ name: 'A', q: 'web' }, { name: 'B' });
    open();
    await screen.findByText('web-01');
    await openMenu(user);
    await user.click(await item(/Manage views/));
    const dialog = await screen.findByRole('dialog', { name: /Manage views/ });
    await user.click(within(dialog).getByRole('button', { name: 'Copy link to A' }));
    expect(await navigator.clipboard.readText()).toBe(`${window.location.origin}/vms?q=web`);
    expect(await within(dialog).findByText(/Link copied/)).toBeInTheDocument();
    await user.click(within(dialog).getByRole('button', { name: 'Delete B' }));
    await waitFor(() => expect(stored().map((v) => v.name)).toEqual(['A']));
  });

  it('shows only the views of this table and says when stored views could not be read', async () => {
    const user = userEvent.setup();
    window.localStorage.setItem(KEY, JSON.stringify([{ name: 'Nodes only', table: 'nodes', q: '', filters: [], sort: '', columns: null, pageSize: 25 }, { name: 'broken' }]));
    open();
    await screen.findByText('web-01');
    await openMenu(user);
    expect(screen.queryByRole('menuitem', { name: 'Nodes only' })).toBeNull();
    await user.click(await item(/Manage views/));
    const dialog = await screen.findByRole('dialog', { name: /Manage views/ });
    expect(within(dialog).getByText(/1 saved view could not be read/)).toBeInTheDocument();
  });
});

describe('views with nobody signed in', () => {
  it('are not kept in browser storage, and the menu says to sign in to keep them', async () => {
    const user = userEvent.setup();
    window.history.replaceState(null, '', '/vms?q=web');
    render(<InventoryTable tableId="vms" />);
    await openMenu(user);
    expect(await screen.findByRole('menuitem', { name: /Sign in to keep saved views/ })).toBeInTheDocument();
    await user.click(await item(/Save current view/));
    const dialog = await screen.findByRole('dialog', { name: /Save view/ });
    await user.type(within(dialog).getByRole('textbox', { name: /Name/ }), 'Session view');
    await user.click(within(dialog).getByRole('button', { name: /^Save$/ }));
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
    expect(Object.keys(window.localStorage).filter((k) => k.startsWith('virtlens.views'))).toEqual([]);
    await openMenu(user);
    expect(await item('Session view')).toBeInTheDocument();
  });

  it('are not offered the sign-in note when a user is signed in', async () => {
    const user = userEvent.setup();
    open();
    await openMenu(user);
    await item(/Save current view/);
    expect(screen.queryByRole('menuitem', { name: /Sign in to keep/ })).toBeNull();
  });

  it('can be saved by pressing Enter in the name field', async () => {
    const user = userEvent.setup();
    open();
    await openMenu(user);
    await user.click(await item(/Save current view/));
    const dialog = await screen.findByRole('dialog', { name: /Save view/ });
    await user.type(within(dialog).getByRole('textbox', { name: /Name/ }), 'By Enter{Enter}');
    await waitFor(() => expect(stored().map((v) => v.name)).toEqual(['By Enter']));
  });
});

describe('search tokens in the search box', () => {
  it('shows the server hint for a token it could not use, as a notice and not an error', async () => {
    hints = ['Unknown search key "colour"; it was searched as plain text. Keys are name, namespace, status (ns for namespace).'];
    const user = userEvent.setup();
    open();
    await screen.findByText('web-01');
    await user.type(screen.getByRole('searchbox'), 'colour:red');
    await waitFor(() => expect(window.location.search).toBe('?q=colour:red'));
    expect(await screen.findByText(/Unknown search key "colour"/)).toBeInTheDocument();
    expect(screen.queryByRole('alert')).toBeNull();
  });

  it('names at most five unknown columns of the address and says how many more', async () => {
    open('/vms?columns=name,' + Array.from({ length: 40 }, (_, i) => `x${i}`).join(','));
    await screen.findByText('web-01');
    const note = screen.getByText(/this table does not have/, { selector: '.cds--inline-notification *' });
    expect(note.textContent).toMatch(/x0, x1, x2, x3, x4 and 35 more/);
    expect(note.textContent).not.toMatch(/x5\b/);
  });

  it('names a column in the address that this version does not have instead of dropping it silently', async () => {
    open('/vms?columns=name,hue,status');
    await screen.findByText('web-01');
    expect(screen.getByText(/hue/, { selector: '.cds--inline-notification *' })).toBeInTheDocument();
  });
});
