import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it } from 'vitest';
import { fakeServer, VM_ROWS, vmDetail, type FakeServer } from '../test-server';
import InventoryTable from './InventoryTable';

let server: FakeServer;

function open(url = '/vms') {
  window.history.replaceState(null, '', url);
  return render(<InventoryTable tableId="vms" />);
}

beforeEach(() => {
  window.localStorage.clear();
  server = fakeServer();
});

describe('the VM drawer', () => {
  it('opens on a click anywhere in the row, shows specs, disks and NICs, and puts the VM in the URL', async () => {
    const user = userEvent.setup();
    open();
    const row = (await screen.findByText('web-01')).closest('tr')!;
    await user.click(within(row).getByText('prod'));
    const drawer = await screen.findByRole('dialog', { name: /web-01/ });
    expect(window.location.search).toBe('?vm=prod/web-01');
    expect(server.calls.some((u) => u.pathname === '/api/v1/vms/prod/web-01')).toBe(true);

    const specs = within(drawer).getByRole('region', { name: 'Specs' });
    // Columns that are hidden in the table are in the drawer, with the table's own labels.
    expect(within(specs).getByText('vCPUs configured')).toBeInTheDocument();
    expect(within(specs).getByText('Provisioned storage').nextElementSibling).toHaveTextContent('30 GiB');
    expect(within(specs).getByText('Created').nextElementSibling).toHaveTextContent('2026-10-01 08:00 UTC');
    expect(within(specs).getByText('Uptime').nextElementSibling).toHaveTextContent('1d 0h');
    expect(within(specs).getByText('Labels').nextElementSibling).toHaveTextContent('app=shop, tier=web');

    const disks = within(drawer).getByRole('region', { name: 'Disks' });
    expect(within(disks).getByRole('row', { name: /rootdisk.*virtio.*dataVolume.*30 GiB/ })).toBeInTheDocument();
    expect(within(disks).getByRole('row', { name: /cloudinit.*–/ })).toBeInTheDocument();
    const nics = within(drawer).getByRole('region', { name: 'Network interfaces' });
    expect(within(nics).getByRole('row', { name: /default.*virtio.*masquerade.*Pod network.*02:00:00:00:00:01.*10\.0\.0\.1/ })).toBeInTheDocument();
  });

  it('links to the VM in the OpenShift console, in a new tab', async () => {
    const user = userEvent.setup();
    open('/vms?vm=prod/web-01');
    const drawer = await screen.findByRole('dialog');
    const link = await within(drawer).findByRole('link', { name: 'Open web-01 in the OpenShift console' });
    expect(link).toHaveAttribute('href', 'https://console.example.test/k8s/ns/prod/kubevirt.io~v1~VirtualMachine/web-01');
    expect(link).toHaveAttribute('target', '_blank');
    expect(link.getAttribute('rel')).toContain('noopener');
    await user.keyboard('{Escape}');
  });

  it('shows the notes the back end wrote, such as a CPU change that is waiting', async () => {
    open('/vms?vm=prod/db-01');
    const drawer = await screen.findByRole('dialog');
    expect(await within(drawer).findByText(/Configured 8, running 4\. The change is waiting to be applied\./)).toBeInTheDocument();
  });

  it('opens from a copied URL and closes with the button, leaving the rest of the view alone', async () => {
    const user = userEvent.setup();
    open('/vms?q=web&vm=prod/web-02');
    await screen.findByRole('dialog');
    await user.click(screen.getByRole('button', { name: /close/i }));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(window.location.search).toBe('?q=web');
  });

  it('can be opened with the keyboard from the quick view button beside the VM name, which links to the VM page', async () => {
    const user = userEvent.setup();
    open();
    const name = await screen.findByRole('link', { name: 'web-01' });
    expect(name).toHaveAttribute('href', '/vms/prod/web-01');
    const quick = screen.getByRole('button', { name: 'Quick view of web-01' });
    expect(quick).not.toBe(name);
    expect(screen.getAllByRole('link', { name: /web-01/ })).toHaveLength(1); // the button's name does not make a second link
    expect(quick.textContent).toBe(''); // no text of its own: the row's text and height stay as they were
    quick.focus();
    await user.keyboard('{Enter}');
    const drawer = await screen.findByRole('dialog');
    expect(window.location.search).toBe('?vm=prod/web-01');
    expect(within(drawer).getByRole('link', { name: 'Open the full page of web-01' })).toHaveAttribute('href', '/vms/prod/web-01');
  });

  it('says the VM could not be found when the server does not know it, instead of showing an empty drawer', async () => {
    open('/vms?vm=prod/gone');
    const drawer = await screen.findByRole('dialog');
    expect(await within(drawer).findByText('No such VM.')).toBeInTheDocument();
  });
});

describe('filters for hidden columns', () => {
  it('has a filter for an enum column only while the column is shown', async () => {
    open();
    await screen.findByText('web-01');
    expect(screen.queryByRole('combobox', { name: /^Run strategy/ })).not.toBeInTheDocument();
    expect(screen.getByRole('combobox', { name: /^Status/ })).toBeInTheDocument();
  });

  it('keeps the filter of a hidden column while it is applied, so it can be cleared', async () => {
    open('/vms?filter=runStrategy:in:Always');
    expect(await screen.findByRole('combobox', { name: /^Run strategy/ })).toBeInTheDocument();
  });

  it('shows the filter once the column is chosen', async () => {
    open('/vms?columns=name,runStrategy');
    expect(await screen.findByRole('combobox', { name: /^Run strategy/ })).toBeInTheDocument();
    expect(screen.queryByRole('combobox', { name: /^Status/ })).not.toBeInTheDocument();
  });
});

describe('console links', () => {
  const bad = (url: string) => VM_ROWS.map((r) => ({ ...r, cells: { ...r.cells, console: url } }));

  it('names each link in the table after its VM', async () => {
    open('/vms?columns=name,console');
    const row = (await screen.findByText('db-01')).closest('tr')!;
    expect(within(row).getByRole('link', { name: 'Open db-01 in the OpenShift console' })).toHaveAttribute('target', '_blank');
  });

  it('makes no link in the table from an address that is not http or https', async () => {
    server = fakeServer(bad('javascript:alert(1)'));
    open('/vms?columns=name,console');
    const row = (await screen.findByText('db-01')).closest('tr')!;
    expect(within(row).queryByRole('link', { name: /OpenShift console/ })).toBeNull();
    expect(within(row).getAllByRole('cell').map((c) => c.textContent)).toEqual(['db-01', '–']);
  });

  it('makes no link in the drawer from an address that is not http or https', async () => {
    server = fakeServer(VM_ROWS, (id) => {
      const d = vmDetail(id);
      return d && { ...d, cells: { ...d.cells, console: 'data:text/html,hi' } };
    });
    open('/vms?vm=prod/web-01');
    const drawer = await screen.findByRole('dialog');
    expect(await within(drawer).findByText(/No console link/)).toBeInTheDocument();
    expect(within(drawer).queryByRole('link', { name: /OpenShift console/ })).toBeNull();
  });

  it('writes the odd characters of a VM name into the accessible name unchanged', async () => {
    const odd = 'a b?c#d%e/f';
    server = fakeServer([{ id: `prod/${odd}`, cells: { ...VM_ROWS[0].cells, name: odd } }]);
    open('/vms?columns=name,console');
    expect(await screen.findByRole('link', { name: `Open ${odd} in the OpenShift console` })).toBeInTheDocument();
  });
});
