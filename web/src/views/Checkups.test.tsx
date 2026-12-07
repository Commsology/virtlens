import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import Checkups from './Checkups';

vi.mock('../components/InventoryTable', () => ({
  default: ({ tableId }: { tableId: string }) => <div data-testid="the-table">{tableId}</div>,
}));

let calls: { path: string; method: string; body: unknown; csrf: string | null }[];
const json = (status: number, body: unknown) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

beforeEach(() => {
  calls = [];
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: Request | string, init?: RequestInit) => {
      const url = new URL(typeof input === 'string' ? input : input.url, 'http://localhost');
      calls.push({ path: url.pathname + url.search, method: init?.method ?? 'GET', body: init?.body ? JSON.parse(String(init.body)) : undefined, csrf: new Headers(init?.headers).get('X-CSRF-Token') });
      if (url.pathname === '/api/v1/tables/checkups') {
        return json(200, { rows: [
          { id: 'team-a/virtlens-latency-0a1b2c3d4e', cells: { namespace: 'team-a', name: 'virtlens-latency-0a1b2c3d4e', state: 'Succeeded', runId: '0a1b2c3d4e', madeBy: 'VirtLens' } },
        ], total: 1, state: 'ok' });
      }
      if (url.pathname === '/api/v1/checkups/delete') return json(200, { deleted: ['Job/virtlens-latency-0a1b2c3d4e', 'ConfigMap/virtlens-latency-0a1b2c3d4e'] });
      return json(200, {});
    }),
  );
});
afterEach(() => vi.unstubAllGlobals());

describe('the checkups page', () => {
  it('shows the table and no way to run or delete anything when checkups are off', () => {
    render(<Checkups enabled={false} csrfToken="c" version={0} />);
    expect(screen.getByTestId('the-table')).toHaveTextContent('checkups');
    expect(screen.queryByRole('button', { name: 'Run a checkup' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Delete a run' })).not.toBeInTheDocument();
    expect(screen.getByText(/Running a checkup is off on this VirtLens/)).toBeInTheDocument();
  });

  it('offers Run a checkup, and opens the dialog, when checkups are on', async () => {
    const user = userEvent.setup();
    render(<Checkups enabled csrfToken="c" version={0} />);
    await user.click(screen.getByRole('button', { name: 'Run a checkup' }));
    expect(screen.getByRole('dialog', { name: 'Run a checkup' })).toBeInTheDocument();
  });

  it('deletes a run VirtLens started after it is chosen and confirmed, with the CSRF token', async () => {
    const user = userEvent.setup();
    render(<Checkups enabled csrfToken="csrf-9" version={0} />);
    await user.click(screen.getByRole('button', { name: 'Delete a run' }));
    const choice = await screen.findByRole('combobox', { name: 'Run to delete' });
    await user.selectOptions(choice, 'team-a/virtlens-latency-0a1b2c3d4e');
    await user.click(screen.getByRole('button', { name: 'Delete run' }));
    await waitFor(() => expect(calls.find((c) => c.path === '/api/v1/checkups/delete')).toBeDefined());
    expect(calls.find((c) => c.path === '/api/v1/checkups/delete')).toMatchObject({ method: 'POST', csrf: 'csrf-9', body: { namespace: 'team-a', runId: '0a1b2c3d4e' } });
    expect(calls.find((c) => c.path.startsWith('/api/v1/tables/checkups'))?.path).toContain('madeBy');
  });
});
