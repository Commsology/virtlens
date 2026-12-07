import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { axe } from 'jest-axe';
import { MemoryRouter, Route } from 'react-router-dom';
import { consoleFetchJSON } from '@openshift-console/dynamic-plugin-sdk';
import VirtLensPage from './VirtLensPage';
import { API_BASE } from '../api/client';
import { narrow, recordedReportList, recordedRows, recordedTableGroups, recordedTables } from '../test-utils';

const fetchJSON = jest.mocked(consoleFetchJSON);

function serve() {
  fetchJSON.mockReset();
  fetchJSON.mockImplementation((url: string) => {
    const path = url.slice(API_BASE.length);
    if (path === '/api/v1/tables') return Promise.resolve({ groups: recordedTableGroups, tables: recordedTables });
    if (path === '/api/v1/reports') return Promise.resolve({ reports: recordedReportList });
    if (path === '/api/v1/help') return Promise.reject({ response: { status: 404 } });
    const id = decodeURIComponent(path.split('?')[0].replace('/api/v1/tables/', ''));
    return recordedRows[id] ? Promise.resolve(recordedRows[id]) : Promise.reject({ response: { status: 404 }, json: { error: 'No such table.' } });
  });
}

function open(location: string) {
  const places: string[] = [];
  const view = render(
    <MemoryRouter initialEntries={[location]}>
      <Route path="/virtlens">
        <VirtLensPage />
      </Route>
      <Route
        render={({ location: l }) => {
          places.push(l.pathname + l.search);
          return null;
        }}
      />
    </MemoryRouter>,
  );
  return { ...view, places };
}

beforeEach(() => {
  narrow(false);
  serve();
});

describe('the VirtLens page', () => {
  it('lists every table the API lists under the group the API gives it, with the API titles, and no other', async () => {
    open('/virtlens');
    const nav = await screen.findByRole('navigation', { name: 'Tables and reports' });
    const groups = within(nav).getAllByRole('button').map((b) => b.textContent);
    expect(groups).toEqual(recordedTableGroups);
    const links = within(nav).getAllByRole('link', { hidden: true }).map((a) => a.textContent);
    expect(links).toEqual(['Health', ...recordedTableGroups.flatMap((g) => recordedTables.filter((t) => t.group === g).map((t) => t.title))]);
  });

  it('opens the group of the open table and keeps every other group closed', async () => {
    const table = recordedTables.find((t) => t.group !== recordedTableGroups[0])!;
    open(`/virtlens/${table.id}`);
    const nav = await screen.findByRole('navigation', { name: 'Tables and reports' });
    for (const g of recordedTableGroups) expect(within(nav).getByRole('button', { name: g })).toHaveAttribute('aria-expanded', String(g === table.group));
    expect(within(nav).getByRole('link', { name: table.title })).toHaveAttribute('aria-current', 'page');
  });

  it('becomes one grouped list above the table when the window is narrower than 1024 px', async () => {
    narrow(true);
    const { places } = open(`/virtlens/${recordedTables[0].id}`);
    expect(await screen.findByRole('heading', { level: 2, name: recordedTables[0].title })).toBeInTheDocument();
    expect(screen.queryByRole('navigation', { name: 'Tables and reports' })).toBeNull();
    await userEvent.click(screen.getByRole('button', { name: `Choose a table or report: ${recordedTables[0].title}` }));
    const other = recordedTables.find((t) => t.group === recordedTableGroups[1])!;
    expect(screen.getByRole('group', { name: recordedTableGroups[1] })).toBeInTheDocument();
    await userEvent.click(screen.getByRole('option', { name: other.title }));
    expect(places[places.length - 1]).toBe(`/virtlens/${other.id}`);
  });

  it('has the page title, the Help link, one search box and one Export menu in its header', async () => {
    open(`/virtlens/${recordedTables[0].id}`);
    expect(await screen.findByRole('heading', { level: 1, name: 'VirtLens' })).toBeInTheDocument();
    expect(await screen.findByRole('link', { name: /^Help/ })).toBeInTheDocument();
    expect(screen.getAllByRole('textbox', { name: 'Search every table' })).toHaveLength(1);
    expect(screen.getAllByRole('button', { name: 'Export' })).toHaveLength(1);
    expect(screen.queryByRole('button', { name: /^Download/ })).toBeNull();
  });

  it('shows the first table when none is chosen, and the chosen table from the address', async () => {
    const second = recordedTables[1];
    open(`/virtlens/${second.id}`);
    expect(await screen.findByRole('heading', { level: 2, name: second.title })).toBeInTheDocument();
    await waitFor(() => expect(fetchJSON.mock.calls.some(([u]) => String(u).startsWith(`${API_BASE}/api/v1/tables/${second.id}?`))).toBe(true));
    expect(await screen.findAllByRole('columnheader')).toHaveLength(second.columns.filter((c) => c.default).length);
  });

  it('shows the first table at /virtlens', async () => {
    open('/virtlens');
    expect(await screen.findByRole('heading', { level: 2, name: recordedTables[0].title })).toBeInTheDocument();
  });

  it('opens another table by its address when its name is chosen', async () => {
    const { places } = open('/virtlens');
    const nav = await screen.findByRole('navigation', { name: 'Tables and reports' });
    const other = recordedTables.find((t) => t.group !== recordedTableGroups[0] && !recordedReportList.some((r) => r.id === t.id))!;
    await userEvent.click(within(nav).getByRole('button', { name: other.group }));
    await userEvent.click(within(nav).getByRole('link', { name: other.title }));
    expect(places[places.length - 1]).toBe(`/virtlens/${other.id}`);
    expect(await screen.findByRole('heading', { level: 2, name: other.title })).toBeInTheDocument();
  });

  it('opens a report from the chooser on the reports page', async () => {
    const { places } = open('/virtlens');
    const nav = await screen.findByRole('navigation', { name: 'Tables and reports' });
    const report = recordedTables.find((t) => recordedReportList.some((r) => r.id === t.id))!;
    await userEvent.click(within(nav).getByRole('button', { name: report.group }));
    await userEvent.click(within(nav).getByRole('link', { name: report.title }));
    expect(places[places.length - 1]).toBe(`/virtlens-reports/${report.id}`);
  });

  it('keeps the view in the address: a sort click changes it and returns page one', async () => {
    const { places } = open(`/virtlens/${recordedTables[0].id}`);
    const sortable = recordedTables[0].columns.find((c) => c.default && c.sort)!;
    const heading = (await screen.findAllByRole('columnheader')).find((h) => h.textContent === sortable.label)!;
    await userEvent.click(within(heading).getByRole('button'));
    expect(places[places.length - 1]).toBe(`/virtlens/${recordedTables[0].id}?sort=${sortable.key}:asc`);
    await waitFor(() => expect(fetchJSON.mock.calls.some(([u]) => String(u).includes(`sort=${sortable.key}%3Aasc`) || String(u).includes(`sort=${sortable.key}:asc`))).toBe(true));
  });

  it('says so when the back end cannot be reached or refuses, with its sentence and nothing else', async () => {
    fetchJSON.mockReset();
    fetchJSON.mockRejectedValue({ response: { status: 401 }, json: { error: 'Sign-in through the cluster failed. Reload the page.' } });
    open('/virtlens');
    expect(await screen.findByText('Sign-in through the cluster failed. Reload the page.')).toBeInTheDocument();
  });

  it('shows the table list again when the table fetch fails for one table only', async () => {
    fetchJSON.mockImplementation((url: string) => {
      const path = url.slice(API_BASE.length);
      if (path === '/api/v1/tables') return Promise.resolve({ groups: recordedTableGroups, tables: recordedTables });
      return Promise.reject({ response: { status: 502 }, json: { error: 'VirtLens could not read the cluster.' } });
    });
    open(`/virtlens/${recordedTables[0].id}`);
    expect(await screen.findByText('VirtLens could not read the cluster.')).toBeInTheDocument();
    expect(screen.getByRole('navigation', { name: 'Tables and reports' })).toBeInTheDocument();
  });

  it('says there is no such table for an address the API does not list', async () => {
    open('/virtlens/no-such-table');
    expect(await screen.findByText(/no table called/i)).toBeInTheDocument();
  });

  it('has no accessibility violations', async () => {
    const { container } = open(`/virtlens/${recordedTables[0].id}`);
    await screen.findAllByRole('columnheader');
    expect(await axe(container)).toHaveNoViolations();
  });
});
