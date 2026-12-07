import { useEffect, useState } from 'react';
import { findingsStore } from './findingsStore';
import type { FindingsView } from './findingsView';

/** The shared findings view while the caller is mounted; null until the first answer. */
export function useFindingsView(): FindingsView | null {
  const [view, setView] = useState<FindingsView | null>(findingsStore.current());
  useEffect(() => {
    return findingsStore.subscribe(setView);
  }, []);
  return view;
}
