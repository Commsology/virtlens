import { describe, expect, it } from 'vitest';
import { findItem } from './nav';

describe('the Disks, CPU and Memory views', () => {
  it('open the disks, cpu and memory tables from the registry', () => {
    expect(findItem('disks')).toMatchObject({ id: 'disks', label: 'Disks', table: true });
    expect(findItem('cpu')).toMatchObject({ id: 'cpu', label: 'CPU', table: true });
    expect(findItem('memory')).toMatchObject({ id: 'memory', label: 'Memory', table: true });
  });
});
