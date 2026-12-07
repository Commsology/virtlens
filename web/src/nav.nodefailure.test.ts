import { describe, expect, it } from 'vitest';
import { findItem, SECTIONS } from './nav';

describe('the node failure handling view', () => {
  it('opens the nodeRemediation table of the registry, after Operators, last in the Inventory', () => {
    expect(findItem('nodeRemediation')).toMatchObject({ id: 'nodeRemediation', label: 'Node failure handling', table: true });
    const labels = SECTIONS.find((s) => s.label === 'Inventory')!.items.map((i) => i.label);
    expect(labels.indexOf('Node failure handling')).toBeGreaterThan(labels.indexOf('Operators'));
    expect(labels.indexOf('Node failure handling')).toBe(labels.length - 1);
  });
});
