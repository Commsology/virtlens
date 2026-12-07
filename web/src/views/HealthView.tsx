import {
  ContentSwitcher,
  DataTable,
  InlineLoading,
  InlineNotification,
  Link,
  Pagination,
  Select,
  SelectItem,
  Switch,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableExpandedRow,
  TableExpandHeader,
  TableExpandRow,
  TableHead,
  TableHeader,
  TableRow,
} from '@carbon/react';
import { useEffect, useState } from 'react';
import { api, type HealthFinding, type HealthResult } from '../api/client';
import { NOT_KNOWN, webAddress } from '../format';
import { navigate, onLinkClick, useLocation } from '../router';
import PageNotice from '../components/PageNotice';
import { linkOpens, objectLabel, rowHref, SEVERITY_LABELS as LABELS, SeverityLabel } from '../components/FindingParts';

type Severity = HealthFinding['severity'];
const SEVERITIES: Severity[] = ['error', 'warning', 'info'];
const PAGE_SIZES = [10, 25, 50, 100];

interface Filters {
  severity: Severity | '';
  kind: string;
  ns: string;
}

function parse(search: string): Filters {
  const p = new URLSearchParams(search);
  const severity = p.get('severity');
  return {
    severity: SEVERITIES.includes(severity as Severity) ? (severity as Severity) : '',
    kind: p.get('kind') ?? '',
    ns: p.get('ns') ?? '',
  };
}

function serialize(f: Filters): string {
  const p = new URLSearchParams();
  if (f.severity) p.set('severity', f.severity);
  if (f.kind) p.set('kind', f.kind);
  if (f.ns) p.set('ns', f.ns);
  return p.toString();
}

function Details({ f }: { f: HealthFinding }) {
  const label = objectLabel(f);
  return (
    <dl className="vl-specs vl-health-details">
      <div>
        <dt>Impact</dt>
        <dd>{f.impact}</dd>
      </div>
      <div>
        <dt>Fix</dt>
        <dd>{f.fix}</dd>
      </div>
      {f.related.length > 0 && (
        <div>
          <dt>Related</dt>
          <dd>
            <ul>
              {f.related.map((r) => (
                <li key={`${r.namespace}/${r.name}`}>{r.namespace ? `${r.namespace}/${r.name}` : r.name}</li>
              ))}
            </ul>
          </dd>
        </div>
      )}
      <div>
        <dt>Read more</dt>
        <dd>
          {webAddress(f.docUrl) ? (
            <Link href={f.docUrl} target="_blank" rel="noopener noreferrer">
              Documentation
            </Link>
          ) : (
            NOT_KNOWN
          )}
          {f.link && (
            <>
              {' · '}
              <Link href={rowHref(f.link)} onClick={(e: React.MouseEvent<HTMLElement>) => onLinkClick(e, rowHref(f.link!))}>
                {linkOpens(f.link, label)}
              </Link>
            </>
          )}
        </dd>
      </div>
    </dl>
  );
}

/**
 * The Health view: severity counts, filters and the findings, each row opening to
 * its impact and fix. What could not be checked is said above the table, and an
 * empty list is never called healthy while something could not be checked.
 */
export default function HealthView({ version = 0 }: { version?: number }) {
  const { search } = useLocation();
  const filters = parse(search);
  const [result, setResult] = useState<HealthResult | null>(null);
  const [failed, setFailed] = useState(false);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(25);
  const key = serialize(filters);

  useEffect(() => {
    const ctl = new AbortController();
    api
      .GET('/api/v1/health', {
        params: {
          query: {
            severity: filters.severity ? [filters.severity] : undefined,
            kind: filters.kind ? [filters.kind as 'vm'] : undefined,
            ns: filters.ns ? [filters.ns] : undefined,
          },
        },
        signal: ctl.signal,
      })
      .then(({ data }) => {
        if (ctl.signal.aborted) return;
        setFailed(!data);
        if (data) setResult(data);
      })
      .catch(() => !ctl.signal.aborted && setFailed(true));
    return () => ctl.abort();
    // The filters are read from key, which is their whole value.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key, version]);

  const change = (next: Partial<Filters>) => {
    setPage(1);
    const q = serialize({ ...filters, ...next });
    navigate(`/health${q ? `?${q}` : ''}`, { replace: true });
  };

  if (failed) {
    return <InlineNotification kind="error" lowContrast hideCloseButton role="alert" title="Could not read the findings" subtitle="Try again in a moment." />;
  }
  if (!result) return <InlineLoading description="Reading the findings…" />;

  const all = result.counts.error + result.counts.warning + result.counts.info;
  const selected = filters.severity ? SEVERITIES.indexOf(filters.severity) + 1 : 0;
  const shown = result.findings.slice((page - 1) * pageSize, page * pageSize);
  const switches = [
    <Switch key="all" name="all" text={`All (${all})`} />,
    ...SEVERITIES.map((s) => <Switch key={s} name={s} text={`${LABELS[s]} (${result.counts[s]})`} />),
  ];
  const headers = [
    { key: 'severity', header: 'Severity' },
    { key: 'check', header: 'Check' },
    { key: 'object', header: 'Object' },
    { key: 'message', header: 'What' },
  ];
  const byId = new Map(result.findings.map((f) => [f.id, f]));
  const rows = shown.map((f) => ({ id: f.id }));

  return (
    <div className="vl-health">
      {result.notices.length > 0 && (
        <PageNotice title="Some checks could not tell" summary={`${result.notices.length} ${result.notices.length === 1 ? 'thing was' : 'things were'} not checked in full.`} details={result.notices} />
      )}
      <ContentSwitcher
        className="vl-severity-switch"
        size="md"
        selectedIndex={selected}
        onChange={({ index }) => change({ severity: index ? SEVERITIES[Number(index) - 1] : '' })}
      >
        {switches}
      </ContentSwitcher>
      <div className="vl-health-filters">
        <Select id="health-kind" labelText="Type" size="md" value={filters.kind} onChange={(e) => change({ kind: e.target.value })}>
          <SelectItem value="" text="All types" />
          {result.kinds.map((k) => (
            <SelectItem key={k} value={k} text={k} />
          ))}
        </Select>
        <Select id="health-ns" labelText="Namespace" size="md" value={filters.ns} onChange={(e) => change({ ns: e.target.value })}>
          <SelectItem value="" text="All namespaces" />
          {result.namespaces.map((n) => (
            <SelectItem key={n} value={n} text={n} />
          ))}
        </Select>
      </div>
      {result.findings.length === 0 ? (
        <p className="vl-empty">
          {filters.severity || filters.kind || filters.ns
            ? 'No findings match these filters.'
            : result.notices.length > 0
              ? 'No findings, but some checks could not tell (see above), so this is not a clean bill of health.'
              : 'No findings: every check that could run found nothing.'}
        </p>
      ) : (
        <>
          <DataTable rows={rows} headers={headers}>
            {({ rows: rs, getHeaderProps, getRowProps, getTableProps, getExpandHeaderProps, getExpandedRowProps }) => (
              <TableContainer>
                <Table {...getTableProps()}>
                  <TableHead>
                    <TableRow>
                      <TableExpandHeader {...getExpandHeaderProps()} />
                      {headers.map((h) => (
                        <TableHeader {...getHeaderProps({ header: h })} key={h.key}>
                          {h.header}
                        </TableHeader>
                      ))}
                    </TableRow>
                  </TableHead>
                  <TableBody>
                    {rs.map((row) => {
                      const f = byId.get(row.id);
                      if (!f) return null; // a row of the table's last filters, until it catches up
                      return (
                        <ExpandableFinding key={row.id} rowProps={getRowProps({ row })} expandedProps={getExpandedRowProps({ row })} open={!!row.isExpanded} f={f} columns={headers.length + 1} />
                      );
                    })}
                  </TableBody>
                </Table>
              </TableContainer>
            )}
          </DataTable>
          <Pagination
            page={page}
            pageSize={pageSize}
            pageSizes={PAGE_SIZES}
            totalItems={result.findings.length}
            onChange={({ page: p, pageSize: s }) => {
              setPage(p);
              setPageSize(s);
            }}
          />
        </>
      )}
    </div>
  );
}

type ExpandProps = React.ComponentProps<typeof TableExpandRow>;

function ExpandableFinding({ rowProps, expandedProps, open, f, columns }: { rowProps: ExpandProps & { key?: string }; expandedProps: { id: string }; open: boolean; f: HealthFinding; columns: number }) {
  const { key: _key, ...props } = rowProps;
  void _key;
  return (
    <>
      <TableExpandRow {...props}>
        <TableCell>
          <SeverityLabel value={f.severity} />
        </TableCell>
        <TableCell>{f.check}</TableCell>
        <TableCell>
          {f.object && f.link ? (
            <Link href={rowHref(f.link)} onClick={(e: React.MouseEvent<HTMLElement>) => onLinkClick(e, rowHref(f.link!))}>
              {objectLabel(f)}
            </Link>
          ) : (
            (f.object ?? '')
          )}
        </TableCell>
        <TableCell>{f.message}</TableCell>
      </TableExpandRow>
      {open && (
        <TableExpandedRow colSpan={columns} id={expandedProps.id}>
          <Details f={f} />
        </TableExpandedRow>
      )}
    </>
  );
}
