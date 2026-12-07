import type { components } from './schema';
import { errorText } from './export';
import { notifySignedOut, sessionRefused } from './signedOut';
import { apiFetch } from './cluster';

export type Status = components['schemas']['Status'];

function isStatus(body: unknown): body is Status {
  if (!body || typeof body !== 'object') return false;
  const s = body as Record<string, unknown>;
  return typeof s.state === 'string' && Array.isArray(s.refusals) && Array.isArray(s.missing) && typeof s.refreshIntervalSeconds === 'number';
}

/**
 * How fresh the data is and what could not be read. Null when the server does
 * not say (an older server, or an answer that is not a status): the page then
 * has no banners and no refresh, rather than guessing.
 */
export async function fetchStatus(signal?: AbortSignal): Promise<Status | null> {
  const res = await apiFetch('/api/v1/status', { signal, headers: { Accept: 'application/json' } });
  if (sessionRefused(res)) {
    notifySignedOut();
    return null;
  }
  if (!res.ok) return null;
  const body: unknown = await res.json().catch(() => null);
  return isStatus(body) ? body : null;
}

/** Read the cluster again now, or join a read already running. Resolves when the new data is ready. */
export async function refreshNow(csrfToken: string): Promise<Status> {
  const res = await apiFetch('/api/v1/refresh', { method: 'POST', headers: { 'X-CSRF-Token': csrfToken, Accept: 'application/json' } });
  if (sessionRefused(res)) {
    notifySignedOut();
    throw new Error('Your session has ended. Sign in again.');
  }
  if (!res.ok) throw new Error(await errorText(res));
  return (await res.json()) as Status;
}
