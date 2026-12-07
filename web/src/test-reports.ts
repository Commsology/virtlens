import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { vi } from 'vitest';
import type { Report } from './api/reports';

const GiB = 2 ** 30;

// The rule the API publishes: the one in api/currency-cases.json, which a Go test pins to the server's own.
const CURRENCY_RULE = (JSON.parse(readFileSync(join(process.cwd(), '../api/currency-cases.json'), 'utf8')) as { rule: NonNullable<Report['rates']>['currencyRule'] }).rule;

export const RIGHTSIZE: Report = {
  id: 'rightsize',
  title: 'Right-sizing',
  notes: [],
  thresholds: [
    { key: 'cpu-percent', label: 'Suggest fewer vCPUs when the 95th-percentile CPU use is below', value: '20', unit: "% of the VM's vCPUs", flag: '--rightsize-cpu-percent' },
    { key: 'memory-percent', label: 'Suggest less memory when the average guest memory in use is below', value: '40', unit: "% of the guest's memory", flag: '--rightsize-memory-percent' },
    { key: 'stopped-days', label: 'Flag a VM stopped for more than', value: '30', unit: 'days', flag: '--rightsize-stopped-days' },
  ],
  thresholdsNote: "These are VirtLens's own thresholds, not a standard. Each is set by the flag beside it.",
  summary: {
    cards: [
      { id: 'fewer-vcpus', label: 'VMs that could have fewer vCPUs', value: 7 },
      { id: 'less-memory', label: 'VMs that could have less memory', value: null, reason: 'Usage over the last 7 days is being read in the background; reload in a minute.' },
      { id: 'stopped-long', label: 'VMs stopped past the threshold', value: 0 },
    ],
    lists: [],
  },
};

export const LICENCE: Report = {
  id: 'licence',
  title: 'Licence counts',
  scope: 'Covers only the namespaces you can read.',
  notes: ['This is a count. It makes no statement about how many licences are needed: that depends on the terms of your agreement.'],
  thresholds: [],
  summary: {
    cards: [
      { id: 'nodes', label: 'Nodes', value: 3 },
      { id: 'cores', label: 'Physical cores', value: null, reason: 'Not known for 3 of 3 nodes, so no total is given.' },
      { id: 'windows-vms', label: 'Windows VMs', value: 2, note: 'In the namespaces you can read.' },
    ],
    lists: [{ id: 'guest-os', title: 'Guest operating systems', rows: [{ label: 'Red Hat Enterprise Linux 9.6', value: 12 }, { label: 'Not known', value: 4 }] }],
  },
};

export const SHOWBACK: Report = {
  id: 'showback',
  title: 'Showback',
  notes: [],
  thresholds: [],
  summary: {
    cards: [
      { id: 'vms', label: 'VMs', value: 4 },
      { id: 'memory', label: 'Memory of running VMs', value: 44 * GiB, unit: 'bytes' },
      { id: 'storage', label: 'Provisioned storage', value: null, reason: '1 VM has no known storage, so no total is given.' },
    ],
    lists: [],
  },
  rates: { currency: '', vcpuMonth: null, memoryGiBMonth: null, storageGiBMonth: null, currencyRule: CURRENCY_RULE },
};

/** The report the server gives showback once rates are given: amounts, and one namespace with no total. */
export function showbackWithRates(_url: URL, given: Rates = {}): Report {
  const num = (k: string) => (given[k] === undefined ? null : Number(given[k]));
  const rates = { currency: given.currency ?? '', vcpuMonth: num('vcpu'), memoryGiBMonth: num('memory'), storageGiBMonth: num('storage'), currencyRule: CURRENCY_RULE };
  if (rates.vcpuMonth === null && rates.memoryGiBMonth === null && rates.storageGiBMonth === null) return SHOWBACK;
  return {
    ...SHOWBACK,
    rates,
    amounts: {
      currency: rates.currency,
      total: null,
      note: 'An estimate for one month at the allocation shown now, from the unit rates entered. It is not a bill: nothing here knows what was used or when.',
      rows: [
        { namespace: 'team-a', vcpu: 120, memory: null, storage: null, total: 120 },
        { namespace: 'team-b', vcpu: 20, memory: 8, storage: null, total: null },
      ],
    },
  };
}

/** The rates a request carried in the X-VirtLens-Rates header; none when it carried none. */
export type Rates = Record<string, string>;

export interface FakeReports {
  calls: URL[];
  reportCalls: () => URL[];
  /** The rates each report request carried, in the same order as reportCalls. */
  reportRates: () => Rates[];
}

/** Replace fetch with a server that answers the report routes and an empty table for the report's rows. */
export function fakeReports(reports: Record<string, (url: URL, rates: Rates) => Report> = {}, fail: (url: URL, rates: Rates) => Response | null = () => null): FakeReports {
  const calls: URL[] = [];
  const rateCalls = new Map<URL, Rates>();
  const table = (id: string) => ({
    id,
    title: id,
    columns: [{ key: 'name', label: 'Name', type: 'string', filter: 'text', default: true, sort: true }],
  });
  const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: Request | string, init?: RequestInit) => {
      const url = new URL(typeof input === 'string' ? input : input.url, 'http://localhost');
      calls.push(url);
      const header = new Headers(typeof input === 'string' ? init?.headers : input.headers).get('X-VirtLens-Rates');
      const rates: Rates = header ? (JSON.parse(decodeURIComponent(header)) as Rates) : {};
      rateCalls.set(url, rates);
      const failed = fail(url, rates);
      if (failed) return failed;
      if (url.pathname === '/api/v1/session') return json({ cluster: { name: 'demo-cluster' }, demo: true });
      if (url.pathname === '/api/v1/tables') return json({ tables: ['rightsize', 'licence', 'showback'].map(table) });
      const rep = /^\/api\/v1\/reports\/([^/]+)$/.exec(url.pathname);
      if (rep) {
        const make = reports[rep[1]] ?? { rightsize: () => RIGHTSIZE, licence: () => LICENCE, showback: showbackWithRates }[rep[1]];
        return make ? json(make(url, rates)) : json({ error: 'unknown report' }, 404);
      }
      const rows = /^\/api\/v1\/tables\/([^/]+)$/.exec(url.pathname);
      if (rows) return json({ table: rows[1], state: 'ok', total: 0, unfilteredTotal: 0, page: 1, pageSize: 25, rows: [], facets: {} });
      return json({ error: 'not found' }, 404);
    }),
  );
  const reportCalls = () => calls.filter((u) => u.pathname.startsWith('/api/v1/reports/'));
  return { calls, reportCalls, reportRates: () => reportCalls().map((u) => rateCalls.get(u) ?? {}) };
}
