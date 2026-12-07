import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import App from './App';
import { setCluster } from './api/cluster';
import { fakeSignInServer } from './test-auth-server';
import { fakeMultiServer } from './test-multi-server';

beforeEach(() => {
  window.matchMedia = vi.fn().mockImplementation((query: string) => ({
    matches: false,
    media: query,
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
  })) as unknown as typeof window.matchMedia;
});
afterEach(() => vi.restoreAllMocks());

async function openPanel(path: string, ready: () => Promise<unknown>) {
  const user = userEvent.setup();
  window.history.replaceState(null, '', path);
  fakeSignInServer({ signedIn: true });
  render(<App />);
  await ready();
  await user.click(screen.getByRole('button', { name: 'Export' }));
  return { user, panel: screen.getByLabelText('Export panel') };
}

const onVms = () => screen.findByText('web-01');

describe('the Export panel', () => {
  it('is a list of four items, each with an icon and a label of its own', async () => {
    const { panel } = await openPanel('/vms', onVms);
    const items = within(panel).getAllByRole('listitem');
    expect(items.map((li) => li.textContent)).toEqual([
      'Workbook (all tables)',
      'Workbook (RVTools layout)',
      'This table as CSV',
      'Report…',
    ]);
    for (const li of items) {
      expect(li.querySelector('button svg'), li.textContent ?? '').not.toBeNull();
    }
  });

  it('says why this table as CSV is off when the page has no table', async () => {
    const { panel } = await openPanel('/', () => screen.findByRole('heading', { level: 1 }));
    const csv = within(panel).getByRole('button', { name: 'This table as CSV' });
    expect(csv).toBeDisabled();
    const reason = within(panel).getByText('Open a table to export it');
    expect(csv).toHaveAccessibleDescription('Open a table to export it');
    expect(reason).toBeVisible();
  });

  it('gives no reason when this table as CSV is available', async () => {
    const { panel } = await openPanel('/vms', onVms);
    expect(within(panel).getByRole('button', { name: 'This table as CSV' })).toBeEnabled();
    expect(within(panel).queryByText('Open a table to export it')).not.toBeInTheDocument();
  });

  it('keeps the items in reading order for the keyboard', async () => {
    const { user } = await openPanel('/vms', onVms);
    const names = ['Workbook (all tables)', 'Workbook (RVTools layout)', 'This table as CSV', 'Report…'];
    screen.getByRole('button', { name: names[0] }).focus();
    for (const name of names.slice(1)) {
      await user.tab();
      expect(screen.getByRole('button', { name })).toHaveFocus();
    }
  });
});

const isOpen = (panel: HTMLElement) => panel.classList.contains('cds--header-panel--expanded');

describe('closing the Export panel', () => {
  it('closes on Escape and gives focus back to the Export button', async () => {
    const { user, panel } = await openPanel('/vms', onVms);
    within(panel).getByRole('button', { name: 'Workbook (all tables)' }).focus();
    expect(isOpen(panel)).toBe(true);
    await user.keyboard('{Escape}');
    expect(isOpen(panel)).toBe(false);
    expect(screen.getByRole('button', { name: 'Export' })).toHaveFocus();
  });

  it('closes on a click on the page behind it', async () => {
    const { user, panel } = await openPanel('/vms', onVms);
    await user.click(screen.getByText('web-01'));
    expect(isOpen(panel)).toBe(false);
  });

  it('stays open on a click inside it', async () => {
    const { user, panel } = await openPanel('/vms', onVms);
    await user.click(panel);
    expect(isOpen(panel)).toBe(true);
  });

  it('closes on a second click of the Export button, as before', async () => {
    const { user, panel } = await openPanel('/vms', onVms);
    await user.click(screen.getByRole('button', { name: 'Export' }));
    expect(isOpen(panel)).toBe(false);
  });
});

describe('the Export panel across all clusters', () => {
  it('says why the report is off', async () => {
    const user = userEvent.setup();
    window.history.replaceState(null, '', '/vms');
    window.sessionStorage.clear();
    setCluster('');
    fakeMultiServer({ signedIn: ['east', 'west'] });
    render(<App />);
    await screen.findByText('web-01');
    await user.selectOptions(screen.getByLabelText('Switch cluster'), 'all');
    await user.click(screen.getByRole('button', { name: 'Export' }));
    const report = within(screen.getByLabelText('Export panel')).getByRole('button', { name: 'Report…' });
    expect(report).toBeDisabled();
    expect(report).toHaveAccessibleDescription('Choose one cluster to build a report');
  });
});

async function openSettings() {
  const user = userEvent.setup();
  window.history.replaceState(null, '', '/vms');
  fakeSignInServer({ signedIn: true });
  render(<App />);
  await onVms();
  await user.click(screen.getByRole('button', { name: 'Settings' }));
  return { user, panel: screen.getByLabelText('Settings panel') };
}

describe('closing the Settings panel', () => {
  it('closes on Escape and gives focus back to the Settings button', async () => {
    const { user, panel } = await openSettings();
    within(panel).getAllByRole('radio')[0].focus();
    expect(isOpen(panel)).toBe(true);
    await user.keyboard('{Escape}');
    expect(isOpen(panel)).toBe(false);
    expect(screen.getByRole('button', { name: 'Settings' })).toHaveFocus();
  });

  it('closes on a click on the page behind it', async () => {
    const { user, panel } = await openSettings();
    await user.click(screen.getByText('web-01'));
    expect(isOpen(panel)).toBe(false);
  });

  it('stays open on a click inside it', async () => {
    const { user, panel } = await openSettings();
    await user.click(panel);
    expect(isOpen(panel)).toBe(true);
  });

  it('closes on a second click of the Settings button, as before', async () => {
    const { user, panel } = await openSettings();
    await user.click(screen.getByRole('button', { name: 'Settings' }));
    expect(isOpen(panel)).toBe(false);
  });
});
