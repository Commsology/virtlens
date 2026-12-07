import {
  Button,
  DataTable,
  DataTableSkeleton,
  InlineNotification,
  MultiSelect,
  Pagination,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableHeader,
  TableRow,
  TableToolbar,
  TableToolbarContent,
  TableToolbarSearch,
  Link,
  Tag,
} from '@carbon/react';
import { Download, View } from '@carbon/icons-react';
import { useEffect, useMemo, useRef, useState } from 'react';
import { downloadCsv } from '../api/export';
import { api, type Column, type Table as TableDef, type TableRows } from '../api/client';
import { formatBytes, formatCell, NOT_KNOWN, webAddress } from '../format';
import { navigate, onLinkClick, useLocation } from '../router';
import { useBelowLarge } from '../useBelowLarge';
import {
  DEFAULT_PAGE_SIZE,
  enumSelection,
  eqFilter,
  openVM,
  parseTableState,
  serializeTableState,
  withEnumFilter,
  withOpenVM,
  type TableState,
} from '../tableUrl';
import SavedViews from './SavedViews';
import ClusterNotes from './ClusterNotes';
import PageNotice from './PageNotice';
import VMDrawer from './VMDrawer';
import CellText, { isLong, NameText } from './CellText';
import TableScroll from './TableScroll';
import DiagnosticsButton, { DiagnosticsNote } from './DiagnosticsButton';
import type { ViewProblem } from '../api/views';

const PAGE_SIZES = [10, 25, 50, 100];

type Totals = NonNullable<TableRows['totals']>;

/** A group's size: the bytes that are known, with a count of the rows whose size is not. Never 0 for a size nobody knows. */
function groupSize(bytes: number | null, unknownSize: number): string {
  if (bytes === null) return unknownSize > 0 ? `not known for ${unknownSize}` : NOT_KNOWN;
  return unknownSize > 0 ? `${formatBytes(bytes)} (not known for ${unknownSize})` : formatBytes(bytes);
}

/** Totals of the rows that match the search and filters, one small table per grouping. */
function TotalsTables({ totals }: { totals: Totals }) {
  return (
    <section className="vl-totals" aria-label="Totals of the matching rows">
      <p className="cds--type-body-compact-01 vl-totals-note">
        Size is the size of the volumes; the space really freed can be smaller, because snapshots can share blocks with the volume. At most freed adds up the
        sizes of the orphans whose deletion frees space. Only orphans are counted.
      </p>
      {totals.map((t) => (
        <TableScroll key={t.key} title={`Totals by ${t.label}`}>
          <Table size="sm" aria-label={`Totals by ${t.label}`}>
            <TableHead>
              <TableRow>
                <TableHeader>{t.label}</TableHeader>
                <TableHeader>Rows</TableHeader>
                <TableHeader>Size</TableHeader>
                <TableHeader>At most freed</TableHeader>
              </TableRow>
            </TableHead>
            <TableBody>
              {t.groups.map((g) => (
                <TableRow key={g.value ?? ''}>
                  <TableCell>{g.value ?? 'Not known'}</TableCell>
                  <TableCell>{g.rows.toLocaleString('en-US')}</TableCell>
                  <TableCell>{groupSize(g.bytes, g.unknownSize)}</TableCell>
                  <TableCell>{g.freesBytes === null ? NOT_KNOWN : formatBytes(g.freesBytes)}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </TableScroll>
      ))}
    </section>
  );
}
const SEARCH_DELAY_MS = 250;

interface Choice {
  id: string;
  label: string;
}

const storageKey = (tableId: string) => `virtlens.columns.${tableId}`;

function savedColumns(tableId: string): string[] | null {
  try {
    const raw = localStorage.getItem(storageKey(tableId));
    const parsed: unknown = raw ? JSON.parse(raw) : null;
    return Array.isArray(parsed) && parsed.every((k) => typeof k === 'string') ? parsed : null;
  } catch {
    return null;
  }
}

function saveColumns(tableId: string, keys: string[]): void {
  try {
    localStorage.setItem(storageKey(tableId), JSON.stringify(keys));
  } catch {
    // Storage can be blocked; the choice is still in the URL.
  }
}

/** Columns to show: the URL's choice, else this browser's saved choice, else the defaults. Unknown keys are dropped. */
function visibleColumns(def: TableDef, chosen: string[] | null, saved: string[] | null): Column[] {
  for (const keys of [chosen, saved]) {
    const cols = (keys ?? []).flatMap((k) => def.columns.filter((c) => c.key === k));
    if (cols.length) return cols;
  }
  return def.columns.filter((c) => c.default);
}

function message(error: unknown, status?: number): string {
  if (error && typeof error === 'object' && 'error' in error && typeof error.error === 'string') return error.error;
  if (error instanceof Error) return error.message;
  return status ? `The server answered HTTP ${status}.` : 'The server could not be reached.';
}

/** version changes when the data should be read again; the view's own state is left alone. */
export default function InventoryTable({
  tableId,
  version = 0,
  user = '',
  onSignIn,
  stateShownAbove = false,
}: {
  tableId: string;
  version?: number;
  user?: string;
  onSignIn?: (cluster: string) => void;
  /** The page above already shows the table's own state message, so it is not shown a second time. */
  stateShownAbove?: boolean;
}) {
  const { pathname, search } = useLocation();
  const state = useMemo(() => parseTableState(search), [search]);
  const openId = tableId === 'vms' ? openVM(search) : null;
  const [def, setDef] = useState<TableDef | null>(null);
  const [data, setData] = useState<TableRows | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [notLoaded, setNotLoaded] = useState(false);
  const [exportError, setExportError] = useState<string | null>(null);
  const [exportLeft, setExportLeft] = useState<string[]>([]);
  const [viewProblems, setViewProblems] = useState<{ name: string; problems: ViewProblem[] } | null>(null);
  const [searchText, setSearchText] = useState(state.q);
  const belowLarge = useBelowLarge();
  const pushedQ = useRef(state.q);
  const searchTimer = useRef<ReturnType<typeof setTimeout>>(undefined);
  // The delayed search must act on the URL as it is when the delay ends, and a
  // search typed but not yet in the URL must not be lost by another change.
  const latest = useRef(state);
  const pendingQ = useRef<string | null>(null);
  useEffect(() => {
    latest.current = state;
  }, [state]);

  useEffect(() => {
    const ctl = new AbortController();
    api
      .GET('/api/v1/tables', { signal: ctl.signal })
      .then((res) => {
        const found = res.data?.tables.find((t) => t.id === tableId);
        if (found) setDef(found);
        else if (!ctl.signal.aborted) setError(message(res.error, res.response.status));
      })
      .catch((err) => !ctl.signal.aborted && setError(message(err)));
    return () => ctl.abort();
  }, [tableId]);

  // Columns are not part of the rows request: they only choose what to show.
  const rowsQuery = serializeTableState({ ...state, columns: null });
  useEffect(() => {
    const ctl = new AbortController();
    const s = parseTableState(rowsQuery);
    api
      .GET('/api/v1/tables/{id}', {
        params: {
          path: { id: tableId },
          query: {
            ...(s.q && { q: s.q }),
            ...(s.filters.length && { filter: s.filters }),
            ...(s.sort && { sort: s.sort }),
            page: s.page,
            pageSize: s.pageSize,
          },
        },
        signal: ctl.signal,
      })
      .then((res) => {
        if (ctl.signal.aborted) return;
        if (res.data) {
          setData(res.data);
          setError(null);
          setNotLoaded(false);
        } else if (res.response.status === 503) {
          setNotLoaded(true);
        } else {
          setError(message(res.error, res.response.status));
        }
      })
      .catch((err) => !ctl.signal.aborted && setError(message(err)));
    return () => ctl.abort();
  }, [tableId, rowsQuery, version]);

  // Follow the URL when something other than typing here changed it (Clear, back button).
  useEffect(() => {
    if (state.q !== pushedQ.current) {
      pushedQ.current = state.q;
      setSearchText(state.q);
    }
  }, [state.q]);

  useEffect(() => () => clearTimeout(searchTimer.current), []);

  // When the drawer closes, focus goes back to the VM name it was opened from.
  const wasOpen = useRef<string | null>(null);
  useEffect(() => {
    if (wasOpen.current && !openId) {
      const id = wasOpen.current;
      [...document.querySelectorAll<HTMLElement>('[data-vm-link]')].find((el) => el.dataset.vmLink === id)?.focus();
    }
    wasOpen.current = openId;
  }, [openId]);

  const columns = useMemo(() => {
    if (!def) return [];
    const shown = visibleColumns(def, state.columns, savedColumns(tableId));
    // Rows of several clusters always say which cluster they are from.
    const cluster = def.columns[0]?.key === 'cluster' ? def.columns[0] : null;
    return cluster && !shown.some((c) => c.key === 'cluster') ? [cluster, ...shown] : shown;
  }, [def, state.columns, tableId]);

  // Any change goes back to page 1 unless it names the page itself.
  const go = (next: Partial<TableState>) => {
    clearTimeout(searchTimer.current);
    const q = pendingQ.current ?? latest.current.q;
    pendingQ.current = null;
    pushedQ.current = q;
    const merged = { ...latest.current, q, page: 1, ...next };
    const qs = serializeTableState(merged);
    navigate(pathname + (qs ? `?${qs}` : ''));
  };

  const onSearch = (value: string) => {
    setSearchText(value);
    pendingQ.current = value;
    clearTimeout(searchTimer.current);
    searchTimer.current = setTimeout(() => go({}), SEARCH_DELAY_MS);
  };

  const showVM = (id: string | null) => {
    const qs = withOpenVM(latest.current, id);
    navigate(pathname + (qs ? `?${qs}` : ''));
  };

  const onSort = (key: string) => {
    const [current, dir] = state.sort.split(':');
    const next = current !== key ? `${key}:asc` : dir === 'desc' ? '' : `${key}:desc`;
    go({ sort: next });
  };

  const chooseColumns = (selected: Choice[]) => {
    if (!def || selected.length === 0) return;
    const keys = def.columns.filter((c) => selected.some((s) => s.id === c.key)).map((c) => c.key);
    saveColumns(tableId, keys);
    go({ columns: keys, page: state.page });
  };

  if (notLoaded && !data) {
    return (
      <InlineNotification
        kind="info"
        lowContrast
        hideCloseButton
        title="Inventory not loaded yet"
        subtitle="You are signed in, but VirtLens has not read this cluster yet, so there is nothing to show. This does not mean the cluster has no VMs."
      />
    );
  }
  if (error && !data) return <InlineNotification kind="error" lowContrast hideCloseButton role="alert" title="Could not load the table" subtitle={error} />;
  if (!def || !data) return <DataTableSkeleton columnCount={5} rowCount={6} showToolbar={false} aria-busy="true" />;

  // Rows read from several clusters at once: each row is about one cluster, which its cluster cell names.
  const across = data.clusters !== undefined;
  const columnChoices: Choice[] = def.columns.map((c) => ({ id: c.key, label: c.label }));
  const noun = def.title.toLowerCase();
  // The field has a row to itself below the large breakpoint, where the full hint would not fit in it.
  const searchPlaceholder = belowLarge ? `Search ${noun}` : `Search ${noun}, or use key:value and -key:value`;
  const unknownColumns = (state.columns ?? []).filter((k) => !def.columns.some((c) => c.key === k));
  const csvState: TableState = { ...state, page: 1, pageSize: DEFAULT_PAGE_SIZE, columns: columns.map((c) => c.key) };
  const csvHref = `/api/v1/tables/${tableId}.csv?${serializeTableState(csvState)}`;
  const filtered = state.q !== '' || state.filters.length > 0;
  const rows = data.rows.map((r) => ({ id: r.id, ...Object.fromEntries(columns.map((c) => [c.key, r.cells[c.key] ?? null])) }));
  const typeOf = (key: string) => columns.find((c) => c.key === key)?.type ?? 'string';
  // Where a link column's value leads: the target table, filtered to that value. A column whose rows
  // are about different kinds of object takes the target from the row's own kind, and a kind no table
  // lists leads nowhere.
  // A link from a row of an all-clusters table opens the cluster that row is from.
  const inCluster = (cells: Record<string, unknown>, join: '?' | '&') => (across && typeof cells.cluster === 'string' ? `${join}cluster=${encodeURIComponent(cells.cluster)}` : '');
  const linkTo = (key: string, value: string, cells: Record<string, unknown> = {}) => {
    const col = columns.find((c) => c.key === key);
    if (!col) return null;
    const namespace = cells.namespace;
    let target = col.linkTable && col.linkColumn ? { table: col.linkTable, namespaced: col.linkTable === 'vms' } : null;
    if (col.linkKindColumn) {
      const kind = cells[col.linkKindColumn];
      target = typeof kind === 'string' ? (col.linkKinds?.[kind] ?? null) : null;
    }
    if (!target) return null;
    // A VM has a page of its own; its namespace is in the same row.
    if (target.table === 'vms' && typeof namespace === 'string' && namespace) {
      return `/vms/${encodeURIComponent(namespace)}/${encodeURIComponent(value)}${inCluster(cells, '?')}`;
    }
    // A node and a storage class have a page of their own, named by the table and the name.
    if ((target.table === 'nodes' || target.table === 'storageClasses') && (col.linkColumn ?? 'name') === 'name') {
      return objectHref(target.table, value, cells);
    }
    const filters = [eqFilter(col.linkColumn ?? 'name', value)];
    if (col.linkKindColumn && target.namespaced && typeof namespace === 'string' && namespace) filters.unshift(eqFilter('namespace', namespace));
    return `/${target.table}?${serializeTableState({ ...parseTableState(''), filters })}${inCluster(cells, '&')}`;
  };
  // A count that is only a lower bound: the column names another whose cell says so, and whose help says why.
  const lowerBoundReason = (key: string, cells: Record<string, unknown> = {}) => {
    const via = def.columns.find((c) => c.key === key)?.lowerBoundColumn;
    if (!via || cells[via] === null || cells[via] === undefined) return null;
    return def.columns.find((c) => c.key === via)?.help ?? 'This count may be higher.';
  };
  // The page of a node or a storage class is /<table>/<name>.
  const objectHref = (table: string, name: string, cells?: Record<string, unknown>) => `/${table}/${encodeURIComponent(name)}${cells ? inCluster(cells, '?') : ''}`;
  // The page of a VM is /vms/<namespace>/<name>; in an all-clusters table the row id starts with the cluster, so it is built from the cells.
  const vmHref = (id: string, cells?: Record<string, unknown>) =>
    across && cells
      ? `/vms/${encodeURIComponent(String(cells.namespace))}/${encodeURIComponent(String(cells.name))}${inCluster(cells, '?')}`
      : `/vms/${id.split('/').map(encodeURIComponent).join('/')}`;
  // One long value makes every row of the table two lines tall, so the rows stay one height.
  const hasLong = data.rows.some((r) => columns.some((c) => (c.type === 'string' || c.type === 'link') && isLong(r.cells[c.key])));
  const pageSizes = [...new Set([...PAGE_SIZES, state.pageSize])].sort((a, b) => a - b);

  return (
    <div className="vl-table">
      {error && <InlineNotification kind="error" lowContrast hideCloseButton role="alert" title="Could not refresh the table" subtitle={error} />}
      {across && data.clusters && onSignIn && <ClusterNotes clusters={data.clusters} onSignIn={onSignIn} />}
      {!stateShownAbove && data.stateMessage && ((data.state === 'partial' && !across) || data.state === 'ok') && (
        <PageNotice
          kind={data.state === 'partial' ? 'warning' : 'info'}
          title={data.state === 'partial' ? 'Not every cell could be filled' : 'Some of this table is not shown'}
          details={[data.stateMessage]}
        />
      )}
      {exportLeft.length > 0 && (
        <InlineNotification kind="warning" lowContrast role="status" title="The file does not hold every cluster" subtitle={`Left out: ${exportLeft.join('; ')}.`} onCloseButtonClick={() => setExportLeft([])} />
      )}
      {exportError && <InlineNotification kind="error" lowContrast role="alert" title="Could not export" subtitle={exportError} onCloseButtonClick={() => setExportError(null)} />}
      {viewProblems && (
        <InlineNotification
          kind="warning"
          lowContrast
          role="alert"
          title={`The view "${viewProblems.name}" was not applied`}
          subtitle={viewProblems.problems.map((p) => p.message).join(' ')}
          onCloseButtonClick={() => setViewProblems(null)}
        />
      )}
      {unknownColumns.length > 0 && (
        <InlineNotification
          kind="warning"
          lowContrast
          hideCloseButton
          title="Columns this version does not have"
          subtitle={`The address names ${unknownColumns.length === 1 ? 'a column' : 'columns'} this table does not have, so ${unknownColumns.length === 1 ? 'it is' : 'they are'} not shown: ${unknownColumns.slice(0, 5).join(', ')}${unknownColumns.length > 5 ? ` and ${unknownColumns.length - 5} more` : ''}.`}
        />
      )}
      {data.hints && data.hints.length > 0 && <InlineNotification kind="info" lowContrast hideCloseButton title="Search hint" subtitle={data.hints.join(' ')} />}
      <div className="vl-table-filters">
        {def.columns
          .filter((c) => c.filter === 'enum' && (columns.some((v) => v.key === c.key) || enumSelection(state.filters, c.key).length > 0))
          .map((c) => {
            const selected = enumSelection(state.filters, c.key);
            const counts = data.facets[c.key] ?? {};
            const choices: Choice[] = [...new Set([...Object.keys(counts), ...selected])]
              .sort()
              .map((v) => ({ id: v, label: `${v} (${counts[v] ?? 0})` }));
            return (
              <MultiSelect<Choice>
                key={c.key}
                id={`filter-${c.key}`}
                titleText={c.label}
                label="Any"
                size="md"
                items={choices}
                itemToString={(item) => item?.label ?? ''}
                selectedItems={choices.filter((x) => selected.includes(x.id))}
                onChange={({ selectedItems }) => go({ filters: withEnumFilter(state.filters, c.key, (selectedItems ?? []).map((i) => i.id)) })}
              />
            );
          })}
        <MultiSelect<Choice>
          id="choose-columns"
          titleText="Columns"
          label="Columns"
          size="md"
          items={columnChoices}
          itemToString={(item) => item?.label ?? ''}
          selectedItems={columnChoices.filter((x) => columns.some((c) => c.key === x.id))}
          onChange={({ selectedItems }) => chooseColumns(selectedItems ?? [])}
        />
      </div>
      {data.total > 0 && data.totals && data.totals.length > 0 && <TotalsTables totals={data.totals} />}
      <DataTable rows={rows} headers={columns.map((c) => ({ key: c.key, header: c.label }))} isSortable>
        {({ rows: tableRows, headers, getHeaderProps, getRowProps, getTableProps, getTableContainerProps }) => (
          <TableContainer {...getTableContainerProps()}>
            <TableToolbar aria-label={`${def.title} toolbar`}>
              <TableToolbarContent>
                <TableToolbarSearch
                  persistent
                  labelText="Search"
                  placeholder={searchPlaceholder}
                  value={searchText}
                  onChange={(_, value) => onSearch(value ?? '')}
                  onClear={() => onSearch('')}
                />
                <SavedViews
                  tableId={tableId}
                  user={user}
                  currentState={() => ({ ...latest.current, q: pendingQ.current ?? latest.current.q })}
                  visibleColumns={columns.map((c) => c.key)}
                  onProblems={setViewProblems}
                />
                <Button
                  kind="ghost"
                  renderIcon={Download}
                  href={csvHref}
                  onClick={(e: React.MouseEvent) => {
                    // Fetch it here so a session that has ended is not saved as a file.
                    e.preventDefault();
                    setExportError(null);
                    setExportLeft([]);
                    downloadCsv(csvHref, `${tableId}.csv`).then(setExportLeft, (err: unknown) => setExportError(message(err)));
                  }}
                >
                  Export CSV
                </Button>
              </TableToolbarContent>
            </TableToolbar>
            <TableScroll title={def.title}>
            <Table {...getTableProps()} className={hasLong ? 'vl-rows-two-lines' : undefined}>
              <TableHead>
                <TableRow>
                  {headers.map((header) => {
                    const { key, ...props } = getHeaderProps({ header, isSortable: def.columns.find((c) => c.key === header.key)?.sort });
                    const [sortKey, dir] = state.sort.split(':');
                    const isSortHeader = sortKey === header.key;
                    return (
                      <TableHeader
                        key={key}
                        {...props}
                        isSortHeader={isSortHeader}
                        sortDirection={isSortHeader ? (dir === 'desc' ? 'DESC' : 'ASC') : 'NONE'}
                        onClick={() => onSort(header.key)}
                      >
                        {header.header}
                      </TableHeader>
                    );
                  })}
                </TableRow>
              </TableHead>
              <TableBody>
                {tableRows.length === 0 && (
                  <TableRow>
                    <TableCell colSpan={headers.length}>
                      {data.state && data.state !== 'ok' && data.state !== 'partial' ? (
                        <p>{data.stateMessage}</p>
                      ) : data.unfilteredTotal === 0 ? (
                        <p>{`There are no ${noun} in ${across ? 'these clusters' : 'this cluster'}.`}</p>
                      ) : (
                        <>
                          <p>{`No ${noun} match the current search and filters.`}</p>
                          {filtered && (
                            <Button kind="tertiary" size="sm" onClick={() => go({ q: '', filters: [] })}>
                              Clear search and filters
                            </Button>
                          )}
                        </>
                      )}
                    </TableCell>
                  </TableRow>
                )}
                {tableRows.map((row) => {
                  const { key, ...rowProps } = getRowProps({ row });
                  const isVM = tableId === 'vms';
                  const rowCells = data.rows.find((r) => r.id === row.id)?.cells;
                  return (
                    <TableRow key={key} {...rowProps} className={isVM && !across ? 'vl-clickable-row' : undefined} onClick={isVM && !across ? () => showVM(row.id) : undefined}>
                      {row.cells.map((cell) => {
                        const type = typeOf(cell.info.header);
                        return (
                          <TableCell key={cell.id}>
                            {type === 'badge' && cell.value !== null ? (
                              <Tag type="gray" size="md">
                                {String(cell.value)}
                              </Tag>
                            ) : type === 'link' && cell.value !== null && linkTo(cell.info.header, String(cell.value), rowCells) ? (
                              <Link className="vl-cell-name" title={String(cell.value)} href={linkTo(cell.info.header, String(cell.value), rowCells)!} onClick={(e: React.MouseEvent<HTMLElement>) => {
                                  e.stopPropagation();
                                  onLinkClick(e, linkTo(cell.info.header, String(cell.value), rowCells)!);
                                }}>
                                {String(cell.value)}
                              </Link>
                            ) : type === 'url' && webAddress(cell.value) ? (
                              <Link
                                href={webAddress(cell.value)!}
                                target="_blank"
                                rel="noopener noreferrer"
                                aria-label={`Open ${data.rows.find((r) => r.id === row.id)?.cells.name ?? row.id} in the OpenShift console`}
                                onClick={(e: React.MouseEvent) => e.stopPropagation()}
                              >
                                Open
                              </Link>
                            ) : tableId === 'vms' && cell.info.header === 'name' && typeof cell.value === 'string' ? (
                              <span className="vl-vm-name">
                                <Link
                                  className="vl-cell-name"
                                  title={cell.value}
                                  href={vmHref(row.id, rowCells)}
                                  onClick={(e: React.MouseEvent<HTMLElement>) => {
                                    e.stopPropagation();
                                    onLinkClick(e, vmHref(row.id, rowCells));
                                  }}
                                >
                                  {cell.value}
                                </Link>
                                {!across && <Button
                                  kind="ghost"
                                  size="sm"
                                  renderIcon={View}
                                  iconDescription=""
                                  aria-label={`Quick view of ${cell.value}`}
                                  title={`Quick view of ${cell.value}`}
                                  data-vm-link={row.id}
                                  onClick={(e: React.MouseEvent) => {
                                    e.stopPropagation();
                                    showVM(row.id);
                                  }}
                                />}
                              </span>
                            ) : (tableId === 'nodes' || tableId === 'storageClasses') && cell.info.header === 'name' && typeof cell.value === 'string' && !(tableId === 'nodes' && !across) ? (
                              <Link
                                className="vl-cell-name"
                                title={cell.value}
                                href={objectHref(tableId, cell.value, rowCells)}
                                onClick={(e: React.MouseEvent<HTMLElement>) => onLinkClick(e, objectHref(tableId, cell.value as string, rowCells))}
                              >
                                {cell.value}
                              </Link>
                            ) : tableId === 'nodes' && !across && cell.info.header === 'name' && typeof cell.value === 'string' ? (
                              <span className="vl-vm-name">
                                <Link
                                  className="vl-cell-name"
                                  title={cell.value}
                                  href={objectHref(tableId, cell.value, rowCells)}
                                  onClick={(e: React.MouseEvent<HTMLElement>) => onLinkClick(e, objectHref(tableId, cell.value as string, rowCells))}
                                >
                                  {cell.value}
                                </Link>
                                <DiagnosticsButton
                                  url={`/api/v1/nodes/${encodeURIComponent(cell.value)}/diagnostics`}
                                  fileName={`virtlens-diagnostics-node-${cell.value}.tar.gz`}
                                  label={`Download diagnostics of ${cell.value}`}
                                  iconOnly
                                />
                              </span>
                            ) : cell.value !== null && lowerBoundReason(cell.info.header, rowCells) ? (
                              <span title={lowerBoundReason(cell.info.header, rowCells)!}>{formatCell(cell.value as string | number, type)}+</span>
                            ) : type === 'string' && typeof cell.value === 'string' && cell.value !== '' ? (
                              cell.info.header === 'name' ? <NameText value={cell.value} /> : <CellText value={cell.value} />
                            ) : (
                              formatCell(cell.value as string | number | null, type) || NOT_KNOWN
                            )}
                          </TableCell>
                        );
                      })}
                    </TableRow>
                  );
                })}
              </TableBody>
            </Table>
            </TableScroll>
          </TableContainer>
        )}
      </DataTable>
      {tableId === 'nodes' && !across && data.rows.length > 0 && <DiagnosticsNote />}
      {openId && <VMDrawer vmId={openId} def={def} version={version} onClose={() => showVM(null)} />}
      {data.total > 0 && (
        <Pagination
          page={state.page}
          pageSize={state.pageSize}
          pageSizes={pageSizes}
          totalItems={data.total}
          onChange={({ page, pageSize }) => go({ page: pageSize !== state.pageSize ? 1 : page, pageSize })}
        />
      )}
    </div>
  );
}
