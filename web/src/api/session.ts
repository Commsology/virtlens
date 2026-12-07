import type { components } from './schema';
import { markClusterSignIn, notifySignedOut, sessionRefused } from './signedOut';

export type Session = components['schemas']['Session'];

/** The session is gone (401): the app shows the login page. */
export class SignedOutError extends Error {
  constructor(
    /** True when the sign-in ended (the sign-in proxy refused the cookie) as against never having been made or failing. */
    readonly ended = false,
  ) {
    super('Not signed in');
  }
}

export async function fetchSession(signal?: AbortSignal): Promise<Session> {
  const res = await fetch('/api/v1/session', { signal, headers: { Accept: 'application/json' } });
  if (sessionRefused(res)) {
    const body = (await res.json().catch(() => ({}))) as { signIn?: string };
    if (body.signIn === 'cluster') markClusterSignIn();
    throw new SignedOutError(res.status !== 401);
  }
  if (!res.ok) throw new Error(`session: HTTP ${res.status}`);
  const session = (await res.json()) as Session;
  if (session.clusterSignIn) markClusterSignIn();
  return session;
}

/** Sign out. Resolves true when the server ended the session (or it was already over). cluster, on a server of several, is the one to sign out of, or "all". */
export async function signOut(csrfToken: string, cluster?: string): Promise<boolean> {
  const res = await fetch(cluster ? `/api/v1/logout?cluster=${encodeURIComponent(cluster)}` : '/api/v1/logout', { method: 'POST', headers: { 'X-CSRF-Token': csrfToken } });
  if (res.status === 401) notifySignedOut();
  return res.ok || res.status === 401;
}
