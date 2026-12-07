import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Report } from '../api/reports';
import { fakeReports } from '../test-reports';
import ReportPage from './ReportPage';

vi.mock('../components/InventoryTable', () => ({ default: () => <div data-testid="report-table" /> }));

beforeEach(() => window.history.replaceState(null, '', '/'));
afterEach(() => vi.unstubAllGlobals());

const LONG = 'No VM could be checked for a recent backup: OADP is installed (a DataProtectionApplication exists) but the cluster does not serve backups.velero.io, so its backups cannot be read.';
const NOTE = 'A backup that selects a VM may not hold its disks: Velero and its KubeVirt plug-in decide, volume by volume, which disks are copied, and VirtLens does not read that.';

const base = (over: Partial<Report>): Report => ({ id: 'capacity', title: 'Capacity headroom', notes: [], thresholds: [], summary: { cards: [], lists: [] }, ...over });

describe('a report page opens with a short introduction', () => {
  it('shows at most two sentences, and the others only after Show details', async () => {
    const sentences = ['One short.', 'Two short.', 'Three short.', 'Four short.'];
    fakeReports({ capacity: () => base({ sentences }) });
    render(<ReportPage id="capacity" version={0} />);
    const words = await screen.findByRole('region', { name: 'In plain words' });
    const shown = () => within(words).getAllByText(/short\./).filter((p) => p.closest('[hidden]') === null);
    expect(shown().map((p) => p.textContent)).toEqual(['One short.', 'Two short.']);
    await userEvent.click(within(words).getByRole('button', { name: 'Show details' }));
    expect(shown().map((p) => p.textContent)).toEqual(['One short.', 'Two short.', 'One short.', 'Two short.', 'Three short.', 'Four short.']);
  });

  it('keeps a long sentence whole in the details and puts the full text on the clamped one as hover text', async () => {
    fakeReports({ backups: () => base({ id: 'backups', sentences: [LONG] }) });
    render(<ReportPage id="backups" version={0} />);
    const words = await screen.findByRole('region', { name: 'In plain words' });
    const intro = words.querySelector('p.vl-intro-sentence');
    expect(intro).toHaveAttribute('title', LONG);
    expect(within(words).getByRole('button', { name: 'Show details' })).toBeInTheDocument();
  });

  it('has no Show details button when the sentences are two or fewer and short', async () => {
    fakeReports({ capacity: () => base({ sentences: ['One short.', 'Two short.'] }) });
    render(<ReportPage id="capacity" version={0} />);
    const words = await screen.findByRole('region', { name: 'In plain words' });
    expect(within(words).queryByRole('button', { name: 'Show details' })).toBeNull();
  });
});

describe('a tile keeps figure, label and reason in that order and never loses the reason', () => {
  const card = (reason: string, note?: string) =>
    base({ id: 'backups', summary: { cards: [{ id: 'both', label: 'VMs with a snapshot and a backup', value: null, reason, note }], lists: [] } });

  it('gives a long reason a button that shows it whole, and keeps it readable in the tile', async () => {
    fakeReports({ backups: () => card(LONG, NOTE) });
    render(<ReportPage id="backups" version={0} />);
    const tile = await screen.findByTestId('card-both');
    expect(within(tile).getByRole('button', { name: 'Show the full text' })).toBeInTheDocument();
    expect(screen.getByTestId('card-both-reason')).toHaveTextContent(LONG);
    const order = [...tile.querySelectorAll('.vl-card-label, .vl-card-value, .vl-card-note')].map((e) => e.className.split(' ')[0]);
    expect(order[0]).toBe('vl-card-label');
    expect(order[1]).toBe('vl-card-value');
  });

  it('gives a short reason no button', async () => {
    fakeReports({ backups: () => card('Not read.') });
    render(<ReportPage id="backups" version={0} />);
    const tile = await screen.findByTestId('card-both');
    expect(within(tile).queryByRole('button')).toBeNull();
  });
});
