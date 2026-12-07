import { useEffect, useState } from 'react';
import type { FunctionComponent } from 'react';
import { useTranslation } from 'react-i18next';
import { useLocation } from 'react-router-dom';
import {
  ActionList,
  ActionListItem,
  Alert,
  Button,
  Card,
  CardBody,
  CardHeader,
  CardTitle,
  Content,
  EmptyState,
  EmptyStateBody,
  Flex,
  FlexItem,
  Form,
  FormGroup,
  FormHelperText,
  Gallery,
  GalleryItem,
  Grid,
  GridItem,
  HelperText,
  HelperTextItem,
  Stack,
  StackItem,
  TextInput,
  Title,
} from '@patternfly/react-core';
import { Table, Tbody, Td, Th, Thead, Tr } from '@patternfly/react-table';
import SearchIcon from '@patternfly/react-icons/dist/js/icons/search-icon';
import { getReport } from '../api/client';
import type { Amounts, CurrencyRule, RateInputs, Report, ReportCard, ReportEntry, TableDef } from '../api/types';
import { itemPath, REPORTS_PAGE, TABLES_PAGE } from '../catalogue';
import { formatCell, NOT_KNOWN } from '../format';
import { currencyProblem, keepRates, loadRates, NO_RATES } from '../rates';
import { useCatalogue } from '../useCatalogue';
import { useFollow } from '../useFollow';
import { useUserKey } from '../user';
import PageFrame from './PageFrame';
import TableSkeleton from './TableSkeleton';
import TableView, { csvOffer } from './TableView';

const BASE = REPORTS_PAGE;

// A rate field is as wide as its label, so the four sit on one line where there is room, the inputs level.
const FIELD = { flex: '0 1 16rem' };

// Text that explains rather than states: a note under a figure, the reason one is not known.
const SUBTLE = { color: 'var(--pf-t--global--text--color--subtle)' };

/** The id after the page's base in the address, or null when there is none. */
function reportIdOf(pathname: string): string | null {
  const rest = pathname.startsWith(BASE) ? pathname.slice(BASE.length).replace(/^\/+/, '') : '';
  if (rest === '') return null;
  const first = rest.split('/')[0];
  try {
    return decodeURIComponent(first);
  } catch {
    // Not a valid percent sequence: no report has such a name, and the page says so.
    return first;
  }
}

const NotKnown: FunctionComponent = () => {
  const { t } = useTranslation('plugin__virtlens');
  return (
    <span>
      <span aria-hidden="true">{NOT_KNOWN}</span>
      <span className="pf-v6-screen-reader">{t('Not known')}</span>
    </span>
  );
};

const CardView: FunctionComponent<{ card: ReportCard }> = ({ card }) => {
  const { t } = useTranslation('plugin__virtlens');
  const known = card.value !== null && card.value !== undefined;
  return (
    <Card isCompact isFullHeight>
      <CardHeader>
        <Title headingLevel="h3" size="md">
          {card.label}
        </Title>
      </CardHeader>
      <CardBody>
        <Content component="p" style={{ fontSize: 'var(--pf-t--global--font--size--3xl)', fontWeight: 'var(--pf-t--global--font--weight--heading--default)', lineHeight: 1.2 }}>
          {known ? formatCell(card.value, card.unit === 'bytes' ? 'bytes' : 'int') : <span aria-hidden="true">{NOT_KNOWN}</span>}
        </Content>
        {!known && (
          <Content component="p" style={SUBTLE}>
            <strong>{t('Not known.')}</strong> {card.reason}
          </Content>
        )}
        {card.note && (
          <Content component="p" style={SUBTLE}>
            {card.note}
          </Content>
        )}
      </CardBody>
    </Card>
  );
};

const money = (v: number | null | undefined, currency: string) =>
  v === null || v === undefined ? null : `${v.toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 })}${currency ? ` ${currency}` : ''}`;

const Money: FunctionComponent<{ value: number | null | undefined; currency: string }> = ({ value, currency }) => <>{money(value, currency) ?? <NotKnown />}</>;

const AmountsView: FunctionComponent<{ amounts: Amounts }> = ({ amounts }) => {
  const { t } = useTranslation('plugin__virtlens');
  return (
    <Card component="section" aria-label={t('Estimated monthly amounts')}>
      <CardHeader>
        <CardTitle component="h3">{t('Estimated monthly amounts')}</CardTitle>
      </CardHeader>
      <CardBody>
      <Content component="p" style={SUBTLE}>
        {amounts.note}
      </Content>
      <Table variant="compact" aria-label={t('Estimated monthly amounts by namespace')}>
        <Thead>
          <Tr>
            <Th>{t('Namespace')}</Th>
            <Th>{t('vCPUs')}</Th>
            <Th>{t('Memory')}</Th>
            <Th>{t('Storage')}</Th>
            <Th>{t('Total')}</Th>
          </Tr>
        </Thead>
        <Tbody>
          {amounts.rows.map((r, i) => (
            <Tr key={`${i}-${r.namespace}`}>
              <Td dataLabel={t('Namespace')}>{r.namespace}</Td>
              <Td dataLabel={t('vCPUs')}>
                <Money value={r.vcpu} currency={amounts.currency} />
              </Td>
              <Td dataLabel={t('Memory')}>
                <Money value={r.memory} currency={amounts.currency} />
              </Td>
              <Td dataLabel={t('Storage')}>
                <Money value={r.storage} currency={amounts.currency} />
              </Td>
              <Td dataLabel={t('Total')}>
                <Money value={r.total} currency={amounts.currency} />
              </Td>
            </Tr>
          ))}
          <Tr>
            <Td dataLabel={t('Namespace')}>
              <strong>{t('Total')}</strong>
            </Td>
            <Td />
            <Td />
            <Td />
            <Td dataLabel={t('Total')}>
              <strong>
                <Money value={amounts.total} currency={amounts.currency} />
              </strong>
            </Td>
          </Tr>
        </Tbody>
      </Table>
      </CardBody>
    </Card>
  );
};

type RateKey = Exclude<keyof RateInputs, 'currency'>;

/** The rates that are numbers: every field of the rates but the currency, which is a label. */
const RATE_KEYS = Object.keys(NO_RATES).filter((k) => k !== 'currency') as RateKey[];

const isRate = (v: string) => v === '' || /^\d+(\.\d+)?$/.test(v);

interface RateFormProps {
  inputs: RateInputs;
  rule: CurrencyRule | undefined;
  onChange: (next: RateInputs) => void;
  onApply: () => void;
  onClear: () => void;
  invalid: boolean;
  remembered: boolean;
}

const RateForm: FunctionComponent<RateFormProps> = ({ inputs, rule, onChange, onApply, onClear, invalid, remembered }) => {
  const { t } = useTranslation('plugin__virtlens');
  const labels: Record<RateKey, string> = {
    vcpu: t('Rate per vCPU per month'),
    memory: t('Rate per GiB of memory per month'),
    storage: t('Rate per GiB of storage per month'),
  };
  const fields = RATE_KEYS.map((key) => ({ key, label: labels[key] }));
  return (
    <Card component="section" aria-label={t('Rates')}>
      <CardHeader>
        <CardTitle component="h3">{t('Unit rates')}</CardTitle>
      </CardHeader>
      <CardBody>
      <Content component="p" style={SUBTLE}>
        {remembered
          ? t('Optional. Rates are kept in this browser, for your user only. The currency is a label: nothing is converted, and the amounts are an estimate, not a bill.')
          : t('Optional. VirtLens cannot tell who is signed in, so rates are kept for this visit only. The currency is a label: nothing is converted, and the amounts are an estimate, not a bill.')}
      </Content>
      <Form
        aria-label={t('Unit rates')}
        onSubmit={(e) => {
          e.preventDefault();
          onApply();
        }}
      >
        <Flex columnGap={{ default: 'columnGapLg' }} rowGap={{ default: 'rowGapMd' }} alignItems={{ default: 'alignItemsFlexEnd' }}>
        <FlexItem style={FIELD}>
        <FormGroup label={t('Currency label')} fieldId="virtlens-rate-currency">
          <TextInput
            id="virtlens-rate-currency"
            value={inputs.currency}
            maxLength={rule?.maxLength}
            validated={currencyProblem(rule, inputs.currency) ? 'error' : 'default'}
            onChange={(_e, v) => onChange({ ...inputs, currency: v })}
          />
          {currencyProblem(rule, inputs.currency) && (
            <FormHelperText>
              <HelperText>
                <HelperTextItem variant="error">{currencyProblem(rule, inputs.currency)}</HelperTextItem>
              </HelperText>
            </FormHelperText>
          )}
        </FormGroup>
        </FlexItem>
        {fields.map((f) => {
          const bad = invalid && !isRate(inputs[f.key]);
          return (
            <FlexItem key={f.key} style={FIELD}>
            <FormGroup label={f.label} fieldId={`virtlens-rate-${f.key}`}>
              <TextInput id={`virtlens-rate-${f.key}`} inputMode="decimal" value={inputs[f.key]} validated={bad ? 'error' : 'default'} onChange={(_e, v) => onChange({ ...inputs, [f.key]: v })} />
              {bad && (
                <FormHelperText>
                  <HelperText>
                    <HelperTextItem variant="error">{t('A rate is a number of zero or more.')}</HelperTextItem>
                  </HelperText>
                </FormHelperText>
              )}
            </FormGroup>
            </FlexItem>
          );
        })}
        </Flex>
        <ActionList>
          <ActionListItem>
            <Button type="submit" variant="primary">
              {t('Apply rates')}
            </Button>
          </ActionListItem>
          <ActionListItem>
            <Button type="button" variant="secondary" onClick={onClear}>
              {t('Clear rates')}
            </Button>
          </ActionListItem>
        </ActionList>
      </Form>
      </CardBody>
    </Card>
  );
};

type Source = 'none' | 'stored' | 'typed';

/** A report as the API describes it: its notes, sentences, cards, lists, thresholds and rates, then its own table. */
interface ReportViewProps {
  entry: ReportEntry;
  /** The report's own table, once the list of tables is read; undefined while it is read or when it has none. */
  table: TableDef | undefined;
  /** Whether the list of tables has been read (or failed), and why it failed. */
  tablesRead: boolean;
  tablesError?: string;
}

const ReportView: FunctionComponent<ReportViewProps> = ({ entry, table, tablesRead, tablesError }) => {
  const { t } = useTranslation('plugin__virtlens');
  const follow = useFollow();
  const user = useUserKey();
  const [applied, setApplied] = useState<{ rates: RateInputs; source: Source }>({ rates: NO_RATES, source: 'none' });
  const [inputs, setInputs] = useState<RateInputs>(NO_RATES);
  const [invalid, setInvalid] = useState(false);
  const [report, setReport] = useState<Report | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let live = true;
    getReport(entry.id, applied.rates).then(
      (value) => {
        if (!live) return;
        setReport(value);
        setError(null);
        // Rates this person typed or kept are remembered once the back end has accepted them.
        if (value.rates !== undefined && applied.source !== 'none') keepRates(user, applied.rates);
        // A report that takes rates says so in an answer that carries none; the rates this user
        // kept are then asked for once. The user may become known only after the first answer, which
        // asks again (the user is a dependency of this request).
        if (value.rates !== undefined && applied.source === 'none') {
          const stored = loadRates(user);
          if (Object.values(stored).some((v) => v !== '')) {
            setInputs(stored);
            setApplied({ rates: stored, source: 'stored' });
          }
        }
      },
      (e: Error & { status?: number }) => {
        if (!live) return;
        setError(e.message);
        // Rates kept from an earlier visit that the back end now refuses must not keep the report from opening.
        if (applied.source === 'stored' && e.status === 400) {
          keepRates(user, NO_RATES);
          setInputs(NO_RATES);
          setApplied({ rates: NO_RATES, source: 'none' });
        }
      },
    );
    return () => {
      live = false;
    };
    // The request depends on the report and the rates applied; the user, once known, asks again.
  }, [entry.id, applied, user]);

  const apply = () => {
    const bad = !RATE_KEYS.every((k) => isRate(inputs[k])) || currencyProblem(report?.rates?.currencyRule, inputs.currency) !== '';
    setInvalid(bad);
    if (!bad) setApplied({ rates: inputs, source: 'typed' });
  };
  const clear = () => {
    setInvalid(false);
    setInputs(NO_RATES);
    keepRates(user, NO_RATES);
    setApplied({ rates: NO_RATES, source: 'none' });
  };

  if (!report) {
    return error ? (
      <Alert component="h3" variant="danger" isInline title={t('Could not read the report')}>
        {error}
      </Alert>
    ) : (
      <TableSkeleton rows={4} />
    );
  }

  const facts = report.thresholds.length > 0 || report.summary.lists.length > 0;

  return (
    <Stack hasGutter>
      {error && (
        <Alert component="h3" variant="danger" isInline title={t('Could not read the report')}>
          {error}
        </Alert>
      )}
      {report.scope && (
        <Alert component="h3" variant="info" isInline title={t('Your view')}>
          {report.scope}
        </Alert>
      )}
      {report.notes.map((n, i) => (
        <Alert component="h3" key={`${i}-${n}`} variant="info" isInline title={t('Note')}>
          {n}
        </Alert>
      ))}
      {report.sentences && report.sentences.length > 0 && (
        <Content style={{ maxWidth: '80ch' }}>
          {report.sentences.map((s, i) => (
            <p key={`${i}-${s}`}>{s}</p>
          ))}
        </Content>
      )}
      <section aria-label={t('Summary')}>
        <Gallery hasGutter component="ul" aria-label={t('Summary')} minWidths={{ default: '14rem' }}>
          {report.summary.cards.map((c, i) => (
            <GalleryItem key={`${i}-${c.id}`} component="li">
              <CardView card={c} />
            </GalleryItem>
          ))}
        </Gallery>
      </section>
      {facts && (
        <Grid hasGutter xl={6}>
          {report.thresholds.length > 0 && (
            <GridItem xl={12}>
              <Card component="section" aria-label={t("VirtLens's own thresholds")} isFullHeight>
                <CardHeader>
                  <CardTitle component="h3">{t("VirtLens's own thresholds")}</CardTitle>
                </CardHeader>
                <CardBody>
                  {report.thresholdsNote && (
                    <Content component="p" style={SUBTLE}>
                      {report.thresholdsNote}
                    </Content>
                  )}
                  <Table variant="compact" aria-label={t('Thresholds')}>
                    <Thead>
                      <Tr>
                        <Th modifier="wrap" width={50}>
                          {t('Line')}
                        </Th>
                        <Th modifier="nowrap">{t('Value')}</Th>
                        <Th modifier="wrap">{t('Set with')}</Th>
                      </Tr>
                    </Thead>
                    <Tbody>
                      {report.thresholds.map((x, i) => (
                        <Tr key={`${i}-${x.key}`}>
                          <Td dataLabel={t('Line')}>{x.label}</Td>
                          <Td dataLabel={t('Value')} modifier="nowrap">{`${x.value} ${x.unit}`}</Td>
                          <Td dataLabel={t('Set with')} modifier="nowrap">
                            <code>{x.flag}</code>
                          </Td>
                        </Tr>
                      ))}
                    </Tbody>
                  </Table>
                </CardBody>
              </Card>
            </GridItem>
          )}
          {report.summary.lists.map((l, i) => (
            <GridItem key={`${i}-${l.id}`}>
              <Card component="section" aria-label={l.title} isFullHeight>
                <CardHeader>
                  <CardTitle component="h3">{l.title}</CardTitle>
                </CardHeader>
                <CardBody>
                  {l.reason && (
                    <Content component="p" data-testid={`list-${l.id}-reason`} style={SUBTLE}>
                      <strong>{t('Not known.')}</strong> {l.reason}
                    </Content>
                  )}
                  <Table variant="compact" aria-label={l.title}>
                    <Tbody>
                      {l.rows.map((r, j) => (
                        <Tr key={`${j}-${r.label}`}>
                          <Td dataLabel={l.title}>{r.label}</Td>
                          <Td modifier="nowrap" style={{ textAlign: 'end' }}>
                            {r.value.toLocaleString('en-US')}
                          </Td>
                        </Tr>
                      ))}
                    </Tbody>
                  </Table>
                </CardBody>
              </Card>
            </GridItem>
          ))}
        </Grid>
      )}
      {report.rates !== undefined && (
        <RateForm inputs={inputs} rule={report.rates?.currencyRule} onChange={setInputs} onApply={apply} onClear={clear} invalid={invalid} remembered={user !== null} />
      )}
      {report.amounts && <AmountsView amounts={report.amounts} />}
      {report.related && report.related.length > 0 && (
        <section aria-label={t('Related tables')}>
          <Flex columnGap={{ default: 'columnGapMd' }} alignItems={{ default: 'alignItemsBaseline' }}>
            <Title headingLevel="h3" size="md">
              {t('Related tables')}
            </Title>
            {report.related.map((r) => {
              const path = `${TABLES_PAGE}/${encodeURIComponent(r.id)}`;
              return (
                <Button key={r.id} variant="link" isInline component="a" href={path} onClick={follow(path)}>
                  {r.title}
                </Button>
              );
            })}
          </Flex>
        </section>
      )}
      <StackItem>
        {!tablesRead && <TableSkeleton />}
        {table && <TableView key={table.id} table={table} />}
        {tablesRead && !table && (
          <Alert component="h3" variant="warning" isInline title={t('The rows of this report could not be shown')}>
            {tablesError ?? t('The list of tables has no table for this report.')}
          </Alert>
        )}
      </StackItem>
    </Stack>
  );
};

/** The reports page: every report the API lists, one at a time, chosen in the same chooser as the tables. */
const ReportsPage: FunctionComponent = () => {
  const { t } = useTranslation('plugin__virtlens');
  const location = useLocation();
  const catalogue = useCatalogue();
  const { reports, tables } = catalogue;

  const wanted = reportIdOf(location.pathname);
  const list = reports.state === 'ok' ? reports.value : [];
  const entry = wanted === null ? list[0] : list.find((x) => x.id === wanted);
  const table = tables.state === 'ok' && entry ? tables.value.tables.find((x) => x.id === entry.id) : undefined;

  return (
    <PageFrame
      help={{ page: 'virtlens-reports', report: entry?.id }}
      csv={table ? csvOffer(table, location.search) : null}
      groups={catalogue.groups}
      groupsError={tables.state === 'error' ? tables.error.message : undefined}
      current={entry ? itemPath(entry.id, true) : null}
      title={entry?.title}
    >
      {reports.state === 'error' && (
        <Alert component="h3" variant="danger" isInline title={t('Could not read the list of reports')}>
          {reports.error.message}
        </Alert>
      )}
      {reports.state === 'loading' && <TableSkeleton rows={4} />}
      {reports.state === 'ok' &&
        (entry ? (
          <ReportView
            key={entry.id}
            entry={entry}
            table={table}
            tablesRead={tables.state !== 'loading'}
            tablesError={tables.state === 'error' ? tables.error.message : undefined}
          />
        ) : (
          <EmptyState titleText={t('No such report')} headingLevel="h2" icon={SearchIcon}>
            <EmptyStateBody>{t('There is no report called {{name}}.', { name: wanted })}</EmptyStateBody>
          </EmptyState>
        ))}
    </PageFrame>
  );
};

export default ReportsPage;
