import { useSyncExternalStore } from 'react';

export interface Location {
  pathname: string;
  search: string;
}

const NAVIGATE = 'virtlens:navigate';

function subscribe(onChange: () => void): () => void {
  window.addEventListener('popstate', onChange);
  window.addEventListener(NAVIGATE, onChange);
  return () => {
    window.removeEventListener('popstate', onChange);
    window.removeEventListener(NAVIGATE, onChange);
  };
}

// useSyncExternalStore compares snapshots with Object.is, so the same string
// (not a fresh object) must come back while the URL has not changed.
const snapshot = () => window.location.pathname + '\0' + window.location.search;

/** The current path and query string. Re-renders on navigation and on back/forward. */
export function useLocation(): Location {
  const [pathname, search] = useSyncExternalStore(subscribe, snapshot).split('\0');
  return { pathname, search };
}

/** Go to a path (and query) without loading the page. The server serves the app for every route. */
export function navigate(to: string, opts: { replace?: boolean } = {}): void {
  if (opts.replace) window.history.replaceState(null, '', to);
  else window.history.pushState(null, '', to);
  window.dispatchEvent(new Event(NAVIGATE));
}

/** Click handler for an <a href> that should navigate in the app; leaves new-tab clicks alone. */
export function onLinkClick(event: React.MouseEvent<HTMLElement>, to: string): void {
  if (event.defaultPrevented || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) {
    return;
  }
  event.preventDefault();
  navigate(to);
}
