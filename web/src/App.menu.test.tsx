import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import App from './App';
import { fakeServer } from './test-server';

beforeEach(() => {
  window.matchMedia = vi.fn().mockImplementation((query: string) => ({
    matches: false,
    media: query,
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
  })) as unknown as typeof window.matchMedia;
  window.history.replaceState(null, '', '/vms');
  fakeServer();
});

const nav = () => screen.getByRole('navigation', { name: 'Side navigation', hidden: true });
const button = () => screen.getByRole('button', { name: 'Open menu' });
const isOpen = () => nav().classList.contains('cds--side-nav--expanded');

describe('the side menu on a small screen', () => {
  it('is closed on load and has a menu button that says so', async () => {
    render(<App />);
    await screen.findByRole('navigation', { name: 'Side navigation', hidden: true });
    expect(isOpen()).toBe(false);
    expect(button()).toHaveAttribute('aria-expanded', 'false');
  });

  it('opens from the button and moves focus to the current page in the menu', async () => {
    const user = userEvent.setup();
    render(<App />);
    await user.click(button());
    expect(isOpen()).toBe(true);
    expect(button()).toHaveAttribute('aria-expanded', 'true');
    await waitFor(() => expect(nav().contains(document.activeElement)).toBe(true));
    expect(document.activeElement).toHaveAttribute('aria-current', 'page');
  });

  it('closes on Escape and puts focus back on the button', async () => {
    const user = userEvent.setup();
    render(<App />);
    await user.click(button());
    await user.keyboard('{Escape}');
    expect(isOpen()).toBe(false);
    expect(button()).toHaveFocus();
  });

  it('closes after a choice, even of the page already shown, and puts focus back on the button', async () => {
    const user = userEvent.setup();
    render(<App />);
    await user.click(button());
    await user.click(within(nav()).getByRole('link', { name: 'Nodes' }));
    expect(isOpen()).toBe(false);
    expect(button()).toHaveFocus();
    await user.click(button());
    await user.click(within(nav()).getByRole('link', { name: 'Nodes' }));
    expect(isOpen()).toBe(false);
  });

  it('closes from the button and when the page behind it is clicked', async () => {
    const user = userEvent.setup();
    render(<App />);
    await user.click(button());
    await user.click(button());
    expect(isOpen()).toBe(false);
    await user.click(button());
    await user.click(document.querySelector('.cds--side-nav__overlay')!);
    expect(isOpen()).toBe(false);
  });
});
