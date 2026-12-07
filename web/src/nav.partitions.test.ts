import { describe, expect, it } from 'vitest';
import { findItem, SECTIONS } from './nav';

describe('the Guest file systems view', () => {
  it('opens the partitions table from the registry', () => {
    expect(findItem('partitions')).toMatchObject({ id: 'partitions', label: 'Guest file systems', table: true });
  });

  it('follows Passed-through devices in the inventory', () => {
    const labels = SECTIONS.find((s) => s.label === 'Inventory')!.items.map((i) => i.label);
    const at = labels.indexOf('Passed-through devices');
    expect(labels.slice(at, at + 3)).toEqual(['Passed-through devices', 'Guest file systems', 'Snapshots']);
  });
});
