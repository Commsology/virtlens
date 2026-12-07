import { act, render, screen, waitFor, within } from '@testing-library/react';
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

describe('routes are paths, so a view with its sort, filters and page can be a URL', () => {
  it('every side-navigation link is a real path, not a hash', () => {
    render(<App />);
    for (const item of SECTIONS.flatMap((s) => s.items)) {
      expect(within(nav()).getByRole('link', { name: item.label })).toHaveAttribute('href', `/${item.id}`);
    }
  });

  it('opens a view from a link without loading the page, and marks the current link', async () => {
    const user = userEvent.setup();
    render(<App />);
    await user.click(within(nav()).getByRole('link', { name: 'VMs' }));
    expect(window.location.pathname).toBe('/vms');
    expect(window.location.hash).toBe('');
    expect(screen.getByRole('heading', { level: 1, name: 'VMs' })).toBeInTheDocument();
    expect(within(nav()).getByRole('link', { name: 'VMs' })).toHaveAttribute('aria-current', 'page');
    expect(await screen.findByText('web-01')).toBeInTheDocument();
  });

  it('opens the view a path names, including its query string', async () => {
    window.history.replaceState(null, '', '/vms?q=db-01&columns=name,node');
    render(<App />);
    expect(await screen.findByText('db-01')).toBeInTheDocument();
    expect(screen.queryByText('web-01')).not.toBeInTheDocument();
    expect(screen.getByRole('searchbox')).toHaveValue('db-01');
  });

  it('follows the back button between views', async () => {
    const user = userEvent.setup();
    render(<App />);
    await user.click(within(nav()).getByRole('link', { name: 'VMs' }));
    await user.click(within(nav()).getByRole('link', { name: 'Nodes' }));
    expect(screen.getByRole('heading', { level: 1, name: 'Nodes' })).toBeInTheDocument();
    act(() => {
      window.history.back();
    });
    await waitFor(() => expect(screen.getByRole('heading', { level: 1, name: 'VMs' })).toBeInTheDocument());
  });

  it('opens the topology views from their path', async () => {
    window.history.replaceState(null, '', '/topology');
    render(<App />);
    expect(screen.getByRole('heading', { level: 1, name: 'Topology' })).toBeInTheDocument();
    expect(await screen.findByLabelText('View')).toBeInTheDocument();
  });
});
