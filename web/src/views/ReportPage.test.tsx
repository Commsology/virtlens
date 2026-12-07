import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { fakeReports, LICENCE, RIGHTSIZE, SHOWBACK } from '../test-reports';
import ReportPage from './ReportPage';

// The report's own table is the inventory table, tested on its own; here it is a placeholder.
vi.mock('../components/InventoryTable', () => ({ default: ({ tableId }: { tableId: string }) => <div data-testid="report-table">{tableId}</div> }));

beforeEach(() => {
  window.history.replaceState(null, '', '/');
  sessionStorage.clear();
});
afterEach(() => vi.unstubAllGlobals());

describe('a report page', () => {
  it('shows a known zero as 0 and an unknown figure as not known with its reason, never 0', async () => {
    fakeReports();
    render(<ReportPage id="rightsize" version={0} />);
    expect(await screen.findByTestId('card-stopped-long-value')).toHaveTextContent('0');
    expect(screen.getByTestId('card-fewer-vcpus-value')).toHaveTextContent('7');
    const unknown = screen.getByTestId('card-less-memory');
    expect(within(unknown).getByTestId('card-less-memory-value')).toHaveTextContent('–');
    expect(unknown).toHaveTextContent('Not known. Usage over the last 7 days is being read in the background');
  });

  it('shows one short notice with the notes behind Show details, and the same wording once', async () => {
    const reason = 'OADP is installed but the cluster does not serve backups.velero.io, so its backups cannot be read.';
    fakeReports({
      rightsize: () => ({
        ...RIGHTSIZE,
        scope: 'The counts cover only the namespaces you can read.',
        notes: ['VirtLens reads snapshots and schedules. ' + reason, reason, 'A second note.'],
        sentences: [`No VM could be checked: ${reason}`],
        summary: { cards: [{ id: 'a', label: 'A', value: null, reason }], lists: [] },
      }),
    });
    const user = userEvent.setup();
    render(<ReportPage id="rightsize" version={0} />);
    const notice = await screen.findByTestId('report-notice');
    expect(screen.getAllByTestId('report-notice')).toHaveLength(1);
    expect(within(notice).getByText('Some figures here are not known or not complete')).toBeInTheDocument();
    expect(within(notice).getByText('A second note.')).not.toBeVisible();
    await user.click(within(notice).getByRole('button', { name: 'Show details' }));
    expect(within(notice).getByText('A second note.')).toBeVisible();
    expect(within(notice).getByText('VirtLens reads snapshots and schedules.')).toBeVisible();
    expect(within(notice).getByText('The counts cover only the namespaces you can read.')).toBeVisible();
    // The reason stays readable once, in the plain words; the card points to it and the notice does not repeat it.
    expect(screen.getByTestId('card-a-reason')).toHaveTextContent('Not known. The reason is given above.');
    expect(screen.getByRole('region', { name: 'In plain words' })).toHaveTextContent(reason);
    expect(within(notice).queryByText(reason)).not.toBeInTheDocument();
  });

  it('shows a card note that several cards share once', async () => {
    const note = 'A backup that selects a VM may not hold its disks.';
    fakeReports({
      rightsize: () => ({
        ...RIGHTSIZE,
        summary: { cards: [{ id: 'a', label: 'A', value: 1, note }, { id: 'b', label: 'B', value: 2, note }], lists: [] },
      }),
    });
    render(<ReportPage id="rightsize" version={0} />);
    await screen.findByTestId('card-b-value');
    expect(screen.getAllByText(note)).toHaveLength(1);
  });

  it("shows the thresholds with the flag that sets each, as VirtLens's own", async () => {
    fakeReports();
    render(<ReportPage id="rightsize" version={0} />);
    const box = await screen.findByRole('region', { name: "VirtLens's own thresholds" });
    expect(box).toHaveTextContent('Suggest fewer vCPUs when the 95th-percentile CPU use is below');
    expect(box).toHaveTextContent('20');
    expect(box).toHaveTextContent('--rightsize-cpu-percent');
    expect(box).toHaveTextContent('--rightsize-stopped-days');
    expect(box).toHaveTextContent("VirtLens's own thresholds, not a standard");
  });

  it('shows the report table below the summary', async () => {
    fakeReports();
    render(<ReportPage id="licence" version={0} />);
    expect(await screen.findByTestId('report-table')).toHaveTextContent('licence');
  });

  it('says a list that could not be made is not known, with its reason, and shows no rows for it', async () => {
    fakeReports({
      licence: () => ({
        ...LICENCE,
        summary: { ...LICENCE.summary, lists: [{ id: 'guest-os', title: 'Guest operating systems', rows: [], reason: 'You may not list VMs.' }] },
      }),
    });
    render(<ReportPage id="licence" version={0} />);
    expect(await screen.findByTestId('list-guest-os-reason')).toHaveTextContent('Not known. You may not list VMs.');
  });

  it('says a limited user is counted in their own namespaces only, and shows the notes and the lists', async () => {
    fakeReports();
    render(<ReportPage id="licence" version={0} />);
    expect(await screen.findByText('Covers only the namespaces you can read.')).toBeInTheDocument();
    expect(screen.getByText(/It makes no statement about how many licences are needed/)).toBeInTheDocument();
    const list = screen.getByRole('region', { name: 'Guest operating systems' });
    expect(list).toHaveTextContent('Red Hat Enterprise Linux 9.6');
    expect(list).toHaveTextContent('12');
    expect(list).toHaveTextContent('Not known');
    expect(screen.getByTestId('card-cores')).toHaveTextContent('Not known. Not known for 3 of 3 nodes');
  });

  it('shows a byte figure in binary units', async () => {
    fakeReports();
    render(<ReportPage id="showback" version={0} user="alice" />);
    expect(await screen.findByTestId('card-memory-value')).toHaveTextContent('44 GiB');
  });

  it('says so when the report cannot be read, and reads it again when the version changes', async () => {
    const server = fakeReports({}, (u) => (u.pathname === '/api/v1/reports/rightsize' ? new Response(JSON.stringify({ error: 'VirtLens could not read the cluster just now.' }), { status: 502, headers: { 'Content-Type': 'application/json' } }) : null));
    const { rerender } = render(<ReportPage id="rightsize" version={0} />);
    expect(await screen.findByRole('alert')).toHaveTextContent('VirtLens could not read the cluster just now.');
    rerender(<ReportPage id="rightsize" version={1} />);
    await waitFor(() => expect(server.reportCalls().length).toBe(2));
  });

  it('shows the thresholds of a report that draws none as nothing at all', async () => {
    fakeReports();
    render(<ReportPage id="licence" version={0} />);
    await screen.findByTestId('report-table');
    expect(screen.queryByRole('region', { name: "VirtLens's own thresholds" })).toBeNull();
  });
});

describe('the showback rates', () => {
  it('start from the server, give no amount until one is entered, and an amount is called an estimate and never a bill', async () => {
    fakeReports();
    render(<ReportPage id="showback" version={0} user="alice" />);
    await screen.findByTestId('card-vms-value');
    expect(screen.queryByRole('region', { name: 'Estimated monthly amounts' })).toBeNull();
    const user = userEvent.setup();
    await user.type(screen.getByLabelText('Currency label'), 'USD');
    await user.type(screen.getByLabelText('Rate per vCPU per month'), '10');
    await user.click(screen.getByRole('button', { name: 'Apply rates' }));
    const amounts = await screen.findByRole('region', { name: 'Estimated monthly amounts' });
    expect(amounts).toHaveTextContent('not a bill');
    expect(amounts).toHaveTextContent('team-a');
    expect(amounts).toHaveTextContent('120.00 USD');
    // A namespace with an unknown part has no total, shown as not known and never as a partial sum.
    const row = within(amounts).getByText('team-b').closest('tr')!;
    expect(within(row).getAllByText('–').length).toBeGreaterThan(0);
    expect(amounts).toHaveTextContent('Total');
  });

  it('are asked of the server as the request, and kept in this browser only', async () => {
    const server = fakeReports();
    render(<ReportPage id="showback" version={0} user="alice" />);
    await screen.findByTestId('card-vms-value');
    const user = userEvent.setup();
    await user.type(screen.getByLabelText('Currency label'), 'EUR');
    await user.type(screen.getByLabelText('Rate per GiB of memory per month'), '2.5');
    await user.click(screen.getByRole('button', { name: 'Apply rates' }));
    await screen.findByRole('region', { name: 'Estimated monthly amounts' });
    expect(server.reportRates().at(-1)).toEqual({ currency: 'EUR', memory: '2.5' });
    expect(server.reportCalls().at(-1)!.search).toBe('');
    expect(JSON.parse(localStorage.getItem('virtlens.showback.rates.alice')!)).toEqual({ currency: 'EUR', vcpu: '', memory: '2.5', storage: '' });
  });

  it('come back from the browser on the next visit, in the first request', async () => {
    localStorage.setItem('virtlens.showback.rates.alice', JSON.stringify({ currency: 'GBP', vcpu: '3', memory: '', storage: '' }));
    const server = fakeReports();
    render(<ReportPage id="showback" version={0} user="alice" />);
    await screen.findByRole('region', { name: 'Estimated monthly amounts' });
    expect(server.reportRates()[0]).toEqual({ currency: 'GBP', vcpu: '3' });
    expect(screen.getByLabelText('Rate per vCPU per month')).toHaveValue('3');
  });

  it('can be cleared, which forgets them and asks again without any', async () => {
    localStorage.setItem('virtlens.showback.rates.alice', JSON.stringify({ currency: 'GBP', vcpu: '3', memory: '', storage: '' }));
    const server = fakeReports();
    render(<ReportPage id="showback" version={0} user="alice" />);
    await screen.findByRole('region', { name: 'Estimated monthly amounts' });
    await userEvent.setup().click(screen.getByRole('button', { name: 'Clear rates' }));
    await waitFor(() => expect(screen.queryByRole('region', { name: 'Estimated monthly amounts' })).toBeNull());
    expect(localStorage.getItem('virtlens.showback.rates.alice')).toBeNull();
    expect(server.reportRates().at(-1)).toEqual({});
  });

  it('say a currency label the server would refuse as soon as it is typed, and do not ask the server', async () => {
    const server = fakeReports();
    render(<ReportPage id="showback" version={0} user="alice" />);
    await screen.findByTestId('card-vms-value');
    const user = userEvent.setup();
    await user.type(screen.getByLabelText('Currency label'), 'U$D1');
    expect(screen.getByText(/at most 8 letters or currency symbols/)).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Apply rates' }));
    expect(server.reportCalls().length).toBe(1);
    await user.clear(screen.getByLabelText('Currency label'));
    await user.type(screen.getByLabelText('Currency label'), 'USD');
    expect(screen.queryByText(/at most 8 letters or currency symbols/)).toBeNull();
  });

  it("for a user with no name stay in that tab's session and are never read from storage other visits share", async () => {
    fakeReports();
    const first = render(<ReportPage id="showback" version={0} user="" />);
    await screen.findByTestId('card-vms-value');
    const user = userEvent.setup();
    await user.type(screen.getByLabelText('Rate per vCPU per month'), '10');
    await user.click(screen.getByRole('button', { name: 'Apply rates' }));
    await screen.findByRole('region', { name: 'Estimated monthly amounts' });
    expect(Object.keys(localStorage).filter((k) => k.startsWith('virtlens.showback.rates'))).toEqual([]);
    first.unmount();
    // The same tab, reloaded, still has them.
    render(<ReportPage id="showback" version={0} user="" />);
    await screen.findByTestId('card-vms-value');
    expect(screen.getByLabelText('Rate per vCPU per month')).toHaveValue('10');
  });

  it("are not shown to another user with no name who opens the page in a new session, even if shared storage holds some", async () => {
    localStorage.setItem('virtlens.showback.rates.', JSON.stringify({ currency: '', vcpu: '99', memory: '', storage: '' }));
    fakeReports();
    render(<ReportPage id="showback" version={0} user="" />);
    await screen.findByTestId('card-vms-value');
    expect(screen.getByLabelText('Rate per vCPU per month')).toHaveValue('');
  });

  it('refuse a rate that is not a number before asking the server', async () => {
    const server = fakeReports();
    render(<ReportPage id="showback" version={0} user="alice" />);
    await screen.findByTestId('card-vms-value');
    const user = userEvent.setup();
    await user.type(screen.getByLabelText('Rate per vCPU per month'), 'abc');
    await user.click(screen.getByRole('button', { name: 'Apply rates' }));
    expect(await screen.findByText('A rate is a number of zero or more.')).toBeInTheDocument();
    expect(server.reportCalls().length).toBe(1);
    expect(localStorage.getItem('virtlens.showback.rates.alice')).toBeNull();
  });

  it('show the server\'s refusal of a rate', async () => {
    fakeReports({ showback: (_u, r) => ('vcpu' in r ? ({ error: 'x' } as never) : SHOWBACK) }, (u, r) =>
      u.pathname === '/api/v1/reports/showback' && 'vcpu' in r
        ? new Response(JSON.stringify({ error: 'The rates cannot be used: a rate is 0 to 1e+09.' }), { status: 400, headers: { 'Content-Type': 'application/json' } })
        : null,
    );
    render(<ReportPage id="showback" version={0} user="alice" />);
    await screen.findByTestId('card-vms-value');
    const user = userEvent.setup();
    await user.type(screen.getByLabelText('Rate per vCPU per month'), '99999999999');
    await user.click(screen.getByRole('button', { name: 'Apply rates' }));
    // Carbon's text inputs each hold an empty live region with the same role, so the message is found by its text.
    expect((await screen.findByText(/The rates cannot be used/)).closest('[role="alert"]')).not.toBeNull();
  });

  it('are kept for the signed-in user alone, so another user of the same browser does not see them', async () => {
    localStorage.setItem('virtlens.showback.rates.alice', JSON.stringify({ currency: 'GBP', vcpu: '3', memory: '', storage: '' }));
    const server = fakeReports();
    render(<ReportPage id="showback" version={0} user="bob" />);
    await screen.findByTestId('card-vms-value');
    expect(screen.getByLabelText('Rate per vCPU per month')).toHaveValue('');
    expect(server.reportRates()).toEqual([{}]);
    expect(localStorage.getItem('virtlens.showback.rates.alice')).not.toBeNull();
  });

  it('are never put in the address of a request, and rates kept before they were kept per user are forgotten', async () => {
    localStorage.setItem('virtlens.showback.rates', JSON.stringify({ currency: 'GBP', vcpu: '9', memory: '', storage: '' }));
    const server = fakeReports();
    render(<ReportPage id="showback" version={0} user="alice" />);
    await screen.findByTestId('card-vms-value');
    const user = userEvent.setup();
    await user.type(screen.getByLabelText('Rate per vCPU per month'), '10');
    await user.click(screen.getByRole('button', { name: 'Apply rates' }));
    await screen.findByRole('region', { name: 'Estimated monthly amounts' });
    expect(server.calls.map((u) => u.search).filter((q) => q !== '')).toEqual([]);
    expect(server.reportRates().at(-1)).toEqual({ vcpu: '10' });
    expect(localStorage.getItem('virtlens.showback.rates')).toBeNull();
  });

  it('are not offered on the other reports', async () => {
    fakeReports();
    render(<ReportPage id="rightsize" version={0} />);
    await screen.findByTestId('card-fewer-vcpus-value');
    expect(screen.queryByLabelText('Currency label')).toBeNull();
    expect(RIGHTSIZE.rates).toBeUndefined();
  });
});
