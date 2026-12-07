import {
  Checkbox,
  ContentSwitcher,
  InlineNotification,
  Link,
  SkeletonText,
  Switch,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
  Toggletip,
  ToggletipButton,
  ToggletipContent,
} from '@carbon/react';
import { Information, Launch } from '@carbon/icons-react';
import { useEffect, useState } from 'react';
import { api, type VMActivity, type VMDetail, type VMFindings, type VMMetrics } from '../api/client';
import ActivityIntro from '../components/ActivityIntro';
import VMFindingsBlock from '../components/VMFindings';
import CardNote from '../components/CardNote';
import Dial from '../components/Dial';
import DiagnosticsButton from '../components/DiagnosticsButton';
import GuestBlock from '../components/GuestBlock';
import { JumpList, KeyFacts, PageGroup } from '../components/PageLayout';
import { formatBytes, formatCell, formatDuration, formatLocalTime, formatTime, NOT_KNOWN, webAddress } from '../format';
import { navigate, onLinkClick, useLocation } from '../router';
import type { CarbonTheme } from '../theme';

const RANGES = [
  { id: '1h', label: 'Last hour' },
  { id: '24h', label: 'Last 24 hours' },
  { id: '7d', label: 'Last 7 days' },
] as const;
type RangeId = (typeof RANGES)[number]['id'];

const SERIES: Record<string, string> = {
  cpu: 'cpu',
  cpuReady: 'cpu-ready',
  memory: 'mem-used',
  netRx: 'net-rx',
  netTx: 'net-tx',
  iopsRead: 'iops-read',
  iopsWrite: 'iops-write',
  latencyRead: 'latency-read',
  latencyWrite: 'latency-write',
};

const DIALS: { id: string; label: string }[] = [
  { id: 'cpu', label: 'CPU' },
  { id: 'cpuReady', label: 'CPU ready' },
  { id: 'memory', label: 'Memory' },
  { id: 'storage', label: 'Storage' },
  { id: 'netRx', label: 'Network in' },
  { id: 'netTx', label: 'Network out' },
  { id: 'iopsRead', label: 'Read IOPS' },
  { id: 'iopsWrite', label: 'Write IOPS' },
  { id: 'latencyRead', label: 'Read latency' },
  { id: 'latencyWrite', label: 'Write latency' },
];

const GROUPS = [
  { id: 'vm-findings', label: 'Findings' },
  { id: 'vm-usage', label: 'Usage' },
  { id: 'vm-configuration', label: 'Configuration' },
  { id: 'vm-disks', label: 'Disks' },
  { id: 'vm-network', label: 'Network' },
  { id: 'vm-activity', label: 'Activity' },
];

const dash = (v: string | number | null | undefined) => (v === null || v === undefined || v === '' ? NOT_KNOWN : String(v));
const plural = (n: number, word: string) => `${n} ${word}${n === 1 ? '' : 's'}`;

/** Launcher pod events are shown only when the address says podEvents=1. */
const wantsPodEvents = (search: string) => new URLSearchParams(search).get('podEvents') === '1';

function message(error: unknown, status?: number): string {
  if (error && typeof error === 'object' && 'error' in error && typeof error.error === 'string') return error.error;
  if (error instanceof Error) return error.message;
  return status ? `The server answered HTTP ${status}.` : 'The server could not be reached.';
}

function stillLoading(m: VMMetrics | null): boolean {
  return !!m && (m.series.state === 'loading' || m.availability.state === 'loading' || m.loading === true);
}

function Facts({ label, rows }: { label: string; rows: [string, string][] }) {
  return (
    <section aria-label={label} className="vl-block">
      <h3>{label}</h3>
      <dl className="vl-facts">
        {rows.map(([k, v]) => (
          <div key={k}>
            <dt>{k}</dt>
            <dd>{v}</dd>
          </div>
        ))}
      </dl>
    </section>
  );
}

type ActivityRow = VMActivity['rows'][number];
type ActivityColumn = VMActivity['columns'][number];

/** Where the oldest event read is, and what none being read means: events are all that records a past run. */
function eventCoverage(c: VMActivity['coverage']): string {
  if (!c.eventsSince) return "No events were read, so nothing before the VM's current run is shown from events.";
  const since = formatLocalTime(c.eventsSince);
  return c.events === 1 ? `The only event read is from ${since}.` : `The oldest of ${c.events} events read is from ${since}.`;
}

/** The two short sentences the Activity section opens with: how far back events go, and what the audit log did or did not give. */
function introSentences(a: VMActivity): string[] {
  const out = [eventCoverage(a.coverage)];
  if (a.audit.state !== 'read' && a.audit.reason) out.push(a.audit.reason);
  else if (a.audit.truncated) out.push(AUDIT_FULL);
  return out;
}

/** What goes behind Show details: the table's own note and the raw wording of why the audit log was not read. */
function introDetails(a: VMActivity): string[] {
  return [a.stateMessage ?? '', a.audit.detail ?? ''];
}

const AUDIT_FULL = 'The audit log returned its newest 200 requests of the last 30 days, so older requests may be missing.';

/** The Who cell: the name, or Not known, and a note on how that is known. */
function Who({ row }: { row: ActivityRow }) {
  const who = row.cells.initiator;
  const basis = row.cells.basis;
  return (
    <span className="vl-who">
      {typeof who === 'string' && who !== '' ? who : 'Not known'}
      {typeof basis === 'string' && basis !== '' && (
        <Toggletip align="bottom-start">
          <ToggletipButton label="How this is known">
            <Information />
          </ToggletipButton>
          <ToggletipContent>
            <p>{basis}</p>
          </ToggletipContent>
        </Toggletip>
      )}
    </span>
  );
}

function activityCell(col: ActivityColumn, row: ActivityRow) {
  const v = row.cells[col.key];
  if (col.key === 'initiator') return <Who row={row} />;
  if (col.type === 'time') return typeof v === 'string' ? formatLocalTime(v) : NOT_KNOWN;
  if (col.type === 'duration') return formatCell(typeof v === 'number' ? v : null, 'duration');
  return dash(v as string | number | null | undefined);
}

interface Props {
  ns: string;
  name: string;
  /** Changes when the data should be read again. */
  version?: number;
  /** Inside the Fleet view: a heading and a link to the full page, no page title. */
  embedded?: boolean;
  /** How long to wait before asking again while the series load [2000]. */
  pollMs?: number;
  theme?: CarbonTheme;
}

/** One VM: dials, hardware, configuration, disks, network interfaces and snapshots. */
export default function VMPage({ ns, name, version = 0, embedded = false, pollMs = 2000, theme }: Props) {
  const [detail, setDetail] = useState<VMDetail | null>(null);
  const [metrics, setMetrics] = useState<VMMetrics | null>(null);
  const [activity, setActivity] = useState<VMActivity | null>(null);
  const [activityError, setActivityError] = useState<string | null>(null);
  const [findings, setFindings] = useState<VMFindings | null>(null);
  const [findingsError, setFindingsError] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [range, setRange] = useState<RangeId>('1h');
  const [tick, setTick] = useState(0);
  const loc = useLocation();
  const podEvents = wantsPodEvents(loc.search);

  const setPodEvents = (on: boolean) => {
    const p = new URLSearchParams(window.location.search);
    if (on) p.set('podEvents', '1');
    else p.delete('podEvents');
    const q = p.toString();
    navigate(window.location.pathname + (q ? `?${q}` : ''), { replace: true });
  };

  // What is on screen is kept while another read runs. A different VM is a different element: callers set key.
  useEffect(() => {
    const ctl = new AbortController();
    api
      .GET('/api/v1/vms/{ns}/{name}', { params: { path: { ns, name } }, signal: ctl.signal })
      .then((res) => {
        if (ctl.signal.aborted) return;
        if (res.data) {
          setDetail(res.data);
          setError(null);
        } else setError(message(res.error, res.response.status));
      })
      .catch((err) => !ctl.signal.aborted && setError(message(err)));
    return () => ctl.abort();
  }, [ns, name, version]);

  // The activity has its own error: a VM whose activity cannot be read still shows its page.
  useEffect(() => {
    const ctl = new AbortController();
    api
      .GET('/api/v1/vms/{ns}/{name}/activity', { params: { path: { ns, name }, query: podEvents ? { podEvents: true } : {} }, signal: ctl.signal })
      .then((res) => {
        if (ctl.signal.aborted) return;
        if (res.data) {
          setActivity(res.data);
          setActivityError(null);
        } else setActivityError(message(res.error, res.response.status));
      })
      .catch((err) => !ctl.signal.aborted && setActivityError(message(err)));
    return () => ctl.abort();
  }, [ns, name, version, podEvents]);

  // The findings have their own error too, and a failed read is said, never shown as no findings.
  useEffect(() => {
    const ctl = new AbortController();
    api
      .GET('/api/v1/vms/{ns}/{name}/findings', { params: { path: { ns, name } }, signal: ctl.signal })
      .then((res) => {
        if (ctl.signal.aborted) return;
        if (res.data) {
          setFindings(res.data);
          setFindingsError(null);
        } else setFindingsError(message(res.error, res.response.status));
      })
      .catch((err) => !ctl.signal.aborted && setFindingsError(message(err)));
    return () => ctl.abort();
  }, [ns, name, version]);

  useEffect(() => {
    const ctl = new AbortController();
    let timer: ReturnType<typeof setTimeout> | undefined;
    api
      .GET('/api/v1/vms/{ns}/{name}/metrics', { params: { path: { ns, name }, query: { range } }, signal: ctl.signal })
      .then((res) => {
        if (ctl.signal.aborted) return;
        if (res.data) {
          setMetrics(res.data);
          if (stillLoading(res.data)) timer = setTimeout(() => setTick((t) => t + 1), pollMs);
        } else setError(message(res.error, res.response.status));
      })
      .catch((err) => !ctl.signal.aborted && setError(message(err)));
    return () => {
      ctl.abort();
      clearTimeout(timer);
    };
  }, [ns, name, range, version, tick, pollMs]);

  const c = detail?.cells ?? {};
  const consoleUrl = webAddress(c.console);
  const topology = detail?.topology;
  const vcpus = c.vcpus === null || c.vcpus === undefined ? NOT_KNOWN : String(c.vcpus);
  const m = detail?.lastMigration;
  const lastMigration = !detail
    ? NOT_KNOWN
    : !m
      ? 'Never migrated'
      : [
          `${dash(m.sourceNode)} → ${dash(m.targetNode)}`,
          typeof m.duration === 'number' ? formatDuration(m.duration) : null,
          dash(m.phase),
          typeof m.start === 'string' ? `started ${formatTime(m.start)}` : null,
          typeof m.failureReason === 'string' ? m.failureReason : null,
        ]
          .filter(Boolean)
          .join(', ');

  const avail = metrics?.availability;
  const availabilityNote =
    avail?.state === 'known' ? (avail.sinceCreated ? 'Since the VM was created.' : `Over ${Math.round((avail.windowSeconds ?? 0) / 86400)} days.`) : undefined;

  return (
    <div className="vl-vmpage">
      {embedded && (
        <div className="vl-vmpage-head">
          <h2>{name}</h2>
          <Link href={`/vms/${ns}/${name}`} onClick={(e: React.MouseEvent<HTMLElement>) => onLinkClick(e, `/vms/${ns}/${name}`)} aria-label={`Open the full page of ${name}`}>
            Open the full page
          </Link>
        </div>
      )}
      {error && <InlineNotification kind="error" lowContrast hideCloseButton role="alert" title="Could not load the VM" subtitle={error} />}
      {!error && !detail && <SkeletonText paragraph lineCount={6} />}
      {detail && (
        <>
          <div className="vl-vmpage-actions">
            <DiagnosticsButton
              url={`/api/v1/vms/${encodeURIComponent(ns)}/${encodeURIComponent(name)}/diagnostics`}
              fileName={`virtlens-diagnostics-vm-${ns}-${name}.tar.gz`}
              label="Download diagnostics"
            />
            <section aria-label="Console">
              {consoleUrl ? (
                <Link href={consoleUrl} target="_blank" rel="noopener noreferrer" renderIcon={Launch}>
                  Open {name} in the OpenShift console
                </Link>
              ) : (
                <p>No console link: the console address could not be read.</p>
              )}
            </section>
          </div>
          {!embedded && (
            <>
              <KeyFacts
                facts={[
                  ['Status', dash(c.status)],
                  [
                    'Node',
                    typeof c.node === 'string' && c.node !== '' ? (
                      <Link href={`/nodes/${encodeURIComponent(c.node)}`} onClick={(e: React.MouseEvent<HTMLElement>) => onLinkClick(e, `/nodes/${encodeURIComponent(String(c.node))}`)}>
                        {c.node}
                      </Link>
                    ) : (
                      NOT_KNOWN
                    ),
                  ],
                  ['vCPUs', vcpus],
                  ['Memory', formatCell(c.memory, 'bytes')],
                  ['Guest OS', dash(c.os)],
                ]}
              />
              <JumpList items={GROUPS} />
            </>
          )}
          {detail.notes.length > 0 && (
            <section aria-label="Notes" className="vl-block">
              <ul>
                {detail.notes.map((n) => (
                  <li key={n.title}>
                    <strong>{n.title}</strong> <span>{n.text}</span>
                  </li>
                ))}
              </ul>
            </section>
          )}
          <PageGroup id="vm-findings" title="Findings">
            <VMFindingsBlock findings={findings} error={findingsError} />
            <section aria-label="Health" className="vl-block">
              <h3>Health checks</h3>
              <p>Health checks are not available yet.</p>
            </section>
          </PageGroup>
          <PageGroup
            id="vm-usage"
            title="Usage"
            actions={
              <ContentSwitcher size="sm" selectedIndex={RANGES.findIndex((r) => r.id === range)} onChange={(e) => setRange(e.name as RangeId)}>
                {RANGES.map((r) => (
                  <Switch key={r.id} name={r.id} text={r.label} />
                ))}
              </ContentSwitcher>
            }
          >
            <section aria-label="Dials" className="vl-block">
            {metrics?.series.reason && (
              <div className="vl-dials-note">
                <CardNote text={`History: ${metrics.series.reason}`} />
              </div>
            )}
            <div className="vl-dials">
              <Dial
                id="availability"
                label={avail?.state === 'known' && avail.sinceCreated ? 'Availability (since created)' : 'Availability (30 days)'}
                unit="percent"
                value={avail?.state === 'known' ? (avail.percent ?? null) : null}
                max={avail?.state === 'known' ? 100 : null}
                reason={avail ? (avail.state === 'loading' ? 'Reading Prometheus.' : avail.reason) : 'Reading Prometheus.'}
                note={availabilityNote}
                theme={theme}
              />
              {DIALS.map(({ id, label }) => {
                const d = metrics?.dials[id];
                return (
                  <Dial
                    key={id}
                    id={id}
                    label={label}
                    unit={d?.unit ?? ''}
                    value={d?.value ?? null}
                    max={d?.max ?? null}
                    reason={d ? d.reason : 'Reading metrics.'}
                    note={d?.note}
                    series={SERIES[id] ? metrics?.series.data[SERIES[id]] : undefined}
                    theme={theme}
                  />
                );
              })}
            </div>
            </section>
          </PageGroup>
          <PageGroup id="vm-configuration" title="Configuration">
          <Facts
            label="Hardware"
            rows={[
              ['vCPUs', topology ? `${vcpus} (${plural(topology.sockets, 'socket')} × ${plural(topology.cores, 'core')} × ${plural(topology.threads, 'thread')})` : vcpus],
              ['Memory', formatCell(c.memory, 'bytes')],
              ['Provisioned storage', formatCell(c.storage, 'bytes')],
              ['Disks', dash(c.disks)],
              ['NICs', dash(c.nics)],
              ['Node', dash(c.node)],
              ['Live-migratable', dash(c.liveMigratable)],
            ]}
          />
          <Facts
            label="Run settings"
            rows={[
              ['Status', dash(c.status)],
              ['Run strategy', dash(c.runStrategy)],
              ['Eviction strategy', dash(c.evictionStrategy)],
              ['Guest agent', dash(c.agent)],
              ['Guest OS', dash(c.os)],
              ['Hostname', dash(c.hostname)],
              ['Source', dash(c.source)],
              ['Last migration', lastMigration],
              ['Created', formatCell(c.created, 'time')],
              ['Started', formatCell(c.started, 'time')],
            ]}
          />
          <GuestBlock ns={ns} name={name} version={version} />
          </PageGroup>
          <PageGroup id="vm-disks" title="Disks">
          <section aria-label="Disks" className="vl-block">
            <Table size="sm" aria-label="Disks">
              <TableHead>
                <TableRow>
                  {['Disk', 'Bus', 'Type', 'Source', 'Size'].map((h) => (
                    <TableHeader key={h}>{h}</TableHeader>
                  ))}
                </TableRow>
              </TableHead>
              <TableBody>
                {detail.disks.map((d) => (
                  <TableRow key={d.name}>
                    <TableCell>{d.name}</TableCell>
                    <TableCell>{dash(d.bus)}</TableCell>
                    <TableCell>{dash(d.type)}</TableCell>
                    <TableCell>{dash(d.source)}</TableCell>
                    <TableCell>{d.capacityBytes === null ? NOT_KNOWN : formatBytes(d.capacityBytes)}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </section>
          <section aria-label="Snapshots" className="vl-block">
            <h3>Snapshots</h3>
            {detail.snapshots.length === 0 ? (
              <p>This VM has no snapshots.</p>
            ) : (
              <Table size="sm" aria-label="Snapshots">
                <TableHead>
                  <TableRow>
                    {['Name', 'Phase', 'Ready', 'Created', 'Age', 'Size'].map((h) => (
                      <TableHeader key={h}>{h}</TableHeader>
                    ))}
                  </TableRow>
                </TableHead>
                <TableBody>
                  {detail.snapshots.map((s, i) => (
                    <TableRow key={`${s.name}-${i}`}>
                      <TableCell>{dash(s.name)}</TableCell>
                      <TableCell>{dash(s.phase)}</TableCell>
                      <TableCell>{dash(s.ready)}</TableCell>
                      <TableCell>{formatCell(s.created, 'time')}</TableCell>
                      <TableCell>{formatCell(s.age, 'duration')}</TableCell>
                      <TableCell>{formatCell(s.size, 'bytes')}</TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            )}
          </section>
          </PageGroup>
          <PageGroup id="vm-network" title="Network">
          <section aria-label="Network interfaces" className="vl-block">
            <Table size="sm" aria-label="Network interfaces">
              <TableHead>
                <TableRow>
                  {['Name', 'Model', 'Binding', 'Network', 'MAC', 'IPs'].map((h) => (
                    <TableHeader key={h}>{h}</TableHeader>
                  ))}
                </TableRow>
              </TableHead>
              <TableBody>
                {detail.nics.map((n) => (
                  <TableRow key={n.name}>
                    <TableCell>{n.name}</TableCell>
                    <TableCell>{dash(n.model)}</TableCell>
                    <TableCell>{dash(n.binding)}</TableCell>
                    <TableCell>{dash(n.network)}</TableCell>
                    <TableCell>{dash(n.mac)}</TableCell>
                    <TableCell>{n.ips.length ? n.ips.join(', ') : NOT_KNOWN}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </section>
          </PageGroup>
          <PageGroup id="vm-activity" title="Activity">
          <section aria-label="Activity" className="vl-block">
            {activityError && <InlineNotification kind="error" lowContrast hideCloseButton title="Activity could not be loaded" subtitle={activityError} />}
            {!activityError && !activity && <SkeletonText paragraph lineCount={3} />}
            {activity && (
              <>
                <ActivityIntro sentences={introSentences(activity)} details={introDetails(activity)} />
                <div className="vl-activity-filter">
                  <Checkbox id={`pod-events-${ns}-${name}`} labelText="Include pod events" checked={podEvents} onChange={(_, { checked }) => setPodEvents(checked)} />
                  {activity.hiddenPodEvents > 0 && <p className="vl-card-note" role="status">{plural(activity.hiddenPodEvents, 'pod event')} hidden</p>}
                </div>
                {activity.rows.length === 0 ? (
                  <p>Nothing is recorded for this VM. That is not the same as nothing having happened: see what is left out above.</p>
                ) : (
                  <Table size="sm" aria-label="Activity">
                    <TableHead>
                      <TableRow>
                        {activity.columns
                          .filter((c) => c.default)
                          .map((c) => (
                            <TableHeader key={c.key}>{c.label}</TableHeader>
                          ))}
                      </TableRow>
                    </TableHead>
                    <TableBody>
                      {activity.rows.map((r) => (
                        <TableRow key={r.id}>
                          {activity.columns
                            .filter((c) => c.default)
                            .map((c) => (
                              <TableCell key={c.key}>{activityCell(c, r)}</TableCell>
                            ))}
                        </TableRow>
                      ))}
                    </TableBody>
                  </Table>
                )}
              </>
            )}
          </section>
          </PageGroup>
        </>
      )}
    </div>
  );
}
