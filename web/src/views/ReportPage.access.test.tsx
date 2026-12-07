import { render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Report } from '../api/reports';
import { fakeReports } from '../test-reports';
import ReportPage from './ReportPage';

vi.mock('../components/InventoryTable', () => ({ default: ({ tableId }: { tableId: string }) => <div data-testid="report-table">{tableId}</div> }));

beforeEach(() => window.history.replaceState(null, '', '/'));
afterEach(() => vi.unstubAllGlobals());

const NOTE =
  'This is what the role bindings VirtLens could read allow. It does not look at admission, impersonation, SecurityContextConstraints, authorizer webhooks or the members of a group.';

const ACCESS: Report = {
  id: 'access',
  title: 'Who can do what',
  notes: [NOTE],
  thresholds: [],
  sentences: ['5 subjects hold rights over VMs through 6 bindings.'],
  summary: {
    cards: [
      { id: 'subjects', label: 'Subjects with rights over VMs', value: 5 },
      { id: 'delete', label: 'Subjects who can delete VMs', value: null, reason: 'The roles could not be read: your rights do not allow listing clusterroles.' },
    ],
    lists: [],
  },
};

describe('the who-can-do-what report page', () => {
  it('says what the answer rests on and what it does not look at', async () => {
    fakeReports({ access: () => ACCESS });
    render(<ReportPage id="access" version={0} />);
    expect(await screen.findByText(/role bindings VirtLens could read/)).toBeInTheDocument();
    expect(screen.getByText(/members of a group/)).toBeInTheDocument();
    expect(screen.getAllByTestId('report-table').map((t) => t.textContent)).toEqual(['access']);
  });

  it('shows a count that is not known as not known with its reason, never 0', async () => {
    fakeReports({ access: () => ACCESS });
    render(<ReportPage id="access" version={0} />);
    await screen.findByRole('region', { name: 'In plain words' });
    expect(screen.getByTestId('card-delete-value')).toHaveTextContent('–');
    expect(screen.getByTestId('card-delete-reason')).toHaveTextContent('clusterroles');
    expect(screen.getByTestId('card-subjects-value')).toHaveTextContent('5');
  });
});
