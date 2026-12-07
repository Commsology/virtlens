import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { act } from 'react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { Session } from '../api/session';
import ClusterOverview from './ClusterOverview';

type Cluster = NonNullable<Session['clusters']>[number];

const signedIn = (name: string, vms?: number, vmsNote?: string, state: 'idle' | 'loading' | 'failed' = 'idle'): Cluster => ({
  name,
  signedIn: true,
  user: { name: 'alice', groups: [] },
  csrfToken: `c-${name}`,
  state,
  ...(vms === undefined ? {} : { vms }),
  ...(vmsNote ? { vmsNote } : {}),
});

const session = (clusters: Cluster[]): Session => {
  const counted = clusters.filter((c) => c.vms !== undefined);
  return {
    cluster: { name: '' },
    demo: false,
    multiCluster: true,
    clusters,
    summary: { vms: { known: counted.length ? counted.reduce((n, c) => n + c.vms!, 0) : null, clustersCounted: counted.length, clustersTotal: clusters.length } },
  };
};

const base = (known: number | null, counted: number): Session =>
  session([counted > 0 ? signedIn('east', known ?? 0) : { name: 'east', signedIn: false }, { name: 'west', signedIn: false }]);

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

/** The page asks for the session again when it opens; this answers with the given one, and records the asks. */
const serverAnswers = (...answers: Session[]) => {
  const fetchMock = vi.fn(async () => new Response(JSON.stringify(answers[Math.min(fetchMock.mock.calls.length - 1, answers.length - 1)]), { status: 200 }));
  vi.stubGlobal('fetch', fetchMock);
  return fetchMock;
};

describe('ClusterOverview', () => {
  it('shows the total of two clusters that are signed in and read', async () => {
    const read = session([signedIn('east', 3), signedIn('west', 4)]);
    serverAnswers(read);
    render(<ClusterOverview session={read} onOpen={vi.fn()} />);
    expect(await screen.findByText(/7 VMs, from all 2 clusters/)).toBeInTheDocument();
    expect(screen.queryByText(/not known/)).not.toBeInTheDocument();
    expect(screen.queryByText(/Not counted/)).not.toBeInTheDocument();
  });

  it('shows the total when the session was fetched before the clusters were read and is fetched again', async () => {
    const stale = session([signedIn('east', undefined, 'not read yet', 'loading'), signedIn('west', undefined, 'not read yet', 'loading')]);
    const read = session([signedIn('east', 3), signedIn('west', 4)]);
    const fetchMock = serverAnswers(read);
    render(<ClusterOverview session={stale} onOpen={vi.fn()} />);
    await waitFor(() => expect(fetchMock).toHaveBeenCalled(), { timeout: 500 });
    expect(await screen.findByText(/7 VMs, from all 2 clusters/)).toBeInTheDocument();
    expect(fetchMock).toHaveBeenCalledWith('/api/v1/session', expect.anything());
  });

  it('gives the total so far and what is not counted, with the reason, for a cluster still loading', async () => {
    const s = session([signedIn('east', 3), signedIn('west', undefined, 'not read yet', 'loading')]);
    serverAnswers(s);
    render(<ClusterOverview session={s} onOpen={vi.fn()} />);
    expect(await screen.findByText(/3 VMs so far, from 1 of 2 clusters/)).toBeInTheDocument();
    expect(screen.getByText(/Not counted: west \(not read yet; open west to read it\)/)).toBeInTheDocument();
  });

  it('says that no cluster has been read, with each reason, and never gives a 0', async () => {
    const s = session([signedIn('east', undefined, 'not read yet', 'loading'), { name: 'west', signedIn: false }]);
    serverAnswers(s);
    render(<ClusterOverview session={s} onOpen={vi.fn()} />);
    expect(await screen.findByText(/The VM total is not known: none of the 2 clusters has been read/)).toBeInTheDocument();
    expect(screen.getByText(/east \(not read yet; open east to read it\), west \(not signed in\)/)).toBeInTheDocument();
    expect(screen.queryByText(/\b0 VMs/)).not.toBeInTheDocument();
  });

  it('names a cluster that refused the read or could not be read', async () => {
    const s = session([signedIn('east', 3), signedIn('west', undefined, 'this user may not list VMs there'), signedIn('lab', undefined, 'could not be read', 'failed')]);
    serverAnswers(s);
    render(<ClusterOverview session={s} onOpen={vi.fn()} />);
    expect(await screen.findByText(/3 VMs so far, from 1 of 3 clusters/)).toBeInTheDocument();
    expect(screen.getByText(/west \(this user may not list VMs there\), lab \(could not be read\)/)).toBeInTheDocument();
  });

  it('opens a cluster, or its sign-in, from its row', async () => {
    const user = userEvent.setup();
    const onOpen = vi.fn();
    serverAnswers(base(7, 1));
    render(<ClusterOverview session={base(7, 1)} onOpen={onOpen} />);
    const table = screen.getByRole('table', { name: 'Clusters' });
    await user.click(within(table).getByRole('button', { name: 'Open east' }));
    await user.click(within(table).getByRole('button', { name: 'Sign in to west' }));
    expect(onOpen.mock.calls).toEqual([['east'], ['west']]);
  });
});

describe('ClusterOverview asking for the session again', () => {
  const waiting = () => session([signedIn('east', undefined, 'not read yet', 'loading'), signedIn('west', 4)]);
  const read = () => session([signedIn('east', 3), signedIn('west', 4)]);
  const advance = (ms: number) => act(async () => { await vi.advanceTimersByTimeAsync(ms); });

  it('asks again every 5 seconds while a cluster is not read yet, and stops once all are read', async () => {
    vi.useFakeTimers();
    const fetchMock = vi.fn(async () => new Response(JSON.stringify(fetchMock.mock.calls.length < 3 ? waiting() : read()), { status: 200 }));
    vi.stubGlobal('fetch', fetchMock);
    render(<ClusterOverview session={waiting()} onOpen={vi.fn()} />);
    await advance(0);
    expect(fetchMock).toHaveBeenCalledTimes(1);
    await advance(4900);
    expect(fetchMock).toHaveBeenCalledTimes(1);
    await advance(200);
    expect(fetchMock).toHaveBeenCalledTimes(2);
    await advance(5000);
    expect(fetchMock).toHaveBeenCalledTimes(3);
    expect(screen.getByText(/7 VMs, from all 2 clusters/)).toBeInTheDocument();
    await advance(30000);
    expect(fetchMock).toHaveBeenCalledTimes(3);
  });

  it('leaves no timer and no request behind when the page is closed', async () => {
    vi.useFakeTimers();
    const fetchMock = vi.fn(async () => new Response(JSON.stringify(waiting()), { status: 200 }));
    vi.stubGlobal('fetch', fetchMock);
    const { unmount } = render(<ClusterOverview session={waiting()} onOpen={vi.fn()} />);
    await advance(0);
    unmount();
    expect(vi.getTimerCount()).toBe(0);
    await advance(30000);
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it('does not send a second request while the last one has not answered', async () => {
    vi.useFakeTimers();
    let release: (r: Response) => void = () => undefined;
    const fetchMock = vi.fn(() => new Promise<Response>((resolve) => (release = resolve)));
    vi.stubGlobal('fetch', fetchMock);
    render(<ClusterOverview session={waiting()} onOpen={vi.fn()} />);
    await advance(0);
    await advance(20000);
    expect(fetchMock).toHaveBeenCalledTimes(1);
    release(new Response(JSON.stringify(waiting()), { status: 200 }));
    await advance(0);
    await advance(5000);
    expect(fetchMock).toHaveBeenCalledTimes(2);
  });

  it('asks once when it opens, not again when it starts waiting', async () => {
    vi.useFakeTimers();
    const fetchMock = vi.fn(async () => new Response(JSON.stringify(waiting()), { status: 200 }));
    vi.stubGlobal('fetch', fetchMock);
    render(<ClusterOverview session={session([signedIn('east', 3), signedIn('west', 4)])} onOpen={vi.fn()} />);
    await advance(0);
    await advance(100);
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });
});
