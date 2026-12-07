import { chooserGroups, itemPath } from './catalogue';
import type { TableDef } from './api/types';
import { recordedReportList, recordedTableGroups, recordedTables } from './test-utils';

const def = (id: string, group: string): TableDef => ({ id, title: `Title of ${id}`, group, columns: [] });

describe('the table chooser lists', () => {
  it('every table the API lists, once, under the group the API gives it, in the order of the API groups', () => {
    const groups = chooserGroups(recordedTableGroups, recordedTables, recordedReportList);
    expect(groups.map((g) => g.title)).toEqual(recordedTableGroups);
    expect(groups.flatMap((g) => g.items.map((i) => i.id)).sort()).toEqual(recordedTables.map((t) => t.id).sort());
    for (const g of groups) for (const i of g.items) expect(recordedTables.find((t) => t.id === i.id)?.group).toBe(g.title);
  });

  it("keeps the API's order of the tables inside a group, with the API's titles", () => {
    const groups = chooserGroups(['A'], [def('x', 'A'), def('y', 'A')], []);
    expect(groups).toEqual([{ title: 'A', items: [{ id: 'x', title: 'Title of x', path: '/virtlens/x' }, { id: 'y', title: 'Title of y', path: '/virtlens/y' }] }]);
  });

  it('opens a table that is a report on the reports page, and any other table on the tables page', () => {
    const groups = chooserGroups(['A'], [def('r1', 'A'), def('t1', 'A')], [{ id: 'r1', title: 'Report one' }]);
    expect(groups[0].items.map((i) => i.path)).toEqual(['/virtlens-reports/r1', '/virtlens/t1']);
  });

  it('puts a table whose group the API does not list after the listed groups, under its own group name or Other tables', () => {
    const groups = chooserGroups(['A'], [def('x', 'B'), def('y', ''), def('z', 'A')], []);
    expect(groups.map((g) => [g.title, g.items.map((i) => i.id)])).toEqual([
      ['A', ['z']],
      ['B', ['x']],
      ['', ['y']],
    ]);
  });

  it('leaves out a group with no table', () => {
    expect(chooserGroups(['A', 'B'], [def('x', 'B')], []).map((g) => g.title)).toEqual(['B']);
  });

  it('escapes an id in the address', () => {
    expect(itemPath('a b', false)).toBe('/virtlens/a%20b');
    expect(itemPath('a b', true)).toBe('/virtlens-reports/a%20b');
  });
});
