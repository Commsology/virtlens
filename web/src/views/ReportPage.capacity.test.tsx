import { render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Report } from '../api/reports';
import { fakeReports } from '../test-reports';
import ReportPage from './ReportPage';

vi.mock('../components/InventoryTable', () => ({ default: ({ tableId }: { tableId: string }) => <div data-testid="report-table">{tableId}</div> }));

beforeEach(() => window.history.replaceState(null, '', '/'));
afterEach(() => vi.unstubAllGlobals());

const CAPACITY: Report = {
  id: 'capacity',
  title: 'Capacity headroom',
  notes: [],
  thresholds: [{ key: 'cpuRatio', label: 'vCPUs counted per allocatable core', value: '1', unit: 'vCPUs', flag: '--capacity-cpu-ratio' }],
  thresholdsNote: 'The room is arithmetic on cores and memory only.',
  sentences: ['Small VMs (2 vCPUs, 4 GiB): room for 21 more, 5 if cap-b failed.', 'Large VMs (8 vCPUs, 32 GiB): room is not known. cap-x: its allocatable is not known.'],
  summary: {
    cards: [
      { id: 'fit-small', label: 'Small VMs (2 vCPUs, 4 GiB) that fit', value: 21 },
      { id: 'fit-large', label: 'Large VMs (8 vCPUs, 32 GiB) that fit', value: null, reason: 'Not known for every node: cap-x: its allocatable is not known.' },
      { id: 'fit-medium-n1', label: 'Medium VMs that fit, largest node failed', value: 0 },
    ],
    lists: [],
  },
};

const DRAIN: Report = {
  id: 'drain',
  title: 'Node drain readiness',
  notes: [],
  thresholds: [],
  sentences: ['3 of 4 nodes are ready to drain.', 'cap-b is blocked by team/b-blocked: Eviction strategy LiveMigrate, but it cannot be live-migrated.'],
  related: [{ id: 'drainVMs', title: 'What a drain does to each VM' }],
  summary: { cards: [{ id: 'blocked', label: 'Nodes a VM would block', value: 1 }], lists: [] },
};

describe('the capacity and drain report pages', () => {
  it('shows the plain-English summary, and an unknown figure as not known with its reason, never 0', async () => {
    fakeReports({ capacity: () => CAPACITY });
    render(<ReportPage id="capacity" version={0} />);
    const summary = await screen.findByRole('region', { name: 'In plain words' });
    expect(summary).toHaveTextContent('room for 21 more, 5 if cap-b failed');
    expect(summary).toHaveTextContent('room is not known');
    expect(screen.getByTestId('card-fit-large-value')).toHaveTextContent('–');
    expect(screen.getByTestId('card-fit-large')).toHaveTextContent('Not known. Not known for every node: cap-x');
    expect(screen.getByTestId('card-fit-medium-n1-value')).toHaveTextContent('0');
    expect(screen.queryByTestId('card-fit-medium-n1-reason')).toBeNull();
  });

  it("shows the capacity report's own limits with the flag that sets each", async () => {
    fakeReports({ capacity: () => CAPACITY });
    render(<ReportPage id="capacity" version={0} />);
    expect(await screen.findByRole('region', { name: "VirtLens's own thresholds" })).toHaveTextContent('--capacity-cpu-ratio');
  });

  it('links to the per-VM table of a drain, which is its own page, and shows one table only', async () => {
    fakeReports({ drain: () => DRAIN });
    render(<ReportPage id="drain" version={0} />);
    await screen.findByRole('region', { name: 'In plain words' });
    expect(screen.getAllByTestId('report-table').map((t) => t.textContent)).toEqual(['drain']);
    expect(screen.getByRole('link', { name: 'What a drain does to each VM' })).toHaveAttribute('href', '/drainVMs');
    expect(screen.getByText(/cap-b is blocked by team\/b-blocked/)).toBeInTheDocument();
  });

  it('shows no summary region for a report that has no sentences', async () => {
    fakeReports();
    render(<ReportPage id="licence" version={0} />);
    await screen.findByTestId('report-table');
    expect(screen.queryByRole('region', { name: 'In plain words' })).toBeNull();
    expect(screen.getAllByTestId('report-table')).toHaveLength(1);
  });
});
