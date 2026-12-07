import { render, screen, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Table, TableRows } from '../api/client';
import InventoryTable from './InventoryTable';

const GiB = 2 ** 30;

const TABLE: Table = {
  id: 'snapshotContents',
  title: 'Orphaned snapshot contents',
  columns: [
    { key: 'name', label: 'Content', type: 'string', filter: 'text', default: true, sort: true },
    { key: 'freesSpace', label: 'Frees space on delete', type: 'badge', filter: 'enum', default: true, sort: true },
    { key: 'size', label: 'Size', type: 'bytes', unit: 'bytes', filter: 'range', default: true, sort: true },
  ],
};

const rows = (n: number): TableRows['rows'] =>
  Array.from({ length: n }, (_, i) => ({ id: `c${i}`, cells: { name: `snapcontent-${i}`, freesSpace: i % 2 ? 'Yes' : 'No', size: 10 * GiB } }));

const group = (value: string | null, n: number, bytes: number | null, unknownSize = 0, freesBytes: number | null = null) => ({
  value, rows: n, bytes, unknownSize, freesBytes,
});

const ALL: NonNullable<TableRows['totals']> = [
  { key: 'class', label: 'Snapshot class', groups: [group('rbd-retain', 2, 130 * GiB, 1, null), group(null, 1, null, 1, null)] },
  { key: 'driver', label: 'Driver', groups: [group('rbd.csi', 3, 130 * GiB, 2, 50 * GiB)] },
  { key: 'sourceNamespace', label: 'Source namespace', groups: [group('prod', 3, 130 * GiB, 2, 50 * GiB)] },
];

let requests: URL[];

function serve(answer: (url: URL) => Partial<TableRows>) {
  requests = [];
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: Request | string) => {
      const url = new URL(typeof input === 'string' ? input : input.url, 'http://localhost');
      requests.push(url);
      const json = (b: unknown) => new Response(JSON.stringify(b), { status: 200, headers: { 'Content-Type': 'application/json' } });
      if (url.pathname === '/api/v1/tables') return json({ tables: [TABLE] });
      const body: TableRows = {
        table: 'snapshotContents', total: 3, unfilteredTotal: 3, page: 1, pageSize: 25, rows: rows(3),
        facets: { freesSpace: { Yes: 1, No: 2 } }, ...answer(url),
      };
      return json(body);
    }),
  );
}

beforeEach(() => {
  window.localStorage.clear();
  window.history.replaceState(null, '', '/snapshotContents');
});

describe('grouped totals', () => {
  it('show one table per grouping with the rows, the known size and what deleting frees', async () => {
    serve(() => ({ totals: ALL }));
    render(<InventoryTable tableId="snapshotContents" />);
    const byClass = await screen.findByRole('table', { name: 'Totals by Snapshot class' });
    expect(screen.getByRole('table', { name: 'Totals by Driver' })).toBeInTheDocument();
    expect(screen.getByRole('table', { name: 'Totals by Source namespace' })).toBeInTheDocument();
    const retain = within(byClass).getByText('rbd-retain').closest('tr')!;
    expect(within(retain).getAllByRole('cell').map((c) => c.textContent)).toEqual(['rbd-retain', '2', '130 GiB (not known for 1)', '–']);
    const driver = within(screen.getByRole('table', { name: 'Totals by Driver' })).getByText('rbd.csi').closest('tr')!;
    expect(within(driver).getAllByRole('cell').map((c) => c.textContent)).toEqual(['rbd.csi', '3', '130 GiB (not known for 2)', '50 GiB']);
  });

  it('call the last column at most freed, and say the size is the volume size', async () => {
    serve(() => ({ totals: ALL }));
    render(<InventoryTable tableId="snapshotContents" />);
    const byClass = await screen.findByRole('table', { name: 'Totals by Snapshot class' });
    expect(within(byClass).getByRole('columnheader', { name: 'At most freed' })).toBeInTheDocument();
    expect(screen.queryByRole('columnheader', { name: 'Freed by delete' })).not.toBeInTheDocument();
    expect(screen.getByText(/the space really freed can be smaller/)).toBeInTheDocument();
  });

  it('never show a group with no known size as 0, and name a group with no value as not known', async () => {
    serve(() => ({ totals: ALL }));
    render(<InventoryTable tableId="snapshotContents" />);
    const byClass = await screen.findByRole('table', { name: 'Totals by Snapshot class' });
    const none = within(byClass).getByText('Not known').closest('tr')!;
    expect(within(none).getAllByRole('cell').map((c) => c.textContent)).toEqual(['Not known', '1', 'not known for 1', '–']);
    expect(within(byClass).queryByText(/^0 B$/)).not.toBeInTheDocument();
  });

  it('read a size that is not known for every row of a group as one short phrase, not a dash and a bracket', async () => {
    serve(() => ({ totals: ALL }));
    render(<InventoryTable tableId="snapshotContents" />);
    const byClass = await screen.findByRole('table', { name: 'Totals by Snapshot class' });
    expect(within(byClass).queryByText(/with no size/)).not.toBeInTheDocument();
    expect(within(byClass).getAllByRole('row').map((r) => within(r).queryAllByRole('cell')[2]?.textContent)).toEqual([undefined, '130 GiB (not known for 1)', 'not known for 1']);
  });

  it('put each summary in a scroll area of its own, so a narrow screen scrolls the table and not the page', async () => {
    serve(() => ({ totals: ALL }));
    render(<InventoryTable tableId="snapshotContents" />);
    await screen.findByRole('table', { name: 'Totals by Driver' });
    for (const label of ['Snapshot class', 'Driver', 'Source namespace']) {
      expect(screen.getByRole('region', { name: new RegExp(`^Totals by ${label}, scrolls sideways`) })).toContainElement(screen.getByRole('table', { name: `Totals by ${label}` }));
    }
  });

  it('are asked for again, and replaced, when a filter changes', async () => {
    serve((url) =>
      url.searchParams.getAll('filter').includes('freesSpace:eq:Yes')
        ? { total: 1, rows: rows(1), totals: [{ key: 'driver', label: 'Driver', groups: [group('rbd.csi', 1, 10 * GiB, 0, 10 * GiB)] }] }
        : { totals: ALL },
    );
    const { rerender } = render(<InventoryTable tableId="snapshotContents" />);
    await screen.findByRole('table', { name: 'Totals by Source namespace' });
    window.history.pushState(null, '', '/snapshotContents?filter=freesSpace:eq:Yes');
    window.dispatchEvent(new PopStateEvent('popstate'));
    rerender(<InventoryTable tableId="snapshotContents" />);
    const driver = await screen.findByRole('table', { name: 'Totals by Driver' });
    const row = within(driver).getByText('rbd.csi').closest('tr')!;
    expect(within(row).getAllByRole('cell').map((c) => c.textContent)).toEqual(['rbd.csi', '1', '10 GiB', '10 GiB']);
    expect(screen.queryByRole('table', { name: 'Totals by Source namespace' })).not.toBeInTheDocument();
    expect(requests.at(-1)!.searchParams.getAll('filter')).toEqual(['freesSpace:eq:Yes']);
  });

  it('are not shown for a table that has none', async () => {
    serve(() => ({}));
    render(<InventoryTable tableId="snapshotContents" />);
    await screen.findByText('snapcontent-0');
    expect(screen.queryByRole('table', { name: /^Totals by/ })).not.toBeInTheDocument();
  });

  it('are not shown when the table has no rows to total', async () => {
    serve(() => ({ total: 0, rows: [], totals: [{ key: 'driver', label: 'Driver', groups: [] }] }));
    render(<InventoryTable tableId="snapshotContents" />);
    await screen.findByText(/There are no orphaned snapshot contents|No orphaned snapshot contents match/);
    expect(screen.queryByRole('table', { name: /^Totals by/ })).not.toBeInTheDocument();
  });
});
