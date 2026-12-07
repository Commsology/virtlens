import { describe, expect, it } from 'vitest';
import { findItem, SECTIONS } from './nav';

describe('the capacity and drain reports in the side navigation', () => {
  const section = SECTIONS.find((s) => s.label === 'Reports')!;

  it('has Capacity headroom and Node drain readiness as report pages, each a path of its report id', () => {
    const items = section.items.map((i) => [i.label, i.id]);
    expect(items).toContainEqual(['Capacity headroom', 'capacity']);
    expect(items).toContainEqual(['Node drain readiness', 'drain']);
  });

  it('has the per-VM drain table as a table page, so a report can link to it', () => {
    expect(findItem('drainVMs')?.table).toBe(true);
  });

  it('marks both as reports, not ordinary tables', () => {
    for (const id of ['capacity', 'drain']) {
      expect(findItem(id)?.report).toBe(true);
      expect(findItem(id)?.table).toBeUndefined();
    }
  });
});
