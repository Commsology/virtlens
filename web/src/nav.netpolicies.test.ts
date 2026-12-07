import { describe, expect, it } from 'vitest';
import { findItem, SECTIONS } from './nav';

describe('the network policy coverage report in the side navigation', () => {
  const section = SECTIONS.find((s) => s.label === 'Reports')!;

  it('is a report page whose path is its report id, with a capital P as the table has', () => {
    expect(section.items.map((i) => [i.label, i.id])).toContainEqual(['Network policy coverage', 'netPolicies']);
  });

  it('is a report, not an ordinary table page', () => {
    expect(findItem('netPolicies')?.report).toBe(true);
    expect(findItem('netPolicies')?.table).toBeUndefined();
  });
});
