import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Table } from '../api/client';
import InventoryTable from './InventoryTable';

const REASON = 'OADP is installed (a DataProtectionApplication exists) but the cluster does not serve backups.velero.io, so its backups cannot be read.';
const LONG_NAME = 'a-very-long-virtual-machine-name-that-would-break-over-three-lines-in-a-narrow-column';

const BACKUPS: Table = {
  id: 'backups',
  title: 'Backup coverage',
  columns: [
    { key: 'name', label: 'VM', type: 'string', filter: 'text', default: true, sort: true },
    { key: 'status', label: 'Status', type: 'badge', filter: 'enum', default: true, sort: true },
    { key: 'reason', label: 'Reason', type: 'string', filter: 'text', default: true, sort: true },
  ],
};
const json = (body: unknown) => new Response(JSON.stringify(body), { status: 200, headers: { 'Content-Type': 'application/json' } });

function open(rows: { id: string; cells: Record<string, unknown> }[]) {
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: Request | string) => {
      const url = new URL(typeof input === 'string' ? input : input.url, 'http://localhost');
      if (url.pathname === '/api/v1/tables') return json({ tables: [BACKUPS] });
      return json({ table: 'backups', total: rows.length, unfilteredTotal: rows.length, page: 1, pageSize: 25, rows, facets: {} });
    }),
  );
  window.history.replaceState(null, '', '/backups');
  return render(<InventoryTable tableId="backups" />);
}

beforeEach(() => window.localStorage.clear());
afterEach(() => vi.unstubAllGlobals());

describe('table cells', () => {
  it('puts the table in a scroll area that a keyboard can reach, named for the table', async () => {
    open([{ id: 'a', cells: { name: 'vm-1', status: 'Running', reason: null } }]);
    const area = await screen.findByRole('region', { name: 'Backup coverage, scrolls sideways when it is wider than the page' });
    expect(area).toHaveClass('vl-table-scroll');
    expect(area).toHaveAttribute('tabindex', '0');
    expect(within(area).getByRole('table')).toBeInTheDocument();
  });

  it('keeps a short value whole and on one line, with no way to expand it', async () => {
    open([{ id: 'a', cells: { name: 'vm-1', status: 'Running', reason: 'Not served' } }]);
    const cell = await screen.findByText('Not served');
    expect(cell).toHaveClass('vl-cell-text');
    expect(screen.queryByRole('button', { name: /full text/i })).not.toBeInTheDocument();
  });

  it('cuts a long value to two lines and offers the full text in a toggle tip', async () => {
    open([{ id: 'a', cells: { name: 'vm-1', status: 'Running', reason: REASON } }]);
    const text = await screen.findByText(REASON, { selector: '.vl-cell-clamp' });
    expect(text).toBeInTheDocument();
    const button = screen.getByRole('button', { name: 'Show the full text' });
    await userEvent.click(button);
    expect(screen.getAllByText(REASON).length).toBeGreaterThan(1);
  });

  it('gives every row of a table that has a long value the same two-line height', async () => {
    open([
      { id: 'a', cells: { name: 'vm-1', status: 'Running', reason: REASON } },
      { id: 'b', cells: { name: 'vm-2', status: 'Running', reason: null } },
    ]);
    await screen.findByText('vm-2');
    expect(screen.getByRole('table')).toHaveClass('vl-rows-two-lines');
  });

  it('does not set the two-line height on a table with no long value', async () => {
    open([{ id: 'a', cells: { name: 'vm-1', status: 'Running', reason: 'short' } }]);
    await screen.findByText('vm-1');
    expect(screen.getByRole('table')).not.toHaveClass('vl-rows-two-lines');
  });

  it('truncates a long name to one line and keeps the whole name as its hover text', async () => {
    open([{ id: 'a', cells: { name: LONG_NAME, status: 'Running', reason: null } }]);
    const name = await screen.findByText(LONG_NAME);
    expect(name).toHaveClass('vl-cell-name');
    expect(name).toHaveAttribute('title', LONG_NAME);
  });
});
