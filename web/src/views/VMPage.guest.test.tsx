import { render, screen, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { fakeServer } from '../test-server';
import { guestServer, NO_SIZE, notRunningGuest, readyGuest } from '../test-guest';
import { pageServer } from '../test-vmpage';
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

describe('the guest block of the VM page', () => {
  it('shows the guest OS, agent, users and file systems the guest agent reported', async () => {
    guestServer(() => readyGuest());
    render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    const block = await screen.findByRole('region', { name: 'Guest details' });
    const facts = await within(block).findByText('Operating system');
    expect(facts.nextElementSibling).toHaveTextContent('Red Hat Enterprise Linux 9.6');
    expect(within(block).getByText('Kernel').nextElementSibling).toHaveTextContent('5.14.0-570.el9.x86_64');
    expect(within(block).getByText('Agent version').nextElementSibling).toHaveTextContent('9.0.0');
    expect(within(block).getByText('Hostname').nextElementSibling).toHaveTextContent('web-01.example.test');
    expect(within(block).getByRole('row', { name: /admin/ })).toBeInTheDocument();
    const root = within(within(block).getByRole('table', { name: 'Guest file systems' })).getByRole('row', { name: /\/ .*xfs/ });
    expect(root).toHaveTextContent('40 GiB');
    expect(root).toHaveTextContent('10 GiB');
    expect(root).toHaveTextContent('75');
  });

  it('shows a size the agent did not give as not known, never as zero', async () => {
    guestServer(() => readyGuest());
    render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    const table = await screen.findByRole('table', { name: 'Guest file systems' });
    const media = within(table).getByRole('row', { name: /\/media/ });
    expect(media).toHaveTextContent('–');
    expect(media).not.toHaveTextContent('0 B');
    expect(media).not.toHaveTextContent(/\b0\b/);
  });

  it('says why when the VM is not running, and shows no tables', async () => {
    guestServer(() => notRunningGuest());
    render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    const block = await screen.findByRole('region', { name: 'Guest details' });
    expect(await within(block).findByText(/VM not running/)).toBeInTheDocument();
    expect(within(block).queryByRole('table')).toBeNull();
  });

  it('says the file systems come from metrics, and why, when the list was refused', async () => {
    const g = readyGuest();
    g.fileSystems = {
      state: 'refused',
      reason: 'Guest agent not read: your rights do not allow reading virtualmachineinstances/filesystemlist (subresources.kubevirt.io, verb get). Figures are from metrics.',
      source: 'metrics',
      items: [{ mountPoint: '/', fsType: 'xfs', diskName: 'vda4', capacityBytes: 8 * 2 ** 30, usedBytes: 2 * 2 ** 30, freeBytes: 6 * 2 ** 30, freePercent: 75, sizeNote: null }],
    };
    guestServer(() => g);
    render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    const block = await screen.findByRole('region', { name: 'Guest details' });
    expect(await within(block).findByText(/your rights do not allow reading virtualmachineinstances\/filesystemlist/)).toBeInTheDocument();
    expect(within(block).getByText(/From the metrics/)).toBeInTheDocument();
    expect(within(block).getByRole('row', { name: /\/ .*xfs/ })).toHaveTextContent('8 GiB');
  });

  it('says why a file system has no capacity, and shows no 0 B for it', async () => {
    guestServer(() => readyGuest());
    render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    const block = await screen.findByRole('region', { name: 'Guest details' });
    const row = await within(block).findByRole('row', { name: /\/media/ });
    expect(row).not.toHaveTextContent('0 B');
    expect(within(block).getByText(/Capacity and Used are not known for \/media/)).toHaveTextContent(NO_SIZE);
  });

  it('adds no size note when every file system has a capacity', async () => {
    const g = readyGuest();
    g.fileSystems.items = g.fileSystems.items.slice(0, 1);
    guestServer(() => g);
    render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    const block = await screen.findByRole('region', { name: 'Guest details' });
    await within(block).findByRole('row', { name: /xfs/ });
    expect(within(block).queryByText(/are not known for/)).toBeNull();
  });

  it('says a refused part is refused and still shows the parts that were read', async () => {
    const g = readyGuest();
    g.users = { state: 'refused', reason: 'your rights do not allow reading virtualmachineinstances/userlist (subresources.kubevirt.io, verb get)', items: [] };
    guestServer(() => g);
    render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    const block = await screen.findByRole('region', { name: 'Guest details' });
    expect(await within(block).findByText(/virtualmachineinstances\/userlist/)).toBeInTheDocument();
    expect(within(block).queryByText('No user is logged in.')).toBeNull();
    expect(within(block).getByText('Operating system').nextElementSibling).toHaveTextContent('Red Hat Enterprise Linux 9.6');
  });

  it('says no user is logged in when the agent lists none', async () => {
    const g = readyGuest();
    g.users = { state: 'ok', items: [] };
    guestServer(() => g);
    render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    expect(await screen.findByText('No user is logged in.')).toBeInTheDocument();
  });

  it('keeps the rest of the page when the guest read fails, and says what failed', async () => {
    guestServer(() => ({ status: 502, error: 'VirtLens could not ask the guest agent just now. Try again in a moment.' }));
    render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    expect(await screen.findByText(/could not ask the guest agent/)).toBeInTheDocument();
    expect(screen.getByRole('region', { name: 'Hardware' })).toBeInTheDocument();
  });
});
