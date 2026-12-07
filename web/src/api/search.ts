import type { components } from './schema';
import { errorText } from './export';
import { notifySignedOut, sessionRefused } from './signedOut';
import { apiFetch } from './cluster';

export type SearchResult = components['schemas']['SearchResult'];
export type SearchGroup = SearchResult['groups'][number];
export type SearchHit = SearchGroup['hits'][number];

/** The fewest characters the server searches for; it answers a shorter query with 400. */
export const MIN_QUERY = 2;

/** Search every table's names, addresses, MACs, nodes, namespaces and labels, within what the signed-in user may read. */
export async function fetchSearch(q: string, signal?: AbortSignal): Promise<SearchResult> {
  const res = await apiFetch(`/api/v1/search?q=${encodeURIComponent(q)}`, { signal, headers: { Accept: 'application/json' } });
  if (sessionRefused(res)) {
    notifySignedOut();
    throw new Error('Your session has ended. Sign in again.');
  }
  if (!res.ok) throw new Error(await errorText(res));
  const body: unknown = await res.json().catch(() => null);
  if (!body || typeof body !== 'object' || !Array.isArray((body as SearchResult).groups)) {
    throw new Error('The server did not send search results.');
  }
  return body as SearchResult;
}
