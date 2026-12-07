import { render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Report } from '../api/reports';
import { fakeReports } from '../test-reports';
import ReportPage from './ReportPage';

vi.mock('../components/InventoryTable', () => ({ default: ({ tableId }: { tableId: string }) => <div data-testid="report-table">{tableId}</div> }));

beforeEach(() => window.history.replaceState(null, '', '/'));
afterEach(() => vi.unstubAllGlobals());

const NOTE =
  'VirtLens reads NetworkPolicy and MultiNetworkPolicy objects and whether MultiNetworkPolicy is switched on. It does not read AdminNetworkPolicy, BaselineAdminNetworkPolicy, EgressFirewall, firewalls or security groups outside the cluster.';

const NETPOLICIES: Report = {
  id: 'netPolicies',
  title: 'Network policy coverage',
  notes: [NOTE],
  thresholds: [],
  sentences: [
    '2 of 6 VM interfaces have no policy VirtLens can see. That does not mean they are unrestricted.',
    '3 interfaces on a secondary network can be policed only by a MultiNetworkPolicy, and only where it is switched on. A NetworkPolicy does not police a secondary network.',
  ],
  summary: {
    cards: [
      { id: 'vms', label: 'VMs', value: 5 },
      { id: 'interfaces', label: 'VM interfaces', value: 6 },
      { id: 'selected', label: 'Interfaces a policy selects', value: null, reason: 'NetworkPolicy objects were not captured in this bundle, so they are not known.' },
      { id: 'none', label: 'Interfaces with no policy VirtLens can see', value: 2 },
    ],
    lists: [],
  },
};

describe('the network policy coverage report page', () => {
  it('says what VirtLens reads and does not read, that a NetworkPolicy does not police a secondary network, and never calls an interface unprotected', async () => {
    fakeReports({ netPolicies: () => NETPOLICIES });
    render(<ReportPage id="netPolicies" version={0} />);
    const words = await screen.findByRole('region', { name: 'In plain words' });
    expect(words).toHaveTextContent('no policy VirtLens can see');
    expect(words).toHaveTextContent('A NetworkPolicy does not police a secondary network');
    expect(await screen.findByText(/It does not read AdminNetworkPolicy, BaselineAdminNetworkPolicy, EgressFirewall/)).toBeInTheDocument();
    expect(screen.queryByText(/unprotected|not protected|\bopen\b/i)).toBeNull();
  });

  it('shows a count that is not known as not known with its reason, never 0, and reads the netPolicies table', async () => {
    fakeReports({ netPolicies: () => NETPOLICIES });
    render(<ReportPage id="netPolicies" version={0} />);
    await screen.findByRole('region', { name: 'In plain words' });
    expect(screen.getByTestId('card-selected-value')).toHaveTextContent('–');
    expect(screen.getByTestId('card-selected-reason')).toHaveTextContent('not captured in this bundle');
    expect(screen.getByTestId('card-none-value')).toHaveTextContent('2');
    expect(screen.getAllByTestId('report-table').map((t) => t.textContent)).toEqual(['netPolicies']);
  });
});
