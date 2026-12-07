import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Dashboard as DashboardData } from '../api/dashboard';
import Dashboard from './Dashboard';

// The charts draw SVG with measured sizes, which jsdom cannot do; the end-to-end
// tests run the real ones. Here each chart is a placeholder that shows its data.
vi.mock('@carbon/charts-react', () => {
  const Stub = ({ data, options }: { data: { group: string; value: number }[]; options: { theme: string } }) => (
    <ul data-testid="stub-chart" data-theme={options.theme}>{data.map((d) => <li key={d.group}>{d.group}: {d.value}</li>)}</ul>
  );
  return { SimpleBarChart: Stub, GroupedBarChart: Stub };
});
vi.mock('@carbon/charts-react/styles.css', () => ({}));

const data: DashboardData = {
  notices: ['Prometheus keeps 1.9 days of data, fewer than the 30 needed for availability. Red Hat describes how to add persistent storage: https://example.test/docs'],
  cards: [
    { id: 'totalVMs', label: 'Total VMs', value: 50, href: '/vms' },
    { id: 'runningVMs', label: 'Running', value: 0, href: '/vms?filter=status:eq:Running' },
    { id: 'nodesReady', label: 'Nodes ready', value: null, reason: 'Your rights do not allow listing nodes.' },
    { id: 'findings', label: 'Findings', value: null, reason: 'Health checks are not available yet.' },
    { id: 'oldSnapshots', label: 'Old snapshots', value: 3, href: '/snapshots?filter=age:gte:2592001' },
  ],
  charts: [
    { id: 'vmsByStatus', title: 'VMs by status', state: 'ok', points: [{ label: 'Running', value: 36, href: '/vms?filter=status:eq:Running' }, { label: 'Stopped', value: 9, href: '/vms?filter=status:eq:Stopped' }] },
    { id: 'nodesByLoad', title: 'Nodes by real CPU load', state: 'unknown', reason: 'Prometheus could not be read.', points: [] },
    { id: 'vmsPerNode', title: 'VMs per node', state: 'ok', note: '1 node is not shown: its figure is not known.', points: [{ label: 'node-1', value: 9, href: '/vms?filter=node:eq:node-1', opens: 'The VMs running on node-1.' }] },
  ],
};

beforeEach(() => {
  window.history.replaceState(null, '', '/');
  vi.stubGlobal('fetch', vi.fn(async () => new Response(JSON.stringify(data), { headers: { 'Content-Type': 'application/json' } })));
});
afterEach(() => vi.unstubAllGlobals());

describe('the dashboard', () => {
  it('shows each notice the server sends, as a warning above the totals, and none when there are none', async () => {
    const { unmount } = render(<Dashboard version={0} theme="g10" />);
    const notice = await screen.findByTestId('dashboard-notice');
    expect(notice).toHaveTextContent('Prometheus keeps 1.9 days of data, fewer than the 30 needed for availability.');
    expect(notice.className).toMatch(/--warning/);
    unmount();
    vi.stubGlobal('fetch', vi.fn(async () => new Response(JSON.stringify({ ...data, notices: [] }), { headers: { 'Content-Type': 'application/json' } })));
    render(<Dashboard version={1} theme="g10" />);
    await screen.findByTestId('card-runningVMs-value');
    expect(screen.queryByTestId('dashboard-notice')).toBeNull();
  });

  it('links the documentation by a short label and never prints its address', async () => {
    render(<Dashboard version={0} theme="g10" />);
    const notice = await screen.findByTestId('dashboard-notice');
    expect(notice).not.toHaveTextContent('https://');
    const open = vi.spyOn(window, 'open').mockReturnValue(null);
    await userEvent.click(within(notice).getByRole('button', { name: 'Red Hat describes how to add persistent storage' }));
    expect(open).toHaveBeenCalledWith('https://example.test/docs', '_blank', 'noopener,noreferrer');
    open.mockRestore();
    expect(notice).toHaveTextContent('fewer than the 30 needed for availability.');
  });

  it('keeps a notice that holds no address whole', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => new Response(JSON.stringify({ ...data, notices: ['Only 2 days of history.'] }), { headers: { 'Content-Type': 'application/json' } })));
    render(<Dashboard version={0} theme="g10" />);
    const notice = await screen.findByTestId('dashboard-notice');
    expect(notice).toHaveTextContent('Only 2 days of history.');
    expect(within(notice).queryByRole('button')).toBeNull();
  });

  it('orders the page: what needs attention, then the key figures, then the detail', async () => {
    render(<Dashboard version={0} theme="g10" />);
    await screen.findByTestId('card-runningVMs-value');
    const attention = screen.getByRole('region', { name: 'Needs attention' });
    const figures = screen.getByRole('region', { name: 'Key figures' });
    const detail = screen.getByRole('region', { name: 'Detail' });
    expect(within(attention).getByTestId('card-findings')).toBeInTheDocument();
    expect(within(attention).getByTestId('card-oldSnapshots')).toBeInTheDocument();
    expect(within(attention).queryByTestId('card-totalVMs')).toBeNull();
    expect(within(figures).getByTestId('card-totalVMs')).toBeInTheDocument();
    expect(within(figures).getByTestId('card-nodesReady')).toBeInTheDocument();
    expect(within(detail).getByTestId('chart-vmsByStatus')).toBeInTheDocument();
    expect(attention.compareDocumentPosition(figures) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(figures.compareDocumentPosition(detail) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

  it('shows a known zero as 0 and an unknown figure as not known with its reason, never 0', async () => {
    render(<Dashboard version={0} theme="g10" />);
    expect(await screen.findByTestId('card-runningVMs-value')).toHaveTextContent('0');
    const nodes = screen.getByTestId('card-nodesReady');
    expect(within(nodes).getByTestId('card-nodesReady-value')).toHaveTextContent('–');
    expect(nodes).toHaveTextContent('Not known. Your rights do not allow listing nodes.');
    expect(screen.getByTestId('card-findings')).toHaveTextContent('Health checks are not available yet.');
  });

  it('opens the matching table when a card is clicked, and does not make a not-known card a link', async () => {
    render(<Dashboard version={0} theme="g10" />);
    await userEvent.click(await screen.findByTestId('card-runningVMs'));
    expect(window.location.pathname + window.location.search).toBe('/vms?filter=status:eq:Running');
    expect(within(screen.getByTestId('card-nodesReady')).queryByRole('link')).toBeNull();
    expect(screen.getByTestId('card-nodesReady').tagName).not.toBe('A');
  });

  it('says a chart is not known, with the reason, and draws no bars for it', async () => {
    render(<Dashboard version={0} theme="g10" />);
    expect(await screen.findByTestId('chart-nodesByLoad-unknown')).toHaveTextContent('Not known. Prometheus could not be read.');
    expect(within(screen.getByTestId('chart-nodesByLoad')).queryByTestId('stub-chart')).toBeNull();
  });

  it('shows a note about nodes left out of a per-node chart', async () => {
    render(<Dashboard version={0} theme="g10" />);
    expect(await screen.findByTestId('chart-vmsPerNode')).toHaveTextContent('1 node is not shown');
  });

  it('gives every bar a keyboard path: a table of links to the filtered tables', async () => {
    render(<Dashboard version={0} theme="g10" />);
    const card = await screen.findByTestId('chart-vmsByStatus');
    await userEvent.click(within(card).getByRole('button', { name: 'Show as table' }));
    const link = within(card).getByRole('link', { name: 'Stopped' });
    expect(link).toHaveAttribute('href', '/vms?filter=status:eq:Stopped');
    await userEvent.click(link);
    expect(window.location.search).toBe('?filter=status:eq:Stopped');
  });

  it('says in the table view what a bar opens when that is not just what it counts', async () => {
    render(<Dashboard version={0} theme="g10" />);
    const card = await screen.findByTestId('chart-vmsPerNode');
    await userEvent.click(within(card).getByRole('button', { name: 'Show as table' }));
    expect(within(card).getByText('The VMs running on node-1.')).toBeInTheDocument();
  });

  it('says so when the dashboard cannot be read', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => new Response(JSON.stringify({ error: 'The inventory is not ready yet.' }), { status: 503 })));
    render(<Dashboard version={0} theme="g10" />);
    expect(await screen.findByRole('alert')).toHaveTextContent('The inventory is not ready yet.');
  });
});

describe('the charts follow the page', () => {
  afterEach(() => {
    document.documentElement.classList.remove('cds--g100');
  });

  it('draw in the theme the page shows, even when the theme they were given is another', async () => {
    document.documentElement.classList.add('cds--g100');
    render(<Dashboard version={0} theme="g10" />);
    const charts = await screen.findAllByTestId('stub-chart');
    expect(charts.map((c) => c.getAttribute('data-theme'))).toEqual(['g100', 'g100']);
  });
});

describe('while the first metrics reading is running', () => {
  const loading: DashboardData = {
    ...data,
    metricsLoading: true,
    charts: [
      data.charts[0],
      { id: 'nodesByLoad', title: 'Nodes by real CPU load', state: 'unknown', loading: true, reason: 'Metrics are still loading, so real load is not known yet.', points: [] },
    ],
  };
  const answer = (body: DashboardData) => vi.stubGlobal('fetch', vi.fn(async () => new Response(JSON.stringify(body), { headers: { 'Content-Type': 'application/json' } })));

  it('says so once, in one short line near the top, and not on a card', async () => {
    answer(loading);
    render(<Dashboard version={0} theme="g10" />);
    const line = await screen.findByTestId('dashboard-loading');
    expect(line).toHaveTextContent('Metrics are loading');
    expect(line.textContent!.length).toBeLessThan(80);
    expect(screen.getAllByText(/metrics are loading/i)).toHaveLength(1);
    expect(screen.getByTestId('dashboard').firstElementChild).toContainElement(line);
  });

  it('shows a chart that waits for metrics as a dash, with the reason one click away, not printed', async () => {
    answer(loading);
    render(<Dashboard version={0} theme="g10" />);
    const unknown = await screen.findByTestId('chart-nodesByLoad-unknown');
    expect(unknown).toHaveTextContent('–');
    expect(unknown).not.toHaveTextContent('Not known.');
    const why = within(unknown).getByRole('button', { name: 'Why is this not known?' });
    expect(why).toHaveAttribute('aria-expanded', 'false');
    // The reason is in the toggle tip, which is hidden until the button opens it.
    expect(screen.getByText(/Metrics are still loading, so real load is not known yet\./).closest('.cds--popover-content')).not.toBeNull();
    await userEvent.click(why);
    expect(why).toHaveAttribute('aria-expanded', 'true');
  });

  it('keeps the line out of a dashboard whose metrics are read, and prints a failed chart reason in full', async () => {
    render(<Dashboard version={0} theme="g10" />);
    await screen.findByTestId('chart-nodesByLoad-unknown');
    expect(screen.queryByTestId('dashboard-loading')).toBeNull();
    expect(screen.queryByTestId('dashboard-loading-slot')).toBeNull();
    expect(screen.getByTestId('chart-nodesByLoad-unknown')).toHaveTextContent('Not known. Prometheus could not be read.');
  });

  it('keeps the line\'s space when the figures arrive, so nothing below it moves', async () => {
    answer(loading);
    const { rerender } = render(<Dashboard version={0} theme="g10" />);
    await screen.findByTestId('dashboard-loading');
    answer({ ...data, metricsLoading: false });
    rerender(<Dashboard version={1} theme="g10" />);
    await screen.findByTestId('chart-nodesByLoad-unknown');
    expect(screen.queryByTestId('dashboard-loading')).toBeNull();
    expect(screen.getByTestId('dashboard-loading-slot')).toBeInTheDocument();
  });
});
