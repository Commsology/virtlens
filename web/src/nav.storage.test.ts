import { describe, expect, it } from 'vitest';
import { SECTIONS, findItem } from './nav';

describe('the storage views', () => {
  it('open the four storage tables from the registry, whose ids are the registry ids', () => {
    expect(findItem('storageClasses')).toMatchObject({ id: 'storageClasses', label: 'Storage', table: true });
    expect(findItem('pvcs')).toMatchObject({ id: 'pvcs', label: 'PVCs', table: true });
    expect(findItem('dataVolumes')).toMatchObject({ id: 'dataVolumes', label: 'DataVolumes', table: true });
    expect(findItem('images')).toMatchObject({ id: 'images', label: 'Images', table: true });
  });

  it('keep the inventory order Storage, PVCs, DataVolumes, Images', () => {
    const labels = SECTIONS.flatMap((s) => s.items).map((i) => i.label);
    const at = (l: string) => labels.indexOf(l);
    expect(at('Storage')).toBeGreaterThan(at('Snapshots'));
    expect(at('PVCs')).toBe(at('Storage') + 1);
    expect(at('DataVolumes')).toBe(at('Storage') + 2);
    expect(at('Images')).toBe(at('Storage') + 3);
  });

  it('leave no old lower-case id behind that opens nothing', () => {
    expect(findItem('storage')).toBeUndefined();
    expect(findItem('datavolumes')).toBeUndefined();
  });
});
