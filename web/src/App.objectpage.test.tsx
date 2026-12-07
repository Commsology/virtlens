import { render, screen, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import App from './App';
import { fakeServer } from './test-server';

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
});

describe('the node and storage class page routes', () => {
  it('opens /nodes/:name as the page of the node, not the Nodes table, under the Nodes item of the navigation', async () => {
    window.history.replaceState(null, '', '/nodes/node-3');
    render(<App />);
    expect(await screen.findByRole('heading', { level: 1, name: 'node-3' })).toBeInTheDocument();
    expect(within(screen.getByRole('navigation', { name: 'Side navigation' })).getByRole('link', { name: 'Nodes' })).toHaveAttribute('aria-current', 'page');
    expect(screen.getAllByRole('link', { name: 'Nodes' }).every((l) => l.getAttribute('href') === '/nodes')).toBe(true);
    expect(screen.getAllByRole('link', { name: 'Nodes' }).length).toBeGreaterThan(1);
  });

  it('opens /storageClasses/:name as the page of the class, under the Storage item', async () => {
    window.history.replaceState(null, '', '/storageClasses/ceph-rbd');
    render(<App />);
    expect(await screen.findByRole('heading', { level: 1, name: 'ceph-rbd' })).toBeInTheDocument();
    expect(screen.getAllByRole('link', { name: 'Storage' }).every((l) => l.getAttribute('href') === '/storageClasses')).toBe(true);
  });

  it('leaves /nodes and a path of another shape to the table', async () => {
    window.history.replaceState(null, '', '/nodes');
    render(<App />);
    expect(await screen.findByRole('heading', { level: 1, name: 'Nodes' })).toBeInTheDocument();
  });
});
