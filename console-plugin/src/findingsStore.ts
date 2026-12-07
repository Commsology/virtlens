import { POLL_MS, loadFindingsView } from './findingsView';
import type { FindingsView } from './findingsView';

export { POLL_MS };
/** The longest wait while the back end keeps failing. */
export const MAX_BACKOFF_MS = 300_000;

/** The wait before the next read, after this many failures in a row: a minute, doubled for each, up to five minutes. */
const waitAfter = (failures: number) => Math.min(POLL_MS * 2 ** failures, MAX_BACKOFF_MS);

export interface FindingsStore {
  /** Starts reading when the first subscriber comes and stops when the last goes. Returns the way to unsubscribe. */
  subscribe(listener: (view: FindingsView) => void): () => void;
  /** The latest answer; null before the first one, and again after the last subscriber went. */
  current(): FindingsView | null;
}

/**
 * One reader of the findings for everything in the page that shows them, so the card and the flag
 * together make one request a minute. A read is never started while another is in flight or while
 * the tab is hidden (one read follows when it shows again, if the wait is over). Only a back end
 * that fails (not known, not reachable) slows the reads down; being refused is an answer.
 */
export function createFindingsStore(load: () => Promise<FindingsView> = loadFindingsView): FindingsStore {
  const listeners = new Set<(view: FindingsView) => void>();
  let view: FindingsView | null = null;
  let generation = 0;
  let inFlight = false;
  let waiting = false;
  let failures = 0;
  let timer: ReturnType<typeof setTimeout> | undefined;

  const schedule = () => {
    timer = setTimeout(() => {
      if (document.hidden) waiting = true;
      else void read();
    }, waitAfter(failures));
  };

  const read = async () => {
    const mine = generation;
    inFlight = true;
    const next = await load();
    if (mine !== generation) return;
    inFlight = false;
    view = next;
    failures = next.kind === 'unreachable' || next.kind === 'notKnown' ? failures + 1 : 0;
    listeners.forEach((l) => l(next));
    schedule();
  };

  const onVisible = () => {
    if (!document.hidden && waiting && !inFlight) {
      waiting = false;
      void read();
    }
  };

  const start = () => {
    document.addEventListener('visibilitychange', onVisible);
    void read();
  };

  const stop = () => {
    generation++;
    inFlight = false;
    waiting = false;
    failures = 0;
    view = null;
    clearTimeout(timer);
    document.removeEventListener('visibilitychange', onVisible);
  };

  return {
    subscribe(listener) {
      listeners.add(listener);
      if (listeners.size === 1) start();
      return () => {
        if (!listeners.delete(listener)) return;
        if (listeners.size === 0) stop();
      };
    },
    current: () => view,
  };
}

export const findingsStore = createFindingsStore();
