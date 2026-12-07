import { vi } from 'vitest';
import type { components } from './api/schema';
import { VM_ROWS, vmDetail } from './test-server';

export type VMMetrics = components['schemas']['VMMetrics'];
type Dial = components['schemas']['Dial'];

const GiB = 2 ** 30;
const dial = (value: number | null, max: number | null, unit: string, reason?: string): Dial => ({ value, max, unit, ...(reason ? { reason } : {}) });

/** What GET /api/v1/vms/{ns}/{name}/metrics answers for a running VM with Prometheus history. */
export function readyMetrics(range = '1h', over: Partial<VMMetrics> = {}): VMMetrics {
  return {
    range: range as VMMetrics['range'],
    running: true,
    dials: {
      cpu: dial(0.5, 2, 'cores'),
      cpuReady: dial(1.25, null, 'percent'),
      memory: dial(2 * GiB, 4 * GiB, 'bytes'),
      storage: dial(10 * GiB, 30 * GiB, 'bytes'),
      netRx: dial(1500, null, 'bytes/s'),
      netTx: dial(700, null, 'bytes/s'),
      iopsRead: dial(12.5, null, 'ops/s'),
      iopsWrite: dial(3, null, 'ops/s'),
      latencyRead: dial(2.5, null, 'ms'),
      latencyWrite: dial(null, null, 'ms', 'No drive did one operation a second, so there is no latency to average.'),
    },
    series: {
      state: 'ready',
      stepSeconds: 60,
      data: { cpu: [[1, 0.1], [2, 0.2], [3, 0.5]], 'net-rx': [[1, 100], [2, 200]] },
    },
    availability: { state: 'known', percent: 99.85, windowSeconds: 30 * 86400 },
    ...over,
  };
}

export const loadingMetrics = (): VMMetrics =>
  readyMetrics('1h', {
    series: { state: 'loading', stepSeconds: 60, data: {} },
    availability: { state: 'loading', percent: null },
  });

export const notKnownAvailability: VMMetrics['availability'] = {
  state: 'not_known',
  percent: null,
  reason: 'Prometheus keeps less history than 30 days: its earliest data for this namespace is from 2026-11-10 00:00 UTC.',
};

/** The detail the page needs, with what T17 adds. */
export function pageDetail(id: string): components['schemas']['VMDetail'] | null {
  const d = vmDetail(id);
  if (!d) return null;
  return {
    ...d,
    cells: { ...d.cells, evictionStrategy: 'LiveMigrate', hostname: d.cells.name, liveMigratable: 'Yes', source: 'Created: from rhel9', started: '2026-11-19T08:00:00Z', nics: 1, disks: 2 },
    topology: id === 'dev/sandbox-01' ? null : { sockets: 1, cores: 2, threads: 1 },
    lastMigration:
      id === 'prod/web-01'
        ? { name: 'm1', phase: 'Succeeded', sourceNode: 'node-1', targetNode: 'node-2', start: '2026-11-19T08:00:00Z', end: '2026-11-19T08:00:40Z', duration: 40, failureReason: null }
        : null,
    snapshots: id === 'prod/web-01' ? [{ name: 'before-upgrade', phase: 'Succeeded', ready: 'Ready', created: '2026-11-10T00:00:00Z', age: 864000, size: 30 * GiB }] : [],
  };
}

export interface PageServer {
  calls: URL[];
}

/** Add the VM page's routes to a fetch stub already made by fakeServer: detail with T17's fields, and metrics. */
export function pageServer(metrics: (ns: string, name: string, range: string, n: number) => VMMetrics | null = (_n, _m, r) => readyMetrics(r)): PageServer {
  const previous = globalThis.fetch;
  const calls: URL[] = [];
  const counts = new Map<string, number>();
  const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: Request | string, init?: RequestInit) => {
      const url = new URL(typeof input === 'string' ? input : input.url, 'http://localhost');
      const m = /^\/api\/v1\/vms\/([^/]+)\/([^/]+)\/metrics$/.exec(url.pathname);
      if (m) {
        calls.push(url);
        const key = `${m[1]}/${m[2]}/${url.searchParams.get('range') ?? '1h'}`;
        const n = (counts.get(key) ?? 0) + 1;
        counts.set(key, n);
        if (!VM_ROWS.some((r) => r.id === `${m[1]}/${m[2]}`)) return json({ error: 'No such VM.' }, 404);
        const body = metrics(m[1], m[2], url.searchParams.get('range') ?? '1h', n);
        return body ? json(body) : json({ error: 'No such VM.' }, 404);
      }
      const f = /^\/api\/v1\/vms\/([^/]+)\/([^/]+)\/findings$/.exec(url.pathname);
      if (f) return json({ vm: `${f[1]}/${f[2]}`, node: null, findings: [], nodeFindings: [], notices: [] });
      const d = /^\/api\/v1\/vms\/([^/]+)\/([^/]+)$/.exec(url.pathname);
      if (d) {
        calls.push(url);
        const detail = pageDetail(`${d[1]}/${d[2]}`);
        return detail ? json(detail) : json({ error: 'No such VM.' }, 404);
      }
      return previous(input, init);
    }),
  );
  return { calls };
}
