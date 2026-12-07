import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it } from 'vitest';
import { fakeServer, VM_ROWS, type FakeServer } from '../test-server';
import InventoryTable from './InventoryTable';

let server: FakeServer;

function open(url = '/vms') {
  window.history.replaceState(null, '', url);
  return render(<InventoryTable tableId="vms" />);
}

const lastRowCall = () => server.rowCalls().at(-1)!;
// Carbon adds screen-reader text to a sortable header; the visible label is its own element.
const label = (h: HTMLElement) => h.querySelector('.cds--table-header-label')?.textContent ?? h.textContent;
const headers = () => screen.getAllByRole('columnheader').map(label);
const header = (name: string) => screen.getAllByRole('columnheader').find((h) => label(h) === name)!;
const sortButton = (name: string) => within(header(name)).getByRole('button');
const names = () =>
  screen
    .getAllByRole('row')
    .slice(1)
    .map((r) => within(r).getAllByRole('cell')[0].textContent);

beforeEach(() => {
  window.localStorage.clear();
  server = fakeServer();
});

describe('InventoryTable', () => {
  it('shows the table definition from the API and the rows, with not known as a dash', async () => {
    open();
    expect(await screen.findByText('web-01')).toBeInTheDocument();
    expect(headers()).toEqual(['VM', 'Namespace', 'Status', 'vCPUs', 'Memory', 'Node', 'Primary IP', 'Guest OS', 'Guest agent']);
    const sandbox = screen.getByText('sandbox-01').closest('tr')!;
    const cells = within(sandbox).getAllByRole('cell').map((c) => c.textContent);
    expect(cells).toEqual(['sandbox-01', 'dev', 'Stopped', '–', '–', '–', '–', '–', '–']);
    expect(within(screen.getByText('db-01').closest('tr')!).getByText('64 GiB')).toBeInTheDocument();
  });

  it('puts the search in the URL and asks the server for it', async () => {
    const user = userEvent.setup();
    open();
    await screen.findByText('web-01');
    await user.type(screen.getByRole('searchbox'), 'db-');
    await waitFor(() => expect(window.location.search).toBe('?q=db-'));
    await waitFor(() => expect(names()).toEqual(['db-01']));
    expect(lastRowCall().searchParams.get('q')).toBe('db-');
  });

  it('keeps a search typed a moment ago when a sort is chosen before the search reaches the URL', async () => {
    const user = userEvent.setup();
    open();
    await screen.findByText('web-01');
    await user.type(screen.getByRole('searchbox'), 'prod');
    await user.click(sortButton('Memory'));
    await waitFor(() => expect(window.location.search).toBe('?q=prod&sort=memory:asc'));
    await new Promise((r) => setTimeout(r, 400));
    expect(window.location.search).toBe('?q=prod&sort=memory:asc');
  });

  it('filters by the values chosen for an enum column and shows their counts', async () => {
    const user = userEvent.setup();
    open();
    await screen.findByText('web-01');
    await user.click(screen.getByRole('combobox', { name: /^Status/ }));
    expect(screen.getByRole('option', { name: /Running.*3/ })).toBeInTheDocument();
    await user.click(screen.getByRole('option', { name: /Stopped.*2/ }));
    await waitFor(() => expect(window.location.search).toBe('?filter=status:in:Stopped'));
    await waitFor(() => expect(names()).toEqual(['dev-01', 'sandbox-01']));
    expect(lastRowCall().searchParams.getAll('filter')).toEqual(['status:in:Stopped']);
  });

  it('selects exactly the rows of an enum value that contains a comma', async () => {
    const user = userEvent.setup();
    server = fakeServer(VM_ROWS.map((r) => (r.id === 'prod/web-01' ? { ...r, cells: { ...r.cells, status: 'Ready, cordoned' } } : r)));
    open();
    await screen.findByText('web-01');
    await user.click(screen.getByRole('combobox', { name: /^Status/ }));
    await user.click(screen.getByRole('option', { name: /Ready, cordoned.*1/ }));
    await waitFor(() => expect(names()).toEqual(['web-01']));
    expect(lastRowCall().searchParams.getAll('filter')).toEqual([String.raw`status:in:Ready\, cordoned`]);
    await user.click(screen.getByRole('option', { name: /Stopped.*2/ }));
    await waitFor(() => expect(names()).toEqual(['web-01', 'dev-01', 'sandbox-01']));
  });

  it('sorts by a header, ascending then descending, and says which way', async () => {
    const user = userEvent.setup();
    open();
    await screen.findByText('web-01');
    await user.click(sortButton('VM'));
    await waitFor(() => expect(window.location.search).toBe('?sort=name:asc'));
    await waitFor(() => expect(names()[0]).toBe('db-01'));
    expect(header('VM')).toHaveAttribute('aria-sort', 'ascending');
    await user.click(sortButton('VM'));
    await waitFor(() => expect(window.location.search).toBe('?sort=name:desc'));
    await waitFor(() => expect(names()[0]).toBe('web-02'));
    expect(header('VM')).toHaveAttribute('aria-sort', 'descending');
  });

  it('pages, and a new search goes back to page 1', async () => {
    const user = userEvent.setup();
    open('/vms?pageSize=2&sort=name:asc');
    await screen.findByText('dev-01');
    expect(names()).toEqual(['db-01', 'dev-01']);
    await user.click(screen.getByRole('button', { name: /next page/i }));
    await waitFor(() => expect(window.location.search).toContain('page=2'));
    await waitFor(() => expect(names()).toEqual(['sandbox-01', 'web-01']));
    expect(lastRowCall().searchParams.get('page')).toBe('2');
    await user.type(screen.getByRole('searchbox'), 'e');
    await waitFor(() => expect(window.location.search).not.toContain('page='));
  });

  it('opens the same view from a copied URL', async () => {
    open('/vms?q=e&filter=status:in:Running&sort=memory:desc&page=1&pageSize=10&columns=name,status,memory');
    await screen.findByText('db-01');
    expect(headers()).toEqual(['VM', 'Status', 'Memory']);
    expect(screen.getByRole('searchbox')).toHaveValue('e');
    expect(header('Memory')).toHaveAttribute('aria-sort', 'descending');
    const q = lastRowCall().searchParams;
    expect(q.get('q')).toBe('e');
    expect(q.getAll('filter')).toEqual(['status:in:Running']);
    expect(q.get('sort')).toBe('memory:desc');
    expect(q.get('pageSize')).toBe('10');
    expect(screen.getByRole('combobox', { name: /^Status/ })).toHaveAccessibleName(/selected:\s*1/);
    expect(names()).toEqual(['db-01', 'web-01', 'web-02']);
  });

  it('chooses visible columns, keeps them in the URL and remembers them for this table', async () => {
    const user = userEvent.setup();
    const first = open();
    await screen.findByText('web-01');
    await user.click(screen.getByRole('combobox', { name: /^Columns/ }));
    await user.click(screen.getByRole('option', { name: 'Guest OS' }));
    await user.click(screen.getByRole('option', { name: 'Primary IP' }));
    await waitFor(() => expect(headers()).not.toContain('Guest OS'));
    expect(headers()).not.toContain('Primary IP');
    expect(window.location.search).toBe('?columns=name,namespace,status,vcpus,memory,node,agent');
    expect(JSON.parse(localStorage.getItem('virtlens.columns.vms')!)).toEqual(['name', 'namespace', 'status', 'vcpus', 'memory', 'node', 'agent']);

    first.unmount();
    open('/vms');
    await screen.findByText('web-01');
    expect(headers()).not.toContain('Guest OS');
    expect(window.location.search).toBe('');
  });

  it('prefers the columns in the URL over the remembered ones, and ignores unknown remembered keys', async () => {
    localStorage.setItem('virtlens.columns.vms', JSON.stringify(['name', 'colour']));
    const first = open('/vms');
    await screen.findByText('web-01');
    expect(headers()).toEqual(['VM']);
    first.unmount();
    open('/vms?columns=status,name');
    await screen.findByText('web-01');
    expect(headers()).toEqual(['Status', 'VM']);
  });

  it('keeps at least one column', async () => {
    const user = userEvent.setup();
    open('/vms?columns=name');
    await screen.findByText('web-01');
    await user.click(screen.getByRole('combobox', { name: /^Columns/ }));
    await user.click(screen.getByRole('option', { name: 'VM' }));
    expect(headers()).toEqual(['VM']);
  });

  it('says the cluster has none when the table is empty, and that nothing matches when a filter removes every row', async () => {
    fakeServer([]);
    const empty = open();
    expect(await screen.findByText('There are no virtual machines in this cluster.')).toBeInTheDocument();
    expect(screen.queryByText(/match/)).not.toBeInTheDocument();
    empty.unmount();

    const user = userEvent.setup();
    server = fakeServer();
    open('/vms?q=zzz');
    expect(await screen.findByText('No virtual machines match the current search and filters.')).toBeInTheDocument();
    expect(screen.queryByText(/There are no/)).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Clear search and filters' }));
    await waitFor(() => expect(window.location.search).toBe(''));
    expect(await screen.findByText('web-01')).toBeInTheDocument();
  });

  it('shows the back end\'s message when the URL asks for something it cannot do', async () => {
    open('/vms?filter=colour:eq:red');
    const alert = await screen.findByRole('alert');
    expect(alert).toHaveTextContent('unknown filter column "colour"');
  });

  it('links to the CSV of the same search, filters, sort and visible columns, with no page', async () => {
    open('/vms?q=e&filter=status:in:Running&sort=memory:desc&page=2&pageSize=10&columns=name,memory');
    await screen.findByRole('link', { name: /CSV/ });
    const href = screen.getByRole('link', { name: /CSV/ }).getAttribute('href')!;
    expect(href).toBe('/api/v1/tables/vms.csv?q=e&filter=status:in:Running&sort=memory:desc&columns=name,memory');
  });
});
