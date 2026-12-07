import { describe, expect, it } from 'vitest';
import { findItem, SECTIONS } from './nav';

describe('the node interface, CD-ROM and device views', () => {
  it('open the nodeNics, cdroms and devices tables from the registry', () => {
    expect(findItem('nodeNics')).toMatchObject({ id: 'nodeNics', label: 'Node interfaces', table: true });
    expect(findItem('cdroms')).toMatchObject({ id: 'cdroms', label: 'CD-ROMs', table: true });
    expect(findItem('devices')).toMatchObject({ id: 'devices', label: 'Passed-through devices', table: true });
  });

  it('follow Memory in the inventory', () => {
    const labels = SECTIONS.find((s) => s.label === 'Inventory')!.items.map((i) => i.label);
    const at = labels.indexOf('Memory');
    expect(labels.slice(at, at + 4)).toEqual(['Memory', 'Node interfaces', 'CD-ROMs', 'Passed-through devices']);
  });
});
