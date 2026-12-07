import { vi } from 'vitest';
import type { Column, Table, TableRows } from './api/client';
import type { components } from './api/schema';

type Row = components['schemas']['Row'];
type Cell = components['schemas']['Cell'];

// A small stand-in for the back end, for UI tests: it answers the same
// requests, with the same shapes, as api/openapi.yaml describes.

const col = (key: string, label: string, type: Column['type'], filter: Column['filter'], extra: Partial<Column> = {}): Column => ({
  key,
  label,
  type,
  filter,
  default: true,
  sort: true,
  ...extra,
});

export const VMS_TABLE: Table = {
  id: 'vms',
  title: 'Virtual machines',
  columns: [
    col('name', 'VM', 'string', 'text'),
    col('namespace', 'Namespace', 'string', 'enum'),
    col('status', 'Status', 'badge', 'enum'),
    col('vcpus', 'vCPUs', 'int', 'range'),
    col('memory', 'Memory', 'bytes', 'range', { unit: 'bytes' }),
    col('node', 'Node', 'string', 'enum'),
    col('ip', 'Primary IP', 'string', 'text'),
    col('os', 'Guest OS', 'string', 'text'),
    col('agent', 'Guest agent', 'badge', 'enum'),
    // Hidden by default, as in the real table: they show in the VM drawer.
    col('vcpusConfigured', 'vCPUs configured', 'int', 'range', { default: false }),
    col('storage', 'Provisioned storage', 'bytes', 'range', { default: false, unit: 'bytes' }),
    col('runStrategy', 'Run strategy', 'string', 'enum', { default: false }),
    col('created', 'Created', 'time', 'none', { default: false }),
    col('uptime', 'Uptime', 'duration', 'range', { default: false, unit: 'seconds' }),
    col('labels', 'Labels', 'string', 'text', { default: false }),
    col('console', 'Console', 'url', 'none', { default: false, sort: false }),
  ],
};

const GiB = 2 ** 30;
const vm = (ns: string, name: string, status: string, vcpus: number | null, mem: number | null, node: string | null): Row => ({
  id: `${ns}/${name}`,
  cells: {
    name,
    namespace: ns,
    status,
    vcpus,
    memory: mem === null ? null : mem * GiB,
    node,
    ip: node ? '10.0.0.1' : null,
    os: node ? 'RHEL 9' : null,
    agent: node ? 'Connected' : null,
    vcpusConfigured: vcpus,
    runStrategy: node ? 'Always' : 'Halted',
    storage: 30 * GiB,
    created: '2026-10-01T08:00:00Z',
    uptime: node ? 89940 : null,
    labels: ns === 'prod' ? 'app=shop, tier=web' : null,
    console: `https://console.example.test/k8s/ns/${ns}/kubevirt.io~v1~VirtualMachine/${name}`,
  },
});

/** What GET /api/v1/vms/{ns}/{name} answers for a VM of VM_ROWS. */
export function vmDetail(id: string): components['schemas']['VMDetail'] | null {
  const row = VM_ROWS.find((r) => r.id === id);
  if (!row) return null;
  return {
    id,
    cells: row.cells,
    disks: [
      { name: 'rootdisk', bus: 'virtio', type: 'dataVolume', source: `${row.cells.name}-root`, capacityBytes: 30 * GiB },
      { name: 'cloudinit', bus: 'virtio', type: 'cloudInitNoCloud', source: null, capacityBytes: null },
    ],
    nics: [{ name: 'default', model: 'virtio', binding: 'masquerade', network: 'Pod network', mac: '02:00:00:00:00:01', ips: ['10.0.0.1'] }],
    topology: null,
    lastMigration: null,
    snapshots: [],
    notes: id === 'prod/db-01' ? [{ title: 'vCPUs', text: 'Configured 8, running 4. The change is waiting to be applied.' }] : [],
  };
}

export const VM_ROWS: Row[] = [
  vm('prod', 'web-01', 'Running', 2, 4, 'node-1'),
  vm('prod', 'web-02', 'Running', 2, 4, 'node-2'),
  vm('prod', 'db-01', 'Running', 8, 64, 'node-1'),
  vm('dev', 'dev-01', 'Stopped', 1, 2, null),
  vm('dev', 'sandbox-01', 'Stopped', null, null, null),
];

// The server's rule for a filter value: a backslash escapes the next character, so \, is a comma
// and \\ a backslash; with several, an unescaped comma separates values. Written out here on its own,
// so a test of the client does not lean on the client's own code.
function filterValues(raw: string, several: boolean): string[] {
  const out = [''];
  for (let i = 0; i < raw.length; i++) {
    if (raw[i] === '\\') out[out.length - 1] += raw[++i];
    else if (raw[i] === ',' && several) out.push('');
    else out[out.length - 1] += raw[i];
  }
  return out;
}

const text = (c: Cell) => (c === null ? '' : String(c));

export interface FakeServer {
  calls: URL[];
  rowCalls: () => URL[];
}

/** Replace fetch with the fake. rows are the table's rows; the server pages, sorts and filters them. */
export function fakeServer(rows: Row[] = VM_ROWS, detailOf: (id: string) => components['schemas']['VMDetail'] | null = vmDetail): FakeServer {
  const calls: URL[] = [];
  const json = (body: unknown, status = 200) =>
    new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: Request | string) => {
      const url = new URL(typeof input === 'string' ? input : input.url, 'http://localhost');
      calls.push(url);
      if (url.pathname === '/api/v1/session') return json({ cluster: { name: 'demo-cluster' }, demo: true });
      if (url.pathname === '/api/v1/tables') return json({ tables: [VMS_TABLE] });
      const detail = /^\/api\/v1\/vms\/([^/]+)\/([^/]+)$/.exec(url.pathname);
      if (detail) {
        const d = detailOf(`${detail[1]}/${detail[2]}`);
        return d ? json(d) : json({ error: 'No such VM.' }, 404);
      }
      if (url.pathname !== '/api/v1/tables/vms') return json({ error: 'unknown table' }, 404);

      const p = url.searchParams;
      const filters = p.getAll('filter').map((f) => {
        const [c, op, ...rest] = f.split(':');
        return [c, op, rest.join(':')];
      });
      const bad = filters.find(([c]) => !VMS_TABLE.columns.some((x) => x.key === c));
      if (bad) return json({ error: `unknown filter column "${bad[0]}"` }, 400);
      const matches = (r: Row, skip?: string) =>
        (!p.get('q') || Object.values(r.cells).some((c) => text(c).toLowerCase().includes(p.get('q')!.toLowerCase()))) &&
        filters.every(([c, op, v]) => c === skip || (op === 'in' || op === 'eq' ? filterValues(v, op === 'in').includes(text(r.cells[c])) : true));
      let out = rows.filter((r) => matches(r));
      const [sortKey, dir] = (p.get('sort') ?? '').split(':');
      if (sortKey) {
        out = [...out].sort((a, b) => {
          const x = a.cells[sortKey];
          const y = b.cells[sortKey];
          if (x === null || y === null) return x === y ? 0 : x === null ? 1 : -1;
          return (x < y ? -1 : x > y ? 1 : 0) * (dir === 'desc' ? -1 : 1);
        });
      }
      const pageSize = Number(p.get('pageSize') ?? 25);
      const page = Number(p.get('page') ?? 1);
      const facets: TableRows['facets'] = {};
      for (const c of VMS_TABLE.columns.filter((x) => x.filter === 'enum')) {
        facets[c.key] = {};
        for (const r of rows.filter((r) => matches(r, c.key))) {
          const v = r.cells[c.key];
          if (typeof v === 'string') facets[c.key][v] = (facets[c.key][v] ?? 0) + 1;
        }
      }
      const body: TableRows = {
        table: 'vms',
        total: out.length,
        unfilteredTotal: rows.length,
        page,
        pageSize,
        rows: out.slice((page - 1) * pageSize, page * pageSize),
        facets,
      };
      return json(body);
    }),
  );
  return { calls, rowCalls: () => calls.filter((u) => u.pathname === '/api/v1/tables/vms') };
}
