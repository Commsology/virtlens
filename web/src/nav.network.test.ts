import { describe, expect, it } from 'vitest';
import { findItem, SECTIONS } from './nav';

describe('the network views', () => {
  it('open the interfaces, networks and node network policies tables from the registry', () => {
    expect(findItem('nics')).toMatchObject({ id: 'nics', label: 'Network interfaces', table: true });
    expect(findItem('networks')).toMatchObject({ id: 'networks', label: 'Networks', table: true });
    expect(findItem('nodeNetwork')).toMatchObject({ id: 'nodeNetwork', label: 'Node network policies', table: true });
  });

  it('take the place of the one Network entry, after Disks', () => {
    const labels = SECTIONS.find((s) => s.label === 'Inventory')!.items.map((i) => i.label);
    expect(labels).not.toContain('Network');
    const at = labels.indexOf('Network interfaces');
    expect(labels.slice(at - 1, at + 4)).toEqual(['Disks', 'Network interfaces', 'Networks', 'Node network policies', 'CPU']);
  });
});
