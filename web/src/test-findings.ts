import { vi } from 'vitest';
import type { HealthFinding, VMFindings } from './api/client';

export const finding = (over: Partial<HealthFinding>): HealthFinding => ({
  id: 'VM001/prod/web-01',
  check: 'VM001',
  severity: 'error',
  kind: 'vm',
  namespace: 'prod',
  object: 'web-01',
  objectKind: 'VirtualMachine',
  related: [],
  message: 'VM prod/web-01 cannot run: its status is ErrImagePull.',
  impact: 'The VM cannot run, so whatever depends on it is down.',
  fix: 'Check the image address.',
  docUrl: 'https://kubevirt.io/monitoring/runbooks/VirtualMachineStuckInUnhealthyState.html',
  link: { table: 'vms', filters: ['namespace:eq:prod', 'name:eq:web-01'] },
  ...over,
});

export const nodeFinding = finding({
  id: 'ND003/node-3',
  check: 'ND003',
  severity: 'warning',
  kind: 'node',
  namespace: null,
  object: 'node-3',
  objectKind: 'Node',
  message: 'Node node-3 is cordoned.',
  impact: 'No new VM is placed on it.',
  fix: 'Uncordon it when the work is done.',
  docUrl: 'https://kubevirt.io/user-guide/cluster_admin/node_maintenance/',
  link: { table: 'nodes', filters: ['name:eq:node-3'] },
});

export const sampleFindings = (over: Partial<VMFindings> = {}): VMFindings => ({
  vm: 'prod/web-01',
  node: 'node-3',
  findings: [finding({})],
  nodeFindings: [nodeFinding],
  notices: [],
  ...over,
});

/** Add GET /api/v1/vms/{ns}/{name}/findings to the fetch stub already in place. */
export function findingsServer(answer: (ns: string, name: string) => VMFindings | { status: number; error: string } = () => sampleFindings()): { calls: URL[] } {
  const previous = globalThis.fetch;
  const calls: URL[] = [];
  const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: Request | string, init?: RequestInit) => {
      const url = new URL(typeof input === 'string' ? input : input.url, 'http://localhost');
      const m = /^\/api\/v1\/vms\/([^/]+)\/([^/]+)\/findings$/.exec(url.pathname);
      if (!m) return previous(input, init);
      calls.push(url);
      const body = answer(m[1], m[2]);
      return 'status' in body ? json({ error: body.error }, body.status) : json(body);
    }),
  );
  return { calls };
}
