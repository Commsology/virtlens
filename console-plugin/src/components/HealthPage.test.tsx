import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { axe } from 'jest-axe';
import { MemoryRouter, Route } from 'react-router-dom';
import { consoleFetchJSON } from '@openshift-console/dynamic-plugin-sdk';
import HealthPage from './HealthPage';
import { API_BASE } from '../api/client';
import type { Health } from '../api/types';
import { recordedHealth, recordedReportList, recordedTableGroups, recordedTables } from '../test-utils';

const fetchJSON = jest.mocked(consoleFetchJSON);

function serve(answer: (query: URLSearchParams) => Promise<unknown> = () => Promise.resolve(recordedHealth)) {
  fetchJSON.mockReset();
  fetchJSON.mockImplementation((url: string) => {
    const [route, query = ''] = url.slice(API_BASE.length).split('?');
    return route === '/api/v1/health' ? answer(new URLSearchParams(query)) : Promise.reject({ response: { status: 404 }, json: { error: 'No such route.' } });
  });
}

function open(location = '/virtlens-health') {
  const places: string[] = [];
  const view = render(
    <MemoryRouter initialEntries={[location]}>
      <Route path="/virtlens-health">
        <HealthPage />
      </Route>
      <Route
        render={({ location: l }) => {
          places.push(l.pathname + l.search);
          return null;
        }}
      />
    </MemoryRouter>,
  );
  return { ...view, places };
}

const empty = (extra: Partial<Health> = {}): Health => ({ ...recordedHealth, findings: [], total: 0, counts: { error: 0, warning: 0, info: 0 }, notices: [], ...extra });

beforeEach(() => serve());

describe('the health page', () => {
  it('has the same header and chooser as the tables and reports, with Health chosen', async () => {
    fetchJSON.mockImplementation((url: string) => {
      const [route] = url.slice(API_BASE.length).split('?');
      if (route === '/api/v1/tables') return Promise.resolve({ groups: recordedTableGroups, tables: recordedTables });
      if (route === '/api/v1/reports') return Promise.resolve({ reports: recordedReportList });
      return route === '/api/v1/health' ? Promise.resolve(recordedHealth) : Promise.reject({ response: { status: 404 } });
    });
    open();
    expect(await screen.findByRole('heading', { level: 1, name: 'VirtLens' })).toBeInTheDocument();
    expect(screen.getByRole('textbox', { name: 'Search every table' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Export' })).toBeInTheDocument();
    const nav = await screen.findByRole('navigation', { name: 'Tables and reports' });
    expect(within(nav).getByRole('link', { name: 'Health' })).toHaveAttribute('aria-current', 'page');
    for (const g of recordedTableGroups) expect(within(nav).getByRole('button', { name: g })).toHaveAttribute('aria-expanded', 'false');
  });

  it('has the recorded answer to check against', () => {
    expect(recordedHealth.findings.length).toBeGreaterThan(50);
    expect(recordedHealth.notices.length).toBeGreaterThan(0);
    expect(recordedHealth.findings.some((f) => f.link)).toBe(true);
    expect(recordedHealth.findings.some((f) => f.object === null)).toBe(true);
  });

  it('says what could not be checked, every sentence as the API wrote it, above the findings', async () => {
    open();
    const alert = (await screen.findByText('Some checks could not tell')).closest('.pf-v6-c-alert') as HTMLElement;
    for (const notice of recordedHealth.notices) expect(within(alert).getByText(notice)).toBeInTheDocument();
  });

  it('shows the counts of each severity and the first page of findings with check, object and message', async () => {
    open();
    const { error, warning, info } = recordedHealth.counts;
    expect(await screen.findByRole('button', { name: `All (${error + warning + info})` })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: `Error (${error})` })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: `Warning (${warning})` })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: `Info (${info})` })).toBeInTheDocument();
    const rows = within(screen.getByRole('grid', { name: 'Findings' })).getAllByRole('row').slice(1);
    expect(rows).toHaveLength(25);
    const first = recordedHealth.findings[0];
    expect(within(rows[0]).getByText(first.check)).toBeInTheDocument();
    expect(within(rows[0]).getByText(first.message)).toBeInTheDocument();
    expect(within(rows[0]).getByText(/error/i)).toBeInTheDocument();
  });

  it('opens a finding to its impact, fix, related objects and a documentation link that leaves the console', async () => {
    open();
    const first = recordedHealth.findings[0];
    const table = await screen.findByRole('grid', { name: 'Findings' });
    await userEvent.click(within(table).getAllByRole('button', { name: 'Details' })[0]);
    expect(await screen.findByText(first.impact)).toBeInTheDocument();
    expect(screen.getByText(first.fix)).toBeInTheDocument();
    const doc = screen.getByRole('link', { name: /documentation/i });
    expect(doc).toHaveAttribute('href', first.docUrl);
    expect(doc).toHaveAttribute('target', '_blank');
    expect(doc).toHaveAttribute('rel', expect.stringContaining('noopener'));
  });

  it('links an object to its row with the table and filters the API names, and shows no link where the API names none', async () => {
    const { places } = open();
    const linked = recordedHealth.findings.slice(0, 25).find((f) => f.link && f.object)!;
    const link = await screen.findAllByRole('link', { name: linked.namespace ? `${linked.namespace}/${linked.object}` : linked.object! });
    const filters = linked.link!.filters.map((f) => `filter=${f}`).join('&');
    expect(link[0]).toHaveAttribute('href', `/virtlens/${linked.link!.table}?${filters}`);
    await userEvent.click(link[0]);
    expect(places[places.length - 1]).toBe(`/virtlens/${linked.link!.table}?${filters}`);
  });

  it('lists the objects of a finding about a set of them when it is opened', async () => {
    const set = recordedHealth.findings.find((f) => f.object === null && f.related.length > 0)!;
    serve(() => Promise.resolve({ ...recordedHealth, findings: [set] }));
    open();
    await userEvent.click(await screen.findByRole('button', { name: 'Details' }));
    for (const r of set.related.slice(0, 3)) expect(screen.getByText(r.namespace ? `${r.namespace}/${r.name}` : r.name)).toBeInTheDocument();
  });

  it('makes no link from an address that is not http or https', async () => {
    const bad = { ...recordedHealth.findings[0], docUrl: 'javascript:alert(1)' };
    serve(() => Promise.resolve({ ...recordedHealth, findings: [bad] }));
    open();
    await userEvent.click(await screen.findByRole('button', { name: 'Details' }));
    expect(screen.queryByRole('link', { name: /documentation/i })).toBeNull();
  });

  it('asks again with the severity, type or namespace chosen, and keeps the choice in the address', async () => {
    const { places } = open();
    await userEvent.click(await screen.findByRole('button', { name: /^Error \(/ }));
    await waitFor(() => expect(fetchJSON.mock.calls.some(([u]) => String(u).includes('severity=error'))).toBe(true));
    expect(places[places.length - 1]).toBe('/virtlens-health?severity=error');
    await userEvent.selectOptions(screen.getByLabelText('Type'), recordedHealth.kinds[0]);
    await userEvent.selectOptions(screen.getByLabelText('Namespace'), recordedHealth.namespaces[0]);
    await waitFor(() => expect(String(fetchJSON.mock.calls[fetchJSON.mock.calls.length - 1][0])).toContain(`ns=${recordedHealth.namespaces[0]}`));
    expect(places[places.length - 1]).toBe(`/virtlens-health?severity=error&kind=${recordedHealth.kinds[0]}&ns=${recordedHealth.namespaces[0]}`);
  });

  it('reads the choice from the address', async () => {
    open('/virtlens-health?severity=warning&kind=vm&ns=prod');
    const healthCalls = () => fetchJSON.mock.calls.filter(([u]) => String(u).includes('/api/v1/health'));
    await waitFor(() => expect(healthCalls()).toHaveLength(1));
    const query = new URLSearchParams(String(healthCalls()[0][0]).split('?')[1]);
    expect([query.get('severity'), query.get('kind'), query.get('ns')]).toEqual(['warning', 'vm', 'prod']);
  });

  it('turns the page without asking again', async () => {
    open();
    const next = (await screen.findAllByRole('button', { name: 'Go to next page' }))[0];
    await userEvent.click(next);
    expect(await screen.findByText(recordedHealth.findings[25].message)).toBeInTheDocument();
    expect(fetchJSON.mock.calls.filter(([u]) => String(u).includes('/api/v1/health'))).toHaveLength(1);
  });

  it('never calls an empty list healthy while a check could not tell', async () => {
    serve(() => Promise.resolve(empty({ notices: recordedHealth.notices })));
    const { unmount } = open();
    expect(await screen.findByText(/not a clean bill of health/i)).toBeInTheDocument();
    unmount();
    serve(() => Promise.resolve(empty({ notices: [] })));
    const again = open();
    expect(await screen.findByText('No findings: every check that could run found nothing.')).toBeInTheDocument();
    again.unmount();
    serve(() => Promise.resolve(empty({ notices: [] })));
    open('/virtlens-health?kind=vm');
    expect(await screen.findByText('No findings match these filters.')).toBeInTheDocument();
  });

  it('shows the back end sentence when the findings cannot be read', async () => {
    serve(() => Promise.reject({ response: { status: 503 }, json: { error: 'VirtLens has not read the cluster yet.' } }));
    open();
    expect(await screen.findByText('VirtLens has not read the cluster yet.')).toBeInTheDocument();
  });

  it('has no accessibility violations', async () => {
    const { container } = open();
    await screen.findByRole('grid', { name: 'Findings' });
    expect(await axe(container)).toHaveNoViolations();
  });
});

describe('the health page while the filter changes', () => {
  it('says the findings are being read again while a new answer is awaited, and marks the table busy', async () => {
    let release: (h: Health) => void = () => undefined;
    open();
    await screen.findByRole('grid', { name: 'Findings' });
    serve(() => new Promise((r) => (release = r as (h: Health) => void)));
    await userEvent.click(screen.getByRole('button', { name: /^Error \(/ }));
    expect(await screen.findByText('Reading the findings again')).toBeInTheDocument();
    expect(screen.getByRole('grid', { name: 'Findings' }).closest('[aria-busy="true"]')).not.toBeNull();
    release(recordedHealth);
    await waitFor(() => expect(screen.queryByText('Reading the findings again')).toBeNull());
  });

  it('shows no findings of the earlier filter beside an error for the new one', async () => {
    open();
    await screen.findByRole('grid', { name: 'Findings' });
    serve(() => Promise.reject({ response: { status: 502 }, json: { error: 'VirtLens could not read the cluster.' } }));
    await userEvent.click(screen.getByRole('button', { name: /^Error \(/ }));
    expect(await screen.findByText('VirtLens could not read the cluster.')).toBeInTheDocument();
    expect(screen.queryByRole('grid', { name: 'Findings' })).toBeNull();
    expect(screen.queryByText(recordedHealth.findings[0].message)).toBeNull();
  });

  it('draws two equal notices without a repeated-key warning', async () => {
    const spy = jest.spyOn(console, 'error').mockImplementation(() => undefined);
    serve(() => Promise.resolve({ ...recordedHealth, notices: ['Same.', 'Same.'] }));
    open();
    await screen.findByRole('grid', { name: 'Findings' });
    expect(screen.getAllByText('Same.')).toHaveLength(2);
    expect(spy.mock.calls.filter((c) => String(c[0]).includes('same key'))).toEqual([]);
    spy.mockRestore();
  });
});
