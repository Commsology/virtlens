import { useSyncExternalStore } from 'react';

// A server that reads several clusters needs every request to name one. The page
// holds the cluster it is looking at here and every API request carries it, so no
// view has to know. The choice is kept for this tab only, so two tabs can look at
// two clusters. A server of one cluster leaves it empty and nothing is added.

const KEY = 'virtlens.cluster';

/** The name that stands for every cluster signed in to. */
export const ALL_CLUSTERS = 'all';

// A tab that has looked at a cluster starts on it, so its first requests already name it; the session answer then confirms or corrects it.
let current = remembered();
const listeners = new Set<() => void>();

/** The cluster the page is looking at: a configured name, "all", or "" on a server of one cluster. */
export function getCluster(): string {
  return current;
}

/** Look at another cluster. An empty name means the server has one cluster. */
export function setCluster(name: string): void {
  if (name === current) return;
  current = name;
  try {
    if (name) window.sessionStorage.setItem(KEY, name);
  } catch {
    // Storage can be blocked; the choice lasts until the page is reloaded.
  }
  listeners.forEach((l) => l());
}

/** The selected cluster, re-read when it changes. */
export function useCluster(): string {
  return useSyncExternalStore(
    (l) => {
      listeners.add(l);
      return () => listeners.delete(l);
    },
    () => current,
  );
}

function remembered(): string {
  try {
    return window.sessionStorage.getItem(KEY) ?? '';
  } catch {
    return '';
  }
}

/**
 * Which cluster to open on: one named in the address, else the one this tab last
 * looked at, else the first the person is signed in to, else the first listed. A
 * name the server did not list is never chosen. Undefined offered means the server
 * has one cluster.
 */
export function chooseCluster(offered: string[] | undefined, signedIn: string[], search: string): string {
  if (!offered) return '';
  const valid = (name: string | null): name is string => !!name && (name === ALL_CLUSTERS || offered.includes(name));
  const named = new URLSearchParams(search).get('cluster');
  if (valid(named)) return named;
  const kept = remembered();
  if (valid(kept)) return kept;
  return signedIn[0] ?? offered[0] ?? '';
}

// The side-by-side views cover every cluster the person is signed in to, and the server refuses a request that names one.
const ACROSS = '/api/v1/clusters/';

// These routes are the ones that do not belong to a cluster: who is signed in, and signing in.
const EXEMPT = new Set(['/api/v1/session', '/api/v1/login', '/api/v1/login/contexts']);

/** The address with the cluster named, when it is an API address that needs one. */
export function withCluster(address: string, cluster: string = current): string {
  const url = new URL(address, window.location.origin);
  if (!url.pathname.startsWith('/api/v1/') || EXEMPT.has(url.pathname) || url.pathname.startsWith(ACROSS) || url.searchParams.has('cluster')) return address;
  url.searchParams.set('cluster', cluster);
  return url.pathname + url.search + url.hash;
}

/** fetch for the API: names the selected cluster on the request. fetch is looked up on each call so tests can replace it. */
export async function apiFetch(input: RequestInfo | URL, init?: RequestInit): Promise<Response> {
  if (!current) return globalThis.fetch(input, init);
  if (!(input instanceof Request)) return globalThis.fetch(withCluster(input instanceof URL ? input.pathname + input.search : input), init);
  const url = new URL(input.url);
  const was = url.pathname + url.search + url.hash;
  const named = withCluster(was);
  if (named === was) return globalThis.fetch(input, init);
  const bodyless = input.method === 'GET' || input.method === 'HEAD';
  const copy = new Request(new URL(named, url.origin), {
    method: input.method,
    headers: input.headers,
    body: bodyless ? undefined : await input.clone().arrayBuffer(),
    signal: input.signal,
    credentials: input.credentials,
    cache: input.cache,
    redirect: input.redirect,
  });
  return globalThis.fetch(copy, init);
}
