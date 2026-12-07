import { describe, expect, it } from 'vitest';
import { findItem } from './nav';

describe('the Nodes view', () => {
  it('opens the nodes table from the registry', () => {
    expect(findItem('nodes')).toMatchObject({ id: 'nodes', label: 'Nodes', table: true });
  });
});
