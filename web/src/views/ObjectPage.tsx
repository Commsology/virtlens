import { InlineNotification, Link, SkeletonText, Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@carbon/react';
import { useEffect, useState } from 'react';
import { api, type Column, type HealthFinding, type Table as TableDef, type TableRows } from '../api/client';
import ConsoleLink from '../components/ConsoleLink';
import { JumpList, KeyFacts, PageGroup } from '../components/PageLayout';
import { FindingRows } from '../components/VMFindings';
import { formatCell, NOT_KNOWN, webAddress } from '../format';
import { onLinkClick } from '../router';
import PageNotice from '../components/PageNotice';
import { eqFilter, parseTableState, serializeTableState } from '../tableUrl';

export type ObjectKind = 'node' | 'storageClass';

interface Relation {
  /** The table that lists the related objects. */
  table: string;
  /** The column of that table that holds this object's name. */
  column: string;
  heading: string;
}

interface Kind {
  table: string;
  /** Columns of the table whose values head the page, in order. Only those the table has are shown. */
  headline: string[];
  none: string;
  relations: Relation[];
  setNote: (n: number) => string;
}

const KINDS: Record<ObjectKind, Kind> = {
  node: {
    table: 'nodes',
    headline: ['status', 'roles', 'vmCount', 'cpuUsage', 'memUsage', 'schedulableForVMs'],
    none: 'No such node.',
    relations: [{ table: 'vms', column: 'node', heading: 'Virtual machines on this node' }],
    setNote: (n) => ` Lists ${n} objects; this node is one of them.`,
  },
  storageClass: {
    table: 'storageClasses',
    headline: ['provisioner', 'default', 'pvcCount', 'capacity', 'used', 'free'],
    none: 'No such storage class.',
    relations: [
      { table: 'pvcs', column: 'storageClass', heading: 'PVCs of this class' },
      { table: 'dataVolumes', column: 'storageClass', heading: 'DataVolumes of this class' },
    ],
    setNote: (n) => ` Lists ${n} objects; this storage class is one of them.`,
  },
};

/** The column that holds the console address; it is shown as a link above the page, not as a row. */
const CONSOLE = 'console';

/** How many related rows are shown; the link opens the rest in the table. */
const SHOWN = 10;
/** How many columns of a related table are shown. */
const SHOWN_COLUMNS = 5;

function message(error: unknown, status?: number): string {
  if (error && typeof error === 'object' && 'error' in error && typeof error.error === 'string') return error.error;
  if (error instanceof Error) return error.message;
  return status ? `The server answered HTTP ${status}.` : 'The server could not be reached.';
}

type Cells = Record<string, string | number | null>;

/** One cell as text. A column that says another's count is a lower bound is shown with that count, as a plus sign. */
function cellText(c: Column, cells: Cells): string {
  const v = cells[c.key] ?? null;
  if (v === null) return NOT_KNOWN;
  const text = formatCell(v, c.type) || NOT_KNOWN;
  return c.lowerBoundColumn && cells[c.lowerBoundColumn] ? `${text}+` : text;
}

function Details({ def, cells }: { def: TableDef; cells: Cells }) {
  const bounds = new Set(def.columns.map((c) => c.lowerBoundColumn).filter((k): k is string => !!k));
  const shown = def.columns.filter((c) => !bounds.has(c.key) && c.key !== CONSOLE);
  const value = (c: Column) => cellText(c, cells);
  return (
    <section aria-label="Details" className="vl-block">
      <dl className="vl-facts">
        {shown.map((c) => (
          <div key={c.key}>
            <dt>{c.label}</dt>
            <dd>{value(c)}</dd>
          </div>
        ))}
      </dl>
    </section>
  );
}

function Related({ rel, name, defs }: { rel: Relation; name: string; defs: TableDef[] }) {
  const [data, setData] = useState<TableRows | null>(null);
  const [error, setError] = useState<string | null>(null);
  const def = defs.find((d) => d.id === rel.table);
  const filter = eqFilter(rel.column, name);

  useEffect(() => {
    const ctl = new AbortController();
    api
      .GET('/api/v1/tables/{id}', { params: { path: { id: rel.table }, query: { filter: [filter], pageSize: SHOWN } }, signal: ctl.signal })
      .then((res) => {
        if (ctl.signal.aborted) return;
        if (res.data) setData(res.data);
        else setError(message(res.error, res.response.status));
      })
      .catch((err) => !ctl.signal.aborted && setError(message(err)));
    return () => ctl.abort();
  }, [rel.table, filter]);

  const href = `/${rel.table}?${serializeTableState({ ...parseTableState(''), filters: [filter] })}`;
  const columns = (def?.columns ?? []).filter((c) => c.default && c.key !== rel.column).slice(0, SHOWN_COLUMNS);
  let body;
  if (error) body = <InlineNotification kind="error" lowContrast hideCloseButton title="Could not be loaded" subtitle={error} />;
  else if (!data) body = <SkeletonText />;
  else if (data.state && data.state !== 'ok' && data.state !== 'partial') body = <p>{data.stateMessage ?? 'This could not be read.'}</p>;
  else if (data.total === 0) body = <p>None.</p>;
  else
    body = (
      <>
        {data.state === 'partial' && data.stateMessage && <p className="vl-card-note">{data.stateMessage}</p>}
        <Table size="sm" aria-label={rel.heading}>
          <TableHead>
            <TableRow>
              {columns.map((c) => (
                <TableHeader key={c.key}>{c.label}</TableHeader>
              ))}
            </TableRow>
          </TableHead>
          <TableBody>
            {data.rows.map((r) => (
              <TableRow key={r.id}>
                {columns.map((c) => {
                  const v = r.cells[c.key] ?? null;
                  const text = formatCell(v as string | number | null, c.type) || NOT_KNOWN;
                  if (rel.table === 'vms' && c.key === 'name' && typeof v === 'string' && typeof r.cells.namespace === 'string') {
                    const to = `/vms/${encodeURIComponent(r.cells.namespace)}/${encodeURIComponent(v)}`;
                    return (
                      <TableCell key={c.key}>
                        <Link href={to} onClick={(e: React.MouseEvent<HTMLElement>) => onLinkClick(e, to)}>
                          {text}
                        </Link>
                      </TableCell>
                    );
                  }
                  return <TableCell key={c.key}>{text}</TableCell>;
                })}
              </TableRow>
            ))}
          </TableBody>
        </Table>
        <p>
          <Link href={href} onClick={(e: React.MouseEvent<HTMLElement>) => onLinkClick(e, href)}>
            Open all {data.total} in the {def?.title ?? rel.table} table
          </Link>
        </p>
      </>
    );
  return (
    <section aria-label={rel.heading} className="vl-block">
      {body}
    </section>
  );
}

interface FindingsRead {
  findings: HealthFinding[];
  notices: string[];
}

function FindingsBlock({ read, error, kind, setNote }: { read: FindingsRead | null; error: string | null; kind: ObjectKind; setNote: (n: number) => string }) {
  const noun = kind === 'node' ? 'node' : 'storage class';
  let body;
  if (error) body = <InlineNotification kind="error" lowContrast hideCloseButton title="Findings could not be loaded" subtitle={error} />;
  else if (!read) body = <SkeletonText />;
  else
    body = (
      <>
        {read.notices.length > 0 && (
          <PageNotice title="This list may be incomplete" summary={`${read.notices.length} ${read.notices.length === 1 ? 'thing was' : 'things were'} not checked in full.`} details={read.notices} />
        )}
        {read.findings.length > 0 ? (
          <FindingRows findings={read.findings} label={`Findings about this ${noun}`} note={setNote} />
        ) : (
          read.notices.length === 0 && <p>No findings were raised for this {noun}.</p>
        )}
      </>
    );
  return (
    <section aria-label="Findings" className="vl-block">
      {body}
    </section>
  );
}

interface Props {
  kind: ObjectKind;
  name: string;
  /** Changes when the data should be read again. */
  version?: number;
}

/**
 * One node or one storage class: its row of the table that lists it (every column of the registry,
 * so nothing is defined here), the objects that name it, and the findings about it.
 */
export default function ObjectPage({ kind, name, version = 0 }: Props) {
  const spec = KINDS[kind];
  const [defs, setDefs] = useState<TableDef[] | null>(null);
  const [rows, setRows] = useState<TableRows | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [findings, setFindings] = useState<FindingsRead | null>(null);
  const [findingsError, setFindingsError] = useState<string | null>(null);

  useEffect(() => {
    const ctl = new AbortController();
    Promise.all([
      api.GET('/api/v1/tables', { signal: ctl.signal }),
      api.GET('/api/v1/tables/{id}', { params: { path: { id: spec.table }, query: { filter: [eqFilter('name', name)], pageSize: 1 } }, signal: ctl.signal }),
    ])
      .then(([list, row]) => {
        if (ctl.signal.aborted) return;
        if (list.data && row.data) {
          setDefs(list.data.tables);
          setRows(row.data);
          setError(null);
        } else setError(message(list.error ?? row.error, (list.data ? row.response : list.response).status));
      })
      .catch((err) => !ctl.signal.aborted && setError(message(err)));
    return () => ctl.abort();
  }, [spec.table, name, version]);

  // The findings have their own error: a page whose findings cannot be read still shows the rest.
  useEffect(() => {
    const ctl = new AbortController();
    const done = (res: { data?: FindingsRead; error?: unknown; response: Response }) => {
      if (ctl.signal.aborted) return;
      if (res.data) {
        setFindings({ findings: res.data.findings, notices: res.data.notices });
        setFindingsError(null);
      } else setFindingsError(message(res.error, res.response.status));
    };
    const failed = (err: unknown) => !ctl.signal.aborted && setFindingsError(message(err));
    if (kind === 'node') api.GET('/api/v1/nodes/{name}/findings', { params: { path: { name } }, signal: ctl.signal }).then(done).catch(failed);
    else api.GET('/api/v1/storageclasses/{name}/findings', { params: { path: { name } }, signal: ctl.signal }).then(done).catch(failed);
    return () => ctl.abort();
  }, [kind, name, version]);

  if (error) return <InlineNotification kind="error" lowContrast hideCloseButton role="alert" title="Could not load the page" subtitle={error} />;
  if (!defs || !rows) return <SkeletonText paragraph lineCount={4} />;
  const def = defs.find((d) => d.id === spec.table);
  if (rows.state && rows.state !== 'ok' && rows.state !== 'partial') {
    return <InlineNotification kind="warning" lowContrast hideCloseButton title="This could not be read" subtitle={rows.stateMessage ?? ''} />;
  }
  const row = rows.rows[0];
  if (!def || !row) return <InlineNotification kind="info" lowContrast hideCloseButton title={spec.none} />;
  const headline = spec.headline.map((k) => def.columns.find((c) => c.key === k)).filter((c): c is Column => !!c);
  const nav = [
    { id: 'object-findings', label: 'Findings' },
    { id: 'object-details', label: 'Details' },
    ...spec.relations.map((rel) => ({ id: `object-related-${rel.table}`, label: rel.heading })),
  ];
  return (
    <div className="vl-vmpage">
      {def.columns.some((c) => c.key === CONSOLE) && (
        <div className="vl-vmpage-actions">
          <ConsoleLink url={webAddress(row.cells[CONSOLE])} />
        </div>
      )}
      {headline.length > 0 && <KeyFacts facts={headline.map((c) => [c.label, cellText(c, row.cells as Cells)])} />}
      <JumpList items={nav} />
      <PageGroup id="object-findings" title="Findings">
        <FindingsBlock read={findings} error={findingsError} kind={kind} setNote={spec.setNote} />
      </PageGroup>
      <PageGroup id="object-details" title="Details">
        <Details def={def} cells={row.cells as Cells} />
      </PageGroup>
      {spec.relations.map((rel) => (
        <PageGroup key={rel.table} id={`object-related-${rel.table}`} title={rel.heading}>
          <Related rel={rel} name={name} defs={defs} />
        </PageGroup>
      ))}
    </div>
  );
}
