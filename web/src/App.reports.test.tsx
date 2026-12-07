import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import App from './App';
import { fakeReports } from './test-reports';

beforeEach(() => {
  window.matchMedia = vi.fn().mockImplementation((query: string) => ({
    matches: false,
    media: query,
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
  })) as unknown as typeof window.matchMedia;
  window.history.replaceState(null, '', '/');
});
afterEach(() => vi.unstubAllGlobals());

describe('the report pages in the app', () => {
  it('opens a report from the Reports section, with its summary and its table', async () => {
    fakeReports();
    const user = userEvent.setup();
    render(<App />);
    const nav = screen.getByRole('navigation', { name: 'Side navigation' });
    await user.click(within(nav).getByRole('link', { name: 'Right-sizing' }));
    expect(window.location.pathname).toBe('/rightsize');
    expect(screen.getByRole('heading', { level: 1, name: 'Right-sizing' })).toBeInTheDocument();
    expect(await screen.findByTestId('card-fewer-vcpus-value')).toHaveTextContent('7');
    expect(await screen.findByRole('searchbox')).toBeInTheDocument();
  });

  it('opens the report a path names', async () => {
    window.history.replaceState(null, '', '/licence');
    fakeReports();
    render(<App />);
    expect(await screen.findByTestId('card-windows-vms-value')).toHaveTextContent('2');
  });

  it('exports the report table as CSV from the header, like any table', async () => {
    window.history.replaceState(null, '', '/showback');
    fakeReports();
    render(<App />);
    await screen.findByTestId('card-vms-value');
    await userEvent.setup().click(screen.getByRole('button', { name: 'Export' }));
    await waitFor(() => expect(screen.getByRole('button', { name: 'This table as CSV' })).toBeEnabled());
  });
});
