import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { axe } from 'jest-axe';
import GenericTable from './GenericTable';
import { parseTableState, type TableState } from '../tableState';
import type { Column, TableDef, TableRows } from '../api/types';
import { answer, recordedRows, recordedTables, row, tableWith } from '../test-utils';

function show(table: TableDef, data: TableRows, state: TableState = parseTableState(''), onStateChange = jest.fn(), onOpen = jest.fn()) {
  const view = render(<GenericTable table={table} data={data} state={state} onStateChange={onStateChange} onOpen={onOpen} />);
  return { ...view, onStateChange, onOpen };
}

const shown = (table: TableDef, state: TableState) =>
  table.columns.filter((c) => (state.columns ? state.columns.includes(c.key) : c.default));

describe.each(recordedTables.map((t) => [t.title, t] as const))('the generic table renders %s from the API answer alone', (_title, table) => {
  const data = recordedRows[table.id];

  it('has the default columns as headings, in the order the API gives them, and one row per row', () => {
    show(table, data);
    const headings = screen.getAllByRole('columnheader').map((h) => h.textContent);
    expect(headings).toEqual(table.columns.filter((c) => c.default).map((c) => c.label));
    expect(screen.getAllByRole('row')).toHaveLength(data.rows.length + 1);
  });

  it('offers sorting on exactly the columns the API says can be sorted', () => {
    show(table, data);
    for (const c of table.columns.filter((x) => x.default)) {
      const heading = screen.getAllByRole('columnheader').find((h) => h.textContent === c.label)!;
      expect(within(heading).queryByRole('button') !== null).toBe(c.sort);
    }
  });

  it('shows a cell that is not known as a dash that says so, and never as zero', () => {
    show(table, data);
    const cols = table.columns.filter((c) => c.default);
    const body = screen.getAllByRole('row').slice(1);
    data.rows.forEach((r, i) => {
      cols.forEach((c, j) => {
        const cell = within(body[i]).getAllByRole('cell')[j];
        if (r.cells[c.key] === null || r.cells[c.key] === undefined) {
          expect(cell).toHaveTextContent('–');
          expect(cell).toHaveTextContent(/not known/i);
        }
      });
    });
  });

  it('has no accessibility violations', async () => {
    const { container } = show(table, data);
    expect(await axe(container)).toHaveNoViolations();
  });
});

describe('sorting, paging and column choice only ask the parent for a new state', () => {
  it('sorts ascending, then descending on the column', async () => {
    const { table, column } = tableWith((c) => c.sort && c.default);
    const heading = () => screen.getAllByRole('columnheader').find((h) => h.textContent === column.label)!;
    const state = parseTableState('');
    const { onStateChange, rerender } = show(table, answer(table), state);
    await userEvent.click(within(heading()).getByRole('button'));
    expect(onStateChange).toHaveBeenLastCalledWith({ ...state, sort: `${column.key}:asc`, page: 1 });
    rerender(<GenericTable table={table} data={answer(table)} state={{ ...state, sort: `${column.key}:asc` }} onStateChange={onStateChange} onOpen={jest.fn()} />);
    await userEvent.click(within(heading()).getByRole('button'));
    expect(onStateChange).toHaveBeenLastCalledWith({ ...state, sort: `${column.key}:desc`, page: 1 });
  });

  it('marks the sorted column for assistive technology', () => {
    const { table, column } = tableWith((c) => c.sort && c.default);
    show(table, answer(table), parseTableState(`sort=${column.key}:desc`));
    const heading = screen.getAllByRole('columnheader').find((h) => h.textContent === column.label)!;
    expect(heading).toHaveAttribute('aria-sort', 'descending');
  });

  it('goes to the next page and changes the page size, returning to page one', async () => {
    const { table } = tableWith(() => true);
    const data = answer(table, { total: 120, unfilteredTotal: 120, page: 1, pageSize: 25 });
    const { onStateChange } = show(table, data);
    await userEvent.click(screen.getAllByRole('button', { name: /go to next page/i })[0]);
    expect(onStateChange).toHaveBeenLastCalledWith(expect.objectContaining({ page: 2 }));
    await userEvent.click(screen.getAllByRole('button', { name: /^1 - 25 of 120$/ })[0]);
    await userEvent.click(screen.getByText('50 per page'));
    expect(onStateChange).toHaveBeenLastCalledWith(expect.objectContaining({ pageSize: 50, page: 1 }));
  });

  it('lets people choose the columns from every column the API lists, and keeps at least one', async () => {
    const { table } = tableWith((c) => !c.default);
    const hidden = table.columns.find((c) => !c.default)!;
    const state = parseTableState('');
    const { onStateChange, rerender } = show(table, answer(table), state);
    await userEvent.click(screen.getByRole('button', { name: 'Columns' }));
    for (const c of table.columns) expect(screen.getByRole('checkbox', { name: c.label })).toBeInTheDocument();
    await userEvent.click(screen.getByRole('checkbox', { name: hidden.label }));
    const keys = shown(table, state).map((c) => c.key);
    const want = table.columns.map((c) => c.key).filter((k) => keys.includes(k) || k === hidden.key);
    expect(onStateChange).toHaveBeenLastCalledWith({ ...state, columns: want });

    const one = { ...state, columns: [table.columns[0].key] };
    rerender(<GenericTable table={table} data={answer(table)} state={one} onStateChange={onStateChange} onOpen={jest.fn()} />);
    onStateChange.mockClear();
    await userEvent.click(screen.getByRole('checkbox', { name: table.columns[0].label }));
    expect(onStateChange).not.toHaveBeenCalled();
  }, 30000);
});

describe('filtering uses the filters the API says each column takes', () => {
  it('offers only the columns that can be filtered', async () => {
    const { table } = tableWith((c) => c.filter === 'enum');
    show(table, answer(table));
    await userEvent.click(screen.getByRole('button', { name: 'Filter by' }));
    for (const c of table.columns) {
      const present = screen.queryByRole('option', { name: c.label }) !== null || screen.queryByRole('menuitem', { name: c.label }) !== null;
      expect(present).toBe(c.filter !== 'none');
    }
  });

  async function choose(column: Column) {
    await userEvent.click(screen.getByRole('button', { name: 'Filter by' }));
    await userEvent.click(screen.getByText(column.label, { selector: '[role="option"] *, [role="menuitem"] *, [role="option"], [role="menuitem"]' }));
  }

  it('filters an enum column with in, from the values and counts of the answer', async () => {
    const { table, column } = tableWith((c) => c.filter === 'enum');
    const facets = recordedRows[table.id].facets[column.key] ?? {};
    const value = Object.keys(facets)[0];
    expect(value).toBeDefined();
    const { onStateChange } = show(table, answer(table));
    await choose(column);
    await userEvent.click(screen.getByRole('button', { name: 'Values' }));
    await userEvent.click(screen.getByRole('checkbox', { name: new RegExp(`^${value.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')} \\(${facets[value]}\\)$`) }));
    expect(onStateChange).toHaveBeenLastCalledWith(expect.objectContaining({ filters: [`${column.key}:in:${value.replace(/[\\,]/g, '\\$&')}`], page: 1 }));
  });

  it('filters a text column with contains when the person presses Enter', async () => {
    const { table, column } = tableWith((c) => c.filter === 'text');
    const { onStateChange } = show(table, answer(table));
    await choose(column);
    await userEvent.type(screen.getByRole('textbox', { name: 'Contains' }), 'web,1{enter}');
    expect(onStateChange).toHaveBeenLastCalledWith(expect.objectContaining({ filters: [`${column.key}:contains:web\\,1`], page: 1 }));
  });

  it('filters a range column with at least and at most', async () => {
    const { table, column } = tableWith((c) => c.filter === 'range');
    const { onStateChange } = show(table, answer(table));
    await choose(column);
    await userEvent.type(screen.getByRole('textbox', { name: 'At least' }), '2');
    await userEvent.type(screen.getByRole('textbox', { name: 'At most' }), '8{enter}');
    expect(onStateChange).toHaveBeenLastCalledWith(expect.objectContaining({ filters: [`${column.key}:gte:2`, `${column.key}:lte:8`], page: 1 }));
  });

  it('shows each applied filter as a chip that removes it, and clears all of them', async () => {
    const { table, column } = tableWith((c) => c.filter === 'enum');
    const state = { ...parseTableState(''), filters: [`${column.key}:in:A,B`] };
    const { onStateChange } = show(table, answer(table), state);
    await userEvent.click(screen.getByRole('button', { name: /close b/i }));
    expect(onStateChange).toHaveBeenLastCalledWith(expect.objectContaining({ filters: [`${column.key}:in:A`], page: 1 }));
    await userEvent.click(screen.getByRole('button', { name: 'Clear all filters' }));
    expect(onStateChange).toHaveBeenLastCalledWith(expect.objectContaining({ filters: [], q: '', page: 1 }));
  });

  it('searches every cell with q', async () => {
    const { table } = tableWith(() => true);
    const { onStateChange } = show(table, answer(table));
    await userEvent.type(screen.getByLabelText('Search this table'), 'web-01{enter}');
    expect(onStateChange).toHaveBeenLastCalledWith(expect.objectContaining({ q: 'web-01', page: 1 }));
  });
});

describe('what the API says about the table is shown as it says it', () => {
  const { table } = tableWith(() => true);

  it('shows the sentence of a table that is not installed or refused instead of a table', () => {
    for (const state of ['not_installed', 'refused'] as const) {
      const { unmount } = show(table, answer(table, { state, stateMessage: 'You may not list these. Ask for the role X.', rows: [], total: 0, unfilteredTotal: 0 }));
      expect(screen.getByText('You may not list these. Ask for the role X.')).toBeInTheDocument();
      expect(screen.queryByRole('grid')).toBeNull();
      expect(screen.queryByRole('table')).toBeNull();
      unmount();
    }
  });

  it('warns above the rows when only part of the cells could be filled', () => {
    show(table, answer(table, { state: 'partial', stateMessage: 'Disks are not known: the claims were refused.' }));
    expect(screen.getByText('Disks are not known: the claims were refused.')).toBeInTheDocument();
    expect(screen.getAllByRole('row').length).toBeGreaterThan(1);
  });

  it('shows the sentence that comes with a table that read several kinds and could not read all', () => {
    show(table, answer(table, { state: 'ok', stateMessage: 'Events were not read.' }));
    expect(screen.getByText('Events were not read.')).toBeInTheDocument();
  });

  it('shows the search hints', () => {
    show(table, answer(table, { hints: ['"zz" is not a column of this table.'] }));
    expect(screen.getByText('"zz" is not a column of this table.')).toBeInTheDocument();
  });

  it('tells an empty cluster from an empty filter', () => {
    const empty = answer(table, { rows: [], total: 0, unfilteredTotal: 0 });
    const { unmount } = show(table, empty);
    expect(screen.getByText(/has no objects/i)).toBeInTheDocument();
    unmount();
    show(table, answer(table, { rows: [], total: 0, unfilteredTotal: 12 }), parseTableState('q=nothing'));
    expect(screen.getByText(/no rows match this/i)).toBeInTheDocument();
  });
});

describe('cells are text', () => {
  it('shows markup in a cell as text and creates no element from it', () => {
    const { table, column } = tableWith((c) => c.type === 'string' && c.default);
    const evil = '<img src=x onerror="alert(1)"><script>alert(2)</script>';
    const { container } = show(table, answer(table, { rows: [row('r', { [column.key]: evil })], total: 1, unfilteredTotal: 1 }));
    expect(screen.getByText(evil)).toBeInTheDocument();
    expect(container.querySelector('img, script')).toBeNull();
  });

  it('links a url cell only when it is an http or https address, with no opener', () => {
    const { table, column } = tableWith((c) => c.type === 'url');
    const data = answer(table, { rows: [row('a', { [column.key]: 'https://example.com/x' }), row('b', { [column.key]: 'javascript:alert(1)' })], total: 2, unfilteredTotal: 2 });
    show(table, data, { ...parseTableState(''), columns: [column.key] });
    const link = screen.getByRole('link', { name: 'https://example.com/x' });
    expect(link).toHaveAttribute('href', 'https://example.com/x');
    expect(link.getAttribute('rel')).toContain('noopener');
    expect(screen.queryByRole('link', { name: /javascript/ })).toBeNull();
    expect(document.querySelector('a[href^="javascript"]')).toBeNull();
  });

  it('opens a link cell as the table it names filtered to the value, and goes there without reloading', async () => {
    const { table, column } = tableWith((c) => c.type === 'link' && !!c.linkTable && !!c.linkColumn && !c.linkKindColumn && c.default);
    const data = recordedRows[table.id];
    const withValue = data.rows.find((r) => typeof r.cells[column.key] === 'string')!;
    const value = String(withValue.cells[column.key]);
    const { onOpen } = show(table, data);
    const link = screen.getAllByRole('link', { name: value })[0];
    expect(link.getAttribute('href')).toBe(`/virtlens/${encodeURIComponent(column.linkTable!)}?filter=${encodeURIComponent(`${column.linkColumn}:eq:${value.replace(/[\\,]/g, '\\$&')}`).replace(/%3A/gi, ':').replace(/%2C/gi, ',')}`);
    await userEvent.click(link);
    expect(onOpen).toHaveBeenCalledWith(link.getAttribute('href'));
  });

  it('follows the row for a link whose target depends on the kind, and opens nothing for a kind no table lists', () => {
    const { table, column } = tableWith((c) => c.type === 'link' && !!c.linkKindColumn);
    const kindKey = column.linkKindColumn!;
    const kinds = column.linkKinds ?? {};
    const known = Object.keys(kinds)[0];
    const data = answer(table, {
      rows: [row('a', { [kindKey]: known, [column.key]: 'obj-a', namespace: 'ns1' }), row('b', { [kindKey]: 'NoSuchKind', [column.key]: 'obj-b', namespace: 'ns1' })],
      total: 2,
      unfilteredTotal: 2,
    });
    show(table, data, { ...parseTableState(''), columns: [kindKey, column.key] });
    expect(screen.getByRole('link', { name: 'obj-a' }).getAttribute('href')).toContain(`/virtlens/${kinds[known].table}?`);
    expect(screen.queryByRole('link', { name: 'obj-b' })).toBeNull();
    expect(screen.getByText('obj-b')).toBeInTheDocument();
  });

  it('shows a count that is only a lower bound as N+, with the reason in text a screen reader reads and in a tooltip a keyboard reaches', async () => {
    const { table, column } = tableWith((c) => !!c.lowerBoundColumn && c.type === 'int');
    const via = table.columns.find((c) => c.key === column.lowerBoundColumn)!;
    const reason = via.help ?? 'This count may be higher.';
    const data = answer(table, { rows: [row('a', { [column.key]: 7, [via.key]: 'yes' })], total: 1, unfilteredTotal: 1 });
    const { container } = show(table, data, { ...parseTableState(''), columns: [column.key, via.key] });
    const plus = screen.getByText('7+');
    expect(plus).not.toHaveAttribute('title');
    expect(plus.closest('td')).toHaveTextContent(reason);
    expect(plus).toHaveAttribute('tabindex', '0');
    await userEvent.tab();
    while (document.activeElement !== plus && document.activeElement !== document.body) await userEvent.tab();
    expect(plus).toHaveFocus();
    expect(await screen.findByRole('tooltip')).toHaveTextContent(reason);
    expect(await axe(container)).toHaveNoViolations();
  });
});

describe('a size that is only a lower bound', () => {
  it('is shown as a size with a plus and the reason in the cell', () => {
    const { table, column } = tableWith((c) => !!c.lowerBoundColumn && c.type === 'bytes');
    const via = table.columns.find((c) => c.key === column.lowerBoundColumn)!;
    const data = answer(table, { rows: [row('a', { [column.key]: 5368709120, [via.key]: 'Yes' })], total: 1, unfilteredTotal: 1 });
    show(table, data, { ...parseTableState(''), columns: [column.key, via.key] });
    const plus = screen.getByText(/\+$/);
    expect(plus.closest('td')).toHaveTextContent(via.help!);
    expect(plus).toHaveTextContent(/5(\.0+)? GiB\+/);
  });
});

describe('the reason a cell is not known is where a screen reader finds it', () => {
  it('describes the table by the alert that says why, for a partial answer and for one with a sentence', () => {
    const { table } = tableWith(() => true);
    for (const state of ['partial', 'ok'] as const) {
      const { unmount } = show(table, answer(table, { state, stateMessage: 'Disks are not known: the claims were refused.' }));
      const described = screen.getByRole('grid').getAttribute('aria-describedby');
      expect(described).toBeTruthy();
      expect(document.getElementById(described!)).toHaveTextContent('Disks are not known: the claims were refused.');
      unmount();
    }
  });

  it('does not describe the table by anything when there is no sentence', () => {
    const { table } = tableWith(() => true);
    show(table, answer(table, { state: 'ok', stateMessage: undefined }));
    expect(screen.getByRole('grid')).not.toHaveAttribute('aria-describedby');
  });
});
