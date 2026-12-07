import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import ExportDialog from './ExportDialog';

let calls: string[];
let exportAnswer: () => Response;
let saved: string[];

const tablesBody = {
  tables: [
    { id: 'vms', title: 'Virtual machines', columns: [] },
    { id: 'nodes', title: 'Nodes', columns: [] },
    { id: 'disks', title: 'Disks', columns: [] },
  ],
};

const file = (type: string, name: string) => () =>
  new Response('x', { headers: { 'Content-Type': type, 'Content-Disposition': `attachment; filename="${name}"` } });

beforeEach(() => {
  calls = [];
  saved = [];
  exportAnswer = file('text/html; charset=utf-8', 'virtlens-lab-20261120-1405.html');
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: Request | string) => {
      const url = new URL(typeof input === 'string' ? input : input.url, 'http://localhost');
      if (url.pathname === '/api/v1/tables') {
        return new Response(JSON.stringify(tablesBody), { headers: { 'Content-Type': 'application/json' } });
      }
      calls.push(url.pathname + url.search);
      return exportAnswer();
    }),
  );
  vi.stubGlobal('URL', Object.assign(URL, { createObjectURL: vi.fn(() => 'blob:x'), revokeObjectURL: vi.fn() }));
  vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
    saved.push(this.download);
  });
});
afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

const exportButton = () => screen.getByRole('button', { name: 'Export report' });

describe('the export dialog', () => {
  it('is a dialog that offers four formats, every table as a section, and three VM selectors', async () => {
    render(<ExportDialog open onClose={() => {}} />);
    expect(screen.getByRole('dialog', { name: 'Export a report' })).toBeInTheDocument();
    for (const f of ['HTML report', 'JSON', 'Ansible inventory', 'PDF summary']) {
      expect(screen.getByRole('radio', { name: f })).toBeInTheDocument();
    }
    expect(screen.getByRole('radio', { name: 'HTML report' })).toBeChecked();
    for (const t of ['Virtual machines', 'Nodes', 'Disks']) {
      expect(await screen.findByRole('checkbox', { name: t })).toBeChecked();
    }
    for (const f of ['Namespaces', 'Nodes (VMs running on)', 'Labels']) {
      expect(screen.getByRole('textbox', { name: f })).toBeInTheDocument();
    }
  });

  it('asks for every section and every VM when nothing is narrowed, and saves under the name the server gave', async () => {
    const user = userEvent.setup();
    const onClose = vi.fn();
    render(<ExportDialog open onClose={onClose} />);
    await screen.findByRole('checkbox', { name: 'Disks' });
    await user.click(exportButton());
    await waitFor(() => expect(saved).toEqual(['virtlens-lab-20261120-1405.html']));
    expect(calls).toEqual(['/api/v1/export?format=html']);
    expect(onClose).toHaveBeenCalled();
  });

  it('sends the chosen format, sections and VM selectors as they were typed', async () => {
    const user = userEvent.setup();
    exportAnswer = file('application/json', 'virtlens-lab-20261120-1405.json');
    render(<ExportDialog open onClose={() => {}} />);
    await user.click(screen.getByRole('radio', { name: 'JSON' }));
    await user.click(await screen.findByRole('checkbox', { name: 'Nodes' }));
    await user.type(screen.getByRole('textbox', { name: /Namespaces/ }), 'prod, dev');
    await user.type(screen.getByRole('textbox', { name: /Nodes \(VMs running on\)/ }), 'node-1');
    await user.type(screen.getByRole('textbox', { name: /Labels/ }), 'app=web');
    await user.click(exportButton());
    await waitFor(() => expect(calls).toHaveLength(1));
    const q = new URLSearchParams(calls[0].split('?')[1]);
    expect(q.get('format')).toBe('json');
    expect(q.getAll('section')).toEqual(['vms', 'disks']);
    expect(q.getAll('namespace')).toEqual(['prod', 'dev']);
    expect(q.getAll('node')).toEqual(['node-1']);
    expect(q.getAll('label')).toEqual(['app=web']);
  });

  it('does not offer sections for the inventory or the summary, which are about VMs', async () => {
    const user = userEvent.setup();
    render(<ExportDialog open onClose={() => {}} />);
    await screen.findByRole('checkbox', { name: 'Disks' });
    await user.click(screen.getByRole('radio', { name: 'Ansible inventory' }));
    expect(screen.queryByRole('checkbox', { name: 'Disks' })).not.toBeInTheDocument();
    expect(screen.getByText(/inventory lists the selected virtual machines/i)).toBeInTheDocument();
    await user.click(screen.getByRole('radio', { name: 'PDF summary' }));
    expect(screen.queryByRole('checkbox', { name: 'Disks' })).not.toBeInTheDocument();
  });

  it('cannot export with no section chosen', async () => {
    const user = userEvent.setup();
    render(<ExportDialog open onClose={() => {}} />);
    for (const t of ['Virtual machines', 'Nodes', 'Disks']) await user.click(await screen.findByRole('checkbox', { name: t }));
    expect(exportButton()).toBeDisabled();
    expect(screen.getByText(/Choose at least one section/)).toBeInTheDocument();
  });

  it('shows the server sentence and stays open when the request is refused', async () => {
    const user = userEvent.setup();
    const onClose = vi.fn();
    exportAnswer = () => new Response(JSON.stringify({ error: '"Bad_Name" is not a namespace name' }), { status: 400, headers: { 'Content-Type': 'application/json' } });
    render(<ExportDialog open onClose={onClose} />);
    await user.type(screen.getByRole('textbox', { name: /Namespaces/ }), 'Bad_Name');
    await user.click(exportButton());
    expect(await screen.findByText(/is not a namespace name/)).toBeInTheDocument();
    expect(onClose).not.toHaveBeenCalled();
    expect(saved).toEqual([]);
    expect(within(screen.getByRole('dialog')).getByRole('button', { name: 'Export report' })).toBeEnabled();
  });

  it('says why when the table list cannot be read', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => new Response(JSON.stringify({ error: 'x' }), { status: 500, headers: { 'Content-Type': 'application/json' } })));
    render(<ExportDialog open onClose={() => {}} />);
    expect(await screen.findByText(/could not read the list of tables/i)).toBeInTheDocument();
  });

  it('warns that annotations are in the HTML report and the JSON file, and not for the other two', async () => {
    const user = userEvent.setup();
    render(<ExportDialog open onClose={() => {}} />);
    const warning = /Annotations are included and can hold secrets/;
    expect(screen.getByText(warning)).toBeInTheDocument();
    await user.click(screen.getByRole('radio', { name: 'JSON' }));
    expect(screen.getByText(warning)).toBeInTheDocument();
    await user.click(screen.getByRole('radio', { name: 'Ansible inventory' }));
    expect(screen.queryByText(warning)).not.toBeInTheDocument();
    await user.click(screen.getByRole('radio', { name: 'PDF summary' }));
    expect(screen.queryByText(warning)).not.toBeInTheDocument();
  });
});
