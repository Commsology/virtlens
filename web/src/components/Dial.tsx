import { GaugeChart, LineChart, type ScaleTypes } from '@carbon/charts-react';
import '@carbon/charts-react/styles.css';
import { Tile } from '@carbon/react';
import { useMemo } from 'react';
import { formatBytes, NOT_KNOWN } from '../format';
import { chartTheme, type CarbonTheme } from '../theme';
import CardNote from './CardNote';

const num = (v: number, places = 2) => String(Number.parseFloat(v.toFixed(places)));

/** A figure with its unit, as a person reads it: 1.5 KiB/s, 12.5 ops/s, 99.85 %. */
export function formatDial(unit: string, v: number): string {
  switch (unit) {
    case 'bytes':
      return formatBytes(v);
    case 'bytes/s':
      return `${formatBytes(v)}/s`;
    case 'percent':
      return `${num(v)} %`;
    case 'cores':
      // A millicore is the smallest figure Prometheus is read to.
      return num(v, 3);
    default:
      return `${num(v)} ${unit}`;
  }
}


export interface DialProps {
  id: string;
  label: string;
  unit: string;
  value: number | null;
  /** What the value is read against; a gauge is drawn only when there is one. */
  max?: number | null;
  /** Why there is no value. */
  reason?: string;
  /** Points of the selected range as [Unix seconds, value]. */
  series?: ReadonlyArray<ReadonlyArray<number>>;
  note?: string;
  /** Passing a new theme draws the dial again; it then reads the theme from the page. */
  theme?: CarbonTheme;
}

/**
 * One dial of a VM page. Charts never animate: a refresh changes the numbers in
 * place and the same elements stay, so nothing replays. A figure that was not
 * read is a dash with its reason, never 0.
 */
export default function Dial({ id, label, unit, value, max, reason, series, note }: DialProps) {
  const shown = chartTheme();
  const known = value !== null && value !== undefined;
  const share = known && max ? Math.min(100, Math.max(0, Math.round((value / max) * 1000) / 10)) : null;
  const text = !known
    ? NOT_KNOWN
    : max && unit !== 'percent'
      ? `${formatDial(unit, value)} of ${formatDial(unit, max)}${unit === 'cores' ? ' cores' : ''}`
      : unit === 'cores'
        ? `${formatDial(unit, value)} cores`
        : formatDial(unit, value);

  const gaugeData = useMemo(() => [{ group: 'value', value: share ?? 0 }], [share]);
  const gaugeOptions = useMemo(
    () => ({
      // The card prints the title; a second one inside the gauge only takes room from the arc.
      title: '',
      height: '140px',
      resizable: true,
      animations: false,
      toolbar: { enabled: false },
      legend: { enabled: false },
      gauge: { type: 'semi' as const, showPercentageSymbol: true },
      theme: shown,
    }),
    [shown],
  );
  const lineData = useMemo(() => (series ?? []).map(([t = 0, v = 0]) => ({ group: label, date: new Date(t * 1000), value: v })), [series, label]);
  const lineOptions = useMemo(
    () => ({
      title: '',
      height: '72px',
      resizable: true,
      animations: false,
      toolbar: { enabled: false },
      legend: { enabled: false },
      points: { enabled: false },
      grid: { x: { enabled: false }, y: { enabled: false } },
      axes: { bottom: { mapsTo: 'date', scaleType: 'time' as unknown as ScaleTypes, visible: false }, left: { mapsTo: 'value', scaleType: 'linear' as unknown as ScaleTypes, visible: false } },
      curve: 'curveMonotoneX' as const,
      theme: shown,
    }),
    [shown],
  );

  return (
    <Tile className="vl-dial" data-testid={`dial-${id}`}>
      <span className="vl-card-label">{label}</span>
      {share !== null && (
        <div className="vl-dial-gauge" role="img" aria-label={`${label}: ${share} percent of capacity`}>
          <div aria-hidden="true">
            <GaugeChart data={gaugeData} options={gaugeOptions} />
          </div>
        </div>
      )}
      <span className="vl-card-value" data-testid={`dial-${id}-value`}>
        {text}
      </span>
      {!known && reason && <CardNote text={reason} />}
      {note && <CardNote text={note} />}
      {lineData.length > 1 && (
        <div className="vl-dial-line" role="img" aria-label={`${label} over the selected range`}>
          <div aria-hidden="true">
            <LineChart data={lineData} options={lineOptions} />
          </div>
        </div>
      )}
    </Tile>
  );
}
