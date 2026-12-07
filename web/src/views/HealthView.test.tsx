import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { HealthFinding, HealthResult } from '../api/client';
import HealthView from './HealthView';

const finding = (over: Partial<HealthFinding>): HealthFinding => ({
  id: 'VM001/prod/web',
  check: 'VM001',
  severity: 'error',
  kind: 'vm',
  namespace: 'prod',
  object: 'web',
  objectKind: 'VirtualMachine',
  related: [],
  message: 'VM prod/web cannot run: its status is ErrImagePull.',
  impact: 'The VM cannot run, so whatever depends on it is down.',
  fix: 'Check the image address.',
  docUrl: 'https://kubevirt.io/monitoring/runbooks/VirtualMachineStuckInUnhealthyState.html',
  link: { table: 'vms', filters: ['namespace:eq:prod', 'name:eq:web'] },
  ...over,
});

const FINDINGS: HealthFinding[] = [
  finding({}),
  finding({ id: 'VM004/dev/db', check: 'VM004', severity: 'warning', namespace: 'dev', object: 'db', message: 'VM dev/db cannot be live-migrated.', link: { table: 'vms', filters: ['namespace:eq:dev', 'name:eq:db'] } }),
  finding({
    id: 'VM011', check: 'VM011', severity: 'info', namespace: null, object: null, link: null,
    related: [{ kind: 'VirtualMachine', namespace: 'dev', name: 'win1' }],
    message: '1 VM run Windows without Hyper-V enlightenments: dev/win1.',
  }),
];

function answer(over: Partial<HealthResult> = {}) {
  return (url: string): HealthResult => {
    const p = new URL(url).searchParams;
    const sev = p.getAll('severity');
    const kind = p.getAll('kind');
    const ns = p.getAll('ns');
    const kept = FINDINGS.filter((f) => (!kind.length || kind.includes(f.kind)) && (!ns.length || ns.includes(f.namespace ?? '')));
    const counts = { error: 0, warning: 0, info: 0 };
    kept.forEach((f) => counts[f.severity]++);
    const shown = kept.filter((f) => !sev.length || sev.includes(f.severity));
    return { counts, total: shown.length, findings: shown, notices: [], kinds: ['vm'], namespaces: ['dev', 'prod'], ...over };
  };
}

let calls: string[];
function serve(make: (url: string) => HealthResult | Response) {
  calls = [];
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: Request) => {
      calls.push(input.url);
      const out = make(input.url);
      return out instanceof Response ? out : new Response(JSON.stringify(out), { status: 200, headers: { 'Content-Type': 'application/json' } });
    }),
  );
}

beforeEach(() => window.history.replaceState(null, '', '/health'));

describe('the Health view', () => {
  it('counts the findings per severity and lists them worst first', async () => {
    serve(answer());
    render(<HealthView />);
    expect(await screen.findByText(/VM prod\/web cannot run/)).toBeInTheDocument();
    expect(screen.getByRole('tab', { name: /Error \(1\)/ })).toBeInTheDocument();
    expect(screen.getByRole('tab', { name: /Warning \(1\)/ })).toBeInTheDocument();
    expect(screen.getByRole('tab', { name: /Info \(1\)/ })).toBeInTheDocument();
    const rows = screen.getAllByRole('row').slice(1);
    expect(rows[0]).toHaveTextContent('VM001');
    expect(rows[2]).toHaveTextContent('VM011');
  });

  it('expands a row to its impact, fix, documentation link and a link to the object row', async () => {
    serve(answer());
    const user = userEvent.setup();
    render(<HealthView />);
    await screen.findByText(/VM prod\/web cannot run/);
    expect(screen.queryByText('Check the image address.')).not.toBeInTheDocument();
    await user.click(screen.getAllByRole('button', { name: /expand/i })[0]);
    expect(screen.getByText('The VM cannot run, so whatever depends on it is down.')).toBeInTheDocument();
    expect(screen.getByText('Check the image address.')).toBeInTheDocument();
    const doc = screen.getByRole('link', { name: /documentation/i });
    expect(doc).toHaveAttribute('href', 'https://kubevirt.io/monitoring/runbooks/VirtualMachineStuckInUnhealthyState.html');
    expect(doc).toHaveAttribute('rel', expect.stringContaining('noopener'));
    const row = screen.getByRole('link', { name: /open .* in the vms table/i });
    expect(row).toHaveAttribute('href', '/vms?filter=namespace:eq:prod&filter=name:eq:web');
  });

  it('makes no link from a documentation address that is not http or https', async () => {
    const bad = [finding({ docUrl: 'javascript:alert(1)' })];
    serve(answer({ findings: bad, total: 1, counts: { error: 1, warning: 0, info: 0 } }));
    const user = userEvent.setup();
    render(<HealthView />);
    await screen.findByText(/VM prod\/web cannot run/);
    await user.click(screen.getAllByRole('button', { name: /expand/i })[0]);
    expect(screen.queryByRole('link', { name: /documentation/i })).not.toBeInTheDocument();
    expect(screen.getByText('Check the image address.')).toBeInTheDocument();
  });

  it('opens a node at its page, and has no namespace for it', async () => {
    const nodeF = finding({ id: 'ND003/node-5', check: 'ND003', kind: 'node', namespace: null, object: 'node-5', objectKind: 'Node', message: 'Node node-5 is cordoned.', link: { table: 'nodes', filters: ['name:eq:node-5'] } });
    serve(() => ({ counts: { error: 0, warning: 1, info: 0 }, total: 1, findings: [nodeF], notices: [], kinds: ['node'], namespaces: [] }));
    const user = userEvent.setup();
    render(<HealthView />);
    await screen.findByText(/Node node-5 is cordoned/);
    expect(screen.getByRole('link', { name: 'node-5' })).toHaveAttribute('href', '/nodes/node-5');
    expect(screen.queryByText(/null/)).toBeNull();
    await user.click(screen.getAllByRole('button', { name: /expand/i })[0]);
    expect(screen.getByRole('link', { name: 'Open the page of node-5' })).toHaveAttribute('href', '/nodes/node-5');
  });

  it('shows a finding with no link as text and offers no link to a table', async () => {
    const alert = finding({ id: 'PL003/UnsupportedHCOModification', check: 'PL003', kind: 'platform', namespace: null, object: 'UnsupportedHCOModification', objectKind: 'Alert', message: 'An alert is firing.', link: null });
    serve(() => ({ counts: { error: 0, warning: 0, info: 1 }, total: 1, findings: [alert], notices: [], kinds: ['platform'], namespaces: [] }));
    const user = userEvent.setup();
    render(<HealthView />);
    await screen.findByText('An alert is firing.');
    expect(screen.getByText('UnsupportedHCOModification')).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'UnsupportedHCOModification' })).toBeNull();
    await user.click(screen.getAllByRole('button', { name: /expand/i })[0]);
    expect(screen.queryByRole('link', { name: /^open /i })).toBeNull();
  });

  it('lists the VMs of a fleet line under Related', async () => {
    serve(answer());
    const user = userEvent.setup();
    render(<HealthView />);
    await screen.findByText(/Windows without Hyper-V/);
    const expanders = screen.getAllByRole('button', { name: /expand/i });
    await user.click(expanders[2]);
    expect(screen.getByText('dev/win1', { selector: 'li' })).toBeInTheDocument();
  });

  it('filters by severity, type and namespace, and keeps the choice in the address', async () => {
    serve(answer());
    const user = userEvent.setup();
    render(<HealthView />);
    await screen.findByText(/VM prod\/web cannot run/);
    await user.click(screen.getByRole('tab', { name: /Warning/ }));
    await waitFor(() => expect(calls.at(-1)).toContain('severity=warning'));
    expect(window.location.search).toContain('severity=warning');
    expect(await screen.findByText(/cannot be live-migrated/)).toBeInTheDocument();
    expect(screen.queryByText(/VM prod\/web cannot run/)).not.toBeInTheDocument();
    await user.selectOptions(screen.getByLabelText('Namespace'), 'prod');
    await waitFor(() => expect(calls.at(-1)).toContain('ns=prod'));
    expect(window.location.search).toContain('ns=prod');
    expect(await screen.findByText('No findings match these filters.')).toBeInTheDocument();
  });

  it('opens the view a path names', async () => {
    window.history.replaceState(null, '', '/health?severity=info&kind=vm');
    serve(answer());
    render(<HealthView />);
    expect(await screen.findByText(/Windows without Hyper-V/)).toBeInTheDocument();
    expect(calls[0]).toContain('severity=info');
    expect(calls[0]).toContain('kind=vm');
    expect(screen.getByRole('tab', { name: /Info/ })).toHaveAttribute('aria-selected', 'true');
  });

  it('says what could not be checked, and does not call an empty list healthy', async () => {
    serve(answer({ findings: [], total: 0, counts: { error: 0, warning: 0, info: 0 }, notices: ['VM008 (CPU ready) was not checked: no metrics were read for this snapshot.'] }));
    render(<HealthView />);
    expect(await screen.findByText(/VM008 \(CPU ready\) was not checked/)).toBeInTheDocument();
    expect(screen.getByText('Some checks could not tell')).toBeInTheDocument();
    expect(screen.getByText(/No findings, but some checks could not tell/)).toBeInTheDocument();
    expect(screen.queryByText(/every check that could run found nothing/i)).not.toBeInTheDocument();
  });

  it('says so plainly when every check ran and found nothing', async () => {
    serve(answer({ findings: [], total: 0, counts: { error: 0, warning: 0, info: 0 }, notices: [] }));
    render(<HealthView />);
    expect(await screen.findByText(/every check that could run found nothing/i)).toBeInTheDocument();
  });

  it('shows an error, not an empty table, when the findings cannot be read', async () => {
    serve(() => new Response(JSON.stringify({ error: 'could not read the inventory' }), { status: 502, headers: { 'Content-Type': 'application/json' } }));
    render(<HealthView />);
    const alert = await screen.findByRole('alert');
    expect(within(alert).getByText(/Could not read the findings/)).toBeInTheDocument();
    expect(screen.queryByText(/No findings/)).not.toBeInTheDocument();
  });

  it('reads again when the data version changes', async () => {
    serve(answer());
    const { rerender } = render(<HealthView version={0} />);
    await screen.findByText(/VM prod\/web cannot run/);
    const before = calls.length;
    rerender(<HealthView version={1} />);
    await waitFor(() => expect(calls.length).toBeGreaterThan(before));
  });
});
