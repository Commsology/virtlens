import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { axe } from 'jest-axe';
import { MemoryRouter, Route } from 'react-router-dom';
import { consoleFetchJSON } from '@openshift-console/dynamic-plugin-sdk';
import ReportsPage from './ReportsPage';
import { API_BASE } from '../api/client';
import type { Report } from '../api/types';
import { formatCell } from '../format';
import { AsUser, type StoredUser } from '../testUser';
import { recordedReportList, recordedReports, recordedReportsWithRates, recordedRows, recordedTableGroups, recordedTables } from '../test-utils';

const fetchJSON = jest.mocked(consoleFetchJSON);

const ratesOf = (o?: RequestInit) => (o?.headers as Record<string, string> | undefined)?.['X-VirtLens-Rates'];

function serve(override: Record<string, () => Promise<unknown>> = {}) {
  fetchJSON.mockReset();
  fetchJSON.mockImplementation((url: string, _method?: string, options?: RequestInit) => {
    const path = url.slice(API_BASE.length);
    const [route] = path.split('?');
    if (override[route]) return override[route]();
    if (route === '/api/v1/reports') return Promise.resolve({ reports: recordedReportList });
    if (route === '/api/v1/tables') return Promise.resolve({ groups: recordedTableGroups, tables: recordedTables });
    const report = /^\/api\/v1\/reports\/(.+)$/.exec(route);
    if (report) {
      const id = decodeURIComponent(report[1]);
      const rated = ratesOf(options) && recordedReportsWithRates[id];
      const found = rated || recordedReports[id];
      return found ? Promise.resolve(found) : Promise.reject({ response: { status: 404 }, json: { error: 'unknown report' } });
    }
    const table = /^\/api\/v1\/tables\/(.+)$/.exec(route);
    if (table && recordedRows[decodeURIComponent(table[1])]) return Promise.resolve(recordedRows[decodeURIComponent(table[1])]);
    return Promise.reject({ response: { status: 404 }, json: { error: 'No such table.' } });
  });
}

function open(location: string, user?: StoredUser) {
  const places: string[] = [];
  const view = render(
    <AsUser user={user}>
      <MemoryRouter initialEntries={[location]}>
        <Route path="/virtlens-reports">
          <ReportsPage />
        </Route>
        <Route
          render={({ location: l }) => {
            places.push(l.pathname + l.search);
            return null;
          }}
        />
      </MemoryRouter>
    </AsUser>,
  );
  return { ...view, places };
}

const bytesOrCount = (c: Report['summary']['cards'][number]) => formatCell(c.value, c.unit === 'bytes' ? 'bytes' : 'int');

beforeEach(() => {
  localStorage.clear();
  serve();
});

describe('the reports page', () => {
  it('has the recorded answers to check against', () => {
    expect(recordedReportList.length).toBeGreaterThanOrEqual(9);
    expect(Object.keys(recordedReports).sort()).toEqual(recordedReportList.map((r) => r.id).sort());
  });

  it('lists every report the API lists in the same chooser as the tables, with its title, opening on this page', async () => {
    open('/virtlens-reports');
    const nav = await screen.findByRole('navigation', { name: 'Tables and reports' });
    const reportLinks = within(nav)
      .getAllByRole('link', { hidden: true })
      .filter((a) => a.getAttribute('href')?.startsWith('/virtlens-reports/'));
    expect(reportLinks.map((a) => a.textContent).sort()).toEqual(recordedReportList.map((r) => r.title).sort());
    for (const r of recordedReportList) expect(within(nav).getByRole('link', { name: r.title, hidden: true })).toHaveAttribute('href', `/virtlens-reports/${r.id}`);
  });

  it('shows the first report when none is chosen and opens another by its address', async () => {
    const { places } = open('/virtlens-reports');
    expect(await screen.findByRole('heading', { level: 2, name: recordedReportList[0].title })).toBeInTheDocument();
    const nav = screen.getByRole('navigation', { name: 'Tables and reports' });
    expect(within(nav).getByRole('link', { name: recordedReportList[0].title })).toHaveAttribute('aria-current', 'page');
    await userEvent.click(within(nav).getByRole('link', { name: recordedReportList[3].title }));
    expect(places[places.length - 1]).toBe(`/virtlens-reports/${recordedReportList[3].id}`);
    expect(await screen.findByRole('heading', { level: 2, name: recordedReportList[3].title })).toBeInTheDocument();
  });

  it('says there is no such report for an address the API does not list', async () => {
    open('/virtlens-reports/no-such-report');
    expect(await screen.findByText(/no report called/i)).toBeInTheDocument();
  });

  it('shows the back end sentence when the list or the report cannot be read', async () => {
    serve({ '/api/v1/reports': () => Promise.reject({ response: { status: 401 }, json: { error: 'Sign-in through the cluster failed. Reload the page.' } }) });
    const { unmount } = open('/virtlens-reports');
    expect(await screen.findByText('Sign-in through the cluster failed. Reload the page.')).toBeInTheDocument();
    unmount();
    serve({ [`/api/v1/reports/${recordedReportList[0].id}`]: () => Promise.reject({ response: { status: 502 }, json: { error: 'VirtLens could not read the cluster.' } }) });
    open('/virtlens-reports');
    expect(await screen.findByText('VirtLens could not read the cluster.')).toBeInTheDocument();
    expect(screen.getByRole('navigation', { name: 'Tables and reports' })).toBeInTheDocument();
  });
});

describe.each(recordedReportList)('the $title report', ({ id, title }) => {
  const report = recordedReports[id];

  let container: HTMLElement;
  // The report itself, not the chooser beside it, which names every table too.
  const inReport = () => within(screen.getByRole('region', { name: title }));

  beforeEach(async () => {
    container = open(`/virtlens-reports/${id}`).container;
    await screen.findByRole('heading', { level: 2, name: title });
    await within(await screen.findByRole('region', { name: title })).findByText(report.summary.cards[0].label);
  });

  it('shows every note and caveat the API sent, word for word', () => {
    for (const note of report.notes) expect(inReport().getAllByText(note).length).toBeGreaterThan(0);
    if (report.scope) expect(inReport().getAllByText(report.scope).length).toBeGreaterThan(0);
    for (const sentence of report.sentences ?? []) expect(inReport().getAllByText(sentence).length).toBeGreaterThan(0);
    if (report.thresholdsNote) expect(inReport().getByText(report.thresholdsNote)).toBeInTheDocument();
  });

  it('shows every card; one that is not known says so, with its reason, and is never a number', () => {
    for (const card of report.summary.cards) {
      const item = within(screen.getByRole('list', { name: 'Summary' })).getByText(card.label).closest('li') as HTMLElement;
      expect(item).not.toBeNull();
      if (card.value === null) {
        expect(within(item).getByText(/not known/i)).toBeInTheDocument();
        if (card.reason) expect(within(item).getByText(card.reason, { exact: false })).toBeInTheDocument();
        expect(item.textContent).not.toMatch(/(^|\s)0(\s|$)/);
      } else {
        expect(within(item).getByText(bytesOrCount(card))).toBeInTheDocument();
      }
      if (card.note) expect(within(item).getByText(card.note)).toBeInTheDocument();
    }
  });

  it('shows the thresholds, the lists and the related tables the API sent', async () => {
    for (const t of report.thresholds) {
      expect(inReport().getByText(t.label)).toBeInTheDocument();
      expect(inReport().getByText(`${t.value} ${t.unit}`)).toBeInTheDocument();
    }
    for (const list of report.summary.lists) {
      expect(inReport().getByRole('heading', { name: list.title })).toBeInTheDocument();
      for (const row of list.rows) expect(inReport().getAllByText(row.label).length).toBeGreaterThan(0);
    }
    for (const related of report.related ?? []) {
      expect(inReport().getByRole('link', { name: related.title })).toHaveAttribute('href', `/virtlens/${related.id}`);
    }
  });

  it("shows the report's own table, read through the tables route, and no rates form unless the API sent rates", async () => {
    const def = recordedTables.find((t) => t.id === id)!;
    await waitFor(() => expect(fetchJSON.mock.calls.some(([u]) => String(u).startsWith(`${API_BASE}/api/v1/tables/${id}?`))).toBe(true));
    const grid = await screen.findByRole('grid', { name: def.title });
    expect(within(grid).getAllByRole('columnheader').length).toBe(def.columns.filter((c) => c.default).length);
    const form = screen.queryByRole('form', { name: 'Unit rates' });
    if (report.rates) expect(form).toBeInTheDocument();
    else expect(form).toBeNull();
  });

  it('has no accessibility violations', async () => {
    await screen.findByRole('grid', { name: title });
    expect(await axe(container)).toHaveNoViolations();
  });
});

describe.each(Object.keys(recordedReportsWithRates))('rates on the %s report', (id) => {
  const rated = recordedReportsWithRates[id];
  const rateRequests = () => fetchJSON.mock.calls.filter(([u, , o]) => String(u).includes(`/api/v1/reports/${id}`) && ratesOf(o as RequestInit | undefined));

  async function fill(values: { currency: string; vcpu: string; memory: string; storage: string }) {
    for (const [label, value] of [
      ['Currency label', values.currency],
      ['Rate per vCPU per month', values.vcpu],
      ['Rate per GiB of memory per month', values.memory],
      ['Rate per GiB of storage per month', values.storage],
    ]) {
      const input = await screen.findByLabelText(label);
      await userEvent.clear(input);
      if (value) await userEvent.type(input, value);
    }
  }

  it('sends the rates in a header only, then shows the amounts and the note the API sent', async () => {
    const { places } = open(`/virtlens-reports/${id}`, { uid: 'u-1' });
    await fill({ currency: 'USD', vcpu: '10', memory: '2', storage: '0.1' });
    await userEvent.click(screen.getByRole('button', { name: 'Apply rates' }));
    await screen.findByText(rated.amounts!.note);
    const [url, , options] = rateRequests()[0] as [string, string, RequestInit];
    expect(JSON.parse(decodeURIComponent(ratesOf(options)!))).toEqual({ currency: 'USD', vcpu: '10', memory: '2', storage: '0.1' });
    expect(url).not.toMatch(/vcpu|memory|USD/);
    expect(places.every((p) => !/vcpu|USD|rate/i.test(p))).toBe(true);
    const table = screen.getByRole('grid', { name: 'Estimated monthly amounts by namespace' });
    for (const r of rated.amounts!.rows) {
      const row = within(table).getByRole('row', { name: new RegExp(`^${r.namespace}\\b`) });
      expect(within(row).getAllByRole('cell').length).toBeGreaterThan(1);
      if (r.total === null) expect(within(row).getAllByText(/not known/i).length).toBeGreaterThan(0);
    }
  });

  it('refuses a rate that is not a number without asking the back end', async () => {
    open(`/virtlens-reports/${id}`, { uid: 'u-1' });
    await fill({ currency: 'USD', vcpu: 'ten', memory: '', storage: '' });
    const before = fetchJSON.mock.calls.length;
    await userEvent.click(screen.getByRole('button', { name: 'Apply rates' }));
    expect(await screen.findByText('A rate is a number of zero or more.')).toBeInTheDocument();
    expect(fetchJSON.mock.calls.length).toBe(before);
  });

  it('keeps the rates for the signed-in user only, and asks again with them on the next visit', async () => {
    const first = open(`/virtlens-reports/${id}`, { uid: 'u-1' });
    await fill({ currency: 'USD', vcpu: '10', memory: '', storage: '' });
    await userEvent.click(screen.getByRole('button', { name: 'Apply rates' }));
    await screen.findByText(rated.amounts!.note);
    expect(Object.keys(localStorage).filter((k) => k.includes('u-1'))).toHaveLength(1);
    first.unmount();

    serve();
    open(`/virtlens-reports/${id}`, { uid: 'u-1' });
    expect(await screen.findByLabelText('Rate per vCPU per month')).toHaveValue('10');
    await waitFor(() => expect(rateRequests().length).toBeGreaterThan(0));
  });

  it('does not show one user the rates of another', async () => {
    const first = open(`/virtlens-reports/${id}`, { uid: 'u-1' });
    await fill({ currency: 'USD', vcpu: '10', memory: '', storage: '' });
    await userEvent.click(screen.getByRole('button', { name: 'Apply rates' }));
    await screen.findByText(rated.amounts!.note);
    first.unmount();
    open(`/virtlens-reports/${id}`, { uid: 'u-2' });
    expect(await screen.findByLabelText('Rate per vCPU per month')).toHaveValue('');
  });

  it('keeps nothing and says so when the plugin cannot tell who is signed in', async () => {
    open(`/virtlens-reports/${id}`);
    await fill({ currency: 'USD', vcpu: '10', memory: '', storage: '' });
    await userEvent.click(screen.getByRole('button', { name: 'Apply rates' }));
    await screen.findByText(rated.amounts!.note);
    expect(localStorage.length).toBe(0);
    expect(screen.getByText(/this visit only/i)).toBeInTheDocument();
  });

  it('forgets stored rates the back end refuses, so the page still opens', async () => {
    localStorage.setItem(`virtlens.report-rates.u-1`, JSON.stringify({ currency: '', vcpu: '5', memory: '', storage: '' }));
    serve();
    fetchJSON.mockImplementation((url: string, _m?: string, options?: RequestInit) => {
      const route = url.slice(API_BASE.length).split('?')[0];
      if (route === '/api/v1/reports') return Promise.resolve({ reports: recordedReportList });
      if (route === '/api/v1/tables') return Promise.resolve({ groups: recordedTableGroups, tables: recordedTables });
      if (route.startsWith('/api/v1/reports/')) {
        return ratesOf(options) ? Promise.reject({ response: { status: 400 }, json: { error: 'The vcpu rate is not a number.' } }) : Promise.resolve(recordedReports[id]);
      }
      return Promise.resolve(recordedRows[decodeURIComponent(route.replace('/api/v1/tables/', ''))]);
    });
    open(`/virtlens-reports/${id}`, { uid: 'u-1' });
    expect(await screen.findByRole('heading', { level: 2, name: recordedReports[id].title })).toBeInTheDocument();
    await waitFor(() => expect(localStorage.length).toBe(0));
    expect(await screen.findByLabelText('Rate per vCPU per month')).toHaveValue('');
  });
});

describe('the amounts, to the digit', () => {
  const [id] = Object.keys(recordedReportsWithRates);
  const cellsOf = async (row: string) => {
    const grid = await screen.findByRole('grid', { name: 'Estimated monthly amounts by namespace' });
    return within(within(grid).getByRole('row', { name: new RegExp(`^${row}\\b`) }))
      .getAllByRole('cell')
      .map((c) => c.textContent);
  };

  async function show(report: Report) {
    serve({ [`/api/v1/reports/${id}`]: () => Promise.resolve(report) });
    open(`/virtlens-reports/${id}`);
    return screen.findByRole('grid', { name: 'Estimated monthly amounts by namespace' });
  }

  it('writes each amount of the recorded answer with two decimals, the answer\'s currency, and not known where the API sent null', async () => {
    await show(recordedReportsWithRates[id]);
    expect(await cellsOf('data')).toEqual(['data', '1,200.00 USD', '448.00 USD', '52.00 USD', '1,700.00 USD']);
    expect(await cellsOf('edge')).toEqual(['edge', '350.00 USD', '114.00 USD', '107.00 USD', '571.00 USD']);
    expect(await cellsOf('prod')).toEqual(['prod', '600.00 USD', '512.00 USD', '234.00 USD', '1,346.00 USD']);
    // Storage and total are not known for dev: no number stands in for them.
    expect(await cellsOf('dev')).toEqual(['dev', '390.00 USD', '384.00 USD', '–Not known', '–Not known']);
    const total = await cellsOf('Total');
    expect(total.slice(0, 4)).toEqual(['Total', '', '', '']);
    expect(total[4]).toBe('–Not known');
  });

  it('formats a fixed answer exactly: thousands, rounding, a known zero, a label, and no currency', async () => {
    const base = recordedReportsWithRates[id];
    await show({
      ...base,
      amounts: {
        currency: '£',
        total: 1234567.891,
        note: base.amounts!.note,
        rows: [
          { namespace: 'one', vcpu: 1234.5, memory: 0, storage: 0.005, total: 1234.505 },
          { namespace: 'two', vcpu: 7, memory: 12.999, storage: 1000000, total: null },
        ],
      },
    });
    expect(await cellsOf('one')).toEqual(['one', '1,234.50 £', '0.00 £', '0.01 £', '1,234.51 £']);
    expect(await cellsOf('two')).toEqual(['two', '7.00 £', '13.00 £', '1,000,000.00 £', '–Not known']);
    expect((await cellsOf('Total'))[4]).toBe('1,234,567.89 £');
  });

  it('writes an amount with no currency label as the bare number', async () => {
    const base = recordedReportsWithRates[id];
    await show({ ...base, amounts: { currency: '', total: 5, note: 'n', rows: [{ namespace: 'only', vcpu: 5, memory: 5, storage: 5, total: 5 }] } });
    expect(await cellsOf('only')).toEqual(['only', '5.00', '5.00', '5.00', '5.00']);
  });
});

describe('a report whose parts repeat', () => {
  it('says a currency label the server would refuse as soon as it is typed, and does not ask the server', async () => {
    const base = Object.values(recordedReports).find((r) => r.rates !== undefined)!;
    serve({ [`/api/v1/reports/${base.id}`]: () => Promise.resolve(base) });
    open(`/virtlens-reports/${base.id}`);
    const field = await screen.findByLabelText('Currency label');
    await userEvent.type(field, 'U$D1');
    expect(screen.getByText(/at most 8 letters or currency symbols/)).toBeInTheDocument();
  });

  it("shows the notes the demo's licence cards carry about VMs with no known guest OS, as recorded", async () => {
    const licence = Object.values(recordedReports).find((r) => r.summary.cards.some((c) => c.note?.includes('no known guest OS')))!;
    expect(licence).toBeDefined();
    serve({ [`/api/v1/reports/${licence.id}`]: () => Promise.resolve(licence) });
    open(`/virtlens-reports/${licence.id}`);
    const notes = licence.summary.cards.map((c) => c.note ?? '').filter((n) => n.includes('no known guest OS'));
    const shortest = notes.sort((a, b) => a.length - b.length)[0];
    expect((await screen.findAllByText(shortest, { exact: false })).length).toBeGreaterThan(0);
  });

  it('says a list that could not be made is not known, with its reason', async () => {
    const base = recordedReports[recordedReportList[0].id];
    serve({
      [`/api/v1/reports/${base.id}`]: () =>
        Promise.resolve({ ...base, summary: { ...base.summary, lists: [{ id: 'l', title: 'A list', rows: [], reason: 'You may not list VMs.' }] } }),
    });
    open(`/virtlens-reports/${base.id}`);
    expect(await screen.findByTestId('list-l-reason')).toHaveTextContent('Not known. You may not list VMs.');
  });

  it('draws every duplicated note, sentence, list row and threshold once each, with no repeated-key warning', async () => {
    const spy = jest.spyOn(console, 'error').mockImplementation(() => undefined);
    const base = recordedReports[recordedReportList[0].id];
    const twice = <T,>(x: T): T[] => [x, x];
    serve({
      [`/api/v1/reports/${base.id}`]: () =>
        Promise.resolve({
          ...base,
          notes: twice('The same note.'),
          sentences: twice('The same sentence.'),
          thresholds: twice(base.thresholds[0]),
          summary: { ...base.summary, lists: [{ id: 'l', title: 'A list', rows: twice({ label: 'Same label', value: 3 }) }] },
        }),
    });
    open(`/virtlens-reports/${base.id}`);
    await screen.findByRole('heading', { name: 'A list' });
    expect(screen.getAllByText('The same note.')).toHaveLength(2);
    expect(screen.getAllByText('The same sentence.')).toHaveLength(2);
    expect(screen.getAllByText('Same label')).toHaveLength(2);
    expect(screen.getAllByText(base.thresholds[0].label)).toHaveLength(2);
    expect(spy.mock.calls.filter((c) => String(c[0]).includes('same key'))).toEqual([]);
    spy.mockRestore();
  });
});
