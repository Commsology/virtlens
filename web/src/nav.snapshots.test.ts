import { describe, expect, it } from 'vitest';
import { findItem, SECTIONS } from './nav';

describe('the snapshot views', () => {
  it('open the snapshots and orphaned contents tables from the registry', () => {
    expect(findItem('snapshots')).toMatchObject({ id: 'snapshots', label: 'Snapshots', table: true });
    expect(findItem('snapshotContents')).toMatchObject({ id: 'snapshotContents', label: 'Orphaned snapshot contents', table: true });
  });

  it('sit together in Inventory, in front of Storage', () => {
    const labels = SECTIONS.find((s) => s.label === 'Inventory')!.items.map((i) => i.label);
    const at = labels.indexOf('Snapshots');
    expect(labels.slice(at, at + 3)).toEqual(['Snapshots', 'Orphaned snapshot contents', 'Storage']);
  });
});
