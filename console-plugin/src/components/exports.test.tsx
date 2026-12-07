import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { axe } from 'jest-axe';
import { MemoryRouter, Route } from 'react-router-dom';
import { consoleFetch, consoleFetchJSON } from '@openshift-console/dynamic-plugin-sdk';
import VirtLensPage from './VirtLensPage';
import ReportsPage from './ReportsPage';
import DownloadButton from './DownloadButton';
import { API_BASE } from '../api/client';
import { recordedReportList, recordedReports, recordedRows, recordedTableGroups, recordedTables } from '../test-utils';
import ExportMenu from './ExportMenu';

/** Opens the page's Export menu and chooses the item. */
async function exportAs(item: string) {
  await userEvent.click(await screen.findByRole('button', { name: 'Export' }));
  await userEvent.click(await screen.findByRole('menuitem', { name: new RegExp(`^${item.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}`) }));
}

const fetchJSON = jest.mocked(consoleFetchJSON);
const fetchRaw = jest.mocked(consoleFetch);

function file(headers: Record<string, string>) {
  return { ok: true, status: 200, headers: { get: (k: string) => headers[k.toLowerCase()] ?? null }, blob: () => Promise.resolve(new Blob(['x'])) } as unknown as Response;
}

beforeEach(() => {
  fetchJSON.mockReset();
  fetchRaw.mockReset();
  fetchJSON.mockImplementation((url: string) => {
    const route = url.slice(API_BASE.length).split('?')[0];
    if (route === '/api/v1/tables') return Promise.resolve({ groups: recordedTableGroups, tables: recordedTables });
    if (route === '/api/v1/reports') return Promise.resolve({ reports: recordedReportList });
    if (route.startsWith('/api/v1/reports/')) return Promise.resolve(recordedReports[route.split('/').pop()!]);
    return Promise.resolve(recordedRows[decodeURIComponent(route.replace('/api/v1/tables/', ''))]);
  });
  fetchRaw.mockResolvedValue(file({ 'content-type': 'text/csv' }));
  Object.assign(URL, { createObjectURL: () => 'blob:x', revokeObjectURL: () => undefined });
  jest.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => undefined);
});
afterEach(() => jest.restoreAllMocks());

describe('downloads in the console', () => {
  it('downloads the table as CSV with the search, filters and sort of the view and no page', async () => {
    const table = recordedTables[0];
    render(
      <MemoryRouter initialEntries={[`/virtlens/${table.id}?q=web&filter=status:eq:Running&sort=name:asc&page=2&pageSize=50`]}>
        <Route path="/virtlens">
          <VirtLensPage />
        </Route>
      </MemoryRouter>,
    );
    await screen.findAllByRole('columnheader');
    await exportAs('This table as CSV');
    await waitFor(() => expect(fetchRaw).toHaveBeenCalledTimes(1));
    const [path] = String(fetchRaw.mock.calls[0][0]).slice(API_BASE.length).split('?');
    const query = new URLSearchParams(String(fetchRaw.mock.calls[0][0]).split('?')[1]);
    expect(path).toBe(`/api/v1/tables/${table.id}.csv`);
    expect([query.get('q'), query.getAll('filter'), query.get('sort')]).toEqual(['web', ['status:eq:Running'], 'name:asc']);
    expect(query.has('page') || query.has('pageSize')).toBe(false);
  });

  it('downloads the whole workbook from the page, and the CSV of the open report from the report page', async () => {
    render(
      <MemoryRouter initialEntries={[`/virtlens-reports/${recordedReportList[1].id}`]}>
        <Route path="/virtlens-reports">
          <ReportsPage />
        </Route>
      </MemoryRouter>,
    );
    await screen.findAllByRole('columnheader');
    await exportAs('This table as CSV');
    await waitFor(() => expect(fetchRaw).toHaveBeenCalledTimes(1));
    expect(String(fetchRaw.mock.calls[0][0])).toContain(`/api/v1/tables/${recordedReportList[1].id}.csv`);
    fetchRaw.mockResolvedValue(file({ 'content-type': 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet' }));
    await exportAs('Workbook (XLSX)');
    await waitFor(() => expect(fetchRaw).toHaveBeenCalledTimes(2));
    expect(String(fetchRaw.mock.calls[1][0])).toBe(`${API_BASE}/api/v1/export.xlsx`);
  });

  it.each([
    ['the tables page', VirtLensPage, '/virtlens'],
    ['the reports page', ReportsPage, '/virtlens-reports'],
  ])('downloads the workbook in the RVTools layout from %s', async (_name, Page, base) => {
    fetchRaw.mockResolvedValue(file({ 'content-type': 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet' }));
    render(
      <MemoryRouter initialEntries={[base]}>
        <Route path={base}>
          <Page />
        </Route>
      </MemoryRouter>,
    );
    await exportAs('Workbook (RVTools layout)');
    await waitFor(() => expect(fetchRaw).toHaveBeenCalledTimes(1));
    expect(String(fetchRaw.mock.calls[0][0])).toBe(`${API_BASE}/api/v1/export.xlsx?layout=rvtools`);
  });

  it('says why a download failed, in the back end words, and is usable again', async () => {
    fetchRaw.mockRejectedValue({ response: { status: 502 }, json: { error: 'VirtLens could not read the cluster.' } });
    render(<DownloadButton path="/api/v1/export.xlsx" fallbackName="f.xlsx" label="Download workbook (XLSX)" />);
    await userEvent.click(screen.getByRole('button', { name: 'Download workbook (XLSX)' }));
    expect(await screen.findByText('VirtLens could not read the cluster.')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Download workbook (XLSX)' })).toBeEnabled();
  });

  it("says the sign-in ended when the console's proxy refuses a download with a 403 that is not the back end's", async () => {
    fetchRaw.mockResolvedValue({ ok: false, status: 403, headers: { get: (k: string) => (k.toLowerCase() === 'content-type' ? 'text/html' : null) }, json: () => Promise.reject(new Error('not JSON')) } as unknown as Response);
    render(<DownloadButton path="/api/v1/export.xlsx" fallbackName="f.xlsx" label="Download workbook (XLSX)" />);
    await userEvent.click(screen.getByRole('button', { name: 'Download workbook (XLSX)' }));
    expect(await screen.findByText('Your sign-in ended. Sign in again.')).toBeInTheDocument();
  });

  it('is disabled while the file is being fetched, so a second click does not start a second export', async () => {
    let finish: (r: Response) => void = () => undefined;
    fetchRaw.mockReturnValue(new Promise((r) => (finish = r)));
    render(<DownloadButton path="/api/v1/export.xlsx" fallbackName="f.xlsx" label="Download workbook (XLSX)" />);
    await userEvent.click(screen.getByRole('button', { name: /Download workbook/ }));
    expect(screen.getByRole('button', { name: /Download workbook/ })).toBeDisabled();
    await userEvent.click(screen.getByRole('button', { name: /Download workbook/ }));
    expect(fetchRaw).toHaveBeenCalledTimes(1);
    finish(file({ 'content-type': 'text/csv' }));
    await waitFor(() => expect(screen.getByRole('button', { name: /Download workbook/ })).toBeEnabled());
  });

  it('has no accessibility violations with a failure shown', async () => {
    fetchRaw.mockRejectedValue({ response: { status: 502 }, json: { error: 'VirtLens could not read the cluster.' } });
    const { container } = render(<DownloadButton path="/api/v1/export.xlsx" fallbackName="f.xlsx" label="Download workbook (XLSX)" />);
    await userEvent.click(screen.getByRole('button', { name: /Download workbook/ }));
    await screen.findByText('VirtLens could not read the cluster.');
    expect(await axe(container)).toHaveNoViolations();
  });

  it('offers no CSV for a table whose id the download would refuse, says why, and asks for nothing', async () => {
    render(<ExportMenu csv={{ path: '/api/v1/tables/a/b.csv', name: 'a.csv' }} />);
    await userEvent.click(screen.getByRole('button', { name: 'Export' }));
    const item = screen.getByRole('menuitem', { name: /^This table as CSV/ });
    expect(item).toHaveAttribute('aria-disabled', 'true');
    expect(item).toHaveTextContent('This table cannot be saved as a file.');
    await userEvent.click(item);
    expect(fetchRaw).not.toHaveBeenCalled();
  });

  it('greys out the CSV with the reason when no table is open', async () => {
    render(<ExportMenu csv={null} />);
    await userEvent.click(screen.getByRole('button', { name: 'Export' }));
    const item = screen.getByRole('menuitem', { name: /^This table as CSV/ });
    expect(item).toHaveAttribute('aria-disabled', 'true');
    expect(item).toHaveTextContent('Open a table to save it as CSV.');
  });

  it('offers the two workbooks, the report export and the CSV in one menu, in that order', async () => {
    render(<ExportMenu csv={{ path: '/api/v1/tables/x.csv', name: 'x.csv' }} />);
    await userEvent.click(screen.getByRole('button', { name: 'Export' }));
    expect(screen.getAllByRole('menuitem').map((m) => m.querySelector('.pf-v6-c-menu__item-text')?.textContent)).toEqual([
      'Workbook (XLSX)',
      'Workbook (RVTools layout)',
      'Report…',
      'This table as CSV',
    ]);
  });

  it('says why a download from the menu failed, in the back end words', async () => {
    fetchRaw.mockRejectedValue({ response: { status: 502 }, json: { error: 'VirtLens could not read the cluster.' } });
    render(<ExportMenu csv={null} />);
    await exportAs('Workbook (XLSX)');
    expect(await screen.findByText('VirtLens could not read the cluster.')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Export' })).toBeEnabled();
  });

  it('has no accessibility violations with the menu open', async () => {
    const { container } = render(<ExportMenu csv={null} />);
    await userEvent.click(screen.getByRole('button', { name: 'Export' }));
    expect(await axe(container)).toHaveNoViolations();
  });
});
