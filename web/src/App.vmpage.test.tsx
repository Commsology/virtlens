import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import App from './App';
import { fakeSignInServer } from './test-auth-server';
import { fakeServer } from './test-server';
import { pageServer } from './test-vmpage';

vi.mock('@carbon/charts-react', () => ({
  GaugeChart: () => <div data-testid="gauge" />,
  LineChart: () => <div data-testid="line" />,
  SimpleBarChart: () => <div />,
  GroupedBarChart: () => <div />,
}));

beforeEach(() => {
  window.matchMedia = vi.fn().mockImplementation((query: string) => ({
    matches: false,
    media: query,
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
  })) as unknown as typeof window.matchMedia;
  fakeServer();
  pageServer();
});

describe('the VM page route', () => {
  it('opens /vms/:ns/:name as the VM page, not the VMs table, and keeps VMs highlighted in the navigation', async () => {
    window.history.replaceState(null, '', '/vms/prod/web-01');
    render(<App />);
    expect(await screen.findByRole('heading', { level: 1, name: 'web-01' })).toBeInTheDocument();
    expect(await screen.findByTestId('dial-cpu-value')).toBeInTheDocument();
    expect(within(screen.getByRole('navigation', { name: 'Side navigation' })).getByRole('link', { name: 'VMs' })).toHaveAttribute('aria-current', 'page');
    expect(screen.getByRole('link', { name: 'Virtual machines' })).toHaveAttribute('href', '/vms');
  });

  it('opens /fleet as the Fleet view', async () => {
    window.history.replaceState(null, '', '/fleet');
    render(<App />);
    expect(await screen.findByRole('tree', { name: 'VMs' })).toBeInTheDocument();
  });

  it('keeps the address through sign-in, so a deep link lands on the VM page after login', async () => {
    const user = userEvent.setup();
    window.history.replaceState(null, '', '/vms/prod/web-01');
    fakeSignInServer();
    pageServer();
    render(<App />);
    await user.type(await screen.findByLabelText('API address'), 'https://api.lab.example.com:6443');
    await user.type(screen.getByLabelText('Token'), 'tok-alice');
    await user.click(screen.getByRole('button', { name: 'Sign in' }));
    expect(await screen.findByRole('heading', { level: 1, name: 'web-01' })).toBeInTheDocument();
    expect(await screen.findByTestId('dial-cpu-value')).toBeInTheDocument();
    expect(window.location.pathname).toBe('/vms/prod/web-01');
  });
});
