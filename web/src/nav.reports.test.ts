import { describe, expect, it } from 'vitest';
import { findItem, SECTIONS } from './nav';

describe('the Reports section of the side navigation', () => {
  const section = { items: SECTIONS.find((s) => s.label === 'Reports')!.items.filter((i) => i.report) };

  it('has the nine report pages, each a path of its report id', () => {
    expect(section.items.map((i) => [i.label, i.id])).toEqual([
      ['Right-sizing', 'rightsize'],
      ['Licence counts', 'licence'],
      ['Showback', 'showback'],
      ['Capacity headroom', 'capacity'],
      ['Node drain readiness', 'drain'],
      ['Backup coverage', 'backups'],
      ['Network policy coverage', 'netPolicies'],
      ['DR and backup status', 'drStatus'],
      ['Who can do what', 'access'],
    ]);
  });

  it('marks each as a report, whose rows are the table of the same id', () => {
    for (const item of section.items) expect(findItem(item.id)?.report).toBe(true);
  });

  it('does not make a report an ordinary table page', () => {
    for (const item of section.items) expect(findItem(item.id)?.table).toBeUndefined();
  });
});
