import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { components } from '../api/schema';
import MigrationCheck from './MigrationCheck';

type Check = components['schemas']['MigrationCheck'];

const report: NonNullable<Check['report']> = {
  summary: { vmwareVMs: 5, templatesLeftOut: 1, matched: 2, withDifferences: 1, ambiguous: 1, unmatched: 1, openshiftUnmatched: 1, byMethod: { 'BIOS UUID': 1, name: 1 } },
  matched: [
    {
      vmware: 'web-01', openshift: { namespace: 'prod', name: 'web-01' }, method: 'BIOS UUID', via: "domain.firmware.serial equals the file's SMBIOS UUID",
      differences: [{ field: 'Memory (MiB)', vmware: '8192', openshift: '4096' }], notCompared: ['IP addresses'],
    },
    { vmware: 'db-01', openshift: { namespace: 'prod', name: 'db-01' }, method: 'name', via: 'same name, ignoring case', differences: [], notCompared: [] },
  ],
  ambiguous: [
    { vmware: 'app', method: 'name', reason: '2 VMs on the cluster fit by name.', candidates: [{ namespace: 'a', name: 'app' }, { namespace: 'b', name: 'app' }] },
  ],
  unmatched: [
    {
      vmware: 'legacy-01', os: 'CentOS 7 (64-bit)', vcpus: 4, memoryMiB: 8192, instanceType: 'cx1.xlarge (4 vCPUs, 8192 MiB)',
      diskBus: 'virtio (sata when the migration plan uses compatibility mode)', nicModel: 'virtio (e1000e when the migration plan uses compatibility mode)',
      findings: [
        { id: 'vmware.os.unsupported', category: 'Warning', label: 'Guest OS not in the supported list', detail: 'OS from VMware Tools: CentOS 7 (64-bit).' },
        { id: 'vmware.disk.rdm.detected', category: 'Warning', label: 'Raw device mapped disk', detail: 'Disk: Hard disk 2' },
      ],
    },
  ],
  openshiftUnmatched: [{ namespace: 'prod', name: 'only-here', status: 'Running', source: 'created directly' }],
  rules: [
    { id: 'vmware.os.unsupported', category: 'Warning', label: 'Guest OS not in the supported list', source: 'https://github.com/kubev2v/forklift/blob/abc/validation/policies/io/konveyor/forklift/vmware/vm_os.rego', reading: 'OS names.' },
    { id: 'vmware.disk.rdm.detected', category: 'Warning', label: 'Raw device mapped disk', source: 'https://github.com/kubev2v/forklift/blob/abc/validation/policies/io/konveyor/forklift/vmware/rdm_disk.rego', reading: 'Raw is True.' },
  ],
  notChecked: ['TPM present (https://example.test/tpm.rego)'],
};

let calls: { method: string; path: string; search: string; csrf: string | null; file?: string }[];
let loaded: Check | null;

const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

function serve(opts: { scope?: Check['scope']; refuse?: { status: number; error: string } } = {}) {
  calls = [];
  loaded = null;
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: Request | string, init?: RequestInit) => {
      const req = typeof input === 'string' ? new Request(new URL(input, 'http://localhost'), init) : input;
      const path = new URL(req.url).pathname;
      const call: (typeof calls)[number] = { method: req.method, path, search: new URL(req.url).search, csrf: req.headers.get('X-CSRF-Token') };
      calls.push(call);
      if (path === '/api/v1/migration-check' && req.method === 'GET') return json(loaded ?? { loaded: false, csrfToken: 'tok-1' });
      if (path === '/api/v1/migration-check' && req.method === 'POST') {
        if (opts.refuse) return json({ error: opts.refuse.error }, opts.refuse.status);
        const file = init?.body instanceof FormData ? init.body.get('file') : null;
        call.file = file instanceof File ? file.name : undefined;
        loaded = { loaded: true, csrfToken: 'tok-1', fileName: 'vcenter.xlsx', uploadedAt: '2026-11-20T10:00:00Z', sheets: ['vInfo'], scope: opts.scope ?? { fullRead: true, namespaces: 0 }, report };
        return json(loaded);
      }
      if (path === '/api/v1/migration-check/clear' && req.method === 'POST') {
        loaded = null;
        return new Response(null, { status: 204 });
      }
      return json({ error: 'unexpected ' + path }, 404);
    }),
  );
}

const xlsx = () => new File(['PK'], 'vcenter.xlsx', { type: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet' });

async function upload() {
  const user = userEvent.setup();
  const { container } = render(<MigrationCheck version={0} />);
  await screen.findByText(/not saved/i);
  const input = container.querySelector('input[type="file"]') as HTMLInputElement;
  await waitFor(() => expect(input).toBeEnabled()); // the uploader waits for the check's token
  await user.upload(input, xlsx());
  return user;
}

beforeEach(() => serve());
afterEach(() => vi.unstubAllGlobals());

describe('MigrationCheck', () => {
  it('asks for a file first and says the file is not saved', async () => {
    render(<MigrationCheck version={0} />);
    expect(await screen.findByText(/not saved/i)).toBeInTheDocument();
    expect(screen.queryByRole('table')).not.toBeInTheDocument();
  });

  it('sends the file with the token the check handed out, and shows the counts', async () => {
    await upload();
    await screen.findByRole('heading', { name: 'Matched' });
    const post = calls.find((c) => c.method === 'POST')!;
    expect(post).toMatchObject({ path: '/api/v1/migration-check', csrf: 'tok-1', file: 'vcenter.xlsx' });
    const summary = screen.getByLabelText('Summary');
    expect(within(summary).getByText('2')).toBeInTheDocument(); // matched
    expect(within(summary).getByText(/1 template left out/i)).toBeInTheDocument();
  });

  it('lists each matched pair with its method and opens the differences with both values', async () => {
    const user = await upload();
    const row = (await screen.findByText('web-01', { selector: 'td' })).closest('tr')!;
    expect(within(row).getByText('BIOS UUID')).toBeInTheDocument();
    expect(within(row).getByText('prod/web-01')).toBeInTheDocument();
    await user.click(within(row).getByRole('button', { name: /expand/i }));
    expect(await screen.findByText('Memory (MiB)')).toBeInTheDocument();
    expect(screen.getByText('8192')).toBeInTheDocument();
    expect(screen.getByText('4096')).toBeInTheDocument();
    expect(screen.getByText(/IP addresses/)).toBeInTheDocument(); // named as not compared
  });

  it('lists an ambiguous VM with every candidate and does not choose one', async () => {
    await upload();
    const row = (await screen.findByText('app', { selector: 'td' })).closest('tr')!;
    expect(within(row).getByText('a/app, b/app')).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Ambiguous' })).toBeInTheDocument();
  });

  it('reads an unmatched VMware VM as readiness: instance type, buses and each finding with its source', async () => {
    const user = await upload();
    const row = (await screen.findByText('legacy-01', { selector: 'td' })).closest('tr')!;
    expect(within(row).getByText('cx1.xlarge (4 vCPUs, 8192 MiB)')).toBeInTheDocument();
    expect(within(row).getByText('2 warnings')).toBeInTheDocument();
    await user.click(within(row).getByRole('button', { name: /expand/i }));
    expect(await screen.findByText('Raw device mapped disk')).toBeInTheDocument();
    const link = screen.getAllByRole('link', { name: /forklift policy/i })[0];
    expect(link).toHaveAttribute('href', expect.stringContaining('/validation/policies/io/konveyor/forklift/vmware/'));
    expect(link).toHaveAttribute('rel', expect.stringContaining('noopener'));
  });

  it('lists the VMs on the cluster that no VMware VM was matched to', async () => {
    await upload();
    expect(await screen.findByText('prod/only-here')).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'On the cluster only' })).toBeInTheDocument();
  });

  it('names what an RVTools file cannot check', async () => {
    await upload();
    expect(await screen.findByText(/TPM present/)).toBeInTheDocument();
  });

  it('says a limited user is matched only against the namespaces they can read', async () => {
    serve({ scope: { fullRead: false, namespaces: 2 } });
    await upload();
    expect(await screen.findByText(/only against the VMs in the 2 namespaces you can read/i)).toBeInTheDocument();
  });

  it('shows the server\'s reason when the file is refused, and no table', async () => {
    serve({ refuse: { status: 400, error: 'This is not an RVTools export: the workbook has no vInfo sheet.' } });
    await upload();
    expect(await screen.findByText(/no vInfo sheet/)).toBeInTheDocument();
    expect(screen.queryByRole('table')).not.toBeInTheDocument();
  });

  it('forgets the file when Clear is pressed', async () => {
    const user = await upload();
    await screen.findByRole('heading', { name: 'Matched' });
    await user.click(screen.getByRole('button', { name: 'Clear file' }));
    await waitFor(() => expect(screen.queryByRole('heading', { name: 'Matched' })).not.toBeInTheDocument());
    expect(calls.find((c) => c.path.endsWith('/clear'))).toMatchObject({ method: 'POST', csrf: 'tok-1' });
  });

  it('shows a file the session already holds when the page opens', async () => {
    serve();
    await upload();
    const { unmount } = render(<MigrationCheck version={1} />);
    expect(await screen.findAllByRole('heading', { name: 'Matched' })).not.toHaveLength(0);
    unmount();
  });

  it('asks the server for the next page of a list and shows the counts of the whole', async () => {
    const user = await upload();
    await screen.findByRole('heading', { name: 'Matched' });
    loaded = { ...loaded!, report: { ...report, summary: { ...report.summary, unmatched: 120 } } };
    const { rerender } = render(<MigrationCheck version={0} />);
    rerender(<MigrationCheck version={1} />);
    const next = (await screen.findAllByRole('button', { name: /next page/i }))[0];
    await user.click(next);
    await waitFor(() => expect(calls.some((c) => c.method === 'GET' && c.search.includes('unmatchedPage=2'))).toBe(true));
    expect(calls.at(-1)!.search).toContain('pageSize=50');
  });
});
