import { render, screen, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';
import { IDLE, type Status } from '../test-inventory-server';
import { findItem, SECTIONS } from '../nav';
import Footprint from './Footprint';

const withSnapshotMemory: Status = {
  ...IDLE,
  snapshotMemory: { estimatedBytes: 25 * 1024 * 1024, limitBytes: 512 * 1024 * 1024, snapshots: 1, errorPercent: 25 },
};

const row = (name: string) => within(screen.getByRole('row', { name: new RegExp(`^${name}`) }));

describe('the footprint screen', () => {
  it('opens from the Overview section', () => {
    expect(findItem('footprint')).toMatchObject({ id: 'footprint', label: 'Footprint', footprint: true });
    expect(SECTIONS.find((s) => s.label === 'Overview')!.items.map((i) => i.id)).toContain('footprint');
  });

  it('shows the interval, hit rate, calls per minute, memory and snapshot count', () => {
    render(<Footprint status={withSnapshotMemory} />);
    expect(row('Refresh interval').getByText('60 seconds')).toBeInTheDocument();
    expect(row('Cache hit rate').getByText('91%')).toBeInTheDocument();
    expect(row('API calls per minute').getByText('4')).toBeInTheDocument();
    expect(row('Process memory').getByText('28.6 MiB')).toBeInTheDocument();
    expect(row('Snapshots held').getByText('1')).toBeInTheDocument();
    expect(row('Snapshot memory estimate').getByText('25 MiB')).toBeInTheDocument();
    expect(row('Snapshot memory estimate').getByText(/limit 512 MiB/)).toBeInTheDocument();
  });

  it('shows a known zero as 0', () => {
    render(<Footprint status={{ ...IDLE, footprint: { ...IDLE.footprint, apiCallsPerMinute: 0, snapshots: 0 } }} />);
    expect(row('API calls per minute').getByText('0')).toBeInTheDocument();
    expect(row('Snapshots held').getByText('0')).toBeInTheDocument();
  });

  it('shows a dash and a reason for a hit rate with no reads behind it, never 0%', () => {
    render(<Footprint status={{ ...IDLE, footprint: { ...IDLE.footprint, cacheHits: 0, cacheMisses: 0 } }} />);
    const r = row('Cache hit rate');
    expect(r.getByText('–')).toBeInTheDocument();
    expect(r.getByText(/No read has been made yet/)).toBeInTheDocument();
    expect(screen.queryByText('0%')).not.toBeInTheDocument();
  });

  it('shows a dash and the server reason when the snapshot memory cannot be sized', () => {
    const status: Status = { ...IDLE, snapshotMemory: { estimatedBytes: null, limitBytes: null, snapshots: 1, errorPercent: 25, reason: 'A snapshot held could not be sized.' } };
    render(<Footprint status={status} />);
    const r = row('Snapshot memory estimate');
    expect(r.getByText('–')).toBeInTheDocument();
    expect(r.getByText('A snapshot held could not be sized.')).toBeInTheDocument();
  });

  it('shows a dash and a reason for the estimate when the server sent none', () => {
    render(<Footprint status={IDLE} />);
    const r = row('Snapshot memory estimate');
    expect(r.getByText('–')).toBeInTheDocument();
    expect(r.getByText(/did not report/)).toBeInTheDocument();
  });

  it('shows a dash with a reason on every row when there is no status', () => {
    render(<Footprint status={null} />);
    for (const name of ['Refresh interval', 'Cache hit rate', 'API calls per minute', 'Process memory', 'Snapshots held', 'Snapshot memory estimate']) {
      expect(row(name).getByText('–')).toBeInTheDocument();
      expect(row(name).getByText(/did not say|not been read/)).toBeInTheDocument();
    }
  });
});
