import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import App from './App';
import { fakeSignInServer, type AuthFake } from './test-auth-server';

let server: AuthFake;

beforeEach(() => {
  window.matchMedia = vi.fn().mockImplementation((query: string) => ({
    matches: false,
    media: query,
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
  })) as unknown as typeof window.matchMedia;
  window.history.replaceState(null, '', '/vms');
});
afterEach(() => vi.restoreAllMocks());

const loginHeading = () => screen.queryByRole('heading', { name: 'Sign in to VirtLens' });

describe('App signed out', () => {
  it('shows the login page, and no side navigation, when there is no session', async () => {
    server = fakeSignInServer();
    render(<App />);
    expect(await screen.findByRole('heading', { name: 'Sign in to VirtLens' })).toBeInTheDocument();
    expect(screen.queryByRole('navigation', { name: 'Side navigation' })).not.toBeInTheDocument();
  });

  it('links to the manual in the footer of the login page and, once signed in, of every page', async () => {
    server = fakeSignInServer();
    const { unmount } = render(<App />);
    expect(await screen.findByRole('heading', { name: 'Sign in to VirtLens' })).toBeInTheDocument();
    expect(within(screen.getByTestId('manual-footer')).getByRole('link', { name: 'Manual' })).toHaveAttribute('href', '/docs/');
    unmount();
    server = fakeSignInServer({ signedIn: true });
    render(<App />);
    expect(await screen.findByTestId('user-name')).toBeInTheDocument();
    expect(within(screen.getByTestId('manual-footer')).getByRole('link', { name: 'Manual' })).toHaveAttribute('href', '/docs/');
  });

  it('signing in opens the view the URL named, with the user and cluster in the header', async () => {
    const user = userEvent.setup();
    server = fakeSignInServer();
    render(<App />);
    await user.type(await screen.findByLabelText('API address'), 'https://api.lab.example.com:6443');
    await user.type(screen.getByLabelText('Token'), 'tok-alice');
    await user.click(screen.getByRole('button', { name: 'Sign in' }));
    expect(await screen.findByText('web-01')).toBeInTheDocument();
    expect(screen.getByTestId('cluster-name')).toHaveTextContent('lab-cluster');
    expect(screen.getByTestId('user-name')).toHaveTextContent('alice@example.com');
    expect(loginHeading()).not.toBeInTheDocument();
  });

  it('shows who is signed in when a session already exists', async () => {
    server = fakeSignInServer({ signedIn: true });
    render(<App />);
    expect(await screen.findByTestId('user-name')).toHaveTextContent('alice@example.com');
  });

  it('signs out with the session CSRF token and returns to the login page', async () => {
    const user = userEvent.setup();
    server = fakeSignInServer({ signedIn: true });
    render(<App />);
    await user.click(await screen.findByRole('button', { name: 'Sign out' }));
    expect(await screen.findByRole('heading', { name: 'Sign in to VirtLens' })).toBeInTheDocument();
    const out = server.authCalls.find((c) => c.path === '/api/v1/logout')!;
    expect(out).toMatchObject({ method: 'POST', csrf: 'sess-csrf' });
    expect(server.signedIn()).toBe(false);
  });
});

describe('signing out', () => {
  it('forgets the showback rates an unnamed user kept in this tab, so the next one does not inherit them', async () => {
    const user = userEvent.setup();
    server = fakeSignInServer({ signedIn: true });
    sessionStorage.setItem('virtlens.showback.rates.', JSON.stringify({ currency: 'USD', vcpu: '10', memory: '', storage: '' }));
    render(<App />);
    await user.click(await screen.findByRole('button', { name: 'Sign out' }));
    await screen.findByRole('heading', { name: 'Sign in to VirtLens' });
    expect(sessionStorage.getItem('virtlens.showback.rates.')).toBeNull();
  });
});

describe('a session that ends while a view is open', () => {
  it('ends the view on the login page when the table is refreshed', async () => {
    const user = userEvent.setup();
    server = fakeSignInServer({ signedIn: true });
    render(<App />);
    await screen.findByText('web-01');
    server.expire();
    await user.click(screen.getByRole('button', { name: 'Memory' }));
    expect(await screen.findByRole('heading', { name: 'Sign in to VirtLens' })).toBeInTheDocument();
    expect(screen.queryByText('web-01')).not.toBeInTheDocument();
  });

  it('an export with no session goes to the login page and saves nothing', async () => {
    const user = userEvent.setup();
    server = fakeSignInServer({ signedIn: true });
    const create = vi.fn(() => 'blob:x');
    vi.stubGlobal('URL', Object.assign(URL, { createObjectURL: create, revokeObjectURL: vi.fn() }));
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {});
    render(<App />);
    await screen.findByText('web-01');
    server.expire();
    await user.click(screen.getByRole('link', { name: /Export CSV/ }));
    expect(await screen.findByRole('heading', { name: 'Sign in to VirtLens' })).toBeInTheDocument();
    expect(create).not.toHaveBeenCalled();
    expect(click).not.toHaveBeenCalled();
  });

  it('an export with a session saves the CSV the server sent', async () => {
    const user = userEvent.setup();
    server = fakeSignInServer({ signedIn: true });
    const create = vi.fn<(blob: Blob) => string>(() => 'blob:x');
    vi.stubGlobal('URL', Object.assign(URL, { createObjectURL: create, revokeObjectURL: vi.fn() }));
    const saved: string[] = [];
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (this: HTMLAnchorElement) {
      saved.push(this.download);
    });
    render(<App />);
    await screen.findByText('web-01');
    await user.click(screen.getByRole('link', { name: /Export CSV/ }));
    await waitFor(() => expect(saved).toEqual(['vms.csv']));
    expect(await create.mock.calls[0][0].text()).toBe('VM\nweb-01\n');
  });
});

describe('a signed-in cluster whose inventory has not been read yet', () => {
  it('says so, instead of showing an empty table that reads as no VMs', async () => {
    server = fakeSignInServer({ signedIn: true, inventoryLoaded: false });
    render(<App />);
    const note = await screen.findByText('Inventory not loaded yet');
    expect(note.closest('[role="status"], [role="alert"]')).not.toBeNull();
    expect(screen.getByText(/has not read this cluster yet/)).toBeInTheDocument();
    expect(screen.queryByRole('table')).not.toBeInTheDocument();
    expect(within(screen.getByRole('main')).queryByText(/0 items/)).not.toBeInTheDocument();
  });
});

describe('demo mode', () => {
  it('has no sign-out and no user name', async () => {
    const tables = fakeSignInServer({ signedIn: true });
    const inner = globalThis.fetch;
    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: Request | string, init?: RequestInit) => {
        const url = new URL(typeof input === 'string' ? input : input.url, 'http://localhost');
        if (url.pathname === '/api/v1/session') {
          return new Response(JSON.stringify({ cluster: { name: 'demo-cluster' }, demo: true }), { headers: { 'Content-Type': 'application/json' } });
        }
        return inner(input, init);
      }),
    );
    render(<App />);
    expect(await screen.findByText('demo-cluster')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Sign out' })).not.toBeInTheDocument();
    expect(screen.queryByTestId('user-name')).not.toBeInTheDocument();
    expect(tables.authCalls).toEqual([]);
  });

  it('single-user mode shows the user but has no sign-out', async () => {
    fakeSignInServer({ signedIn: true });
    const inner = globalThis.fetch;
    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: Request | string, init?: RequestInit) => {
        const url = new URL(typeof input === 'string' ? input : input.url, 'http://localhost');
        if (url.pathname === '/api/v1/session') {
          return new Response(JSON.stringify({ cluster: { name: 'lab' }, demo: false, singleUser: true, user: { name: 'kube:admin', groups: [] } }), { headers: { 'Content-Type': 'application/json' } });
        }
        return inner(input, init);
      }),
    );
    render(<App />);
    expect(await screen.findByTestId('user-name')).toHaveTextContent('kube:admin');
    expect(screen.queryByRole('button', { name: 'Sign out' })).not.toBeInTheDocument();
  });
});

describe('in a pod, where the cluster signs people in', () => {
  it('never shows the token and kubeconfig form: it says sign-in through the cluster failed and to reload', async () => {
    server = fakeSignInServer({ clusterSignIn: true });
    render(<App />);
    expect(await screen.findByText(/Sign-in through the cluster failed/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Reload' })).toBeInTheDocument();
    expect(loginHeading()).not.toBeInTheDocument();
    expect(screen.queryByLabelText('Token')).not.toBeInTheDocument();
    expect(server.authCalls.filter((c) => c.path.startsWith('/api/v1/login'))).toEqual([]);
  });

  it('never shows the form when the session ends while a view is open: it says the sign-in ended', async () => {
    const user = userEvent.setup();
    server = fakeSignInServer({ signedIn: true, clusterSignIn: true });
    render(<App />);
    await screen.findByText('web-01');
    server.expire();
    await user.click(screen.getByRole('button', { name: 'Memory' }));
    expect(await screen.findByText(/Your sign-in ended/)).toBeInTheDocument();
    expect(loginHeading()).not.toBeInTheDocument();
  });

  it("says 'Your sign-in ended' with a button to sign in when the proxy refuses the cookie while a view is open, and never HTTP 403", async () => {
    const user = userEvent.setup();
    server = fakeSignInServer({ signedIn: true, clusterSignIn: true });
    render(<App />);
    await screen.findByText('web-01');
    server.expireAtProxy();
    await user.click(screen.getByRole('button', { name: 'Memory' }));
    expect(await screen.findByText(/Your sign-in ended/)).toBeInTheDocument();
    expect(screen.getByText('Sign in again.')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Sign in' })).toBeInTheDocument();
    expect(screen.queryByText(/HTTP 403/)).not.toBeInTheDocument();
    expect(loginHeading()).not.toBeInTheDocument();
  });

  it("says 'Your sign-in ended' when the proxy refuses the cookie on the first load, not the local form", async () => {
    server = fakeSignInServer({ proxyRefuses: true });
    render(<App />);
    expect(await screen.findByText(/Your sign-in ended/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Sign in' })).toBeInTheDocument();
    expect(loginHeading()).not.toBeInTheDocument();
    expect(screen.queryByLabelText('Token')).not.toBeInTheDocument();
  });
});
