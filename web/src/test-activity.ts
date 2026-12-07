import { vi } from 'vitest';
import type { components } from './api/schema';

export type VMActivity = components['schemas']['VMActivity'];

const col = (key: string, label: string, type: string, def: boolean, help = `${label}.`) => ({ key, label, type: type as 'string', default: def, filter: 'none' as const, sort: true, help });

export const activityColumns = [
  col('time', 'Time', 'time', true),
  col('task', 'Task', 'badge', true),
  col('outcome', 'Outcome', 'badge', true),
  col('vm', 'VM', 'link', false),
  col('namespace', 'Namespace', 'string', false),
  col('initiator', 'Who', 'string', true),
  col('detail', 'Detail', 'string', true),
  col('took', 'Took', 'duration', true),
  col('basis', 'Basis', 'string', false),
  col('client', 'Client', 'string', false),
  col('auditId', 'Audit ID', 'string', false),
  col('source', 'Read from', 'string', false),
];

export const NO_AUDIT = "Who did it is not known: the table does not read the audit log; the VM page does.";
export const NOTE = `${NO_AUDIT} The cluster keeps an event for about an hour, so earlier starts, stops and refusals show only where an object records them.`;

const cells = (c: Record<string, string | number | null>) => ({ vm: 'web-01', namespace: 'prod', time: null, outcome: null, initiator: null, detail: null, took: null, basis: NO_AUDIT, source: 'Event', ...c });

export function sampleActivity(over: Partial<VMActivity> = {}): VMActivity {
  return {
    vm: 'prod/web-01',
    state: 'ok',
    stateMessage: NOTE,
    columns: activityColumns,
    rows: [
      { id: 'r1', cells: cells({ time: '2026-11-19T11:55:20Z', task: 'Restarted', outcome: 'Succeeded', initiator: 'The cluster', detail: 'Started again 20 s after a crash.', took: 10, basis: "The VM's run strategy is Always: KubeVirt's VM controller starts a VM again when its instance fails.", source: 'Instance' }) },
      { id: 'r2', cells: cells({ time: '2026-11-19T11:40:09Z', task: 'Migration', outcome: 'Failed', detail: 'Failed after reaching PreparingTarget: the target node was preparing.', source: 'Migration' }) },
      { id: 'r3', cells: cells({ time: '2026-11-19T10:00:12Z', task: 'Started', outcome: 'Succeeded', detail: null, took: 14, source: 'Instance' }) },
      { id: 'r4', cells: cells({ task: 'Stopped', detail: 'The VM records no stop time.', source: 'VM' }) },
    ],
    coverage: { events: 12, eventsSince: '2026-11-19T11:00:00Z' },
    hiddenPodEvents: 0,
    audit: { state: 'read' },
    ...over,
  };
}

/** Add GET /api/v1/vms/{ns}/{name}/activity to the fetch stub already in place. */
export function activityServer(answer: (ns: string, name: string, url: URL) => VMActivity | { status: number; error: string } = () => sampleActivity()): { calls: URL[] } {
  const previous = globalThis.fetch;
  const calls: URL[] = [];
  const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: Request | string, init?: RequestInit) => {
      const url = new URL(typeof input === 'string' ? input : input.url, 'http://localhost');
      const m = /^\/api\/v1\/vms\/([^/]+)\/([^/]+)\/activity$/.exec(url.pathname);
      if (!m) return previous(input, init);
      calls.push(url);
      const body = answer(m[1], m[2], url);
      return 'status' in body ? json({ error: body.error }, body.status) : json(body);
    }),
  );
  return { calls };
}
