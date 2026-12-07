import { describe, expect, it } from 'vitest';
import { findItem, SECTIONS } from './nav';

describe('the backup coverage report in the side navigation', () => {
  const section = SECTIONS.find((s) => s.label === 'Reports')!;

  it('has Backup coverage as a report page whose path is its report id', () => {
    expect(section.items.map((i) => [i.label, i.id])).toContainEqual(['Backup coverage', 'backups']);
  });

  it('marks it as a report, not an ordinary table page', () => {
    expect(findItem('backups')?.report).toBe(true);
    expect(findItem('backups')?.table).toBeUndefined();
  });
});
