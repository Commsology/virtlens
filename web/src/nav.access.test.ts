import { describe, expect, it } from 'vitest';
import { findItem, SECTIONS } from './nav';

describe('the who-can-do-what report in the side navigation', () => {
  const section = SECTIONS.find((s) => s.label === 'Reports')!;

  it('has Who can do what as a report page whose path is its report id', () => {
    expect(section.items.map((i) => [i.label, i.id])).toContainEqual(['Who can do what', 'access']);
  });

  it('marks it as a report, not an ordinary table page', () => {
    expect(findItem('access')?.report).toBe(true);
    expect(findItem('access')?.table).toBeUndefined();
  });
});
