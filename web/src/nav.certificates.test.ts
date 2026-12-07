import { describe, expect, it } from 'vitest';
import { findItem, SECTIONS } from './nav';

describe('the certificates view', () => {
  it('opens the certificates table from the registry, after Operators', () => {
    expect(findItem('certificates')).toMatchObject({ id: 'certificates', label: 'Certificates', table: true });
    const labels = SECTIONS.find((s) => s.label === 'Inventory')!.items.map((i) => i.label);
    expect(labels.indexOf('Certificates')).toBe(labels.indexOf('Operators') + 1);
  });
});
