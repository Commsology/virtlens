import { vi } from 'vitest';
import type { components } from './api/schema';
import { fakeServer, type FakeServer } from './test-server';

type Session = components['schemas']['Session'];

export const KUBECONFIG = 'apiVersion: v1\nkind: Config\ncurrent-context: good\n# a pasted kubeconfig\n';

export interface Call {
  method: string;
  path: string;
  csrf: string | null;
  body: Record<string, string>;
}

export interface AuthFake extends FakeServer {
  authCalls: Call[];
  /** The session ends on the server: every later data call is 401. */
  expire: () => void;
  /** The sign-in proxy stops accepting the cookie (its key changed): every later call is its own HTML 403, which VirtLens never sees. */
  expireAtProxy: () => void;
  signedIn: () => boolean;
}

/**
 * A stand-in for the sign-in side of the back end, in front of the table fake.
 * Tokens: tok-alice is alice@example.com, tok-admin is kube:admin; anything else is refused.
 */
export function fakeSignInServer(opts: { signedIn?: boolean; inventoryLoaded?: boolean; clusterSignIn?: boolean; proxyRefuses?: boolean } = {}): AuthFake {
  const tables = fakeServer();
  const inner = globalThis.fetch;
  let signedIn = opts.signedIn ?? false;
  let user = 'alice@example.com';
  let proxyRefuses = opts.proxyRefuses ?? false;
  const authCalls: Call[] = [];
  const json = (body: unknown, status = 200) =>
    new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });
  const unauthorized = () =>
    proxyRefuses
      ? new Response('<html><body>Permission Denied</body></html>', { status: 403, headers: { 'Content-Type': 'text/html' } })
      : opts.clusterSignIn
      ? json({ error: 'Sign-in through the cluster failed. Reload the page.', signIn: 'cluster' }, 401)
      : json({ error: 'Your session has ended. Sign in again.' }, 401);
  const session = (): Session => ({
    cluster: { name: 'lab-cluster' },
    demo: false,
    user: { name: user, groups: ['system:authenticated'] },
    inventoryLoaded: opts.inventoryLoaded ?? true,
    csrfToken: 'sess-csrf',
    ...(opts.clusterSignIn ? { clusterSignIn: true } : {}),
  });

  vi.stubGlobal(
    'fetch',
    vi.fn(async (input: Request | string, init?: RequestInit) => {
      const req = typeof input === 'string' ? new Request(new URL(input, 'http://localhost'), init) : input;
      const path = new URL(req.url).pathname;
      const method = req.method;
      const text = method === 'POST' ? await req.clone().text() : '';
      const body = text ? (JSON.parse(text) as Record<string, string>) : {};
      const csrf = req.headers.get('X-CSRF-Token');
      if (path.startsWith('/api/v1/login') || path === '/api/v1/logout') authCalls.push({ method, path, csrf, body });

      if (proxyRefuses) return unauthorized();
      if (path === '/api/v1/session') return signedIn ? json(session()) : unauthorized();
      if (path === '/api/v1/login' && method === 'GET') return json({ csrfToken: 'login-csrf' });
      if (path === '/api/v1/login/contexts') {
        if (csrf !== 'login-csrf') return json({ error: 'The sign-in form has expired.' }, 403);
        if (body.kubeconfig !== KUBECONFIG) return json({ error: 'This is not a kubeconfig file that VirtLens can read.' }, 400);
        return json({
          current: 'good',
          contexts: [
            { name: 'good', cluster: 'lab-cluster', user: 'me' },
            { name: 'plugin', cluster: 'lab-cluster', user: 'cli', refused: 'This context signs in with an exec plugin, which runs a program on the VirtLens server, so VirtLens refuses it.' },
          ],
        });
      }
      if (path === '/api/v1/login' && method === 'POST') {
        if (csrf !== 'login-csrf') return json({ error: 'The sign-in form has expired.' }, 403);
        const tokens: Record<string, string> = { 'tok-alice': 'alice@example.com', 'tok-admin': 'kube:admin' };
        if (body.kubeconfig !== undefined) {
          if (body.context === 'plugin') return json({ error: 'This context signs in with an exec plugin, which runs a program on the VirtLens server, so VirtLens refuses it.' }, 400);
          user = 'alice@example.com';
        } else if (tokens[body.token]) {
          user = tokens[body.token];
        } else {
          return json({ error: 'The cluster rejected this token.' }, 400);
        }
        signedIn = true;
        return json(session());
      }
      if (path === '/api/v1/logout') {
        if (csrf !== 'sess-csrf') return json({ error: 'refused' }, 403);
        signedIn = false;
        return new Response(null, { status: 204 });
      }
      if (!signedIn) return unauthorized();
      if (path === '/api/v1/tables/vms' && opts.inventoryLoaded === false) return json({ error: 'The inventory is not loaded yet.' }, 503);
      if (path === '/api/v1/tables/vms.csv') return new Response('VM\nweb-01\n', { headers: { 'Content-Type': 'text/csv; charset=utf-8' } });
      return inner(input, init);
    }),
  );
  return { ...tables, authCalls, expire: () => (signedIn = false), expireAtProxy: () => (proxyRefuses = true), signedIn: () => signedIn };
}
