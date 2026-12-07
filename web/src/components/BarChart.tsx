import { GroupedBarChart, SimpleBarChart } from '@carbon/charts-react';
import '@carbon/charts-react/styles.css';
import { Information } from '@carbon/icons-react';
import { Button, Tile, Toggletip, ToggletipButton, ToggletipContent } from '@carbon/react';
import { useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { shortLabels, wholeNumberGridLines, wholeNumberTicks } from '../chartLabels';
import type { DashboardChart, DashboardPoint } from '../api/dashboard';
import { formatBytes } from '../format';
import { navigate, onLinkClick } from '../router';
import { chartTheme, type CarbonTheme } from '../theme';

// One row of a horizontal bar chart takes this much height, so that 60 nodes stay
// readable: the card scrolls instead of squeezing the bars.
const ROW_PX = 28;
const AXIS_PX = 72;
const MIN_PX = 140;
// What waits for metrics is the four load bands, so its card is the height of that chart, not less.
const WAITING_PX = 4 * ROW_PX + AXIS_PX;

const escapeHTML = (t: string) => t.replace(/[&<>"']/g, (c) => `&#${c.charCodeAt(0)};`);

const format = (unit: string | undefined, v: number): string => {
  if (unit === 'bytes') return formatBytes(v);
  if (unit === '%') return `${Math.round(v * 10) / 10} %`;
  return String(v);
};

/**
 * A Carbon colour token's value where the chart sits. The tokens of the light theme are defined on the page's
 * theme zone and not on the root, so the root answers with nothing and the chart would fall back to its own palette.
 */
function tokenFrom(el: Element, name: string): string {
  return getComputedStyle(el).getPropertyValue(name).trim();
}

const SEVERITY_TOKEN: Record<string, string> = {
  Error: '--cds-support-error',
  Warning: '--cds-support-warning',
  Info: '--cds-support-info',
};

function colours(chart: DashboardChart, el: Element): Record<string, string> {
  const token = (name: string) => tokenFrom(el, name);
  if (chart.id === 'findingsBySeverity') {
    return Object.fromEntries(chart.points.map((p) => [p.label, token(SEVERITY_TOKEN[p.label] ?? '--cds-interactive')]));
  }
  if (chart.id === 'nodesNeedingAttention') {
    return { 'CPU used': token('--cds-interactive'), 'Memory committed': token('--cds-support-warning') };
  }
  return Object.fromEntries(chart.points.map((p) => [p.label, token('--cds-interactive')]));
}

interface BarEvent {
  detail: { datum: { group?: string; key?: string } };
}
interface ChartHandle {
  chart?: { services: { events: { addEventListener: (n: string, h: (e: BarEvent) => void) => void; removeEventListener: (n: string, h: (e: BarEvent) => void) => void } } };
}

/** The values as a table of links: the keyboard and screen-reader way to read and open every bar. */
function PointTable({ chart }: { chart: DashboardChart }) {
  const grouped = chart.points.some((p) => p.group);
  return (
    <table className="vl-point-table" aria-label={`${chart.title}, as a table`}>
      <thead>
        <tr>
          <th scope="col">{grouped ? 'Node' : 'Name'}</th>
          {grouped && <th scope="col">Measure</th>}
          <th scope="col">{chart.unit === 'bytes' ? 'Memory' : chart.unit === '%' ? 'Percent' : 'Count'}</th>
          {chart.points.some((p) => p.opens) && <th scope="col">The link opens</th>}
        </tr>
      </thead>
      <tbody>
        {chart.points.map((p) => (
          <tr key={`${p.label}/${p.group ?? ''}`}>
            <th scope="row">
              {p.href ? (
                <a href={p.href} onClick={(e) => onLinkClick(e, p.href!)}>
                  {p.label}
                </a>
              ) : (
                p.label
              )}
            </th>
            {grouped && <td>{p.group}</td>}
            <td>{format(chart.unit, p.value)}</td>
            {chart.points.some((q) => q.opens) && <td>{p.opens ?? ''}</td>}
          </tr>
        ))}
      </tbody>
    </table>
  );
}

export default function BarChart({ chart, theme }: { chart: DashboardChart; theme: CarbonTheme }) {
  const [asTable, setAsTable] = useState(false);
  const card = useRef<HTMLDivElement | null>(null);
  const [palette, setPalette] = useState<Record<string, string> | null>(null);
  // The chart draws in the theme the page shows; the theme passed in says only that it changed.
  const shown = chartTheme();
  // The colours are the tokens in force once the card is on the page, so they are read there, again after a theme change.
  useLayoutEffect(() => {
    if (card.current) setPalette(colours(chart, card.current));
  }, [chart, theme, shown]);
  const handle = useRef<ChartHandle | null>(null);
  const grouped = chart.points.some((p) => p.group);
  const lookup = useMemo(() => new Map(chart.points.map((p) => [`${p.label}\0${p.group ?? ''}`, p])), [chart.points]);

  const data = useMemo(
    () =>
      grouped
        ? chart.points.map((p) => ({ group: p.group!, key: p.label, value: p.value }))
        : chart.points.map((p) => ({ group: p.label, value: p.value })),
    [chart.points, grouped],
  );

  const short = useMemo(() => shortLabels(chart.points.map((p) => p.label)), [chart.points]);
  const rows = grouped ? new Set(chart.points.map((p) => p.label)).size : chart.points.length;
  const counts = chart.unit !== 'bytes' && chart.unit !== '%';
  const largest = Math.max(0, ...chart.points.map((p) => p.value));
  const options = useMemo(
    () => ({
      theme: shown,
      height: `${Math.max(MIN_PX, rows * ROW_PX * (grouped ? 2 : 1) + AXIS_PX)}px`,
      toolbar: { enabled: false },
      legend: { enabled: false },
      color: { scale: palette ?? {} },
      axes: {
        left: {
          mapsTo: grouped ? 'key' : 'group',
          scaleType: 'labels' as const,
          // The full name stays the bar's key and is in the tooltip; the axis shows the part that differs.
          truncation: { type: 'none' as const },
          ticks: { formatter: (v: number | Date | string) => short.get(String(v)) ?? String(v) },
        },
        bottom: {
          mapsTo: 'value',
          scaleType: 'linear' as const,
          includeZero: true,
          ticks: {
            // A count can only be a whole number, so its ticks and grid lines are given; bytes and percent keep Carbon's.
            ...(counts ? { values: wholeNumberTicks(largest) } : { number: 5 }),
            rotation: 'never' as const,
            formatter: (v: number | Date) => format(chart.unit, Number(v)),
          },
        },
      },
      ...(counts ? { grid: { x: { numberOfTicks: wholeNumberGridLines(largest) } } } : {}),
      bars: { maxWidth: 16 },
      tooltip: {
        truncation: { type: 'none' as const },
        // Say what the bar's link opens when that is more than the bar counts.
        customHTML: (data: { group?: string; key?: string }[], html: string) => {
          const d = data[0];
          const p = d && lookup.get(grouped ? `${d.key}\0${d.group}` : `${d.group}\0`);
          return p?.opens ? `${html}<div class="vl-tooltip-opens">Click to open: ${escapeHTML(p.opens)}</div>` : html;
        },
      },
    }),
    [chart, shown, palette, short, rows, grouped, lookup, counts, largest],
  );

  useEffect(() => {
    if (asTable) return;
    const events = handle.current?.chart?.services.events;
    if (!events) return;
    const click = (e: BarEvent) => {
      const { group, key } = e.detail.datum;
      const p: DashboardPoint | undefined = lookup.get(grouped ? `${key}\0${group}` : `${group}\0`);
      if (p?.href) navigate(p.href);
    };
    events.addEventListener('bar-click', click);
    return () => events.removeEventListener('bar-click', click);
  }, [asTable, lookup, grouped, chart, palette]);

  const Chart = grouped ? GroupedBarChart : SimpleBarChart;
  const scrolls = rows > 12;
  return (
    <Tile className="vl-chart" data-testid={`chart-${chart.id}`} ref={card}>
      <div className="vl-chart-head">
        <h3 className="vl-chart-title">{chart.title}</h3>
        {chart.state === 'ok' && chart.points.length > 0 && (
          <Button kind="ghost" size="sm" onClick={() => setAsTable((v) => !v)}>
            {asTable ? 'Show as chart' : 'Show as table'}
          </Button>
        )}
      </div>
      {chart.state === 'unknown' && chart.loading ? (
        // Waiting only for the first metrics reading: the page says so once at its top, so this shows a dash and keeps
        // the reason one click away.
        <div className="vl-chart-unknown vl-chart-waiting" style={{ minBlockSize: `${WAITING_PX}px` }} data-testid={`chart-${chart.id}-unknown`}>
          <span className="vl-chart-dash">–</span>
          <Toggletip align="bottom-start">
            <ToggletipButton label="Why is this not known?">
              <Information />
            </ToggletipButton>
            <ToggletipContent>
              <p>{chart.reason}</p>
            </ToggletipContent>
          </Toggletip>
        </div>
      ) : chart.state === 'unknown' ? (
        <p className="vl-chart-unknown" data-testid={`chart-${chart.id}-unknown`}>
          <strong>Not known.</strong> {chart.reason}
        </p>
      ) : chart.points.length === 0 ? (
        <p className="vl-chart-empty">Nothing to show: none found.</p>
      ) : (
        <>
          {grouped && !asTable && palette && (
            <ul className="vl-legend" aria-label="Legend">
              {Object.entries(palette ?? {}).map(([name, colour]) => (
                <li key={name}>
                  <span className="vl-legend-swatch" style={{ backgroundColor: colour }} aria-hidden="true" />
                  {name}
                </li>
              ))}
            </ul>
          )}
          <div
            className={scrolls ? 'vl-chart-scroll' : undefined}
            // A region that scrolls must be reachable by keyboard.
            {...(scrolls ? { tabIndex: 0, role: 'region', 'aria-label': `${chart.title}, scrollable` } : {})}
          >
            {asTable ? (
              <PointTable chart={chart} />
            ) : (
              // The drawn chart is not the only way to read it: Show as table lists every value as a link.
              // @ts-expect-error the wrapper's class type does not declare the ref it forwards
              palette && <Chart key={shown} ref={handle} data={data} options={options} />
            )}
          </div>
        </>
      )}
      {chart.note && <p className="vl-chart-note">{chart.note}</p>}
    </Tile>
  );
}
