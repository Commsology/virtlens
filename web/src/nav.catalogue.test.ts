import { describe, expect, it } from 'vitest';
import { findItem, SECTIONS } from './nav';

describe('the catalogue views', () => {
  it('open the templates, quotas, limits, migrations, MTV, events and operators tables from the registry', () => {
    expect(findItem('templates')).toMatchObject({ id: 'templates', label: 'Templates and instance types', table: true });
    expect(findItem('quotas')).toMatchObject({ id: 'quotas', label: 'Quotas', table: true });
    expect(findItem('limits')).toMatchObject({ id: 'limits', label: 'Limits', table: true });
    expect(findItem('migrations')).toMatchObject({ id: 'migrations', label: 'Migrations', table: true });
    expect(findItem('mtv')).toMatchObject({ id: 'mtv', label: 'MTV plans', table: true });
    expect(findItem('events')).toMatchObject({ id: 'events', label: 'Events', table: true });
    expect(findItem('operators')).toMatchObject({ id: 'operators', label: 'Operators', table: true });
  });

  it('take the place of the Templates and Instance types entries, after Images', () => {
    const labels = SECTIONS.find((s) => s.label === 'Inventory')!.items.map((i) => i.label);
    expect(labels).not.toContain('Templates');
    expect(labels).not.toContain('Instance types');
    const at = labels.indexOf('Templates and instance types');
    expect(labels.slice(at - 1, at + 10)).toEqual(['Images', 'Templates and instance types', 'Quotas', 'Limits', 'Migrations', 'MTV plans', 'Events', 'Operators', 'Certificates', 'Node failure handling']);
  });
});
