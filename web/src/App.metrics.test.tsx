import { render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import App from './App';
import { fakeInventoryServer } from './test-inventory-server';

beforeEach(() => {
  window.matchMedia = vi.fn().mockImplementation((query: string) => ({
    matches: false,
    media: query,
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
  })) as unknown as typeof window.matchMedia;
  window.history.replaceState(null, '', '/vms');
});
afterEach(() => {
  vi.restoreAllMocks();
});

describe('the header indicator for Prometheus', () => {
  it('shows what /api/v1/status says', async () => {
    fakeInventoryServer({ status: { metrics: { state: 'unreachable', reason: 'Prometheus did not answer.' } } });
    render(<App />);
    const el = await screen.findByTestId('prometheus-status');
    expect(el).toHaveTextContent('Metrics: unreachable');
  });

  it('is absent when the status has no metrics', async () => {
    fakeInventoryServer();
    render(<App />);
    await screen.findByTestId('data-age');
    expect(screen.queryByTestId('prometheus-status')).toBeNull();
  });
});
