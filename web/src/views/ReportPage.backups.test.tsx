import { render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Report } from '../api/reports';
import { fakeReports } from '../test-reports';
import ReportPage from './ReportPage';

vi.mock('../components/InventoryTable', () => ({ default: ({ tableId }: { tableId: string }) => <div data-testid="report-table">{tableId}</div> }));

beforeEach(() => window.history.replaceState(null, '', '/'));
afterEach(() => vi.unstubAllGlobals());

const NOTE =
  'OADP is not installed on this cluster (the cluster does not serve backups.velero.io), so this report uses KubeVirt snapshots only. VirtLens reads KubeVirt snapshots and OADP/Velero backups. It does not read Veeam, Cohesity, Kasten, IBM Cloud Backup and Recovery or Regional DR.';

const BACKUPS: Report = {
  id: 'backups',
  title: 'Backup coverage',
  notes: [NOTE],
  thresholds: [],
  sentences: ['4 of 6 VMs have no recent backup VirtLens can see (none in the last 48 hours).'],
  summary: {
    cards: [
      { id: 'vms', label: 'VMs', value: 6 },
      { id: 'none', label: 'VMs with no recent backup VirtLens can see', value: 4 },
      { id: 'notknown', label: 'VMs whose coverage is not known', value: null, reason: 'The backups are kept in the namespace OADP runs in, which is outside your namespaces.' },
    ],
    lists: [],
  },
};

describe('the backup coverage report page', () => {
  it('says what VirtLens reads and does not read, and uses the honest wording for a VM it found nothing for', async () => {
    fakeReports({ backups: () => BACKUPS });
    render(<ReportPage id="backups" version={0} />);
    const words = await screen.findByRole('region', { name: 'In plain words' });
    expect(words).toHaveTextContent('no recent backup VirtLens can see');
    expect(await screen.findByText(/It does not read Veeam, Cohesity/)).toBeInTheDocument();
    expect(screen.queryByText(/not backed up/i)).toBeNull();
  });

  it('shows a count that is not known as not known with its reason, never 0', async () => {
    fakeReports({ backups: () => BACKUPS });
    render(<ReportPage id="backups" version={0} />);
    await screen.findByRole('region', { name: 'In plain words' });
    expect(screen.getByTestId('card-notknown-value')).toHaveTextContent('–');
    expect(screen.getByTestId('card-notknown-reason')).toHaveTextContent('outside your namespaces');
    expect(screen.getByTestId('card-none-value')).toHaveTextContent('4');
    expect(screen.getAllByTestId('report-table').map((t) => t.textContent)).toEqual(['backups']);
  });
});
