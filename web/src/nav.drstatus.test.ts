import { describe, expect, it } from 'vitest';
import { findItem, SECTIONS } from './nav';

describe('the DR and backup status report in the side navigation', () => {
  const section = SECTIONS.find((s) => s.label === 'Reports')!;

  it('has DR and backup status as a report page whose path is its report id', () => {
    expect(section.items.map((i) => [i.label, i.id])).toContainEqual(['DR and backup status', 'drStatus']);
  });

  it('marks it as a report, not an ordinary table page', () => {
    expect(findItem('drStatus')?.report).toBe(true);
    expect(findItem('drStatus')?.table).toBeUndefined();
  });
});
