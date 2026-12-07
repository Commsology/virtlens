import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import App from './App';
import { setCluster } from './api/cluster';
import { fakeMultiServer, type MultiFake } from './test-multi-server';

let server: MultiFake;

beforeEach(() => {
  window.matchMedia = vi.fn().mockImplementation((query: string) => ({
    matches: false,
    media: query,
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
  })) as unknown as typeof window.matchMedia;
  window.history.replaceState(null, '', '/vms');
  window.sessionStorage.clear();
  setCluster('');
});
afterEach(() => vi.restoreAllMocks());

const switcher = () => screen.getByLabelText('Switch cluster') as HTMLSelectElement;
const rowCalls = () => server.calls.filter((u) => u.pathname === '/api/v1/tables/vms');

describe('signing in to a server of several clusters', () => {
  it('offers the clusters by name, never an address, and signs in to the one chosen with its own token', async () => {
    const user = userEvent.setup();
    server = fakeMultiServer();
    render(<App />);
    const choose = await screen.findByLabelText('Cluster');
    expect([...(choose as HTMLSelectElement).options].map((o) => o.value)).toEqual(['east', 'west', 'lab']);
    expect(screen.queryByLabelText('API address')).not.toBeInTheDocument();
    expect(screen.queryByLabelText(/Cluster CA certificate/)).not.toBeInTheDocument();
    await user.selectOptions(choose, 'west');
    await user.type(screen.getByLabelText('Token'), 'tok-west');
    await user.click(screen.getByRole('button', { name: 'Sign in' }));
    expect(await screen.findByText('db-01')).toBeInTheDocument();
    expect(server.logins).toEqual([{ cluster: 'west', token: 'tok-west', csrf: 'login-csrf' }]);
    expect(switcher().value).toBe('west');
    expect(screen.getByTestId('user-name')).toHaveTextContent('user-of-west');
    await waitFor(() => expect(rowCalls().at(-1)?.searchParams.get('cluster')).toBe('west'));
  });

  it('says in plain words when the cluster refuses the token, and stays on the sign-in', async () => {
    const user = userEvent.setup();
    server = fakeMultiServer();
    render(<App />);
    await user.type(await screen.findByLabelText('Token'), 'tok-wrong');
    await user.click(screen.getByRole('button', { name: 'Sign in' }));
    expect(await screen.findByText('The cluster rejected this token.')).toBeInTheDocument();
    expect(server.signedIn()).toEqual([]);
  });
});

describe('the cluster switcher', () => {
  it('lists every cluster, marks those not signed in, and ends with all clusters', async () => {
    server = fakeMultiServer({ signedIn: ['east'] });
    render(<App />);
    await screen.findByText('web-01');
    expect([...switcher().options].map((o) => [o.value, o.textContent])).toEqual([
      ['east', 'east'],
      ['west', 'west (not signed in)'],
      ['lab', 'lab (not signed in)'],
      ['all', 'All clusters'],
    ]);
    expect(switcher().value).toBe('east');
  });

  it('shows the other cluster, every request naming it, when it is chosen', async () => {
    const user = userEvent.setup();
    server = fakeMultiServer({ signedIn: ['east', 'west'] });
    // A tab that has been here before starts on the cluster it last looked at, so even its first requests name one.
    window.sessionStorage.setItem('virtlens.cluster', 'east');
    setCluster('east');
    render(<App />);
    await screen.findByText('web-01');
    await user.selectOptions(switcher(), 'west');
    expect(await screen.findByText('db-01')).toBeInTheDocument();
    expect(screen.queryByText('web-01')).not.toBeInTheDocument();
    for (const u of server.calls.filter((c) => c.pathname.startsWith('/api/v1/') && !['/api/v1/session', '/api/v1/login', '/api/v1/help'].includes(c.pathname))) {
      expect(u.searchParams.get('cluster'), u.pathname + u.search).not.toBeNull();
    }
    expect(screen.getByTestId('user-name')).toHaveTextContent('user-of-west');
  });

  it('asks to sign in to a cluster that is chosen before the person is signed in to it', async () => {
    const user = userEvent.setup();
    server = fakeMultiServer({ signedIn: ['east'] });
    render(<App />);
    await screen.findByText('web-01');
    await user.selectOptions(switcher(), 'lab');
    expect(await screen.findByRole('heading', { name: 'Sign in to VirtLens' })).toBeInTheDocument();
    expect((screen.getByLabelText('Cluster') as HTMLSelectElement).value).toBe('lab');
    expect(rowCalls().some((u) => u.searchParams.get('cluster') === 'lab')).toBe(false);
    await user.type(screen.getByLabelText('Token'), 'tok-lab');
    await user.click(screen.getByRole('button', { name: 'Sign in' }));
    expect(await screen.findByText('dev-01')).toBeInTheDocument();
    expect(switcher().value).toBe('lab');
  });

  it('remembers the choice for this tab and follows a cluster named in the address', async () => {
    server = fakeMultiServer({ signedIn: ['east', 'west'] });
    window.sessionStorage.setItem('virtlens.cluster', 'west');
    render(<App />);
    await screen.findByText('db-01');
    expect(switcher().value).toBe('west');
  });
});

describe('only the cluster whose session ended asks to sign in again', () => {
  it('moves to the sign-in of that cluster and leaves the other signed in', async () => {
    const user = userEvent.setup();
    server = fakeMultiServer({ signedIn: ['east', 'west'] });
    render(<App />);
    await screen.findByText('web-01');
    server.expire('east');
    await user.selectOptions(switcher(), 'west');
    await screen.findByText('db-01');
    await user.selectOptions(switcher(), 'east');
    expect(await screen.findByRole('heading', { name: 'Sign in to VirtLens' })).toBeInTheDocument();
    expect(server.signedIn()).toEqual(['west']);
    await user.selectOptions(switcher(), 'west');
    expect(await screen.findByText('db-01')).toBeInTheDocument();
  });
});

describe('signing out', () => {
  it('signs out of the cluster on screen, with that cluster\'s own CSRF token, and no other', async () => {
    const user = userEvent.setup();
    server = fakeMultiServer({ signedIn: ['east', 'west'] });
    render(<App />);
    await screen.findByText('web-01');
    await user.click(screen.getByRole('button', { name: 'Sign out' }));
    await waitFor(() => expect(server.logouts).toEqual([{ cluster: 'east', csrf: 'csrf-east' }]));
    expect(server.signedIn()).toEqual(['west']);
    expect(await screen.findByRole('heading', { name: 'Sign in to VirtLens' })).toBeInTheDocument();
  });
});

describe('all clusters', () => {
  it('shows the rows of every cluster signed in to with a Cluster column, and names the one that is not', async () => {
    const user = userEvent.setup();
    server = fakeMultiServer({ signedIn: ['east', 'west'] });
    render(<App />);
    await screen.findByText('web-01');
    await user.selectOptions(switcher(), 'all');
    const table = await screen.findByRole('table');
    expect(await within(table).findByRole('columnheader', { name: /Cluster/ })).toBeInTheDocument();
    expect(within(table).getByText('db-01')).toBeInTheDocument();
    expect(within(table).getByText('web-01')).toBeInTheDocument();
    expect(within(table).getAllByText('west')).not.toHaveLength(0);
    const notice = await screen.findByText('Not every cluster is in this table');
    const box = notice.closest('[role="status"], .cds--inline-notification') as HTMLElement;
    expect(within(box).getByText(/lab/)).toBeInTheDocument();
    expect(within(box).getByText(/not signed in/i)).toBeInTheDocument();
    expect(rowCalls().at(-1)?.searchParams.get('cluster')).toBe('all');
  });

  it('says a cluster is slow or unreachable rather than leaving it out', async () => {
    const user = userEvent.setup();
    server = fakeMultiServer({ signedIn: ['east', 'west'] });
    server.state.west = 'slow';
    render(<App />);
    await screen.findByText('web-01');
    await user.selectOptions(switcher(), 'all');
    expect(await screen.findByText(/west: .*did not answer in time/)).toBeInTheDocument();
  });

  it('offers to sign in to a cluster that is missing, which opens its sign-in', async () => {
    const user = userEvent.setup();
    server = fakeMultiServer({ signedIn: ['east'] });
    render(<App />);
    await screen.findByText('web-01');
    await user.selectOptions(switcher(), 'all');
    await user.click(await screen.findByRole('button', { name: 'Sign in to lab' }));
    expect(await screen.findByRole('heading', { name: 'Sign in to VirtLens' })).toBeInTheDocument();
    expect((screen.getByLabelText('Cluster') as HTMLSelectElement).value).toBe('lab');
  });

  it('opens the VM page of the cluster a row is from', async () => {
    const user = userEvent.setup();
    server = fakeMultiServer({ signedIn: ['east', 'west'] });
    render(<App />);
    await screen.findByText('web-01');
    await user.selectOptions(switcher(), 'all');
    const link = await screen.findByRole('link', { name: 'db-01' });
    expect(link.getAttribute('href')).toBe('/vms/prod/db-01?cluster=west');
    expect(screen.queryByRole('button', { name: /Quick view/ })).not.toBeInTheDocument();
  });

  it('shows a page that needs one cluster as an overview that sums only what is known', async () => {
    const user = userEvent.setup();
    server = fakeMultiServer({ signedIn: ['east', 'west'] });
    window.history.replaceState(null, '', '/dashboard');
    render(<App />);
    await screen.findByLabelText('Switch cluster');
    await user.selectOptions(switcher(), 'all');
    expect(await screen.findByText('This page shows one cluster at a time')).toBeInTheDocument();
    const table = screen.getByRole('table', { name: 'Clusters' });
    expect(within(table).getByText('lab')).toBeInTheDocument();
    expect(within(table).getAllByText('Not signed in')).toHaveLength(1);
    expect(screen.getByText(/3 VMs so far, from 2 of 3 clusters/)).toBeInTheDocument();
    expect(screen.getByText(/Not counted: lab \(not signed in\)/)).toBeInTheDocument();
    expect(server.calls.some((u) => u.pathname === '/api/v1/dashboard' && u.searchParams.get('cluster') === 'all')).toBe(false);
  });

  it('opens on the overview of a page that needs one cluster when the tab last looked at all of them', async () => {
    server = fakeMultiServer({ signedIn: ['east', 'west'] });
    window.sessionStorage.setItem('virtlens.cluster', 'all');
    setCluster('all');
    window.history.replaceState(null, '', '/dashboard');
    render(<App />);
    expect(await screen.findByText('This page shows one cluster at a time')).toBeInTheDocument();
    expect(switcher().value).toBe('all');
  });

  it('signs out of all clusters with the CSRF token of each session it ends', async () => {
    const user = userEvent.setup();
    server = fakeMultiServer({ signedIn: ['east', 'west'] });
    render(<App />);
    await screen.findByText('web-01');
    await user.selectOptions(switcher(), 'all');
    await user.click(await screen.findByRole('button', { name: 'Sign out' }));
    await waitFor(() => expect(server.logouts).toEqual([{ cluster: 'all', csrf: 'csrf-east,csrf-west' }]));
  });
});

describe('health and reports of all clusters, side by side', () => {
  beforeEach(() => {
    window.history.replaceState(null, '', '/health');
    setCluster('all');
  });

  it('shows each signed-in cluster on its own line, sums only those, and says how many clusters are not covered', async () => {
    server = fakeMultiServer({ signedIn: ['east', 'west'] });
    render(<App />);
    const sum = await screen.findByTestId('health-sum');
    expect(within(sum).getAllByRole('cell').map((c) => c.textContent)).toEqual(['The 2 clusters that answered', '2 of 3', '5', '0', '0', '5', '0']);
    expect(within(screen.getByTestId('health-lab')).getByText('Not signed in')).toBeInTheDocument();
    expect(within(screen.getByTestId('health-lab')).getAllByRole('cell').at(2)).toHaveTextContent('–');
    expect(screen.getByText('1 of 3 clusters are not in this view')).toBeInTheDocument();
    const asked = server.calls.find((u) => u.pathname === '/api/v1/clusters/health');
    expect(asked?.searchParams.has('cluster')).toBe(false);
  });

  it('never shows a cluster the person is not signed in to: only the sign-in state is there', async () => {
    server = fakeMultiServer({ signedIn: ['east'] });
    render(<App />);
    const sum = await screen.findByTestId('health-sum');
    expect(within(sum).getAllByRole('cell').map((c) => c.textContent)).toEqual(['The 1 cluster that answered', '1 of 3', '3', '0', '0', '3', '0']);
    expect(within(screen.getByTestId('health-west')).getAllByRole('cell').at(2)).toHaveTextContent('–');
    expect(document.body).not.toHaveTextContent('7');
  });

  it('shows a slow cluster as not answering and keeps the others', async () => {
    server = fakeMultiServer({ signedIn: ['east', 'west'] });
    server.state.west = 'slow';
    render(<App />);
    const west = await screen.findByTestId('health-west');
    expect(within(west).getByText('Did not answer')).toBeInTheDocument();
    expect(within(screen.getByTestId('health-east')).getAllByRole('cell').at(2)).toHaveTextContent('3');
    expect(within(screen.getByTestId('health-sum')).getAllByRole('cell').at(2)).toHaveTextContent('3');
  });

  it('shows a report with a column for each cluster', async () => {
    window.history.replaceState(null, '', '/capacity');
    server = fakeMultiServer({ signedIn: ['east', 'west'] });
    render(<App />);
    const row = await screen.findByTestId('across-vms');
    expect(within(row).getAllByRole('cell').map((c) => c.textContent)).toEqual(['VMs', '2', '1', '–']);
    expect(server.calls.find((u) => u.pathname === '/api/v1/clusters/reports/capacity')?.searchParams.has('cluster')).toBe(false);
  });
});
