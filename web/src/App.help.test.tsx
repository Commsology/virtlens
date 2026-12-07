import { render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import App from './App';
import { fakeSignInServer } from './test-auth-server';
import { serveHelp } from './test-help';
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
});

const helpLink = () => screen.findByRole('link', { name: /^Help: / });

describe('the Help link of each page of the web interface', () => {
  it('opens the reference page of the table on a table page', async () => {
    window.history.replaceState(null, '', '/vms');
    fakeServer();
    serveHelp();
    render(<App />);
    const link = await helpLink();
    expect(link).toHaveAttribute('href', '/docs/table-vms');
    expect(link).toHaveAttribute('target', '_blank');
    expect(link).toHaveAttribute('rel', 'noopener noreferrer');
    expect(link).toHaveAccessibleName('Help: Title of table-vms, in the manual (opens in a new tab)');
  });

  it('opens the page of the report on a report page', async () => {
    window.history.replaceState(null, '', '/rightsize');
    fakeServer();
    serveHelp();
    render(<App />);
    expect(await helpLink()).toHaveAttribute('href', '/docs/report-rightsize');
  });

  it('opens the contents on a page the manual does not explain, the page of one VM among them', async () => {
    window.history.replaceState(null, '', '/vms/prod/web-01');
    fakeServer();
    pageServer();
    serveHelp();
    render(<App />);
    expect(await screen.findByRole('heading', { level: 1, name: 'web-01' })).toBeInTheDocument();
    const link = await helpLink();
    expect(link).toHaveAttribute('href', '/docs/');
    expect(link).toHaveAccessibleName('Help: the manual contents (opens in a new tab)');
  });

  it('is on the sign-in page, and opens the getting-started page', async () => {
    window.history.replaceState(null, '', '/vms');
    fakeSignInServer();
    serveHelp();
    render(<App />);
    expect(await screen.findByRole('heading', { name: 'Sign in to VirtLens' })).toBeInTheDocument();
    expect(await helpLink()).toHaveAttribute('href', '/docs/getting-started');
  });

  it('opens the contents when the program cannot give the map', async () => {
    window.history.replaceState(null, '', '/vms');
    fakeServer();
    serveHelp(503);
    render(<App />);
    expect(await helpLink()).toHaveAttribute('href', '/docs/');
  });
});
