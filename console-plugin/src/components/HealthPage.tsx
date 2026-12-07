import { useEffect, useState } from 'react';
import type { CSSProperties, FunctionComponent, MouseEvent } from 'react';
import { useTranslation } from 'react-i18next';
import { useHistory, useLocation } from 'react-router-dom';
import {
  Alert,
  DescriptionList,
  DescriptionListDescription,
  DescriptionListGroup,
  DescriptionListTerm,
  EmptyState,
  EmptyStateBody,
  FormSelect,
  FormSelectOption,
  Label,
  List,
  ListItem,
  Pagination,
  Spinner,
  ToggleGroup,
  ToggleGroupItem,
  Toolbar,
  ToolbarContent,
  ToolbarGroup,
  ToolbarItem,
  Truncate,
} from '@patternfly/react-core';
import { ExpandableRowContent, Table, Tbody, Td, Th, Thead, Tr } from '@patternfly/react-table';
import CheckCircleIcon from '@patternfly/react-icons/dist/js/icons/check-circle-icon';
import ExclamationTriangleIcon from '@patternfly/react-icons/dist/js/icons/exclamation-triangle-icon';
import SearchIcon from '@patternfly/react-icons/dist/js/icons/search-icon';
import { getHealth } from '../api/client';
import { HEALTH_PAGE } from '../catalogue';
import { useCatalogue } from '../useCatalogue';
import PageFrame from './PageFrame';
import TableBox from './TableBox';
import TableSkeleton from './TableSkeleton';
import type { Finding, Health, HealthFilters, Severity } from '../api/types';
import { webAddress } from '../format';
import { parseTableState, serializeTableState } from '../tableState';

const SEVERITIES: Severity[] = ['error', 'warning', 'info'];
const STATUS: Record<Severity, 'danger' | 'warning' | 'info'> = { error: 'danger', warning: 'warning', info: 'info' };
const PAGE_SIZES = [10, 25, 50, 100];
const BASE = HEALTH_PAGE;

// An object's name is cut, when the table runs out of room, to no fewer than 24 characters, the whole of it in a tooltip.
const nameWidth = (s: string) => ({ '--pf-v6-c-truncate--MinWidth': `${Math.min(24, [...s].length)}ch` }) as CSSProperties;

function parse(search: string): HealthFilters {
  const p = new URLSearchParams(search);
  const severity = p.get('severity');
  return { severity: SEVERITIES.includes(severity as Severity) ? (severity as Severity) : '', kind: p.get('kind') ?? '', ns: p.get('ns') ?? '' };
}

function serialize(f: HealthFilters): string {
  const p = new URLSearchParams();
  if (f.severity) p.set('severity', f.severity);
  if (f.kind) p.set('kind', f.kind);
  if (f.ns) p.set('ns', f.ns);
  return p.toString();
}

/** What the finding is about, as a person would say it: namespace/name, or the name alone for a cluster-wide object. */
const objectLabel = (f: Finding) => (f.namespace ? `${f.namespace}/${f.object}` : (f.object ?? ''));

/** The page of the plugin that shows the object's row, as the API's link names it. */
const rowPath = (link: NonNullable<Finding['link']>) => `/virtlens/${encodeURIComponent(link.table)}?${serializeTableState({ ...parseTableState(''), filters: link.filters })}`;

const SeverityLabel: FunctionComponent<{ value: Severity }> = ({ value }) => {
  const { t } = useTranslation('plugin__virtlens');
  const text = { error: t('Error'), warning: t('Warning'), info: t('Info') }[value];
  return (
    <Label status={STATUS[value]} isCompact>
      {text}
    </Label>
  );
};

const Details: FunctionComponent<{ finding: Finding; follow: (path: string) => (e: MouseEvent<HTMLAnchorElement>) => void }> = ({ finding, follow }) => {
  const { t } = useTranslation('plugin__virtlens');
  const doc = webAddress(finding.docUrl);
  return (
    <DescriptionList isHorizontal isCompact>
      <DescriptionListGroup>
        <DescriptionListTerm>{t('Impact')}</DescriptionListTerm>
        <DescriptionListDescription>{finding.impact}</DescriptionListDescription>
      </DescriptionListGroup>
      <DescriptionListGroup>
        <DescriptionListTerm>{t('Fix')}</DescriptionListTerm>
        <DescriptionListDescription>{finding.fix}</DescriptionListDescription>
      </DescriptionListGroup>
      {finding.related.length > 0 && (
        <DescriptionListGroup>
          <DescriptionListTerm>{t('Related')}</DescriptionListTerm>
          <DescriptionListDescription>
            <List isPlain>
              {finding.related.map((r) => (
                <ListItem key={`${r.kind}/${r.namespace}/${r.name}`}>{r.namespace ? `${r.namespace}/${r.name}` : r.name}</ListItem>
              ))}
            </List>
          </DescriptionListDescription>
        </DescriptionListGroup>
      )}
      {(doc || finding.link) && (
        <DescriptionListGroup>
          <DescriptionListTerm>{t('Read more')}</DescriptionListTerm>
          <DescriptionListDescription>
            {doc && (
              <a href={doc} target="_blank" rel="noopener noreferrer">
                {t('Documentation')}
              </a>
            )}
            {doc && finding.link && ' · '}
            {finding.link && (
              <a href={rowPath(finding.link)} onClick={follow(rowPath(finding.link))}>
                {t('Open {{object}} in its table', { object: objectLabel(finding) || t('the object') })}
              </a>
            )}
          </DescriptionListDescription>
        </DescriptionListGroup>
      )}
    </DescriptionList>
  );
};

type Loaded = { key: string; value?: Health; error?: string };

/**
 * The health findings: severity counts, filters and the findings, each row opening to its impact and
 * fix. What could not be checked is said above the table, and an empty list is never called clean
 * while something could not be checked.
 */
const HealthPage: FunctionComponent = () => {
  const { t } = useTranslation('plugin__virtlens');
  const history = useHistory();
  const location = useLocation();
  const filters = parse(location.search);
  const key = serialize(filters);
  const [result, setResult] = useState<Loaded | null>(null);
  const [page, setPage] = useState(1);
  const [perPage, setPerPage] = useState(25);
  const [open, setOpen] = useState<Set<string>>(new Set());

  useEffect(() => {
    let live = true;
    getHealth(parse(location.search)).then(
      (value) => live && setResult({ key, value }),
      (e: Error) => live && setResult({ key, error: e.message }),
    );
    return () => {
      live = false;
    };
    // The key says everything the request depends on.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key]);

  const change = (next: Partial<HealthFilters>) => {
    setPage(1);
    setOpen(new Set());
    const query = serialize({ ...filters, ...next });
    history.push(`${BASE}${query ? `?${query}` : ''}`);
  };
  const follow = (path: string) => (e: MouseEvent<HTMLAnchorElement>) => {
    if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    e.preventDefault();
    history.push(path);
  };

  const current = result?.key === key ? result : null;
  const health = current?.value ?? result?.value;
  const filtered = filters.severity !== '' || filters.kind !== '' || filters.ns !== '';

  const catalogue = useCatalogue();
  const severityName = { error: t('Error'), warning: t('Warning'), info: t('Info') };
  const pagination = (variant?: 'bottom') =>
    health && (
      <Pagination
        variant={variant}
        isCompact={variant === undefined}
        titles={{ paginationAriaLabel: variant === 'bottom' ? t('Pagination below the table') : t('Pagination above the table') }}
        itemCount={health.findings.length}
        page={page}
        perPage={perPage}
        perPageOptions={PAGE_SIZES.map((n) => ({ title: String(n), value: n }))}
        onSetPage={(_e, p) => setPage(p)}
        onPerPageSelect={(_e, n) => {
          setPerPage(n);
          setPage(1);
        }}
      />
    );

  return (
    <PageFrame
      help={{ page: 'virtlens-health' }}
      csv={null}
      groups={catalogue.groups}
      groupsError={catalogue.tables.state === 'error' ? catalogue.tables.error.message : undefined}
      current={HEALTH_PAGE}
      title={t('Health')}
    >
      {current?.error && (
        <Alert component="h3" variant="danger" isInline title={t('Could not read the findings')}>
          {current.error}
        </Alert>
      )}
      {!health && !current?.error && <TableSkeleton />}
      {health && (
        <div aria-busy={!current}>
          {health.notices.length > 0 && (
            <Alert component="h3" variant="warning" isInline title={t('Some checks could not tell')} style={{ marginBlockEnd: 'var(--pf-t--global--spacer--md)' }}>
              <List>
                {health.notices.map((n, i) => (
                  <ListItem key={`${i}-${n}`}>{n}</ListItem>
                ))}
              </List>
            </Alert>
          )}
          <Toolbar>
            <ToolbarContent>
              <ToolbarItem>
                <ToggleGroup aria-label={t('Severity')}>
                  <ToggleGroupItem
                    text={t('All ({{n}})', { n: health.counts.error + health.counts.warning + health.counts.info })}
                    buttonId="virtlens-severity-all"
                    isSelected={filters.severity === ''}
                    onChange={() => change({ severity: '' })}
                  />
                  {SEVERITIES.map((s) => (
                    <ToggleGroupItem
                      key={s}
                      text={t('{{severity}} ({{n}})', { severity: severityName[s], n: health.counts[s] })}
                      buttonId={`virtlens-severity-${s}`}
                      isSelected={filters.severity === s}
                      onChange={() => change({ severity: s })}
                    />
                  ))}
                </ToggleGroup>
              </ToolbarItem>
              <ToolbarGroup variant="filter-group">
                <ToolbarItem>
                  <FormSelect id="virtlens-health-kind" aria-label={t('Type')} value={filters.kind} onChange={(_e, v) => change({ kind: v })}>
                    <FormSelectOption value="" label={t('All types')} />
                    {health.kinds.map((k) => (
                      <FormSelectOption key={k} value={k} label={k} />
                    ))}
                  </FormSelect>
                </ToolbarItem>
                <ToolbarItem>
                  <FormSelect id="virtlens-health-ns" aria-label={t('Namespace')} value={filters.ns} onChange={(_e, v) => change({ ns: v })}>
                    <FormSelectOption value="" label={t('All namespaces')} />
                    {health.namespaces.map((n) => (
                      <FormSelectOption key={n} value={n} label={n} />
                    ))}
                  </FormSelect>
                </ToolbarItem>
              </ToolbarGroup>
              {!current && (
                <ToolbarItem alignSelf="center">
                  <Spinner size="md" aria-hidden="true" /> {t('Reading the findings again')}
                </ToolbarItem>
              )}
              {health.findings.length > 0 && (
                <ToolbarItem variant="pagination" align={{ default: 'alignEnd' }}>
                  {pagination()}
                </ToolbarItem>
              )}
            </ToolbarContent>
          </Toolbar>
          {health.findings.length === 0 ? (
            <EmptyState
              headingLevel="h3"
              titleText={filtered ? t('No findings match') : health.notices.length > 0 ? t('Some checks could not run') : t('No findings')}
              icon={filtered ? SearchIcon : health.notices.length > 0 ? ExclamationTriangleIcon : CheckCircleIcon}
              status={filtered ? undefined : health.notices.length > 0 ? 'warning' : 'success'}
            >
              <EmptyStateBody>
                {filtered
                  ? t('No findings match these filters.')
                  : health.notices.length > 0
                    ? t('No findings, but some checks could not tell (see above), so this is not a clean bill of health.')
                    : t('No findings: every check that could run found nothing.')}
              </EmptyStateBody>
            </EmptyState>
          ) : (
            <>
              <TableBox watch={`${page}:${perPage}:${key}:${open.size}`}>
                {(fits) => (
                  <Table aria-label={t('Findings')} variant="compact" isStickyHeader={fits} gridBreakPoint="grid-lg">
                    <Thead>
                      <Tr>
                        <Th screenReaderText={t('Details')} />
                        <Th modifier="nowrap">{t('Severity')}</Th>
                        <Th modifier="nowrap">{t('Check')}</Th>
                        <Th>{t('Object')}</Th>
                        <Th>{t('What')}</Th>
                      </Tr>
                    </Thead>
                    {health.findings.slice((page - 1) * perPage, page * perPage).map((f, i) => {
                      const expanded = open.has(f.id);
                      return (
                        <Tbody key={f.id} isExpanded={expanded}>
                          <Tr>
                            <Td
                              expand={{
                                rowIndex: i,
                                isExpanded: expanded,
                                onToggle: () => setOpen((was) => new Set(expanded ? [...was].filter((x) => x !== f.id) : [...was, f.id])),
                              }}
                            />
                            <Td dataLabel={t('Severity')} modifier="nowrap">
                              {/* A block around the label keeps it its own size when a narrow window stacks the row. */}
                              <div>
                                <SeverityLabel value={f.severity} />
                              </div>
                            </Td>
                            <Td dataLabel={t('Check')} modifier="nowrap">
                              {f.check}
                            </Td>
                            <Td dataLabel={t('Object')}>
                              {f.object && f.link ? (
                                <a href={rowPath(f.link)} onClick={follow(rowPath(f.link))}>
                                  <Truncate content={objectLabel(f)} style={nameWidth(objectLabel(f))} />
                                </a>
                              ) : (
                                f.object && <Truncate content={f.object} style={nameWidth(f.object)} />
                              )}
                            </Td>
                            <Td dataLabel={t('What')}>{f.message}</Td>
                          </Tr>
                          {expanded && (
                            <Tr isExpanded>
                              <Td colSpan={5}>
                                <ExpandableRowContent>
                                  <Details finding={f} follow={follow} />
                                </ExpandableRowContent>
                              </Td>
                            </Tr>
                          )}
                        </Tbody>
                      );
                    })}
                  </Table>
                )}
              </TableBox>
              {health.findings.slice((page - 1) * perPage, page * perPage).length > 10 && pagination('bottom')}
            </>
          )}
        </div>
      )}
    </PageFrame>
  );
};

export default HealthPage;
