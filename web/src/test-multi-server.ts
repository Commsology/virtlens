import { vi } from 'vitest';
import type { Table, TableRows } from './api/client';
import type { components } from './api/schema';
import { VM_ROWS, VMS_TABLE } from './test-server';

type Session = components['schemas']['Session'];
type Row = components['schemas']['Row'];

/** A stand-in for a server of several clusters: east and west have VMs, lab is never signed in to. */
export const CLUSTERS = ['east', 'west', 'lab'];

const ROWS: Record<string, Row[]> = {
  east: VM_ROWS.slice(0, 2),
  west: VM_ROWS.slice(2, 3),
  lab: VM_ROWS.slice(3, 5),
};

/** Errors the health of each cluster holds. */
const ERRORS: Record<string, number> = { east: 3, west: 2, lab: 7 };

export interface MultiFake {
  /** Every request, in order. */
  calls: URL[];
  logins: { cluster: string; token: string; csrf: string | null }[];
  logouts: { cluster: string | null; csrf: string | null }[];
  /** The session of a cluster ends on the server. */
  expire: (cluster: string) => void;
  signedIn: () => string[];
  /** What the fake says about each cluster in an all-clusters answer, other than ok. */
  state: Record<string, 'slow' | 'unreachable' | undefined>;
}

/**
 * Tokens are tok-<cluster>, signing in to the cluster of that name. Sign-in is per cluster, a
 * data request must name its cluster, and cluster=all answers only for the clusters signed in to.
 */
export function fakeMultiServer(opts: { signedIn?: string[] } = {}): MultiFake {
  const signed = new Set(opts.signedIn ?? []);
  const calls: URL[] = [];
  const f: MultiFake = { calls, logins: [], logouts: [], expire: (c) => signed.delete(c), signedIn: () => [...signed], state: {} };
  const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });
  const session = (): Session => ({
    cluster: { name: [...signed][0] ?? '' },
    demo: false,
    multiCluster: true,
    clusters: CLUSTERS.map((name) => ({
      name,
      signedIn: signed.has(name),
      ...(signed.has(name) ? { user: { name: `user-of-${name}`, groups: [] }, csrfToken: `csrf-${name}`, state: 'idle' as const, vms: ROWS[name].length } : {}),
    })),
    summary: {
      vms: {
        known: signed.size ? [...signed].reduce((n, c) => n + ROWS[c].length, 0) : null,
        clustersCounted: signed.size,
        clustersTotal: CLUSTERS.length,
      },
    },
  });
  const reading = (name: string) => {
    if (!signed.has(name)) return { name, state: 'not_signed_in' as const, message: 'You are not signed in to this cluster.' };
    if (f.state[name]) return { name, state: f.state[name]!, message: 'This cluster did not answer in time (20s), so it is not in this view.' };
    return { name, state: 'ok' as const };
  };
  const covers = (read: { state: string }[]) => `Covers ${read.filter((c) => c.state === 'ok').length} of ${read.length} clusters.`;
  const acrossHealth = (): components['schemas']['HealthAcross'] => {
    const read = CLUSTERS.map((name) => ({ ...reading(name), errors: ERRORS[name] }));
    const ok = read.filter((c) => c.state === 'ok');
    return {
      clusters: read.map(({ errors, ...c }) => ({ ...c, health: c.state === 'ok' ? { counts: { error: errors, warning: 0, info: 0 }, total: errors, findings: [], notices: [], kinds: [], namespaces: [] } : null })),
      answered: ok.length,
      clustersTotal: read.length,
      notAnswered: read.length - ok.length,
      counts: ok.length ? { error: ok.reduce((n, c) => n + c.errors, 0), warning: 0, info: 0 } : null,
      findings: ok.length ? ok.reduce((n, c) => n + c.errors, 0) : null,
      noticeCount: ok.length ? 0 : null,
      covers: covers(read),
    };
  };
  const acrossReport = (id: string): components['schemas']['ReportAcross'] => {
    const read = CLUSTERS.map(reading);
    return {
      id,
      title: 'Capacity headroom',
      clusters: read.map((c) => ({
        ...c,
        report: c.state === 'ok' ? { id, title: 'Capacity headroom', notes: [], thresholds: [], summary: { cards: [{ id: 'vms', label: 'VMs', value: ROWS[c.name].length }], lists: [] } } : null,
      })),
      answered: read.filter((c) => c.state === 'ok').length,
      clustersTotal: read.length,
      notAnswered: read.filter((c) => c.state !== 'ok').length,
      covers: covers(read),
    };
  };
  const withCluster = (t: Table, all: boolean): Table => (all ? { ...t, columns: [{ key: 'cluster', label: 'Cluster', type: 'string', filter: 'enum', default: true, sort: true }, ...t.columns] } : t);

  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: Request | string, init?: RequestInit) => {
      const req = typeof input === 'string' ? new Request(new URL(input, 'http://localhost'), init) : input;
      const url = new URL(req.url);
      calls.push(url);
      const cluster = url.searchParams.get('cluster');
      const path = url.pathname;
      if (path === '/api/v1/session') return json(session());
      if (path === '/api/v1/login' && req.method === 'GET') return json({ csrfToken: 'login-csrf' });
      if (path === '/api/v1/login') {
        const body = JSON.parse(await req.clone().text()) as { cluster: string; token: string };
        f.logins.push({ cluster: body.cluster, token: body.token, csrf: req.headers.get('X-CSRF-Token') });
        if (!CLUSTERS.includes(body.cluster)) return json({ error: 'Choose one of the listed clusters to sign in to.' }, 400);
        if (body.token !== `tok-${body.cluster}`) return json({ error: 'The cluster rejected this token.' }, 400);
        signed.add(body.cluster);
        return json(session());
      }
      if (path === '/api/v1/logout') {
        f.logouts.push({ cluster, csrf: req.headers.get('X-CSRF-Token') });
        if (cluster === 'all') signed.clear();
        else if (cluster) signed.delete(cluster);
        return new Response(null, { status: 204 });
      }
      if (path.startsWith('/api/v1/clusters/')) {
        if (cluster) return json({ error: 'This view always covers every cluster you are signed in to. Do not name a cluster.' }, 400);
        if (signed.size === 0) return json({ error: 'Not signed in to any cluster. Sign in to continue.' }, 401);
        return json(path === '/api/v1/clusters/health' ? acrossHealth() : acrossReport(path.split('/').at(-1)!));
      }
      if (!cluster) return json({ error: 'Name a cluster: add cluster=<name> to the request.' }, 400);
      if (cluster !== 'all' && !CLUSTERS.includes(cluster)) return json({ error: 'No such cluster.' }, 404);
      if (cluster !== 'all' && !signed.has(cluster)) return json({ error: 'Not signed in to this cluster. Sign in to continue.', cluster }, 401);
      if (cluster === 'all' && signed.size === 0) return json({ error: 'Not signed in to any cluster. Sign in to continue.' }, 401);
      if (path === '/api/v1/tables') return json({ tables: [withCluster(VMS_TABLE, cluster === 'all')] });
      if (cluster === 'all' && path !== '/api/v1/tables/vms') return json({ error: 'This view shows one cluster at a time. Choose a cluster.' }, 400);
      if (path === '/api/v1/status') {
        return json({ state: 'idle', refreshIntervalSeconds: 60, refreshable: true, shared: false, stale: false, scope: { fullRead: true, namespaces: [] }, refusals: [], missing: [], update: { enabled: false, state: 'off' } });
      }
      if (path === '/api/v1/tables/vms') {
        const include = cluster === 'all' ? CLUSTERS.filter((c) => signed.has(c) && !f.state[c]) : [cluster];
        const rows = include.flatMap((c) => ROWS[c].map((r) => (cluster === 'all' ? { id: `${c}/${r.id}`, cells: { cluster: c, ...r.cells } } : r)));
        const body: TableRows = {
          table: 'vms',
          total: rows.length,
          unfilteredTotal: rows.length,
          page: 1,
          pageSize: 25,
          rows,
          facets: cluster === 'all' ? { cluster: Object.fromEntries(include.map((c) => [c, ROWS[c].length])) } : {},
          ...(cluster === 'all'
            ? {
                state: CLUSTERS.every((c) => signed.has(c) && !f.state[c]) ? ('ok' as const) : ('partial' as const),
                clusters: CLUSTERS.map((name) => {
                  if (!signed.has(name)) return { name, state: 'not_signed_in' as const, message: 'You are not signed in to this cluster.', rows: null };
                  if (f.state[name]) return { name, state: f.state[name]!, message: f.state[name] === 'slow' ? 'This cluster did not answer in time (20s), so it is not in this view.' : 'VirtLens could not read this cluster just now.', rows: null };
                  return { name, state: 'ok' as const, rows: ROWS[name].length };
                }),
              }
            : {}),
        };
        return json(body);
      }
      return json({ error: 'unknown route in the fake' }, 404);
    }),
  );
  return f;
}
