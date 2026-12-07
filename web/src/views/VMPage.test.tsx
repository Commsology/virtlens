import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { fakeServer } from '../test-server';
import { loadingMetrics, notKnownAvailability, pageServer, readyMetrics } from '../test-vmpage';
import VMPage from './VMPage';

vi.mock('@carbon/charts-react', () => ({
  GaugeChart: () => <div data-testid="gauge" />,
  LineChart: () => <div data-testid="line" />,
}));

beforeEach(() => {
  window.localStorage.clear();
  window.history.replaceState(null, '', '/vms/prod/web-01');
  fakeServer();
});

describe('the VM page', () => {
  it('shows the dials, hardware, configuration, last migration, disks, NICs and snapshots of the VM', async () => {
    pageServer();
    render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    expect(await screen.findByTestId('dial-cpu-value')).toHaveTextContent('0.5 of 2 cores');
    expect(screen.getByTestId('dial-memory-value')).toHaveTextContent('2 GiB of 4 GiB');
    expect(screen.getByTestId('dial-storage-value')).toHaveTextContent('10 GiB of 30 GiB');
    expect(screen.getByTestId('dial-iopsRead-value')).toHaveTextContent('12.5 ops/s');
    expect(screen.getByTestId('dial-availability-value')).toHaveTextContent('99.85 %');
    expect(screen.getByTestId('dial-latencyWrite-value')).toHaveTextContent('–');

    const hw = screen.getByRole('region', { name: 'Hardware' });
    expect(within(hw).getByText('vCPUs').nextElementSibling).toHaveTextContent('2 (1 socket × 2 cores × 1 thread)');
    expect(within(hw).getByText('Memory').nextElementSibling).toHaveTextContent('4 GiB');
    expect(within(hw).getByText('Node').nextElementSibling).toHaveTextContent('node-1');
    expect(within(hw).getByText('Live-migratable').nextElementSibling).toHaveTextContent('Yes');

    const cfg = screen.getByRole('region', { name: 'Run settings' });
    expect(within(cfg).getByText('Run strategy').nextElementSibling).toHaveTextContent('Always');
    expect(within(cfg).getByText('Eviction strategy').nextElementSibling).toHaveTextContent('LiveMigrate');
    expect(within(cfg).getByText('Guest agent').nextElementSibling).toHaveTextContent('Connected');
    expect(within(cfg).getByText('Source').nextElementSibling).toHaveTextContent('Created: from rhel9');
    expect(within(cfg).getByText('Last migration').nextElementSibling).toHaveTextContent('node-1 → node-2, 40s, Succeeded');

    expect(within(screen.getByRole('region', { name: 'Disks' })).getByRole('row', { name: /rootdisk.*virtio/ })).toBeInTheDocument();
    expect(within(screen.getByRole('region', { name: 'Network interfaces' })).getByRole('row', { name: /default.*masquerade/ })).toBeInTheDocument();
    expect(within(screen.getByRole('region', { name: 'Snapshots' })).getByRole('row', { name: /before-upgrade.*Succeeded/ })).toBeInTheDocument();
    expect(screen.getByRole('region', { name: 'Health' })).toHaveTextContent('Health checks are not available yet.');
  });

  it('says a VM never migrated and has no snapshots, rather than leaving a blank', async () => {
    pageServer();
    render(<VMPage ns="prod" name="web-02" pollMs={10} />);
    const cfg = await screen.findByRole('region', { name: 'Run settings' });
    expect(within(cfg).getByText('Last migration').nextElementSibling).toHaveTextContent('Never migrated');
    expect(within(screen.getByRole('region', { name: 'Snapshots' })).getByText('This VM has no snapshots.')).toBeInTheDocument();
  });

  it('shows availability not known with its reason, never a percentage', async () => {
    pageServer(() => readyMetrics('1h', { availability: notKnownAvailability }));
    render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    const v = await screen.findByTestId('dial-availability-value');
    expect(v).toHaveTextContent('–');
    expect(v).not.toHaveTextContent('%');
    expect(screen.getByText(/keeps less history than 30 days/)).toBeInTheDocument();
  });

  it('says what a ready history is made of when the server gives a reason, so sample history is labelled', async () => {
    pageServer((_n, _m, r) =>
      readyMetrics(r, { series: { state: 'ready', reason: 'Sample history made up by the demo; none of it was read from a cluster.', stepSeconds: 60, data: { cpu: [[1, 0.1]] } } }),
    );
    render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    expect(await screen.findByText(/Sample history made up by the demo/)).toBeInTheDocument();
  });

  it('asks again while the series load and shows them when they arrive, without a skeleton in between', async () => {
    const srv = pageServer((_n, _m, r, n) => (n < 3 ? loadingMetrics() : readyMetrics(r)));
    render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    expect(await screen.findByTestId('dial-cpu-value')).toBeInTheDocument();
    await waitFor(() => expect(screen.getAllByTestId('line').length).toBeGreaterThan(0));
    expect(srv.calls.filter((u) => u.pathname.endsWith('/metrics')).length).toBeGreaterThanOrEqual(3);
  });

  it('reads the series again for another range', async () => {
    const user = userEvent.setup();
    const srv = pageServer();
    render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    await screen.findByTestId('dial-cpu-value');
    await user.click(screen.getByRole('tab', { name: 'Last 7 days' }));
    await waitFor(() => expect(srv.calls.some((u) => u.searchParams.get('range') === '7d')).toBe(true));
  });

  it('says so when the VM does not exist or cannot be read, naming nothing else', async () => {
    pageServer();
    render(<VMPage ns="prod" name="nope" pollMs={10} />);
    expect(await screen.findByText('No such VM.')).toBeInTheDocument();
  });

  it('shows a stopped VM with dials that say it is not running', async () => {
    pageServer((_n, _m, r) =>
      readyMetrics(r, {
        running: false,
        dials: Object.fromEntries(
          Object.keys(readyMetrics().dials).map((k) => [k, { value: null, max: null, unit: 'cores', reason: 'The VM is not running.' }]),
        ),
      }),
    );
    render(<VMPage ns="dev" name="dev-01" pollMs={10} />);
    expect(await screen.findByTestId('dial-cpu-value')).toHaveTextContent('–');
    expect(screen.getAllByText('The VM is not running.').length).toBeGreaterThan(0);
  });

  it('says availability is since the VM was created when the window is its age', async () => {
    pageServer(() => readyMetrics('1h', { availability: { state: 'known', percent: 100, windowSeconds: 4 * 86400, sinceCreated: true } }));
    render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    expect(await screen.findByText('Availability (since created)')).toBeInTheDocument();
    expect(screen.queryByText('Availability (30 days)')).toBeNull();
  });

  it('labels availability as 30 days when the window is the full 30 days', async () => {
    pageServer();
    render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    expect(await screen.findByText('Availability (30 days)')).toBeInTheDocument();
  });

  it('shows what the storage dial leaves out', async () => {
    pageServer((_n, _m, r) => {
      const m = readyMetrics(r);
      m.dials.storage = { ...m.dials.storage, note: 'Claims only. The VM has 1 more disk(s) on emptyDisk or a container image.' };
      return m;
    });
    render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    expect(await screen.findByText(/Claims only\./)).toBeInTheDocument();
  });
});
