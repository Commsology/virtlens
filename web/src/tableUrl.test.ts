import { describe, expect, it } from 'vitest';
import {
  DEFAULT_PAGE_SIZE,
  enumSelection,
  eqFilter,
  parseTableState,
  serializeTableState,
  withEnumFilter,
} from './tableUrl';

describe('table state in the URL', () => {
  it('reads search, filters, sort, page, page size and visible columns', () => {
    const s = parseTableState(
      '?q=web&filter=status:in:Running,Paused&filter=vcpus:gte:2&sort=memory:desc&page=3&pageSize=50&columns=name,status',
    );
    expect(s).toEqual({
      q: 'web',
      filters: ['status:in:Running,Paused', 'vcpus:gte:2'],
      sort: 'memory:desc',
      page: 3,
      pageSize: 50,
      columns: ['name', 'status'],
    });
  });

  it('an empty URL is the default view and the default view has an empty URL', () => {
    const s = parseTableState('');
    expect(s).toEqual({ q: '', filters: [], sort: '', page: 1, pageSize: DEFAULT_PAGE_SIZE, columns: null });
    expect(serializeTableState(s)).toBe('');
  });

  it('round-trips, keeps colons and commas readable and escapes everything else', () => {
    const s = parseTableState('?q=a%26b%20c&filter=ip:contains:fd00::1&columns=name,node&page=2');
    expect(s.q).toBe('a&b c');
    const out = serializeTableState(s);
    expect(out).toBe('q=a%26b%20c&filter=ip:contains:fd00::1&page=2&columns=name,node');
    expect(parseTableState(out)).toEqual(s);
  });

  it('ignores a page or page size that is not a positive whole number', () => {
    const s = parseTableState('?page=abc&pageSize=-4');
    expect(s.page).toBe(1);
    expect(s.pageSize).toBe(DEFAULT_PAGE_SIZE);
  });

  it('reads and writes the selection of an enum column as one filter', () => {
    const filters = ['vcpus:gte:2', 'status:eq:Running'];
    expect(enumSelection(filters, 'status')).toEqual(['Running']);
    expect(enumSelection(['status:in:A,B'], 'status')).toEqual(['A', 'B']);
    expect(enumSelection(filters, 'node')).toEqual([]);
    expect(withEnumFilter(filters, 'status', ['Stopped', 'Paused'])).toEqual([
      'vcpus:gte:2',
      'status:in:Stopped,Paused',
    ]);
    expect(withEnumFilter(filters, 'status', [])).toEqual(['vcpus:gte:2']);
  });

  it('escapes commas and backslashes in values, and reads them back', () => {
    expect(withEnumFilter([], 'status', ['Ready, cordoned', 'Running'])).toEqual([String.raw`status:in:Ready\, cordoned,Running`]);
    expect(withEnumFilter([], 'x', [String.raw`a\b`])).toEqual([String.raw`x:in:a\\b`]);
    expect(enumSelection([String.raw`status:in:Ready\, cordoned,Running`], 'status')).toEqual(['Ready, cordoned', 'Running']);
    expect(enumSelection([String.raw`status:eq:Ready\, cordoned`], 'status')).toEqual(['Ready, cordoned']);
    const values = ['a,b', 'c\\', 'd\\,e', 'f:g'];
    expect(enumSelection(withEnumFilter([], 'k', values), 'k')).toEqual(values);
  });

  it('escapes one value for an eq filter', () => {
    expect(eqFilter('status', 'Ready, cordoned')).toBe(String.raw`status:eq:Ready\, cordoned`);
    expect(eqFilter('name', 'web-01')).toBe('name:eq:web-01');
  });

  it('leaves values without commas or backslashes exactly as they were written', () => {
    expect(enumSelection(['status:in:Stopped,Paused'], 'status')).toEqual(['Stopped', 'Paused']);
    expect(withEnumFilter([], 'status', ['Stopped', 'Paused'])).toEqual(['status:in:Stopped,Paused']);
  });
});
