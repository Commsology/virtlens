import { describe, expect, it } from 'vitest';
import { findItem, SECTIONS } from './nav';

describe('the checkups view', () => {
  it('is in the Reports section after Who can do what, and is its own page, neither a report nor a plain table', () => {
    const items = SECTIONS.find((s) => s.label === 'Reports')!.items;
    expect(findItem('checkups')).toMatchObject({ id: 'checkups', label: 'Checkups', checkups: true });
    expect(findItem('checkups')?.report).toBeUndefined();
    expect(findItem('checkups')?.table).toBeUndefined();
    expect(items.map((i) => i.label).indexOf('Checkups')).toBe(items.map((i) => i.label).indexOf('Who can do what') + 1);
  });
});
