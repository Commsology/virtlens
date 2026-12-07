import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, expect, it, vi } from 'vitest';
import App from './App';

beforeEach(() => {
  window.matchMedia = vi.fn().mockImplementation((query: string) => ({
    matches: false,
    media: query,
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
  })) as unknown as typeof window.matchMedia;
  vi.stubGlobal(
    'fetch',
    vi.fn().mockImplementation(async () => new Response(JSON.stringify({ cluster: { name: 'demo-cluster' }, demo: true }), { headers: { 'Content-Type': 'application/json' } })),
  );
});

it('links the third-party notices from the settings panel', async () => {
  render(<App />);
  await userEvent.setup().click(screen.getByRole('button', { name: 'Settings' }));
  const link = screen.getByRole('link', { name: 'Third-party notices' });
  expect(link).toHaveAttribute('href', '/third-party-notices.txt');
  expect(link).toHaveAttribute('target', '_blank');
});
