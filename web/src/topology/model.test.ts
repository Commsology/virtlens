import { describe, expect, it } from 'vitest';
import { drillHref, readLocation, tableHref, viewHref, type TopologyNode } from './model';

describe('the links a topology node makes', () => {
  it('a table link opens the table with its filters in the URL, as the table view reads them', () => {
    expect(tableHref({ table: 'vms', filters: ['namespace:eq:prod', 'name:eq:web-01'] })).toBe('/vms?filter=namespace:eq:prod&filter=name:eq:web-01');
  });

  it('a table link with no filters opens the whole table', () => {
    expect(tableHref({ table: 'nodes', filters: [] })).toBe('/nodes');
  });

  it('escapes what would break a query string and keeps a filter value readable', () => {
    expect(tableHref({ table: 'nics', filters: ['nad:eq:ns/a b&c'] })).toBe('/nics?filter=nad:eq:ns%2Fa%20b%26c');
  });

  it('a view link keeps the view, the focus and the group, and leaves out what is empty', () => {
    expect(viewHref('overview')).toBe('/topology');
    expect(viewHref('node', 'node-1')).toBe('/topology?view=node&focus=node-1');
    expect(viewHref('node', 'node-1', 'prod')).toBe('/topology?view=node&focus=node-1&group=prod');
    expect(viewHref('vm', 'prod/web-01')).toBe('/topology?view=vm&focus=prod%2Fweb-01');
  });

  it('reads a location back into the same three parts, and an unknown view is the overview', () => {
    expect(readLocation('?view=node&focus=node-1&group=prod')).toEqual({ view: 'node', focus: 'node-1', group: 'prod' });
    expect(readLocation('')).toEqual({ view: 'overview', focus: '', group: '' });
    expect(readLocation('?view=colour&focus=x')).toEqual({ view: 'overview', focus: '', group: '' });
  });
});

describe('what a box drills into', () => {
  const box = (drill: TopologyNode['drill']): TopologyNode => ({ id: 'x', kind: 'group', label: 'x', detail: '', status: 'ok', count: 2, link: null, drill });

  it('is the view of what is inside it', () => {
    expect(drillHref(box({ view: 'node', focus: 'node-1', group: 'prod' }), { view: 'node', focus: '', group: '' })).toBe('/topology?view=node&focus=node-1&group=prod');
  });

  it('is nothing when it would only open the view that is already open', () => {
    expect(drillHref(box({ view: 'node', focus: 'node-1' }), { view: 'node', focus: 'node-1', group: '' })).toBeNull();
    expect(drillHref(box(null), { view: 'node', focus: '', group: '' })).toBeNull();
  });
});
