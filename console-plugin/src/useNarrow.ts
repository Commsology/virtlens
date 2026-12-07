import { useEffect, useState } from 'react';

/** Below this width the table chooser is a list above the table, not a column beside it. */
const NARROW = '(max-width: 1023px)';

const matches = () => typeof window.matchMedia === 'function' && window.matchMedia(NARROW).matches;

/** Whether the window is narrower than 1024 px, kept up to date as it is resized. */
export function useNarrow(): boolean {
  const [narrow, setNarrow] = useState(matches);
  useEffect(() => {
    if (typeof window.matchMedia !== 'function') return undefined;
    const query = window.matchMedia(NARROW);
    const change = () => setNarrow(query.matches);
    query.addEventListener('change', change);
    return () => query.removeEventListener('change', change);
  }, []);
  return narrow;
}
