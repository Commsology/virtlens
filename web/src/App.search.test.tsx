import { render, screen, waitFor } from '@testing-library/react';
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
  const base = globalThis.fetch;
  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: Request | string, init?: RequestInit) => {
      const url = new URL(typeof input === 'string' ? input : input.url, 'http://localhost');
      if (url.pathname === '/api/v1/search') {
        return new Response(JSON.stringify({ total: 1, truncated: false, groups: [{ table: 'vms', title: 'Virtual machines', total: 1, hits: [{ column: 'name', label: 'VM', value: 'web-01', rows: 1, href: '/vms?filter=name:eq:web-01', vm: 'prod/web-01' }] }] }), {
          headers: { 'Content-Type': 'application/json' },
        });
      }
      return base(input, init);
    }),
  );
});

const overlay = () => screen.queryByRole('dialog', { name: /search/i });

describe('global search in the shell', () => {
  it('opens on Ctrl-K and on Cmd-K, whatever has the focus', async () => {
    const user = userEvent.setup();
    render(<App />);
    await screen.findByText('web-01');
    expect(overlay()).toBeNull();
    await user.keyboard('{Control>}k{/Control}');
    expect(await screen.findByRole('dialog')).toBeInTheDocument();
    await user.keyboard('{Escape}');
    await waitFor(() => expect(overlay()).toBeNull());
    await user.keyboard('{Meta>}k{/Meta}');
    expect(await screen.findByRole('dialog')).toBeInTheDocument();
  });

  it('does not disturb the table search box: a plain k types a k', async () => {
    const user = userEvent.setup();
    render(<App />);
    await screen.findByText('web-01');
    await user.type(screen.getByRole('searchbox'), 'k');
    expect(screen.getByRole('searchbox')).toHaveValue('k');
    expect(overlay()).toBeNull();
  });

  it('has a search field in the header that opens the overlay, starting from what was typed', async () => {
    const user = userEvent.setup();
    render(<App />);
    await screen.findByText('web-01');
    await user.type(screen.getByRole('textbox', { name: 'Search all tables' }), 'we');
    expect(await screen.findByRole('dialog')).toBeInTheDocument();
    expect(screen.getByRole('combobox', { name: 'Search' })).toHaveValue('we');
  });

  it('goes to the hit and closes', async () => {
    const user = userEvent.setup();
    render(<App />);
    await screen.findByText('web-01');
    await user.keyboard('{Control>}k{/Control}web');
    await user.click(await screen.findByRole('option', { name: /web-01/ }));
    expect(window.location.pathname + window.location.search).toBe('/vms?filter=name:eq:web-01');
    await waitFor(() => expect(overlay()).toBeNull());
  });
});
