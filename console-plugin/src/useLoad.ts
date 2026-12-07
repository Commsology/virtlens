import { useEffect, useState } from 'react';

export type Load<T> = { state: 'loading' } | { state: 'ok'; value: T } | { state: 'error'; error: Error };

/**
 * Runs a read when the page opens and again when what it depends on changes. What is on screen
 * stays while the next read runs, so a toggle does not blank the table; a failed read replaces it
 * with the failure, never with an empty answer.
 */
export function useLoad<T>(read: () => Promise<T>, deps: readonly unknown[]): Load<T> {
  const [load, setLoad] = useState<Load<T>>({ state: 'loading' });
  useEffect(() => {
    let live = true;
    read().then(
      (value) => live && setLoad({ state: 'ok', value }),
      (error: Error) => live && setLoad({ state: 'error', error }),
    );
    return () => {
      live = false;
    };
    // The caller names what the read depends on.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, deps);
  return load;
}
