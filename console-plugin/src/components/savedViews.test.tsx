import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { axe } from 'jest-axe';
import { MemoryRouter, Route } from 'react-router-dom';
import { consoleFetchJSON } from '@openshift-console/dynamic-plugin-sdk';
import { API_BASE } from '../api/client';
import { addView, loadViews, MAX_VIEWS, viewsKey } from '../savedViews';
import type { SavedView } from '../savedViews';
import TableView from './TableView';
import { AsUser } from '../testUser';
import { recordedRows, recordedTables } from '../test-utils';

const fetchJSON = jest.mocked(consoleFetchJSON);
const [table, other] = recordedTables;
const wanted = `?q=web&filter=status:eq:Running&sort=name:asc&pageSize=50&page=3`;

const mine: SavedView = { name: 'Web running', table: table.id, q: 'web', filters: ['status:eq:Running'], sort: 'name:asc', columns: null, pageSize: 50 };

let places: string[] = [];
const checks: string[] = [];

function serve(problems: { field: string; message: string }[] | (() => Promise<never>) = []) {
  checks.length = 0;
  fetchJSON.mockReset();
  fetchJSON.mockImplementation((url: string) => {
    const path = url.slice(API_BASE.length);
    if (path.startsWith('/api/v1/views/check')) {
      checks.push(path);
      return typeof problems === 'function' ? problems() : Promise.resolve({ problems });
    }
    return Promise.resolve(recordedRows[table.id]);
  });
}

function open(search = '', user: string | null = 'alice') {
  places = [];
  return render(
    <AsUser user={user === null ? undefined : { uid: user }}>
      <MemoryRouter initialEntries={[`/virtlens/${table.id}${search}`]}>
        <Route path="/virtlens/:id">
          <TableView table={table} />
        </Route>
        <Route
          render={({ location: l }) => {
            places.push(l.pathname + l.search);
            return null;
          }}
        />
      </MemoryRouter>
    </AsUser>,
  );
}

const unfold = async () => {
  await userEvent.click(await screen.findByRole('button', { name: 'Saved views' }));
  return screen.getByRole('region', { name: 'Saved views' });
};

beforeEach(() => {
  localStorage.clear();
  serve();
});

describe('saved views in the console', () => {
  it('saves the search, filters, sort and page size of the view as shown, and no page and no row', async () => {
    open(wanted);
    const region = await unfold();
    await userEvent.type(within(region).getByRole('textbox', { name: 'View name' }), 'Web running');
    await userEvent.click(within(region).getByRole('button', { name: 'Save current view' }));
    expect(JSON.parse(localStorage.getItem(viewsKey('alice')) as string)).toEqual([mine]);
    expect(within(region).getByRole('menuitem', { name: 'Web running' })).toBeInTheDocument();
    expect(within(region).getByRole('textbox', { name: 'View name' })).toHaveValue('');
  });

  it('applies a view after the back end has checked it, on page one, and keeps the person on the same table', async () => {
    localStorage.setItem(viewsKey('alice'), JSON.stringify([mine]));
    open(`?page=4`);
    const region = await unfold();
    await userEvent.click(within(region).getByRole('menuitem', { name: 'Web running' }));
    await waitFor(() => expect(places[places.length - 1]).toBe(`/virtlens/${table.id}?q=web&filter=status:eq:Running&sort=name:asc&pageSize=50`));
    const asked = new URLSearchParams(checks[0].split('?')[1]);
    expect([asked.get('table'), asked.get('q'), asked.getAll('filter'), asked.get('sort'), asked.get('pageSize'), asked.has('page')]).toEqual([table.id, 'web', ['status:eq:Running'], 'name:asc', '50', false]);
  });

  it('shows what the back end found wrong and does not apply a view that does not fit this version', async () => {
    serve([{ field: 'columns', message: 'The column "gone" is not in this table.' }]);
    localStorage.setItem(viewsKey('alice'), JSON.stringify([mine]));
    open();
    const region = await unfold();
    await userEvent.click(within(region).getByRole('menuitem', { name: 'Web running' }));
    expect(await within(region).findByText(/The column "gone" is not in this table\./)).toBeInTheDocument();
    expect(places[places.length - 1]).toBe(`/virtlens/${table.id}`);
  });

  it('says the back end words when the check cannot be made, and does not apply the view', async () => {
    serve(() => Promise.reject({ response: { status: 502 }, json: { error: 'VirtLens did not answer the check.' } }));
    localStorage.setItem(viewsKey('alice'), JSON.stringify([mine]));
    open();
    const region = await unfold();
    await userEvent.click(within(region).getByRole('menuitem', { name: 'Web running' }));
    expect(await within(region).findByText(/VirtLens did not answer the check\./)).toBeInTheDocument();
    expect(places[places.length - 1]).toBe(`/virtlens/${table.id}`);
  });

  it('deletes a view', async () => {
    localStorage.setItem(viewsKey('alice'), JSON.stringify([mine]));
    open();
    const region = await unfold();
    await userEvent.click(within(region).getByRole('menuitem', { name: 'Delete Web running' }));
    expect(within(region).queryByRole('menuitem', { name: 'Web running' })).toBeNull();
    expect(JSON.parse(localStorage.getItem(viewsKey('alice')) as string)).toEqual([]);
  });

  it('lists only the views of this table and of this user', async () => {
    localStorage.setItem(viewsKey('alice'), JSON.stringify([mine, { ...mine, name: 'Elsewhere', table: other.id }]));
    localStorage.setItem(viewsKey('bob'), JSON.stringify([{ ...mine, name: 'Bobs' }]));
    open();
    const region = await unfold();
    expect(within(region).getByRole('menuitem', { name: 'Web running' })).toBeInTheDocument();
    expect(within(region).queryByRole('menuitem', { name: 'Elsewhere' })).toBeNull();
    expect(within(region).queryByRole('menuitem', { name: 'Bobs' })).toBeNull();
  });

  it('refuses an empty name and a name the table already has (any case), and says why', async () => {
    localStorage.setItem(viewsKey('alice'), JSON.stringify([mine]));
    open();
    const region = await unfold();
    await userEvent.click(within(region).getByRole('button', { name: 'Save current view' }));
    expect(within(region).getByText('Give the view a name.')).toBeInTheDocument();
    await userEvent.type(within(region).getByRole('textbox', { name: 'View name' }), 'WEB RUNNING');
    await userEvent.click(within(region).getByRole('button', { name: 'Save current view' }));
    expect(within(region).getByText('A view called "WEB RUNNING" already exists for this table.')).toBeInTheDocument();
    expect(JSON.parse(localStorage.getItem(viewsKey('alice')) as string)).toEqual([mine]);
  });

  it('keeps at most fifty views', () => {
    for (let i = 0; i < MAX_VIEWS; i++) expect(addView('alice', { ...mine, name: `v${i}` })).toEqual({ ok: true });
    expect(addView('alice', { ...mine, name: 'one more' })).toEqual({ ok: false, reason: 'limit' });
  });

  it('leaves out a stored entry it cannot read, says how many, and reads the rest', async () => {
    localStorage.setItem(viewsKey('alice'), JSON.stringify([mine, { name: 7 }, 'x', { ...mine, name: 'Big', pageSize: 100000 }]));
    expect(loadViews('alice')).toEqual({ views: [mine], unreadable: 3 });
    open();
    const region = await unfold();
    expect(within(region).getByText('3 saved views could not be read and were left out.')).toBeInTheDocument();
  });

  it('keeps views until the page closes when it cannot tell who is signed in, and says so', async () => {
    open(wanted, null);
    const region = await unfold();
    expect(within(region).getByText(/VirtLens cannot tell who is signed in, so saved views last until you close this page/)).toBeInTheDocument();
    await userEvent.type(within(region).getByRole('textbox', { name: 'View name' }), 'Visit');
    await userEvent.click(within(region).getByRole('button', { name: 'Save current view' }));
    expect(within(region).getByRole('menuitem', { name: 'Visit' })).toBeInTheDocument();
    expect(Object.keys(localStorage)).toEqual([]);
  });

  it('says so when the browser will not keep the view', async () => {
    jest.spyOn(Storage.prototype, 'setItem').mockImplementation(() => {
      throw new Error('full');
    });
    open(wanted);
    const region = await unfold();
    await userEvent.type(within(region).getByRole('textbox', { name: 'View name' }), 'Full');
    await userEvent.click(within(region).getByRole('button', { name: 'Save current view' }));
    expect(within(region).getByText('This browser would not keep the view (its storage is blocked or full).')).toBeInTheDocument();
    jest.restoreAllMocks();
  });

  it('has no accessibility violations', async () => {
    localStorage.setItem(viewsKey('alice'), JSON.stringify([mine]));
    const { container } = render(
      <AsUser user={{ uid: 'alice' }}>
        <MemoryRouter initialEntries={[`/virtlens/${table.id}`]}>
          <TableView table={table} />
        </MemoryRouter>
      </AsUser>,
    );
    await unfold();
    expect(await axe(container)).toHaveNoViolations();
  });
});
