import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { fakeSignInServer, KUBECONFIG, type AuthFake } from '../test-auth-server';
import LoginPage from './LoginPage';

let server: AuthFake;
beforeEach(() => {
  server = fakeSignInServer();
  sessionStorage.clear();
});

// Carbon's text fields carry their own empty role="alert" counters, so look at all alerts.
const alerts = () => screen.getAllByRole('alert').map((a) => a.textContent ?? '').join(' | ');

const fillToken = async (user: ReturnType<typeof userEvent.setup>, token: string) => {
  await user.type(screen.getByLabelText('API address'), 'https://api.lab.example.com:6443');
  await user.type(screen.getByLabelText('Token'), token);
};

describe('LoginPage, token', () => {
  it('asks for the API address and the token, and hides the token while it is typed', () => {
    render(<LoginPage onSignedIn={vi.fn()} />);
    expect(screen.getByRole('heading', { name: 'Sign in to VirtLens' })).toBeInTheDocument();
    expect(screen.getByLabelText('API address')).toHaveAttribute('type', 'text');
    expect(screen.getByLabelText('Token')).toHaveAttribute('type', 'password');
    expect(screen.getByLabelText(/Cluster CA certificate/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Sign in' })).toBeInTheDocument();
  });

  it('signs in: sends the CSRF token it was given and hands the session on', async () => {
    const user = userEvent.setup();
    const onSignedIn = vi.fn();
    render(<LoginPage onSignedIn={onSignedIn} />);
    await fillToken(user, 'tok-alice');
    await user.click(screen.getByRole('button', { name: 'Sign in' }));
    await waitFor(() => expect(onSignedIn).toHaveBeenCalled());
    expect(onSignedIn.mock.calls[0][0].user.name).toBe('alice@example.com');
    const post = server.authCalls.find((c) => c.method === 'POST' && c.path === '/api/v1/login')!;
    expect(post.csrf).toBe('login-csrf');
    expect(post.body).toMatchObject({ apiUrl: 'https://api.lab.example.com:6443', token: 'tok-alice' });
  });

  it('keeps the token out of browser storage and the address bar', async () => {
    const user = userEvent.setup();
    render(<LoginPage onSignedIn={vi.fn()} />);
    await fillToken(user, 'tok-alice');
    await user.click(screen.getByRole('button', { name: 'Sign in' }));
    await waitFor(() => expect(server.signedIn()).toBe(true));
    expect(JSON.stringify({ ...localStorage })).not.toContain('tok-alice');
    expect(JSON.stringify({ ...sessionStorage })).not.toContain('tok-alice');
    expect(window.location.href).not.toContain('tok-alice');
  });

  it('says in plain words when the token is refused, and does not sign in', async () => {
    const user = userEvent.setup();
    const onSignedIn = vi.fn();
    render(<LoginPage onSignedIn={onSignedIn} />);
    await fillToken(user, 'tok-bad');
    await user.click(screen.getByRole('button', { name: 'Sign in' }));
    await waitFor(() => expect(alerts()).toContain('The cluster rejected this token.'));
    expect(onSignedIn).not.toHaveBeenCalled();
  });

  it('says so when VirtLens cannot be reached, without a stack trace', async () => {
    const user = userEvent.setup();
    server = fakeSignInServer();
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('Failed to fetch')));
    render(<LoginPage onSignedIn={vi.fn()} />);
    await fillToken(user, 'tok-alice');
    await user.click(screen.getByRole('button', { name: 'Sign in' }));
    await waitFor(() => expect(alerts()).toContain('VirtLens could not be reached'));
  });
});

describe('LoginPage, kubeconfig', () => {
  const openKubeconfig = async (user: ReturnType<typeof userEvent.setup>) => {
    await user.click(screen.getByRole('radio', { name: 'Kubeconfig' }));
    await user.click(screen.getByLabelText('Paste your kubeconfig'));
    await user.paste(KUBECONFIG);
    await user.tab();
  };

  it('lists the contexts, selects the current one and explains each one it will not use', async () => {
    const user = userEvent.setup();
    render(<LoginPage onSignedIn={vi.fn()} />);
    await openKubeconfig(user);
    const select = await screen.findByLabelText('Context');
    expect(within(select).getAllByRole('option').map((o) => o.textContent)).toEqual(['good (lab-cluster)']);
    expect(select).toHaveValue('good');
    expect(screen.getByText(/runs a program on the VirtLens server/)).toBeInTheDocument();
    expect(screen.getByText('plugin')).toBeInTheDocument();
  });

  it('signs in with the pasted kubeconfig and the chosen context', async () => {
    const user = userEvent.setup();
    const onSignedIn = vi.fn();
    render(<LoginPage onSignedIn={onSignedIn} />);
    await openKubeconfig(user);
    await screen.findByLabelText('Context');
    await user.click(screen.getByRole('button', { name: 'Sign in' }));
    await waitFor(() => expect(onSignedIn).toHaveBeenCalled());
    const post = server.authCalls.find((c) => c.method === 'POST' && c.path === '/api/v1/login')!;
    expect(post.body).toEqual({ kubeconfig: KUBECONFIG, context: 'good' });
  });

  it('says plainly when the text is not a kubeconfig', async () => {
    const user = userEvent.setup();
    render(<LoginPage onSignedIn={vi.fn()} />);
    await user.click(screen.getByRole('radio', { name: 'Kubeconfig' }));
    await user.click(screen.getByLabelText('Paste your kubeconfig'));
    await user.paste('hello');
    await user.tab();
    await waitFor(() => expect(alerts()).toContain('not a kubeconfig file'));
  });

  it('does not offer to sign in when every context is refused', async () => {
    const user = userEvent.setup();
    const inner = globalThis.fetch;
    vi.stubGlobal(
      'fetch',
      vi.fn(async (input: Request | string, init?: RequestInit) => {
        const req = typeof input === 'string' ? new Request(new URL(input, 'http://localhost'), init) : input;
        if (new URL(req.url).pathname === '/api/v1/login/contexts') {
          return new Response(JSON.stringify({ current: 'plugin', contexts: [{ name: 'plugin', cluster: 'c', user: 'u', refused: 'This context signs in with an exec plugin, which runs a program on the VirtLens server, so VirtLens refuses it.' }] }), { headers: { 'Content-Type': 'application/json' } });
        }
        return inner(input, init);
      }),
    );
    render(<LoginPage onSignedIn={vi.fn()} />);
    await openKubeconfig(user);
    expect(await screen.findByText(/exec plugin/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Sign in' })).toBeDisabled();
  });
});
