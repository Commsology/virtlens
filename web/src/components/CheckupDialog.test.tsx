import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import CheckupDialog from './CheckupDialog';

interface Call {
  path: string;
  csrf: string | null;
  body: Record<string, unknown>;
}
let calls: Call[];
let answer: (call: Call) => Response;

const json = (status: number, body: unknown) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

const PREFLIGHT = {
  plan: {
    kind: 'network-latency', title: 'Network latency', namespace: 'team-a', image: 'registry.example/latency:v4.21.0', timeoutMinutes: 5,
    serviceAccount: 'vm-latency-checkup-sa',
    objects: [
      { kind: 'ConfigMap', name: 'virtlens-latency-<run id>', purpose: 'holds the checkup input and result' },
      { kind: 'Job', name: 'virtlens-latency-<run id>', purpose: 'runs the checkup image once' },
    ],
    notes: ['VirtLens makes one ConfigMap and one Job in team-a, with your own token.', 'VirtLens never makes the service account, roles or role bindings the checkup needs.'],
  },
  permissions: { namespace: 'team-a', objects: [{ kind: 'ServiceAccount', name: 'vm-latency-checkup-sa', state: 'present' }], allPresent: true, anyMissing: false, yaml: 'kind: ServiceAccount' },
  confirmNamespace: 'team-a',
  confirmToken: 'token-1',
};

beforeEach(() => {
  calls = [];
  answer = (c) => (c.path.endsWith('/preflight') ? json(200, PREFLIGHT) : json(202, { runId: '0a1b2c3d4e', namespace: 'team-a', configMap: 'virtlens-latency-0a1b2c3d4e', job: 'virtlens-latency-0a1b2c3d4e', image: 'x' }));
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: Request | string, init?: RequestInit) => {
      const url = new URL(typeof input === 'string' ? input : input.url, 'http://localhost');
      const headers = new Headers(init?.headers);
      const call = { path: url.pathname, csrf: headers.get('X-CSRF-Token'), body: JSON.parse(String(init?.body ?? '{}')) };
      calls.push(call);
      return answer(call);
    }),
  );
});
afterEach(() => vi.unstubAllGlobals());

const open = (extra: Partial<{ onClose: () => void; onStarted: (id: string) => void }> = {}) =>
  render(<CheckupDialog open csrfToken="csrf-1" onClose={extra.onClose ?? (() => {})} onStarted={extra.onStarted ?? (() => {})} />);

async function fillLatency(user: ReturnType<typeof userEvent.setup>) {
  await user.type(screen.getByRole('textbox', { name: 'Namespace' }), 'team-a');
  await user.type(screen.getByRole('textbox', { name: 'Network attachment definition' }), 'blue');
}

describe('the checkup dialog, first step', () => {
  it('is a dialog that offers the two checkups and the fields of the one chosen', async () => {
    const user = userEvent.setup();
    open();
    expect(screen.getByRole('dialog', { name: 'Run a checkup' })).toBeInTheDocument();
    expect(screen.getByRole('radio', { name: 'Network latency' })).toBeChecked();
    for (const f of ['Namespace', 'Network attachment definition', 'Sample duration (seconds)', 'Greatest latency to accept (milliseconds)', 'Source node', 'Target node', 'Timeout (minutes)']) {
      expect(screen.getByRole('textbox', { name: f })).toBeInTheDocument();
    }
    expect(screen.queryByRole('textbox', { name: 'Storage class' })).not.toBeInTheDocument();
    await user.click(screen.getByRole('radio', { name: 'Storage' }));
    expect(screen.getByRole('textbox', { name: 'Storage class' })).toBeInTheDocument();
    expect(screen.queryByRole('textbox', { name: 'Network attachment definition' })).not.toBeInTheDocument();
  });

  it('sends only what was filled in, as the numbers they are, with the CSRF token, and makes nothing yet', async () => {
    const user = userEvent.setup();
    open();
    await fillLatency(user);
    await user.type(screen.getByRole('textbox', { name: 'Sample duration (seconds)' }), '5');
    await user.type(screen.getByRole('textbox', { name: 'Timeout (minutes)' }), '6');
    await user.click(screen.getByRole('button', { name: 'Review the checkup' }));
    await screen.findByText('Confirm the checkup');
    expect(calls).toHaveLength(1);
    expect(calls[0]).toEqual({ path: '/api/v1/checkups/preflight', csrf: 'csrf-1', body: { kind: 'network-latency', namespace: 'team-a', networkAttachmentDefinition: 'blue', sampleDurationSeconds: 5, timeoutMinutes: 6 } });
  });

  it('shows each problem the server found under its own field', async () => {
    const user = userEvent.setup();
    answer = () => json(422, { error: 'no', problems: [{ field: 'namespace', message: 'team-b is not a namespace you can read' }, { field: 'networkAttachmentDefinition', message: 'red is not a network attachment definition in team-b that you can read' }] });
    open();
    await fillLatency(user);
    await user.click(screen.getByRole('button', { name: 'Review the checkup' }));
    expect(await screen.findByText('team-b is not a namespace you can read')).toBeInTheDocument();
    expect(screen.getByText(/red is not a network attachment definition/)).toBeInTheDocument();
    expect(screen.getByRole('textbox', { name: 'Namespace' })).toHaveAttribute('aria-invalid', 'true');
    expect(screen.queryByText('Confirm the checkup')).not.toBeInTheDocument();
  });

  it('says so when the checkup cannot be reviewed at all', async () => {
    const user = userEvent.setup();
    answer = () => json(502, { error: 'VirtLens could not reach the cluster. Nothing was changed. Try again in a moment.' });
    open();
    await fillLatency(user);
    await user.click(screen.getByRole('button', { name: 'Review the checkup' }));
    expect(await screen.findByText(/could not reach the cluster/)).toBeInTheDocument();
  });
});

describe('the checkup dialog, confirmation', () => {
  async function toConfirm(user: ReturnType<typeof userEvent.setup>) {
    open();
    await fillLatency(user);
    await user.click(screen.getByRole('button', { name: 'Review the checkup' }));
    await screen.findByText('Confirm the checkup');
  }

  it('names the namespace, what will be made, that it runs a Job with this image, and what the service account does', async () => {
    const user = userEvent.setup();
    await toConfirm(user);
    const dialog = screen.getByRole('dialog');
    expect(within(dialog).getByText(/VirtLens makes one ConfigMap and one Job in team-a/)).toBeInTheDocument();
    expect(within(dialog).getByText(/never makes the service account/)).toBeInTheDocument();
    expect(within(dialog).getByText('registry.example/latency:v4.21.0')).toBeInTheDocument();
    expect(within(dialog).getAllByText('virtlens-latency-<run id>')).toHaveLength(2);
    expect(within(dialog).getByText('Job')).toBeInTheDocument();
  });

  it('runs only after the namespace is typed exactly, and sends the confirmation of this very request', async () => {
    const user = userEvent.setup();
    await toConfirm(user);
    const run = screen.getByRole('button', { name: 'Run checkup' });
    expect(run).toBeDisabled();
    const typed = screen.getByRole('textbox', { name: 'Type the namespace name to confirm' });
    await user.type(typed, 'team-A');
    expect(run).toBeDisabled();
    await user.clear(typed);
    await user.type(typed, 'team-a');
    expect(run).toBeEnabled();
    await user.click(run);
    expect(await screen.findByText(/0a1b2c3d4e/)).toBeInTheDocument();
    expect(calls[1]).toEqual({
      path: '/api/v1/checkups/run', csrf: 'csrf-1',
      body: { kind: 'network-latency', namespace: 'team-a', networkAttachmentDefinition: 'blue', confirmNamespace: 'team-a', confirmToken: 'token-1' },
    });
  });

  it('tells the page the run started, once', async () => {
    const user = userEvent.setup();
    const onStarted = vi.fn();
    open({ onStarted });
    await fillLatency(user);
    await user.click(screen.getByRole('button', { name: 'Review the checkup' }));
    await user.type(await screen.findByRole('textbox', { name: 'Type the namespace name to confirm' }), 'team-a');
    await user.click(screen.getByRole('button', { name: 'Run checkup' }));
    await waitFor(() => expect(onStarted).toHaveBeenCalledWith('0a1b2c3d4e'));
    expect(onStarted).toHaveBeenCalledTimes(1);
  });

  it('cannot run when a service account, role or binding is missing, and shows the YAML to apply instead', async () => {
    const user = userEvent.setup();
    answer = (c) =>
      c.path.endsWith('/preflight')
        ? json(200, { ...PREFLIGHT, permissions: { ...PREFLIGHT.permissions, allPresent: false, anyMissing: true, objects: [{ kind: 'ServiceAccount', name: 'vm-latency-checkup-sa', state: 'missing' }], yaml: 'kind: ServiceAccount\nmetadata:\n  name: vm-latency-checkup-sa' } })
        : json(500, {});
    await toConfirm(user);
    expect(screen.getAllByText(/vm-latency-checkup-sa/).length).toBeGreaterThan(1); // in the list of what it runs with and in the YAML
    expect(screen.getByText(/Apply this, or ask an administrator to/)).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Run checkup' })).not.toBeInTheDocument();
  });

  it('says a permission it could not look for is not known, and still lets the person run', async () => {
    const user = userEvent.setup();
    answer = (c) =>
      c.path.endsWith('/preflight')
        ? json(200, { ...PREFLIGHT, permissions: { ...PREFLIGHT.permissions, allPresent: false, anyMissing: false, objects: [{ kind: 'Role', name: 'kiagnose-configmap-access', state: 'not known', detail: 'your rights do not allow reading it' }] } })
        : json(202, { runId: '1b2c3d4e5f', namespace: 'team-a', configMap: 'c', job: 'j', image: 'x' });
    await toConfirm(user);
    expect(screen.getByText(/not known/i)).toBeInTheDocument();
    await user.type(screen.getByRole('textbox', { name: 'Type the namespace name to confirm' }), 'team-a');
    expect(screen.getByRole('button', { name: 'Run checkup' })).toBeEnabled();
  });

  it('shows what the server refused with, in the dialog, and does not say the run started', async () => {
    const user = userEvent.setup();
    answer = (c) => (c.path.endsWith('/preflight') ? json(200, PREFLIGHT) : json(409, { error: 'A checkup started by VirtLens is still running in team-a. Wait for it to finish.', code: 'busy' }));
    await toConfirm(user);
    await user.type(screen.getByRole('textbox', { name: 'Type the namespace name to confirm' }), 'team-a');
    await user.click(screen.getByRole('button', { name: 'Run checkup' }));
    expect(await screen.findByText(/still running in team-a/)).toBeInTheDocument();
    expect(screen.queryByText(/Started/)).not.toBeInTheDocument();
  });

  it('goes back to the form with what was typed', async () => {
    const user = userEvent.setup();
    await toConfirm(user);
    await user.click(screen.getByRole('button', { name: 'Back' }));
    expect(screen.getByRole('textbox', { name: 'Namespace' })).toHaveValue('team-a');
  });
});

describe('the checkup dialog by keyboard', () => {
  it('puts focus in the dialog, takes the form and the confirmation with Tab and Enter, and closes with Escape', async () => {
    const user = userEvent.setup();
    const onClose = vi.fn();
    open({ onClose });
    expect(screen.getByRole('dialog')).toContainElement(document.activeElement as HTMLElement);
    await user.keyboard('{Tab}');
    expect(screen.getByRole('dialog')).toContainElement(document.activeElement as HTMLElement);
    await user.type(screen.getByRole('textbox', { name: 'Namespace' }), 'team-a');
    await user.type(screen.getByRole('textbox', { name: 'Network attachment definition' }), 'blue{Enter}');
    await screen.findByText('Confirm the checkup');
    await user.type(screen.getByRole('textbox', { name: 'Type the namespace name to confirm' }), 'team-a{Enter}');
    expect(await screen.findByText(/0a1b2c3d4e/)).toBeInTheDocument();
    await user.keyboard('{Escape}');
    expect(onClose).toHaveBeenCalled();
  });

  it('does not run on Enter while the typed namespace is wrong', async () => {
    const user = userEvent.setup();
    open();
    await fillLatency(user);
    await user.keyboard('{Enter}');
    await user.type(await screen.findByRole('textbox', { name: 'Type the namespace name to confirm' }), 'team-b{Enter}');
    expect(calls.filter((c) => c.path.endsWith('/run'))).toHaveLength(0);
  });

  it('is not rendered when closed', () => {
    render(<CheckupDialog open={false} csrfToken="c" onClose={() => {}} onStarted={() => {}} />);
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });
});
