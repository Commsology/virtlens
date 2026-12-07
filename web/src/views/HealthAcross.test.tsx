import { render, screen, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { HealthAcross as Result, HealthResult } from '../api/client';
import { setCluster } from '../api/cluster';
import HealthAcross from './HealthAcross';

// The findings table is the registry's, tested on its own; here it is a marker with the id it was asked for.
vi.mock('../components/InventoryTable', () => ({ default: ({ tableId }: { tableId: string }) => <div data-testid="registry-table">{tableId}</div> }));

const health = (error: number, warning: number, notices: string[] = []): HealthResult => ({
  counts: { error, warning, info: 0 },
  total: error + warning,
  findings: [],
  notices,
  kinds: [],
  namespaces: [],
});

const ALL_ANSWERED: Result = {
  clusters: [
    { name: 'east', state: 'ok', health: health(2, 1, ['VM008 (CPU ready) was not checked: no metrics were read.', 'PL003 (firing alerts) could not tell: no metrics were read.']) },
    { name: 'west', state: 'ok', health: health(0, 4) },
  ],
  answered: 2,
  clustersTotal: 2,
  notAnswered: 0,
  counts: { error: 2, warning: 5, info: 0 },
  findings: 7,
  noticeCount: 2,
  covers: 'Covers 2 of 2 clusters.',
};

const ONE_LEFT: Result = {
  clusters: [
    { name: 'east', state: 'ok', health: health(2, 1) },
    { name: 'west', state: 'slow', message: 'This cluster did not answer in time (20s), so it is not in this view.', health: null },
    { name: 'lab', state: 'not_signed_in', message: 'You are not signed in to this cluster.', health: null },
  ],
  answered: 1,
  clustersTotal: 3,
  notAnswered: 2,
  counts: { error: 2, warning: 1, info: 0 },
  findings: 3,
  noticeCount: 0,
  covers: 'Covers 1 of 3 clusters. Not covered: west (did not answer), lab (not signed in).',
};

const NONE: Result = { ...ONE_LEFT, clusters: ONE_LEFT.clusters.map((c) => ({ ...c, state: 'unreachable', health: null })), answered: 0, notAnswered: 3, counts: null, findings: null, noticeCount: null, covers: 'Covers 0 of 3 clusters.' };

let calls: string[];
function serve(body: Result | Response) {
  calls = [];
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: Request) => {
      calls.push(input.url);
      return body instanceof Response ? body : new Response(JSON.stringify(body), { status: 200, headers: { 'Content-Type': 'application/json' } });
    }),
  );
}

beforeEach(() => setCluster('all'));
afterEach(() => {
  setCluster('');
  vi.unstubAllGlobals();
});

describe('the health of several clusters side by side', () => {
  it('gives each cluster its own line and a sum that says which clusters it covers', async () => {
    serve(ALL_ANSWERED);
    render(<HealthAcross />);
    const east = await screen.findByTestId('health-east');
    expect(within(east).getAllByRole('cell').map((c) => c.textContent)).toEqual(['east', 'Read', '2', '1', '0', '3', '2']);
    expect(within(screen.getByTestId('health-west')).getAllByRole('cell').map((c) => c.textContent)).toEqual(['west', 'Read', '0', '4', '0', '4', '0']);
    const sum = within(screen.getByTestId('health-sum')).getAllByRole('cell').map((c) => c.textContent);
    expect(sum).toEqual(['The 2 clusters that answered', '2 of 2', '2', '5', '0', '7', '2']);
    expect(screen.getByText('Covers 2 of 2 clusters.')).toBeInTheDocument();
  });

  it('asks the side-by-side route and names no cluster on it', async () => {
    serve(ALL_ANSWERED);
    render(<HealthAcross />);
    await screen.findByTestId('health-east');
    const url = new URL(calls[0]);
    expect(url.pathname).toBe('/api/v1/clusters/health');
    expect(url.searchParams.has('cluster')).toBe(false);
  });

  it('shows a cluster that did not answer as its state and reason, with no count, and says how many are not covered', async () => {
    serve(ONE_LEFT);
    render(<HealthAcross />);
    const west = await screen.findByTestId('health-west');
    expect(within(west).getAllByRole('cell').map((c) => c.textContent)).toEqual(['west', 'Did not answerThis cluster did not answer in time (20s), so it is not in this view.', '–', '–', '–', '–', '–']);
    expect(within(screen.getByTestId('health-lab')).getByText('Not signed in')).toBeInTheDocument();
    expect(screen.getByText('2 of 3 clusters are not in this view')).toBeInTheDocument();
    expect(screen.getByText(/Not covered: west \(did not answer\), lab \(not signed in\)/)).toBeInTheDocument();
    expect(within(screen.getByTestId('health-sum')).getAllByRole('cell').map((c) => c.textContent)).toEqual(['The 1 cluster that answered', '1 of 3', '2', '1', '0', '3', '0']);
  });

  it('shows no sum at all, not zeros, when no cluster answered', async () => {
    serve(NONE);
    render(<HealthAcross />);
    const sum = await screen.findByTestId('health-sum');
    expect(within(sum).getAllByRole('cell').map((c) => c.textContent)).toEqual(['The 0 clusters that answered', '0 of 3', '–', '–', '–', '–', '–']);
  });

  it('says for each cluster what its checks could not tell, from the text the server sent, and what the sum rests on', async () => {
    serve(ALL_ANSWERED);
    render(<HealthAcross />);
    const notice = await screen.findByTestId('health-notices');
    expect(within(notice).getByText('east: VM008 (CPU ready) was not checked: no metrics were read.')).toBeInTheDocument();
    expect(within(notice).getByText('east: PL003 (firing alerts) could not tell: no metrics were read.')).toBeInTheDocument();
    expect(within(notice).queryByText(/^west:/)).not.toBeInTheDocument();
    expect(screen.getByText('7 findings from the checks that could run; 2 things the checks could not tell on these clusters.')).toBeInTheDocument();
  });

  it('shows no such line when no cluster answered', async () => {
    serve(NONE);
    render(<HealthAcross />);
    await screen.findByTestId('health-sum');
    expect(screen.queryByText(/from the checks that could run/)).not.toBeInTheDocument();
  });

  it('lists the findings from the registry table for all clusters, so the export follows the registry', async () => {
    serve(ALL_ANSWERED);
    render(<HealthAcross />);
    expect(await screen.findByTestId('registry-table')).toHaveTextContent('findings');
  });

  it('says so when it cannot read', async () => {
    serve(new Response('{}', { status: 502 }));
    render(<HealthAcross />);
    expect(await screen.findByText('Could not read the findings')).toBeInTheDocument();
  });
});
