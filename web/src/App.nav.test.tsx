import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import App from './App';
import { SECTIONS } from './nav';
import { fakeServer } from './test-server';

beforeEach(() => {
  window.matchMedia = vi.fn().mockImplementation((query: string) => ({
    matches: false,
    media: query,
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
  })) as unknown as typeof window.matchMedia;
  window.history.replaceState(null, '', '/');
  fakeServer();
});

const nav = () => screen.getByRole('navigation', { name: 'Side navigation' });
const open = () =>
  within(nav())
    .getAllByRole('button')
    .filter((b) => b.getAttribute('aria-expanded') === 'true')
    .map((b) => b.textContent);
const groups = SECTIONS.filter((s) => !(s.items.length === 1 && s.items[0].label === s.label)).map((s) => s.label);

describe('the side menu opens only the group of the current page', () => {
  it('has every group closed except Overview on the Dashboard', () => {
    render(<App />);
    expect(groups.length).toBeGreaterThan(2);
    expect(open()).toEqual(['Overview']);
  });

  it('opens Inventory and closes the others when the path is in Inventory', () => {
    window.history.replaceState(null, '', '/vms');
    render(<App />);
    expect(open()).toEqual(['Inventory']);
  });

  it('moves the open group when a link in another group is followed, and a group the user opens by hand stays open while they stay in the same group', async () => {
    const user = userEvent.setup();
    window.history.replaceState(null, '', '/vms');
    render(<App />);
    await user.click(within(nav()).getByRole('button', { name: 'Reports' }));
    expect(open()).toEqual(['Inventory', 'Reports']);
    await user.click(within(nav()).getByRole('link', { name: 'Nodes' }));
    expect(open()).toEqual(['Inventory', 'Reports']);
    await user.click(within(nav()).getByRole('link', { name: 'Showback' }));
    expect(open()).toEqual(['Reports']);
  });
});
