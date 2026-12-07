import { render, screen, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Dashboard } from '../api/dashboard';
import Summary from './Summary';

const nodePoints = Array.from({ length: 14 }, (_, i) => ({ label: `node-${i + 1}`, value: 20 - i, href: `/vms?filter=node:eq:node-${i + 1}` }));

let data: Dashboard;
beforeEach(() => {
  data = {
    notices: [],
    cards: [
      { id: 'totalVMs', label: 'Total VMs', value: 50, href: '/vms' },
      { id: 'runningVMs', label: 'Running', value: 36 },
      { id: 'stoppedVMs', label: 'Stopped', value: 0 },
      { id: 'vcpusAllocated', label: 'vCPUs allocated', value: 167 },
      { id: 'nodesReady', label: 'Nodes ready', value: 5, total: 6 },
      { id: 'oldSnapshots', label: 'Old snapshots', value: null, reason: 'No snapshot has a known age.' },
      { id: 'findings', label: 'Findings', value: null, reason: 'Health checks are not available yet.' },
    ],
    charts: [
      { id: 'vmsPerNode', title: 'VMs per node', state: 'ok', points: nodePoints },
      { id: 'pvcsPerClass', title: 'PVCs per storage class', state: 'ok', points: [{ label: 'ocs-storagecluster-ceph-rbd', value: 12 }, { label: 'No storage class', value: 2 }] },
      { id: 'pvcStatus', title: 'PVC status', state: 'ok', points: [{ label: 'Bound', value: 13 }, { label: 'Pending', value: 1 }] },
      { id: 'findingsBySeverity', title: 'Findings by severity', state: 'unknown', reason: 'Health checks are not available yet.', points: [] },
    ],
  };
  vi.stubGlobal('fetch', vi.fn(async () => new Response(JSON.stringify(data), { headers: { 'Content-Type': 'application/json' } })));
  window.print = vi.fn();
});
afterEach(() => vi.unstubAllGlobals());

describe('the printable summary', () => {
  it('names the cluster, the time of the data and every total, with a known zero as 0 and an unknown one as not known', async () => {
    render(<Summary version={0} clusterName="example-cluster" takenAt="2026-11-19T08:00:00Z" />);
    expect(await screen.findByRole('heading', { name: 'Estate summary' })).toBeInTheDocument();
    expect(screen.getByText('example-cluster')).toBeInTheDocument();
    const totals = screen.getByRole('region', { name: 'Totals' });
    expect(within(totals).getByText('Total VMs').nextSibling).toHaveTextContent('50');
    expect(within(totals).getByText('Stopped').nextSibling).toHaveTextContent('0');
    expect(within(totals).getByText('Nodes ready').nextSibling).toHaveTextContent('5 of 6');
    expect(within(totals).getByText('Old snapshots').nextSibling).toHaveTextContent('Not known');
  });

  it('names the cluster by its name, and shows the address only as secondary text beside it', async () => {
    render(<Summary version={0} clusterName="lab-x7k2p" clusterAddress="172.26.0.1:443" />);
    await screen.findByRole('heading', { name: 'Estate summary' });
    expect(screen.getByText('lab-x7k2p').tagName).toBe('STRONG');
    expect(screen.getByText(/172\.26\.0\.1:443/)).toBeInTheDocument();
    expect(screen.getByText(/172\.26\.0\.1:443/).tagName).not.toBe('STRONG');
  });

  it('says the name is not known, with the address beside it, when no name is known', async () => {
    render(<Summary version={0} clusterName="Cluster name not known" clusterAddress="172.26.0.1:443" />);
    await screen.findByRole('heading', { name: 'Estate summary' });
    expect(screen.getByText('Cluster name not known')).toBeInTheDocument();
    expect(screen.getByText(/172\.26\.0\.1:443/)).toBeInTheDocument();
  });

  it('leaves findings out with a note when the health checks do not exist yet', async () => {
    render(<Summary version={0} clusterName="c" />);
    const findings = await screen.findByRole('region', { name: 'Findings' });
    expect(findings).toHaveTextContent('No findings are shown. Health checks are not available yet.');
    expect(within(findings).queryByRole('table')).toBeNull();
  });

  it('lists findings by severity once the health checks exist', async () => {
    data.cards = data.cards.map((c) => (c.id === 'findings' ? { ...c, value: 3, reason: undefined } : c));
    data.charts = data.charts.map((c) =>
      c.id === 'findingsBySeverity' ? { ...c, state: 'ok', reason: undefined, points: [{ label: 'Error', value: 1 }, { label: 'Warning', value: 2 }] } : c,
    );
    render(<Summary version={0} clusterName="c" />);
    const findings = await screen.findByRole('region', { name: 'Findings' });
    expect(within(findings).getByRole('row', { name: /Warning\s*2/ })).toBeInTheDocument();
  });

  it('shows the busiest nodes only, and says how many more there are, so it stays on one page', async () => {
    render(<Summary version={0} clusterName="c" />);
    const nodes = await screen.findByRole('region', { name: 'Nodes' });
    expect(within(nodes).getAllByRole('row')).toHaveLength(1 + 8);
    expect(within(nodes).getByText('node-1')).toBeInTheDocument();
    expect(within(nodes).queryByText('node-9')).toBeNull();
    expect(nodes).toHaveTextContent('6 more nodes are not listed.');
  });

  it('lists storage classes and the PVC states', async () => {
    render(<Summary version={0} clusterName="c" />);
    const storage = await screen.findByRole('region', { name: 'Storage' });
    expect(within(storage).getByRole('row', { name: /ocs-storagecluster-ceph-rbd\s*12/ })).toBeInTheDocument();
    expect(within(storage).getByRole('row', { name: /Pending\s*1/ })).toBeInTheDocument();
  });

  it('gives each storage table its own heading, so the two tables are not one', async () => {
    render(<Summary version={0} clusterName="c" />);
    const storage = await screen.findByRole('region', { name: 'Storage' });
    const headings = within(storage).getAllByRole('heading', { level: 3 });
    expect(headings.map((h) => h.textContent)).toEqual(['PVCs per storage class', 'PVC status']);
    for (const h of headings) {
      expect(within(h.nextElementSibling as HTMLElement).getByRole('table', { name: h.textContent! })).toBeInTheDocument();
    }
  });

  it('never opens the print dialog itself', async () => {
    render(<Summary version={0} clusterName="c" />);
    await screen.findByRole('heading', { name: 'Estate summary' });
    expect(window.print).not.toHaveBeenCalled();
    expect(screen.getByText(/browser's Print/)).toBeInTheDocument();
  });
});
