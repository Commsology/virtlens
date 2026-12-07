import { useState } from 'react';
import type { FunctionComponent, ReactNode, Ref, RefObject } from 'react';
import { useTranslation } from 'react-i18next';
import {
  Alert,
  Button,
  Divider,
  EmptyState,
  EmptyStateActions,
  EmptyStateBody,
  EmptyStateFooter,
  MenuToggle,
  Pagination,
  SearchInput,
  Select,
  SelectList,
  SelectOption,
  TextInput,
  Toolbar,
  ToolbarContent,
  ToolbarFilter,
  ToolbarGroup,
  ToolbarItem,
  Tooltip,
} from '@patternfly/react-core';
import type { MenuToggleElement, ToolbarLabelGroup } from '@patternfly/react-core';
import { Table, Tbody, Td, Th, Thead, Tr } from '@patternfly/react-table';
import ColumnsIcon from '@patternfly/react-icons/dist/js/icons/columns-icon';
import CubesIcon from '@patternfly/react-icons/dist/js/icons/cubes-icon';
import FilterIcon from '@patternfly/react-icons/dist/js/icons/filter-icon';
import LockIcon from '@patternfly/react-icons/dist/js/icons/lock-icon';
import SearchIcon from '@patternfly/react-icons/dist/js/icons/search-icon';
import type { Column, TableDef, TableRows } from '../api/types';
import { CellView, cutAs, ONE_LINE } from './CellView';
import TableBox from './TableBox';
import { enumSelection, escapeValue, parseFilter, withEnumFilter, withOperatorFilter } from '../tableState';
import type { TableState } from '../tableState';

const PAGE_SIZES = [25, 50, 100, 250, 500];

// The room between a note above the table and the next note or the toolbar.
const GAP = { marginBlockEnd: 'var(--pf-t--global--spacer--md)' };

// A page longer than this has the pagination below the table too, so no one scrolls back up to turn the page.
const BOTTOM_PAGINATION = 10;

// The alert that says why a table is partly empty. The table is described by it, so a screen reader
// gives the reason with the table, not only to someone who reads the alert above it.
const NOTE_ID = 'virtlens-table-note';

export interface GenericTableProps {
  /** The table's columns, from GET /api/v1/tables. */
  table: TableDef;
  /** One page of rows, from GET /api/v1/tables/{id}. */
  data: TableRows;
  /** The view: search, filters, sort, page and columns. */
  state: TableState;
  /** The view the person asked for. The parent puts it in the address and reads the page again. */
  onStateChange: (next: TableState) => void;
  /** Go to another page of the plugin, for example another table filtered to one value. */
  onOpen: (path: string) => void;
  /** More controls for the toolbar, after the column chooser (the saved views). */
  toolbarItems?: ReactNode;
}

/** The columns the view shows: the ones it names, in the API's order, else the API's defaults. */
function visibleColumns(table: TableDef, state: TableState): Column[] {
  const chosen = state.columns?.filter((k) => table.columns.some((c) => c.key === k));
  return chosen && chosen.length > 0 ? table.columns.filter((c) => chosen.includes(c.key)) : table.columns.filter((c) => c.default);
}


/** A button that opens a list of checkboxes. With an icon, the button is the icon alone, its label in a tooltip. */
const CheckboxMenu: FunctionComponent<{ label: string; icon?: ReactNode; children: ReactNode }> = ({ label, icon, children }) => {
  const [open, setOpen] = useState(false);
  return (
    <Select
      role="menu"
      isOpen={open}
      onOpenChange={setOpen}
      isScrollable
      maxMenuHeight="24rem"
      toggle={(ref: Ref<MenuToggleElement>) =>
        icon ? (
          <>
            <MenuToggle ref={ref} variant="plain" onClick={() => setOpen(!open)} isExpanded={open} icon={icon} aria-label={label} />
            <Tooltip content={label} aria="none" triggerRef={ref as RefObject<MenuToggleElement>} />
          </>
        ) : (
          <MenuToggle ref={ref} onClick={() => setOpen(!open)} isExpanded={open}>
            {label}
          </MenuToggle>
        )
      }
    >
      <SelectList>{children}</SelectList>
    </Select>
  );
};

const OPERATOR_TEXT: Record<string, string> = { gte: '≥ ', lte: '≤ ', contains: '' };

interface FilterProps {
  table: TableDef;
  data: TableRows;
  state: TableState;
  onStateChange: (next: TableState) => void;
}

/**
 * The search of this table and the filters: choose a column, then its values (an enum), a text it contains or a
 * range. Each filter applied shows as a label under the toolbar that removes it; the toolbar's Clear all filters
 * removes every one and the search.
 */
const Filters: FunctionComponent<FilterProps> = ({ table, data, state, onStateChange }) => {
  const { t } = useTranslation('plugin__virtlens');
  const [attributeOpen, setAttributeOpen] = useState(false);
  const [key, setKey] = useState<string | null>(null);
  const [draftQuery, setDraftQuery] = useState(state.q);
  const [drafts, setDrafts] = useState<Record<string, string>>({});

  const filterable = table.columns.filter((c) => c.filter !== 'none');
  const column = filterable.find((c) => c.key === key) ?? null;
  const change = (next: Partial<TableState>) => onStateChange({ ...state, ...next, page: 1 });
  const clearQuery = () => {
    setDraftQuery('');
    change({ q: '' });
  };

  const control = (c: Column) => {
    if (c.filter === 'enum') {
      const facets = data.facets[c.key] ?? {};
      const selected = enumSelection(state.filters, c.key);
      const values = [...new Set([...Object.keys(facets), ...selected])];
      return (
        <CheckboxMenu label={t('Values')}>
          {values.map((v) => (
            <SelectOption
              key={v}
              value={v}
              hasCheckbox
              isSelected={selected.includes(v)}
              onClick={() => change({ filters: withEnumFilter(state.filters, c.key, selected.includes(v) ? selected.filter((s) => s !== v) : [...selected, v]) })}
            >
              {facets[v] === undefined ? v : `${v} (${facets[v]})`}
            </SelectOption>
          ))}
        </CheckboxMenu>
      );
    }
    const operators = c.filter === 'range' ? ['gte', 'lte'] : ['contains'];
    const labels: Record<string, string> = { contains: t('Contains'), gte: t('At least'), lte: t('At most') };
    const submit = () => {
      change({ filters: operators.reduce((filters, op) => withOperatorFilter(filters, c.key, op, (drafts[op] ?? '').trim()), state.filters) });
      setDrafts({});
    };
    return (
      <>
        {operators.map((op) => (
          <TextInput
            key={op}
            type="text"
            aria-label={labels[op]}
            placeholder={labels[op]}
            value={drafts[op] ?? ''}
            style={{ maxWidth: c.filter === 'range' ? '8rem' : '16rem' }}
            onChange={(_e, v) => setDrafts({ ...drafts, [op]: v })}
            onKeyDown={(e) => {
              if (e.key === 'Enter') submit();
            }}
          />
        ))}
      </>
    );
  };

  // The labels of a column's filters, each with how to take it away.
  const applied = (c: Column) =>
    state.filters.flatMap((f, index) => {
      const p = parseFilter(f);
      if (p.column !== c.key) return [];
      return p.values.map((v) => ({
        text: `${OPERATOR_TEXT[p.op] ?? ''}${v}`,
        remove: () => {
          const rest = p.values.filter((x) => x !== v);
          const others = state.filters.filter((_x, i) => i !== index);
          change({ filters: p.op === 'in' && rest.length > 0 ? [...others, `${p.column}:in:${rest.map(escapeValue).join(',')}`] : others });
        },
      }));
    });

  return (
    <>
      <ToolbarFilter categoryName={t('Search')} labels={state.q ? [state.q] : []} deleteLabel={clearQuery} deleteLabelGroup={clearQuery}>
        <div
          onKeyDown={(e) => {
            if (e.key === 'Enter') change({ q: draftQuery });
          }}
        >
          <SearchInput aria-label={t('Search this table')} placeholder={t('Search this table')} value={draftQuery} onChange={(_e, v) => setDraftQuery(v)} onClear={clearQuery} />
        </div>
      </ToolbarFilter>
      <ToolbarGroup variant="filter-group">
        <ToolbarItem>
          <Select
            isOpen={attributeOpen}
            onOpenChange={setAttributeOpen}
            selected={key}
            isScrollable
            maxMenuHeight="24rem"
            onSelect={(_e, v) => {
              setKey(String(v));
              setAttributeOpen(false);
              setDrafts({});
            }}
            toggle={(ref: Ref<MenuToggleElement>) => (
              <MenuToggle ref={ref} onClick={() => setAttributeOpen(!attributeOpen)} isExpanded={attributeOpen} icon={<FilterIcon />}>
                {column ? column.label : t('Filter by')}
              </MenuToggle>
            )}
          >
            <SelectList>
              {filterable.map((c) => (
                <SelectOption key={c.key} value={c.key}>
                  {c.label}
                </SelectOption>
              ))}
            </SelectList>
          </Select>
        </ToolbarItem>
        {filterable.map((c) => {
          const labels = applied(c);
          if (labels.length === 0 && c.key !== key) return null;
          const category: ToolbarLabelGroup = { key: c.key, name: c.label };
          return (
            <ToolbarFilter
              key={c.key}
              categoryName={category}
              labels={labels.map((l) => l.text)}
              deleteLabel={(_category, label) => labels.find((l) => l.text === label)?.remove()}
              deleteLabelGroup={() => change({ filters: state.filters.filter((f) => parseFilter(f).column !== c.key) })}
              showToolbarItem={c.key === key}
            >
              {control(c)}
            </ToolbarFilter>
          );
        })}
      </ToolbarGroup>
    </>
  );
};

/**
 * Any table of the registry, drawn from what the API says about it: its columns (which ones show
 * first, which sort, which filter and how), its rows and what could not be read. It holds no
 * knowledge of any one table.
 */
const GenericTable: FunctionComponent<GenericTableProps> = ({ table, data, state, onStateChange, onOpen, toolbarItems }) => {
  const { t } = useTranslation('plugin__virtlens');
  const columns = visibleColumns(table, state);
  const change = (next: Partial<TableState>) => onStateChange({ ...state, ...next, page: 1 });

  const [sortKey, sortDir] = state.sort.split(':');
  const activeIndex = columns.findIndex((c) => c.key === sortKey);

  const toggleColumn = (key: string) => {
    const shownKeys = columns.map((c) => c.key);
    const next = table.columns.map((c) => c.key).filter((k) => (k === key ? !shownKeys.includes(k) : shownKeys.includes(k)));
    if (next.length > 0) onStateChange({ ...state, columns: next });
  };

  const pagination = (variant?: 'bottom') => (
    <Pagination
      variant={variant}
      titles={{ paginationAriaLabel: variant === 'bottom' ? t('Pagination below the table') : t('Pagination above the table') }}
      isCompact={variant === undefined}
      itemCount={data.total}
      page={state.page}
      perPage={state.pageSize}
      perPageOptions={[...new Set([...PAGE_SIZES, state.pageSize])].sort((a, b) => a - b).map((n) => ({ title: String(n), value: n }))}
      onSetPage={(_e, page) => onStateChange({ ...state, page })}
      onPerPageSelect={(_e, perPage) => onStateChange({ ...state, pageSize: perPage, page: 1 })}
    />
  );

  const refused = data.state === 'not_installed' || data.state === 'refused';
  const hasNote = !refused && !!data.stateMessage;
  const filtered = state.q !== '' || state.filters.length > 0;
  const clearAll = () => change({ filters: [], q: '' });

  return (
    <div>
      {data.state === 'partial' && data.stateMessage && (
        <Alert id={NOTE_ID} variant="warning" isInline title={t('Not every cell could be filled')} style={GAP}>
          {data.stateMessage}
        </Alert>
      )}
      {data.state !== 'partial' && !refused && data.stateMessage && (
        <Alert id={NOTE_ID} variant="info" isInline title={t('Some of this table is not shown')} style={GAP}>
          {data.stateMessage}
        </Alert>
      )}
      {data.hints && data.hints.length > 0 && (
        <Alert variant="info" isInline title={t('Search hint')} style={GAP}>
          {data.hints.join(' ')}
        </Alert>
      )}
      <Toolbar clearAllFilters={clearAll} clearFiltersButtonText={t('Clear all filters')} collapseListedFiltersBreakpoint="md">
        <ToolbarContent>
          <Filters table={table} data={data} state={state} onStateChange={onStateChange} />
          <ToolbarGroup>
            <ToolbarItem>
              <CheckboxMenu label={t('Columns')} icon={<ColumnsIcon />}>
                {table.columns.map((c) => (
                  <SelectOption key={c.key} value={c.key} hasCheckbox isSelected={columns.some((s) => s.key === c.key)} onClick={() => toggleColumn(c.key)}>
                    {c.label}
                  </SelectOption>
                ))}
                <Divider component="li" />
                <SelectOption value="" isDisabled={state.columns === null} onClick={() => onStateChange({ ...state, columns: null })}>
                  {t('Restore default columns')}
                </SelectOption>
              </CheckboxMenu>
            </ToolbarItem>
            {toolbarItems && <ToolbarItem>{toolbarItems}</ToolbarItem>}
          </ToolbarGroup>
          <ToolbarItem variant="pagination" align={{ default: 'alignEnd' }}>
            {pagination()}
          </ToolbarItem>
        </ToolbarContent>
      </Toolbar>
      {refused ? (
        <EmptyState
          titleText={data.state === 'refused' ? t('You may not read this table') : t('This cluster does not have this table')}
          headingLevel="h3"
          icon={data.state === 'refused' ? LockIcon : CubesIcon}
        >
          <EmptyStateBody>{data.stateMessage}</EmptyStateBody>
        </EmptyState>
      ) : data.rows.length === 0 ? (
        <EmptyState titleText={data.unfilteredTotal === 0 && !filtered ? t('Nothing to show') : t('No rows match')} headingLevel="h3" icon={filtered ? SearchIcon : CubesIcon}>
          <EmptyStateBody>
            {data.unfilteredTotal === 0 && !filtered ? t('The cluster has no objects for this table.') : t('No rows match this search and these filters.')}
          </EmptyStateBody>
          {filtered && (
            <EmptyStateFooter>
              <EmptyStateActions>
                <Button variant="link" onClick={clearAll}>
                  {t('Clear the search and filters')}
                </Button>
              </EmptyStateActions>
            </EmptyStateFooter>
          )}
        </EmptyState>
      ) : (
        <>
          <TableBox watch={`${data.page}:${data.rows.length}:${columns.map((c) => c.key).join(',')}`}>
            {(fits) => (
              <Table aria-label={table.title} aria-describedby={hasNote ? NOTE_ID : undefined} variant="compact" isStickyHeader={fits}>
                <Thead>
                  <Tr>
                    {columns.map((c, index) => (
                      <Th
                        key={c.key}
                        tooltip={c.help}
                        modifier="nowrap"
                        sort={
                          c.sort
                            ? {
                                sortBy: { index: activeIndex, direction: sortDir === 'desc' ? 'desc' : 'asc' },
                                onSort: (_e, _i, direction) => change({ sort: `${c.key}:${direction}` }),
                                columnIndex: index,
                              }
                            : undefined
                        }
                      >
                        {c.label}
                      </Th>
                    ))}
                  </Tr>
                </Thead>
                <Tbody>
                  {data.rows.map((row) => (
                    <Tr key={row.id}>
                      {columns.map((c, index) => (
                        <Td key={c.key} dataLabel={c.label} modifier={ONE_LINE.has(c.type) ? 'nowrap' : undefined}>
                          <CellView column={c} table={table} row={row} onOpen={onOpen} truncate={cutAs(c, index)} />
                        </Td>
                      ))}
                    </Tr>
                  ))}
                </Tbody>
              </Table>
            )}
          </TableBox>
          {data.rows.length > BOTTOM_PAGINATION && pagination('bottom')}
        </>
      )}
    </div>
  );
};

export default GenericTable;
