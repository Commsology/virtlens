const UNITS = ['B', 'KiB', 'MiB', 'GiB', 'TiB', 'PiB'];

/** Bytes in binary units, one decimal at most: 4 GiB, 1.5 GiB. */
function formatBytes(n: number): string {
  let value = n;
  let unit = 0;
  while (value >= 1024 && unit < UNITS.length - 1) {
    value /= 1024;
    unit++;
  }
  return `${Number.parseFloat(value.toFixed(1))} ${UNITS[unit]}`;
}

/** What a cell shows when its value is not known. It is not zero. */
export const NOT_KNOWN = '–';

/** A whole number of 1/scale units as a decimal with no pointless zeros: 95500 millicores is 95.5. */
function formatScaled(value: number, scale: number): string {
  const whole = Math.trunc(value / scale);
  const frac = String((value % scale) + scale)
    .slice(1)
    .replace(/0+$/, '');
  return whole.toLocaleString('en-US') + (frac ? `.${frac}` : '');
}

const SCALES: Record<string, number> = { cores: 1000, ratio: 100 };

/** An RFC 3339 time as UTC to the minute: 2026-11-19 09:00 UTC. */
function formatTime(value: string): string {
  const t = new Date(value);
  return Number.isNaN(t.getTime()) ? value : `${t.toISOString().slice(0, 16).replace('T', ' ')} UTC`;
}

/** Whole seconds in the two largest units: 2d 7h, 1h 1m, 5m; under a minute, 40s. */
function formatDuration(seconds: number): string {
  const d = Math.floor(seconds / 86400);
  const h = Math.floor((seconds % 86400) / 3600);
  const m = Math.floor((seconds % 3600) / 60);
  if (d > 0) return `${d}d ${h}h`;
  if (h > 0) return `${h}h ${m}m`;
  if (m > 0 || seconds < 1) return `${m}m`;
  return `${Math.floor(seconds)}s`;
}

/** The address if it is an http or https one, else null: a link is never made from any other scheme. */
export function webAddress(value: unknown): string | null {
  if (typeof value !== 'string') return null;
  try {
    const u = new URL(value);
    return u.protocol === 'https:' || u.protocol === 'http:' ? value : null;
  } catch {
    return null;
  }
}

/** A cell as the reader sees it. null is not known, shown as a dash. */
export function formatCell(value: string | number | null | undefined, type: string): string {
  if (value === null || value === undefined) return NOT_KNOWN;
  if (typeof value === 'number') {
    if (type === 'bytes') return formatBytes(value);
    if (SCALES[type]) return formatScaled(value, SCALES[type]);
    if (type === 'duration') return formatDuration(value);
    return value.toLocaleString('en-US');
  }
  if (type === 'url') return webAddress(value) ?? NOT_KNOWN;
  return type === 'time' ? formatTime(value) : value;
}

const rounded = (v: number, places: number) => String(Number.parseFloat(v.toFixed(places)));

/** A figure of a dial with its unit, as a person reads it: 1.5 KiB/s, 12.5 ops/s, 99.85 %. */
export function formatDial(unit: string, value: number): string {
  switch (unit) {
    case 'bytes':
      return formatBytes(value);
    case 'bytes/s':
      return `${formatBytes(value)}/s`;
    case 'percent':
      return `${rounded(value, 2)} %`;
    case 'cores':
      // A millicore is the smallest figure Prometheus is read to.
      return rounded(value, 3);
    default:
      return `${rounded(value, 2)} ${unit}`;
  }
}

/** A percentage of one decimal at most: 47 %, 43.5 %. */
export const formatPercent = (value: number): string => `${rounded(value, 1)} %`;

/**
 * An RFC 3339 time in a zone, with the zone named: 2026-11-19 19:00:12 GMT+9. Without a zone it is
 * the browser's own, which is what a person reading when something happened expects (the tables
 * show UTC). The standalone interface writes the same form.
 */
export function formatLocalTime(value: string, timeZone?: string): string {
  const t = new Date(value);
  if (Number.isNaN(t.getTime())) return value;
  const parts = new Intl.DateTimeFormat('en-CA', {
    timeZone,
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hourCycle: 'h23',
    timeZoneName: 'short',
  }).formatToParts(t);
  const p = Object.fromEntries(parts.map((x) => [x.type, x.value]));
  return `${p.year}-${p.month}-${p.day} ${p.hour}:${p.minute}:${p.second} ${p.timeZoneName}`;
}
