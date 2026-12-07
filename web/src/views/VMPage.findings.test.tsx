import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { fakeServer } from '../test-server';
import { pageServer } from '../test-vmpage';
import { finding, findingsServer, nodeFinding, sampleFindings } from '../test-findings';
import VMPage from './VMPage';

vi.mock('@carbon/charts-react', () => ({
  GaugeChart: () => <div data-testid="gauge" />,
  LineChart: () => <div data-testid="line" />,
}));

beforeEach(() => {
  window.localStorage.clear();
  window.history.replaceState(null, '', '/vms/prod/web-01');
  fakeServer();
  pageServer();
});

describe('the findings on the VM page', () => {
  it('shows the VM own findings with severity, check, what and fix', async () => {
    findingsServer(() => sampleFindings({ nodeFindings: [] }));
    render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    const f = within(await screen.findByRole('region', { name: 'Findings' }));
    const row = await f.findByRole('row', { name: /Error.*VM001.*cannot run.*Check the image address/ });
    expect(within(row).getByRole('link', { name: /documentation/i })).toHaveAttribute('href', expect.stringContaining('kubevirt.io'));
  });

  it('makes no link from a documentation address that is not http or https', async () => {
    findingsServer(() => sampleFindings({ findings: [finding({ docUrl: 'javascript:alert(1)' })], nodeFindings: [] }));
    render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    const f = within(await screen.findByRole('region', { name: 'Findings' }));
    const row = await f.findByRole('row', { name: /Error.*VM001.*cannot run/ });
    expect(within(row).queryByRole('link', { name: /documentation/i })).not.toBeInTheDocument();
  });

  it('notes a finding about the node the VM runs on, apart from its own, with a link to the node', async () => {
    findingsServer();
    const user = userEvent.setup();
    render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    const f = within(await screen.findByRole('region', { name: 'Findings' }));
    expect(await f.findByRole('heading', { name: /node-3/ })).toBeInTheDocument();
    expect(f.getByText(/Node node-3 is cordoned/)).toBeInTheDocument();
    expect(f.getAllByRole('row', { name: /ND003/ })).toHaveLength(1);
    const link = f.getByRole('link', { name: 'node-3' });
    expect(link).toHaveAttribute('href', '/nodes/node-3');
    await user.click(link);
    await waitFor(() => expect(window.location.pathname + window.location.search).toBe('/nodes/node-3'));
  });

  it('shows no section for a VM with no findings and no node findings', async () => {
    const server = findingsServer(() => sampleFindings({ findings: [], nodeFindings: [] }));
    render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    await screen.findByRole('region', { name: 'Activity' });
    await waitFor(() => expect(server.calls.length).toBeGreaterThan(0));
    expect(screen.queryByRole('region', { name: 'Findings' })).toBeNull();
  });

  it('says some checks could not tell, beside the findings it has, instead of calling the list complete', async () => {
    findingsServer(() => sampleFindings({ nodeFindings: [], notices: ['ST008 (storage class near full) could not tell for 1 storage class.'] }));
    render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    const f = within(await screen.findByRole('region', { name: 'Findings' }));
    expect(await f.findByText(/could not tell/i)).toBeInTheDocument();
    expect(f.getByText(/ST008/)).toBeInTheDocument();
  });

  it('says the findings could not be read when they cannot, never that there are none, and keeps the page', async () => {
    findingsServer(() => ({ status: 502, error: 'The cluster did not answer.' }));
    render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    const f = within(await screen.findByRole('region', { name: 'Findings' }));
    expect(await f.findByText('Findings could not be loaded')).toBeInTheDocument();
    expect(f.getByText(/The cluster did not answer/)).toBeInTheDocument();
    expect(f.queryByText(/no findings/i)).toBeNull();
    expect(await screen.findByRole('region', { name: 'Activity' })).toBeInTheDocument();
  });

  it('asks again for the findings after a refresh', async () => {
    const server = findingsServer(() => sampleFindings({ findings: [finding({})], nodeFindings: [] }));
    const view = render(<VMPage ns="prod" name="web-01" version={0} pollMs={10} />);
    await screen.findByRole('region', { name: 'Findings' });
    const before = server.calls.length;
    view.rerender(<VMPage ns="prod" name="web-01" version={1} pollMs={10} />);
    await waitFor(() => expect(server.calls.length).toBe(before + 1));
  });

  it('shows a node finding alone when the VM has none of its own', async () => {
    findingsServer(() => sampleFindings({ findings: [], nodeFindings: [nodeFinding] }));
    render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    const f = within(await screen.findByRole('region', { name: 'Findings' }));
    expect(await f.findByText(/Node node-3 is cordoned/)).toBeInTheDocument();
    expect(f.queryByRole('row', { name: /VM001/ })).toBeNull();
  });

  it("lists the VM's own findings before the lines that list many VMs, and says this VM is one of them", async () => {
    const line = finding({
      id: 'VM012/cpu-model', check: 'VM012', severity: 'error', kind: 'vm', namespace: null, object: null, objectKind: 'VirtualMachines', link: null, message: '49 VMs use a CPU model.',
      related: Array.from({ length: 49 }, (_, i) => ({ kind: 'VirtualMachine', namespace: 'prod', name: `vm-${i}` })),
    });
    const own = finding({ id: 'VM017/prod/web-01', check: 'VM017', severity: 'info', message: 'VM prod/web-01 sets no limit.' });
    findingsServer(() => sampleFindings({ findings: [line, own], nodeFindings: [] }));
    render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    const f = within(await screen.findByRole('region', { name: 'Findings' }));
    const rows = await f.findAllByRole('row');
    expect(rows[1]).toHaveTextContent('VM017');
    expect(rows[2]).toHaveTextContent('VM012');
    expect(rows[2]).toHaveTextContent('Lists 49 VMs; this VM is one of them');
    expect(rows[1]).not.toHaveTextContent('this VM is one of them');
  });
});
