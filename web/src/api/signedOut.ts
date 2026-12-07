// In a pod the cluster signs people in. Once the server has said so, the page
// never offers the local sign-in form, even for a 401 that carries no body.
let clusterSignIn = false;

/** Remember that sign-in is the cluster's job here. */
export function markClusterSignIn(): void {
  clusterSignIn = true;
}

/** True when the server said the cluster signs people in. */
export function isClusterSignIn(): boolean {
  return clusterSignIn;
}

function isJson(res: Response): boolean {
  return (res.headers.get('Content-Type') ?? '').includes('application/json');
}

/**
 * True when the answer says the session is gone: VirtLens's 401, or the sign-in proxy's refusal
 * (a 403 that is not VirtLens's JSON, or a redirect to its sign-in). VirtLens's own 403 refuses one
 * request and says why in JSON, so it is not an ended session. The proxy exists only where the
 * cluster signs people in, so its refusal marks that too.
 */
export function sessionRefused(res: Response): boolean {
  if (res.status === 401) return true;
  const proxy = (res.status === 403 && !isJson(res)) || res.type === 'opaqueredirect' || (res.redirected && /\/oauth\//.test(res.url));
  if (proxy) markClusterSignIn();
  return proxy;
}

// One place to learn that the session is gone, whichever request found out.
const listeners = new Set<() => void>();

/** Call when any request is refused for its session (see sessionRefused): the person is not signed in, or the session ended. */
export function notifySignedOut(): void {
  listeners.forEach((l) => l());
}

/** Run l whenever a request finds the session gone. Returns the way to stop. */
export function onSignedOut(l: () => void): () => void {
  listeners.add(l);
  return () => listeners.delete(l);
}
