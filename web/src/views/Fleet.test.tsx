import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { fakeServer, VM_ROWS } from '../test-server';
import { pageServer } from '../test-vmpage';
import Fleet from './Fleet';

vi.mock('@carbon/charts-react', () => ({
  GaugeChart: () => <div data-testid="gauge" />,
  LineChart: () => <div data-testid="line" />,
}));

beforeEach(() => {
  window.localStorage.clear();
  window.history.replaceState(null, '', '/fleet');
  fakeServer();
  pageServer();
});

describe('the Fleet tree', () => {
  it('groups the VMs by namespace, and every group can be opened', async () => {
    const user = userEvent.setup();
    render(<Fleet version={0} pollMs={10} />);
    const tree = await screen.findByRole('tree', { name: 'VMs' });
    expect(within(tree).getByText('prod (3)')).toBeInTheDocument();
    expect(within(tree).getByText('dev (2)')).toBeInTheDocument();
    await user.click(within(tree).getByText('prod (3)'));
    expect(within(tree).getByText('web-01')).toBeInTheDocument();
    expect(within(tree).getByText('db-01')).toBeInTheDocument();
  });

  it('keeps a group open when the page reads again, which makes the nodes of the tree again', async () => {
    const user = userEvent.setup();
    const { rerender } = render(<Fleet version={0} pollMs={10} />);
    const tree = await screen.findByRole('tree', { name: 'VMs' });
    await user.click(within(tree).getByText('prod (3)'));
    expect(tree.querySelector('[id="group:prod"]')).toHaveAttribute('aria-expanded', 'true');
    rerender(<Fleet version={1} pollMs={10} />);
    await screen.findByRole('tree', { name: 'VMs' });
    expect(screen.getByRole('tree', { name: 'VMs' }).querySelector('[id="group:prod"]')).toHaveAttribute('aria-expanded', 'true');
  });

  it('groups by node, with the VMs that run nowhere together', async () => {
    const user = userEvent.setup();
    render(<Fleet version={0} pollMs={10} />);
    await screen.findByRole('tree', { name: 'VMs' });
    await user.click(screen.getByRole('tab', { name: 'Node' }));
    const tree = screen.getByRole('tree', { name: 'VMs' });
    expect(within(tree).getByText('node-1 (2)')).toBeInTheDocument();
    expect(within(tree).getByText('node-2 (1)')).toBeInTheDocument();
    expect(within(tree).getByText('Not running (2)')).toBeInTheDocument();
  });

  it('narrows the tree by a search on the name', async () => {
    const user = userEvent.setup();
    render(<Fleet version={0} pollMs={10} />);
    await screen.findByRole('tree', { name: 'VMs' });
    await user.type(screen.getByRole('searchbox', { name: 'Search VMs' }), 'sandbox');
    const tree = screen.getByRole('tree', { name: 'VMs' });
    await waitFor(() => expect(within(tree).queryByText('prod (3)')).toBeNull());
    expect(within(tree).getByText('dev (1)')).toBeInTheDocument();
    expect(within(tree).getByText('sandbox-01')).toBeInTheDocument();
  });

  it('shows the page of the VM clicked, remembers it, and links to its full page', async () => {
    const user = userEvent.setup();
    const { unmount } = render(<Fleet version={0} pollMs={10} />);
    const tree = await screen.findByRole('tree', { name: 'VMs' });
    await user.click(within(tree).getByText('prod (3)'));
    await user.click(within(tree).getByText('web-01'));
    expect(await screen.findByTestId('dial-cpu-value')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Open the full page of web-01' })).toHaveAttribute('href', '/vms/prod/web-01');
    expect(window.localStorage.getItem('virtlens.fleet.last')).toBe('prod/web-01');
    unmount();

    render(<Fleet version={0} pollMs={10} />);
    expect(await screen.findByRole('link', { name: 'Open the full page of web-01' })).toBeInTheDocument();
  });

  it('forgets a remembered VM that no longer exists instead of showing an error', async () => {
    window.localStorage.setItem('virtlens.fleet.last', 'prod/gone');
    render(<Fleet version={0} pollMs={10} />);
    await screen.findByRole('tree', { name: 'VMs' });
    expect(screen.getByText('Choose a VM in the tree.')).toBeInTheDocument();
  });

  it('has panes that can be resized with the keyboard, and remembers the width', async () => {
    const user = userEvent.setup();
    const { unmount } = render(<Fleet version={0} pollMs={10} />);
    await screen.findByRole('tree', { name: 'VMs' });
    const sep = screen.getByRole('separator', { name: 'Resize the tree' });
    const before = Number(sep.getAttribute('aria-valuenow'));
    sep.focus();
    await user.keyboard('{ArrowRight}{ArrowRight}');
    expect(Number(sep.getAttribute('aria-valuenow'))).toBeGreaterThan(before);
    const after = Number(sep.getAttribute('aria-valuenow'));
    unmount();
    render(<Fleet version={0} pollMs={10} />);
    await screen.findByRole('tree', { name: 'VMs' });
    expect(Number(screen.getByRole('separator', { name: 'Resize the tree' }).getAttribute('aria-valuenow'))).toBe(after);
  });

  it('draws only the VMs of open groups, a hundred at a time, so a large estate stays light', async () => {
    const user = userEvent.setup();
    const many = Array.from({ length: 1200 }, (_, i) => ({
      id: `big/vm-${String(i).padStart(4, '0')}`,
      cells: { ...VM_ROWS[0].cells, name: `vm-${String(i).padStart(4, '0')}`, namespace: 'big', node: 'node-1' },
    }));
    fakeServer([...many, ...VM_ROWS]);
    render(<Fleet version={0} pollMs={10} />);
    const tree = await screen.findByRole('tree', { name: 'VMs' });
    expect(within(tree).getByText('big (1200)')).toBeInTheDocument();
    expect(tree.querySelectorAll('li[id^="vm:"]').length).toBe(0); // no group is open: no VM is drawn
    await user.click(within(tree).getByText('big (1200)'));
    expect(tree.querySelectorAll('li[id^="vm:"]').length).toBe(100);
    await user.click(within(tree).getByText('Show 100 more (1100 left)'));
    expect(tree.querySelectorAll('li[id^="vm:"]').length).toBe(200);
  });

  it('does not read every page again when the data has not changed, and does when it has', async () => {
    const server = fakeServer();
    pageServer();
    const { rerender } = render(<Fleet version={0} takenAt="t1" pollMs={10} />);
    await screen.findByRole('tree', { name: 'VMs' });
    const reads = () => server.rowCalls().length;
    const first = reads();
    rerender(<Fleet version={1} takenAt="t1" pollMs={10} />);
    rerender(<Fleet version={2} takenAt="t1" pollMs={10} />);
    expect(reads()).toBe(first);
    rerender(<Fleet version={3} takenAt="t2" pollMs={10} />);
    await waitFor(() => expect(reads()).toBeGreaterThan(first));
  });
});
