import { vi } from 'vitest';
import type { components } from './api/schema';
import { fakeSignInServer, type AuthFake } from './test-auth-server';

export type Status = components['schemas']['Status'];

export const IDLE: Status = {
  state: 'idle',
  takenAt: '2026-11-19T09:00:00Z',
  ageSeconds: 5,
  refreshIntervalSeconds: 60,
  refreshable: true,
  shared: true,
  stale: false,
  scope: { fullRead: true, namespaces: [] },
  refusals: [],
  missing: [],
  kubevirtInstalled: true,
  update: { enabled: false, state: 'off' },
  footprint: { apiCallsPerMinute: 4, cacheHits: 10, cacheMisses: 1, memoryBytes: 30_000_000, snapshots: 1 },
};

export interface InventoryFake extends AuthFake {
  status: Status;
  refreshCalls: { csrf: string | null }[];
  statusCalls: () => number;
  /** The next refresh waits until the returned function is called. */
  holdRefresh: () => () => void;
  /** The next refresh answers with this status code and message. */
  failRefresh: (code: number, message: string) => void;
}

/**
 * The sign-in fake plus the two routes T04 adds. Signed in as alice by default.
 * tableState makes the table answer empty with a not-installed or refused state; with state ok
 * the rows stay and only the message is added.
 */
export function fakeInventoryServer(
  opts: { status?: Partial<Status>; tableState?: { state: 'ok' | 'not_installed' | 'refused'; message: string } } = {},
): InventoryFake {
  const base = fakeSignInServer({ signedIn: true });
  const inner = globalThis.fetch;
  const status: Status = { ...IDLE, ...opts.status };
  const refreshCalls: { csrf: string | null }[] = [];
  let statusCalls = 0;
  let gate: Promise<void> | null = null;
  let failure: { code: number; message: string } | null = null;
  const json = (body: unknown, code = 200) =>
    new Response(JSON.stringify(body), { status: code, headers: { 'Content-Type': 'application/json' } });

  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: Request | string, init?: RequestInit) => {
      const req = typeof input === 'string' ? new Request(new URL(input, 'http://localhost'), init) : input;
      const path = new URL(req.url).pathname;
      if (path === '/api/v1/status') {
        statusCalls++;
        return json(status);
      }
      if (path === '/api/v1/refresh' && req.method === 'POST') {
        refreshCalls.push({ csrf: req.headers.get('X-CSRF-Token') });
        if (gate) await gate;
        if (failure) {
          const f = failure;
          failure = null;
          return json({ error: f.message }, f.code);
        }
        return json(status);
      }
      if (path === '/api/v1/tables/vms' && opts.tableState) {
        const res = await inner(input, init);
        const body = (await res.json()) as Record<string, unknown>;
        const note = { state: opts.tableState.state, stateMessage: opts.tableState.message };
        return json(opts.tableState.state === 'ok' ? { ...body, ...note } : { ...body, ...note, total: 0, unfilteredTotal: 0, rows: [] });
      }
      return inner(input, init);
    }),
  );
  return {
    ...base,
    status,
    refreshCalls,
    statusCalls: () => statusCalls,
    holdRefresh: () => {
      let release!: () => void;
      gate = new Promise((r) => (release = () => { gate = null; r(); }));
      return release;
    },
    failRefresh: (code, message) => (failure = { code, message }),
  };
}
