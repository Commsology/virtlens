import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Table } from '../api/client';
import InventoryTable from './InventoryTable';

const VMS: Table = {
  id: 'vms',
  title: 'Virtual machines',
  columns: [
    { key: 'name', label: 'VM', type: 'string', filter: 'text', default: true, sort: true },
    { key: 'node', label: 'Node', type: 'link', filter: 'enum', default: true, sort: true, linkTable: 'nodes', linkColumn: 'name' },
  ],
};
const NODES: Table = {
  id: 'nodes',
  title: 'Nodes',
  columns: [
    { key: 'name', label: 'Node', type: 'string', filter: 'text', default: true, sort: true },
    { key: 'cpuAllocatable', label: 'CPU allocatable (cores)', type: 'cores', unit: 'cores', filter: 'range', default: true, sort: true },
    { key: 'cpuOvercommit', label: 'CPU overcommit', type: 'ratio', unit: 'ratio', filter: 'range', default: true, sort: true },
  ],
};

const calls: URL[] = [];
const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200, headers: { 'Content-Type': 'application/json' } });

beforeEach(() => {
  calls.length = 0;
  window.localStorage.clear();
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: Request | string) => {
      const url = new URL(typeof input === 'string' ? input : input.url, 'http://localhost');
      calls.push(url);
      if (url.pathname === '/api/v1/tables') return json({ tables: [VMS, NODES] });
      const rows =
        url.pathname === '/api/v1/tables/vms'
          ? [
              { id: 'prod/web-01', cells: { name: 'web-01', node: '10.243.64.5' } },
              { id: 'dev/sandbox-01', cells: { name: 'sandbox-01', node: null } },
            ]
          : [{ id: 'n1', cells: { name: 'n1', cpuAllocatable: 95500, cpuOvercommit: 320 } }];
      return json({ table: url.pathname.split('/').pop(), total: rows.length, unfilteredTotal: rows.length, page: 1, pageSize: 25, rows, facets: {} });
    }),
  );
});
afterEach(() => vi.unstubAllGlobals());

describe('a link column', () => {
  it('shows the value as a link to the target table filtered to it, and a dash where there is no value', async () => {
    window.history.replaceState(null, '', '/vms');
    render(<InventoryTable tableId="vms" />);
    const link = await screen.findByRole('link', { name: '10.243.64.5' });
    expect(link).toHaveAttribute('href', '/nodes/10.243.64.5');
    const sandbox = screen.getByText('sandbox-01').closest('tr')!;
    // The VM name is a link too (it opens the drawer); the node cell has none.
    expect(within(within(sandbox).getAllByRole('cell')[1]).queryByRole('link')).toBeNull();
    expect(within(sandbox).getAllByRole('cell').map((c) => c.textContent)).toEqual(['sandbox-01', '–']);
  });

  it('opens the target in the app without loading the page', async () => {
    const user = userEvent.setup();
    window.history.replaceState(null, '', '/vms');
    render(<InventoryTable tableId="vms" />);
    await user.click(await screen.findByRole('link', { name: '10.243.64.5' }));
    await waitFor(() => expect(window.location.pathname + window.location.search).toBe('/nodes/10.243.64.5'));
  });
});

describe('the name of a node or a storage class', () => {
  const CLASSES: Table = {
    id: 'storageClasses',
    title: 'Storage classes',
    columns: [{ key: 'name', label: 'Storage class', type: 'string', filter: 'text', default: true, sort: true }],
  };
  const PVCS: Table = {
    id: 'pvcs',
    title: 'PVCs',
    columns: [
      { key: 'name', label: 'PVC', type: 'string', filter: 'text', default: true, sort: true },
      { key: 'storageClass', label: 'Storage class', type: 'link', filter: 'enum', default: true, sort: true, linkTable: 'storageClasses', linkColumn: 'name' },
    ],
  };
  const serve = (tables: Table[], rows: unknown[]) =>
    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: Request | string) => {
        const url = new URL(typeof input === 'string' ? input : input.url, 'http://localhost');
        if (url.pathname === '/api/v1/tables') return json({ tables });
        return json({ table: url.pathname.split('/').pop(), total: rows.length, unfilteredTotal: rows.length, page: 1, pageSize: 25, rows, facets: {} });
      }),
    );

  it('opens the node page from the Nodes table', async () => {
    window.history.replaceState(null, '', '/nodes');
    render(<InventoryTable tableId="nodes" />);
    expect(await screen.findByRole('link', { name: 'n1' })).toHaveAttribute('href', '/nodes/n1');
  });

  it('opens the storage class page from the Storage table and from a PVC that names the class', async () => {
    serve([CLASSES], [{ id: 'c1', cells: { name: 'ceph-rbd' } }]);
    window.history.replaceState(null, '', '/storageClasses');
    const first = render(<InventoryTable tableId="storageClasses" />);
    expect(await screen.findByRole('link', { name: 'ceph-rbd' })).toHaveAttribute('href', '/storageClasses/ceph-rbd');
    first.unmount();
    serve([PVCS], [{ id: 'prod/data', cells: { name: 'data', storageClass: 'ceph-rbd' } }]);
    window.history.replaceState(null, '', '/pvcs');
    render(<InventoryTable tableId="pvcs" />);
    expect(await screen.findByRole('link', { name: 'ceph-rbd' })).toHaveAttribute('href', '/storageClasses/ceph-rbd');
  });
});

describe('cores and ratio columns', () => {
  it('show decimals, not millicores or hundredths', async () => {
    window.history.replaceState(null, '', '/nodes');
    render(<InventoryTable tableId="nodes" />);
    const row = (await screen.findByText('n1')).closest('tr')!;
    expect(within(row).getAllByRole('cell').map((c) => c.textContent)).toEqual(['n1', '95.5', '3.2']);
  });
});

describe('a link column that follows the kind of object', () => {
  const FINDINGS: Table = {
    id: 'findings',
    title: 'Health findings',
    columns: [
      { key: 'check', label: 'Check', type: 'string', filter: 'enum', default: true, sort: true },
      { key: 'namespace', label: 'Namespace', type: 'string', filter: 'enum', default: true, sort: true },
      {
        key: 'object',
        label: 'Object',
        type: 'link',
        filter: 'text',
        default: true,
        sort: true,
        linkKindColumn: 'objectKind',
        linkKinds: {
          VirtualMachine: { table: 'vms', namespaced: true },
          Node: { table: 'nodes', namespaced: false },
          PersistentVolumeClaim: { table: 'pvcs', namespaced: true },
          VolumeSnapshotContent: { table: 'snapshotContents', namespaced: false },
        },
      },
      { key: 'objectKind', label: 'Object kind', type: 'string', filter: 'enum', default: false, sort: true },
    ],
  };
  const ROWS = [
    { id: 'VM001/prod/web', cells: { check: 'VM001', namespace: 'prod', object: 'web', objectKind: 'VirtualMachine' } },
    { id: 'ND003/node-5', cells: { check: 'ND003', namespace: null, object: 'node-5', objectKind: 'Node' } },
    { id: 'ST001/prod/data', cells: { check: 'ST001', namespace: 'prod', object: 'data', objectKind: 'PersistentVolumeClaim' } },
    { id: 'ST005/content', cells: { check: 'ST005', namespace: 'prod', object: 'snapcontent-1', objectKind: 'VolumeSnapshotContent' } },
    { id: 'PL003/alert', cells: { check: 'PL003', namespace: null, object: 'UnsupportedHCOModification', objectKind: 'Alert' } },
  ];

  beforeEach(() => {
    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: Request | string) => {
        const url = new URL(typeof input === 'string' ? input : input.url, 'http://localhost');
        if (url.pathname === '/api/v1/tables') return json({ tables: [FINDINGS] });
        return json({ table: 'findings', total: ROWS.length, unfilteredTotal: ROWS.length, page: 1, pageSize: 25, rows: ROWS, facets: {} });
      }),
    );
  });

  it('opens a VM and a node at their pages, a claim at its own table, and leaves an alert as text', async () => {
    window.history.replaceState(null, '', '/findings');
    render(<InventoryTable tableId="findings" />);
    expect(await screen.findByRole('link', { name: 'web' })).toHaveAttribute('href', '/vms/prod/web');
    expect(screen.getByRole('link', { name: 'node-5' })).toHaveAttribute('href', '/nodes/node-5');
    expect(screen.getByRole('link', { name: 'data' })).toHaveAttribute('href', '/pvcs?filter=namespace:eq:prod&filter=name:eq:data');
    // A kind that is not namespaced is matched on its name alone, even when the row has a namespace.
    expect(screen.getByRole('link', { name: 'snapcontent-1' })).toHaveAttribute('href', '/snapshotContents?filter=name:eq:snapcontent-1');
    expect(screen.getByText('UnsupportedHCOModification')).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'UnsupportedHCOModification' })).toBeNull();
  });
});
