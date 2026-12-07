import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { HealthFinding, Table } from '../api/client';
import { finding, nodeFinding } from '../test-findings';
import ObjectPage from './ObjectPage';

const col = (key: string, label: string, type: Table['columns'][number]['type'], extra: Partial<Table['columns'][number]> = {}) => ({
  key,
  label,
  type,
  filter: 'text' as const,
  default: true,
  sort: true,
  ...extra,
});

const NODES: Table = {
  id: 'nodes',
  title: 'Nodes',
  columns: [
    col('name', 'Node', 'string'),
    col('status', 'Status', 'badge'),
    col('memory', 'Memory allocatable', 'bytes'),
    col('findings', 'Findings', 'int', { lowerBoundColumn: 'findingsPartial' }),
    col('findingsPartial', 'Findings may be more', 'badge', { default: false }),
    col('kubelet', 'Kubelet', 'string', { default: false }),
    col('console', 'Console', 'url', { default: false }),
  ],
};
const VMS: Table = {
  id: 'vms',
  title: 'Virtual machines',
  columns: [col('name', 'VM', 'string'), col('namespace', 'Namespace', 'string'), col('status', 'Status', 'badge'), col('node', 'Node', 'link', { linkTable: 'nodes', linkColumn: 'name' })],
};
const CLASSES: Table = {
  id: 'storageClasses',
  title: 'Storage classes',
  columns: [col('name', 'Storage class', 'string'), col('provisioner', 'Provisioner', 'string'), col('claims', 'Claims', 'int'), col('console', 'Console', 'url', { default: false })],
};
const PVCS: Table = {
  id: 'pvcs',
  title: 'PVCs',
  columns: [col('name', 'PVC', 'string'), col('namespace', 'Namespace', 'string'), col('storageClass', 'Storage class', 'link', { linkTable: 'storageClasses', linkColumn: 'name' })],
};
const DVS: Table = { id: 'dataVolumes', title: 'DataVolumes', columns: [col('name', 'DataVolume', 'string'), col('storageClass', 'Storage class', 'link')] };

const GiB = 2 ** 30;
const CONSOLE_NODE = 'https://console-openshift-console.apps.lab.example.com/k8s/cluster/core~v1~Node/node-3';
const CONSOLE_CLASS = 'https://console-openshift-console.apps.lab.example.com/k8s/cluster/storage.k8s.io~v1~StorageClass/ceph-rbd';
const rows: Record<string, Record<string, unknown>[]> = {
  nodes: [
    { name: 'node-3', status: 'Ready', memory: 64 * GiB, findings: 1, findingsPartial: null, kubelet: null, console: CONSOLE_NODE },
    { name: 'node-4', status: 'Ready', memory: 64 * GiB, findings: 0, findingsPartial: null, kubelet: 'v1.31', console: null },
  ],
  vms: [
    { name: 'web-01', namespace: 'prod', status: 'Running', node: 'node-3' },
    { name: 'web-02', namespace: 'prod', status: 'Running', node: 'node-4' },
  ],
  storageClasses: [{ name: 'ceph-rbd', provisioner: 'rbd.csi.ceph.com', claims: 2, console: CONSOLE_CLASS }],
  pvcs: [
    { name: 'data-a', namespace: 'prod', storageClass: 'ceph-rbd' },
    { name: 'data-b', namespace: 'prod', storageClass: 'other' },
  ],
  dataVolumes: [],
};
const defs = [NODES, VMS, CLASSES, PVCS, DVS];

let calls: URL[] = [];
let findingsAnswer: () => { status?: number; body: unknown };
let tableState: Record<string, { state: string; stateMessage: string }> = {};
const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

const classFinding: HealthFinding = finding({
  id: 'ST008/ceph-rbd',
  check: 'ST008',
  kind: 'storage',
  namespace: null,
  object: 'ceph-rbd',
  objectKind: 'StorageClass',
  message: 'The Ceph pool of storage class ceph-rbd is 85 % full.',
  link: { table: 'storageClasses', filters: ['name:eq:ceph-rbd'] },
});

beforeEach(() => {
  calls = [];
  tableState = {};
  findingsAnswer = () => ({ body: { node: 'node-3', findings: [nodeFinding], notices: [] } });
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: Request | string) => {
      const url = new URL(typeof input === 'string' ? input : input.url, 'http://localhost');
      calls.push(url);
      if (url.pathname === '/api/v1/tables') return json({ tables: defs });
      const t = /^\/api\/v1\/tables\/([^/]+)$/.exec(url.pathname);
      if (t) {
        const st = tableState[t[1]];
        const filters = url.searchParams.getAll('filter').map((f) => f.split(':'));
        const all = (rows[t[1]] ?? []).filter((r) => filters.every(([c, , v]) => String(r[c]) === v));
        const size = Number(url.searchParams.get('pageSize') ?? 25);
        return json({
          table: t[1],
          state: st?.state ?? 'ok',
          stateMessage: st?.stateMessage,
          total: st ? 0 : all.length,
          unfilteredTotal: st ? 0 : all.length,
          page: 1,
          pageSize: size,
          rows: st ? [] : all.slice(0, size).map((r) => ({ id: `${r.namespace ?? ''}/${r.name}`, cells: r })),
          facets: {},
        });
      }
      if (/\/findings$/.test(url.pathname)) {
        const a = findingsAnswer();
        return json(a.body, a.status ?? 200);
      }
      return json({ error: 'unknown' }, 404);
    }),
  );
  window.history.replaceState(null, '', '/nodes/node-3');
});

describe('the node page', () => {
  it('shows the console address as a short link with the whole address on hover and in its name, not as a row of the details', async () => {
    render(<ObjectPage kind="node" name="node-3" />);
    const link = await screen.findByRole('link', { name: `Open in the OpenShift console (${CONSOLE_NODE})` });
    expect(link).toHaveTextContent('Open in the OpenShift console');
    expect(link).not.toHaveTextContent(CONSOLE_NODE);
    expect(link).toHaveAttribute('href', CONSOLE_NODE);
    expect(link).toHaveAttribute('title', CONSOLE_NODE);
    expect(link).toHaveAttribute('target', '_blank');
    expect(link).toHaveAttribute('rel', 'noopener noreferrer');
    const d = within(screen.getByRole('region', { name: 'Details' }));
    expect(d.queryByText('Console')).toBeNull();
    expect(d.queryByText(CONSOLE_NODE)).toBeNull();
  });

  it('says there is no console link, rather than printing a dash, when the address is not known', async () => {
    window.history.replaceState(null, '', '/nodes/node-4');
    render(<ObjectPage kind="node" name="node-4" />);
    await screen.findByRole('region', { name: 'Details' });
    expect(screen.queryByRole('link', { name: /OpenShift console/ })).toBeNull();
    expect(screen.getByText('No console link: the console address could not be read.')).toBeInTheDocument();
  });

  it('shows the details of the node from its row of the Nodes table, with a dash for what is not known', async () => {
    render(<ObjectPage kind="node" name="node-3" />);
    const d = within(await screen.findByRole('region', { name: 'Details' }));
    expect(d.getByText('Memory allocatable').nextSibling).toHaveTextContent('64 GiB');
    expect(d.getByText('Kubelet').nextSibling).toHaveTextContent('–');
    expect(d.getByText('Findings').nextSibling).toHaveTextContent('1');
    expect(d.queryByText('Findings may be more')).toBeNull();
    const read = calls.find((u) => u.pathname === '/api/v1/tables/nodes');
    expect(read?.searchParams.getAll('filter')).toEqual(['name:eq:node-3']);
  });

  it('lists the VMs on the node, links each to its page, and links to the whole filtered table', async () => {
    const user = userEvent.setup();
    render(<ObjectPage kind="node" name="node-3" />);
    const r = within(await screen.findByRole('region', { name: 'Virtual machines on this node' }));
    expect(await r.findByRole('link', { name: 'web-01' })).toHaveAttribute('href', '/vms/prod/web-01');
    expect(r.queryByText('web-02')).toBeNull();
    const all = r.getByRole('link', { name: /Open all 1 in the Virtual machines table/ });
    expect(all).toHaveAttribute('href', '/vms?filter=node:eq:node-3');
    await user.click(all);
    await waitFor(() => expect(window.location.pathname + window.location.search).toBe('/vms?filter=node:eq:node-3'));
  });

  it('shows the findings about the node, read from the node findings route', async () => {
    render(<ObjectPage kind="node" name="node-3" />);
    const f = within(await screen.findByRole('region', { name: 'Findings' }));
    await f.findByRole('row', { name: /Warning.*ND003.*cordoned/ });
    expect(calls.some((u) => u.pathname === '/api/v1/nodes/node-3/findings')).toBe(true);
  });

  it('does not say no findings when some checks could not run: it lists what could not be checked', async () => {
    findingsAnswer = () => ({ body: { node: 'node-3', findings: [], notices: ['Metric checks could not run.'] } });
    render(<ObjectPage kind="node" name="node-3" />);
    const f = within(await screen.findByRole('region', { name: 'Findings' }));
    expect(await f.findByText('Metric checks could not run.')).toBeInTheDocument();
    expect(f.queryByText(/No findings were raised/)).toBeNull();
  });

  it('says plainly that none were raised when none were and every check ran', async () => {
    findingsAnswer = () => ({ body: { node: 'node-3', findings: [], notices: [] } });
    render(<ObjectPage kind="node" name="node-3" />);
    const f = within(await screen.findByRole('region', { name: 'Findings' }));
    expect(await f.findByText(/No findings were raised/)).toBeInTheDocument();
  });

  it('says the findings could not be loaded rather than showing none, and keeps the rest of the page', async () => {
    findingsAnswer = () => ({ status: 502, body: { error: 'Prometheus did not answer.' } });
    render(<ObjectPage kind="node" name="node-3" />);
    expect(await screen.findByText('Findings could not be loaded')).toBeInTheDocument();
    expect(screen.getByText('Prometheus did not answer.')).toBeInTheDocument();
    expect(await screen.findByRole('region', { name: 'Details' })).toBeInTheDocument();
  });

  it('says a table it may not read is refused, and never shows that as no VMs', async () => {
    tableState = { vms: { state: 'refused', stateMessage: 'Your role may not list VirtualMachines.' } };
    render(<ObjectPage kind="node" name="node-3" />);
    const r = within(await screen.findByRole('region', { name: 'Virtual machines on this node' }));
    expect(await r.findByText('Your role may not list VirtualMachines.')).toBeInTheDocument();
    expect(r.queryByText(/None/)).toBeNull();
  });

  it('says there is no such node when its row is not there', async () => {
    render(<ObjectPage kind="node" name="node-9" />);
    expect(await screen.findByText('No such node.')).toBeInTheDocument();
    expect(screen.queryByRole('region', { name: 'Details' })).toBeNull();
  });
});

describe('the storage class page', () => {
  beforeEach(() => {
    findingsAnswer = () => ({ body: { storageClass: 'ceph-rbd', findings: [classFinding], notices: [] } });
    window.history.replaceState(null, '', '/storageclasses/ceph-rbd');
  });

  it('shows the details, the claims that use the class and the findings about it', async () => {
    render(<ObjectPage kind="storageClass" name="ceph-rbd" />);
    const d = within(await screen.findByRole('region', { name: 'Details' }));
    expect(d.getByText('Provisioner').nextSibling).toHaveTextContent('rbd.csi.ceph.com');
    const c = within(await screen.findByRole('region', { name: 'PVCs of this class' }));
    expect(await c.findByText('data-a')).toBeInTheDocument();
    expect(c.queryByText('data-b')).toBeNull();
    expect(c.getByRole('link', { name: /Open all 1 in the PVCs table/ })).toHaveAttribute('href', '/pvcs?filter=storageClass:eq:ceph-rbd');
    const f = within(screen.getByRole('region', { name: 'Findings' }));
    await f.findByRole('row', { name: /ST008.*85 % full/ });
    expect(calls.some((u) => u.pathname === '/api/v1/storageclasses/ceph-rbd/findings')).toBe(true);
  });

  it('says there is no such storage class when its row is not there', async () => {
    render(<ObjectPage kind="storageClass" name="nope" />);
    expect(await screen.findByText('No such storage class.')).toBeInTheDocument();
  });
});

describe('the layout of the node page', () => {
  it('has a header of key facts, a jump list and a heading for each section', async () => {
    const user = userEvent.setup();
    const scroll = vi.fn();
    window.HTMLElement.prototype.scrollIntoView = scroll;
    render(<ObjectPage kind="node" name="node-3" />);
    const head = within(await screen.findByRole('group', { name: 'Key facts' }));
    expect(head.getByText('Status').nextElementSibling).toHaveTextContent('Ready');
    const nav = within(screen.getByRole('navigation', { name: 'On this page' }));
    expect(nav.getAllByRole('link').map((l) => l.textContent)).toEqual(['Findings', 'Details', 'Virtual machines on this node']);
    expect(screen.getAllByRole('heading', { level: 2 }).map((h) => h.textContent)).toEqual(['Findings', 'Details', 'Virtual machines on this node']);
    await user.click(nav.getByRole('link', { name: 'Details' }));
    expect(scroll.mock.contexts[0]).toBe(document.getElementById('object-details'));
  });
});

describe('the storage class page console link', () => {
  it('shows the console address as a short link with the whole address on hover and in its name', async () => {
    window.history.replaceState(null, '', '/storageClasses/ceph-rbd');
    render(<ObjectPage kind="storageClass" name="ceph-rbd" />);
    const link = await screen.findByRole('link', { name: `Open in the OpenShift console (${CONSOLE_CLASS})` });
    expect(link).toHaveAttribute('href', CONSOLE_CLASS);
    expect(link).toHaveAttribute('title', CONSOLE_CLASS);
    expect(within(screen.getByRole('region', { name: 'Details' })).queryByText(CONSOLE_CLASS)).toBeNull();
  });
});
