import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { axe } from 'jest-axe';
import { MemoryRouter } from 'react-router-dom';
import { consoleFetch, consoleFetchJSON } from '@openshift-console/dynamic-plugin-sdk';
import { API_BASE } from '../api/client';
import { downloadFile, isDownloadable } from '../api/download';
import { exportPath } from '../api/exportQuery';
import ExportMenu from './ExportMenu';
import NodeTab from './NodeTab';
import ReportsPage from './ReportsPage';
import VMTab from './VMTab';
import VirtLensPage from './VirtLensPage';
import { nodeDiagnosticsPath, vmDiagnosticsPath } from '../api/routes';
import { nodeObject, serveRecorded, vmObject } from '../tab-test-utils';
import { recordedReportList, recordedReports, recordedRows, recordedTableGroups, recordedTables } from '../test-utils';

const fetchJSON = jest.mocked(consoleFetchJSON);
const fetchRaw = jest.mocked(consoleFetch);

function file(headers: Record<string, string>) {
  return { ok: true, status: 200, headers: { get: (k: string) => headers[k.toLowerCase()] ?? null }, blob: () => Promise.resolve(new Blob(['x'])) } as unknown as Response;
}

const saved: string[] = [];

beforeEach(() => {
  saved.length = 0;
  fetchJSON.mockReset();
  fetchRaw.mockReset();
  fetchJSON.mockImplementation((url: string) => {
    const route = url.slice(API_BASE.length).split('?')[0];
    if (route === '/api/v1/tables') return Promise.resolve({ groups: recordedTableGroups, tables: recordedTables });
    if (route === '/api/v1/reports') return Promise.resolve({ reports: recordedReportList });
    if (route.startsWith('/api/v1/reports/')) return Promise.resolve(recordedReports[route.split('/').pop()!]);
    return Promise.resolve(recordedRows[decodeURIComponent(route.replace('/api/v1/tables/', ''))]);
  });
  fetchRaw.mockResolvedValue(file({ 'content-type': 'text/html', 'content-disposition': 'attachment; filename="virtlens-c-20261122-0900.html"' }));
  Object.assign(URL, { createObjectURL: () => 'blob:x', revokeObjectURL: () => undefined });
  jest.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
    saved.push(this.download);
  });
});
afterEach(() => jest.restoreAllMocks());

const requested = () => String(fetchRaw.mock.calls[fetchRaw.mock.calls.length - 1][0]).slice(API_BASE.length);

describe('the files the plugin may download', () => {
  it('accepts the report export, the workbook, a table as CSV and a diagnostics bundle, and nothing else', () => {
    for (const ok of [
      '/api/v1/export?format=pdf',
      '/api/v1/export?format=html&section=a&namespace=prod',
      '/api/v1/export.xlsx',
      '/api/v1/tables/x.csv?q=a',
      vmDiagnosticsPath('prod', 'web-01'),
      nodeDiagnosticsPath('node-1'),
    ]) {
      expect(isDownloadable(ok)).toBe(true);
    }
    for (const bad of [
      '/api/v1/export/x',
      '/api/v1/exports',
      vmDiagnosticsPath('prod', 'web-01').replace('/web-01', ''),
      `${vmDiagnosticsPath('prod', 'web-01')}/x`,
      nodeDiagnosticsPath('node-1').replace('/node-1', ''),
      '/api/v1/search?q=ab',
      vmDiagnosticsPath('Prod', 'web-01'),
      'https://example.com/api/v1/export',
      '/api/v1/export#x',
    ]) {
      expect(isDownloadable(bad)).toBe(false);
    }
  });

  it('saves a JSON export as a file, and still shows a JSON answer that is an error', async () => {
    fetchRaw.mockResolvedValue(file({ 'content-type': 'application/json', 'content-disposition': 'attachment; filename="virtlens-c-1.json"' }));
    await downloadFile('/api/v1/export?format=json', 'virtlens.json');
    expect(saved).toEqual(['virtlens-c-1.json']);

    const ended = { ok: true, status: 200, headers: { get: (k: string) => (k === 'content-type' ? 'application/json' : null) }, json: () => Promise.resolve({ error: 'Your session has ended.' }) } as unknown as Response;
    fetchRaw.mockResolvedValue(ended);
    await expect(downloadFile('/api/v1/export?format=json', 'virtlens.json')).rejects.toThrow('Your session has ended.');
    expect(saved).toEqual(['virtlens-c-1.json']);
  });
});

describe('the address of an export', () => {
  it('holds the format and every value chosen, and a section only when some table is left out', () => {
    const none = { namespaces: [], nodes: [], labels: [], sections: null };
    expect(exportPath('pdf', none)).toBe('/api/v1/export?format=pdf');
    expect(exportPath('html', { namespaces: ['a', 'b'], nodes: ['n1'], labels: ['app=x'], sections: ['alpha', 'beta'] })).toBe(
      '/api/v1/export?format=html&section=alpha&section=beta&namespace=a&namespace=b&node=n1&label=app%3Dx',
    );
  });
});

describe('Export a report', () => {
  const open = async () => {
    render(<ExportMenu csv={null} />);
    await userEvent.click(screen.getByRole('button', { name: 'Export' }));
    await userEvent.click(screen.getByRole('menuitem', { name: /^Report…/ }));
    return screen.findByRole('dialog', { name: 'Export a report' });
  };

  it('asks for the chosen format and VMs, saves the file under the name the back end gave and closes', async () => {
    const dialog = await open();
    await userEvent.click(within(dialog).getByRole('radio', { name: 'PDF summary' }));
    await userEvent.type(within(dialog).getByRole('textbox', { name: 'Namespaces' }), 'prod, dev');
    await userEvent.type(within(dialog).getByRole('textbox', { name: 'Nodes (VMs running on)' }), 'node-1');
    await userEvent.type(within(dialog).getByRole('textbox', { name: 'Labels' }), 'app=web');
    fetchRaw.mockResolvedValue(file({ 'content-type': 'application/pdf', 'content-disposition': 'attachment; filename="virtlens-c-summary.pdf"' }));
    await userEvent.click(within(dialog).getByRole('button', { name: 'Export report' }));
    await waitFor(() => expect(saved).toEqual(['virtlens-c-summary.pdf']));
    expect(requested()).toBe('/api/v1/export?format=pdf&namespace=prod&namespace=dev&node=node-1&label=app%3Dweb');
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
  });

  it('offers HTML, JSON, Ansible and PDF, with HTML first', async () => {
    const dialog = await open();
    expect(within(dialog).getAllByRole('radio').map((r) => r.getAttribute('aria-label') ?? r.closest('div')?.textContent)).toEqual([
      'HTML report',
      'JSON',
      'Ansible inventory',
      'PDF summary',
    ]);
    expect(within(dialog).getByRole('radio', { name: 'HTML report' })).toBeChecked();
  });

  it('lists the tables of the API as sections, sends only the ones left on, and warns about annotations', async () => {
    const dialog = await open();
    expect(await within(dialog).findByRole('checkbox', { name: recordedTables[0].title })).toBeChecked();
    expect(within(dialog).getAllByRole('checkbox')).toHaveLength(recordedTables.length);
    expect(within(dialog).getByText(/Annotations are included and can hold secrets/)).toBeInTheDocument();
    await userEvent.click(within(dialog).getByRole('checkbox', { name: recordedTables[0].title }));
    await userEvent.click(within(dialog).getByRole('button', { name: 'Export report' }));
    await waitFor(() => expect(fetchRaw).toHaveBeenCalledTimes(1));
    const query = new URLSearchParams(requested().split('?')[1]);
    expect(query.get('format')).toBe('html');
    expect(query.getAll('section')).toEqual(recordedTables.slice(1).map((t) => t.id));
  });

  it('sends no section when every table is on, and none for the formats that are not about tables', async () => {
    const dialog = await open();
    await within(dialog).findByRole('checkbox', { name: recordedTables[0].title });
    await userEvent.click(within(dialog).getByRole('button', { name: 'Export report' }));
    await waitFor(() => expect(fetchRaw).toHaveBeenCalledTimes(1));
    expect(requested()).toBe('/api/v1/export?format=html');
  });

  it('does not export with every section off, and says why', async () => {
    const dialog = await open();
    await within(dialog).findByRole('checkbox', { name: recordedTables[0].title });
    for (const box of within(dialog).getAllByRole('checkbox')) await userEvent.click(box);
    expect(within(dialog).getByRole('button', { name: 'Export report' })).toBeDisabled();
    expect(within(dialog).getByText('Choose at least one section.')).toBeInTheDocument();
  });

  it('says what the Ansible inventory leaves out instead of offering sections', async () => {
    const dialog = await open();
    await userEvent.click(within(dialog).getByRole('radio', { name: 'Ansible inventory' }));
    expect(within(dialog).queryAllByRole('checkbox')).toHaveLength(0);
    expect(within(dialog).getByText(/holds no credential, user name or annotation/)).toBeInTheDocument();
  });

  it('keeps the dialog open and says the back end words when the export is refused, and can be tried again', async () => {
    const dialog = await open();
    fetchRaw.mockRejectedValue({ response: { status: 429 }, json: { error: 'Other exports are being built. Try again in 5 seconds.' } });
    await userEvent.click(within(dialog).getByRole('button', { name: 'Export report' }));
    expect(await within(dialog).findByText('Other exports are being built. Try again in 5 seconds.')).toBeInTheDocument();
    expect(within(dialog).getByRole('button', { name: 'Export report' })).toBeEnabled();
  });

  it('says it could not read the list of tables, and still exports the other formats', async () => {
    fetchJSON.mockRejectedValue({ response: { status: 502 }, json: { error: 'VirtLens could not read the cluster.' } });
    const dialog = await open();
    expect(await within(dialog).findByText('VirtLens could not read the cluster.')).toBeInTheDocument();
    await userEvent.click(within(dialog).getByRole('radio', { name: 'PDF summary' }));
    expect(within(dialog).getByRole('button', { name: 'Export report' })).toBeEnabled();
  });

  it('has no accessibility violations', async () => {
    const dialog = await open();
    await within(dialog).findByRole('checkbox', { name: recordedTables[0].title });
    expect(await axe(document.body)).toHaveNoViolations();
  });

  it('is in the Export menu of the inventory page and of the reports page', async () => {
    const reportItem = async () => {
      await userEvent.click(await screen.findByRole('button', { name: 'Export' }));
      return screen.findByRole('menuitem', { name: /^Report…/ });
    };
    const { unmount } = render(
      <MemoryRouter initialEntries={['/virtlens']}>
        <VirtLensPage />
      </MemoryRouter>,
    );
    expect(await reportItem()).toBeInTheDocument();
    unmount();
    render(
      <MemoryRouter initialEntries={['/virtlens-reports']}>
        <ReportsPage />
      </MemoryRouter>,
    );
    expect(await reportItem()).toBeInTheDocument();
  });
});

describe('diagnostics bundles', () => {
  it('the VM tab saves the VM bundle and warns that it can hold sensitive data', async () => {
    serveRecorded(fetchJSON);
    render(
      <MemoryRouter>
        <VMTab obj={vmObject('prod', 'web-01')} />
      </MemoryRouter>,
    );
    const button = await screen.findByRole('button', { name: 'Download diagnostics bundle' });
    expect(screen.getByText(/Logs and events can hold sensitive data/)).toBeInTheDocument();
    fetchRaw.mockResolvedValue(file({ 'content-type': 'application/gzip', 'content-disposition': 'attachment; filename="virtlens-diagnostics-vm-prod-web-01-c.tar.gz"' }));
    await userEvent.click(button);
    await waitFor(() => expect(saved).toEqual(['virtlens-diagnostics-vm-prod-web-01-c.tar.gz']));
    expect(requested()).toBe(vmDiagnosticsPath('prod', 'web-01'));
  });

  it('the node tab saves the node bundle, and says why when it cannot', async () => {
    serveRecorded(fetchJSON);
    render(
      <MemoryRouter>
        <NodeTab obj={nodeObject('node-3')} />
      </MemoryRouter>,
    );
    const button = await screen.findByRole('button', { name: 'Download diagnostics bundle' });
    fetchRaw.mockRejectedValue({ response: { status: 404 }, json: { error: 'VirtLens cannot show this node.' } });
    await userEvent.click(button);
    expect(await screen.findByText('VirtLens cannot show this node.')).toBeInTheDocument();
    expect(requested()).toBe(nodeDiagnosticsPath('node-3'));
  });
});
