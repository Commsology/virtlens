import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import App from './App';
import { SECTIONS } from './nav';

function mockOS(dark: boolean) {
  window.matchMedia = vi.fn().mockImplementation((query: string) => ({
    matches: dark,
    media: query,
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
  })) as unknown as typeof window.matchMedia;
}

beforeEach(() => {
  mockOS(false);
  document.documentElement.removeAttribute('data-carbon-theme');
  document.documentElement.classList.remove('cds--g100');
  vi.stubGlobal(
    'fetch',
    vi.fn().mockImplementation(async () =>
      new Response(JSON.stringify({ cluster: { name: 'demo-cluster' }, demo: true }), {
        headers: { 'Content-Type': 'application/json' },
      }),
    ),
  );
});

describe('App shell', () => {
  it('shows the cluster name read from /api/v1/session in the header', async () => {
    render(<App />);
    expect(await screen.findByText('demo-cluster')).toBeInTheDocument();
    expect(fetch).toHaveBeenCalledWith('/api/v1/session', expect.anything());
  });

  it('shows the cluster by name and no address when the cluster has a name', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockImplementation(async () => new Response(JSON.stringify({ cluster: { name: 'lab-x7k2p' }, demo: true }), { headers: { 'Content-Type': 'application/json' } })),
    );
    render(<App />);
    expect(await screen.findByTestId('cluster-name')).toHaveTextContent('lab-x7k2p');
    expect(screen.queryByTestId('cluster-address')).toBeNull();
  });

  it('shows that the name is not known and the address as secondary text when the cluster gives no name', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockImplementation(async () => new Response(JSON.stringify({ cluster: { name: '', address: '172.26.0.1:443' }, demo: true }), { headers: { 'Content-Type': 'application/json' } })),
    );
    render(<App />);
    await screen.findByTestId('cluster-address');
    await waitFor(() => expect(screen.getByTestId('cluster-name')).toHaveTextContent('Cluster name not known'));
    expect(screen.getByTestId('cluster-address')).toHaveTextContent('172.26.0.1:443');
  });

  describe('a cluster whose name only the first read gives', () => {
    const json = (body: unknown) => new Response(JSON.stringify(body), { headers: { 'Content-Type': 'application/json' } });
    const status = (extra: object) => ({ state: 'idle', refusals: [], missing: [], refreshIntervalSeconds: 3600, ...extra });
    const noName = { cluster: { name: '', address: '172.26.0.1:443' }, demo: true };

    it('does not say the name is not known while the status has not answered, then shows the name once it does', async () => {
      let answer: (r: Response) => void = () => undefined;
      vi.stubGlobal(
        'fetch',
        vi.fn().mockImplementation((url: string) => (url === '/api/v1/status' ? new Promise<Response>((resolve) => (answer = resolve)) : Promise.resolve(json(noName)))),
      );
      render(<App />);
      await screen.findByTestId('cluster-address');
      expect(screen.getByTestId('cluster-name')).toHaveTextContent('Loading');
      expect(screen.queryByText('Cluster name not known')).toBeNull();
      answer(json(status({ cluster: { name: 'dakmjdqf0rpvr8ketsmg' } })));
      await waitFor(() => expect(screen.getByTestId('cluster-name')).toHaveTextContent('dakmjdqf0rpvr8ketsmg'));
    });

    it('asks the status again while nothing has been read, and shows the name the later answer gives', async () => {
      const answers = [status({ state: 'loading' }), status({ cluster: { name: 'dakmjdqf0rpvr8ketsmg' } })];
      vi.stubGlobal(
        'fetch',
        vi.fn().mockImplementation(async (url: string) => (url === '/api/v1/status' ? json(answers.length > 1 ? answers.shift() : answers[0]) : json(noName))),
      );
      render(<App />);
      expect(await screen.findByText('Loading', { selector: '[data-testid="cluster-name"]' })).toBeInTheDocument();
      expect(await screen.findByText('dakmjdqf0rpvr8ketsmg', { selector: '[data-testid="cluster-name"]' }, { timeout: 4000 })).toBeInTheDocument();
    });

    it('says the name is not known once the status has answered and nothing names the cluster', async () => {
      vi.stubGlobal('fetch', vi.fn().mockImplementation(async (url: string) => json(url === '/api/v1/status' ? status({}) : noName)));
      render(<App />);
      await waitFor(() => expect(screen.getByTestId('cluster-name')).toHaveTextContent('Cluster name not known'));
    });
  });

  it('says so when the session cannot be read, instead of showing a blank name', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response('no', { status: 500 })));
    render(<App />);
    expect(await screen.findByText('cluster not known')).toBeInTheDocument();
  });

  it('lists every section of the architecture in the side navigation', () => {
    render(<App />);
    const nav = screen.getByRole('navigation', { name: 'Side navigation' });
    for (const section of SECTIONS) {
      for (const item of section.items) {
        expect(within(nav).getByRole('link', { name: item.label })).toBeInTheDocument();
      }
    }
    for (const label of [
      'Dashboard', 'Fleet', 'VMs', 'Nodes', 'Disks', 'Network interfaces', 'Networks', 'Node network policies', 'CPU', 'Memory',
      'Guest file systems', 'Snapshots', 'Storage', 'PVCs', 'DataVolumes', 'Images',
      'Templates and instance types', 'Quotas', 'Limits', 'Migrations', 'MTV plans', 'Events', 'Operators', 'Health',
      'Topology', 'Right-sizing', 'Licence counts', 'Showback',
    ]) {
      expect(within(nav).getByRole('link', { name: label })).toBeInTheDocument();
    }
  });
});

describe('themes', () => {
  it('uses the dark theme when the OS prefers dark', () => {
    mockOS(true);
    render(<App />);
    expect(document.documentElement).toHaveAttribute('data-carbon-theme', 'g100');
    expect(document.documentElement).toHaveClass('cds--g100');
  });

  it('uses the light theme when the OS prefers light', () => {
    render(<App />);
    expect(document.documentElement).toHaveAttribute('data-carbon-theme', 'g10');
    expect(document.documentElement).not.toHaveClass('cds--g100');
  });

  it('can be pinned in settings and the choice is remembered', async () => {
    const user = userEvent.setup();
    const first = render(<App />);
    await user.click(screen.getByRole('button', { name: 'Settings' }));
    await user.click(screen.getByLabelText('Dark'));
    await waitFor(() =>
      expect(document.documentElement).toHaveAttribute('data-carbon-theme', 'g100'),
    );
    expect(localStorage.getItem('virtlens.theme')).toBe('dark');

    first.unmount();
    document.documentElement.removeAttribute('data-carbon-theme');
    render(<App />);
    expect(document.documentElement).toHaveAttribute('data-carbon-theme', 'g100');
  });
});
