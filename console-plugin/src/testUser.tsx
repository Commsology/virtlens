import type { FunctionComponent, ReactNode } from 'react';
import { ReactReduxContext } from 'react-redux';

/** What the console's store holds of the signed-in person, as far as the plugin reads it. */
export interface StoredUser {
  uid?: string;
  username?: string;
}

/** Renders children as the console does: inside its store, which holds the signed-in user (or none). */
export const AsUser: FunctionComponent<{ user?: StoredUser; children: ReactNode }> = ({ user, children }) => {
  const store = { getState: () => ({ sdkCore: { user } }), subscribe: () => () => undefined, dispatch: () => undefined };
  return <ReactReduxContext.Provider value={{ store, subscription: undefined } as never}>{children}</ReactReduxContext.Provider>;
};

/** A console store whose user can be set after the first render, as when the console fills it late. */
export function lateStore(first?: StoredUser) {
  let user = first;
  const listeners = new Set<() => void>();
  const store = { getState: () => ({ sdkCore: { user } }), subscribe: (f: () => void) => (listeners.add(f), () => listeners.delete(f)), dispatch: () => undefined };
  return {
    store,
    set(next: StoredUser) {
      user = next;
      listeners.forEach((f) => f());
    },
  };
}

export const WithStore: FunctionComponent<{ store: ReturnType<typeof lateStore>['store']; children: ReactNode }> = ({ store, children }) => (
  <ReactReduxContext.Provider value={{ store, subscription: undefined } as never}>{children}</ReactReduxContext.Provider>
);
