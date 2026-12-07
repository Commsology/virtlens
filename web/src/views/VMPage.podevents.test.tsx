import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { fakeServer } from '../test-server';
import { activityServer, sampleActivity } from '../test-activity';
import { pageServer } from '../test-vmpage';
import VMPage from './VMPage';

vi.mock('@carbon/charts-react', () => ({
  GaugeChart: () => <div data-testid="gauge" />,
  LineChart: () => <div data-testid="line" />,
}));

beforeEach(() => {
  window.localStorage.clear();
  window.history.replaceState(null, '', '/vms/prod/web-01');
  fakeServer();
  pageServer();
});

const activity = async () => within(await screen.findByRole('region', { name: 'Activity' }));

const podRow = { id: 'p1', cells: { vm: 'web-01', namespace: 'prod', time: '2026-11-19T11:50:00Z', task: 'Event', outcome: null, initiator: null, detail: 'SuccessfulMountVolume: MountVolume.SetUp succeeded', took: null, basis: 'x', source: 'Pod event' } };

/** The server answers with the pod events only when asked for them. */
const answer = (hidden: number) => (_ns: string, _name: string, url: URL) => {
  const base = sampleActivity();
  return url.searchParams.get('podEvents') === 'true' ? { ...base, rows: [...base.rows, podRow], hiddenPodEvents: 0 } : { ...base, hiddenPodEvents: hidden };
};

describe('pod events in the activity table', () => {
  it('hides them by default, says how many are hidden, and offers to include them', async () => {
    const server = activityServer(answer(16));
    render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    const a = await activity();
    expect(await a.findByText('16 pod events hidden')).toBeInTheDocument();
    expect(a.getByRole('checkbox', { name: 'Include pod events' })).not.toBeChecked();
    expect(a.queryByText(/SuccessfulMountVolume/)).toBeNull();
    expect(server.calls[0].searchParams.has('podEvents')).toBe(false);
  });

  it('says "1 pod event hidden" for one', async () => {
    activityServer(answer(1));
    render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    expect(await (await activity()).findByText('1 pod event hidden')).toBeInTheDocument();
  });

  it('shows them when the box is ticked, keeps the choice in the address, and drops the count', async () => {
    const server = activityServer(answer(16));
    render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    const a = await activity();
    await userEvent.click(await a.findByRole('checkbox', { name: 'Include pod events' }));
    expect(await a.findByText(/SuccessfulMountVolume/)).toBeInTheDocument();
    expect(a.queryByText(/pod events? hidden/)).toBeNull();
    expect(window.location.search).toBe('?podEvents=1');
    expect(server.calls.at(-1)?.searchParams.get('podEvents')).toBe('true');
    await userEvent.click(a.getByRole('checkbox', { name: 'Include pod events' }));
    await waitFor(() => expect(a.queryByText(/SuccessfulMountVolume/)).toBeNull());
    expect(window.location.search).toBe('');
  });

  it('starts with them shown when the address says so', async () => {
    window.history.replaceState(null, '', '/vms/prod/web-01?podEvents=1');
    activityServer(answer(16));
    render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    const a = await activity();
    expect(await a.findByText(/SuccessfulMountVolume/)).toBeInTheDocument();
    expect(a.getByRole('checkbox', { name: 'Include pod events' })).toBeChecked();
  });

  it('does not say "0 pod events hidden", which would read as nothing having happened, and still says how far back events go', async () => {
    activityServer(answer(0));
    render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    const a = await activity();
    expect(await a.findByText(/The oldest of 12 events read/)).toBeInTheDocument();
    expect(a.queryByText(/pod events? hidden/)).toBeNull();
  });
});
