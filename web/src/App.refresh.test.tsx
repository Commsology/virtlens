import { act, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import App from './App';
import { fakeInventoryServer, type InventoryFake } from './test-inventory-server';

let server: InventoryFake;

beforeEach(() => {
  window.matchMedia = vi.fn().mockImplementation((query: string) => ({
    matches: false,
    media: query,
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
  })) as unknown as typeof window.matchMedia;
  window.history.replaceState(null, '', '/vms');
});
afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
});

describe('Refresh button', () => {
  it('stays busy until the new data has arrived, and pressing it twice joins', async () => {
    const user = userEvent.setup();
    server = fakeInventoryServer();
    const release = server.holdRefresh();
    render(<App />);
    const button = await screen.findByRole('button', { name: 'Refresh' });
    await screen.findByText('web-01');
    const rowCallsBefore = server.rowCalls().length;

    await user.click(button);
    await waitFor(() => expect(button).toBeDisabled());
    expect(button).toHaveAttribute('aria-busy', 'true');
    await user.click(button);
    expect(server.refreshCalls).toHaveLength(1);
    expect(server.rowCalls().length).toBe(rowCallsBefore);

    release();
    await waitFor(() => expect(button).toBeEnabled());
    expect(button).not.toHaveAttribute('aria-busy', 'true');
    await waitFor(() => expect(server.rowCalls().length).toBeGreaterThan(rowCallsBefore));
    expect(server.refreshCalls[0].csrf).toBe('sess-csrf');
  });

  it('says why when a refresh is refused or fails, and can be pressed again', async () => {
    const user = userEvent.setup();
    server = fakeInventoryServer();
    server.failRefresh(502, 'VirtLens could not read the cluster just now.');
    render(<App />);
    const button = await screen.findByRole('button', { name: 'Refresh' });
    await user.click(button);
    expect(await screen.findByText(/could not read the cluster just now/)).toBeInTheDocument();
    await waitFor(() => expect(button).toBeEnabled());
    await user.click(button);
    await waitFor(() => expect(server.refreshCalls).toHaveLength(2));
  });

  it('is not shown when the server cannot refresh (demo mode)', async () => {
    server = fakeInventoryServer({ status: { refreshable: false } });
    render(<App />);
    await screen.findByText('web-01');
    expect(screen.queryByRole('button', { name: 'Refresh' })).not.toBeInTheDocument();
  });

  it('shows when the data was read', async () => {
    server = fakeInventoryServer({ status: { takenAt: '2026-11-19T09:00:00Z' } });
    render(<App />);
    expect(await screen.findByTestId('data-age')).toHaveTextContent(/Data from/);
  });
});

describe('auto-refresh', () => {
  it('reads again every interval and keeps filter, sort, page and the rows on screen', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    server = fakeInventoryServer({ status: { refreshIntervalSeconds: 60 } });
    window.history.replaceState(null, '', '/vms?sort=memory:desc&filter=status:eq:Running&pageSize=2&page=2');
    render(<App />);
    const row = await screen.findByText('web-02');
    // The interval is armed only once /status has been read, which can land after the rows; advancing the clock before that skips the first tick.
    await screen.findByTestId('data-age');
    const first = server.rowCalls().at(-1)!;
    const url = window.location.search;

    await act(async () => {
      await vi.advanceTimersByTimeAsync(59_000);
    });
    expect(server.rowCalls().length).toBe(1);
    await act(async () => {
      await vi.advanceTimersByTimeAsync(2_000);
    });
    await waitFor(() => expect(server.rowCalls().length).toBe(2));

    expect(server.rowCalls().at(-1)!.search).toBe(first.search);
    expect(window.location.search).toBe(url);
    // The same row element: the table was updated in place, not rebuilt or replaced by a skeleton.
    expect(screen.getByText('web-02')).toBe(row);
    expect(document.querySelector('[aria-busy="true"]')).toBeNull();
  });

  it('keeps the rows and says so when a background read fails', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    server = fakeInventoryServer({ status: { refreshIntervalSeconds: 60 } });
    render(<App />);
    await screen.findByText('web-01');
    await screen.findByTestId('data-age');
    const real = globalThis.fetch;
    vi.stubGlobal('fetch', vi.fn(async (input: Request | string, init?: RequestInit) => {
      const url = typeof input === 'string' ? input : input.url;
      if (url.includes('/api/v1/tables/vms')) return new Response(JSON.stringify({ error: 'VirtLens could not read the cluster just now.' }), { status: 502, headers: { 'Content-Type': 'application/json' } });
      return real(input, init);
    }));
    await act(async () => {
      await vi.advanceTimersByTimeAsync(61_000);
    });
    expect(await screen.findByText('Could not refresh the table')).toBeInTheDocument();
    expect(screen.getByText('web-01')).toBeInTheDocument();
  });

  it('does not poll when the interval is zero', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    server = fakeInventoryServer({ status: { refreshIntervalSeconds: 0 } });
    render(<App />);
    await screen.findByText('web-01');
    await screen.findByTestId('data-age');
    await act(async () => {
      await vi.advanceTimersByTimeAsync(300_000);
    });
    expect(server.rowCalls().length).toBe(1);
  });
});

describe('banners from the status', () => {
  it('says when KubeVirt is not installed, and the dismissal is remembered for that cluster only', async () => {
    const user = userEvent.setup();
    server = fakeInventoryServer({ status: { kubevirtInstalled: false, missing: ['virtualmachines.kubevirt.io'] } });
    const first = render(<App />);
    expect(await screen.findByText('KubeVirt is not installed on this cluster')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: /close/i }));
    expect(screen.queryByText('KubeVirt is not installed on this cluster')).not.toBeInTheDocument();
    expect(localStorage.getItem('virtlens.dismiss.kubevirt.lab-cluster')).not.toBeNull();
    first.unmount();

    render(<App />);
    await screen.findByText('web-01');
    expect(screen.queryByText('KubeVirt is not installed on this cluster')).not.toBeInTheDocument();
  });

  it('lists every refusal with the one resource and the role that would allow it', async () => {
    server = fakeInventoryServer({
      status: {
        refusals: [
          { resource: 'virtualmachineinstances.kubevirt.io', namespace: 'prod', verb: 'list', role: 'Ask for a role in namespace prod that allows only: list virtualmachineinstances.kubevirt.io.' },
          { resource: 'virtualmachines.kubevirt.io', verb: 'list', role: 'Ask for a cluster role that allows only: list virtualmachines.kubevirt.io.' },
        ],
      },
    });
    render(<App />);
    const banner = await screen.findByText('Some of the cluster could not be read');
    const text = banner.closest('.vl-notice')!.textContent!;
    expect(text).toContain('virtualmachineinstances.kubevirt.io');
    expect(text).toContain('in namespace prod');
    expect(text).toContain('Ask for a cluster role that allows only: list virtualmachines.kubevirt.io.');
  });

  it('warns that the data is older than it should be when the last refresh failed', async () => {
    server = fakeInventoryServer({ status: { stale: true, error: 'VirtLens could not read the cluster just now. The reason is in the server log.' } });
    render(<App />);
    expect(await screen.findByText('Showing older data')).toBeInTheDocument();
  });

  it('tells the person a newer release exists, with a link to its page', async () => {
    const open = vi.spyOn(window, 'open').mockReturnValue(null);
    const user = userEvent.setup();
    server = fakeInventoryServer({
      status: { update: { enabled: true, state: 'available', current: 'v1.3.0', latest: 'v1.4.0', url: 'https://github.com/neil1taylor/virtlens/releases/tag/v1.4.0' } },
    });
    render(<App />);
    const banner = await screen.findByText('A newer VirtLens is available');
    const box = banner.closest('.cds--actionable-notification')!;
    expect(box.textContent).toContain('v1.4.0');
    expect(box.textContent).toContain('v1.3.0');
    await user.click(within(box as HTMLElement).getByRole('button', { name: /release page/i }));
    expect(open).toHaveBeenCalledWith('https://github.com/neil1taylor/virtlens/releases/tag/v1.4.0', '_blank', 'noopener,noreferrer');
    open.mockRestore();
  });

  it('shows no update banner when the check is off, current, or could not get an answer', async () => {
    for (const update of [
      { enabled: false, state: 'off' as const },
      { enabled: true, state: 'current' as const, current: 'v1.3.0', latest: 'v1.3.0' },
      { enabled: true, state: 'not_known' as const, reason: 'The project\'s releases page could not be reached' },
    ]) {
      server = fakeInventoryServer({ status: { update } });
      const view = render(<App />);
      await screen.findByText('web-01');
      expect(screen.queryByText('A newer VirtLens is available')).not.toBeInTheDocument();
      view.unmount();
    }
  });

  it('shows no banner for a healthy cluster', async () => {
    server = fakeInventoryServer();
    render(<App />);
    await screen.findByText('web-01');
    expect(screen.queryByText('Showing older data')).not.toBeInTheDocument();
    expect(screen.queryByText('Some of the cluster could not be read')).not.toBeInTheDocument();
    expect(screen.queryByText('KubeVirt is not installed on this cluster')).not.toBeInTheDocument();
  });
});

describe('a table that cannot be filled', () => {
  it('says not installed in the table itself, not an error and not "no VMs"', async () => {
    server = fakeInventoryServer({ tableState: { state: 'not_installed', message: 'virtualmachines.kubevirt.io is not installed on this cluster (the cluster does not serve it), so there is nothing to list here.' } });
    render(<App />);
    expect(await screen.findByText(/is not installed on this cluster \(the cluster does not serve it\)/)).toBeInTheDocument();
    expect(screen.queryByText('There are no virtual machines in this cluster.')).not.toBeInTheDocument();
    expect(screen.queryByText('Could not load the table')).not.toBeInTheDocument();
  });

  it('says refused in the table itself', async () => {
    server = fakeInventoryServer({ tableState: { state: 'refused', message: 'Not readable: your rights do not allow listing virtualmachines.kubevirt.io.' } });
    render(<App />);
    expect(await screen.findByText(/your rights do not allow listing/)).toBeInTheDocument();
    expect(screen.queryByText('There are no virtual machines in this cluster.')).not.toBeInTheDocument();
  });
});
