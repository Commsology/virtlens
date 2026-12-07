import { render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Table } from '../api/client';
import InventoryTable from './InventoryTable';

const DISKS: Table = {
  id: 'disks',
  title: 'Disks',
  columns: [
    { key: 'disk', label: 'Disk', type: 'string', filter: 'text', default: true, sort: true },
    { key: 'capacity', label: 'Capacity', type: 'bytes', unit: 'bytes', filter: 'range', default: true, sort: true },
  ],
};
const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200, headers: { 'Content-Type': 'application/json' } });

beforeEach(() => {
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: Request | string) => {
      const url = new URL(typeof input === 'string' ? input : input.url, 'http://localhost');
      if (url.pathname === '/api/v1/tables') return json({ tables: [DISKS] });
      return json({
        table: 'disks', state: 'partial', stateMessage: 'Partly shown: your rights do not allow listing persistentvolumeclaims.',
        total: 1, unfilteredTotal: 1, page: 1, pageSize: 25, facets: {},
        rows: [{ id: 'n/vm/root', cells: { disk: 'root', capacity: 30 * 2 ** 30 } }],
      });
    }),
  );
});
afterEach(() => vi.unstubAllGlobals());

describe('a table that is only partly readable', () => {
  it('shows its rows and a notice naming what could not be read', async () => {
    window.history.replaceState(null, '', '/disks');
    render(<InventoryTable tableId="disks" />);
    expect(await screen.findByText('root')).toBeInTheDocument();
    expect(screen.getByText('30 GiB')).toBeInTheDocument();
    expect(screen.getByText(/do not allow listing persistentvolumeclaims/)).toBeInTheDocument();
  });
});
