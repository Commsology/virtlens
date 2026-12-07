import {
  Button,
  InlineNotification,
  Link,
  SkeletonText,
  StructuredListBody,
  StructuredListCell,
  StructuredListHead,
  StructuredListRow,
  StructuredListWrapper,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
  TextInput,
  Tile,
  Toggletip,
  ToggletipButton,
  ToggletipContent,
} from '@carbon/react';
import { Information } from '@carbon/icons-react';
import { useEffect, useRef, useState } from 'react';
import { currencyProblem, fetchReport, type CurrencyRule, keepRates, NO_RATES, RateError, storedRates, type RateInputs, type Report, type ReportCard } from '../api/reports';
import InventoryTable from '../components/InventoryTable';
import PageNotice from '../components/PageNotice';
import { formatBytes, NOT_KNOWN } from '../format';
import { onLinkClick } from '../router';

// A tile's reason and note are cut to two lines; longer than this, the whole text is one button away.
const TILE_TEXT_FROM = 56;

function Card({ card, reasonAbove, noteAbove }: { card: ReportCard; reasonAbove: boolean; noteAbove: boolean }) {
  const known = card.value !== null && card.value !== undefined;
  const shown = !known ? NOT_KNOWN : card.unit === 'bytes' ? formatBytes(card.value!) : card.value!.toLocaleString('en-US');
  const reason = !known ? (reasonAbove ? 'The reason is given above.' : card.reason) : undefined;
  const note = card.note && !noteAbove ? card.note : undefined;
  const whole = [!known ? `Not known. ${reason}` : undefined, note].filter((t): t is string => !!t);
  const cut = whole.join(' ').length > TILE_TEXT_FROM;
  return (
    <Tile className="vl-card" data-testid={`card-${card.id}`}>
      <span className="vl-card-label">{card.label}</span>
      <span className="vl-card-value" data-testid={`card-${card.id}-value`}>
        {shown}
      </span>
      {whole.length > 0 && (
        <div className="vl-card-text">
          <div className="vl-card-clamp">
            {!known && (
              <span className="vl-card-note" data-testid={`card-${card.id}-reason`}>
                <strong>Not known.</strong> {reason}
              </span>
            )}{' '}
            {note && <span className="vl-card-note">{note}</span>}
          </div>
          {cut && (
            <Toggletip align="bottom-end">
              <ToggletipButton label="Show the full text">
                <Information />
              </ToggletipButton>
              <ToggletipContent>
                {whole.map((t) => (
                  <p key={t}>{t}</p>
                ))}
              </ToggletipContent>
            </Toggletip>
          )}
        </div>
      )}
    </Tile>
  );
}

// A sentence shorter than this is too common to be taken out of a note as a repeat.
const MIN_REPEAT = 20;

/**
 * The one notice of a report: its scope and notes, less any wording the page already shows in its
 * sentences, card reasons or list reasons (cut out of the notes), behind one button. The table's own message is among the notes.
 */
function ReportNotice({ report }: { report: Report }) {
  const shown = [...(report.sentences ?? []), ...report.summary.cards.flatMap((c) => (c.reason ? [c.reason] : [])), ...report.summary.lists.flatMap((l) => (l.reason ? [l.reason] : []))];
  const details = [...(report.scope ? [report.scope] : []), ...report.notes]
    .map((d) => shown.reduce((left, t) => (t.trim().length >= MIN_REPEAT ? left.split(t.trim()).join('') : left), d).replace(/\s+/g, ' ').trim())
    .filter((d) => d !== '');
  const incomplete = !!report.scope || report.summary.cards.some((c) => c.value === null || c.value === undefined) || report.summary.lists.some((l) => !!l.reason);
  if (details.length === 0 && !incomplete) return null;
  return (
    <PageNotice
      kind={incomplete ? 'warning' : 'info'}
      title={incomplete ? 'Some figures here are not known or not complete' : 'Notes about this report'}
      details={details}
      testId="report-notice"
    />
  );
}

/** Whether a card's reason is already on the page: in the plain words, or on an earlier card. */
function repeats(report: Report, i: number): boolean {
  const reason = report.summary.cards[i].reason?.trim();
  if (!reason || (report.summary.cards[i].value !== null && report.summary.cards[i].value !== undefined)) return false;
  return (report.sentences ?? []).some((t) => t.includes(reason)) || report.summary.cards.slice(0, i).some((c) => c.reason?.trim() === reason);
}

// A sentence longer than this is cut to two lines in the introduction; the whole sentence is under Show details.
const SHORT_SENTENCE = 120;

/** The introduction: two sentences at most, each cut to two lines; everything else is behind "Show details". */
function Sentences({ report }: { report: Report }) {
  const [open, setOpen] = useState(false);
  const sentences = report.sentences ?? [];
  if (sentences.length === 0) return null;
  const more = sentences.length > 2 || sentences.some((t) => t.length > SHORT_SENTENCE);
  return (
    <section aria-label="In plain words" className="vl-report-block">
      {sentences.slice(0, 2).map((t) => (
        <p key={t} className="cds--type-body-02 vl-intro-sentence" title={t}>
          {t}
        </p>
      ))}
      {more && (
        <>
          <Button kind="ghost" size="sm" onClick={() => setOpen(!open)} aria-expanded={open}>
            {open ? 'Hide details' : 'Show details'}
          </Button>
          <div className="vl-notice-panel" hidden={!open}>
            <ul>
              {sentences.map((t) => (
                <li key={t}>{t}</li>
              ))}
            </ul>
          </div>
        </>
      )}
    </section>
  );
}

function Thresholds({ report }: { report: Report }) {
  if (report.thresholds.length === 0) return null;
  return (
    <section aria-label="VirtLens's own thresholds" className="vl-report-block">
      <h2 className="cds--type-productive-heading-03">VirtLens&apos;s own thresholds</h2>
      <p className="cds--type-body-compact-01">{report.thresholdsNote}</p>
      <StructuredListWrapper isCondensed aria-label="Thresholds">
        <StructuredListHead>
          <StructuredListRow head>
            <StructuredListCell head>Line</StructuredListCell>
            <StructuredListCell head>Value</StructuredListCell>
            <StructuredListCell head>Set with</StructuredListCell>
          </StructuredListRow>
        </StructuredListHead>
        <StructuredListBody>
          {report.thresholds.map((t) => (
            <StructuredListRow key={t.key}>
              <StructuredListCell>{t.label}</StructuredListCell>
              <StructuredListCell>{`${t.value} ${t.unit}`}</StructuredListCell>
              <StructuredListCell>
                <code>{t.flag}</code>
              </StructuredListCell>
            </StructuredListRow>
          ))}
        </StructuredListBody>
      </StructuredListWrapper>
    </section>
  );
}

function Lists({ report }: { report: Report }) {
  return (
    <>
      {report.summary.lists.map((l) => (
        <section key={l.id} aria-label={l.title} className="vl-report-block">
          <h2 className="cds--type-productive-heading-03">{l.title}</h2>
          {l.reason && (
            <p data-testid={`list-${l.id}-reason`}>
              <strong>Not known.</strong> {l.reason}
            </p>
          )}
          <StructuredListWrapper isCondensed aria-label={l.title}>
            <StructuredListBody>
              {l.rows.map((r) => (
                <StructuredListRow key={r.label}>
                  <StructuredListCell>{r.label}</StructuredListCell>
                  <StructuredListCell>{r.value.toLocaleString('en-US')}</StructuredListCell>
                </StructuredListRow>
              ))}
            </StructuredListBody>
          </StructuredListWrapper>
        </section>
      ))}
    </>
  );
}

const RATE_FIELDS: { key: Exclude<keyof RateInputs, 'currency'>; label: string }[] = [
  { key: 'vcpu', label: 'Rate per vCPU per month' },
  { key: 'memory', label: 'Rate per GiB of memory per month' },
  { key: 'storage', label: 'Rate per GiB of storage per month' },
];

const isRate = (v: string) => v === '' || /^\d+(\.\d+)?$/.test(v);

const money = (v: number | null | undefined, currency: string) =>
  v === null || v === undefined ? NOT_KNOWN : `${v.toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 })}${currency ? ` ${currency}` : ''}`;

function Amounts({ report }: { report: Report }) {
  const a = report.amounts;
  if (!a) return null;
  return (
    <section aria-label="Estimated monthly amounts" className="vl-report-block">
      <h2 className="cds--type-productive-heading-03">Estimated monthly amounts</h2>
      <p className="cds--type-body-compact-01">{a.note}</p>
      <Table size="md" aria-label="Estimated monthly amounts by namespace">
        <TableHead>
          <TableRow>
            {['Namespace', 'vCPUs', 'Memory', 'Storage', 'Total'].map((h) => (
              <TableHeader key={h}>{h}</TableHeader>
            ))}
          </TableRow>
        </TableHead>
        <TableBody>
          {a.rows.map((r) => (
            <TableRow key={r.namespace}>
              <TableCell>{r.namespace}</TableCell>
              <TableCell>{money(r.vcpu, a.currency)}</TableCell>
              <TableCell>{money(r.memory, a.currency)}</TableCell>
              <TableCell>{money(r.storage, a.currency)}</TableCell>
              <TableCell>{money(r.total, a.currency)}</TableCell>
            </TableRow>
          ))}
          <TableRow>
            <TableCell>Total</TableCell>
            <TableCell />
            <TableCell />
            <TableCell />
            <TableCell>{money(a.total, a.currency)}</TableCell>
          </TableRow>
        </TableBody>
      </Table>
    </section>
  );
}

function RateForm({ inputs, rule, onChange, onApply, onClear, invalid }: { inputs: RateInputs; rule: CurrencyRule | undefined; onChange: (r: RateInputs) => void; onApply: () => void; onClear: () => void; invalid: boolean }) {
  return (
    <section aria-label="Showback rates" className="vl-report-block">
      <h2 className="cds--type-productive-heading-03">Unit rates</h2>
      <p className="cds--type-body-compact-01">
        Optional. Rates are kept in this browser only. The currency is a label: nothing is converted, and the amounts are an estimate, not a bill.
      </p>
      <form
        className="vl-rates"
        onSubmit={(e) => {
          e.preventDefault();
          onApply();
        }}
      >
        <TextInput id="rate-currency" labelText="Currency label" size="md" value={inputs.currency} maxLength={rule?.maxLength} invalid={currencyProblem(rule, inputs.currency) !== ''} invalidText={currencyProblem(rule, inputs.currency)} onChange={(e) => onChange({ ...inputs, currency: e.target.value })} />
        {RATE_FIELDS.map((f) => {
          const bad = invalid && !isRate(inputs[f.key]);
          return (
            <TextInput
              key={f.key}
              id={`rate-${f.key}`}
              labelText={f.label}
              size="md"
              inputMode="decimal"
              value={inputs[f.key]}
              invalid={bad}
              invalidText="A rate is a number of zero or more."
              onChange={(e) => onChange({ ...inputs, [f.key]: e.target.value })}
            />
          );
        })}
        <div className="vl-rates-actions">
          <Button type="submit" kind="primary" size="md">
            Apply rates
          </Button>
          <Button type="button" kind="tertiary" size="md" onClick={onClear}>
            Clear rates
          </Button>
        </div>
      </form>
    </section>
  );
}

/** A report: its summary and thresholds above its table. version changes when the data should be read again. */
export default function ReportPage({ id, version, user = '' }: { id: string; version: number; user?: string }) {
  const showback = id === 'showback';
  const [report, setReport] = useState<Report | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [inputs, setInputs] = useState<RateInputs>(() => (showback ? storedRates(user) : NO_RATES));
  const [applied, setApplied] = useState<RateInputs>(inputs);
  const [invalid, setInvalid] = useState(false);
  const haveReport = useRef(false);

  useEffect(() => {
    const ctl = new AbortController();
    fetchReport(id, applied, ctl.signal)
      .then((r) => {
        haveReport.current = true;
        setReport(r);
        setError(null);
        if (showback) keepRates(user, applied);
      })
      .catch((err) => {
        if (ctl.signal.aborted) return;
        setError(err instanceof Error ? err.message : 'The report could not be read.');
        // Rates kept from an earlier visit that the server now refuses must not keep the page from opening.
        if (!haveReport.current && err instanceof RateError && err.status === 400 && Object.values(applied).some((v) => v !== '')) {
          keepRates(user, NO_RATES);
          setInputs(NO_RATES);
          setApplied(NO_RATES);
        }
      });
    return () => ctl.abort();
  }, [id, version, applied, showback, user]);

  const apply = () => {
    const bad = !RATE_FIELDS.every((f) => isRate(inputs[f.key])) || currencyProblem(report?.rates?.currencyRule, inputs.currency) !== '';
    setInvalid(bad);
    if (!bad) setApplied(inputs);
  };
  const clear = () => {
    setInvalid(false);
    setInputs(NO_RATES);
    setApplied(NO_RATES);
  };

  if (!report) {
    return error ? <InlineNotification kind="error" lowContrast hideCloseButton role="alert" title="Could not read the report" subtitle={error} /> : <SkeletonText paragraph lineCount={3} />;
  }
  return (
    <div data-testid="report" className="vl-report">
      {error && <InlineNotification kind="error" lowContrast role="alert" title="Could not read the report" subtitle={error} />}
      <ReportNotice report={report} />
      <Sentences report={report} />
      <section className="vl-cards" aria-label="Summary">
        {report.summary.cards.map((c, i) => (
          <Card key={c.id} card={c} reasonAbove={repeats(report, i)} noteAbove={!!c.note && report.summary.cards.slice(0, i).some((e) => e.note === c.note)} />
        ))}
      </section>
      <Thresholds report={report} />
      <Lists report={report} />
      {showback && <RateForm inputs={inputs} rule={report.rates?.currencyRule} onChange={setInputs} onApply={apply} onClear={clear} invalid={invalid} />}
      <Amounts report={report} />
      {report.related && report.related.length > 0 && (
        <section aria-label="Related tables" className="vl-report-block">
          <h2 className="cds--type-productive-heading-03">Related tables</h2>
          <ul>
            {report.related.map((t) => (
              <li key={t.id}>
                <Link href={`/${t.id}`} onClick={(e: React.MouseEvent<HTMLElement>) => onLinkClick(e, `/${t.id}`)}>
                  {t.title}
                </Link>
              </li>
            ))}
          </ul>
        </section>
      )}
      <InventoryTable key={id} tableId={id} version={version} stateShownAbove />
    </div>
  );
}
