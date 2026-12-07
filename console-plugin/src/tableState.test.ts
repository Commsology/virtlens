import { DEFAULT_PAGE_SIZE, tableIdOf, enumSelection, eqFilter, parseTableState, serializeTableState, withEnumFilter } from './tableState';

describe('table state in the address', () => {
  it('has an empty address for the default view', () => {
    const s = parseTableState('');
    expect(s).toEqual({ q: '', filters: [], sort: '', page: 1, pageSize: DEFAULT_PAGE_SIZE, columns: null });
    expect(serializeTableState(s)).toBe('');
  });

  it('round-trips search, filters, sort, page, page size and columns', () => {
    const search = 'q=web&filter=status:in:Running,Stopped&filter=vcpus:gte:2&sort=memory:desc&page=3&pageSize=50&columns=name,status';
    const s = parseTableState(search);
    expect(s).toEqual({
      q: 'web',
      filters: ['status:in:Running,Stopped', 'vcpus:gte:2'],
      sort: 'memory:desc',
      page: 3,
      pageSize: 50,
      columns: ['name', 'status'],
    });
    expect(serializeTableState(s)).toBe(search);
  });

  it('ignores a page or page size that is not a whole number of at least one', () => {
    const s = parseTableState('page=0&pageSize=abc');
    expect([s.page, s.pageSize]).toEqual([1, DEFAULT_PAGE_SIZE]);
  });

  it('escapes a comma and a backslash in a filter value, as the API reads them', () => {
    expect(eqFilter('node', 'a,b\\c')).toBe('node:eq:a\\,b\\\\c');
    expect(withEnumFilter([], 'status', ['Ready, cordoned', 'Running'])).toEqual(['status:in:Ready\\, cordoned,Running']);
    expect(enumSelection(['status:in:Ready\\, cordoned,Running'], 'status')).toEqual(['Ready, cordoned', 'Running']);
  });

  it('removes a column filter when its selection is emptied and keeps the others', () => {
    expect(withEnumFilter(['status:in:A', 'vcpus:gte:2'], 'status', [])).toEqual(['vcpus:gte:2']);
  });
});

describe('the table named in the address', () => {
  it('is the first part after /virtlens, decoded, or null when there is none', () => {
    expect(tableIdOf('/virtlens')).toBeNull();
    expect(tableIdOf('/virtlens/')).toBeNull();
    expect(tableIdOf('/virtlens/a-table')).toBe('a-table');
    expect(tableIdOf('/virtlens/a-table/extra')).toBe('a-table');
    expect(tableIdOf('/virtlens/a%20b')).toBe('a b');
  });

  it('does not throw on a percent sequence that is not valid, and names it as written', () => {
    expect(() => tableIdOf('/virtlens/%E0%A4%A')).not.toThrow();
    expect(tableIdOf('/virtlens/%E0%A4%A')).toBe('%E0%A4%A');
    expect(tableIdOf('/virtlens/100%')).toBe('100%');
  });
});
