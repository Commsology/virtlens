import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { fakeServer } from '../test-server';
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

const GROUPS = ['Findings', 'Usage', 'Configuration', 'Disks', 'Network', 'Activity'];

describe('the layout of the VM page', () => {
  it('has a short header of key facts above the sections', async () => {
    render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    const head = within(await screen.findByRole('group', { name: 'Key facts' }));
    expect(head.getByText('Status').nextElementSibling).toHaveTextContent('Running');
    expect(head.getByText('Node').nextElementSibling).toHaveTextContent('node-1');
    expect(head.getByText('vCPUs').nextElementSibling).toHaveTextContent('2');
    expect(head.getByText('Memory').nextElementSibling).toHaveTextContent('4 GiB');
  });

  it('has the six sections, each with a heading, in order', async () => {
    render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    await screen.findByRole('group', { name: 'Key facts' });
    const headings = screen.getAllByRole('heading', { level: 2 }).map((h) => h.textContent);
    expect(headings).toEqual(GROUPS);
  });

  it('has a jump list that names each section and scrolls to it', async () => {
    const user = userEvent.setup();
    const scroll = vi.fn();
    window.HTMLElement.prototype.scrollIntoView = scroll;
    render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    const nav = within(await screen.findByRole('navigation', { name: 'On this page' }));
    expect(nav.getAllByRole('link').map((l) => l.textContent)).toEqual(GROUPS);
    await user.click(nav.getByRole('link', { name: 'Network' }));
    expect(scroll).toHaveBeenCalledTimes(1);
    expect(scroll.mock.contexts[0]).toBe(document.getElementById('vm-network'));
  });

  it('puts snapshots with the disks and the guest details with the configuration', async () => {
    render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    const disks = (await screen.findByRole('heading', { level: 2, name: 'Disks' })).closest('.vl-group') as HTMLElement;
    expect(within(disks).getByRole('region', { name: 'Snapshots' })).toBeInTheDocument();
    const config = screen.getByRole('heading', { level: 2, name: 'Configuration' }).closest('.vl-group') as HTMLElement;
    expect(within(config).getByRole('region', { name: 'Guest details' })).toBeInTheDocument();
  });

  it('gives no two headings in the Configuration section the same name', async () => {
    render(<VMPage ns="prod" name="web-01" pollMs={10} />);
    const config = (await screen.findByRole('heading', { level: 2, name: 'Configuration' })).closest('.vl-group') as HTMLElement;
    const names = within(config).getAllByRole('heading').map((h) => h.textContent);
    expect(names).toContain('Run settings');
    expect(new Set(names).size).toBe(names.length);
  });

  it('has no jump list or key facts when embedded in the Fleet view', async () => {
    render(<VMPage ns="prod" name="web-01" pollMs={10} embedded />);
    await screen.findByRole('region', { name: 'Hardware' });
    expect(screen.queryByRole('navigation', { name: 'On this page' })).toBeNull();
    expect(screen.queryByRole('group', { name: 'Key facts' })).toBeNull();
  });
});
