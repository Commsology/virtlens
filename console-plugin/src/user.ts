import { useContext, useEffect, useReducer } from 'react';
import { ReactReduxContext } from 'react-redux';

type Store = { getState: () => unknown; subscribe?: (listener: () => void) => () => void };

function keyOf(store: Store | undefined): string | null {
  const state = store?.getState() as { sdkCore?: { user?: { uid?: unknown; username?: unknown } } } | undefined;
  const user = state?.sdkCore?.user;
  for (const v of [user?.uid, user?.username]) if (typeof v === 'string' && v !== '') return v;
  return null;
}

/**
 * Who the console says is signed in, as a string to key a person's own entries by: the user's uid,
 * else the user name. Null when the console's store has neither, so nothing is ever kept under a
 * key that two people could share. The console may fill the user in after this page first draws,
 * so the page listens to the store and draws again when it does.
 */
export function useUserKey(): string | null {
  const store = (useContext(ReactReduxContext) as { store?: Store } | null)?.store;
  const [, draw] = useReducer((n: number) => n + 1, 0);
  useEffect(() => store?.subscribe?.(draw), [store]);
  return keyOf(store);
}
