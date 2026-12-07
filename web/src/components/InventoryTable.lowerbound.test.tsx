import { render, screen, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Table } from '../api/client';
import InventoryTable from './InventoryTable';

const NODES: Table = {
  id: 'nodes',
  title: 'Nodes',
  columns: [
    { key: 'name', label: 'Node', type: 'string', filter: 'text', default: true, sort: true },
    { key: 'findings', label: 'Findings', type: 'int', filter: 'range', default: true, sort: true, lowerBoundColumn: 'findingsPartial' },
    { key: 'findingsPartial', label: 'Findings may be more', type: 'badge', filter: 'enum', default: false, sort: true, help: 'Yes when some check that concerns nodes could not run.' },
  ],
};
const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200, headers: { 'Content-Type': 'application/json' } });

beforeEach(() => {
  window.localStorage.clear();
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: Request | string) => {
      const url = new URL(typeof input === 'string' ? input : input.url, 'http://localhost');
      if (url.pathname === '/api/v1/tables') return json({ tables: [NODES] });
      const rows = [
        { id: 'a', cells: { name: 'a', findings: 2, findingsPartial: 'Yes' } },
        { id: 'b', cells: { name: 'b', findings: 0, findingsPartial: null } },
        { id: 'c', cells: { name: 'c', findings: null, findingsPartial: null } },
      ];
      return json({ table: 'nodes', total: 3, unfilteredTotal: 3, page: 1, pageSize: 25, rows, facets: {} });
    }),
  );
});
afterEach(() => vi.unstubAllGlobals());

describe('a count that is only a lower bound', () => {
  it('shows N+ with the reason, an exact count as it is, and not known as a dash', async () => {
    window.history.replaceState(null, '', '/nodes');
    render(<InventoryTable tableId="nodes" />);
    const a = (await screen.findByText('a')).closest('tr')!;
    const plus = within(a).getByText('2+');
    expect(plus).toHaveAttribute('title', 'Yes when some check that concerns nodes could not run.');
    expect(within(screen.getByText('b').closest('tr')!).getByText('0')).toBeInTheDocument();
    expect(within(screen.getByText('c').closest('tr')!).getAllByRole('cell')[1]).toHaveTextContent('–');
  });
});
