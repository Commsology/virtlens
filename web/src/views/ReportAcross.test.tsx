import { render, screen, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { ReportAcross as Result } from '../api/client';
import { setCluster } from '../api/cluster';
import ReportAcross from './ReportAcross';

vi.mock('../components/InventoryTable', () => ({ default: ({ tableId }: { tableId: string }) => <div data-testid="registry-table">{tableId}</div> }));

const report = (vms: number | null, bytes: number | null) => ({
  id: 'capacity',
  title: 'Capacity headroom',
  notes: [],
  thresholds: [],
  summary: {
    cards: [
      { id: 'vms', label: 'VMs', value: vms, ...(vms === null ? { reason: 'No VM list was readable.' } : {}) },
      { id: 'memory', label: 'Memory allocated', value: bytes, unit: 'bytes' },
    ],
    lists: [],
  },
});

const BOTH: Result = {
  id: 'capacity',
  title: 'Capacity headroom',
  clusters: [
    { name: 'east', state: 'ok', report: report(12, 2 * 1024 ** 3) },
    { name: 'west', state: 'ok', report: report(null, null) },
  ],
  answered: 2,
  clustersTotal: 2,
  notAnswered: 0,
  covers: 'Covers 2 of 2 clusters.',
};

const ONE_LEFT: Result = {
  ...BOTH,
  clusters: [BOTH.clusters[0], { name: 'west', state: 'slow', message: 'This cluster did not answer in time (20s), so it is not in this view.', report: null }],
  answered: 1,
  notAnswered: 1,
  covers: 'Covers 1 of 2 clusters. Not covered: west (did not answer).',
};

let calls: string[];
function serve(body: Result) {
  calls = [];
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: Request) => {
      calls.push(input.url);
      return new Response(JSON.stringify(body), { status: 200, headers: { 'Content-Type': 'application/json' } });
    }),
  );
}

beforeEach(() => setCluster('all'));
afterEach(() => {
  setCluster('');
  vi.unstubAllGlobals();
});

describe('a report of several clusters side by side', () => {
  it('has a row for each figure and a column for each cluster, and no total', async () => {
    serve(BOTH);
    render(<ReportAcross id="capacity" />);
    const table = await screen.findByRole('table', { name: 'Capacity headroom by cluster' });
    expect(within(table).getAllByRole('columnheader').map((h) => h.textContent)).toEqual(['Figure', 'east', 'west']);
    expect(within(screen.getByTestId('across-vms')).getAllByRole('cell').map((c) => c.textContent)).toEqual(['VMs', '12', '–']);
    expect(within(screen.getByTestId('across-memory')).getAllByRole('cell').map((c) => c.textContent)).toEqual(['Memory allocated', '2 GiB', '–']);
    expect(within(table).queryByText(/total/i)).not.toBeInTheDocument();
  });

  it('shows a figure a cluster could not work out as not known, with its reason, never 0', async () => {
    serve(BOTH);
    render(<ReportAcross id="capacity" />);
    const cell = within(await screen.findByTestId('across-vms')).getAllByRole('cell')[2];
    expect(cell).toHaveTextContent('–');
    expect(cell).toHaveAttribute('title', 'No VM list was readable.');
  });

  it('shows a cluster that did not answer as its state and reason, and says how many are left out', async () => {
    serve(ONE_LEFT);
    render(<ReportAcross id="capacity" />);
    expect(await screen.findByText('1 of 2 clusters are not in this view')).toBeInTheDocument();
    expect(screen.getByText(/Not covered: west \(did not answer\)/)).toBeInTheDocument();
    expect(within(screen.getByTestId('report-states')).getByText('Did not answer')).toBeInTheDocument();
    expect(within(screen.getByTestId('across-vms')).getAllByRole('cell').map((c) => c.textContent)).toEqual(['VMs', '12', '–']);
  });

  it('asks the side-by-side route for this report and shows its rows from the registry', async () => {
    serve(BOTH);
    render(<ReportAcross id="capacity" />);
    expect(await screen.findByTestId('registry-table')).toHaveTextContent('capacity');
    const url = new URL(calls[0]);
    expect(url.pathname).toBe('/api/v1/clusters/reports/capacity');
    expect(url.searchParams.has('cluster')).toBe(false);
  });
});
