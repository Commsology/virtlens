import { afterEach, describe, expect, it, vi } from 'vitest';
import { setCluster } from './cluster';
import { downloadCsv, downloadWorkbook, missingText } from './export';

afterEach(() => {
  vi.unstubAllGlobals();
  setCluster('');
});

const csv = (headers: Record<string, string>) =>
  vi.fn(async () => new Response('VM\nweb-01\n', { headers: { 'Content-Type': 'text/csv', 'Content-Disposition': 'attachment; filename="vms-all-clusters.csv"', ...headers } }));

describe('an export that leaves clusters out says so', () => {
  it('turns the header into words a person can read', () => {
    expect(missingText('west:not_signed_in,lab:slow,old:unreachable')).toEqual([
      'west (not signed in)',
      'lab (did not answer in time)',
      'old (could not be read)',
    ]);
    expect(missingText(null)).toEqual([]);
  });

  it('tells the caller which clusters are not in the CSV it saved, and names the cluster it asked for', async () => {
    URL.createObjectURL = vi.fn(() => 'blob:x');
    URL.revokeObjectURL = vi.fn();
    const fetchMock = csv({ 'X-Clusters-Missing': 'west:not_signed_in' });
    vi.stubGlobal('fetch', fetchMock);
    setCluster('all');
    const left = await downloadCsv('/api/v1/tables/vms.csv?page=1', 'vms.csv');
    expect(left).toEqual(['west (not signed in)']);
    expect(fetchMock.mock.calls[0]).toEqual(['/api/v1/tables/vms.csv?page=1&cluster=all', expect.anything()]);
  });

  it('says nothing is left out when the header is absent', async () => {
    URL.createObjectURL = vi.fn(() => 'blob:x');
    URL.revokeObjectURL = vi.fn();
    vi.stubGlobal('fetch', csv({}));
    expect(await downloadCsv('/api/v1/tables/vms.csv', 'vms.csv')).toEqual([]);
  });

  it('does the same for the workbook', async () => {
    URL.createObjectURL = vi.fn(() => 'blob:x');
    URL.revokeObjectURL = vi.fn();
    vi.stubGlobal('fetch', vi.fn(async () => new Response('x', { headers: { 'Content-Type': 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet', 'X-Clusters-Missing': 'lab:unreachable' } })));
    expect(await downloadWorkbook()).toEqual(['lab (could not be read)']);
  });
});
