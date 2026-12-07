import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { components } from '../api/schema';
import CompareWorkbooks from './CompareWorkbooks';

type Diff = components['schemas']['WorkbookDiff'];

const side = (name: string, vms: number): Diff['old'] => ({ fileName: name, cluster: 'lab', clusterUID: 'uid-lab', vms, noUID: 0, issues: [], issueCount: 0 });

const diff: Diff = {
  old: side('monday.xlsx', 44),
  new: side('tuesday.xlsx', 45),
  summary: { added: 2, removed: 1, changed: 1, unchanged: 42 },
  added: [{ uid: 'u9', name: 'new-vm', namespace: 'prod' }, { uid: 'u8', name: 'other-new', namespace: 'dev' }],
  removed: [{ uid: 'u3', name: 'gone-vm', namespace: 'prod' }],
  changed: [{ uid: 'u1', name: 'web-01', namespace: 'prod', changes: [{ column: 'Status', old: 'Running', new: 'Stopped' }, { column: 'Node', old: 'node-1', new: '' }] }],
  listLimit: 500,
  truncated: { added: false, removed: false, changed: false },
  compared: ['VM', 'Status', 'Node'],
  onlyOld: ['Console'],
  onlyNew: [],
  notCompared: [{ column: 'CPU used (cores)', reason: 'A live reading: it changes every time it is taken.' }],
  ambiguous: [{ uid: 'dup', side: 'old', count: 2 }],
  warnings: [],
};

let calls: { method: string; path: string; csrf: string | null; old?: string; new?: string }[];

const json = (body: unknown, status = 200) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

function serve(answer: () => Response = () => json(diff)) {
  calls = [];
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: Request | string, init?: RequestInit) => {
      const req = typeof input === 'string' ? new Request(new URL(input, 'http://localhost'), init) : input;
      const call: (typeof calls)[number] = { method: req.method, path: new URL(req.url).pathname, csrf: req.headers.get('X-CSRF-Token') };
      calls.push(call);
      if (call.path !== '/api/v1/workbook-diff') return json({ error: 'unexpected' }, 404);
      if (req.method === 'GET') return json({ csrfToken: 'tok-1' });
      const body = init?.body;
      if (body instanceof FormData) {
        const o = body.get('old');
        const n = body.get('new');
        call.old = o instanceof File ? o.name : undefined;
        call.new = n instanceof File ? n.name : undefined;
      }
      return answer();
    }),
  );
}

const xlsx = (name: string) => new File(['PK'], name, { type: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet' });

async function open() {
  const user = userEvent.setup();
  const { container } = render(<CompareWorkbooks />);
  await screen.findByText(/not saved/i);
  const inputs = () => Array.from(container.querySelectorAll('input[type="file"]')) as HTMLInputElement[];
  await waitFor(() => expect(inputs()[0]).toBeEnabled());
  return { user, inputs };
}

async function compare() {
  const ctx = await open();
  await ctx.user.upload(ctx.inputs()[0], xlsx('monday.xlsx'));
  await ctx.user.upload(ctx.inputs()[1], xlsx('tuesday.xlsx'));
  await ctx.user.click(screen.getByRole('button', { name: 'Compare' }));
  return ctx;
}

beforeEach(() => serve());
afterEach(() => vi.unstubAllGlobals());

describe('CompareWorkbooks', () => {
  it('says the files are not saved and keeps Compare off until both files are chosen', async () => {
    const { user, inputs } = await open();
    const button = screen.getByRole('button', { name: 'Compare' });
    expect(button).toBeDisabled();
    await user.upload(inputs()[0], xlsx('monday.xlsx'));
    expect(button).toBeDisabled();
    await user.upload(inputs()[1], xlsx('tuesday.xlsx'));
    expect(button).toBeEnabled();
  });

  it('sends the older file as old, the newer as new, with the token', async () => {
    await compare();
    await screen.findByLabelText('Summary');
    expect(calls.find((c) => c.method === 'POST')).toMatchObject({ csrf: 'tok-1', old: 'monday.xlsx', new: 'tuesday.xlsx' });
  });

  it('shows the counts and lists added, removed and changed VMs', async () => {
    const { user } = await compare();
    const summary = await screen.findByLabelText('Summary');
    for (const n of ['2', '1', '42']) expect(within(summary).getAllByText(n).length).toBeGreaterThan(0);
    expect(screen.getByRole('table', { name: 'Added VMs' })).toHaveTextContent('prod/new-vm');
    expect(screen.getByRole('table', { name: 'Removed VMs' })).toHaveTextContent('prod/gone-vm');
    const row = within(screen.getByRole('table', { name: 'Changed VMs' })).getByText('prod/web-01').closest('tr')!;
    expect(within(row).getByText('2 columns')).toBeInTheDocument();
    await user.click(within(row).getByRole('button', { name: /expand/i }));
    expect(await screen.findByText('Running')).toBeInTheDocument();
    expect(screen.getByText('Stopped')).toBeInTheDocument();
  });

  it('shows a value that is no longer known as not known, never as 0 or empty', async () => {
    const { user } = await compare();
    const row = (await screen.findByText('prod/web-01')).closest('tr')!;
    await user.click(within(row).getByRole('button', { name: /expand/i }));
    expect(await screen.findByText('node-1')).toBeInTheDocument();
    expect(screen.getByText('Not known')).toBeInTheDocument();
  });

  it('names columns only one workbook has as not in that workbook, and live readings as not compared', async () => {
    await compare();
    expect(await screen.findByText(/Console/)).toBeInTheDocument();
    expect(screen.getByText(/not in the newer workbook/i)).toBeInTheDocument();
    expect(screen.getByText('CPU used (cores)')).toBeInTheDocument();
  });

  it('names a UID more than one row holds as not compared', async () => {
    await compare();
    expect(await screen.findByText(/dup/)).toBeInTheDocument();
  });

  it('shows a warning when the workbooks are from different clusters', async () => {
    serve(() => json({ ...diff, warnings: ['These workbooks are from different clusters: lab and prod.'] }));
    await compare();
    expect(await screen.findByText(/different clusters/)).toBeInTheDocument();
  });

  it('says when a workbook\'s own Issues sheet lists problems, so it may be incomplete', async () => {
    serve(() => json({ ...diff, old: { ...diff.old, issueCount: 3, issues: [{ where: 'Virtual machines', problem: 'Refused', detail: 'The cluster refused list virtualmachines.' }] } }));
    await compare();
    expect(await screen.findByText(/lists 3 problems/i)).toBeInTheDocument();
    expect(screen.getByText(/refused list virtualmachines/)).toBeInTheDocument();
  });

  it('says a list was cut and that the command line has the whole of it', async () => {
    const added = Array.from({ length: 500 }, (_, i) => ({ uid: `u${i}`, name: `vm-${i}`, namespace: 'prod' }));
    serve(() => json({ ...diff, added, summary: { ...diff.summary, added: 700 }, truncated: { ...diff.truncated, added: true } }));
    await compare();
    expect(await screen.findByText(/first 500 of 700/)).toBeInTheDocument();
    expect(screen.getByText(/virtlens diff/)).toBeInTheDocument();
  });

  it('says how many changes and ambiguous UIDs the answer leaves out, never silently', async () => {
    serve(() => json({ ...diff, changed: [{ ...diff.changed[0], more: 1948 }], moreChanges: 1948, moreAmbiguous: 3 }));
    const { user } = await compare();
    expect(await screen.findByText(/1948 more changes of the VMs listed \(at most 50 for each VM\) are not shown/)).toBeInTheDocument();
    expect(screen.getByText(/3 more UIDs that more than one row holds are not listed/)).toBeInTheDocument();
    const row = within(screen.getByRole('table', { name: 'Changed VMs' })).getByText('prod/web-01').closest('tr')!;
    expect(within(row).getByText('1950 columns')).toBeInTheDocument();
    await user.click(within(row).getByRole('button', { name: /expand/i }));
    expect(await screen.findByText('1948 more changes of this VM are not shown.')).toBeInTheDocument();
  });

  it('says plainly when nothing differs', async () => {
    serve(() => json({ ...diff, summary: { added: 0, removed: 0, changed: 0, unchanged: 44 }, added: [], removed: [], changed: [], ambiguous: [] }));
    await compare();
    expect(await screen.findByText(/no VM was added, removed or changed/i)).toBeInTheDocument();
  });

  it('shows the server\'s reason when a file is refused, and no table', async () => {
    serve(() => json({ error: 'The new workbook (tuesday.xlsx) cannot be compared. This is not a VirtLens workbook.' }, 400));
    await compare();
    expect(await screen.findByText(/not a VirtLens workbook/)).toBeInTheDocument();
    expect(screen.queryByRole('table')).not.toBeInTheDocument();
  });

  it('announces the result in a live region and moves focus to its heading', async () => {
    await compare();
    const heading = await screen.findByRole('heading', { name: 'Differences' });
    await waitFor(() => expect(heading).toHaveFocus());
    expect(heading.closest('[aria-live="polite"]')).not.toBeNull();
  });

  it('announces an error in the same live region', async () => {
    serve(() => json({ error: 'The new workbook (tuesday.xlsx) cannot be compared.' }, 400));
    await compare();
    const msg = await screen.findByText(/cannot be compared/);
    expect(msg.closest('[aria-live]')).not.toBeNull();
  });
});
